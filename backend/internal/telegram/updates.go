package telegram

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/audit"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/entitlements"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/telegram/telegramdb"
)

// The parts of an update the bot uses.
type update struct {
	ID      int64    `json:"update_id"`
	Message *message `json:"message"`
	Press   *press   `json:"callback_query"`
}

type sender struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
}

type chat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type message struct {
	ID         int64    `json:"message_id"`
	Date       int64    `json:"date"`
	From       *sender  `json:"from"`
	SenderChat *chat    `json:"sender_chat"`
	Chat       chat     `json:"chat"`
	Text       string   `json:"text"`
	ReplyTo    *message `json:"reply_to_message"`
	Markup     keyboard `json:"reply_markup"`
}

type keyboard struct {
	Rows [][]notify.TelegramButton `json:"inline_keyboard"`
}

type press struct {
	ID      string   `json:"id"`
	From    sender   `json:"from"`
	Message *message `json:"message"`
	Data    string   `json:"data"`
}

func (c chat) private() bool { return c.Type == "private" }
func (c chat) group() bool   { return c.Type == "group" || c.Type == "supergroup" }
func (c chat) id() string    { return strconv.FormatInt(c.ID, 10) }

const (
	textUnlinked = "Your Telegram account is not linked to Proreta. Sign in to Proreta, open your profile and press Connect Telegram."
	textNoRights = "You cannot do this. The incident does not exist, or your role in Proreta does not allow it."
	textBadCode  = "This code is wrong, used or expired. Make a new one in Proreta: a code works once, for 10 minutes."
	textTooMany  = "Too many wrong codes. Try again in 15 minutes."
	textFeature  = "The plan of this organization does not include incident management."
	textPrivate  = "Send this command to me in a private chat."
	textHelp     = "/incidents shows the open incidents.\n/oncall shows who is on call.\n/page with a reason sends a message to the person on call.\n\nTo link a group, make a code in Proreta: Notification channels, Link a Telegram group."
)

// asks returns the account that asks the bot for something with u; false when nobody does.
func asks(bot notify.Bot, u update) (from int64, ok bool) {
	switch {
	case u.Press != nil:
		return u.Press.From.ID, true
	case u.Message == nil || u.Message.From == nil || u.Message.From.IsBot && u.Message.SenderChat == nil:
		return 0, false
	}
	// Else the talk of a group, and the commands of its other bots.
	cmd, _, _ := command(u.Message.Text, bot.Username)
	return u.Message.From.ID, u.Message.Chat.private() || slices.Contains([]string{"start", "link", "incidents", "oncall", "page"}, cmd)
}

// admit reports whether to handle u, and counts it once, however often it is tried after that. A
// request over the limit gets an answer.
func (s *Service) admit(ctx context.Context, bot notify.Bot, u update) bool {
	from, ok := asks(bot, u)
	if !ok {
		return false
	}
	key := strconv.FormatInt(from, 10)
	if ok, _ := s.requests.Reserve(key); ok {
		return true
	}
	if ok, _ := s.refusals.Reserve(key); ok {
		s.tell(ctx, bot, u, "Too many requests. I did not do this one. Try again in a minute.")
	}
	return false
}

// handle does what one update asks for. An error means nothing is known to be done, and the
// update is handled again: everything here can run twice.
func (s *Service) handle(ctx context.Context, bot notify.Bot, u update) error {
	ctx, _ = logging.WithFields(ctx)
	logging.SetVia(ctx, "telegram")
	switch {
	case u.Press != nil:
		return s.press(ctx, bot, *u.Press)
	case u.Message != nil && u.Message.From != nil:
		m := *u.Message
		cmd, arg, _ := command(m.Text, bot.Username)
		return s.message(ctx, bot, m, cmd, arg)
	}
	return nil
}

// command splits "/name@bot argument". False: no command, or one for another bot.
func command(text, username string) (name, arg string, ok bool) {
	if !strings.HasPrefix(text, "/") {
		return "", "", false
	}
	head, arg, _ := strings.Cut(strings.ReplaceAll(text, "\n", " "), " ")
	name, to, addressed := strings.Cut(strings.ToLower(head[1:]), "@")
	if addressed && to != strings.ToLower(username) {
		return "", "", false
	}
	return name, strings.TrimSpace(arg), true
}

