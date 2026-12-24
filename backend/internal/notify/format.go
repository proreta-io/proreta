package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/checks"
)

// Kinds of outbox deliveries (notification_deliveries.kind).
const (
	DeliveryOpened      = "opened"
	DeliveryResolved    = "resolved"
	DeliveryTLSExpiring = "tls_expiring"
	// DeliveryReminder is queued by enqueue_incident_reminders while an incident stays open.
	DeliveryReminder = "reminder"
	// DeliveryAcknowledged is queued by internal/incidents when a person acknowledges an automatic
	// incident, for the channels that got its opened or agent_offline.
	DeliveryAcknowledged = "acknowledged"
	// DeliveryAgentOffline and DeliveryAgentOnline are queued by specula_sync_offline.
	DeliveryAgentOffline = "agent_offline"
	DeliveryAgentOnline  = "agent_online"
	// DeliveryIncidentOpened, DeliveryIncidentUpdated and DeliveryIncidentResolved are queued by
	// internal/incidents for manual and security incidents; they carry no monitor.
	DeliveryIncidentOpened   = EventIncidentOpened
	DeliveryIncidentUpdated  = EventIncidentUpdated
	DeliveryIncidentResolved = EventIncidentResolved
)

// IncidentKind reports whether a delivery kind is one of a manual or security incident.
func IncidentKind(kind string) bool {
	return kind == DeliveryIncidentOpened || kind == DeliveryIncidentUpdated || kind == DeliveryIncidentResolved
}

// MaxUpdateBody is how much of an update's text a message carries (a webhook body has at most
// MaxRenderedBytes); the rest stays in Proreta.
const MaxUpdateBody = 3000

// maxTelegramURL is how much of a monitor URL a Telegram message shows: percent-encoding can make a
// URL longer than a whole message.
const maxTelegramURL = 1000

