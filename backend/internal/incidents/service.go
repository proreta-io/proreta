// Package incidents owns incidents, incident_monitors, the incident timeline and what people add
// to an incident (manage.go and its siblings), and the notification outbox
// (notification_deliveries). Restricted (security) incidents are read only through this package's
// Manager, which applies the visibility rule. It applies the incident state machine (package machine) to a check
// result inside the caller's transaction: per-location and aggregated state, opening and
// resolving incidents, and outbox rows, so a state change and its notification commit together.
// It also writes the state-machine fields of monitor_state, which the monitors module created and
// resets on resume.
package incidents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/incidents/machine"
	"github.com/proreta-io/proreta/backend/internal/pages/plan"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
)

// Reasons an incident ends (incidents.resolve_reason).
const (
	ReasonRecovered = "recovered"
	ReasonPaused    = "paused"
	ReasonDeleted   = "deleted"
	// ReasonURLChanged ends an incident when the monitor's URL changes.
	ReasonURLChanged = "url_changed"
	// ReasonLocationChanged ends an incident when the monitor moves to another location.
	ReasonLocationChanged = "location_changed"
)

// ErrMonitorNotFound means the monitor or its state row does not exist in the tenant.
var ErrMonitorNotFound = errors.New("incidents: monitor not found")

// ErrInconsistentState means the stored incident state contradicts itself: the incident to
// resolve is not open, or the monitor already has another open incident. Like
// ErrMonitorNotFound it is permanent: repeating the same result cannot succeed.
var ErrInconsistentState = errors.New("incidents: inconsistent incident state")

// openIncidentIndex is the partial unique index allowing one open incident per monitor.
const openIncidentIndex = "incidents_one_open_per_monitor_idx"

// Service applies check results to incident state.
type Service struct {
	sched   *scheduler.Service
	metrics *Metrics
	pages   plan.Rule
}

// NewService returns a Service.
func NewService(sched *scheduler.Service) *Service {
	return &Service{sched: sched, pages: plan.Decide}
}

// WithPageRule replaces the answer to which incidents page the on-call person. For tests.
func (s *Service) WithPageRule(r plan.Rule) *Service {
	s.pages = r
	return s
}

// WithMetrics makes CountOpened count in m.
func (s *Service) WithMetrics(m *Metrics) *Service {
	s.metrics = m
	return s
}

// CountOpened counts n incidents that ApplyResult created (Output.IncidentCreated). The owner of
// the transaction calls it after the commit.
func (s *Service) CountOpened(n int) { s.metrics.opened(SourceMonitor, n) }

// ResultInput is one check result of a (monitor, location).
type ResultInput struct {
	TenantID   uuid.UUID
	MonitorID  uuid.UUID
	LocationID uuid.UUID
	Result     machine.Result
	// Now is the current time (TLS expiry is measured from it).
	Now time.Time
	// Late marks a result that reached Proreta long after it was checked (a replayed slot). The
	// state machine treats it like any other result, oldest first; an incident it opens or
	// resolves is marked (opened_late, resolved_late) and the outbox rows of the change carry late
	// and observedAt, so a message can say it is late.
	Late bool
}

