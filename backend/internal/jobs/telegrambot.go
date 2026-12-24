package jobs

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/telegram"
)

// botTokenRetry is the pause while Telegram refuses the token of the bot.
const botTokenRetry = time.Minute

// buttonKinds are the messages that ask somebody to act, so they carry an Acknowledge button.
var buttonKinds = []string{notify.DeliveryOpened, notify.DeliveryReminder, notify.DeliveryAgentOffline, notify.DeliveryIncidentOpened}

// botMessage is what a message to a linked group has besides its text.
type botMessage struct {
	buttons [][]notify.TelegramButton
	replyTo int64
	// secret: the incident became restricted, or is a security incident; nothing is sent.
	secret bool
}

func (r *Deliverer) prepareBot(ctx context.Context, dl delivery, target notify.Target) (botMessage, error) {
	var out botMessage
	if dl.IncidentID == nil {
		return out, nil
	}
	err := r.tenantTx(ctx, dl.TenantID, func(tx pgx.Tx) error {
		st, err := incidents.StateForChat(ctx, tx, dl.TenantID, *dl.IncidentID)
		if err != nil {
			return err
		}
		out.secret = st.Secret
		if !st.Acknowledged && !st.Resolved && slices.Contains(buttonKinds, dl.Kind) {
			out.buttons = [][]notify.TelegramButton{{telegram.AcknowledgeButton("Acknowledge", dl.TenantID, *dl.IncidentID)}}
		}
		out.replyTo, err = telegram.LastMessage(ctx, tx, dl.TenantID, *dl.IncidentID, dl.ChannelID, target.BotID, target.ChatID)
		return err
	})
	return out, err
}

// recordMessage remembers a sent message. A failure costs the removal of its button, not the message.
func (r *Deliverer) recordMessage(ctx context.Context, log *slog.Logger, m telegram.SentMessage) {
	ctx = context.WithoutCancel(ctx)
	if err := r.tenantTx(ctx, m.TenantID, func(tx pgx.Tx) error { return telegram.RecordMessage(ctx, tx, m) }); err != nil {
		log.WarnContext(ctx, "telegram message not recorded; its button stays", "error", err)
	}
}

// moveGroup stores the new chat id of a group that became a supergroup.
func (r *Deliverer) moveGroup(ctx context.Context, log *slog.Logger, dl delivery, from, to string) {
	ctx = context.WithoutCancel(ctx)
	if err := r.tenantTx(ctx, dl.TenantID, func(tx pgx.Tx) error { return r.d.Channels.MoveGroup(ctx, tx, dl.TenantID, dl.ChannelID, from, to) }); err != nil {
		log.WarnContext(ctx, "new chat id of a telegram group not stored", "channel_id", dl.ChannelID, "error", err)
	}
}

// removeButtons removes the buttons of incidents that are acknowledged or over, wherever that
// happened.
//
// shortcut: a removal that fails is not tried again, and the button then answers that nothing is left
// to do; keep has_button until the edit succeeds if that confuses people.
func (r *Deliverer) removeButtons(ctx, sendCtx context.Context) {
	free := cap(r.slots) - len(r.slots)
	if !r.cfg.Bot || r.d.Telegram == nil || free <= 0 || ctx.Err() != nil {
		return
	}
	type message struct {
		botID, id int64
		chat      string
	}
	var bot notify.Bot
	var list []message
	err := func() error {
		ctx, cancel := context.WithTimeout(ctx, dbTimeout)
		defer cancel()
		return db.WithTx(ctx, r.d.Pool, func(tx pgx.Tx) error {
			var err error
			if bot, err = r.d.Channels.Bot(ctx, tx); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `SELECT bot_id, chat_id, message_id FROM telegram_take_stale_buttons($1)`, min(free, r.cfg.Batch))
			if err != nil {
				return err
			}
			list, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (message, error) {
				var m message
				err := row.Scan(&m.botID, &m.chat, &m.id)
				return m, err
			})
			return err
		})
	}()
	if errors.Is(err, notify.ErrNoBot) {
		return
	}
	if err != nil {
		if ctx.Err() == nil {
			r.d.Log.WarnContext(ctx, "telegram_take_stale_buttons failed", "error", err)
		}
		return
	}
	for _, m := range list {
		if m.botID != bot.ID {
			continue
		}
		r.slots <- struct{}{}
		r.inflight.Add(1)
		go func() {
			defer func() { <-r.slots; r.inflight.Done() }()
			if err := r.d.Telegram.SetButtons(sendCtx, bot.Token, m.chat, m.id, nil); err != nil {
				r.d.Log.InfoContext(sendCtx, "telegram button not removed", "error", err)
			}
		}()
	}
}
