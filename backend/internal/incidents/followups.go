package incidents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Follow-up statuses. A follow-up is never deleted: one that will not be done is not_doing.
const (
	FollowupOutstanding = "outstanding"
	FollowupCompleted   = "completed"
	FollowupNotDoing    = "not_doing"
)

// Followup is an action item of an incident.
type Followup struct {
	ID uuid.UUID
	// IncidentID or FindingID is set, never both.
	IncidentID  *uuid.UUID
	FindingID   *uuid.UUID
	Title       string
	OwnerUserID *uuid.UUID
	Status      string
	// DueOn is a calendar day (UTC midnight).
	DueOn       *time.Time
	ExternalURL string
	Notes       string
	CreatedBy   *uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
	CompletedAt *time.Time
}

// FollowupInput creates or (with pointers left nil meaning unchanged) updates a follow-up.
type FollowupInput struct {
	Title       *string
	OwnerUserID *uuid.UUID
	ClearOwner  bool
	Status      *string
	DueOn       *time.Time
	ClearDueOn  bool
	ExternalURL *string
	Notes       *string
}

func validateFollowup(verr *validation.Error, f Followup) {
	if t := strings.TrimSpace(f.Title); t == "" || utf8.RuneCountInString(t) > 200 {
		verr.Add("title", "1 to 200 characters")
	}
	if f.Status != FollowupOutstanding && f.Status != FollowupCompleted && f.Status != FollowupNotDoing {
		verr.Add("status", "must be outstanding, completed or not_doing")
	}
	if f.ExternalURL != "" {
		if err := validateExternalURL(f.ExternalURL); err != nil {
			verr.Add("externalUrl", err.Error())
		}
	}
	if utf8.RuneCountInString(f.Notes) > 4000 {
		verr.Add("notes", "at most 4000 characters")
	}
}

func (in FollowupInput) apply(f *Followup) {
	set(&f.Title, in.Title)
	set(&f.ExternalURL, in.ExternalURL)
	if in.Notes != nil {
		f.Notes = *in.Notes
	}
	if in.Status != nil {
		f.Status = *in.Status
	}
	if in.OwnerUserID != nil {
		f.OwnerUserID = in.OwnerUserID
	}
	if in.ClearOwner {
		f.OwnerUserID = nil
	}
	if in.DueOn != nil {
		d := day(*in.DueOn)
		f.DueOn = &d
	}
	if in.ClearDueOn {
		f.DueOn = nil
	}
}

// AddFollowup adds an action item (at most MaxFollowups per incident).
func (m *Manager) AddFollowup(ctx context.Context, a Actor, incidentID uuid.UUID, in FollowupInput) (Followup, error) {
	f := Followup{Status: FollowupOutstanding}
	in.Status = nil
	in.apply(&f)
	verr := &validation.Error{}
	validateFollowup(verr, f)
	if err := verr.Err(); err != nil {
		return Followup{}, err
	}
	var out Followup
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, incidentID, "incident.update")
		if err != nil {
			return err
		}
		if f.OwnerUserID != nil {
			if err := m.checkPersonFor(ctx, q, a.TenantID, cur, *f.OwnerUserID, "ownerUserId", true); err != nil {
				return err
			}
		}
		n, err := q.CountFollowups(ctx, incidentsdb.CountFollowupsParams{TenantID: a.TenantID, IncidentID: &incidentID})
		if err != nil {
			return fmt.Errorf("incidents: follow-ups: %w", err)
		}
		if n >= MaxFollowups {
			return fmt.Errorf("%w: at most %d follow-ups per incident", ErrLimit, MaxFollowups)
		}
		id, user := uuidv7.New(), a.UserID
		if err := q.InsertFollowup(ctx, incidentsdb.InsertFollowupParams{
			ID: id, TenantID: a.TenantID, IncidentID: &incidentID, Title: strings.TrimSpace(f.Title), OwnerUserID: f.OwnerUserID,
			DueOn: toDate(f.DueOn), ExternalUrl: nonEmpty(f.ExternalURL), Notes: f.Notes, CreatedBy: &user,
		}); err != nil {
			return fmt.Errorf("incidents: add follow-up: %w", err)
		}
		data := map[string]any{"followupId": id.String()}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: "followup_added", Audience: AudienceInternal, Body: f.Title, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.followup_added", "incident", incidentID, data); err != nil {
			return err
		}
		out, err = getFollowup(ctx, q, a.TenantID, id)
		return err
	})
	return out, err
}

