// Package pages calls the on-call person about an incident and follows the answer. It owns the tables
// pages, page_plans and page_incidents. The api starts and acknowledges pages; jobs sends them
// (send.go) and starts the planned ones (automatic.go).
package pages

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/proreta-io/proreta/backend/internal/audit"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
)

// States of a page. Waiting and active are running; no_answer can still become acknowledged.
const (
	StateWaiting      = "waiting"
	StateActive       = "active"
	StateAcknowledged = "acknowledged"
	StateNoAnswer     = "no_answer"
	StateFailed       = "failed"
	StateCancelled    = "cancelled"
)

// Why nobody can be paged.
const (
	ProblemNoSchedule  = "no_schedule"
	ProblemGap         = "gap"
	ProblemUnavailable = "unavailable"
	ProblemNotLinked   = "not_linked"
	ProblemSelf        = "self"
)

// Audit actions.
const (
	ActionCreated      = "page.created"
	ActionAcknowledged = "page.acknowledged"
)

// MaxReason bounds the reason, in characters.
const MaxReason = 500

// severity of an incident that a page opens.
const severity = "sev2"

var (
	// ErrBusy: a page for the incident is running.
	ErrBusy = errors.New("pages: the incident has a running page")
	// ErrNotFound: no such page for this person.
	ErrNotFound = errors.New("pages: not found")
)

// Deps are the collaborators of the Service.
type Deps struct {
	Pool      *db.Pool
	Incidents *incidents.Manager
	OnCall    *oncall.Service
	Channels  *notify.Service
}

// Service starts and acknowledges pages.
type Service struct{ Deps }

// NewService returns a Service.
func NewService(d Deps) *Service { return &Service{d} }

// Target is who a page of a project would call.
type Target struct {
	Schedule string
	Person   oncall.Person
	Until    *time.Time
	// Problem is why nobody can be paged, empty when the page can start.
	Problem string
}

// Target returns the on-call person of a project. The actor needs oncall.read and incident.create there.
func (s *Service) Target(ctx context.Context, a incidents.Actor, projectID uuid.UUID) (Target, error) {
	if !a.Access.CanIn(projectID, "incident.create") {
		return Target{}, authz.ErrProjectForbidden
	}
	sc, err := s.OnCall.ForProject(ctx, oncall.Actor{TenantID: a.TenantID, IP: a.IP, Access: a.Access}, projectID)
	if err != nil {
		return Target{}, err
	}
	if sc == nil {
		return Target{Problem: ProblemNoSchedule}, nil
	}
	t := Target{Schedule: sc.Name, Person: sc.Now.Person, Until: sc.Now.Until}
	switch {
	case sc.Now.Duty == nil:
		t.Problem = ProblemGap
	case t.Person.ID == a.UserID:
		t.Problem = ProblemSelf
	case !t.Person.Available:
		t.Problem = ProblemUnavailable
	}
	if t.Problem != "" {
		return t, nil
	}
	err = db.WithTenantTx(ctx, s.Pool, a.TenantID, func(tx pgx.Tx) error {
		bot, err := s.Channels.Bot(ctx, tx)
		if err != nil && !errors.Is(err, notify.ErrNoBot) {
			return err
		}
		c, err := contact(ctx, tx, t.Person.ID, bot.ID)
		if err == nil && c.ChatID == 0 {
			t.Problem = ProblemNotLinked
		}
		return err
	})
	return t, err
}

// Input asks for a page.
type Input struct {
	// Key is unique in the organization: the same key returns the same page.
	Key       string
	ProjectID uuid.UUID
	// IncidentID is an open incident of the project; nil opens a new one with Reason as its title.
	IncidentID *uuid.UUID
	Reason     string
}

// Page is a stored page.
type Page struct {
	ID, IncidentID uuid.UUID
	State          string
	// Detail is why the page failed or ended without the person, empty otherwise.
	Detail     string
	PersonName string
	// New: this call stored the page.
	New bool
	// Open are the incidents that an acknowledge of the page is about (only from Acknowledge).
	Open []uuid.UUID
}