// ApplyResult runs the state machine for one result in tx, which must be a tenant transaction
// of in.TenantID. Results of paused or deleted monitors and results older than the location's
// last one change nothing (Output.Ignored).
func (s *Service) ApplyResult(ctx context.Context, tx pgx.Tx, in ResultInput) (machine.Output, error) {
	q := incidentsdb.New(tx)
	// Read after the caller inserted the result row: that insert's foreign key check waits for a
	// concurrent pause or delete (they lock the monitor row), so this read sees its outcome.
	mon, err := q.GetMonitorForResult(ctx, incidentsdb.GetMonitorForResultParams{TenantID: in.TenantID, ID: in.MonitorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return machine.Output{}, ErrMonitorNotFound
	}
	if err != nil {
		return machine.Output{}, fmt.Errorf("incidents: monitor: %w", err)
	}
	if mon.Paused || mon.Deleted {
		return machine.Output{Ignored: true, Transition: machine.None}, nil
	}
	st, err := q.LockMonitorState(ctx, incidentsdb.LockMonitorStateParams{TenantID: in.TenantID, MonitorID: in.MonitorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return machine.Output{}, ErrMonitorNotFound
	}
	if err != nil {
		return machine.Output{}, fmt.Errorf("incidents: lock monitor state: %w", err)
	}
	locs, err := s.sched.LocationStates(ctx, tx, in.TenantID, in.MonitorID)
	if err != nil {
		return machine.Output{}, err
	}

	mi := machine.Input{
		Monitor: machine.MonitorState{
			Status: machine.Status(st.Status), StatusChangedAt: st.StatusChangedAt, LastErrorKind: deref(st.LastErrorKind),
			LastCheckedAt: derefTime(st.LastCheckedAt), TLSExpiresAt: st.TlsExpiresAt, TLSWarnedNotAfter: st.TlsWarnedNotAfter,
			IncidentOpen: st.CurrentIncidentID != nil,
		},
		Result: in.Result,
		Config: machine.Config{FailureThreshold: int(mon.FailureThreshold), NotificationsEnabled: mon.NotificationsEnabled, NoIncidents: !mon.IncidentsEnabled},
		Now:    in.Now,
	}
	found := false
	for _, l := range locs {
		ls := machine.LocationState{Status: machine.Status(l.Status), ConsecutiveFailures: l.ConsecutiveFailures, LastCheckedAt: derefTime(l.LastCheckedAt)}
		if l.LocationID == in.LocationID {
			mi.Location, found = ls, true
		} else {
			mi.Others = append(mi.Others, ls)
		}
	}
	if !found {
		return machine.Output{}, ErrMonitorNotFound
	}

	out := machine.Apply(mi)
	if out.TLSWarning {
		// Looked up only when a warning is due, not for every result.
		at, err := q.LastTLSWarning(ctx, incidentsdb.LastTLSWarningParams{TenantID: in.TenantID, MonitorID: &in.MonitorID, Since: in.Now.Add(-machine.TLSWarnInterval)})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return machine.Output{}, fmt.Errorf("incidents: last tls warning: %w", err)
		}
		if err == nil {
			mi.Monitor.TLSWarnedAt = &at
			out = machine.Apply(mi)
		}
	}
	if out.Ignored {
		return out, nil
	}
	checked := out.Location.LastCheckedAt
	if err := s.sched.SaveLocationState(ctx, tx, in.TenantID, in.MonitorID, scheduler.LocationState{
		LocationID: in.LocationID, Status: string(out.Location.Status),
		ConsecutiveFailures: out.Location.ConsecutiveFailures, LastCheckedAt: &checked,
	}); err != nil {
		return machine.Output{}, err
	}

	incidentID := st.CurrentIncidentID
	var startedAt time.Time
	reopened := false
	switch out.Transition {
	case machine.Opened:
		prev, err := reopenable(ctx, q, in)
		if err != nil {
			return machine.Output{}, err
		}
		if prev != nil {
			if err := q.ReopenIncident(ctx, incidentsdb.ReopenIncidentParams{TenantID: in.TenantID, ID: prev.ID}); err != nil {
				return machine.Output{}, fmt.Errorf("incidents: reopen: %w", err)
			}
			if err := q.DeleteIncidentExclusions(ctx, incidentsdb.DeleteIncidentExclusionsParams{TenantID: in.TenantID, IncidentID: prev.ID}); err != nil {
				return machine.Output{}, fmt.Errorf("incidents: reopen: clear page exclusions: %w", err)
			}
			if err := plan.Reopened(ctx, tx, plan.Incident{TenantID: in.TenantID, MonitorID: in.MonitorID, ID: prev.ID}); err != nil {
				return machine.Output{}, err
			}
			if err := systemEvent(ctx, tx, in.TenantID, prev.ID, in.Result.CheckedAt.UTC(), "reopened", map[string]any{"reason": in.Result.ErrorKind}); err != nil {
				return machine.Output{}, err
			}
			incidentID, startedAt, reopened = &prev.ID, prev.StartedAt.UTC(), true
			break
		}
		id := uuidv7.New()
		incidentID, startedAt = &id, in.Result.CheckedAt.UTC()
		if err := q.InsertIncident(ctx, incidentsdb.InsertIncidentParams{
			ID: id, TenantID: in.TenantID, MonitorID: &in.MonitorID, StartedAt: startedAt, Reason: nonEmpty(in.Result.ErrorKind), OpenedLate: in.Late,
		}); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" /* unique_violation */ && pgErr.ConstraintName == openIncidentIndex {
				return machine.Output{}, fmt.Errorf("%w: monitor already has an open incident", ErrInconsistentState)
			}
			return machine.Output{}, fmt.Errorf("incidents: open: %w", err)
		}
		if err := q.InsertIncidentMonitor(ctx, incidentsdb.InsertIncidentMonitorParams{TenantID: in.TenantID, IncidentID: id, MonitorID: in.MonitorID}); err != nil {
			return machine.Output{}, fmt.Errorf("incidents: link monitor: %w", err)
		}
		if err := systemEvent(ctx, tx, in.TenantID, id, startedAt, "created", map[string]any{"reason": in.Result.ErrorKind}); err != nil {
			return machine.Output{}, err
		}
		out.IncidentCreated = true
	case machine.Resolved:
		if incidentID != nil {
			res, err := q.ResolveIncident(ctx, incidentsdb.ResolveIncidentParams{
				TenantID: in.TenantID, ID: *incidentID, ResolvedAt: &in.Result.CheckedAt, ResolveReason: nonEmpty(ReasonRecovered), ResolvedLate: in.Late,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return machine.Output{}, fmt.Errorf("%w: current incident is not open", ErrInconsistentState)
			}
			if err != nil {
				return machine.Output{}, fmt.Errorf("incidents: resolve: %w", err)
			}
			startedAt = res.StartedAt.UTC()
			if err := systemEvent(ctx, tx, in.TenantID, *incidentID, *res.ResolvedAt, "resolved", map[string]any{"reason": ReasonRecovered}); err != nil {
				return machine.Output{}, err
			}
			// An incident merged into another one closes without telling anyone.
			merged, err := q.IncidentMerged(ctx, incidentsdb.IncidentMergedParams{TenantID: in.TenantID, ID: *incidentID})
			if err != nil {
				return machine.Output{}, fmt.Errorf("incidents: merged: %w", err)
			}
			if merged {
				out.Emit = slices.DeleteFunc(slices.Clone(out.Emit), func(k machine.Kind) bool { return k == machine.KindResolved })
			}
		}
	}

	if out.Transition == machine.Opened && mon.NotificationsEnabled {
		if err := plan.Store(ctx, tx, s.pages, plan.Incident{TenantID: in.TenantID, MonitorID: in.MonitorID, ID: *incidentID}, in.Now); err != nil {
			return machine.Output{}, err
		}
	}

	m := out.Monitor
	var current *uuid.UUID
	if m.IncidentOpen {
		current = incidentID
	}
	lastChecked := m.LastCheckedAt
	if err := q.UpdateMonitorState(ctx, incidentsdb.UpdateMonitorStateParams{
		TenantID: in.TenantID, MonitorID: in.MonitorID, Status: string(m.Status), StatusChangedAt: m.StatusChangedAt,
		LastErrorKind: nonEmpty(m.LastErrorKind), LastCheckedAt: &lastChecked, TlsExpiresAt: m.TLSExpiresAt,
		TlsWarnedNotAfter: m.TLSWarnedNotAfter, CurrentIncidentID: current,
	}); err != nil {
		return machine.Output{}, fmt.Errorf("incidents: update monitor state: %w", err)
	}

	if len(out.Emit) > 0 {
		p := payloadBase{MonitorID: in.MonitorID, MonitorName: mon.Name, URL: displayURL(mon.Config)}
		if err := s.enqueue(ctx, q, in, out, p, incidentID, startedAt, reopened); err != nil {
			return machine.Output{}, err
		}
	}
	return out, nil
}