// UpdateFollowup changes an action item; completed records completed_at.
func (m *Manager) UpdateFollowup(ctx context.Context, a Actor, incidentID, id uuid.UUID, in FollowupInput) (Followup, error) {
	var out Followup
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, incidentID, "incident.update")
		if err != nil {
			return err
		}
		f, err := getFollowup(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		if f.IncidentID == nil || *f.IncidentID != incidentID {
			return ErrNotFound
		}
		before := f
		in.apply(&f)
		verr := &validation.Error{}
		validateFollowup(verr, f)
		if err := verr.Err(); err != nil {
			return err
		}
		if f.OwnerUserID != nil && !isUser(before.OwnerUserID, *f.OwnerUserID) {
			if err := m.checkPersonFor(ctx, q, a.TenantID, cur, *f.OwnerUserID, "ownerUserId", true); err != nil {
				return err
			}
		}
		completed := f.CompletedAt
		switch {
		case f.Status == FollowupCompleted && completed == nil:
			now := m.now()
			completed = &now
		case f.Status != FollowupCompleted:
			completed = nil
		}
		if err := q.UpdateFollowup(ctx, incidentsdb.UpdateFollowupParams{
			Title: strings.TrimSpace(f.Title), OwnerUserID: f.OwnerUserID, Status: f.Status, DueOn: toDate(f.DueOn),
			ExternalUrl: nonEmpty(f.ExternalURL), Notes: f.Notes, CompletedAt: completed, TenantID: a.TenantID, ID: id,
		}); err != nil {
			return fmt.Errorf("incidents: update follow-up: %w", err)
		}
		data := map[string]any{"followupId": id.String(), "status": f.Status}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: "followup_changed", Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.followup_changed", "incident", incidentID, data); err != nil {
			return err
		}
		out, err = getFollowup(ctx, q, a.TenantID, id)
		return err
	})
	return out, err
}

// DeleteFollowup removes an action item. Whoever added it may, and so may anyone with
// incident.manage; the timeline keeps a "followup_changed" entry that says it was removed.
func (m *Manager) DeleteFollowup(ctx context.Context, a Actor, incidentID, id uuid.UUID) error {
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, incidentID, "incident.update")
		if err != nil {
			return err
		}
		f, err := getFollowup(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		if f.IncidentID == nil || *f.IncidentID != incidentID {
			return ErrNotFound
		}
		if !isUser(f.CreatedBy, a.UserID) && !a.can(cur, "incident.manage") {
			return authz.ErrProjectForbidden
		}
		if err := q.DeleteFollowup(ctx, incidentsdb.DeleteFollowupParams{TenantID: a.TenantID, ID: id}); err != nil {
			return fmt.Errorf("incidents: delete follow-up: %w", err)
		}
		data := map[string]any{"followupId": id.String(), "removed": true, "status": f.Status}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: "followup_changed", Audience: AudienceInternal, Body: f.Title, Data: data}); err != nil {
			return err
		}
		return m.audit(ctx, tx, a, "incident.followup_removed", "incident", incidentID, data)
	})
}

// DeleteFindingFollowup removes an action item of a finding (security.manage).
func (m *Manager) DeleteFindingFollowup(ctx context.Context, a Actor, findingID, id uuid.UUID) error {
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := m.manageableFinding(ctx, q, a, findingID); err != nil {
			return err
		}
		f, err := getFollowup(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		if f.FindingID == nil || *f.FindingID != findingID {
			return ErrNotFound
		}
		if err := q.DeleteFollowup(ctx, incidentsdb.DeleteFollowupParams{TenantID: a.TenantID, ID: id}); err != nil {
			return fmt.Errorf("incidents: delete follow-up: %w", err)
		}
		return m.audit(ctx, tx, a, "security.finding_followup_removed", "security_finding", findingID,
			map[string]any{"followupId": id.String(), "status": f.Status})
	})
}

// ListFollowups returns the action items of an incident, oldest first.
func (m *Manager) ListFollowups(ctx context.Context, a Actor, incidentID uuid.UUID) ([]Followup, error) {
	var out []Followup
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		if _, err := m.load(ctx, q, a, incidentID, false); err != nil {
			return err
		}
		rows, err := q.ListFollowups(ctx, incidentsdb.ListFollowupsParams{TenantID: a.TenantID, IncidentID: &incidentID})
		if err != nil {
			return fmt.Errorf("incidents: follow-ups: %w", err)
		}
		out = make([]Followup, 0, len(rows))
		for _, r := range rows {
			out = append(out, followupFrom(incidentsdb.GetFollowupRow(r)))
		}
		return nil
	})
	return out, err
}

func getFollowup(ctx context.Context, q *incidentsdb.Queries, tenantID, id uuid.UUID) (Followup, error) {
	r, err := q.GetFollowup(ctx, incidentsdb.GetFollowupParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Followup{}, ErrNotFound
	}
	if err != nil {
		return Followup{}, fmt.Errorf("incidents: follow-up: %w", err)
	}
	return followupFrom(r), nil
}

func followupFrom(r incidentsdb.GetFollowupRow) Followup {
	return Followup{ID: r.ID, IncidentID: r.IncidentID, FindingID: r.FindingID, Title: r.Title, OwnerUserID: r.OwnerUserID, Status: r.Status, DueOn: fromDate(r.DueOn),
		ExternalURL: deref(r.ExternalUrl), Notes: r.Notes, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, CompletedAt: r.CompletedAt}
}

func day(t time.Time) time.Time {
	y, mo, d := t.Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)
}

func toDate(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: day(*t), Valid: true}
}

func fromDate(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := day(d.Time)
	return &t
}

