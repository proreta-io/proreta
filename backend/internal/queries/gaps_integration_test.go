package queries_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/queries"
)

// speculaMonitor places a monitor of tenant A at a new Specula, with one schedule period since from
// whose slots are the full minutes.
func (f *fixture) speculaMonitor(id uuid.UUID, from time.Time) (specula, location uuid.UUID) {
	f.t.Helper()
	specula, location = uuid.New(), uuid.New()
	f.exec(`INSERT INTO probe_locations (id, code, name, provider, region, kind) VALUES ($1, $2, 'sp', 'specula', 'x', 'agent')`, location, "sp-"+location.String()[:8])
	f.exec(`INSERT INTO specula_agents (tenant_id, id, name, token_hash, location_id) VALUES ($1, $2, $3, sha256($3::text::bytea), $4)`,
		tenantA, specula, "sp-"+specula.String()[:8], location)
	f.exec(`INSERT INTO monitor_locations (tenant_id, monitor_id, location_id) VALUES ($1, $2, $3)`, tenantA, id, location)
	f.exec(`INSERT INTO monitor_schedule_epochs (tenant_id, monitor_id, location_id, epoch, anchor, interval_seconds, active_from)
		VALUES ($1, $2, $3, 1, $4, 60, $5)`, tenantA, id, location, from.Truncate(time.Minute).Add(time.Minute).Unix(), from)
	return specula, location
}

func (f *fixture) slots(id, location uuid.UUID, from, to time.Time) {
	f.t.Helper()
	f.exec(`INSERT INTO check_results (tenant_id, monitor_id, location_id, checked_at, ok, status_code, latency_ms)
		SELECT $1, $2, $3, g, true, 200, 10 FROM generate_series($4::timestamptz, $5::timestamptz, interval '1 minute') AS g`, tenantA, id, location, from, to)
}