// reopenable is the incident a new failure of the monitor reopens, nil when there is none or the
// organization turned reopening off.
func reopenable(ctx context.Context, q *incidentsdb.Queries, in ResultInput) (*incidentsdb.FindReopenableRow, error) {
	minutes, err := q.GetReopenWindow(ctx, in.TenantID)
	if err != nil {
		return nil, fmt.Errorf("incidents: reopen window: %w", err)
	}
	if minutes <= 0 {
		return nil, nil
	}
	since := in.Result.CheckedAt.Add(-time.Duration(minutes) * time.Minute)
	row, err := q.FindReopenable(ctx, incidentsdb.FindReopenableParams{TenantID: in.TenantID, MonitorID: &in.MonitorID, Since: &since})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("incidents: find reopenable: %w", err)
	}
	return &row, nil
}

// eventOf is the channel event (notification_channels.events) that receives a kind.
func eventOf(kind machine.Kind) string {
	switch kind {
	case machine.KindOpened:
		return "down"
	case machine.KindResolved:
		return "recovered"
	}
	return "tls_expiring"
}

// channelEvents is a channel id with the events it receives, whichever query found it.
type channelEvents struct {
	ID     uuid.UUID
	Events []string
}

// resolvedChannels are the channels a resolved goes to: the ones that were sent the incident's
// opened, wherever the monitor and the channels have moved since, so an alert is never left open;
// plus the channels of the current route that never receive an opened (no down event). A channel
// of the route that missed the opened (created, selected or given the down event during the
// incident) gets no resolved either.
func (s *Service) resolvedChannels(ctx context.Context, q *incidentsdb.Queries, tenantID, incidentID uuid.UUID, route []incidentsdb.ListDeliveryChannelsRow) ([]channelEvents, error) {
	opened, err := q.ListResolvedChannels(ctx, incidentsdb.ListResolvedChannelsParams{TenantID: tenantID, IncidentID: &incidentID})
	if err != nil {
		return nil, fmt.Errorf("incidents: resolved channels: %w", err)
	}
	out := make([]channelEvents, 0, len(opened))
	got := make(map[uuid.UUID]bool, len(opened))
	for _, ch := range opened {
		got[ch.ID] = true
		out = append(out, channelEvents(ch))
	}
	for _, ch := range route {
		if !got[ch.ID] && !slices.Contains(ch.Events, eventOf(machine.KindOpened)) {
			out = append(out, channelEvents(ch))
		}
	}
	return out, nil
}

