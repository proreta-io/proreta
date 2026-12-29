// Package telegram is the Telegram bot of the installation: it links the Telegram accounts of users
// and the groups of organizations, reads what people send to the bot and answers. It owns
// telegram_accounts, telegram_account_codes, telegram_group_codes and telegram_messages; the bot
// itself, its token and the calls of the Bot API belong to notify.
//
// A chat gives no rights. The numeric id of the sender finds the user, and every command and
// every press resolves the organization and the roles again.
package telegram

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/audit"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/entitlements"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/pages"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/projects"
	"github.com/proreta-io/proreta/backend/internal/telegram/telegramdb"
)

// Audit actions. Their metadata holds neither a code nor a Telegram name.
const (
	ActionAccountLinked   = "account.telegram_linked"
	ActionAccountUnlinked = "account.telegram_unlinked"
)

const (
	// CodeTTL is how long a code of an account or a group works.
	CodeTTL = 10 * time.Minute
	// codeBytes is the random part of a code; a group code has the organization in front of it.
	accountCodeBytes = 32
	groupCodeBytes   = 24
	// wrongCodes of one Telegram account are answered in wrongCodeWindow.
	wrongCodes      = 5
	wrongCodeWindow = 15 * time.Minute
	// perMinute bounds what one Telegram account can make the bot do.
	perMinute = 30
)

// Deps are the collaborators of the Service.
type Deps struct {
	Pool         *db.Pool
	Auth         *auth.Service
	Projects     *projects.Service
	Incidents    *incidents.Manager
	Pages        *pages.Service
	OnCall       *oncall.Service
	Channels     *notify.Service
	Entitlements *entitlements.Service
	API          *notify.TelegramNotifier
	// PublicURL is PRORETA_PUBLIC_URL without a trailing slash.
	PublicURL string
	Log       *slog.Logger
	Clock     clock.Clock
}

// Service links accounts and groups and answers the bot's updates.
type Service struct {
	Deps
	badCodes *auth.Limiter
	requests *auth.Limiter
	refusals *auth.Limiter
}

// NewService returns a Service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	return &Service{Deps: d,
		badCodes: auth.NewLimiter(wrongCodes, wrongCodeWindow, 10_000, d.Clock),
		requests: auth.NewLimiter(perMinute, time.Minute, 10_000, d.Clock),
		// One answer a minute, so a flood does not keep the bot busy with refusals.
		refusals: auth.NewLimiter(1, time.Minute, 10_000, d.Clock)}
}

// Account is the state of a user's link.
type Account struct {
	// BotUsername is empty while the installation has no bot.
	BotUsername string
	Linked      bool
	// Active is false when the account is linked with another bot than the current one.
	Active   bool
	Name     string
	LinkedAt time.Time
	// ChatID is the private chat with the user (the Telegram id of the user).
	ChatID int64
}

// Account returns the link of a user.
func (s *Service) Account(ctx context.Context, userID uuid.UUID) (Account, error) {
	var out Account
	err := db.WithTx(ctx, s.Pool, func(tx pgx.Tx) error {
		bot, err := s.Channels.Bot(ctx, tx)
		if err != nil && !errors.Is(err, notify.ErrNoBot) {
			return err
		}
		out.BotUsername = bot.Username
		a, err := telegramdb.New(tx).GetAccount(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("telegram: account: %w", err)
		}
		out.Linked, out.Active, out.Name, out.LinkedAt, out.ChatID = true, a.BotID == bot.ID, a.Name, a.LinkedAt, a.TelegramUserID
		return nil
	})
	return out, err
}

// LinkedMembers returns the members of the organization the bot can write to. bot is false while the
// installation has none.
func (s *Service) LinkedMembers(ctx context.Context, tenantID uuid.UUID) (ids []uuid.UUID, bot bool, err error) {
	err = db.WithTenantTx(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		b, err := s.Channels.Bot(ctx, tx)
		if errors.Is(err, notify.ErrNoBot) {
			return nil
		}
		if err != nil {
			return err
		}
		bot = true
		if ids, err = telegramdb.New(tx).LinkedMembers(ctx, telegramdb.LinkedMembersParams{TenantID: tenantID, BotID: b.ID}); err != nil {
			return fmt.Errorf("telegram: linked members: %w", err)
		}
		return nil
	})
	return ids, bot, err
}

