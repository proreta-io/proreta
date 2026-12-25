package incidents

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// MoveInput moves a manual or security incident, or a finding, to a project or (ProjectID
// uuid.Nil) to the whole organization. Version is the version the caller read.
type MoveInput struct {
	ProjectID uuid.UUID
	Version   int
}

// field is the request field a refusal of the target names.
func (in MoveInput) field() string {
	if in.ProjectID == uuid.Nil {
		return "organization"
	}
	return "projectId"
}

// moveTarget checks the target of a move: the organization when ProjectID is nil (orgRight must
// hold), otherwise a live project the actor sees and holds p in. It returns the target project,
// nil for the organization.
func moveTarget(ctx context.Context, q *incidentsdb.Queries, a Actor, in MoveInput, p authz.Permission, orgRight bool) (*uuid.UUID, error) {
	if in.ProjectID == uuid.Nil {
		if !orgRight {
			return nil, authz.ErrProjectForbidden
		}
		return nil, nil
	}
	live, err := q.LiveProject(ctx, incidentsdb.LiveProjectParams{TenantID: a.TenantID, ID: in.ProjectID})
	if err != nil {
		return nil, fmt.Errorf("incidents: project: %w", err)
	}
	if !live || !a.Access.Sees(in.ProjectID) {
		verr := &validation.Error{}
		verr.Add("projectId", "no such project")
		return nil, verr
	}
	if !a.Access.CanIn(in.ProjectID, p) {
		return nil, authz.ErrProjectForbidden
	}
	return &in.ProjectID, nil
}

// samePlace refuses a move to where the record already is.
func samePlace(cur *uuid.UUID, in MoveInput) error {
	if (cur == nil && in.ProjectID == uuid.Nil) || (cur != nil && *cur == in.ProjectID) {
		verr := &validation.Error{}
		verr.Add(in.field(), "it is already there")
		return verr
	}
	return nil
}

// projectOrNull is the audit and timeline value of a place: the project id, null for the organization.
func projectOrNull(p *uuid.UUID) any {
	if p == nil {
		return nil
	}
	return p.String()
}

