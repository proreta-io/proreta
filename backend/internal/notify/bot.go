package notify

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/notify/notifydb"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// ErrNoBot means the platform admin has not set a Telegram bot.
var ErrNoBot = errors.New("notify: no Telegram bot is set")

// Bot is the Telegram bot of the installation.
type Bot struct {
	Token    string
	ID       int64
	Username string
}

// BotLease is the right of one reader to read the updates of the bot from Offset on.
type BotLease struct {
	Bot
	// Version changes with every change of the bot, also when only its token is new.
	Version uuid.UUID
	Offset  int64
}

var botAAD = []byte("telegram_bot:token")

// SealBotToken encrypts the token of the installation's bot for storage.
func (s *Service) SealBotToken(token string) ([]byte, error) {
	sealed, err := s.keys.Encrypt([]byte(token), botAAD)
	if err != nil {
		return nil, fmt.Errorf("notify: seal bot token: %w", err)
	}
	return sealed, nil
}

func (s *Service) openBotToken(sealed []byte) (string, error) {
	plain, err := s.keys.Decrypt(sealed, botAAD)
	if err != nil {
		return "", ErrUndecryptable
	}
	return string(plain), nil
}

// Bot returns the bot of the installation, or ErrNoBot. tx may belong to any tenant or to none.
func (s *Service) Bot(ctx context.Context, tx pgx.Tx) (Bot, error) {
	var b Bot
	var sealed []byte
	err := tx.QueryRow(ctx, `SELECT token_sealed, bot_id, username FROM telegram_bot_get()`).Scan(&sealed, &b.ID, &b.Username)
	if errors.Is(err, pgx.ErrNoRows) {
		return Bot{}, ErrNoBot
	}
	if err != nil {
		return Bot{}, fmt.Errorf("notify: telegram bot: %w", err)
	}
	b.Token, err = s.openBotToken(sealed)
	return b, err
}

// CheckBotToken asks Telegram which bot a token belongs to.
func (s *Service) CheckBotToken(ctx context.Context, token string) (BotInfo, error) {
	if s.telegram == nil {
		return BotInfo{}, errors.New("notify: no Telegram sender configured")
	}
	return s.telegram.BotInfo(ctx, token)
}

// TestBot asks Telegram for the stored bot, sends a test message to chatID when it is not empty and
// returns the bot's username.
func (s *Service) TestBot(ctx context.Context, chatID string) (string, error) {
	var bot Bot
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) (err error) {
		bot, err = s.Bot(ctx, tx)
		return err
	})
	if err != nil {
		return "", err
	}
	info, err := s.CheckBotToken(ctx, bot.Token)
	if err != nil || chatID == "" {
		return info.Username, err
	}
	return info.Username, s.telegram.Send(ctx, bot.Token, chatID, telegramMarkup.icon(":white_check_mark:")+" Test message from Proreta: the Telegram bot works.")
}

// LeaseBot takes or renews the lease of reader for d. ErrNoBot: there is no bot, or another reader
// holds the lease.
func (s *Service) LeaseBot(ctx context.Context, reader uuid.UUID, d time.Duration) (BotLease, error) {
	var l BotLease
	var sealed []byte
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT token_sealed, bot_id, username, version, update_offset FROM telegram_bot_lease($1, $2)`, reader, int(d/time.Second)).
			Scan(&sealed, &l.ID, &l.Username, &l.Version, &l.Offset)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return BotLease{}, ErrNoBot
	}
	if err != nil {
		return BotLease{}, fmt.Errorf("notify: lease telegram bot: %w", err)
	}
	l.Token, err = s.openBotToken(sealed)
	return l, err
}

// AdvanceBot renews the lease for d, stores offset as the first update to read next and records the
// kind of the last failure ("" for none). False: the reader lost the lease or the bot changed, so it
// must not handle another update of l.
func (s *Service) AdvanceBot(ctx context.Context, reader uuid.UUID, l BotLease, offset int64, failure string, d time.Duration) (bool, error) {
	var kind *string
	if failure != "" {
		kind = &failure
	}
	var ok bool
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT telegram_bot_progress($1, $2, $3, $4, $5)`, reader, l.Version, offset, kind, int(d/time.Second)).Scan(&ok)
	})
	if err != nil {
		return false, fmt.Errorf("notify: advance telegram bot: %w", err)
	}
	return ok, nil
}