// enqueue writes one outbox row per emitted kind and per active channel of the monitor that
// receives the kind's event: the channels the monitor selected, or every active
// channel of the tenant when it selected none. Without such a channel nothing is queued.
func (s *Service) enqueue(ctx context.Context, q *incidentsdb.Queries, in ResultInput, out machine.Output, base payloadBase,
	incidentID *uuid.UUID, startedAt time.Time, reopened bool) error {
	channels, err := q.ListDeliveryChannels(ctx, incidentsdb.ListDeliveryChannelsParams{TenantID: in.TenantID, MonitorID: in.MonitorID})
	if err != nil {
		return fmt.Errorf("incidents: delivery channels: %w", err)
	}
	var resolvedTo []channelEvents
	if slices.Contains(out.Emit, machine.KindResolved) && incidentID != nil {
		if resolvedTo, err = s.resolvedChannels(ctx, q, in.TenantID, *incidentID, channels); err != nil {
			return err
		}
	}
	if len(channels) == 0 && len(resolvedTo) == 0 {
		return nil
	}
	for _, kind := range out.Emit {
		p := payload{payloadBase: base}
		var incident *uuid.UUID
		switch kind {
		case machine.KindOpened:
			incident = incidentID
			p.IncidentID, p.Reason, p.StartedAt, p.Reopened = incidentID, in.Result.ErrorKind, &startedAt, reopened
			p.lateAt(in)
		case machine.KindResolved:
			incident = incidentID
			resolved := in.Result.CheckedAt.UTC()
			p.IncidentID, p.StartedAt, p.ResolvedAt = incidentID, &startedAt, &resolved
			p.DurationSeconds = int64(resolved.Sub(startedAt).Seconds())
			p.lateAt(in)
		case machine.KindTLSExpiring:
			na := in.Result.TLSNotAfter.UTC()
			days := int(na.Sub(in.Now).Hours() / 24)
			p.TLSNotAfter, p.DaysLeft = &na, &days
		}
		raw, err := json.Marshal(p)
		if err != nil {
			return fmt.Errorf("incidents: payload: %w", err)
		}
		targets := make([]channelEvents, 0, len(channels))
		if kind == machine.KindResolved {
			targets = append(targets, resolvedTo...)
		} else {
			for _, ch := range channels {
				targets = append(targets, channelEvents(ch))
			}
		}
		for _, ch := range targets {
			if !slices.Contains(ch.Events, eventOf(kind)) {
				continue
			}
			if err := q.InsertDelivery(ctx, incidentsdb.InsertDeliveryParams{
				ID: uuidv7.New(), TenantID: in.TenantID, Kind: string(kind), MonitorID: &in.MonitorID,
				IncidentID: incident, ChannelID: ch.ID, Payload: raw,
			}); err != nil {
				return fmt.Errorf("incidents: enqueue %s: %w", kind, err)
			}
		}
	}
	return nil
}

