package incidents

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
)

// MaxPurge is how many incidents one DeleteArchived call looks at.
const MaxPurge = 1000

// Delete removes a resolved incident for good, with its timeline and everything that hangs off it
// (see incident_delete). It needs incident.delete, which only organization owners and maintainers
// hold, and an incident the actor may see.
func (m *Manager) Delete(ctx context.Context, a Actor, id uuid.UUID) error {
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		_, err := m.deleteIn(ctx, q, tx, a, id)
		return err
	})
}

// deleteIn deletes one incident in the caller's transaction and returns how many incidents went
// (the incident and the ones merged into it).
func (m *Manager) deleteIn(ctx context.Context, q *incidentsdb.Queries, tx pgx.Tx, a Actor, id uuid.UUID) (int, error) {
	cur, err := m.load(ctx, q, a, id, true)
	if err != nil {
		return 0, err
	}
	if !a.Access.Holds("incident.delete") {
		return 0, authz.ErrProjectForbidden
	}
	if cur.Status != StatusResolved {
		return 0, fmt.Errorf("%w: only a resolved incident can be deleted", ErrInvalidTransition)
	}
	pages, err := q.ListIncidentPages(ctx, incidentsdb.ListIncidentPagesParams{TenantID: a.TenantID, IncidentID: id})
	if err != nil {
		return 0, fmt.Errorf("incidents: pages: %w", err)
	}
	n, err := q.DeleteIncident(ctx, id)
	if err != nil {
		return 0, fmt.Errorf("incidents: delete: %w", err)
	}
	switch {
	case n < 0:
		return 0, fmt.Errorf("%w: an incident merged into this one is not resolved", ErrInvalidTransition)
	case n == 0:
		return 0, ErrNotFound
	}
	meta := map[string]any{"source": cur.Source, "projectId": projectMeta(cur.ProjectID), "deleted": n}
	if cur.Number != nil {
		meta["number"] = *cur.Number
	}
	if err := m.audit(ctx, tx, a, "incident.deleted", "incident", id, meta); err != nil {
		return 0, err
	}
	for _, p := range pages {
		if _, err := statuspages.Refresh(ctx, tx, a.TenantID, p, m.now()); err != nil {
			return 0, err
		}
	}
	if cur.MonitorID != nil {
		if err := statuspages.RefreshForMonitor(ctx, tx, a.TenantID, *cur.MonitorID, m.now()); err != nil {
			return 0, err
		}
	}
	return int(n), nil
}

// DeleteArchived deletes the archived incidents the actor may see, of one project and/or one
// monitor when given, looking at no more than MaxPurge of them, and returns how many incidents
// were deleted. Each incident goes in its own transaction, so a failure stops the run with the
// earlier ones already gone.
func (m *Manager) DeleteArchived(ctx context.Context, a Actor, project, monitor *uuid.UUID) (int, error) {
	if !a.Access.Holds("incident.delete") {
		return 0, authz.ErrProjectForbidden
	}
	if project != nil && !a.Access.Sees(*project) {
		return 0, ErrNotFound
	}
	deleted, err := m.purge(ctx, a, project, monitor)
	if deleted > 0 {
		meta := map[string]any{"count": deleted}
		if project != nil {
			meta["projectId"] = project.String()
		}
		if monitor != nil {
			meta["monitorId"] = monitor.String()
		}
		if aerr := m.tx(ctx, a, func(_ *incidentsdb.Queries, tx pgx.Tx) error {
			return m.audit(ctx, tx, a, "incident.deleted_bulk", "incident", uuid.Nil, meta)
		}); aerr != nil && err == nil {
			err = aerr
		}
	}
	return deleted, err
}

// isSkippable reports whether a bulk delete moves on after err: the incident went with a parent
// deleted earlier in the run, or a merged one is not resolved.
func isSkippable(err error) bool {
	return errors.Is(err, ErrNotFound) || errors.Is(err, ErrInvalidTransition)
}

func (m *Manager) purge(ctx context.Context, a Actor, project, monitor *uuid.UUID) (int, error) {
	deleted, seen := 0, 0
	var after *pagecursor.Position
	for seen < MaxPurge {
		list, next, err := m.List(ctx, a, ListFilter{ProjectID: project, Archived: true, Page: pagecursor.Page{Limit: MaxPage, After: after}})
		if err != nil {
			return deleted, err
		}
		for _, in := range list {
			seen++
			if monitor != nil && (in.MonitorID == nil || *in.MonitorID != *monitor) {
				continue
			}
			var n int
			err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
				var err error
				n, err = m.deleteIn(ctx, q, tx, a, in.ID)
				return err
			})
			switch {
			case err == nil:
				deleted += n
			case isSkippable(err):
				// Gone with a parent deleted earlier in the run, or a merged child still open.
			default:
				return deleted, err
			}
		}
		if next == "" {
			break
		}
		pos, err := pagecursor.Decode(next)
		if err != nil {
			return deleted, err
		}
		after = &pos
	}
	return deleted, nil
}
