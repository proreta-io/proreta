package incidents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Kinds of approval request. The column is open text so a new kind needs no migration, only a name here.
const ApprovalIncident = "incident"

// Approval states.
const (
	ApprovalPending  = "pending"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
)

// Approval is a request for somebody with authority to approve something about an incident.
type Approval struct {
	ID              uuid.UUID
	Kind            string
	Status          string
	RequestedFrom   string // who or what asked: a team, a person outside, an integration
	Note            string
	RequestedBy     *uuid.UUID
	RequestedByName string
	RequestedAt     time.Time
	DecidedBy       *uuid.UUID
	DecidedByName   string
	DecidedAt       *time.Time
	DecisionNote    string
}

// RequestApproval asks for an approval; one request per kind may be pending at a time.
func (m *Manager) RequestApproval(ctx context.Context, a Actor, incidentID uuid.UUID, kind, from, note string) (Incident, error) {
	verr := &validation.Error{}
	if kind != ApprovalIncident {
		verr.Add("kind", "unknown approval kind")
	}
	from, note = strings.TrimSpace(from), strings.TrimSpace(note)
	if len(from) > 200 {
		verr.Add("requestedFrom", "at most 200 bytes")
	}
	if len(note) > 2000 {
		verr.Add("note", "at most 2000 bytes")
	}
	if err := verr.Err(); err != nil {
		return Incident{}, err
	}
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := m.loadFor(ctx, q, a, incidentID, "incident.update"); err != nil {
			return err
		}
		user := a.UserID
		id := uuidv7.New()
		if err := q.InsertApproval(ctx, incidentsdb.InsertApprovalParams{ID: id, TenantID: a.TenantID, IncidentID: incidentID,
			Kind: kind, RequestedFrom: from, Note: note, RequestedBy: &user}); err != nil {
			if isUnique(err) {
				return ErrConflict
			}
			return fmt.Errorf("incidents: request approval: %w", err)
		}
		data := map[string]any{"approvalId": id.String(), "kind": kind, "requestedFrom": from}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: "approval_requested", Audience: AudienceInternal, Body: note, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.approval_requested", "incident", incidentID, data); err != nil {
			return err
		}
		var err error
		out, err = m.get(ctx, q, a, incidentID)
		return err
	})
	return out, err
}

// DecideApproval approves or rejects a pending request; it takes the right to manage the incident.
func (m *Manager) DecideApproval(ctx context.Context, a Actor, incidentID, approvalID uuid.UUID, approve bool, note string) (Incident, error) {
	note = strings.TrimSpace(note)
	if len(note) > 2000 {
		verr := &validation.Error{}
		verr.Add("note", "at most 2000 bytes")
		return Incident{}, verr
	}
	status := ApprovalRejected
	if approve {
		status = ApprovalApproved
	}
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := m.loadFor(ctx, q, a, incidentID, "incident.manage"); err != nil {
			return err
		}
		user := a.UserID
		kind, err := q.DecideApproval(ctx, incidentsdb.DecideApprovalParams{TenantID: a.TenantID, IncidentID: incidentID, ID: approvalID,
			Status: status, DecidedBy: &user, DecisionNote: note})
		if errors.Is(err, pgx.ErrNoRows) {
			ok, qerr := q.ApprovalExists(ctx, incidentsdb.ApprovalExistsParams{TenantID: a.TenantID, IncidentID: incidentID, ID: approvalID})
			if qerr != nil {
				return fmt.Errorf("incidents: approval: %w", qerr)
			}
			if ok {
				return ErrConflict // already decided
			}
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("incidents: decide approval: %w", err)
		}
		data := map[string]any{"approvalId": approvalID.String(), "kind": kind, "decision": status}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: "approval_decided", Audience: AudienceInternal, Body: note, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.approval_decided", "incident", incidentID, data); err != nil {
			return err
		}
		out, err = m.get(ctx, q, a, incidentID)
		return err
	})
	return out, err
}

