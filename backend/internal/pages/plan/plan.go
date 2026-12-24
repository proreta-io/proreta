// Package plan decides whether a new incident of a monitor pages the on-call person, and stores that
// plan in the transaction that opens the incident. It is the part of the pages module that the
// incidents module calls; pages (automatic.go) starts the page when the delay ends.
package plan

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Incident is an incident of a monitor that just opened, or opened again.
type Incident struct{ TenantID, MonitorID, ID uuid.UUID }

// Page is the answer of a Rule: whom to page, and how long to wait for a recovery or an acknowledge.
type Page struct {
	ScheduleID uuid.UUID
	Delay      time.Duration
}

// Rule answers whether an incident pages somebody; nil means no. It runs in the transaction of the
// check result, so an error repeats the check.
type Rule func(ctx context.Context, tx pgx.Tx, in Incident) (*Page, error)

// Decide is the only place that knows which incidents page. No setting exists yet, so none does.
func Decide(context.Context, pgx.Tx, Incident) (*Page, error) { return nil, nil }

// Reopened forgets what an earlier outage left for an incident that opens again: a button from then must
// not acknowledge the new outage.
func Reopened(ctx context.Context, tx pgx.Tx, in Incident) error {
	for _, table := range []string{"page_incidents", "page_plans"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE tenant_id = $1 AND incident_id = $2`, in.TenantID, in.ID); err != nil {
			return fmt.Errorf("pages: reopen: %w", err)
		}
	}
	return nil
}

// Store asks rule and stores its answer in tx, a tenant transaction. now is when Proreta learned of
// the incident. An incident that opens again starts a new delay.
func Store(ctx context.Context, tx pgx.Tx, rule Rule, in Incident, now time.Time) error {
	p, err := rule(ctx, tx, in)
	if err != nil {
		return fmt.Errorf("pages: rule: %w", err)
	}
	if p == nil {
		return nil
	}
	if _, err := tx.Exec(ctx, `INSERT INTO page_plans (tenant_id, incident_id, schedule_id, due_at) VALUES ($1, $2, $3, $4)
		ON CONFLICT (tenant_id, incident_id) DO UPDATE SET schedule_id = excluded.schedule_id, due_at = excluded.due_at`,
		in.TenantID, in.ID, p.ScheduleID, now.Add(p.Delay)); err != nil {
		return fmt.Errorf("pages: plan: %w", err)
	}
	return nil
}
