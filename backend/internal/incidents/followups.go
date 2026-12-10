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
	ID          uuid.UUID
	IncidentID  uuid.UUID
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
		n, err := q.CountFollowups(ctx, incidentsdb.CountFollowupsParams{TenantID: a.TenantID, IncidentID: incidentID})
		if err != nil {
			return fmt.Errorf("incidents: follow-ups: %w", err)
		}
		if n >= MaxFollowups {
			return fmt.Errorf("%w: at most %d follow-ups per incident", ErrLimit, MaxFollowups)
		}
		id, user := uuidv7.New(), a.UserID
		if err := q.InsertFollowup(ctx, incidentsdb.InsertFollowupParams{
			ID: id, TenantID: a.TenantID, IncidentID: incidentID, Title: strings.TrimSpace(f.Title), OwnerUserID: f.OwnerUserID,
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
		if f.IncidentID != incidentID {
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

// ListFollowups returns the action items of an incident, oldest first.
func (m *Manager) ListFollowups(ctx context.Context, a Actor, incidentID uuid.UUID) ([]Followup, error) {
	var out []Followup
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		if _, err := m.load(ctx, q, a, incidentID, false); err != nil {
			return err
		}
		rows, err := q.ListFollowups(ctx, incidentsdb.ListFollowupsParams{TenantID: a.TenantID, IncidentID: incidentID})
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
	return Followup{ID: r.ID, IncidentID: r.IncidentID, Title: r.Title, OwnerUserID: r.OwnerUserID, Status: r.Status, DueOn: fromDate(r.DueOn),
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
