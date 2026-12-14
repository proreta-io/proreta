package incidents

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
)

// Archive moves a resolved incident to the archive, or back (incident.update; archiving an
// automatic incident needs incident.manage). Only a resolved incident can be archived. The archive
// hides it from the default list only; status pages are not affected (an automatic incident is
// taken off a page with UnpublishFromPage). Its timeline and number stay.
func (m *Manager) Archive(ctx context.Context, a Actor, id uuid.UUID, archive bool) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		// shortcut: archiving an automatic incident still needs incident.manage, as when it changed the status pages; relax with the owner's word.
		if archive && cur.Automatic() && !a.can(cur, "incident.manage") {
			return authz.ErrProjectForbidden
		}
		if archive && cur.Status != StatusResolved {
			return fmt.Errorf("%w: only a resolved incident can be archived", ErrInvalidTransition)
		}
		if (cur.ArchivedAt != nil) != archive {
			if err := q.SetIncidentArchived(ctx, incidentsdb.SetIncidentArchivedParams{Archive: archive, TenantID: a.TenantID, ID: id}); err != nil {
				return fmt.Errorf("incidents: archive: %w", err)
			}
			action := "incident.archived"
			if !archive {
				action = "incident.unarchived"
			}
			if err := m.audit(ctx, tx, a, action, "incident", id, nil); err != nil {
				return err
			}
		}
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

// ArchiveResolved archives every resolved incident the actor may see and update, of one project
// and/or one monitor when given, and returns how many it archived. Automatic incidents are left
// out unless the actor holds incident.manage for their project.
func (m *Manager) ArchiveResolved(ctx context.Context, a Actor, project, monitor *uuid.UUID) (int, error) {
	if project != nil && !a.Access.CanIn(*project, "incident.update") {
		return 0, ErrNotFound
	}
	sc := a.Access.ScopeFor("incident.update")
	mc := a.Access.ScopeFor("incident.manage")
	var n int64
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		var err error
		n, err = q.ArchiveResolvedIncidents(ctx, incidentsdb.ArchiveResolvedIncidentsParams{TenantID: a.TenantID, AllProjects: sc.All,
			ProjectIds: orEmpty(sc.IDs), ManageAllProjects: mc.All, ManageProjectIds: orEmpty(mc.IDs), OrgOwner: a.Access.Role == authz.Owner, UserID: a.UserID, ProjectID: project, MonitorID: monitor,
			OrgIncidents: a.Access.HoldsIncident("incident.update"), OrgSecurity: a.orgSecurity() && a.Access.HoldsOrgSecurity("incident.update")})
		if err != nil {
			return fmt.Errorf("incidents: archive resolved: %w", err)
		}
		if n > 0 {
			meta := map[string]any{"count": n}
			if project != nil {
				meta["projectId"] = project.String()
			}
			if monitor != nil {
				meta["monitorId"] = monitor.String()
			}
			return m.audit(ctx, tx, a, "incident.archived_bulk", "incident", uuid.Nil, meta)
		}
		return nil
	})
	return int(n), err
}
