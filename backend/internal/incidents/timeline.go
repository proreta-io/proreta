package incidents

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Audiences of a timeline entry: public entries are what a status page may show.
const (
	AudienceInternal = "internal"
	AudiencePublic   = "public"
)

// Event is one timeline entry. Entries are never changed; a redacted entry keeps its kind, time
// and author but loses its text and data.
type Event struct {
	ID          uuid.UUID
	IncidentID  uuid.UUID
	At          time.Time
	Kind        string
	Audience    string
	ActorUserID *uuid.UUID
	// ActorLabel is the author's name when the entry was written; empty for the system and after
	// the author's account was deleted.
	ActorLabel string
	Body       string
	Data       map[string]any
	RedactedAt *time.Time
	RedactedBy *uuid.UUID
}

type eventInput struct {
	Kind, Audience, Body string
	Data                 map[string]any
}

// appendEvent writes a timeline entry by the actor, within the per-incident caps: notes, updates
// and evidence stop at MaxEvents entries, other entries at MaxTimeline, and the entries that
// acknowledge or close an incident or take it off a page always go in, so a full timeline never
// blocks them. Entries of the monitor and its automatic pages do not count: a flapping one writes thousands. The caller holds the incident's row lock, so the count is exact.
func (m *Manager) appendEvent(ctx context.Context, q *incidentsdb.Queries, a Actor, incidentID uuid.UUID, in eventInput) (Event, error) {
	if !closing(in) {
		n, err := q.CountEvents(ctx, incidentsdb.CountEventsParams{TenantID: a.TenantID, IncidentID: incidentID})
		if err != nil {
			return Event{}, fmt.Errorf("incidents: count events: %w", err)
		}
		switch {
		case annotation(in.Kind) && n >= MaxEvents:
			return Event{}, fmt.Errorf("%w: at most %d timeline entries per incident", ErrLimit, MaxEvents)
		case n >= MaxTimeline:
			return Event{}, fmt.Errorf("%w: at most %d timeline entries per incident, including changes", ErrLimit, MaxTimeline)
		}
	}
	label, err := q.UserLabel(ctx, a.UserID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Event{}, fmt.Errorf("incidents: actor: %w", err)
	}
	user := a.UserID
	return insertEvent(ctx, q, a.TenantID, incidentID, m.now(), &user, label, in)
}

// annotation reports whether an entry is free text people add (capped at MaxEvents).
func annotation(kind string) bool {
	return kind == "note_added" || kind == "update_posted" || kind == "evidence_added"
}

// closing reports whether an entry acknowledges or resolves the incident or takes it off a status
// page: each can happen at most once per incident, resolve or publication, so they need no cap of
// their own.
func closing(in eventInput) bool {
	return in.Kind == "acknowledged" || in.Kind == "page_unpublished" || (in.Kind == "status_changed" && in.Data["to"] == StatusResolved)
}

func insertEvent(ctx context.Context, q *incidentsdb.Queries, tenantID, incidentID uuid.UUID, at time.Time, actor *uuid.UUID, label string, in eventInput) (Event, error) {
	data := in.Data
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return Event{}, fmt.Errorf("incidents: event data: %w", err)
	}
	e := Event{ID: uuidv7.New(), IncidentID: incidentID, At: at.UTC(), Kind: in.Kind, Audience: defaultTo(in.Audience, AudienceInternal),
		ActorUserID: actor, ActorLabel: label, Body: in.Body, Data: data}
	if err := q.InsertEvent(ctx, incidentsdb.InsertEventParams{
		ID: e.ID, TenantID: tenantID, IncidentID: incidentID, At: e.At, Kind: e.Kind, Audience: e.Audience,
		ActorUserID: actor, ActorLabel: label, Body: in.Body, Data: raw,
	}); err != nil {
		return Event{}, fmt.Errorf("incidents: event %s: %w", in.Kind, err)
	}
	return e, nil
}

// systemEvent records an entry of the state machine (no person) in the caller's transaction.
func systemEvent(ctx context.Context, tx pgx.Tx, tenantID, incidentID uuid.UUID, at time.Time, kind string, data map[string]any) error {
	_, err := insertEvent(ctx, incidentsdb.New(tx), tenantID, incidentID, at, nil, "", eventInput{Kind: kind, Data: data})
	return err
}