func (s *Service) message(ctx context.Context, bot notify.Bot, m message, cmd, arg string) error {
	switch {
	case m.Chat.private() && cmd == "start" && arg != "":
		return s.linkAccount(ctx, bot, m, arg)
	case m.Chat.private() && cmd == "incidents":
		return s.listIncidents(ctx, bot, m)
	case m.Chat.private() && cmd == "oncall":
		return s.showOnCall(ctx, bot, m)
	case m.Chat.private() && cmd == "page":
		return s.askPage(ctx, bot, m, arg)
	case m.Chat.private():
		s.reply(ctx, bot, m.Chat, textHelp, nil)
	case m.Chat.group() && (cmd == "start" || cmd == "link") && arg != "":
		return s.linkGroup(ctx, bot, m, arg)
	case m.Chat.group() && cmd == "link":
		s.reply(ctx, bot, m.Chat, textHelp, nil)
	case m.Chat.group() && (cmd == "incidents" || cmd == "oncall" || cmd == "page"):
		s.reply(ctx, bot, m.Chat, textPrivate, nil)
	}
	return nil
}

// reply sends text (Telegram HTML). What it answers is done already, so a failure is only logged.
func (s *Service) reply(ctx context.Context, bot notify.Bot, to chat, text string, buttons [][]notify.TelegramButton) {
	if _, err := s.API.SendMessage(ctx, bot.Token, notify.TelegramText{ChatID: to.id(), Text: text, Buttons: buttons}); err != nil {
		s.Log.WarnContext(ctx, "telegram answer not sent", "error", err)
	}
}

// apologize tells the person that an update is given up.
func (s *Service) apologize(ctx context.Context, bot notify.Bot, u update) {
	s.tell(ctx, bot, u, "Proreta could not do this. Nothing may have changed: check it in Proreta, or try again.")
}

// tell answers an update that is not handled.
func (s *Service) tell(ctx context.Context, bot notify.Bot, u update, text string) {
	if u.Press != nil {
		if err := s.API.AnswerPress(ctx, bot.Token, u.Press.ID, text, true); err != nil {
			s.Log.WarnContext(ctx, "telegram press not answered", "error", err)
		}
	} else if u.Message != nil {
		s.reply(ctx, bot, u.Message.Chat, text, nil)
	}
}

// guess counts a wrong code of a Telegram account and returns what to answer.
func (s *Service) guess(from int64) string {
	if ok, _ := s.badCodes.Reserve(strconv.FormatInt(from, 10)); !ok {
		return textTooMany
	}
	return textBadCode
}

// blocked reports whether the account sent too many wrong codes, without counting an attempt.
func (s *Service) blocked(from int64) bool {
	key := strconv.FormatInt(from, 10)
	ok, _ := s.badCodes.Reserve(key)
	if ok {
		s.badCodes.Refund(key)
	}
	return !ok
}

// errTaken: the Telegram account belongs to another active user.
var errTaken = errors.New("telegram: account belongs to another user")

// linkAccount links the sender to the user who made the code.
func (s *Service) linkAccount(ctx context.Context, bot notify.Bot, m message, code string) error {
	if s.blocked(m.From.ID) {
		s.reply(ctx, bot, m.Chat, textTooMany, nil)
		return nil
	}
	now := s.Clock.Now().UTC()
	var label string
	err := db.WithTx(ctx, s.Pool, func(tx pgx.Tx) error {
		q := telegramdb.New(tx)
		if err := q.LockCodeOwner(ctx, hashCode(code)); err != nil {
			return fmt.Errorf("telegram: lock user: %w", err)
		}
		user, err := q.TakeAccountCode(ctx, telegramdb.TakeAccountCodeParams{CodeHash: hashCode(code), Now: now})
		if err != nil {
			return err
		}
		// Else a link of somebody else, pressed by mistake, would take the account from its user.
		taken, err := q.TelegramIDTaken(ctx, telegramdb.TelegramIDTakenParams{TelegramUserID: m.From.ID, UserID: user})
		if err != nil {
			return fmt.Errorf("telegram: check account: %w", err)
		}
		if taken {
			return errTaken
		}
		earlier, err := q.ReleaseTelegramID(ctx, telegramdb.ReleaseTelegramIDParams{TelegramUserID: m.From.ID, UserID: user})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("telegram: release account: %w", err)
		}
		moved := err == nil
		if err := q.PutAccount(ctx, telegramdb.PutAccountParams{UserID: user, TelegramUserID: m.From.ID, BotID: bot.ID, Name: senderName(*m.From), LinkedAt: now}); err != nil {
			return fmt.Errorf("telegram: link account: %w", err)
		}
		if label, err = q.UserLabel(ctx, user); err != nil {
			return fmt.Errorf("telegram: label: %w", err)
		}
		if moved {
			if err := s.auditAccount(ctx, tx, earlier, ActionAccountUnlinked, map[string]any{"reason": "linked_to_another_user"}); err != nil {
				return err
			}
		}
		return s.auditAccount(ctx, tx, user, ActionAccountLinked, nil)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.reply(ctx, bot, m.Chat, s.guess(m.From.ID), nil)
		return nil
	}
	if errors.Is(err, errTaken) { // the code stays usable
		s.reply(ctx, bot, m.Chat, "This Telegram account is linked to another Proreta account, so I changed nothing. "+
			"To move it, sign in to that Proreta account, open the profile and press Disconnect Telegram. Then press Connect Telegram in the other one.", nil)
		return nil
	}
	if err != nil {
		return err
	}
	s.reply(ctx, bot, m.Chat, "This Telegram account is now linked to the Proreta account <b>"+notify.Escape(label)+"</b>. "+
		"If this is not your account, open your own profile in Proreta and press Connect Telegram.\n\n"+textHelp, nil)
	return nil
}