// ResolveOpen resolves the monitor's open incident, if any, with reason (ReasonPaused,
// ReasonDeleted or ReasonURLChanged) and without a notification. tx must be a tenant transaction of
// tenantID; it is called by the monitors module on pause and delete.
func (s *Service) ResolveOpen(ctx context.Context, tx pgx.Tx, tenantID, monitorID uuid.UUID, reason string) error {
	q := incidentsdb.New(tx)
	st, err := q.LockMonitorState(ctx, incidentsdb.LockMonitorStateParams{TenantID: tenantID, MonitorID: monitorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMonitorNotFound
	}
	if err != nil {
		return fmt.Errorf("incidents: lock monitor state: %w", err)
	}
	if st.CurrentIncidentID == nil {
		return nil
	}
	res, err := q.ResolveIncident(ctx, incidentsdb.ResolveIncidentParams{TenantID: tenantID, ID: *st.CurrentIncidentID, ResolveReason: &reason})
	switch {
	case err == nil:
		if err := systemEvent(ctx, tx, tenantID, *st.CurrentIncidentID, *res.ResolvedAt, "resolved", map[string]any{"reason": reason}); err != nil {
			return err
		}
	case !errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("incidents: resolve %s: %w", reason, err)
	}
	if err := q.ClearCurrentIncident(ctx, incidentsdb.ClearCurrentIncidentParams{TenantID: tenantID, MonitorID: monitorID}); err != nil {
		return fmt.Errorf("incidents: clear current incident: %w", err)
	}
	return nil
}

// StillDown reports whether incidentID is open and its monitor, if it has one, notifies and is neither
// paused nor deleted, and whether a person acknowledged it (then a reminder is not sent any more). tx must be a
// tenant transaction of tenantID; jobs checks it before sending a queued reminder.
func StillDown(ctx context.Context, tx pgx.Tx, tenantID, incidentID uuid.UUID) (down, acknowledged bool, err error) {
	acknowledged, err = incidentsdb.New(tx).IncidentStillDown(ctx, incidentsdb.IncidentStillDownParams{TenantID: tenantID, IncidentID: incidentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("incidents: still down: %w", err)
	}
	return true, acknowledged, nil
}

// StillRouted reports whether a queued delivery may still go to its channel: the channel is
// organization-wide or belongs to the monitor's current project. jobs checks it before
// sending, so a move of the monitor or the channel after the row was queued fails the row.
func StillRouted(ctx context.Context, tx pgx.Tx, tenantID, monitorID, channelID uuid.UUID) (bool, error) {
	ok, err := incidentsdb.New(tx).DeliveryStillRouted(ctx, incidentsdb.DeliveryStillRoutedParams{TenantID: tenantID, MonitorID: monitorID, ChannelID: channelID})
	if err != nil {
		return false, fmt.Errorf("incidents: still routed: %w", err)
	}
	return ok, nil
}

// payloadBase and payload are the outbox payload: what the Slack message needs and no
// secret. The URL is reduced to scheme, host and path because query strings often carry tokens.
type payloadBase struct {
	MonitorID   uuid.UUID `json:"monitorId"`
	MonitorName string    `json:"monitorName"`
	URL         string    `json:"url"`
}

type payload struct {
	payloadBase
	IncidentID      *uuid.UUID `json:"incidentId,omitempty"`
	Reason          string     `json:"reason,omitempty"`
	StartedAt       *time.Time `json:"startedAt,omitempty"`
	ResolvedAt      *time.Time `json:"resolvedAt,omitempty"`
	DurationSeconds int64      `json:"durationSeconds,omitempty"`
	TLSNotAfter     *time.Time `json:"tlsNotAfter,omitempty"`
	DaysLeft        *int       `json:"daysLeft,omitempty"`
	// Late and ObservedAt: the result was replayed, and this is when Proreta received it.
	Late       bool       `json:"late,omitempty"`
	ObservedAt *time.Time `json:"observedAt,omitempty"`
	// Reopened: the failure reopened the incident that recovered a moment ago.
	Reopened bool `json:"reopened,omitempty"`
}

func (p *payload) lateAt(in ResultInput) {
	if in.Late {
		at := in.Now.UTC()
		p.Late, p.ObservedAt = true, &at
	}
}

func displayURL(config []byte) string {
	var c struct {
		URL  string `json:"url"`
		Host string `json:"host"`
		Port int    `json:"port"`
	}
	if json.Unmarshal(config, &c) != nil {
		return ""
	}
	if c.Host != "" {
		// A tcp monitor has no URL; this is how its target reads in a message.
		return "tcp://" + net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return ""
	}
	return (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path}).String()
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func derefTime(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ChatState is what a chat message about an incident may say.
type ChatState struct {
	Acknowledged, Resolved bool
	// Secret: a restricted or security incident, which never appears in a chat.
	Secret bool
}

// StateForChat returns the ChatState of an incident. tx is a tenant transaction (jobs).
func StateForChat(ctx context.Context, tx pgx.Tx, tenantID, incidentID uuid.UUID) (ChatState, error) {
	r, err := incidentsdb.New(tx).IncidentChatState(ctx, incidentsdb.IncidentChatStateParams{TenantID: tenantID, ID: incidentID})
	if err != nil {
		return ChatState{}, fmt.Errorf("incidents: chat state: %w", err)
	}
	return ChatState(r), nil
}