// validateBody checks the text of an update or note.
func validateBody(verr *validation.Error, body string, required bool) {
	switch {
	case required && strings.TrimSpace(body) == "":
		verr.Add("body", "is required")
	case utf8.RuneCountInString(body) > MaxEventBody:
		verr.Add("body", fmt.Sprintf("at most %d characters", MaxEventBody))
	}
}

// PostUpdate adds an update to the timeline: audience public (what a status page shows) or
// internal (a note). Allowed on every incident, automatic ones included.
func (m *Manager) PostUpdate(ctx context.Context, a Actor, id uuid.UUID, body, audience string) (Event, error) {
	verr := &validation.Error{}
	validateBody(verr, body, true)
	if audience != AudienceInternal && audience != AudiencePublic {
		verr.Add("audience", "must be internal or public")
	}
	if err := verr.Err(); err != nil {
		return Event{}, err
	}
	kind := "update_posted"
	if audience == AudienceInternal {
		kind = "note_added"
	}
	return m.annotate(ctx, a, id, "incident.update_posted", eventInput{Kind: kind, Audience: audience, Body: body}, map[string]any{"audience": audience})
}

// AddEvidence records an internal note about a piece of evidence with its SHA-256 (64 hex
// characters). No file is stored.
func (m *Manager) AddEvidence(ctx context.Context, a Actor, id uuid.UUID, body, sha256 string) (Event, error) {
	verr := &validation.Error{}
	validateBody(verr, body, true)
	sha256 = strings.ToLower(strings.TrimSpace(sha256))
	if b, err := hex.DecodeString(sha256); err != nil || len(b) != 32 {
		verr.Add("sha256", "must be 64 hexadecimal characters")
	}
	if err := verr.Err(); err != nil {
		return Event{}, err
	}
	return m.annotate(ctx, a, id, "incident.evidence_added", eventInput{Kind: "evidence_added", Audience: AudienceInternal, Body: body,
		Data: map[string]any{"sha256": sha256}}, nil)
}

func (m *Manager) annotate(ctx context.Context, a Actor, id uuid.UUID, action string, in eventInput, meta map[string]any) (Event, error) {
	var out Event
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		if out, err = m.appendEvent(ctx, q, a, id, in); err != nil {
			return err
		}
		if meta == nil {
			meta = map[string]any{}
		}
		meta["eventId"] = out.ID.String()
		if err := m.audit(ctx, tx, a, action, "incident", id, meta); err != nil {
			return err
		}
		if in.Audience != AudiencePublic {
			return nil
		}
		// A public update shows on the status pages and goes to the channels.
		if err := m.refreshPages(ctx, q, tx, a, id); err != nil {
			return err
		}
		return m.notifyChange(ctx, q, a, cur, notify.EventIncidentUpdated, in.Body)
	})
	return out, err
}