// Code is a one-time code.
type Code struct {
	// URL opens Telegram and sends the code to the bot.
	URL string
	// Command is what a person can type instead (groups only).
	Command   string
	ExpiresAt time.Time
}

// NewAccountCode makes the code that links the Telegram account that sends it to the user. An
// earlier code of the user stops working.
func (s *Service) NewAccountCode(ctx context.Context, userID uuid.UUID) (Code, error) {
	code, hash := newCode(nil, accountCodeBytes)
	expires := s.Clock.Now().Add(CodeTTL).UTC()
	var bot notify.Bot
	err := db.WithTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		if bot, err = s.Channels.Bot(ctx, tx); err != nil {
			return err
		}
		return telegramdb.New(tx).PutAccountCode(ctx, telegramdb.PutAccountCodeParams{UserID: userID, CodeHash: hash, ExpiresAt: expires})
	})
	if err != nil {
		return Code{}, fmt.Errorf("telegram: account code: %w", err)
	}
	return Code{URL: "https://t.me/" + bot.Username + "?start=" + code, ExpiresAt: expires}, nil
}

// Unlink removes the link of the user and an open code; it is no error when there is none.
func (s *Service) Unlink(ctx context.Context, p auth.Principal, ip netip.Addr) error {
	return db.WithTenantTx(ctx, s.Pool, p.TenantID, func(tx pgx.Tx) error {
		q := telegramdb.New(tx)
		if err := q.DeleteAccountCode(ctx, p.UserID); err != nil {
			return fmt.Errorf("telegram: unlink: %w", err)
		}
		n, err := q.DeleteAccount(ctx, p.UserID)
		if err != nil {
			return fmt.Errorf("telegram: unlink: %w", err)
		}
		if n == 0 {
			return nil
		}
		return audit.Record(ctx, tx, audit.Entry{TenantID: p.TenantID, ActorUserID: &p.UserID, Action: ActionAccountUnlinked,
			EntityType: "user", EntityID: p.UserID.String(), IP: ip})
	})
}

// GroupTarget is what a group is linked to: an existing channel, a project or the organization.
type GroupTarget struct {
	ChannelID        *uuid.UUID
	ProjectID        *uuid.UUID
	OrganizationWide bool
}

// NewGroupCode makes the code that links the group it is sent in. An earlier code of the person in
// this organization stops working.
func (s *Service) NewGroupCode(ctx context.Context, a notify.Actor, t GroupTarget) (Code, error) {
	code, hash := newCode(a.TenantID[:], groupCodeBytes)
	now := s.Clock.Now().UTC()
	expires := now.Add(CodeTTL)
	var bot notify.Bot
	err := db.WithTenantTx(ctx, s.Pool, a.TenantID, func(tx pgx.Tx) error {
		project, err := s.Channels.CheckGroupLink(ctx, tx, a, t.ProjectID, t.ChannelID, t.OrganizationWide)
		if err != nil {
			return err
		}
		if bot, err = s.Channels.Bot(ctx, tx); err != nil {
			return err
		}
		q := telegramdb.New(tx)
		if err := q.DropGroupCodes(ctx, telegramdb.DropGroupCodesParams{TenantID: a.TenantID, UserID: a.UserID, Now: now}); err != nil {
			return fmt.Errorf("telegram: group code: %w", err)
		}
		if err := q.InsertGroupCode(ctx, telegramdb.InsertGroupCodeParams{TenantID: a.TenantID, CodeHash: hash, UserID: a.UserID,
			ProjectID: project, ChannelID: t.ChannelID, ExpiresAt: expires}); err != nil {
			return fmt.Errorf("telegram: group code: %w", err)
		}
		return nil
	})
	if err != nil {
		return Code{}, err
	}
	return Code{URL: "https://t.me/" + bot.Username + "?startgroup=" + code, Command: "/link@" + bot.Username + " " + code, ExpiresAt: expires}, nil
}