func (m *Manager) approvals(ctx context.Context, q *incidentsdb.Queries, tenantID, id uuid.UUID) ([]Approval, error) {
	rows, err := q.ListApprovals(ctx, incidentsdb.ListApprovalsParams{TenantID: tenantID, IncidentID: id})
	if err != nil {
		return nil, fmt.Errorf("incidents: approvals: %w", err)
	}
	out := make([]Approval, len(rows))
	for i, r := range rows {
		out[i] = Approval{ID: r.ID, Kind: r.Kind, Status: r.Status, RequestedFrom: r.RequestedFrom, Note: r.Note, RequestedBy: r.RequestedBy,
			RequestedByName: r.RequestedByName, RequestedAt: r.RequestedAt, DecidedBy: r.DecidedBy, DecidedByName: r.DecidedByName,
			DecidedAt: r.DecidedAt, DecisionNote: r.DecisionNote}
	}
	return out, nil
}

// fillPending sets PendingApprovals and PostmortemStatus on a page of incidents.
func fillPending(ctx context.Context, q *incidentsdb.Queries, tenantID uuid.UUID, list []Incident) error {
	if len(list) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(list))
	at := make(map[uuid.UUID]int, len(list))
	for i, in := range list {
		ids[i], at[in.ID] = in.ID, i
	}
	rows, err := q.PendingApprovals(ctx, incidentsdb.PendingApprovalsParams{TenantID: tenantID, IncidentIds: ids})
	if err != nil {
		return fmt.Errorf("incidents: pending approvals: %w", err)
	}
	for _, r := range rows {
		list[at[r.IncidentID]].PendingApprovals = append(list[at[r.IncidentID]].PendingApprovals, r.Kind)
	}
	pms, err := q.PostmortemStatuses(ctx, incidentsdb.PostmortemStatusesParams{TenantID: tenantID, IncidentIds: ids})
	if err != nil {
		return fmt.Errorf("incidents: postmortem statuses: %w", err)
	}
	for _, r := range pms {
		list[at[r.IncidentID]].PostmortemStatus = r.Status
	}
	return nil
}

// PostmortemTemplateText returns the organization's postmortem template and whether it is its own.
func (m *Manager) PostmortemTemplateText(ctx context.Context, a Actor) (string, bool, error) {
	body, custom := PostmortemTemplate, false
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		t, err := q.GetPostmortemTemplateText(ctx, a.TenantID)
		switch {
		case errors.Is(err, pgx.ErrNoRows) || err == nil && t == nil:
			return nil
		case err != nil:
			return fmt.Errorf("incidents: template: %w", err)
		}
		body, custom = *t, true
		return nil
	})
	return body, custom, err
}

// SetPostmortemTemplate replaces the built-in template for the organization; an empty body resets it.
func (m *Manager) SetPostmortemTemplate(ctx context.Context, a Actor, body string) error {
	body = strings.TrimSpace(body)
	if body != "" {
		if err := validateMarkdown(body); err != nil {
			verr := &validation.Error{}
			verr.Add("bodyMd", err.Error())
			return verr
		}
	}
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		user := a.UserID
		var err error
		if body == "" {
			err = q.ResetPostmortemTemplateText(ctx, incidentsdb.ResetPostmortemTemplateTextParams{TenantID: a.TenantID, UpdatedBy: &user})
		} else {
			err = q.SetPostmortemTemplateText(ctx, incidentsdb.SetPostmortemTemplateTextParams{TenantID: a.TenantID, Body: &body, UpdatedBy: &user})
		}
		if err != nil {
			return fmt.Errorf("incidents: set template: %w", err)
		}
		return m.audit(ctx, tx, a, "incident.postmortem_template_updated", "organization", a.TenantID, map[string]any{"reset": body == ""})
	})
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// IncidentTemplateText returns the text a new incident's summary starts from: the organization's own, or the built-in one.
func (m *Manager) IncidentTemplateText(ctx context.Context, a Actor) (string, bool, error) {
	body, custom := IncidentTemplate, false
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		t, err := q.GetIncidentTemplateText(ctx, a.TenantID)
		switch {
		case errors.Is(err, pgx.ErrNoRows) || err == nil && t == nil:
			return nil
		case err != nil:
			return fmt.Errorf("incidents: incident template: %w", err)
		}
		body, custom = *t, true
		return nil
	})
	return body, custom, err
}

