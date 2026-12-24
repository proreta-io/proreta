package telegram

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/entitlements"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/pages"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/projects"
)

// Button data of a page. The question of the bot answers the /page command, so a press brings the
// command back (reply_to_message) with the reason and the id that makes the page unique.
const (
	pressPageProject  = "j" // organization, project: ask what the page is about
	pressPageNew      = "n" // organization, project: page about a new incident
	pressPageIncident = "e" // organization, incident: page about an open incident
	pressPageAnswer   = "p" // organization, page: the paged person acknowledges
)

const (
	// A command that waited longer (the bot was off) is not carried out: the need may be over.
	pageCommandAge = 5 * time.Minute
	pageQuestion   = 15 * time.Minute
	// offeredIncidents and offeredProjects bound the buttons of one question.
	offeredIncidents = 5
	offeredProjects  = 30
	// maxAnswer leaves room under Telegram's 4096 characters.
	maxAnswer = 3400
)

const (
	textPageUsage   = "Write what happened after the command, for example:\n<code>/page Customers cannot pay</code>"
	textPageOld     = "This is too old, so I page nobody. Send /page with the reason again."
	textPageNowhere = "There is no project where you can page somebody. The project must have an on-call schedule in Proreta, and your role must let you create incidents in it."
)

// PageButton is the button with which the paged person answers.
func PageButton(text string, tenantID, pageID uuid.UUID) notify.TelegramButton {
	return notify.TelegramButton{Text: text, Data: buttonData(pressPageAnswer, tenantID, pageID)}
}

// organization is an organization of a person with the schedules of the projects they may ask about.
type organization struct {
	id        uuid.UUID
	name      string
	member    member
	projects  map[uuid.UUID]string
	schedules []oncall.Schedule
}

// organizations returns the organizations of p, each with the projects where p holds all of needs.
func (s *Service) organizations(ctx context.Context, p person, incidentManagement bool, needs ...authz.Permission) ([]organization, error) {
	orgs, err := s.Auth.Organizations(ctx, p.id)
	if err != nil {
		return nil, err
	}
	var out []organization
	for _, o := range orgs {
		m, err := s.member(ctx, p, o.Tenant.ID)
		if errors.Is(err, auth.ErrUnauthenticated) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if incidentManagement {
			if ok, err := s.Entitlements.Has(ctx, o.Tenant.ID, entitlements.IncidentManagement); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
		}
		list, err := s.Projects.List(ctx, projects.Actor{TenantID: o.Tenant.ID, Access: m.access})
		if err != nil {
			return nil, err
		}
		org := organization{id: o.Tenant.ID, name: o.Tenant.Name, member: m, projects: map[uuid.UUID]string{}}
		for _, pr := range list {
			if !slices.ContainsFunc(needs, func(need authz.Permission) bool { return !m.access.CanIn(pr.ID, need) }) {
				org.projects[pr.ID] = pr.Name
			}
		}
		// The list holds every schedule; only those of the projects above are kept.
		if org.schedules, err = s.OnCall.List(ctx, oncall.Actor{TenantID: o.Tenant.ID, Access: m.access}); err != nil {
			return nil, err
		}
		org.schedules = slices.DeleteFunc(org.schedules, func(sc oncall.Schedule) bool {
			return !slices.ContainsFunc(sc.ProjectIDs, func(id uuid.UUID) bool { return org.projects[id] != "" })
		})
		out = append(out, org)
	}
	return out, nil
}

// showOnCall answers /oncall.
func (s *Service) showOnCall(ctx context.Context, bot notify.Bot, m message) error {
	p, err := s.person(ctx, bot, m.From.ID)
	if errors.Is(err, errUnlinked) {
		s.reply(ctx, bot, m.Chat, textUnlinked, nil)
		return nil
	}
	if err != nil {
		return err
	}
	orgs, err := s.organizations(ctx, p, false, "oncall.read")
	if err != nil {
		return err
	}
	var b strings.Builder
	more := false
	for _, o := range orgs {
		if len(orgs) > 1 && len(o.schedules) > 0 {
			b.WriteString("\n<b>" + notify.Escape(o.name) + "</b>")
		}
		for _, sc := range o.schedules {
			if b.Len() > maxAnswer {
				more = true
				break
			}
			var names []string
			for _, id := range sc.ProjectIDs {
				if n := o.projects[id]; n != "" {
					names = append(names, n)
				}
			}
			slices.Sort(names)
			fmt.Fprintf(&b, "\n%s (%s): %s", notify.Escape(sc.Name), notify.Escape(cutRunes(strings.Join(names, ", "), 100)), onDuty(sc))
		}
	}
	switch {
	case b.Len() == 0:
		s.reply(ctx, bot, m.Chat, "None of your projects has an on-call schedule.", nil)
	case more:
		s.reply(ctx, bot, m.Chat, "On call now:"+b.String()+"\n\nThere are more. Open Proreta to see all of them.", nil)
	default:
		s.reply(ctx, bot, m.Chat, "On call now:"+b.String(), nil)
	}
	return nil
}