// AddFindingFollowup adds an action item to a security finding (security.manage, at most MaxFollowups).
func (m *Manager) AddFindingFollowup(ctx context.Context, a Actor, findingID uuid.UUID, in FollowupInput) (Followup, error) {
	f := Followup{Status: FollowupOutstanding}
	in.Status = nil
	in.apply(&f)
	verr := &validation.Error{}
	validateFollowup(verr, f)
	if err := verr.Err(); err != nil {
		return Followup{}, err
	}
	var out Followup
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.manageableFinding(ctx, q, a, findingID)
		if err != nil {
			return err
		}
		if f.OwnerUserID != nil {
			if err := m.checkFindingPerson(ctx, q, a.TenantID, cur.ProjectID, *f.OwnerUserID, "ownerUserId"); err != nil {
				return err
			}
		}
		n, err := q.CountFindingFollowups(ctx, incidentsdb.CountFindingFollowupsParams{TenantID: a.TenantID, FindingID: &findingID})
		if err != nil {
			return fmt.Errorf("incidents: follow-ups: %w", err)
		}
		if n >= MaxFollowups {
			return fmt.Errorf("%w: at most %d follow-ups per finding", ErrLimit, MaxFollowups)
		}
		id, user := uuidv7.New(), a.UserID
		if err := q.InsertFindingFollowup(ctx, incidentsdb.InsertFindingFollowupParams{
			ID: id, TenantID: a.TenantID, FindingID: &findingID, Title: strings.TrimSpace(f.Title), OwnerUserID: f.OwnerUserID,
			DueOn: toDate(f.DueOn), ExternalUrl: nonEmpty(f.ExternalURL), Notes: f.Notes, CreatedBy: &user,
		}); err != nil {
			return fmt.Errorf("incidents: add follow-up: %w", err)
		}
		if err := m.audit(ctx, tx, a, "security.finding_followup_added", "security_finding", findingID, map[string]any{"followupId": id.String()}); err != nil {
			return err
		}
		out, err = getFollowup(ctx, q, a.TenantID, id)
		return err
	})
	return out, err
}

// UpdateFindingFollowup changes an action item of a finding; completed records completed_at.
func (m *Manager) UpdateFindingFollowup(ctx context.Context, a Actor, findingID, id uuid.UUID, in FollowupInput) (Followup, error) {
	var out Followup
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.manageableFinding(ctx, q, a, findingID)
		if err != nil {
			return err
		}
		f, err := getFollowup(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		if f.FindingID == nil || *f.FindingID != findingID {
			return ErrNotFound
		}
		before := f
		in.apply(&f)
		verr := &validation.Error{}
		validateFollowup(verr, f)
		if err := verr.Err(); err != nil {
			return err
		}
		if f.OwnerUserID != nil && !isUser(before.OwnerUserID, *f.OwnerUserID) {
			if err := m.checkFindingPerson(ctx, q, a.TenantID, cur.ProjectID, *f.OwnerUserID, "ownerUserId"); err != nil {
				return err
			}
		}
		completed := f.CompletedAt
		switch {
		case f.Status == FollowupCompleted && completed == nil:
			now := m.now()
			completed = &now
		case f.Status != FollowupCompleted:
			completed = nil
		}
		if err := q.UpdateFollowup(ctx, incidentsdb.UpdateFollowupParams{
			Title: strings.TrimSpace(f.Title), OwnerUserID: f.OwnerUserID, Status: f.Status, DueOn: toDate(f.DueOn),
			ExternalUrl: nonEmpty(f.ExternalURL), Notes: f.Notes, CompletedAt: completed, TenantID: a.TenantID, ID: id,
		}); err != nil {
			return fmt.Errorf("incidents: update follow-up: %w", err)
		}
		if err := m.audit(ctx, tx, a, "security.finding_followup_changed", "security_finding", findingID,
			map[string]any{"followupId": id.String(), "status": f.Status}); err != nil {
			return err
		}
		out, err = getFollowup(ctx, q, a.TenantID, id)
		return err
	})
	return out, err
}

// ListFindingFollowups returns the action items of a finding the actor may read, oldest first.
func (m *Manager) ListFindingFollowups(ctx context.Context, a Actor, findingID uuid.UUID) ([]Followup, error) {
	var out []Followup
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		if _, err := m.findingFor(ctx, q, a, findingID); err != nil {
			return err
		}
		rows, err := q.ListFindingFollowups(ctx, incidentsdb.ListFindingFollowupsParams{TenantID: a.TenantID, FindingID: &findingID})
		if err != nil {
			return fmt.Errorf("incidents: follow-ups: %w", err)
		}
		out = make([]Followup, 0, len(rows))
		for _, r := range rows {
			out = append(out, followupFrom(incidentsdb.GetFollowupRow(r)))
		}
		return nil
	})
	return out, err
}

// manageableFinding loads a finding the actor may read and change.
func (m *Manager) manageableFinding(ctx context.Context, q *incidentsdb.Queries, a Actor, id uuid.UUID) (Finding, error) {
	cur, err := m.findingFor(ctx, q, a, id)
	if err != nil {
		return Finding{}, err
	}
	if !canFinding(a, cur, "security.manage") {
		return Finding{}, authz.ErrProjectForbidden
	}
	return cur, nil
}