// SetIncidentTemplate replaces the built-in summary template for the organization; an empty body goes back to it.
func (m *Manager) SetIncidentTemplate(ctx context.Context, a Actor, body string) error {
	body = strings.TrimSpace(body)
	if body != "" {
		if err := validateMarkdown(body); err != nil {
			verr := &validation.Error{}
			verr.Add("bodyMd", err.Error())
			return verr
		}
	}
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		user := a.UserID
		var err error
		if body == "" {
			err = q.ResetIncidentTemplateText(ctx, incidentsdb.ResetIncidentTemplateTextParams{TenantID: a.TenantID, UpdatedBy: &user})
		} else {
			err = q.SetIncidentTemplateText(ctx, incidentsdb.SetIncidentTemplateTextParams{TenantID: a.TenantID, Body: &body, UpdatedBy: &user})
		}
		if err != nil {
			return fmt.Errorf("incidents: set incident template: %w", err)
		}
		return m.audit(ctx, tx, a, "incident.incident_template_updated", "organization", a.TenantID, map[string]any{"reset": body == ""})
	})
}

// ReopenWindow is how many minutes after a recovery a new failure reopens the monitor's incident.
func (m *Manager) ReopenWindow(ctx context.Context, a Actor) (int, error) {
	var minutes int32
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		v, err := q.GetReopenWindow(ctx, a.TenantID)
		minutes = v
		return err
	})
	return int(minutes), err
}

// SetReopenWindow stores the window; 0 turns reopening off.
func (m *Manager) SetReopenWindow(ctx context.Context, a Actor, minutes int) error {
	if minutes < 0 || minutes > 1440 {
		verr := &validation.Error{}
		verr.Add("minutes", "must be between 0 and 1440")
		return verr
	}
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		user := a.UserID
		if err := q.SetReopenWindow(ctx, incidentsdb.SetReopenWindowParams{TenantID: a.TenantID, Minutes: int16(minutes), //nolint:gosec // 0..1440 checked above
			UpdatedBy: &user}); err != nil {
			return fmt.Errorf("incidents: set reopen window: %w", err)
		}
		return m.audit(ctx, tx, a, "incident.reopen_window_updated", "organization", a.TenantID, map[string]any{"minutes": minutes})
	})
}

// FindingTemplateText returns the text a new finding's description starts from: the organization's own, or the built-in one.
func (m *Manager) FindingTemplateText(ctx context.Context, a Actor) (string, bool, error) {
	body, custom := FindingTemplate, false
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		t, err := q.GetFindingTemplateText(ctx, a.TenantID)
		switch {
		case errors.Is(err, pgx.ErrNoRows) || err == nil && t == nil:
			return nil
		case err != nil:
			return fmt.Errorf("incidents: finding template: %w", err)
		}
		body, custom = *t, true
		return nil
	})
	return body, custom, err
}

// SetFindingTemplate replaces the built-in summary template for the organization; an empty body goes back to it.
func (m *Manager) SetFindingTemplate(ctx context.Context, a Actor, body string) error {
	body = strings.TrimSpace(body)
	if body != "" {
		if err := validateMarkdown(body); err != nil {
			verr := &validation.Error{}
			verr.Add("bodyMd", err.Error())
			return verr
		}
	}
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		user := a.UserID
		var err error
		if body == "" {
			err = q.ResetFindingTemplateText(ctx, incidentsdb.ResetFindingTemplateTextParams{TenantID: a.TenantID, UpdatedBy: &user})
		} else {
			err = q.SetFindingTemplateText(ctx, incidentsdb.SetFindingTemplateTextParams{TenantID: a.TenantID, Body: &body, UpdatedBy: &user})
		}
		if err != nil {
			return fmt.Errorf("incidents: set finding template: %w", err)
		}
		return m.audit(ctx, tx, a, "incident.finding_template_updated", "organization", a.TenantID, map[string]any{"reset": body == ""})
	})
}