// ListEvents returns the timeline oldest first; publicOnly keeps the public entries.
func (m *Manager) ListEvents(ctx context.Context, a Actor, id uuid.UUID, publicOnly bool, page pagecursor.Page) ([]Event, string, error) {
	size := pageSize(page)
	p := incidentsdb.ListEventsParams{TenantID: a.TenantID, IncidentID: id, PublicOnly: publicOnly, MaxRows: int32(size)} //nolint:gosec // pageSize caps it at MaxPage+1
	if page.After != nil {
		p.AfterAt, p.AfterID = &page.After.At, &page.After.ID
	}
	var out []Event
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		if _, err := m.load(ctx, q, a, id, false); err != nil {
			return err
		}
		rows, err := q.ListEvents(ctx, p)
		if err != nil {
			return fmt.Errorf("incidents: events: %w", err)
		}
		out = make([]Event, 0, len(rows))
		for _, r := range rows {
			e := Event{ID: r.ID, IncidentID: id, At: r.At, Kind: r.Kind, Audience: r.Audience, ActorUserID: r.ActorUserID,
				ActorLabel: r.ActorLabel, Body: r.Body, RedactedAt: r.RedactedAt, RedactedBy: r.RedactedBy}
			if err := json.Unmarshal(r.Data, &e.Data); err != nil {
				return fmt.Errorf("incidents: event data: %w", err)
			}
			out = append(out, e)
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	events, next := pagecursor.Trim(pagecursor.Page{Limit: size - 1, After: page.After}, out, func(e Event) pagecursor.Position {
		return pagecursor.Position{At: e.At, ID: e.ID}
	})
	return events, next, nil
}

// Redact replaces the text and data of one entry (an update, note, evidence or status message) and
// adds a "redacted" entry that says who did it and why. The original is not kept anywhere.
func (m *Manager) Redact(ctx context.Context, a Actor, incidentID, eventID uuid.UUID, reason string) (Event, error) {
	verr := &validation.Error{}
	reason = strings.TrimSpace(reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		verr.Add("reason", "1 to 500 characters")
	}
	if err := verr.Err(); err != nil {
		return Event{}, err
	}
	var out Event
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := m.loadFor(ctx, q, a, incidentID, "incident.manage"); err != nil {
			return err
		}
		owner, err := q.GetEventIncident(ctx, incidentsdb.GetEventIncidentParams{TenantID: a.TenantID, ID: eventID})
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != incidentID) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("incidents: event: %w", err)
		}
		ok, err := q.RedactEvent(ctx, incidentsdb.RedactEventParams{ID: eventID, Actor: a.UserID})
		if err != nil {
			return fmt.Errorf("incidents: redact: %w", err)
		}
		if !ok {
			return fmt.Errorf("%w: the entry is already redacted or has no text", ErrInvalidTransition)
		}
		// The marker bypasses the cap: a full timeline must still be redactable.
		label, err := q.UserLabel(ctx, a.UserID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("incidents: actor: %w", err)
		}
		user := a.UserID
		if out, err = insertEvent(ctx, q, a.TenantID, incidentID, m.now(), &user, label, eventInput{Kind: "redacted", Audience: AudienceInternal,
			Body: reason, Data: map[string]any{"eventId": eventID.String()}}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.event_redacted", "incident", incidentID, map[string]any{"eventId": eventID.String()}); err != nil {
			return err
		}
		return m.refreshPages(ctx, q, tx, a, incidentID)
	})
	return out, err
}

// RecordPaged writes that a page to person started, in the caller's transaction, and returns the
// incident. ErrResolved when it is over; ErrNotFound also for a restricted or security incident, which
// never appears in a chat.
func (m *Manager) RecordPaged(ctx context.Context, tx pgx.Tx, a Actor, id, person uuid.UUID) (Incident, error) {
	q := incidentsdb.New(tx)
	in, err := m.load(ctx, q, a, id, true)
	if err != nil {
		return Incident{}, err
	}
	if in.Visibility != VisibilityTenant || in.Source == SourceSecurity {
		return Incident{}, ErrNotFound
	}
	if in.ResolvedAt != nil {
		return Incident{}, ErrResolved
	}
	_, err = m.appendEvent(ctx, q, a, id, eventInput{Kind: "paged", Audience: AudienceInternal, Data: map[string]any{"userId": person}})
	return in, err
}

// RecordPagedBySystem writes that an automatic page to person covers the incident. tx is a tenant transaction (jobs).
func RecordPagedBySystem(ctx context.Context, tx pgx.Tx, tenantID, incidentID, person uuid.UUID) error {
	return systemEvent(ctx, tx, tenantID, incidentID, time.Now(), "paged", map[string]any{"userId": person})
}

// RecordPageEnded writes the end of a page. actor is the person who answered, nil for the system.
func RecordPageEnded(ctx context.Context, tx pgx.Tx, tenantID, incidentID uuid.UUID, actor *uuid.UUID, data map[string]any) error {
	q := incidentsdb.New(tx)
	label := ""
	if actor != nil {
		var err error
		if label, err = q.UserLabel(ctx, *actor); err != nil {
			return fmt.Errorf("incidents: actor: %w", err)
		}
	}
	_, err := insertEvent(ctx, q, tenantID, incidentID, time.Now(), actor, label, eventInput{Kind: "page_ended", Data: data})
	return err
}