func TestIntegrationGaps(t *testing.T) {
	f := newFixture(t)
	hour := f.now.Truncate(time.Hour) // 12:00, now is 12:07
	sp, loc := f.speculaMonitor(mUp, f.now.Add(-20*24*time.Hour))
	week := f.now.Add(-7*24*time.Hour - time.Hour).Truncate(time.Minute)
	// Missing: 3 days ago for 10 minutes across an hour, and today 10:10 to 10:14.
	old := hour.Add(-72 * time.Hour)
	f.slots(mUp, loc, week, old.Add(-6*time.Minute))
	f.slots(mUp, loc, old.Add(5*time.Minute), hour.Add(-111*time.Minute))
	f.slots(mUp, loc, hour.Add(-105*time.Minute), hour.Add(5*time.Minute))
	f.exec(`INSERT INTO specula_slot_losses (tenant_id, specula_id, hour, kind, reason, count) VALUES
		($1, $2, $3, 'missed', 'busy', 4), ($1, $2, $4, 'missed', 'late', 9), ($1, $2, $4, 'missed', 'busy', 1)`, tenantA, sp, old.Add(-time.Hour), old)

	gaps := func(id uuid.UUID, rng string) []queries.Gap {
		t.Helper()
		got, err := f.svc.Gaps(f.ctx, tenantA, everyProject, id, rng)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	today := queries.Gap{From: hour.Add(-110 * time.Minute), To: hour.Add(-106 * time.Minute), Skipped: 5, Reason: "unknown"}
	if got := gaps(mUp, "24h"); len(got) != 1 || got[0] != today {
		t.Errorf("24h: %+v", got)
	}
	want := queries.Gap{From: old.Add(-5 * time.Minute), To: old.Add(4 * time.Minute), Skipped: 10, Reason: "late"}
	if got := gaps(mUp, "7d"); len(got) != 2 || got[0] != today || got[1] != want {
		t.Errorf("7d: %+v", got)
	}

	// The cloud location has results at any time and no schedule: no gaps.
	if got := gaps(mNew, "7d"); got == nil || len(got) != 0 {
		t.Errorf("a monitor without a Specula: %+v", got)
	}

	if _, err := f.svc.Gaps(f.ctx, tenantA, everyProject, mUp, "30d"); err == nil {
		t.Error("30d accepted")
	}
	for name, c := range map[string]struct {
		tenant uuid.UUID
		scope  authz.Scope
		id     uuid.UUID
	}{
		"another tenant's monitor":  {tenantB, everyProject, mUp},
		"no access to the project":  {tenantA, authz.Scope{IDs: []uuid.UUID{uuid.New()}}, mUp},
		"deleted monitor":           {tenantA, everyProject, mDeleted},
		"monitor that is not there": {tenantA, everyProject, uuid.New()},
	} {
		if _, err := f.svc.Gaps(f.ctx, c.tenant, c.scope, c.id, "24h"); !errors.Is(err, queries.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}

	// A second Specula it ran at earlier: the gaps of both, newest first.
	_, earlier := f.speculaMonitor(mUp, hour.Add(-4*time.Hour))
	f.exec(`UPDATE monitor_schedule_epochs SET active_until = $2 WHERE location_id = $1`, earlier, hour.Add(-210*time.Minute))
	moved := queries.Gap{From: hour.Add(-239 * time.Minute), To: hour.Add(-211 * time.Minute), Skipped: 29, Reason: "unknown"}
	if got := gaps(mUp, "24h"); len(got) != 2 || got[0] != today || got[1] != moved {
		t.Errorf("two locations: %+v", got)
	}
	f.exec(`DELETE FROM monitor_schedule_epochs WHERE location_id = $1`, earlier)

	// Revoking a Specula ends its checks although the schedule stays open: later slots are no gap.
	f.exec(`UPDATE specula_agents SET revoked_at = $2 WHERE id = $1`, sp, hour.Add(-3*time.Hour))
	if got := gaps(mUp, "24h"); len(got) != 0 {
		t.Errorf("after revoking: %+v", got)
	}

	// Every second check is missing: only the newest MaxGaps gaps are listed.
	_, loc2 := f.speculaMonitor(mPaused, f.now.Add(-20*24*time.Hour))
	f.exec(`INSERT INTO check_results (tenant_id, monitor_id, location_id, checked_at, ok, status_code, latency_ms)
		SELECT $1, $2, $3, g, true, 200, 10 FROM generate_series($4::timestamptz, $5::timestamptz, interval '2 minutes') AS g`,
		tenantA, mPaused, loc2, hour.Add(-24*time.Hour), hour.Add(4*time.Minute))
	got := gaps(mPaused, "24h")
	if len(got) != queries.MaxGaps || !got[0].From.Equal(hour.Add(3*time.Minute)) || !got[1].From.Equal(hour.Add(time.Minute)) {
		t.Errorf("capped list: %d gaps, first %+v", len(got), got[0])
	}

	// An executor without a schedule: the last judged slot, 12:04:00, is covered by the check of 12:04:30.
	_, loc3 := f.speculaMonitor(mNew, f.now.Add(-20*24*time.Hour))
	f.slots(mNew, loc3, hour.Add(-25*time.Hour+30*time.Second), hour.Add(2*time.Minute+30*time.Second))
	f.slots(mNew, loc3, hour.Add(4*time.Minute+30*time.Second), hour.Add(4*time.Minute+30*time.Second))
	if got := gaps(mNew, "24h"); len(got) != 0 {
		t.Errorf("a check after the last judged slot: %+v", got)
	}
}

// One monitor's week (10080 rows) among 30 others at the same location is found through the
// primary key, not by reading the partition.
func TestIntegrationGapsPlan(t *testing.T) {
	f := newFixture(t)
	_, loc := f.speculaMonitor(mUp, f.now.Add(-20*24*time.Hour))
	f.exec(`INSERT INTO monitors (id, tenant_id, project_id, name, config)
		SELECT gen_random_uuid(), $1, (SELECT id FROM projects WHERE tenant_id = $1 AND is_default), 'load', '{"url":"https://example.com/"}' FROM generate_series(1, 30)`, tenantA)
	f.exec(`INSERT INTO monitor_locations (tenant_id, monitor_id, location_id) SELECT $1, id, $2 FROM monitors WHERE name = 'load'`, tenantA, loc)
	f.slots(mUp, loc, f.now.Add(-10*24*time.Hour).Truncate(time.Minute), f.now)
	f.exec(`INSERT INTO check_results (tenant_id, monitor_id, location_id, checked_at, ok, status_code, latency_ms)
		SELECT $1, m.id, $2, g, true, 200, 10 FROM generate_series($3::timestamptz, $4::timestamptz, interval '1 minute') AS g, monitors AS m WHERE m.name = 'load'`,
		tenantA, loc, f.now.Add(-10*24*time.Hour).Truncate(time.Minute), f.now)
	f.exec(`ANALYZE check_results`)

	start := time.Now()
	got, err := f.svc.Gaps(f.ctx, tenantA, everyProject, mUp, "7d")
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	t.Logf("7 days among 450000 rows: %s", time.Since(start))

	rows, err := f.admin.Query(f.ctx, `EXPLAIN (ANALYZE, BUFFERS, COSTS OFF)`+queries.CheckTimesSQL, mUp, f.now.Add(-7*24*time.Hour), f.now, loc)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var l string
		if err := rows.Scan(&l); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(l + "\n")
	}
	t.Log(plan.String())
	if strings.Contains(plan.String(), "Seq Scan") || !strings.Contains(plan.String(), "_pkey") {
		t.Errorf("the primary key does not serve the scan:\n%s", plan.String())
	}
}
