// Package jobs is cmd/jobs: it delivers the notification outbox (claim_deliveries /
// finish_delivery) through the notifier of the channel type, and runs the singleton housekeeping tasks
// (partitions, rollups, retention, session purge, heartbeat evaluation, incident reminders)
// under Postgres advisory locks.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/telegram"
)

// Notifier sends one message to a webhook; *notify.SlackNotifier implements it. It is the seam of
// the channel type slack_webhook. Failures must
// be *notify.SendError (anything else is treated as a retryable "other").
type Notifier interface {
	Send(ctx context.Context, webhookURL, text string) error
}

// WebhookNotifier is the seam of the channel type webhook; *notify.WebhookNotifier implements it,
// with the same rules for failures as Notifier.
type WebhookNotifier interface {
	Send(ctx context.Context, webhookURL, contentType, body string) error
}

// TelegramNotifier is the seam of the channel type telegram; *notify.TelegramNotifier implements it,
// with the same rules for failures as Notifier.
type TelegramNotifier interface {
	SendMessage(ctx context.Context, token string, m notify.TelegramText) (notify.SentMessage, error)
	SetButtons(ctx context.Context, token, chatID string, messageID int64, buttons [][]notify.TelegramButton) error
}

// Defaults of DeliveryConfig.
const (
	DefaultDeliveryPoll        = time.Second
	DefaultDeliveryBatch       = 20
	DefaultDeliveryConcurrency = 10
	DefaultChannelInterval     = time.Second
	DefaultDrainTimeout        = 25 * time.Second
	DefaultGaugeInterval       = 15 * time.Second
	// dbTimeout bounds one claim or finish transaction.
	dbTimeout = 10 * time.Second
	// lateAlertGrace is how long the "down" of a replayed result waits, from the time it was
	// queued, for the recovery that may follow in the next call of the replay.
	lateAlertGrace = 30 * time.Second
)

// DeliveryConfig tunes the Deliverer; zero values take the defaults.
type DeliveryConfig struct {
	PollInterval time.Duration
	Batch        int
	// Concurrency caps deliveries in flight in this process. It also bounds how long a delivery
	// waits for its channel's rate limit (at most Concurrency x ChannelInterval).
	Concurrency     int
	ChannelInterval time.Duration
	DrainTimeout    time.Duration
	GaugeInterval   time.Duration
	// PublicURL is PRORETA_PUBLIC_URL, linked from the messages.
	PublicURL string
	// Bot makes this the queue of the installation's Telegram bot: it delivers to linked groups only,
	// and the organizations take turns. The default queue leaves those deliveries alone.
	Bot bool
}

// DeliveryDeps are the Deliverer's collaborators.
type DeliveryDeps struct {
	Pool     *db.Pool
	Channels *notify.Service
	Notifier Notifier
	// Webhook sends to channels of type webhook; deliveries to them fail while it is nil.
	Webhook WebhookNotifier
	// Telegram sends to channels of type telegram and telegram_bot; deliveries to them fail while it is nil.
	Telegram TelegramNotifier
	Metrics  *Metrics
	Log      *slog.Logger
	Clock    clock.Clock
	// Sleep waits d or until ctx ends; tests replace it.
	Sleep func(ctx context.Context, d time.Duration) error
}

// Deliverer delivers the outbox.
type Deliverer struct {
	cfg      DeliveryConfig
	d        DeliveryDeps
	limiter  *channelLimiter
	slots    chan struct{}
	inflight sync.WaitGroup
}

// delivery is one claimed outbox row.
type delivery struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	Kind     string
	// MonitorID is nil for the Specula events, which carry SpeculaID instead.
	MonitorID *uuid.UUID
	SpeculaID *uuid.UUID
	// IncidentID is nil for tls_expiring.
	IncidentID *uuid.UUID
	ChannelID  uuid.UUID
	Payload    []byte
	Attempts   int
	CreatedAt  time.Time
	// Token fences finish_delivery: only the holder of this claim can record its outcome.
	Token uuid.UUID
}