// newCode returns prefix and n random bytes in the alphabet of a Telegram start parameter (at most
// 64 characters), and the hash to store.
func newCode(prefix []byte, n int) (code string, hash []byte) {
	raw := make([]byte, len(prefix)+n)
	copy(raw, prefix)
	_, _ = rand.Read(raw[len(prefix):]) // never fails
	code = base64.RawURLEncoding.EncodeToString(raw)
	return code, hashCode(code)
}

func hashCode(code string) []byte {
	h := sha256.Sum256([]byte(code))
	return h[:]
}

// person is the user behind the sender of an update.
type person struct {
	id uuid.UUID
}

// errUnlinked: the Telegram account belongs to no active user.
var errUnlinked = errors.New("telegram: account is not linked")

func (s *Service) person(ctx context.Context, bot notify.Bot, telegramID int64) (person, error) {
	var out person
	err := db.WithTx(ctx, s.Pool, func(tx pgx.Tx) error {
		id, err := telegramdb.New(tx).PersonByTelegramID(ctx, telegramdb.PersonByTelegramIDParams{TelegramUserID: telegramID, BotID: bot.ID})
		out = person{id: id}
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return person{}, errUnlinked
	}
	if err != nil {
		return person{}, fmt.Errorf("telegram: person: %w", err)
	}
	return out, nil
}

// member is a person inside one organization, with the roles of this moment.
type member struct {
	principal auth.Principal
	access    authz.Actor
}

// member resolves the person in an organization; auth.ErrUnauthenticated when they are not (or no
// longer) an active member of an active organization.
func (s *Service) member(ctx context.Context, p person, tenantID uuid.UUID) (member, error) {
	pr, err := s.Auth.MemberPrincipal(ctx, p.id, tenantID)
	if err != nil {
		return member{}, err
	}
	m := member{principal: pr, access: authz.Actor{UserID: p.id, Role: authz.Role(pr.Role), IncidentAccess: pr.IncidentAccess, SecurityAccess: pr.SecurityAccess}}
	m.access.Projects, err = s.Projects.Access(ctx, tenantID, p.id)
	return m, err
}

func (m member) incidents() incidents.Actor {
	return incidents.Actor{TenantID: m.principal.TenantID, UserID: m.principal.UserID, Access: m.access}
}

func (m member) channels() notify.Actor {
	return notify.Actor{TenantID: m.principal.TenantID, UserID: m.principal.UserID, Access: m.access}
}

// SentMessage is a message of the bot about an incident.
type SentMessage struct {
	TenantID, IncidentID uuid.UUID
	ChannelID            *uuid.UUID
	// PageID is set for a message to a paged person.
	PageID    *uuid.UUID
	BotID     int64
	ChatID    string
	MessageID int64
	HasButton bool
}

// RecordMessage stores m in the caller's tenant transaction, so its button is removed later and the next
// message about the incident answers it.
func RecordMessage(ctx context.Context, tx pgx.Tx, m SentMessage) error {
	err := telegramdb.New(tx).InsertMessage(ctx, telegramdb.InsertMessageParams{TenantID: m.TenantID, ID: uuidv7.New(), BotID: m.BotID,
		ChatID: m.ChatID, MessageID: m.MessageID, ChannelID: m.ChannelID, IncidentID: m.IncidentID, PageID: m.PageID, HasButton: m.HasButton})
	if err != nil {
		return fmt.Errorf("telegram: record message: %w", err)
	}
	return nil
}

// LastMessage returns the latest recorded message about an incident in a linked group, 0 for none.
func LastMessage(ctx context.Context, tx pgx.Tx, tenantID, incidentID, channelID uuid.UUID, botID int64, chatID string) (int64, error) {
	id, err := telegramdb.New(tx).LastMessage(ctx, telegramdb.LastMessageParams{TenantID: tenantID, IncidentID: incidentID, ChannelID: &channelID, BotID: botID, ChatID: chatID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("telegram: last message: %w", err)
	}
	return id, nil
}