// auditAccount writes the audit row into the organization the user would sign in to, if any.
func (s *Service) auditAccount(ctx context.Context, tx pgx.Tx, user uuid.UUID, action string, meta map[string]any) error {
	var tenant *uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT auth_login_tenant($1)`, user).Scan(&tenant); err != nil {
		return fmt.Errorf("telegram: find organization: %w", err)
	}
	if tenant == nil {
		return nil
	}
	if err := db.SetTenant(ctx, tx, *tenant); err != nil {
		return err
	}
	return audit.Record(ctx, tx, audit.Entry{TenantID: *tenant, ActorUserID: &user, Action: action, EntityType: "user", EntityID: user.String(), Metadata: meta})
}

func senderName(f sender) string {
	r := []rune(strings.TrimSpace(f.FirstName + " " + f.LastName))
	return string(r[:min(len(r), 128)])
}

// linkGroup links the group the code was sent in. Only the person who made the code can use it, and
// only while they may still manage the channel.
func (s *Service) linkGroup(ctx context.Context, bot notify.Bot, m message, code string) error {
	say := func(text string) error { s.reply(ctx, bot, m.Chat, text, nil); return nil }
	if m.SenderChat != nil {
		return say("I cannot see who you are, because you write as an anonymous administrator. Turn that off for a moment and send the code again.")
	}
	if s.blocked(m.From.ID) {
		return say(textTooMany)
	}
	raw, err := base64.RawURLEncoding.DecodeString(code)
	if err != nil || len(raw) != 16+groupCodeBytes {
		return say(s.guess(m.From.ID))
	}
	p, err := s.person(ctx, bot, m.From.ID)
	if errors.Is(err, errUnlinked) {
		return say(textUnlinked)
	}
	if err != nil {
		return err
	}
	tenant := uuid.UUID(raw[:16])
	mem, err := s.member(ctx, p, tenant)
	if errors.Is(err, auth.ErrUnauthenticated) {
		return say(s.guess(m.From.ID))
	}
	if err != nil {
		return err
	}
	var ch notify.Channel
	err = db.WithTenantTx(ctx, s.Pool, tenant, func(tx pgx.Tx) error {
		c, err := telegramdb.New(tx).TakeGroupCode(ctx, telegramdb.TakeGroupCodeParams{TenantID: tenant, CodeHash: hashCode(code), UserID: p.id, Now: s.Clock.Now().UTC()})
		if err != nil {
			return err
		}
		ch, err = s.Channels.LinkGroup(ctx, tx, mem.channels(), notify.GroupLink{BotID: bot.ID, ChatID: m.Chat.id(), Title: cutRunes(m.Chat.Title, notify.MaxChannelNameRunes), ProjectID: c.ProjectID, ChannelID: c.ChannelID})
		return err
	})
	var limit *plans.LimitError
	var invalid *validation.Error // the project is gone, or the person does not see it any more
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return say(s.guess(m.From.ID))
	case errors.As(err, &limit):
		return say("This organization has all the alert channels that its plan allows.")
	case errors.Is(err, authz.ErrForbidden), errors.Is(err, authz.ErrProjectForbidden), errors.Is(err, notify.ErrChannelNotFound), errors.As(err, &invalid):
		return say("Your role in Proreta does not allow you to link a group here.")
	case err != nil:
		return err
	}
	return say("This group is now linked to Proreta as the channel <b>" + notify.Escape(ch.Name) + "</b>. Monitors that use the channel post here. " +
		"Everybody in the group reads the messages. Only people with a role in Proreta can acknowledge an incident.")
}

func cutRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	return string(r[:min(len(r), n)])
}

// Button data: a letter for what to do, then ids of 22 characters. Telegram allows 64 bytes.
const pressAcknowledge = "a"

// AcknowledgeButton is the button that acknowledges an incident. What it carries is a hint: a press
// checks the person, the organization, the role and the incident.
func AcknowledgeButton(text string, tenantID, incidentID uuid.UUID) notify.TelegramButton {
	return notify.TelegramButton{Text: text, Data: buttonData(pressAcknowledge, tenantID, incidentID)}
}

func buttonData(action string, ids ...uuid.UUID) string {
	parts := []string{action}
	for _, id := range ids {
		parts = append(parts, base64.RawURLEncoding.EncodeToString(id[:]))
	}
	return strings.Join(parts, ":")
}

func parseButton(data string) (action string, ids []uuid.UUID, ok bool) {
	parts := strings.Split(data, ":")
	for _, p := range parts[1:] {
		raw, err := base64.RawURLEncoding.DecodeString(p)
		if err != nil || len(raw) != 16 {
			return "", nil, false
		}
		ids = append(ids, uuid.UUID(raw))
	}
	return parts[0], ids, true
}

func (s *Service) press(ctx context.Context, bot notify.Bot, p press) error {
	text, alert, done := "This button does not work any more.", true, false
	action, ids, ok := parseButton(p.Data)
	if ok && len(ids) == 2 {
		var err error
		switch action {
		case pressAcknowledge:
			text, alert, done, err = s.acknowledge(ctx, bot, p.From.ID, ids[0], ids[1])
		case pressPageAnswer:
			text, alert, done, err = s.answerPage(ctx, bot, p.From.ID, ids[0], ids[1])
		case pressPageProject, pressPageNew, pressPageIncident:
			text, alert, done, err = s.pressPage(ctx, bot, p, action, ids[0], ids[1])
		}
		if err != nil {
			return err
		}
	}
	// Telegram refuses the answer to an old press; the press itself is done.
	if err := s.API.AnswerPress(ctx, bot.Token, p.ID, text, alert); err != nil {
		s.Log.WarnContext(ctx, "telegram press not answered", "error", err)
	}
	if done {
		s.dropButton(ctx, bot, p)
	}
	return nil
}

// dropButton removes the pressed button and leaves the others. jobs removes the button from every other
// message about the incident.
func (s *Service) dropButton(ctx context.Context, bot notify.Bot, p press) {
	if p.Message == nil || len(p.Message.Markup.Rows) == 0 {
		return
	}
	var rows [][]notify.TelegramButton
	for _, row := range p.Message.Markup.Rows {
		row = slices.DeleteFunc(slices.Clone(row), func(b notify.TelegramButton) bool { return b.Data == p.Data || b.Data == "" })
		if len(row) > 0 {
			rows = append(rows, row)
		}
	}
	if err := s.API.SetButtons(ctx, bot.Token, p.Message.Chat.id(), p.Message.ID, rows); err != nil {
		s.Log.InfoContext(ctx, "telegram button not removed", "error", err)
	}
}

// dropButtons removes all buttons of the message of p.
func (s *Service) dropButtons(ctx context.Context, bot notify.Bot, p press) {
	if err := s.API.SetButtons(ctx, bot.Token, p.Message.Chat.id(), p.Message.ID, nil); err != nil {
		s.Log.InfoContext(ctx, "telegram buttons not removed", "error", err)
	}
}

// acknowledge acknowledges an incident for the person who pressed. done: the button has no use any
// more.
func (s *Service) acknowledge(ctx context.Context, bot notify.Bot, from int64, tenant, incident uuid.UUID) (text string, alert, done bool, _ error) {
	p, err := s.person(ctx, bot, from)
	if errors.Is(err, errUnlinked) {
		return textUnlinked, true, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	m, err := s.member(ctx, p, tenant)
	if errors.Is(err, auth.ErrUnauthenticated) {
		return textNoRights, true, false, nil
	}
	if err != nil {
		return "", false, false, err
	}
	logging.SetTenantID(ctx, tenant.String())
	if ok, err := s.Entitlements.Has(ctx, tenant, entitlements.IncidentManagement); err != nil {
		return "", false, false, err
	} else if !ok {
		return textFeature, true, false, nil
	}
	before, err := s.Incidents.Get(ctx, m.incidents(), incident)
	var after incidents.Incident
	if err == nil {
		after, err = s.Incidents.Acknowledge(ctx, m.incidents(), incident)
	}
	switch {
	case errors.Is(err, incidents.ErrNotFound), errors.Is(err, authz.ErrProjectForbidden), errors.Is(err, authz.ErrForbidden):
		return textNoRights, true, false, nil
	case errors.Is(err, incidents.ErrLimit):
		return "The timeline of this incident is full. Acknowledge it in Proreta.", true, false, nil
	case err != nil:
		return "", false, false, err
	case after.AcknowledgedAt == nil:
		return "This incident is already resolved.", false, true, nil
	case before.AcknowledgedAt != nil:
		return "This incident is already acknowledged.", false, true, nil
	}
	return "You acknowledged the incident.", false, true, nil
}

const (
	// listedIncidents bounds the private list; maxListTitle keeps it under Telegram's 4096 characters.
	listedIncidents = 10
	maxListTitle    = 120
)

// listIncidents answers with the open incidents of every organization of the person.
func (s *Service) listIncidents(ctx context.Context, bot notify.Bot, m message) error {
	p, err := s.person(ctx, bot, m.From.ID)
	if errors.Is(err, errUnlinked) {
		s.reply(ctx, bot, m.Chat, textUnlinked, nil)
		return nil
	}
	if err != nil {
		return err
	}
	orgs, err := s.Auth.Organizations(ctx, p.id)
	if err != nil {
		return err
	}
	var b strings.Builder
	var buttons [][]notify.TelegramButton
	shown, more, secret := 0, false, 0
	for _, o := range orgs {
		mem, err := s.member(ctx, p, o.Tenant.ID)
		if errors.Is(err, auth.ErrUnauthenticated) {
			continue
		}
		if err != nil {
			return err
		}
		if ok, err := s.Entitlements.Has(ctx, o.Tenant.ID, entitlements.IncidentManagement); err != nil {
			return err
		} else if !ok {
			continue
		}
		list, next, err := s.Incidents.List(ctx, mem.incidents(), incidents.ListFilter{Open: true})
		if err != nil {
			return err
		}
		more = more || next != ""
		named := false
		for _, in := range list {
			if in.Visibility != incidents.VisibilityTenant || in.Source == incidents.SourceSecurity {
				secret++
				continue
			}
			if shown == listedIncidents {
				more = true
				break
			}
			if in, err = s.Incidents.Get(ctx, mem.incidents(), in.ID); errors.Is(err, incidents.ErrNotFound) {
				continue
			} else if err != nil {
				return err
			}
			if !named && len(orgs) > 1 {
				b.WriteString("\n<b>" + notify.Escape(o.Tenant.Name) + "</b>")
				named = true
			}
			shown++
			name := incidentName(in)
			fmt.Fprintf(&b, "\n%d. <a href=\"%s\">%s</a>, since %s UTC", shown, notify.IncidentURL(s.PublicURL, in.ID), notify.Escape(name), in.StartedAt.UTC().Format("2006-01-02 15:04"))
			if in.AcknowledgedAt != nil {
				b.WriteString(", acknowledged")
			} else if mem.access.HoldsAnywhereIncident("incident.update") {
				buttons = append(buttons, []notify.TelegramButton{AcknowledgeButton("Acknowledge "+strconv.Itoa(shown)+". "+cutRunes(name, 30), o.Tenant.ID, in.ID)})
			}
		}
	}
	text := "Open incidents:" + b.String()
	if shown == 0 {
		text = "No open incidents."
	}
	if more {
		text += "\n\nThere are more. Open Proreta to see all of them."
	}
	if secret > 0 {
		text += fmt.Sprintf("\n\nNot shown here: %d restricted or security incidents. Open Proreta to see them.", secret)
	}
	s.reply(ctx, bot, m.Chat, text, buttons)
	return nil
}

func incidentName(in incidents.Incident) string {
	name := in.Title
	switch {
	case name != "":
	case len(in.Refs.Monitors) > 0:
		name = in.Refs.Monitors[0].Name + " is down"
	case in.SpeculaID != nil:
		name = "A Specula is offline"
	default:
		name = "Incident"
	}
	return cutRunes(name, maxListTitle)
}

func parseUpdate(raw json.RawMessage) (id int64, u update, err error) {
	var head struct {
		ID int64 `json:"update_id"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return 0, update{}, err
	}
	err = json.Unmarshal(raw, &u)
	return head.ID, u, err
}