// NewDeliverer returns a Deliverer.
func NewDeliverer(cfg DeliveryConfig, d DeliveryDeps) *Deliverer {
	cfg.PollInterval = orDefault(cfg.PollInterval, DefaultDeliveryPoll)
	cfg.Batch = orDefault(cfg.Batch, DefaultDeliveryBatch)
	cfg.Concurrency = orDefault(cfg.Concurrency, DefaultDeliveryConcurrency)
	cfg.ChannelInterval = orDefault(cfg.ChannelInterval, DefaultChannelInterval)
	cfg.DrainTimeout = orDefault(cfg.DrainTimeout, DefaultDrainTimeout)
	cfg.GaugeInterval = orDefault(cfg.GaugeInterval, DefaultGaugeInterval)
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Sleep == nil {
		d.Sleep = sleep
	}
	return &Deliverer{cfg: cfg, d: d, limiter: newChannelLimiter(cfg.ChannelInterval), slots: make(chan struct{}, cfg.Concurrency)}
}

// Run claims and delivers every PollInterval until ctx ends, then stops claiming and waits up
// to DrainTimeout for sends in flight. A send still running after that is cancelled; its lease
// (2 minutes) expires and the row is delivered again (at-least-once).
func (r *Deliverer) Run(ctx context.Context) error {
	base := context.WithoutCancel(ctx)
	sendCtx, abandon := context.WithCancel(base)
	defer abandon()

	r.d.Log.Info("delivery loop started", "bot", r.cfg.Bot, "concurrency", r.cfg.Concurrency)
	tick := time.NewTicker(r.cfg.PollInterval)
	defer tick.Stop()
	gauge := time.NewTicker(r.cfg.GaugeInterval)
	defer gauge.Stop()
	r.refreshPending(ctx)
	for {
		r.tick(ctx, sendCtx)
		r.removeButtons(ctx, sendCtx)
		select {
		case <-ctx.Done():
		case <-gauge.C:
			r.refreshPending(ctx)
			continue
		case <-tick.C:
			continue
		}
		break
	}

	r.d.Log.Info("delivery loop stopping: waiting for sends in flight", "timeout", r.cfg.DrainTimeout)
	done := make(chan struct{})
	go func() { r.inflight.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(r.cfg.DrainTimeout):
		r.d.Log.Warn("abandoning deliveries in flight; their leases will expire")
		abandon()
		<-done
	}
	r.d.Log.Info("delivery loop stopped")
	return nil
}

// RunOnce claims once and waits for those deliveries to finish (tests and tools).
func (r *Deliverer) RunOnce(ctx context.Context) int {
	n := r.tick(ctx, ctx)
	r.inflight.Wait()
	r.removeButtons(ctx, ctx)
	r.inflight.Wait()
	return n
}

// tick claims as many rows as there are free slots and starts one goroutine per row.
func (r *Deliverer) tick(ctx, sendCtx context.Context) int {
	free := cap(r.slots) - len(r.slots)
	if free <= 0 || ctx.Err() != nil {
		return 0
	}
	claimed, err := r.claim(ctx, min(free, r.cfg.Batch))
	if err != nil {
		r.d.Metrics.claimErrors.Inc()
		r.d.Log.ErrorContext(ctx, "claim_deliveries failed", "error", err)
		return 0
	}
	for _, dl := range claimed {
		r.slots <- struct{}{}
		r.inflight.Add(1)
		go func() {
			defer func() { <-r.slots; r.inflight.Done() }()
			r.deliver(sendCtx, dl)
		}()
	}
	return len(claimed)
}

