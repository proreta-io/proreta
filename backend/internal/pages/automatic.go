package pages

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
)

// DetailNobodyOnCall: the schedule had nobody on call when an automatic page was due.
const DetailNobodyOnCall = "nobody_on_call"

// automaticReason fills the reason of an automatic page; its messages list the monitors instead.
const automaticReason = "A monitor is down"

// Conditions on a planned incident i of the monitor m. needed: it still needs somebody. ready: and
// nobody is being paged about it with /page.
const (
	needed = `i.resolved_at IS NULL AND i.acknowledged_at IS NULL AND i.merged_into_id IS NULL AND m.notifications_enabled AND m.page_on_call`
	ready  = needed + ` AND NOT EXISTS (SELECT 1 FROM pages r WHERE r.tenant_id = i.tenant_id AND r.incident_id = i.id AND r.origin = 'manual' AND r.state IN ('waiting', 'active'))`
)

// Due is a schedule with a planned page whose delay ended.
type Due struct{ TenantID, ScheduleID uuid.UUID }

// DuePlans returns up to n schedules to page.
func DuePlans(ctx context.Context, pool *db.Pool, n int) ([]Due, error) {
	var out []Due
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant_id, schedule_id FROM due_page_plans($1)`, n)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Due])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("pages: due plans: %w", err)
	}
	return out, nil
}

// Postpone moves the due plans of a schedule whose page did not start, so they do not keep the others back.
func Postpone(ctx context.Context, tx pgx.Tx, d Due) error {
	_, err := tx.Exec(ctx, `UPDATE page_plans SET due_at = now() + interval '1 minute' WHERE tenant_id = $1 AND schedule_id = $2 AND due_at <= now()`, d.TenantID, d.ScheduleID)
	return err
}

// StartPlanned starts one page for all incidents that wait for the schedule, also for those whose own
// delay did not end yet, and drops the plans that nobody needs any more. tx is a tenant transaction.
func StartPlanned(ctx context.Context, tx pgx.Tx, d Due, now time.Time) error {
	// The lock keeps an acknowledge, a recovery and /page out until the page is stored. An incident that
	// somebody changes right now is left for the next round.
	rows, err := tx.Query(ctx, `SELECT i.id FROM page_plans l JOIN incidents i ON i.tenant_id = l.tenant_id AND i.id = l.incident_id
		WHERE l.tenant_id = $1 AND l.schedule_id = $2 ORDER BY i.started_at, i.id FOR UPDATE OF i SKIP LOCKED`, d.TenantID, d.ScheduleID)
	if err != nil {
		return fmt.Errorf("pages: lock planned: %w", err)
	}
	locked, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("pages: lock planned: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM page_plans l WHERE l.tenant_id = $1 AND l.incident_id = ANY($2) AND NOT EXISTS (
			SELECT 1 FROM incidents i JOIN monitors m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id JOIN tenants t ON t.id = i.tenant_id
			WHERE i.tenant_id = l.tenant_id AND i.id = l.incident_id AND t.status = 'active' AND `+needed+`)`, d.TenantID, locked); err != nil {
		return fmt.Errorf("pages: drop plans: %w", err)
	}
	var due bool
	var ids []uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT coalesce(bool_or(l.due_at <= now()), false), coalesce(array_agg(i.id ORDER BY i.started_at, i.id), '{}')
		FROM page_plans l JOIN incidents i ON i.tenant_id = l.tenant_id AND i.id = l.incident_id JOIN monitors m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
		WHERE l.tenant_id = $1 AND l.schedule_id = $2 AND i.id = ANY($3) AND `+ready, d.TenantID, d.ScheduleID, locked).Scan(&due, &ids); err != nil {
		return fmt.Errorf("pages: planned: %w", err)
	}
	if !due {
		return nil
	}
	person, err := oncall.OnDuty(ctx, tx, d.TenantID, d.ScheduleID, now)
	if err != nil {
		return err
	}
	p := Page{ID: uuidv7.New(), IncidentID: ids[0], State: StateWaiting}
	// Another process may have started the page of this schedule meanwhile.
	err = tx.QueryRow(ctx, `INSERT INTO pages (tenant_id, id, key, origin, method, incident_id, incident_acknowledged, person_id, schedule_id, reason, state, reported_state, detail, ended_at)
		VALUES ($1, $2, $3, 'automatic', 'telegram', $4, false, $5, $6, $7, CASE WHEN $5::uuid IS NULL THEN 'failed' ELSE 'waiting' END, CASE WHEN $5::uuid IS NULL THEN 'failed' ELSE 'waiting' END,
			CASE WHEN $5::uuid IS NULL THEN $8 END, CASE WHEN $5::uuid IS NULL THEN now() END)
		ON CONFLICT (tenant_id, schedule_id) WHERE origin = 'automatic' AND state IN ('waiting', 'active') DO NOTHING RETURNING state`,
		d.TenantID, p.ID, "automatic:"+p.ID.String(), p.IncidentID, person, d.ScheduleID, automaticReason, DetailNobodyOnCall).Scan(&p.State)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("pages: insert planned: %w", err)
	}
	if err := join(ctx, tx, d.TenantID, p.ID, person, ids); err != nil {
		return err
	}
	if person == nil {
		return recordEnd(ctx, tx, d.TenantID, Page{ID: p.ID, State: StateFailed, Detail: DetailNobodyOnCall}, nil, nil)
	}
	return nil
}

// join puts incidents on the list of an automatic page instead of their plans.
func join(ctx context.Context, tx pgx.Tx, tenantID, page uuid.UUID, person *uuid.UUID, ids []uuid.UUID) error {
	rows, err := tx.Query(ctx, `INSERT INTO page_incidents (tenant_id, page_id, incident_id) SELECT $1, $2, u.id FROM unnest($3::uuid[]) AS u(id) ORDER BY u.id
		ON CONFLICT DO NOTHING RETURNING incident_id`, tenantID, page, ids)
	if err != nil {
		return fmt.Errorf("pages: join: %w", err)
	}
	joined, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("pages: join: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM page_plans WHERE tenant_id = $1 AND incident_id = ANY($2)`, tenantID, ids); err != nil {
		return fmt.Errorf("pages: join: %w", err)
	}
	if person == nil {
		return nil
	}
	for _, id := range joined {
		if err := incidents.RecordPagedBySystem(ctx, tx, tenantID, id, *person); err != nil {
			return err
		}
	}
	return nil
}

