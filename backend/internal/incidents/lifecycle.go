package incidents

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// StatusInput changes the status of a manual or security incident. Version, when set, must be the
// version the caller read. Body is an optional message stored with the change; Audience public
// makes it a status page update. At is when the change really happened (default: now); it is what
// acknowledged_at, mitigated_at and resolved_at record, while the timeline entry keeps the time it
// was written and carries At as data.effectiveAt.
type StatusInput struct {
	Status   string
	Version  *int
	Body     string
	Audience string
	At       *time.Time
}

// SetStatus moves a manual or security incident to another status. Resolving needs the creator,
// the commander or incident.manage; resolved is final.
func (m *Manager) SetStatus(ctx context.Context, a Actor, id uuid.UUID, in StatusInput) (Incident, Event, error) {
	verr := &validation.Error{}
	validateBody(verr, in.Body, false)
	in.Audience = defaultTo(in.Audience, AudienceInternal)
	if in.Audience != AudienceInternal && in.Audience != AudiencePublic {
		verr.Add("audience", "must be internal or public")
	}
	if err := verr.Err(); err != nil {
		return Incident{}, Event{}, err
	}
	var out Incident
	var ev Event
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		if in.Version != nil && *in.Version != cur.Version {
			return conflict(cur.Version)
		}
		if err := checkTransition(cur.Source, cur.Status, in.Status); err != nil {
			return err
		}
		if in.Status == StatusResolved && !isUser(cur.CreatedBy, a.UserID) && !isUser(cur.CommanderUserID, a.UserID) &&
			!a.can(cur, "incident.manage") {
			return authz.ErrProjectForbidden
		}
		now := m.now()
		when := now
		eventData := map[string]any{"from": cur.Status, "to": in.Status}
		if in.At != nil {
			when = in.At.UTC()
			verr := &validation.Error{}
			validateWhen(verr, "at", when, cur.StartedAt, now)
			if err := verr.Err(); err != nil {
				return err
			}
			eventData["effectiveAt"] = when.Format(time.RFC3339)
		}
		ack, mitigated := cur.AcknowledgedAt, cur.MitigatedAt
		if in.Status == StatusMitigated || in.Status == StatusResolved {
			ack = capTime(ack, when)
		}
		if in.Status == StatusResolved {
			mitigated = capTime(mitigated, when)
		}
		ack, mitigated = statusTimes(in.Status, ack, mitigated, when)
		p := incidentsdb.UpdateIncidentStatusParams{Status: in.Status, AcknowledgedAt: ack, MitigatedAt: mitigated, TenantID: a.TenantID, ID: id}
		if in.Status == StatusResolved {
			p.ResolvedAt, p.ResolveReason = &when, nonEmpty(ReasonManual)
		}
		if err := q.UpdateIncidentStatus(ctx, p); err != nil {
			return fmt.Errorf("incidents: status: %w", err)
		}
		if ev, err = m.appendEvent(ctx, q, a, id, eventInput{Kind: "status_changed", Audience: in.Audience, Body: in.Body,
			Data: eventData}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.status_changed", "incident", id, eventData); err != nil {
			return err
		}
		if err := m.refreshPages(ctx, q, tx, a, id); err != nil {
			return err
		}
		if out, err = m.get(ctx, q, a, id); err != nil {
			return err
		}
		event, body := notify.EventIncidentUpdated, ""
		if in.Status == StatusResolved {
			event = notify.EventIncidentResolved
		}
		if in.Audience == AudiencePublic {
			body = in.Body
		}
		return m.notifyChange(ctx, q, a, out, event, body)
	})
	return out, ev, err
}

// Acknowledge records that a person took the incident (acknowledged_at); allowed on automatic
// incidents too. It stops the reminders and tells the channels who it was. A second acknowledge
// changes nothing and returns the incident as it is.
func (m *Manager) Acknowledge(ctx context.Context, a Actor, id uuid.UUID) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		if cur.AcknowledgedAt == nil && cur.ResolvedAt == nil {
			now := m.now()
			if err := q.AcknowledgeIncident(ctx, incidentsdb.AcknowledgeIncidentParams{AcknowledgedAt: &now, TenantID: a.TenantID, ID: id}); err != nil {
				return fmt.Errorf("incidents: acknowledge: %w", err)
			}
			if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: "acknowledged", Audience: AudienceInternal}); err != nil {
				return err
			}
			if err := m.audit(ctx, tx, a, "incident.acknowledged", "incident", id, nil); err != nil {
				return err
			}
			name, err := q.UserDisplayName(ctx, a.UserID)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("incidents: actor: %w", err)
			}
			if err := m.notifyAcknowledged(ctx, q, a, cur, notify.PersonName(name)); err != nil {
				return err
			}
		}
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

// SetCommander names the incident commander (nil clears it). The person must see the project; a
// Specula incident (no project) needs an organization member. A commander who hands over a restricted
// incident keeps sight of it through the access list.
func (m *Manager) SetCommander(ctx context.Context, a Actor, id uuid.UUID, user *uuid.UUID) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		if user != nil {
			if err := m.checkPersonFor(ctx, q, a.TenantID, cur, *user, "userId", true); err != nil {
				return err
			}
			// A commander reads a restricted incident, so naming one widens it like the access
			// list: incident.manage is needed unless the person already sees it.
			if cur.Visibility == VisibilityRestricted && !a.can(cur, "incident.manage") {
				sees, err := q.UserSeesRestricted(ctx, incidentsdb.UserSeesRestrictedParams{TenantID: a.TenantID, IncidentID: id, UserID: *user})
				if err != nil {
					return fmt.Errorf("incidents: commander: %w", err)
				}
				if !sees {
					return authz.ErrProjectForbidden
				}
			}
		}
		if err := q.SetCommander(ctx, incidentsdb.SetCommanderParams{CommanderUserID: user, TenantID: a.TenantID, ID: id}); err != nil {
			return fmt.Errorf("incidents: commander: %w", err)
		}
		data := map[string]any{"userId": nil}
		if user != nil {
			data["userId"] = user.String()
		}
		dest := cur
		dest.CommanderUserID = user
		if err := keepSight(ctx, q, a, dest, data); err != nil {
			return err
		}
		if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: "commander_changed", Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.commander_changed", "incident", id, data); err != nil {
			return err
		}
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

// checkPersonFor checks a person against the incident's project; for an incident without a project
// the person needs an organization role. work asks for the right to change incidents there (a
// commander or an owner of a follow-up), otherwise seeing the project is enough.
func (m *Manager) checkPersonFor(ctx context.Context, q *incidentsdb.Queries, tenantID uuid.UUID, in Incident, user uuid.UUID, field string, work bool) error {
	if in.Organization() {
		var ok bool
		var err error
		if in.OrgSecurity() {
			ok, err = q.UserWorksOrgSecurity(ctx, incidentsdb.UserWorksOrgSecurityParams{TenantID: tenantID, UserID: user})
		} else {
			ok, err = q.UserWorksOrgIncidents(ctx, incidentsdb.UserWorksOrgIncidentsParams{TenantID: tenantID, UserID: user})
		}
		if err != nil {
			return fmt.Errorf("incidents: person: %w", err)
		}
		if !ok {
			verr := &validation.Error{}
			if in.OrgSecurity() {
				verr.Add(field, "may not work on organization security")
			} else {
				verr.Add(field, "may not work on organization incidents")
			}
			return verr
		}
		return nil
	}
	project := uuid.Nil
	if in.ProjectID != nil {
		project = *in.ProjectID
	}
	return m.checkPerson(ctx, q, tenantID, project, user, field, work)
}