// Start stores the page, with its new incident and the timeline entry, in one transaction; jobs sends
// it. When the target has a problem, nothing is stored and the page is empty.
func (s *Service) Start(ctx context.Context, a incidents.Actor, in Input) (Page, Target, error) {
	if p, err := s.byKey(ctx, a.TenantID, in.Key); !errors.Is(err, ErrNotFound) {
		return p, Target{}, err
	}
	t, err := s.Target(ctx, a, in.ProjectID)
	if err != nil || t.Problem != "" {
		return Page{}, t, err
	}
	insert := func(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
		inc, err := s.Incidents.RecordPaged(ctx, tx, a, id, t.Person.ID)
		if err != nil {
			return err
		}
		if inc.ProjectID == nil || *inc.ProjectID != in.ProjectID {
			return incidents.ErrNotFound
		}
		var automatic bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM page_open_incidents o JOIN pages p ON p.tenant_id = o.tenant_id AND p.id = o.page_id
			WHERE o.tenant_id = $1 AND o.incident_id = $2 AND p.state IN ('waiting', 'active'))`, a.TenantID, id).Scan(&automatic); err != nil {
			return fmt.Errorf("pages: running: %w", err)
		}
		if automatic {
			return ErrBusy
		}
		page := uuidv7.New()
		if _, err := tx.Exec(ctx, `INSERT INTO pages (tenant_id, id, key, origin, method, incident_id, incident_acknowledged, person_id, caller_id, reason)
			VALUES ($1, $2, $3, 'manual', 'telegram', $4, $5, $6, $7, $8)`,
			a.TenantID, page, in.Key, id, inc.AcknowledgedAt != nil, t.Person.ID, a.UserID, in.Reason); err != nil {
			return fmt.Errorf("pages: insert: %w", err)
		}
		return audit.Record(ctx, tx, audit.Entry{TenantID: a.TenantID, ActorUserID: &a.UserID, Action: ActionCreated, EntityType: "page", EntityID: page.String(),
			Metadata: map[string]any{"incidentId": id, "personUserId": t.Person.ID, "method": "telegram", "origin": "manual"}, IP: a.IP})
	}
	if in.IncidentID != nil {
		err = db.WithTenantTx(ctx, s.Pool, a.TenantID, func(tx pgx.Tx) error { return insert(ctx, tx, *in.IncidentID) })
	} else {
		create := incidents.CreateInput{ProjectID: in.ProjectID, Title: in.Reason, Severity: severity, Status: incidents.StatusOpen}
		if title := []rune(in.Reason); len(title) > incidents.MaxTitle {
			create.Title, create.Summary = string(title[:incidents.MaxTitle]), in.Reason
		}
		create.Then = func(ctx context.Context, tx pgx.Tx, i incidents.Incident) error { return insert(ctx, tx, i.ID) }
		_, err = s.Incidents.Create(ctx, a, create)
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		switch pg.ConstraintName {
		case "pages_key": // the same request at the same time
		case "pages_running":
			return Page{}, t, ErrBusy
		default:
			return Page{}, t, err
		}
	} else if err != nil {
		return Page{}, t, err
	}
	stored := err == nil
	p, err := s.byKey(ctx, a.TenantID, in.Key)
	p.New = stored
	return p, t, err
}

func (s *Service) byKey(ctx context.Context, tenantID uuid.UUID, key string) (Page, error) {
	var p Page
	err := db.WithTenantTx(ctx, s.Pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT p.id, p.incident_id, p.state, c.name FROM pages p, page_contact(p.person_id) c WHERE p.tenant_id = $1 AND p.key = $2`,
			tenantID, key).Scan(&p.ID, &p.IncidentID, &p.State, &p.PersonName)
	})
	p.PersonName = notify.PersonName(p.PersonName)
	if errors.Is(err, pgx.ErrNoRows) {
		return Page{}, ErrNotFound
	}
	if err != nil {
		return Page{}, fmt.Errorf("pages: find: %w", err)
	}
	return p, nil
}

// Acknowledge records the answer of the paged person, also after the page ended without one. For
// anybody else the page does not exist. A second answer changes nothing.
func (s *Service) Acknowledge(ctx context.Context, a incidents.Actor, id uuid.UUID) (Page, error) {
	var p Page
	err := db.WithTenantTx(ctx, s.Pool, a.TenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id, incident_id, state, coalesce(detail, '') FROM pages WHERE tenant_id = $1 AND id = $2 AND person_id = $3 FOR UPDATE`,
			a.TenantID, id, a.UserID).Scan(&p.ID, &p.IncidentID, &p.State, &p.Detail)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("pages: load: %w", err)
		}
		if p.State != StateWaiting && p.State != StateActive && p.State != StateNoAnswer {
			return nil
		}
		p.State = StateAcknowledged
		p.Detail = ""
		if err := end(ctx, tx, a.TenantID, p, &a.UserID); err != nil {
			return err
		}
		return audit.Record(ctx, tx, audit.Entry{TenantID: a.TenantID, ActorUserID: &a.UserID, Action: ActionAcknowledged, EntityType: "page",
			EntityID: id.String(), Metadata: map[string]any{"incidentId": p.IncidentID}, IP: a.IP})
	})
	if err != nil {
		return p, err
	}
	// The incident to acknowledge is the one this was merged into, if any. An automatic page has several.
	err = db.WithTenantTx(ctx, s.Pool, a.TenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT coalesce(i.merged_into_id, i.id) FROM pages p JOIN incidents i ON i.tenant_id = p.tenant_id AND i.id = p.incident_id
				WHERE p.tenant_id = $1 AND p.id = $2 AND p.origin = 'manual'
			UNION SELECT incident_id FROM page_open_incidents WHERE tenant_id = $1 AND page_id = $2`, a.TenantID, id)
		if err != nil {
			return err
		}
		p.Open, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		return err
	})
	return p, err
}

// end stores the end state p.State with p.Detail and writes it to the timeline of the incidents.
func end(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, p Page, actor *uuid.UUID) error {
	var person *uuid.UUID
	if err := tx.QueryRow(ctx, `UPDATE pages SET state = $3, detail = NULLIF($4, ''), ended_at = now(), report_at = now(),
			reported_state = CASE WHEN caller_id IS NULL THEN $3 ELSE reported_state END
		WHERE tenant_id = $1 AND id = $2 RETURNING person_id`, tenantID, p.ID, p.State, p.Detail).Scan(&person); err != nil {
		return fmt.Errorf("pages: end: %w", err)
	}
	return recordEnd(ctx, tx, tenantID, p, person, actor)
}

func recordEnd(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, p Page, person, actor *uuid.UUID) error {
	rows, err := tx.Query(ctx, `SELECT incident_id FROM pages WHERE tenant_id = $1 AND id = $2 UNION SELECT incident_id FROM page_incidents WHERE tenant_id = $1 AND page_id = $2
		ORDER BY 1`, tenantID, p.ID) // a merge locks its incidents in this order too
	if err != nil {
		return fmt.Errorf("pages: incidents: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("pages: incidents: %w", err)
	}
	for _, id := range ids {
		if err := incidents.RecordPageEnded(ctx, tx, tenantID, id, actor, map[string]any{"state": p.State, "userId": person, "reason": p.Detail}); err != nil {
			return err
		}
	}
	return nil
}