// ReleaseBot ends the lease of reader, so another one can start at once.
func (s *Service) ReleaseBot(ctx context.Context, reader uuid.UUID) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT telegram_bot_release($1)`, reader)
		return err
	})
}

// GroupLink is a Telegram group to link: to the existing channel ChannelID, or to a new one of
// ProjectID (nil: of the whole organization).
type GroupLink struct {
	BotID     int64
	ChatID    string
	Title     string
	ProjectID *uuid.UUID
	ChannelID *uuid.UUID
}

// CheckGroupLink checks that the actor may link a group to this destination, before a code for it is
// made. tx is a tenant transaction of the actor.
func (s *Service) CheckGroupLink(ctx context.Context, tx pgx.Tx, a Actor, projectID, channelID *uuid.UUID, orgWide bool) (project *uuid.UUID, _ error) {
	if channelID != nil {
		ch, err := get(ctx, notifydb.New(tx), a.TenantID, *channelID)
		if err != nil {
			return nil, err
		}
		if err := a.canManage(ch.ProjectID); err != nil {
			return nil, err
		}
		if ch.Type != TypeTelegramBot {
			return nil, &validation.Error{Fields: []validation.FieldError{{Field: "channelId", Message: "is not a linked Telegram group"}}}
		}
		return ch.ProjectID, nil
	}
	project, err := channelProject(ctx, tx, a.TenantID, projectID, orgWide)
	if err != nil {
		return nil, err
	}
	return project, a.canUse(project)
}

// LinkGroup links a group and returns its channel. A group that is linked already to the same place
// keeps its channel. tx is a tenant transaction of the actor.
func (s *Service) LinkGroup(ctx context.Context, tx pgx.Tx, a Actor, l GroupLink) (Channel, error) {
	q := notifydb.New(tx)
	if l.ChannelID == nil {
		if err := plans.Lock(ctx, tx, a.TenantID); err != nil {
			return Channel{}, err
		}
		// The project may be gone since the code was made.
		if _, err := channelProject(ctx, tx, a.TenantID, l.ProjectID, l.ProjectID == nil); err != nil {
			return Channel{}, err
		}
		if err := a.canUse(l.ProjectID); err != nil {
			return Channel{}, err
		}
		id, err := q.FindGroupChannel(ctx, notifydb.FindGroupChannelParams{TenantID: a.TenantID, TelegramChatID: &l.ChatID, ProjectID: l.ProjectID})
		if err == nil {
			l.ChannelID = &id
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return Channel{}, fmt.Errorf("notify: find group channel: %w", err)
		}
	}
	if l.ChannelID != nil {
		ch, err := lockForUpdate(ctx, q, a, *l.ChannelID, false)
		if err != nil {
			return Channel{}, err
		}
		if ch.Type != TypeTelegramBot {
			return Channel{}, ErrChannelNotFound
		}
		if err := q.RelinkGroupChannel(ctx, notifydb.RelinkGroupChannelParams{TenantID: a.TenantID, ID: ch.ID, TelegramChatID: &l.ChatID, TelegramBotID: &l.BotID}); err != nil {
			return Channel{}, fmt.Errorf("notify: relink group: %w", err)
		}
		if err := s.audit(ctx, tx, a, ActionChannelUpdated, ch.ID, map[string]any{"fields": []string{"chatId"}}); err != nil {
			return Channel{}, err
		}
		return get(ctx, q, a.TenantID, ch.ID)
	}
	if err := plans.CheckCreate(ctx, tx, a.TenantID, plans.ResourceChannel); err != nil {
		return Channel{}, err
	}
	name, msg := ValidateChannelName(l.Title)
	if msg != "" {
		name = "Telegram group"
	}
	id := uuidv7.New()
	if err := q.InsertChannel(ctx, notifydb.InsertChannelParams{
		ID: id, TenantID: a.TenantID, Type: TypeTelegramBot, Name: name, ProjectID: l.ProjectID,
		TelegramChatID: &l.ChatID, TelegramBotID: &l.BotID, Events: DefaultEvents, Mention: []string{},
	}); err != nil {
		return Channel{}, fmt.Errorf("notify: insert channel: %w", err)
	}
	if err := s.audit(ctx, tx, a, ActionChannelCreated, id, map[string]any{"type": TypeTelegramBot, "project": projectMeta(l.ProjectID)}); err != nil {
		return Channel{}, err
	}
	return get(ctx, q, a.TenantID, id)
}

// MoveGroup stores the new chat id of a linked group. tx is a tenant transaction (jobs).
func (s *Service) MoveGroup(ctx context.Context, tx pgx.Tx, tenantID, channelID uuid.UUID, from, to string) error {
	if _, err := tx.Exec(ctx, `UPDATE notification_channels SET telegram_chat_id = $4
		WHERE tenant_id = $1 AND id = $2 AND type = 'telegram_bot' AND telegram_chat_id = $3`, tenantID, channelID, from, to); err != nil {
		return fmt.Errorf("notify: move group: %w", err)
	}
	return nil
}
