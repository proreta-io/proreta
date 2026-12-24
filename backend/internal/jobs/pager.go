package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/pages"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/telegram"
)

const (
	pagerInterval = 2 * time.Second
	// pagerBatch pages are worked on at the same time.
	pagerBatch = 10
)

// Pager sends pages to the on-call person and tells the caller what became of them.
type Pager struct {
	pool      *db.Pool
	channels  *notify.Service
	api       *notify.TelegramNotifier
	publicURL string
	log       *slog.Logger
}

// NewPager returns a Pager.
func NewPager(pool *db.Pool, channels *notify.Service, api *notify.TelegramNotifier, publicURL string, log *slog.Logger) *Pager {
	return &Pager{pool: pool, channels: channels, api: api, publicURL: publicURL, log: log}
}

// Run works until ctx ends, and then finishes the pages in hand.
func (p *Pager) Run(ctx context.Context) error {
	tick := time.NewTicker(pagerInterval)
	defer tick.Stop()
	for {
		p.RunOnce(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// startPlanned turns the planned pages whose delay ended into pages.
func (p *Pager) startPlanned(ctx context.Context) {
	dueCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	due, err := pages.DuePlans(dueCtx, p.pool, pagerBatch)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			p.log.WarnContext(ctx, "due_page_plans failed", "error", err)
		}
		return
	}
	for _, d := range due {
		if err := p.tx(ctx, d.TenantID, func(tx pgx.Tx) error { return pages.StartPlanned(ctx, tx, d, time.Now()) }); err != nil && ctx.Err() == nil {
			p.log.WarnContext(ctx, "planned page not started; it is tried again", "tenant_id", d.TenantID, "schedule_id", d.ScheduleID, "error", err)
			if err := p.tx(ctx, d.TenantID, func(tx pgx.Tx) error { return pages.Postpone(ctx, tx, d) }); err != nil {
				p.log.WarnContext(ctx, "planned page not postponed", "error", err)
			}
		}
	}
}

// RunOnce works on the pages that are due and returns how many there were.
func (p *Pager) RunOnce(ctx context.Context) int {
	p.startPlanned(ctx)
	claimCtx, cancel := context.WithTimeout(ctx, dbTimeout)
	claims, err := pages.ClaimDue(claimCtx, p.pool, pagerBatch)
	cancel()
	if err != nil {
		if ctx.Err() == nil {
			p.log.WarnContext(ctx, "claim_pages failed", "error", err)
		}
		return 0
	}
	var wg sync.WaitGroup
	for _, c := range claims {
		wg.Go(func() {
			// Without the cancel of ctx: a message that left must be recorded.
			if err := p.work(context.WithoutCancel(ctx), c); err != nil {
				p.log.WarnContext(ctx, "page not handled; it is tried again when its lease ends", "page_id", c.ID, "tenant_id", c.TenantID, "error", err)
			}
		})
	}
	wg.Wait()
	return len(claims)
}

func (p *Pager) tx(ctx context.Context, tenant uuid.UUID, fn db.TxFunc) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return db.WithTenantTx(ctx, p.pool, tenant, fn)
}

// next returns the bot (without a token when there is none) and what to do.
func (p *Pager) next(ctx context.Context, c pages.Claim) (bot notify.Bot, w pages.Work, err error) {
	err = p.tx(ctx, c.TenantID, func(tx pgx.Tx) error {
		var err error
		if bot, err = p.channels.Bot(ctx, tx); err != nil && !errors.Is(err, notify.ErrNoBot) {
			return err
		}
		w, err = pages.Next(ctx, tx, c, bot.ID)
		return err
	})
	return bot, w, err
}

func (p *Pager) work(ctx context.Context, c pages.Claim) error {
	log := p.log.With("page_id", c.ID, "tenant_id", c.TenantID)
	bot, w, err := p.next(ctx, c)
	if err != nil {
		return err
	}
	if w.Send {
		if err := p.send(ctx, log, c, bot, w); err != nil {
			return err
		}
		if bot, w, err = p.next(ctx, c); err != nil { // the person can answer during the send
			return err
		}
	}
	told, wait := "", time.Duration(0)
	if w.Report {
		told, wait = p.report(ctx, log, bot, w)
	}
	return p.tx(ctx, c.TenantID, func(tx pgx.Tx) error { return pages.Release(ctx, tx, c, told, wait) })
}