// Move puts a manual or security incident into another project of the organization or into the
// organization itself, and back. It needs incident.manage on the incident and, at the target,
// incident.manage in the project or the right to create an organization incident there. The
// incident gets the next number of the target. Into a project, what belongs elsewhere does not
// follow it: monitors of other projects and status pages of other projects are left, and the list
// of affected projects is dropped. Into the organization, the old project becomes its affected
// project and monitors and pages stay. The move is refused with a field error while a person
// (commander or follow-up owner) may not work in the new place or a linked finding could no longer
// link it, so nothing is silently dropped. Queued notifications to channels the incident no longer
// reaches are dropped by the delivery check.
func (m *Manager) Move(ctx context.Context, a Actor, id uuid.UUID, in MoveInput) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.manage")
		if err != nil {
			return err
		}
		if in.Version != cur.Version {
			return conflict(cur.Version)
		}
		if cur.Automatic() {
			return ErrAutomatic
		}
		if err := samePlace(cur.ProjectID, in); err != nil {
			return err
		}
		orgRight := a.Access.HoldsIncident("incident.create")
		if cur.Source == SourceSecurity {
			orgRight = a.Access.HoldsOrgSecurity("security.manage")
		}
		target, err := moveTarget(ctx, q, a, in, "incident.manage", orgRight)
		if err != nil {
			return err
		}
		dest := cur
		dest.ProjectID = target
		if err := m.checkMovable(ctx, q, a, cur, dest, in.field()); err != nil {
			return err
		}
		moved := map[string]any{"fromProjectId": projectOrNull(cur.ProjectID), "toProjectId": projectOrNull(target),
			"fromNumber": cur.Number, "numberKind": cur.NumberKind, "fields": []string{"projectId"}, "visibility": cur.Visibility}

		// A restricted incident is read in a project only by the owner, creator, commander and the
		// access list, but in the organization by everyone with organization security access: the
		// mover keeps sight of it through the access list, and the list stops granting anything.
		if dest.Visibility == VisibilityRestricted {
			if target != nil {
				if err := keepSight(ctx, q, a, dest, moved); err != nil {
					return err
				}
			}
			if dest.OrgSecurity() {
				lost, err := q.ListAccessWithoutOrgSecurity(ctx, incidentsdb.ListAccessWithoutOrgSecurityParams{TenantID: a.TenantID, IncidentID: id})
				if err != nil {
					return fmt.Errorf("incidents: access: %w", err)
				}
				moved["accessLostUserIds"] = pageStrings(lost)
			}
		}
		var pages []uuid.UUID
		if target != nil {
			unlinked, left, err := m.dropOldProjectLinks(ctx, q, a, id, *target)
			if err != nil {
				return err
			}
			pages = left
			moved["unlinkedMonitorIds"] = unlinked
			moved["unpublishedPageIds"] = pageStrings(pages)
			if cur.ProjectID == nil {
				affected, err := q.ListIncidentProjects(ctx, incidentsdb.ListIncidentProjectsParams{TenantID: a.TenantID, IncidentID: id})
				if err != nil {
					return fmt.Errorf("incidents: projects: %w", err)
				}
				if err := q.ClearIncidentProjects(ctx, incidentsdb.ClearIncidentProjectsParams{TenantID: a.TenantID, IncidentID: id}); err != nil {
					return fmt.Errorf("incidents: projects: %w", err)
				}
				moved["droppedProjectIds"] = pageStrings(affected)
			}
		} else if _, err := q.LinkProject(ctx, incidentsdb.LinkProjectParams{TenantID: a.TenantID, IncidentID: id, ProjectID: *cur.ProjectID}); err != nil {
			return fmt.Errorf("incidents: link project: %w", err)
		}
		var n int32
		if target == nil {
			n, err = q.NextOrgNumber(ctx, incidentsdb.NextOrgNumberParams{TenantID: a.TenantID, Kind: cur.NumberKind})
		} else {
			n, err = q.NextNumber(ctx, incidentsdb.NextNumberParams{TenantID: a.TenantID, ProjectID: *target, Kind: cur.NumberKind})
		}
		if err != nil {
			return fmt.Errorf("incidents: number: %w", err)
		}
		if err := q.MoveIncident(ctx, incidentsdb.MoveIncidentParams{ProjectID: target, Number: &n, TenantID: a.TenantID, ID: id}); err != nil {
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

// keepSight adds the actor to the access list when they could not read the restricted incident after
// their own change, and names them in data. dest is the incident after the change.
func keepSight(ctx context.Context, q *incidentsdb.Queries, a Actor, dest Incident, data map[string]any) error {
	if visible(a, dest, false) {
		return nil
	}
	// shortcut: may put the list one over MaxAccess, which only caps manual grants.
	granter := a.UserID
	n, err := q.GrantAccess(ctx, incidentsdb.GrantAccessParams{TenantID: a.TenantID, IncidentID: dest.ID, UserID: a.UserID, GrantedBy: &granter})
	if err != nil {
		return fmt.Errorf("incidents: grant: %w", err)
	}
	if n > 0 {
		data["accessGrantedUserId"] = a.UserID.String()
	}
	return nil
}

// checkMovable refuses the move while something would be left in an inconsistent state. dest is
// the incident in its new place; field names the target in a refusal.
func (m *Manager) checkMovable(ctx context.Context, q *incidentsdb.Queries, a Actor, cur, dest Incident, field string) error {
	// A merge cannot be undone and its other half stays in its own place, so a merged incident stays put.
	children, err := q.CountMergedChildren(ctx, incidentsdb.CountMergedChildrenParams{TenantID: a.TenantID, ID: &cur.ID})
	if err != nil {
		return fmt.Errorf("incidents: merged: %w", err)
	}
	if cur.MergedIntoID != nil || children > 0 {
		verr := &validation.Error{}
		verr.Add(field, "an incident that was merged, or has merged incidents, cannot be moved")
		return verr
	}
	if cur.CommanderUserID != nil {
		if err := m.checkPersonFor(ctx, q, a.TenantID, dest, *cur.CommanderUserID, "commanderUserId", true); err != nil {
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
		if err := m.checkPersonFor(ctx, q, a.TenantID, dest, *f.OwnerUserID, "followupOwnerUserId", true); err != nil {
			return err
		}
	}
	// A project finding may link only an incident of its project or of the organization.
	if dest.ProjectID == nil {
		return nil
	}
	findings, err := q.CountIncidentFindingsOutside(ctx, incidentsdb.CountIncidentFindingsOutsideParams{TenantID: a.TenantID, IncidentID: &cur.ID, ProjectID: dest.ProjectID})
	if err != nil {
		return fmt.Errorf("incidents: findings: %w", err)
	}
	if findings > 0 {
		verr := &validation.Error{}
		verr.Add(field, "unlink the security findings of other projects first")
		return verr
	}
	return nil
}

// MoveFinding puts a finding into another project or into the organization, and back. It needs
// security.manage where the finding is and at the target. The finding gets the next number of the
// target, and is refused with a field error while its linked incident, assignee or a follow-up
// owner would not be valid there.
func (m *Manager) MoveFinding(ctx context.Context, a Actor, id uuid.UUID, in MoveInput) (Finding, error) {
	var out Finding
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := q.LockFinding(ctx, incidentsdb.LockFindingParams{TenantID: a.TenantID, ID: id}); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("incidents: finding: %w", err)
		}
		cur, err := m.manageableFinding(ctx, q, a, id)
		if err != nil {
			return err
		}
		if in.Version != cur.Version {
			return conflict(cur.Version)
		}
		if err := samePlace(cur.ProjectID, in); err != nil {
			return err
		}
		target, err := moveTarget(ctx, q, a, in, "security.manage", a.Access.HoldsOrgSecurity("security.manage"))
		if err != nil {
			return err
		}
		stored, err := getFinding(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		if err := m.checkFindingIncident(ctx, q, a, target, stored.IncidentID); err != nil {
			return err
		}
		if stored.AssigneeUserID != nil {
			if err := m.checkFindingPerson(ctx, q, a.TenantID, target, *stored.AssigneeUserID, "assigneeUserId"); err != nil {
				return err
			}
		}
		fups, err := q.ListFindingFollowups(ctx, incidentsdb.ListFindingFollowupsParams{TenantID: a.TenantID, FindingID: &id})
		if err != nil {
			return fmt.Errorf("incidents: follow-ups: %w", err)
		}
		for _, f := range fups {
			if f.OwnerUserID == nil {
				continue
			}
			if err := m.checkFindingPerson(ctx, q, a.TenantID, target, *f.OwnerUserID, "followupOwnerUserId"); err != nil {
				return err
			}
		}
		var n int32
		if target == nil {
			n, err = q.NextOrgNumber(ctx, incidentsdb.NextOrgNumberParams{TenantID: a.TenantID, Kind: "finding"})
		} else {
			n, err = q.NextNumber(ctx, incidentsdb.NextNumberParams{TenantID: a.TenantID, ProjectID: *target, Kind: "finding"})
		}
		if err != nil {
			return fmt.Errorf("incidents: number: %w", err)
		}
		if err := q.MoveFinding(ctx, incidentsdb.MoveFindingParams{ProjectID: target, Number: n, TenantID: a.TenantID, ID: id}); err != nil {
			return fmt.Errorf("incidents: move finding: %w", err)
		}
		if err := m.audit(ctx, tx, a, "security.finding_moved", "security_finding", id, map[string]any{
			"fromProjectId": projectOrNull(cur.ProjectID), "toProjectId": projectOrNull(target), "fromNumber": cur.Number, "number": n}); err != nil {
			return err
		}
		out, err = m.findingFor(ctx, q, a, id)
		return err
	})
	return out, err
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