func (r *Deliverer) claim(ctx context.Context, n int) ([]delivery, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	source := "claim_deliveries"
	if r.cfg.Bot {
		source = "claim_bot_deliveries"
	}
	var out []delivery
	err := db.WithTx(ctx, r.d.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, tenant_id, kind, monitor_id, incident_id, channel_id, payload, attempts, claim_token, specula_id, created_at FROM `+source+`($1)`, n)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (delivery, error) {
			var dl delivery
			var attempts int32
			err := row.Scan(&dl.ID, &dl.TenantID, &dl.Kind, &dl.MonitorID, &dl.IncidentID, &dl.ChannelID, &dl.Payload, &attempts, &dl.Token, &dl.SpeculaID, &dl.CreatedAt)
			dl.Attempts = int(attempts)
			return dl, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("jobs: claim deliveries: %w", err)
	}
	return out, nil
}

// deliver resolves the channel, sends and records the outcome. Nothing it logs or stores
// contains the webhook URL, the bot token or a raw transport error.
func (r *Deliverer) deliver(ctx context.Context, dl delivery) {
	ctx, _ = logging.WithFields(ctx)
	log := r.d.Log.With("delivery_id", dl.ID, "monitor_id", dl.MonitorID, "specula_id", dl.SpeculaID, "incident_id", dl.IncidentID, "kind", dl.Kind)

	var target notify.Target
	stillDown, acknowledged, routed := true, false, true
	err := r.tenantTx(ctx, dl.TenantID, func(tx pgx.Tx) error {
		var err error
		if (dl.Kind == notify.DeliveryReminder || dl.Kind == notify.DeliveryAcknowledged || dl.Kind == notify.DeliveryOpened && lateAlert(dl.Payload)) && dl.IncidentID != nil {
			// A reminder queued before the incident resolved (or the monitor was paused or
			// deleted) must not say the monitor is still down, and neither must the "down" of
			// a replayed result whose incident is over: its "recovered" tells the whole story.
			// The same holds for an acknowledge, and an acknowledge stops a queued reminder.
			if stillDown, acknowledged, err = incidents.StillDown(ctx, tx, dl.TenantID, *dl.IncidentID); err != nil || !stillDown {
				return err
			}
		}
		if dl.SpeculaID != nil {
			var hook notify.WebhookContext
			if hook, routed, err = r.d.Channels.LoadSpeculaContext(ctx, tx, *dl.SpeculaID, dl.ChannelID); err != nil {
				return err
			}
			if target, err = r.d.Channels.DeliveryTarget(ctx, tx, dl.TenantID, dl.ChannelID); err != nil {
				return err
			}
			target.Hook = hook
			return nil
		}
		if notify.IncidentKind(dl.Kind) {
			// A manual incident's message carries its names in the payload; no monitor to load.
			if dl.IncidentID == nil {
				return fmt.Errorf("jobs: incident delivery %s without incident", dl.ID)
			}
			if target, err = r.d.Channels.DeliveryTarget(ctx, tx, dl.TenantID, dl.ChannelID); err != nil {
				return err
			}
			routed, err = incidents.IncidentDeliveryRouted(ctx, tx, dl.TenantID, *dl.IncidentID, dl.ChannelID)
			return err
		}
		if target, err = r.d.Channels.DeliveryTarget(ctx, tx, dl.TenantID, dl.ChannelID); err != nil {
			return err
		}
		if target.Type == notify.TypeWebhook && !target.Deleted {
			if target.Hook, err = r.d.Channels.LoadWebhookContext(ctx, tx, *dl.MonitorID); err != nil {
				return err
			}
		}
		routed, err = incidents.StillRouted(ctx, tx, dl.TenantID, *dl.MonitorID, dl.ChannelID)
		return err
	})
	var reason string
	switch {
	case err == nil && !stillDown && dl.Kind == notify.DeliveryOpened:
		reason = "late_incident_resolved"
	case err == nil && !stillDown:
		reason = "incident_resolved"
	case err == nil && acknowledged && dl.Kind == notify.DeliveryReminder:
		reason = "incident_acknowledged"
	case errors.Is(err, notify.ErrChannelNotFound):
		reason = "channel_missing"
	case errors.Is(err, notify.ErrUndecryptable):
		reason = "channel_undecryptable"
	case errors.Is(err, notify.ErrBadTemplate):
		reason = "bad_template"
	case err != nil:
		log.ErrorContext(ctx, "reading the delivery channel failed; the lease will expire", "error", err)
		return
	case target.Deleted:
		reason = "channel_deleted"
	case !routed && dl.Kind != notify.DeliveryResolved:
		// The monitor or the channel moved to another project after the row was queued. A
		// resolved still goes to a channel that got the opened.
		reason = "route_changed"
	case target.Status != notify.StatusActive:
		reason = "channel_failed"
	}
	var bot botMessage
	if reason == "" && target.Type == notify.TypeTelegramBot {
		if bot, err = r.prepareBot(ctx, dl, target); err != nil {
			log.ErrorContext(ctx, "reading the incident of a bot message failed; the lease will expire", "error", err)
			return
		}
		if bot.secret {
			reason = "incident_restricted"
		}
	}
	channelType := target.Type
	if channelType == "" {
		channelType = channelTypeUnknown
	}
	if reason == "" && dl.Kind == notify.DeliveryOpened && lateAlert(dl.Payload) {
		// The rest of a replay may still be on its way in another call, and its "recovered" would
		// make this "down" stale. Wait once, then the check above runs again.
		// shortcut: a replay that outlasts lateAlertGrace can still send a "down" before its
		// recovery; raise the grace or hold alerts until the Specula's replay is over.
		if due := dl.CreatedAt.Add(lateAlertGrace); r.d.Clock.Now().Before(due) {
			r.finish(ctx, log, dl, channelType, outcome{status: statusThrottled, errKind: "late_grace", retryAt: due})
			return
		}
	}
	if reason != "" {
		r.finish(ctx, log, dl, channelType, outcome{status: statusFailed, errKind: reason})
		return
	}
	if target.Type == notify.TypeWebhook && r.d.Webhook == nil || (target.Type == notify.TypeTelegram || target.Type == notify.TypeTelegramBot) && r.d.Telegram == nil {
		r.finish(ctx, log, dl, channelType, outcome{status: statusFailed, errKind: "channel_unsupported"})
		return
	}
	var text string
	switch target.Type {
	case notify.TypeWebhook:
		text, err = target.WebhookBody(dl.Kind, dl.Payload, r.cfg.PublicURL)
	case notify.TypeTelegram, notify.TypeTelegramBot:
		text, err = notify.TelegramMessage(dl.Kind, dl.Payload, r.cfg.PublicURL)
	default:
		text, err = notify.Message(dl.Kind, dl.Payload, r.cfg.PublicURL, target.Mention)
	}
	if err != nil {
		kind := "bad_payload"
		if errors.Is(err, notify.ErrBadTemplate) {
			kind = "bad_template"
		}
		r.finish(ctx, log, dl, channelType, outcome{status: statusFailed, errKind: kind})
		return
	}

	if wait := r.limiter.reserve(dl.ChannelID, r.d.Clock.Now()); wait > 0 {
		if err := r.d.Sleep(ctx, wait); err != nil {
			return // abandoned at shutdown; the lease expires
		}
	}
	start := time.Now()
	var sendErr error
	var sent notify.SentMessage
	switch target.Type {
	case notify.TypeWebhook:
		sendErr = r.d.Webhook.Send(ctx, target.WebhookURL, target.ContentType, text)
	case notify.TypeTelegram:
		_, sendErr = r.d.Telegram.SendMessage(ctx, target.BotToken, notify.TelegramText{ChatID: target.ChatID, Text: text})
	case notify.TypeTelegramBot:
		sent, sendErr = r.d.Telegram.SendMessage(ctx, target.BotToken, notify.TelegramText{ChatID: target.ChatID, Text: text, Buttons: bot.buttons, ReplyTo: bot.replyTo})
	default:
		sendErr = r.d.Notifier.Send(ctx, target.WebhookURL, text)
	}
	r.d.Metrics.duration.WithLabelValues(channelType).Observe(time.Since(start).Seconds())
	if sendErr != nil && ctx.Err() != nil {
		return // abandoned at shutdown: not a real failure
	}
	if sent.ChatID != "" && sent.ChatID != target.ChatID && sendErr == nil {
		r.moveGroup(ctx, log, dl, target.ChatID, sent.ChatID)
	}
	if sent.ID != 0 && dl.IncidentID != nil {
		r.recordMessage(ctx, log, telegram.SentMessage{TenantID: dl.TenantID, IncidentID: *dl.IncidentID, ChannelID: &dl.ChannelID,
			BotID: target.BotID, ChatID: sent.ChatID, MessageID: sent.ID, HasButton: len(bot.buttons) > 0})
	}
	out := decide(dl.Attempts, sendErr, r.d.Clock.Now())
	if r.cfg.Bot && out.errKind == notify.KindBadToken {
		// The token is the installation's: the admin is replacing it, and the group is not to blame.
		out = outcome{status: statusThrottled, errKind: out.errKind, retryAt: r.d.Clock.Now().Add(botTokenRetry)}
	}
	r.finish(ctx, log, dl, channelType, out)
}

// finish records the outcome with finish_delivery and, for a target that is gone, flags the channel,
// in one tenant transaction. It runs even if the send context was cancelled meanwhile.
func (r *Deliverer) finish(ctx context.Context, log *slog.Logger, dl delivery, channelType string, o outcome) {
	ctx = context.WithoutCancel(ctx)
	var errText *string
	if o.errKind != "" {
		errText = &o.errKind
	}
	var retryAt *time.Time
	if o.status == statusPending || o.status == statusThrottled {
		retryAt = &o.retryAt
	}
	var recorded bool
	err := r.tenantTx(ctx, dl.TenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT finish_delivery($1, $2, $3, $4, $5)`, dl.ID, dl.Token, o.status, errText, retryAt).Scan(&recorded); err != nil {
			return err
		}
		if recorded && o.failChannel {
			changed, err := r.d.Channels.MarkFailed(ctx, tx, dl.TenantID, dl.ChannelID)
			if changed {
				log.WarnContext(ctx, "the channel's target refused for good; channel marked failed", "channel_id", dl.ChannelID, "error_kind", o.errKind)
			}
			return err
		}
		return nil
	})
	if err != nil {
		r.d.Log.ErrorContext(ctx, "finish_delivery failed; the lease will expire", "delivery_id", dl.ID, "error", err)
		return
	}
	if !recorded {
		log.WarnContext(ctx, "delivery claim was lost before finishing (lease expired or claimed again)")
		return
	}
	if o.status == statusThrottled && r.d.Clock.Now().Sub(dl.CreatedAt) >= throttledMax(dl.Kind) {
		// finish_delivery ended it. It got "throttled", because that also makes the channel wait.
		o.status = statusFailed
	}
	label := o.status
	if label == statusPending || label == statusThrottled {
		label = "retry"
	}
	r.d.Metrics.deliveries.WithLabelValues(channelType, label).Inc()
	if label != "retry" && lateAlert(dl.Payload) {
		switch {
		case o.status == statusSent:
			label = lateSent
		case o.errKind == "late_incident_resolved":
			label = lateSkippedResolved
		default:
			label = lateFailed
		}
		r.d.Metrics.lateAlerts.WithLabelValues(label).Inc()
	}
	if o.status != statusSent {
		log.WarnContext(ctx, "delivery not sent", "status", o.status, "error_kind", o.errKind, "attempt", dl.Attempts+1)
	}
}

func (r *Deliverer) tenantTx(ctx context.Context, tenant uuid.UUID, fn db.TxFunc) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return db.WithTenantTx(ctx, r.d.Pool, tenant, fn)
}

func (r *Deliverer) refreshPending(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	var n int64
	err := db.WithTx(ctx, r.d.Pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT outbox_pending()`).Scan(&n)
	})
	if err != nil {
		if ctx.Err() == nil {
			r.d.Log.WarnContext(ctx, "outbox_pending failed", "error", err)
		}
		return
	}
	r.d.Metrics.pending.Set(float64(n))
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func orDefault[T comparable](v, def T) T {
	var zero T
	if v == zero {
		return def
	}
	return v
}

// lateAlert reports whether an outbox payload was written for a replayed result.
func lateAlert(payload []byte) bool {
	var p struct {
		Late bool `json:"late"`
	}
	return json.Unmarshal(payload, &p) == nil && p.Late
}