// Payload is the outbox payload written by internal/incidents and enqueue_incident_reminders.
// It holds what a message needs and no secret.
type Payload struct {
	MonitorID       uuid.UUID  `json:"monitorId"`
	MonitorName     string     `json:"monitorName"`
	URL             string     `json:"url"`
	IncidentID      *uuid.UUID `json:"incidentId,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	StartedAt       *time.Time `json:"startedAt,omitempty"`
	ResolvedAt      *time.Time `json:"resolvedAt,omitempty"`
	DurationSeconds int64      `json:"durationSeconds,omitempty"`
	TLSNotAfter     *time.Time `json:"tlsNotAfter,omitempty"`
	DaysLeft        *int       `json:"daysLeft,omitempty"`
	// Late is set when the result behind the message was replayed; ObservedAt is when Proreta
	// received it.
	Late       bool       `json:"late,omitempty"`
	ObservedAt *time.Time `json:"observedAt,omitempty"`
	// Reopened: the incident recovered a moment ago and failed again.
	Reopened bool `json:"reopened,omitempty"`
	// AcknowledgedBy is who acknowledged the incident: set for acknowledged, and for the
	// incident_updated of an acknowledge.
	AcknowledgedBy string `json:"acknowledgedBy,omitempty"`
	// SpeculaID, SpeculaName and MonitorCount are set for agent_offline and agent_online.
	SpeculaID    *uuid.UUID `json:"speculaId,omitempty"`
	SpeculaName  string     `json:"speculaName,omitempty"`
	MonitorCount int        `json:"monitorCount,omitempty"`
	// The incident_* kinds: the incident's number, title, severity and status, the text of the
	// update (public text only) and the names of its project and organization.
	IncidentNumber int `json:"incidentNumber,omitempty"`
	// IncidentNumberKind is "restricted" for a number of the restricted counter (named SEC-n).
	IncidentNumberKind string `json:"incidentNumberKind,omitempty"`
	Title              string `json:"title,omitempty"`
	Severity           string `json:"severity,omitempty"`
	Status             string `json:"status,omitempty"`
	Body               string `json:"body,omitempty"`
	ProjectName        string `json:"projectName,omitempty"`
	OrganizationName   string `json:"organizationName,omitempty"`
}

// ErrBadPayload means an outbox row cannot be turned into a message; retrying will not help.
var ErrBadPayload = errors.New("notify: unusable delivery payload")

// markup is how a chat service writes a message: Slack mrkdwn, or the HTML of the Telegram Bot API.
// Both treat only &, < and > as control characters in text, so Escape serves both.
type markup struct{ html bool }

var (
	slackMarkup    = markup{}
	telegramMarkup = markup{html: true}
)

// telegramIcons are the characters of the Slack emoji names the messages use.
var telegramIcons = map[string]string{
	":red_circle:": "🔴", ":large_green_circle:": "🟢", ":warning:": "⚠️", ":bell:": "🔔", ":eyes:": "👀",
	":rotating_light:": "🚨", ":memo:": "📝", ":white_check_mark:": "✅",
}

func (m markup) icon(name string) string {
	if m.html {
		return telegramIcons[name]
	}
	return name
}

// bold escapes text and makes it bold.
func (m markup) bold(text string) string {
	if m.html {
		return "<b>" + Escape(text) + "</b>"
	}
	return "*" + Escape(text) + "*"
}

// link escapes u; label is a constant of this package.
func (m markup) link(u, label string) string {
	if m.html {
		return `<a href="` + html.EscapeString(u) + `">` + label + "</a>"
	}
	return "<" + Escape(u) + "|" + label + ">"
}

// Format renders the Slack mrkdwn text of an outbox delivery.
// publicURL is PRORETA_PUBLIC_URL without a trailing slash.
func Format(kind string, raw []byte, publicURL string) (string, error) {
	return slackMarkup.format(kind, raw, publicURL)
}

// TelegramMessage is Format in the HTML of the Telegram Bot API. The text of an update and
// the monitor URL are the parts that can pass Telegram's limit of 4096 characters, so they are cut,
// before they are escaped.
func TelegramMessage(kind string, raw []byte, publicURL string) (string, error) {
	return telegramMarkup.format(kind, raw, publicURL)
}

func (m markup) format(kind string, raw []byte, publicURL string) (string, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", ErrBadPayload
	}
	if m.html {
		p.Body = cutUTF16(p.Body, MaxUpdateBody)
	}
	switch kind {
	case DeliveryOpened:
		return m.opened(p, publicURL), nil
	case DeliveryResolved:
		return m.resolved(p), nil
	case DeliveryTLSExpiring:
		if p.TLSNotAfter == nil || p.DaysLeft == nil {
			return "", ErrBadPayload
		}
		return m.tlsExpiring(p), nil
	case DeliveryReminder:
		return m.reminder(p), nil
	case DeliveryAcknowledged:
		if p.IncidentID == nil {
			return "", ErrBadPayload
		}
		return m.acknowledged(p, publicURL), nil
	case DeliveryAgentOffline, DeliveryAgentOnline:
		if p.SpeculaID == nil {
			return "", ErrBadPayload
		}
		if kind == DeliveryAgentOnline {
			return m.agentOnline(p, publicURL), nil
		}
		return m.agentOffline(p, publicURL), nil
	case DeliveryIncidentOpened, DeliveryIncidentUpdated, DeliveryIncidentResolved:
		if p.IncidentID == nil {
			return "", ErrBadPayload
		}
		return m.incident(kind, p, publicURL), nil
	}
	return "", ErrBadPayload
}

// Message is Format with the channel's mention in front of the kinds that call for attention
// (opened and reminder); other kinds never mention anybody.
func Message(kind string, raw []byte, publicURL string, mention []string) (string, error) {
	text, err := Format(kind, raw, publicURL)
	if err != nil || (kind != DeliveryOpened && kind != DeliveryReminder && kind != DeliveryAgentOffline && kind != DeliveryIncidentOpened) {
		return text, err
	}
	var parts []string
	for _, m := range mention {
		if s := slackMention(m); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 {
		return text, nil
	}
	return strings.Join(parts, " ") + " " + text, nil
}

// opened: the headline, then the URL, the reason, the start time in UTC and a link.
func (m markup) opened(p Payload, publicURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s is down", m.icon(":red_circle:"), m.bold(p.MonitorName))
	if p.Reopened {
		b.WriteString(" again")
	}
	if p.Late {
		b.WriteString(" (reported late)")
	}
	if u := DisplayURL(p.URL); u != "" {
		if m.html {
			u = cutUTF16(u, maxTelegramURL)
		}
		b.WriteString("\n" + Escape(u))
	}
	b.WriteString("\nReason: " + Escape(reasonText(p.Reason)))
	if p.StartedAt != nil {
		b.WriteString("\nSince: " + p.StartedAt.UTC().Format("2006-01-02 15:04:05") + " UTC")
	}
	b.WriteString("\n" + m.link(publicURL+"/monitors/"+p.MonitorID.String(), "Open in Proreta"))
	return b.String()
}

// IncidentURL is the incident in the dashboard.
func IncidentURL(publicURL string, id uuid.UUID) string {
	return trimSlash(publicURL) + "/incidents/" + id.String()
}

// incidentName is "#12 Title", or "SEC-3 Title" for a restricted incident's number.
func incidentName(p Payload) string {
	if p.IncidentNumberKind == "restricted" {
		return fmt.Sprintf("SEC-%d %s", p.IncidentNumber, p.Title)
	}
	return fmt.Sprintf("#%d %s", p.IncidentNumber, p.Title)
}

// incident renders the lifecycle messages of a manual or security incident: the name, the
// severity and status, the text of a public update and a link. Everything from people is escaped.
func (m markup) incident(kind string, p Payload, publicURL string) string {
	var b strings.Builder
	switch kind {
	case DeliveryIncidentOpened:
		fmt.Fprintf(&b, "%s Incident %s opened", m.icon(":rotating_light:"), m.bold(incidentName(p)))
	case DeliveryIncidentResolved:
		fmt.Fprintf(&b, "%s Incident %s resolved", m.icon(":large_green_circle:"), m.bold(incidentName(p)))
	default:
		if p.AcknowledgedBy != "" {
			fmt.Fprintf(&b, "%s Incident %s acknowledged by %s", m.icon(":eyes:"), m.bold(incidentName(p)), Escape(p.AcknowledgedBy))
			break
		}
		fmt.Fprintf(&b, "%s Incident %s updated", m.icon(":memo:"), m.bold(incidentName(p)))
	}
	var facts []string
	if p.Severity != "" {
		facts = append(facts, "Severity: "+Escape(p.Severity))
	}
	if p.Status != "" {
		facts = append(facts, "Status: "+Escape(p.Status))
	}
	if len(facts) > 0 {
		b.WriteString("\n" + strings.Join(facts, " · "))
	}
	if p.Body != "" {
		b.WriteString("\n" + Escape(p.Body))
	}
	if p.IncidentID != nil {
		b.WriteString("\n" + m.link(IncidentURL(publicURL, *p.IncidentID), "Open in Proreta"))
	}
	return b.String()
}

// agentOffline: the Specula went silent; its monitors show unknown meanwhile.
func (m markup) agentOffline(p Payload, publicURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s Specula %s is offline", m.icon(":red_circle:"), m.bold(p.SpeculaName))
	if p.MonitorCount > 0 {
		unit := "monitors show"
		if p.MonitorCount == 1 {
			unit = "monitor shows"
		}
		fmt.Fprintf(&b, "\n%d %s unknown until it is back", p.MonitorCount, unit)
	}
	if p.StartedAt != nil {
		b.WriteString("\nSince: " + p.StartedAt.UTC().Format("2006-01-02 15:04:05") + " UTC")
	}
	b.WriteString("\n" + m.link(publicURL+"/specula", "Open in Proreta"))
	return b.String()
}

// agentOnline: `:large_green_circle: Specula *{name}* is back online after {duration}`.
func (m markup) agentOnline(p Payload, publicURL string) string {
	return fmt.Sprintf("%s Specula %s is back online after %s\n%s", m.icon(":large_green_circle:"), m.bold(p.SpeculaName),
		HumanDuration(time.Duration(p.DurationSeconds)*time.Second), m.link(publicURL+"/specula", "Open in Proreta"))
}

// reasonText is the Reason line of an opened message: the error kind, with an explanation for
// kinds whose name alone says too little in a Slack channel.
func reasonText(kind string) string {
	switch kind {
	case "":
		return "unknown"
	case "heartbeat_missed": // monitors.ErrorKindHeartbeatMissed
		return "heartbeat_missed (no ping within the expected interval and grace)"
	case checks.KindUnexpectedContent:
		return "unexpected_content (the answer did not pass the content check)"
	case checks.KindUnreadableContent:
		return "unreadable_content (the answer is compressed, incomplete, not text or not JSON, so the content check cannot run)"
	case checks.KindContentTooLarge:
		return "content_too_large (the answer is too large for the content check)"
	case checks.KindSlowResponse:
		return "slow_response (the answer was slower than the response time limit)"
	}
	return kind
}

// DisplayURL is the monitor URL as shown in Slack: scheme, host and path only. The query string
// and fragment often carry tokens or API keys, and a Slack channel is a wider audience than the
// dashboard. An unparsable URL is not shown at all.
func DisplayURL(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path, RawPath: u.RawPath}).String()
}

// resolved: `:large_green_circle: *{name}* is back up after {duration}`.
// A late one says it was reported late and when the outage really was.
func (m markup) resolved(p Payload) string {
	text := fmt.Sprintf("%s %s is back up after %s", m.icon(":large_green_circle:"), m.bold(p.MonitorName), HumanDuration(time.Duration(p.DurationSeconds)*time.Second))
	if !p.Late {
		return text
	}
	text += " (reported late)"
	if p.StartedAt != nil && p.ResolvedAt != nil {
		const layout = "2006-01-02 15:04:05"
		text += "\nWas down " + p.StartedAt.UTC().Format(layout) + " to " + p.ResolvedAt.UTC().Format(layout) + " UTC"
	}
	return text
}

// tlsExpiring: `:warning: TLS certificate for *{name}* expires in {n} days ({date})`.
// One day reads "1 day".
func (m markup) tlsExpiring(p Payload) string {
	n := *p.DaysLeft
	unit := "days"
	if n == 1 {
		unit = "day"
	}
	return fmt.Sprintf("%s TLS certificate for %s expires in %d %s (%s)",
		m.icon(":warning:"), m.bold(p.MonitorName), n, unit, p.TLSNotAfter.UTC().Format("2006-01-02"))
}

// reminder: `:bell: *{name}* is still down ({duration})`.
func (m markup) reminder(p Payload) string {
	return fmt.Sprintf("%s %s is still down (%s)", m.icon(":bell:"), m.bold(p.MonitorName), HumanDuration(time.Duration(p.DurationSeconds)*time.Second))
}

// PersonName is how a message of a channel or a chat calls a person. It never falls back to the email
// address, which not everybody who reads the message may see.
func PersonName(displayName string) string {
	if name := strings.TrimSpace(displayName); name != "" {
		return name
	}
	return "a member without a display name"
}

// acknowledged: `:eyes: *{name}* is down, acknowledged by {person}` and a link to the incident.
func (m markup) acknowledged(p Payload, publicURL string) string {
	subject := m.bold(p.MonitorName) + " is down"
	if p.SpeculaID != nil {
		subject = "Specula " + m.bold(p.SpeculaName) + " is offline"
	}
	return fmt.Sprintf("%s %s, acknowledged by %s\n%s", m.icon(":eyes:"), subject, Escape(p.AcknowledgedBy),
		m.link(IncidentURL(publicURL, *p.IncidentID), "Open in Proreta"))
}

// TestMessage is the Slack text of POST /channels/{id}/test.
func TestMessage(publicURL string) string { return slackMarkup.test(publicURL) }

func (m markup) test(publicURL string) string {
	return m.icon(":white_check_mark:") + " Test message from Proreta: alerts will be posted here. " + m.link(publicURL, "Open Proreta")
}

// cutUTF16 cuts s at a character boundary, with an ellipsis, to at most n UTF-16 code units. The
// Bot API documents its limit in "characters" only; UTF-16 units are the strictest reading.
func cutUTF16(s string, n int) string {
	total, cut := 0, 0
	for i, r := range s {
		if total < n { // room for the ellipsis
			cut = i
		}
		total += utf16.RuneLen(r)
	}
	if total <= n {
		return s
	}
	return s[:cut] + "…"
}

// Escape replaces the characters Slack mrkdwn and Telegram HTML treat as control characters (&, <, >), so a
// monitor name or URL cannot inject links or mentions.
func Escape(s string) string {
	return mrkdwnEscaper.Replace(s)
}

var mrkdwnEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// HumanDuration renders d as days, hours and minutes ("2h 5m"); seconds only below a minute.
func HumanDuration(d time.Duration) string {
	if d < time.Minute {
		return strconv.Itoa(int(max(d, 0)/time.Second)) + "s"
	}
	total := int(d / time.Minute)
	days, hours, mins := total/(24*60), total/60%24, total%60
	var parts []string
	if days > 0 {
		parts = append(parts, strconv.Itoa(days)+"d")
	}
	if hours > 0 {
		parts = append(parts, strconv.Itoa(hours)+"h")
	}
	if mins > 0 {
		parts = append(parts, strconv.Itoa(mins)+"m")
	}
	return strings.Join(parts, " ")
}
