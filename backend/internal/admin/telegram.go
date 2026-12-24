package admin

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Audit actions of the Telegram bot; the database functions write the rows. Their metadata names the bot,
// never the token.
const (
	ActionTelegramBotUpdated = "admin.telegram_bot.updated"
	ActionTelegramBotRemoved = "admin.telegram_bot.removed"
)

// TelegramBot is the bot of the installation as the panel shows it, without its token.
type TelegramBot struct {
	ID         int64
	Username   string
	LastReadAt *time.Time
	// Error is the kind of the last failed read, nil when it worked.
	Error     *string
	UpdatedAt time.Time
}

// TelegramBot returns the bot, or nil when none is set.
func (s *Service) TelegramBot(ctx context.Context, actor Actor) (*TelegramBot, error) {
	var b TelegramBot
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT bot_id, username, last_read_at, last_error, updated_at FROM admin_telegram_bot_get($1)`, actor.UserID).
			Scan(&b.ID, &b.Username, &b.LastReadAt, &b.Error, &b.UpdatedAt)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, mapError("get telegram bot", err)
	}
	return &b, nil
}

// SetTelegramBot asks Telegram for the bot of token and stores both.
func (s *Service) SetTelegramBot(ctx context.Context, actor Actor, token string) (*TelegramBot, error) {
	// Checked before Telegram is asked; the database function checks it again.
	if ok, err := s.auth.IsPlatformAdmin(ctx, actor.UserID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}
	invalid := func(msg string) error {
		return &validation.Error{Fields: []validation.FieldError{{Field: "token", Message: msg}}}
	}
	if msg := notify.ValidateBotToken(token); msg != "" {
		return nil, invalid(msg)
	}
	info, err := s.channels.CheckBotToken(ctx, token)
	var se *notify.SendError
	if errors.As(err, &se) && se.Kind == notify.KindBadToken {
		return nil, invalid("Telegram does not know this token")
	}
	if err != nil {
		return nil, err
	}
	sealed, err := s.channels.SealBotToken(token)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `SELECT admin_telegram_bot_set($1, $2, $3, $4, $5, $6)`, actor.UserID, sealed, info.ID, info.Username, uuidv7.New(), actor.ip())
		return err
	})
	if err != nil {
		return nil, mapError("set telegram bot", err)
	}
	s.recorded(ctx, ActionTelegramBotUpdated, "username", info.Username)
	return s.TelegramBot(ctx, actor)
}

// DeleteTelegramBot erases the bot and its token.
func (s *Service) DeleteTelegramBot(ctx context.Context, actor Actor) error {
	var removed bool
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT admin_telegram_bot_clear($1, $2, $3)`, actor.UserID, uuidv7.New(), actor.ip()).Scan(&removed)
	})
	if err != nil {
		return mapError("remove telegram bot", err)
	}
	if removed {
		s.recorded(ctx, ActionTelegramBotRemoved)
	}
	return nil
}

// TestTelegramBot asks Telegram for the bot and sends a test message to chatID, when it is not empty.
func (s *Service) TestTelegramBot(ctx context.Context, actor Actor, chatID string) (username string, err error) {
	if ok, err := s.auth.IsPlatformAdmin(ctx, actor.UserID); err != nil {
		return "", err
	} else if !ok {
		return "", ErrForbidden
	}
	return s.channels.TestBot(ctx, chatID)
}