func onDuty(sc oncall.Schedule) string {
	until := ""
	if sc.Now.Until != nil {
		until = " until " + sc.Now.Until.In(sc.Current.Location).Format("2006-01-02 15:04 MST")
	}
	switch {
	case sc.Now.Duty == nil:
		return "⚠️ <b>nobody</b>" + until
	case !sc.Now.Person.Available:
		return "⚠️ <b>" + notify.Escape(notify.PersonName(sc.Now.Person.Name)) + "</b>" + until + ", but this person is not active in the organization any more"
	}
	return "<b>" + notify.Escape(notify.PersonName(sc.Now.Person.Name)) + "</b>" + until
}

// askPage answers /page: it asks for the project when there are several, and then for the incident.
func (s *Service) askPage(ctx context.Context, bot notify.Bot, m message, reason string) error {
	say := func(text string) error { s.reply(ctx, bot, m.Chat, text, nil); return nil }
	p, err := s.person(ctx, bot, m.From.ID)
	if errors.Is(err, errUnlinked) {
		return say(textUnlinked)
	}
	if err != nil {
		return err
	}
	switch {
	case reason == "":
		return say(textPageUsage)
	case len([]rune(reason)) > pages.MaxReason:
		return say(fmt.Sprintf("The reason is too long. Write at most %d characters.", pages.MaxReason))
	case s.Clock.Now().Sub(time.Unix(m.Date, 0)) > pageCommandAge:
		return say(textPageOld)
	}
	orgs, err := s.organizations(ctx, p, true, "oncall.read", "incident.create")
	if err != nil {
		return err
	}
	type choice struct {
		org  organization
		id   uuid.UUID
		name string
	}
	var choices []choice
	for _, o := range orgs {
		for _, sc := range o.schedules {
			for _, id := range sc.ProjectIDs {
				if name := o.projects[id]; name != "" {
					label := name
					if len(orgs) > 1 {
						label += " (" + o.name + ")"
					}
					choices = append(choices, choice{o, id, label})
				}
			}
		}
	}
	switch len(choices) {
	case 0:
		return say(textPageNowhere)
	case 1:
		return s.askIncident(ctx, bot, m, choices[0].org.member, choices[0].id)
	}
	slices.SortFunc(choices, func(a, b choice) int { return strings.Compare(a.name, b.name) })
	text := "Which project is it about?"
	if len(choices) > offeredProjects {
		choices = choices[:offeredProjects]
		text += fmt.Sprintf(" These are the first %d. Page people of the other projects another way.", offeredProjects)
	}
	var rows [][]notify.TelegramButton
	for _, c := range choices {
		rows = append(rows, []notify.TelegramButton{{Text: cutRunes(c.name, 60), Data: buttonData(pressPageProject, c.org.id, c.id)}})
	}
	return s.ask(ctx, bot, m, text, rows)
}

// ask sends a question that answers the command, and fails when it does not leave: the caller
// must not wait for nothing.
func (s *Service) ask(ctx context.Context, bot notify.Bot, command message, text string, rows [][]notify.TelegramButton) error {
	_, err := s.API.SendMessage(ctx, bot.Token, notify.TelegramText{ChatID: command.Chat.id(), Text: text, Buttons: rows, ReplyTo: command.ID})
	return err
}

