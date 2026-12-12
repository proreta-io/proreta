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
		_, t, err := m.deleteIn(ctx, q, tx, a, id)
		if err != nil {
			return err
		}
		return m.refresh(ctx, tx, a, t)
	})
}

// touched are the status pages and the monitor whose public snapshot a delete made stale.
type touched struct {
	pages   []uuid.UUID
	monitor *uuid.UUID
}

// refresh rebuilds the snapshots of every page in t.
func (m *Manager) refresh(ctx context.Context, tx pgx.Tx, a Actor, t touched) error {
	for _, p := range t.pages {
		if _, err := statuspages.Refresh(ctx, tx, a.TenantID, p, m.now()); err != nil {
			return err
		}
	}
	if t.monitor != nil {
		return statuspages.RefreshForMonitor(ctx, tx, a.TenantID, *t.monitor, m.now())
	}
	return nil
}

// deleteIn deletes one incident in the caller's transaction and returns how many incidents went
// (the incident and the ones merged into it) and what the caller must refresh.
func (m *Manager) deleteIn(ctx context.Context, q *incidentsdb.Queries, tx pgx.Tx, a Actor, id uuid.UUID) (int, touched, error) {
	cur, err := m.load(ctx, q, a, id, true)
	if err != nil {
		return 0, touched{}, err
	}
	if !a.Access.Holds("incident.delete") {
		return 0, touched{}, authz.ErrProjectForbidden
	}
	if cur.Status != StatusResolved {
		return 0, touched{}, fmt.Errorf("%w: only a resolved incident can be deleted", ErrInvalidTransition)
	}
	pages, err := q.ListIncidentPages(ctx, incidentsdb.ListIncidentPagesParams{TenantID: a.TenantID, IncidentID: id})
	if err != nil {
		return 0, touched{}, fmt.Errorf("incidents: pages: %w", err)
	}
	n, err := q.DeleteIncident(ctx, id)
	if err != nil {
		return 0, touched{}, fmt.Errorf("incidents: delete: %w", err)
	}
	switch {
	case n < 0:
		return 0, touched{}, fmt.Errorf("%w: an incident merged into this one is not resolved", ErrInvalidTransition)
	case n == 0:
		return 0, touched{}, ErrNotFound
	}
	meta := map[string]any{"source": cur.Source, "projectId": projectMeta(cur.ProjectID), "deleted": n}
	if cur.Number != nil {
		meta["number"] = *cur.Number
	}
	if err := m.audit(ctx, tx, a, "incident.deleted", "incident", id, meta); err != nil {
		return 0, touched{}, err
	}
	return int(n), touched{pages: pages, monitor: cur.MonitorID}, nil
}

// DeleteArchived deletes the archived incidents the actor may see, of one project and/or one
// monitor when given, deleting at most about MaxPurge incidents per call, and returns how many
// incidents were deleted. Each incident goes in its own transaction, so a failure stops the run with the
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

// purge walks the whole archive and stops after MaxPurge deletions, so incidents it skips (other
// monitors, a merged child still open) never keep it from reaching the ones it can delete. The
// snapshots of the touched pages are rebuilt once at the end, not once per incident.
func (m *Manager) purge(ctx context.Context, a Actor, project, monitor *uuid.UUID) (int, error) {
	deleted := 0
	var after *pagecursor.Position
	pages := map[uuid.UUID]bool{}
	monitors := map[uuid.UUID]bool{}
	finish := func(err error) (int, error) {
		rerr := m.tx(ctx, a, func(_ *incidentsdb.Queries, tx pgx.Tx) error {
			for p := range pages {
				if err := m.refresh(ctx, tx, a, touched{pages: []uuid.UUID{p}}); err != nil {
					return err
				}
			}
			for mon := range monitors {
				if err := m.refresh(ctx, tx, a, touched{monitor: &mon}); err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			err = rerr
		}
		return deleted, err
	}
	for deleted < MaxPurge {
		list, next, err := m.List(ctx, a, ListFilter{ProjectID: project, Archived: true, Page: pagecursor.Page{Limit: MaxPage, After: after}})
		if err != nil {
			return finish(err)
		}
		for _, in := range list {
			if monitor != nil && (in.MonitorID == nil || *in.MonitorID != *monitor) {
				continue
			}
			var n int
			var t touched
			err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
				var err error
				n, t, err = m.deleteIn(ctx, q, tx, a, in.ID)
				return err
			})
			switch {
			case err == nil:
				deleted += n
				for _, p := range t.pages {
					pages[p] = true
				}
				if t.monitor != nil {
					monitors[*t.monitor] = true
				}
			case isSkippable(err):
				// Gone with a parent deleted earlier in the run, or a merged child still open.
			default:
				return finish(err)
			}
		}
		if next == "" {
			break
		}
		pos, err := pagecursor.Decode(next)
		if err != nil {
			return finish(err)
		}
		after = &pos
	}
	return finish(nil)
}