func (p *Pager) send(ctx context.Context, log *slog.Logger, c pages.Claim, bot notify.Bot, w pages.Work) error {
	text := "🚨 <b>" + notify.Escape(w.Caller.Name) + " pages you</b> (" + notify.Escape(w.Organization) + ")\n\n" + notify.Escape(w.Reason) + "\n\n" + p.link(w)
	if len(w.Down) > 0 {
		text = p.downText(w)
	}
	if w.Attempts > 0 {
		text += fmt.Sprintf("\nMessage %d of %d.", w.Attempts+1, pages.MaxAttempts)
	}
	chat := strconv.FormatInt(w.Person.ChatID, 10)
	sent, err := p.api.SendMessage(ctx, bot.Token, notify.TelegramText{ChatID: chat, Text: text,
		Buttons: [][]notify.TelegramButton{{telegram.PageButton("Acknowledge", c.TenantID, c.ID)}}})
	if err != nil {
		blocked, wait := sendProblem(err)
		log.WarnContext(ctx, "page message not sent", "error", err)
		return p.tx(ctx, c.TenantID, func(tx pgx.Tx) error { return pages.NotSent(ctx, tx, c, w, blocked, wait) })
	}
	// Apart from the record of the message, which only removes its button: a failure there must not send the page twice.
	if err := p.tx(ctx, c.TenantID, func(tx pgx.Tx) error { return pages.Sent(ctx, tx, c, w) }); err != nil {
		return err
	}
	if sent.ID != 0 {
		if err := p.tx(ctx, c.TenantID, func(tx pgx.Tx) error {
			return telegram.RecordMessage(ctx, tx, telegram.SentMessage{TenantID: c.TenantID, IncidentID: w.IncidentID, PageID: &w.ID, BotID: bot.ID, ChatID: chat, MessageID: sent.ID, HasButton: true})
		}); err != nil {
			log.WarnContext(ctx, "telegram message not recorded; its button stays", "error", err)
		}
	}
	return nil
}

// sendProblem returns why no message can reach the person, or how long to wait.
func sendProblem(err error) (blocked string, wait time.Duration) {
	var se *notify.SendError
	if !errors.As(err, &se) {
		return "", 0
	}
	if se.Kind == notify.KindBotBlocked || se.Kind == notify.KindChatNotFound {
		return se.Kind, 0
	}
	return "", se.RetryAfter
}

// report tells the caller the state of the page. told is that state, also when nobody can be told
// any more: the timeline of the incident has it.
func (p *Pager) report(ctx context.Context, log *slog.Logger, bot notify.Bot, w pages.Work) (told string, wait time.Duration) {
	if w.GiveUp || bot.ID != 0 && w.Caller.ChatID == 0 {
		log.WarnContext(ctx, "the caller cannot be told the state of a page", "state", w.State)
		return w.State, 0
	}
	if bot.ID == 0 {
		return "", pages.RetryReport(time.Minute)
	}
	_, err := p.api.SendMessage(ctx, bot.Token, notify.TelegramText{ChatID: strconv.FormatInt(w.Caller.ChatID, 10), Text: reportText(w) + "\n" + p.link(w)})
	if err == nil {
		return w.State, 0
	}
	blocked, after := sendProblem(err)
	log.WarnContext(ctx, "state of a page not told to the caller", "state", w.State, "error", err)
	if blocked != "" {
		return w.State, 0
	}
	return "", pages.RetryReport(after)
}

// pagedMonitors bounds the list in a message.
const pagedMonitors = 10

// downText is the message of an automatic page.
func (p *Pager) downText(w pages.Work) string {
	var b strings.Builder
	if len(w.Down) == 1 {
		b.WriteString("🚨 <b>A monitor is down</b>")
	} else {
		fmt.Fprintf(&b, "🚨 <b>%d monitors are down</b>", len(w.Down))
	}
	b.WriteString(" (" + notify.Escape(w.Organization) + ")\nYou are on call, and nobody acknowledged this.\n")
	for i, d := range w.Down {
		if i == pagedMonitors {
			fmt.Fprintf(&b, "\nand %d more", len(w.Down)-i)
			break
		}
		b.WriteString("\n• <a href=\"" + notify.IncidentURL(p.publicURL, d.IncidentID) + "\">" + notify.Escape(d.Name) + "</a>")
	}
	return b.String()
}

func (p *Pager) link(w pages.Work) string {
	return `<a href="` + notify.IncidentURL(p.publicURL, w.IncidentID) + `">Open the incident</a>`
}

func reportText(w pages.Work) string {
	name := "<b>" + notify.Escape(w.PersonName) + "</b>"
	switch w.State {
	case pages.StateActive:
		return fmt.Sprintf("Sent to %s. I repeat the message every %d minutes, %d messages in all, until there is an answer.", name, int(pages.RepeatAfter.Minutes()), pages.MaxAttempts)
	case pages.StateAcknowledged:
		if w.Detail == pages.DetailIncidentAcknowledged {
			return "Somebody acknowledged the incident, so the page to " + name + " ended."
		}
		return "✅ " + name + " acknowledged the page."
	case pages.StateNoAnswer:
		return fmt.Sprintf("❌ <b>No answer</b> from %s. Messages sent: %d. A message does not pass a muted phone. Call the person.", name, w.Attempts)
	case pages.StateCancelled:
		if w.Detail == pages.DetailIncidentRestricted {
			return "❌ The incident is restricted now, so the page to " + name + " ended without an answer. Call the person."
		}
		return "The incident is resolved, so the page to " + name + " ended without an answer."
	}
	why := map[string]string{
		pages.DetailNoBot:       "this Proreta has no Telegram bot any more",
		pages.DetailNotLinked:   "the person has no linked Telegram account",
		pages.DetailInactive:    "the organization is suspended",
		pages.DetailNotMember:   "the person is not an active member of the organization",
		notify.KindBotBlocked:   "the person blocked the bot",
		notify.KindChatNotFound: "Telegram does not know the chat with the person",
	}[w.Detail]
	if why == "" {
		why = "Telegram did not accept the message"
	}
	return "❌ <b>The page did not reach</b> " + name + ": " + why + ". Call the person."
}