// askIncident shows who is on call and asks what the page is about.
func (s *Service) askIncident(ctx context.Context, bot notify.Bot, command message, m member, project uuid.UUID) error {
	t, err := s.Pages.Target(ctx, m.incidents(), project)
	if refused(err) {
		return s.ask(ctx, bot, command, textNoRights, nil)
	}
	if err != nil {
		return err
	}
	if t.Problem != "" {
		return s.ask(ctx, bot, command, problemText(t), nil)
	}
	tenant := m.principal.TenantID
	rows := [][]notify.TelegramButton{{{Text: "Page about a new incident", Data: buttonData(pressPageNew, tenant, project)}}}
	list, _, err := s.Incidents.List(ctx, m.incidents(), incidents.ListFilter{ProjectID: &project, Open: true})
	if err != nil {
		return err
	}
	for _, in := range list {
		if len(rows) > offeredIncidents {
			break
		}
		// An incident of the whole organization has no project whose person is on call.
		if in.ProjectID == nil || in.Visibility != incidents.VisibilityTenant || in.Source == incidents.SourceSecurity {
			continue
		}
		if in, err = s.Incidents.Get(ctx, m.incidents(), in.ID); errors.Is(err, incidents.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		rows = append(rows, []notify.TelegramButton{{Text: "About: " + cutRunes(incidentName(in), 50), Data: buttonData(pressPageIncident, tenant, in.ID)}})
	}
	return s.ask(ctx, bot, command, "<b>"+notify.Escape(notify.PersonName(t.Person.Name))+"</b> is on call ("+notify.Escape(t.Schedule)+"). Page this person?", rows)
}

func problemText(t pages.Target) string {
	name := "<b>" + notify.Escape(notify.PersonName(t.Person.Name)) + "</b>"
	switch t.Problem {
	case pages.ProblemNoSchedule:
		return "❌ I page nobody: this project has no on-call schedule."
	case pages.ProblemGap:
		return "❌ I page nobody: <b>nobody is on call now</b> (" + notify.Escape(t.Schedule) + ")."
	case pages.ProblemSelf:
		return "You are on call yourself, so I page nobody."
	case pages.ProblemUnavailable:
		return "❌ I page nobody: " + name + " is on call, but is not active in the organization any more. Call somebody else."
	}
	return "❌ I page nobody: " + name + " is on call, but has not linked a Telegram account. Call the person."
}

// refused: the thing does not exist for the person, or the role does not allow it.
func refused(err error) bool {
	return errors.Is(err, incidents.ErrNotFound) || errors.Is(err, projects.ErrNotFound) || errors.Is(err, pages.ErrNotFound) ||
		errors.Is(err, authz.ErrForbidden) || errors.Is(err, authz.ErrProjectForbidden)
}

// actor resolves the sender of a press in an organization; text says why not.
func (s *Service) actor(ctx context.Context, bot notify.Bot, from int64, tenant uuid.UUID) (m member, text string, _ error) {
	p, err := s.person(ctx, bot, from)
	if errors.Is(err, errUnlinked) {
		return member{}, textUnlinked, nil
	}
	if err != nil {
		return member{}, "", err
	}
	m, err = s.member(ctx, p, tenant)
	if errors.Is(err, auth.ErrUnauthenticated) {
		return member{}, textNoRights, nil
	}
	if err == nil {
		logging.SetTenantID(ctx, tenant.String())
	}
	return m, "", err
}

// pressPage handles the buttons of the questions of /page.
func (s *Service) pressPage(ctx context.Context, bot notify.Bot, p press, action string, tenant, id uuid.UUID) (text string, alert, done bool, _ error) {
	m, text, err := s.actor(ctx, bot, p.From.ID, tenant)
	if err != nil || text != "" {
		return text, true, false, err
	}
	if ok, err := s.Entitlements.Has(ctx, tenant, entitlements.IncidentManagement); err != nil {
		return "", false, false, err
	} else if !ok {
		return textFeature, true, false, nil
	}
	const again = "I do not find your /page command any more. Send /page with the reason again."
	if p.Message == nil || !p.Message.Chat.private() || p.Message.ReplyTo == nil {
		return again, true, false, nil
	}
	cmd := *p.Message.ReplyTo
	cmd.Chat = p.Message.Chat
	name, reason, ok := command(cmd.Text, bot.Username)
	if !ok || name != "page" || cmd.From == nil || cmd.From.ID != p.From.ID || reason == "" || len([]rune(reason)) > pages.MaxReason {
		return again, true, false, nil
	}
	if s.Clock.Now().Sub(time.Unix(cmd.Date, 0)) > pageQuestion {
		return textPageOld, true, false, nil
	}
	in := pages.Input{Key: fmt.Sprintf("telegram:%d:%s:%d", bot.ID, cmd.Chat.id(), cmd.ID), ProjectID: id, Reason: reason}
	switch action {
	case pressPageProject:
		if err := s.askIncident(ctx, bot, cmd, m, id); err != nil {
			return "", false, false, err
		}
		// One command pages about one project: the other choices go.
		s.dropButtons(ctx, bot, p)
		return "", false, false, nil
	case pressPageIncident:
		inc, err := s.Incidents.Get(ctx, m.incidents(), id)
		if refused(err) || err == nil && inc.ProjectID == nil {
			return textNoRights, true, false, nil
		}
		if err != nil {
			return "", false, false, err
		}
		in.ProjectID, in.IncidentID = *inc.ProjectID, &id
	}
	page, target, err := s.Pages.Start(ctx, m.incidents(), in)
	var invalid *validation.Error
	switch {
	case refused(err):
		return textNoRights, true, false, nil
	case errors.Is(err, incidents.ErrResolved):
		return "This incident is already resolved, so I page nobody.", true, false, nil
	case errors.Is(err, pages.ErrBusy):
		return "Somebody is already paged about this incident. Wait for the answer.", true, false, nil
	case errors.Is(err, incidents.ErrLimit):
		return "The timeline of this incident is full. Page about a new incident.", true, false, nil
	case errors.As(err, &invalid):
		return "I page nobody: Proreta does not accept this text. Send /page with another reason.", true, false, nil
	case err != nil:
		return "", false, false, err
	case target.Problem != "":
		if err := s.ask(ctx, bot, cmd, problemText(target), nil); err != nil {
			return "", false, false, err
		}
		return "I page nobody.", true, false, nil
	}
	s.dropButtons(ctx, bot, p)
	if !page.New {
		return "You already started this page.", false, false, nil
	}
	s.reply(ctx, bot, cmd.Chat, "Paging <b>"+notify.Escape(page.PersonName)+"</b>. I tell you here when the message is sent, and when there is an answer or none. "+
		`<a href="`+notify.IncidentURL(s.PublicURL, page.IncidentID)+`">Open the incident</a>`, nil)
	return "", false, false, nil
}

// answerPage acknowledges the page for the paged person, and the incident if their role allows it.
func (s *Service) answerPage(ctx context.Context, bot notify.Bot, from int64, tenant, id uuid.UUID) (text string, alert, done bool, _ error) {
	m, text, err := s.actor(ctx, bot, from, tenant)
	if err != nil || text != "" {
		return text, true, false, err
	}
	p, err := s.Pages.Acknowledge(ctx, m.incidents(), id)
	switch {
	case refused(err):
		return "This page is not for you, or it does not exist any more.", true, false, nil
	case err != nil:
		return "", false, false, err
	case p.Detail == pages.DetailIncidentRestricted:
		return "This page has ended: the incident is restricted now. Look at it in Proreta.", true, true, nil
	case p.State == pages.StateCancelled:
		return "The incident is already resolved.", false, true, nil
	case p.Detail == pages.DetailIncidentAcknowledged:
		return "Somebody else already acknowledged the incident.", false, true, nil
	case p.State != pages.StateAcknowledged:
		return "This page has ended.", true, true, nil
	}
	// Repeated after an error between the two: the page is answered, the incident not yet.
	if len(p.Open) == 0 {
		return "You acknowledged the page. Nothing on it is open any more.", false, true, nil
	}
	// shortcut: one incident after the other, fine for hundreds; acknowledge them in one transaction when a
	// page can list thousands.
	failed, why := 0, ""
	for _, id := range p.Open {
		if text, _, done, err = s.acknowledge(ctx, bot, from, tenant, id); err != nil {
			return "", false, false, err
		}
		if !done {
			failed, why = failed+1, text
		}
	}
	switch {
	case failed > 0 && len(p.Open) == 1:
		return "You acknowledged the page, but not the incident. " + why, true, true, nil
	case failed > 0:
		return fmt.Sprintf("You acknowledged the page, but not %d of its %d incidents. %s", failed, len(p.Open), why), true, true, nil
	case len(p.Open) > 1:
		return fmt.Sprintf("You acknowledged the page and its %d incidents.", len(p.Open)), false, true, nil
	}
	return "You acknowledged the page. " + text, false, true, nil
}
