package incidents

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// MoveInput moves a manual or security incident of a project to another project. Version is the
// version the caller read.
type MoveInput struct {
	ProjectID uuid.UUID
	Version   int
}

// Move puts a manual or security incident of one project into another project of the same
// organization. It needs incident.manage in both. The incident gets the next number of the new
// project; what belongs to the old project does not follow it: linked monitors and the status
// pages of the old project are unlinked (organization pages stay), and the move is refused with a
// field error while a person (commander or follow-up owner) may not work in the new project or a
// security finding is still linked, so nothing is silently dropped. Queued notifications to
// channels of the old project are dropped by the delivery check.
func (m *Manager) Move(ctx context.Context, a Actor, id uuid.UUID, in MoveInput) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.manage")
		if err != nil {
			return err
		}
		if in.Version != cur.Version {
			return ErrConflict
		}
		verr := &validation.Error{}
		switch {
		case cur.Automatic():
			return ErrAutomatic
		case cur.ProjectID == nil:
			verr.Add("projectId", "an organization incident belongs to no project")
		case *cur.ProjectID == in.ProjectID:
			verr.Add("projectId", "the incident is already in this project")
		}
		if err := verr.Err(); err != nil {
			return err
		}
		live, err := q.LiveProject(ctx, incidentsdb.LiveProjectParams{TenantID: a.TenantID, ID: in.ProjectID})
		if err != nil {
			return fmt.Errorf("incidents: project: %w", err)
		}
		if !live || !a.Access.Sees(in.ProjectID) {
			verr.Add("projectId", "no such project")
			return verr
		}
		if !a.Access.CanIn(in.ProjectID, "incident.manage") {
			return authz.ErrProjectForbidden
		}
		if err := m.checkMovable(ctx, q, a, cur, in.ProjectID); err != nil {
			return err
		}
		from := *cur.ProjectID
		moved := map[string]any{"fromProjectId": from.String(), "toProjectId": in.ProjectID.String(), "fields": []string{"projectId"}}

		unlinked, pages, err := m.dropOldProjectLinks(ctx, q, a, id, in.ProjectID)
		if err != nil {
			return err
		}
		moved["unlinkedMonitorIds"] = unlinked
		moved["unpublishedPageIds"] = pageStrings(pages)
		n, err := q.NextNumber(ctx, incidentsdb.NextNumberParams{TenantID: a.TenantID, ProjectID: in.ProjectID, Kind: cur.NumberKind})
		if err != nil {
			return fmt.Errorf("incidents: number: %w", err)
		}
		if err := q.MoveIncident(ctx, incidentsdb.MoveIncidentParams{ProjectID: &in.ProjectID, Number: &n, TenantID: a.TenantID, ID: id}); err != nil {
			return fmt.Errorf("incidents: move: %w", err)
		}
		moved["number"] = n
		if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: "details_changed", Audience: AudienceInternal, Data: moved}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.moved", "incident", id, moved); err != nil {
			return err
		}
		if err := m.refreshPages(ctx, q, tx, a, id, pages...); err != nil {
			return err
		}
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

// checkMovable refuses the move while something would be left in an inconsistent state.
func (m *Manager) checkMovable(ctx context.Context, q *incidentsdb.Queries, a Actor, cur Incident, target uuid.UUID) error {
	// A merge cannot be undone and its other half stays in its own project, so a merged incident stays put.
	children, err := q.CountMergedChildren(ctx, incidentsdb.CountMergedChildrenParams{TenantID: a.TenantID, ID: &cur.ID})
	if err != nil {
		return fmt.Errorf("incidents: merged: %w", err)
	}
	if cur.MergedIntoID != nil || children > 0 {
		verr := &validation.Error{}
		verr.Add("projectId", "an incident that was merged, or has merged incidents, cannot be moved")
		return verr
	}
	if cur.CommanderUserID != nil {
		if err := m.checkPerson(ctx, q, a.TenantID, target, *cur.CommanderUserID, "commanderUserId", true); err != nil {
			return err
		}
	}
	fups, err := q.ListFollowups(ctx, incidentsdb.ListFollowupsParams{TenantID: a.TenantID, IncidentID: &cur.ID})
	if err != nil {
		return fmt.Errorf("incidents: follow-ups: %w", err)
	}
	for _, f := range fups {
		if f.OwnerUserID == nil {
			continue
		}
		if err := m.checkPerson(ctx, q, a.TenantID, target, *f.OwnerUserID, "followupOwnerUserId", true); err != nil {
			return err
		}
	}
	findings, err := q.CountIncidentFindings(ctx, incidentsdb.CountIncidentFindingsParams{TenantID: a.TenantID, IncidentID: &cur.ID})
	if err != nil {
		return fmt.Errorf("incidents: findings: %w", err)
	}
	if findings > 0 {
		verr := &validation.Error{}
		verr.Add("projectId", "unlink the security findings of the incident first")
		return verr
	}
	return nil
}

// dropOldProjectLinks unlinks the monitors that are not in the new project and unpublishes the
// incident from the pages of other projects (organization pages stay). It returns the unlinked
// monitor ids and the pages it left, which the caller refreshes.
func (m *Manager) dropOldProjectLinks(ctx context.Context, q *incidentsdb.Queries, a Actor, id, target uuid.UUID) ([]string, []uuid.UUID, error) {
	unlinked := []string{}
	mons, err := q.ListIncidentMonitors(ctx, incidentsdb.ListIncidentMonitorsParams{TenantID: a.TenantID, IncidentID: id})
	if err != nil {
		return nil, nil, fmt.Errorf("incidents: monitors: %w", err)
	}
	for _, mon := range mons {
		mp, err := q.MonitorProject(ctx, incidentsdb.MonitorProjectParams{TenantID: a.TenantID, ID: mon})
		if err == nil && mp == target {
			continue
		}
		if _, err := q.UnlinkMonitor(ctx, incidentsdb.UnlinkMonitorParams{TenantID: a.TenantID, IncidentID: id, MonitorID: mon}); err != nil {
			return nil, nil, fmt.Errorf("incidents: unlink monitor: %w", err)
		}
		unlinked = append(unlinked, mon.String())
	}
	pages, err := q.ListIncidentPageImpacts(ctx, incidentsdb.ListIncidentPageImpactsParams{TenantID: a.TenantID, IncidentID: id})
	if err != nil {
		return nil, nil, fmt.Errorf("incidents: pages: %w", err)
	}
	var left []uuid.UUID
	for _, p := range pages {
		if p.ProjectID == nil || *p.ProjectID == target {
			continue
		}
		if _, err := q.UnpublishFromPage(ctx, incidentsdb.UnpublishFromPageParams{TenantID: a.TenantID, IncidentID: id, StatusPageID: p.StatusPageID}); err != nil {
			return nil, nil, fmt.Errorf("incidents: unpublish: %w", err)
		}
		left = append(left, p.StatusPageID)
	}
	return unlinked, left, nil
}

func pageStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
