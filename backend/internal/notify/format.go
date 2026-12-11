package notify

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Kinds of outbox deliveries (notification_deliveries.kind).
const (
	DeliveryOpened      = "opened"
	DeliveryResolved    = "resolved"
	DeliveryTLSExpiring = "tls_expiring"
	// DeliveryReminder is queued by enqueue_incident_reminders while an incident stays open.
	DeliveryReminder = "reminder"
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

// Format renders the Slack mrkdwn text of an outbox delivery.
// publicURL is PRORETA_PUBLIC_URL without a trailing slash.
func Format(kind string, raw []byte, publicURL string) (string, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", ErrBadPayload
	}
	switch kind {
	case DeliveryOpened:
		return FormatOpened(p, publicURL), nil
	case DeliveryResolved:
		return FormatResolved(p), nil
	case DeliveryTLSExpiring:
		if p.TLSNotAfter == nil || p.DaysLeft == nil {
			return "", ErrBadPayload
		}
		return FormatTLSExpiring(p), nil
	case DeliveryReminder:
		return FormatReminder(p), nil
	case DeliveryAgentOffline, DeliveryAgentOnline:
		if p.SpeculaID == nil {
			return "", ErrBadPayload
		}
		if kind == DeliveryAgentOnline {
			return FormatAgentOnline(p, publicURL), nil
		}
		return FormatAgentOffline(p, publicURL), nil
	case DeliveryIncidentOpened, DeliveryIncidentUpdated, DeliveryIncidentResolved:
		if p.IncidentID == nil {
			return "", ErrBadPayload
		}
		return FormatIncident(kind, p, publicURL), nil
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

// FormatOpened: the headline, then the URL, the reason, the start time in UTC and a link.
func FormatOpened(p Payload, publicURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, ":red_circle: *%s* is down", Escape(p.MonitorName))
	if p.Reopened {
		b.WriteString(" again")
	}
	if p.Late {
		b.WriteString(" (reported late)")
	}
	if u := DisplayURL(p.URL); u != "" {
		b.WriteString("\n" + Escape(u))
	}
	b.WriteString("\nReason: " + Escape(reasonText(p.Reason)))
	if p.StartedAt != nil {
		b.WriteString("\nSince: " + p.StartedAt.UTC().Format("2006-01-02 15:04:05") + " UTC")
	}
	fmt.Fprintf(&b, "\n<%s/monitors/%s|Open in Proreta>", Escape(publicURL), p.MonitorID)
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

// FormatIncident renders the lifecycle messages of a manual or security incident: the name, the
// severity and status, the text of a public update and a link. Everything from people is escaped.
func FormatIncident(kind string, p Payload, publicURL string) string {
	var b strings.Builder
	switch kind {
	case DeliveryIncidentOpened:
		fmt.Fprintf(&b, ":rotating_light: Incident *%s* opened", Escape(incidentName(p)))
	case DeliveryIncidentResolved:
		fmt.Fprintf(&b, ":large_green_circle: Incident *%s* resolved", Escape(incidentName(p)))
	default:
		fmt.Fprintf(&b, ":memo: Incident *%s* updated", Escape(incidentName(p)))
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
		fmt.Fprintf(&b, "\n<%s|Open in Proreta>", Escape(IncidentURL(publicURL, *p.IncidentID)))
	}
	return b.String()
}

// FormatAgentOffline: the Specula went silent; its monitors show unknown meanwhile.
func FormatAgentOffline(p Payload, publicURL string) string {
	var b strings.Builder
	fmt.Fprintf(&b, ":red_circle: Specula *%s* is offline", Escape(p.SpeculaName))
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
	fmt.Fprintf(&b, "\n<%s/specula|Open in Proreta>", Escape(publicURL))
	return b.String()
}

// FormatAgentOnline: `:large_green_circle: Specula *{name}* is back online after {duration}`.
func FormatAgentOnline(p Payload, publicURL string) string {
	return fmt.Sprintf(":large_green_circle: Specula *%s* is back online after %s\n<%s/specula|Open in Proreta>",
		Escape(p.SpeculaName), HumanDuration(time.Duration(p.DurationSeconds)*time.Second), Escape(publicURL))
}

// reasonText is the Reason line of an opened message: the error kind, with an explanation for
// kinds whose name alone says too little in a Slack channel.
func reasonText(kind string) string {
	switch kind {
	case "":
		return "unknown"
	case "heartbeat_missed": // monitors.ErrorKindHeartbeatMissed
		return "heartbeat_missed (no ping within the expected interval and grace)"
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

// FormatResolved: `:large_green_circle: *{name}* is back up after {duration}`.
// A late one says it was reported late and when the outage really was.
func FormatResolved(p Payload) string {
	text := fmt.Sprintf(":large_green_circle: *%s* is back up after %s", Escape(p.MonitorName), HumanDuration(time.Duration(p.DurationSeconds)*time.Second))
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

// FormatTLSExpiring: `:warning: TLS certificate for *{name}* expires in {n} days ({date})`.
// One day reads "1 day".
func FormatTLSExpiring(p Payload) string {
	n := *p.DaysLeft
	unit := "days"
	if n == 1 {
		unit = "day"
	}
	return fmt.Sprintf(":warning: TLS certificate for *%s* expires in %d %s (%s)",
		Escape(p.MonitorName), n, unit, p.TLSNotAfter.UTC().Format("2006-01-02"))
}

// FormatReminder: `:bell: *{name}* is still down ({duration})`.
func FormatReminder(p Payload) string {
	return fmt.Sprintf(":bell: *%s* is still down (%s)", Escape(p.MonitorName), HumanDuration(time.Duration(p.DurationSeconds)*time.Second))
}

// TestMessage is the text of POST /channels/{id}/test.
func TestMessage(publicURL string) string {
	return fmt.Sprintf(":white_check_mark: Test message from Proreta: alerts will be posted here. <%s|Open Proreta>", Escape(publicURL))
}

// Escape replaces the characters Slack mrkdwn treats as control characters (&, <, >), so a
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