// Down is an open incident that a message of an automatic page shows.
type Down struct {
	IncidentID uuid.UUID
	Name       string
	// New: the incident is not on the list of the page yet. It joins when the message was sent, so an
	// acknowledge covers only what the person could see.
	New bool
}

// down lists the incidents for the next message: those of the page, and those that wait for its schedule.
// It names the monitor, not the incident: the title of an incident that one was merged into is not for
// everybody.
func down(ctx context.Context, tx pgx.Tx, tenantID, page uuid.UUID) ([]Down, error) {
	rows, err := tx.Query(ctx, `SELECT i.id, coalesce(m.name, 'Incident'), i.id = ANY(ARRAY(SELECT l.incident_id FROM page_plans l WHERE l.tenant_id = $1))
		FROM incidents i LEFT JOIN monitors m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
		WHERE i.tenant_id = $1 AND (i.id IN (SELECT o.listed_id FROM page_open_incidents o WHERE o.tenant_id = $1 AND o.page_id = $2)
			OR (i.id IN (SELECT l.incident_id FROM page_plans l JOIN pages p ON p.tenant_id = l.tenant_id AND p.schedule_id = l.schedule_id WHERE p.tenant_id = $1 AND p.id = $2) AND `+ready+`))
		ORDER BY i.started_at, i.id`, tenantID, page)
	if err != nil {
		return nil, fmt.Errorf("pages: down: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Down])
	if err != nil {
		return nil, fmt.Errorf("pages: down: %w", err)
	}
	return out, nil
}
