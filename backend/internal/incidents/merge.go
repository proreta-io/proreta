package incidents

import (
	"bytes"
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Merge hides the incident id behind the incident into (incident.manage on both) and returns the
// one it was merged into. Both must be open, in the same project, visible to the whole project,
// not published on a status page, and manual or opened by a monitor. When into is automatic, a
// manual incident is opened for both to be merged into, so that the result closes by hand rather
// than with one monitor.
//
// The monitors of the merged incident are linked to the other one. A manual incident is resolved
// with the reason merged; an automatic one stays open until its monitor recovers and then closes
// without a notification. Follow-ups, postmortem, tags and approvals stay with the merged incident.
func (m *Manager) Merge(ctx context.Context, a Actor, id, into uuid.UUID) (Incident, error) {
	if id == into {
		verr := &validation.Error{}
		verr.Add("intoId", "must be another incident")
		return Incident{}, verr
	}
	var out Incident
	created := false
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		// Lock in a fixed order so two merges of the same pair cannot deadlock.
		first, second := id, into
		if bytes.Compare(first[:], second[:]) > 0 {
			first, second = second, first
		}
		loaded := map[uuid.UUID]Incident{}
		for _, x := range []uuid.UUID{first, second} {
			in, err := m.loadFor(ctx, q, a, x, "incident.manage")
			if err != nil {
				return err
			}
			loaded[x] = in
		}
		src, dst := loaded[id], loaded[into]
		if err := m.mergeable(ctx, q, a, src, dst); err != nil {
			return err
		}
		if dst.Automatic() {
			started := src.StartedAt
			if dst.StartedAt.Before(started) {
				started = dst.StartedAt
			}
			made, err := m.createIn(ctx, q, tx, a, CreateInput{
				ProjectID: *dst.ProjectID, Source: SourceManual, Status: StatusInvestigating, Visibility: VisibilityTenant,
				Title: "Merged incidents", StartedAt: &started,
			}, nil, started, m.now())
			if err != nil {
				return err
			}
			if err := m.mergeInto(ctx, q, tx, a, dst, made); err != nil {
				return err
			}
			dst, created = made, true
		}
		if err := m.mergeInto(ctx, q, tx, a, src, dst); err != nil {
			return err
		}
		var err error
		out, err = m.get(ctx, q, a, dst.ID)
		return err
	})
	if err == nil && created {
		m.metrics.createdBy(a, SourceManual)
	}
	return out, err
}

// mergeable checks the rules that make two incidents one.
func (m *Manager) mergeable(ctx context.Context, q *incidentsdb.Queries, a Actor, src, dst Incident) error {
	verr := &validation.Error{}
	for _, in := range []Incident{src, dst} {
		switch {
		case in.Source != SourceManual && in.Source != SourceMonitor:
			return fmt.Errorf("%w: a security or Specula incident cannot be merged, only manual incidents and incidents opened by a monitor", ErrInvalidTransition)
		case in.Status == StatusResolved:
			return ErrResolved
		case in.MergedIntoID != nil:
			return fmt.Errorf("%w: it is already merged into another incident", ErrInvalidTransition)
		case in.ArchivedAt != nil:
			return fmt.Errorf("%w: it is archived", ErrInvalidTransition)
		case in.Visibility != VisibilityTenant:
			return fmt.Errorf("%w: a restricted incident cannot be merged", ErrInvalidTransition)
		}
	}
	if src.ProjectID == nil || dst.ProjectID == nil || *src.ProjectID != *dst.ProjectID {
		verr.Add("intoId", "must be an incident of the same project")
		return verr
	}
	published, err := q.IncidentPublished(ctx, incidentsdb.IncidentPublishedParams{TenantID: a.TenantID, ID: src.ID})
	if err != nil {
		return fmt.Errorf("incidents: published: %w", err)
	}
	if published {
		return fmt.Errorf("%w: unpublish it from the status pages first", ErrInvalidTransition)
	}
	return nil
}

// mergeInto hides from behind into: its monitors move over, it is hidden (and resolved, when it is
// manual), and both timelines say so.
func (m *Manager) mergeInto(ctx context.Context, q *incidentsdb.Queries, tx pgx.Tx, a Actor, from, into Incident) error {
	if err := q.CopyIncidentMonitors(ctx, incidentsdb.CopyIncidentMonitorsParams{TenantID: a.TenantID, FromID: from.ID, ToID: into.ID}); err != nil {
		return fmt.Errorf("incidents: copy monitors: %w", err)
	}
	if err := q.MergeIncident(ctx, incidentsdb.MergeIncidentParams{TenantID: a.TenantID, ID: from.ID, IntoID: &into.ID, Resolve: !from.Automatic()}); err != nil {
		return fmt.Errorf("incidents: merge: %w", err)
	}
	if err := q.RepointMerged(ctx, incidentsdb.RepointMergedParams{TenantID: a.TenantID, FromID: &from.ID, IntoID: &into.ID}); err != nil {
		return fmt.Errorf("incidents: repoint merged: %w", err)
	}
	if _, err := m.appendEvent(ctx, q, a, from.ID, eventInput{Kind: "merged", Audience: AudienceInternal, Data: mergeData("intoId", into)}); err != nil {
		return err
	}
	if _, err := m.appendEvent(ctx, q, a, into.ID, eventInput{Kind: "merged", Audience: AudienceInternal, Data: mergeData("incidentId", from)}); err != nil {
		return err
	}
	return m.audit(ctx, tx, a, "incident.merged", "incident", from.ID, map[string]any{"intoId": into.ID.String()})
}

// mergeData describes the other incident in a timeline entry: its id under key, and what is
// needed to name it (number, title, reason) without reading it again.
func mergeData(key string, other Incident) map[string]any {
	d := map[string]any{key: other.ID.String(), "source": other.Source, "title": other.Title, "reason": other.Reason}
	if other.Number != nil {
		d["number"], d["numberKind"] = *other.Number, other.NumberKind
	}
	return d
}
