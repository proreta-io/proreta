package statuspages_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// TestIntegrationBarSource: the same page coloured by the raw checks (the default) and by the
// incidents of its monitors.
func TestIntegrationBarSource(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("statuspagebarsource"))
	ctx := context.Background()
	f := fixture{t: t, admin: env.AdminConn(t)}
	tenant := uuid.NewString()
	f.exec(`INSERT INTO tenants (id, slug, name) VALUES ($1, 'barsource', 'B')`, tenant)
	f.exec(`INSERT INTO users (id, email) VALUES ($1, 'owner@example.com')`, owner)
	now := time.Now().UTC()
	created := now.AddDate(0, 0, -30)
	calm := f.monitor(tenant, "calm", "http", "up", 0, created)       // failed checks, no incident
	hurt := f.monitor(tenant, "hurt", "http", "up", 0, created)       // a short resolved incident
	down := f.monitor(tenant, "down", "http", "down", 2, created)     // an open incident
	silent := f.monitor(tenant, "silent", "http", "down", 2, created) // down, incidents switched off
	f.rollup(tenant, calm, now.Truncate(time.Hour).Add(-26*time.Hour), 10, 5)
	end := now.Add(-5 * time.Minute)
	f.incident(tenant, hurt, now.Add(-25*time.Minute), &end)
	f.incident(tenant, down, now.Add(-time.Hour), nil)
	f.incident(tenant, silent, now.Add(-time.Hour), nil)
	f.exec(`UPDATE monitors SET incidents_enabled = false WHERE tenant_id = $1 AND id = $2`, tenant, silent)

	svc := statuspages.NewService(env.Pool(t, env.APIURL, 2), statuspages.Options{})
	a := ownerOf(tenant)
	page, err := svc.Create(ctx, a, statuspages.CreateInput{Slug: "barsource", Title: "B"})
	if err != nil {
		t.Fatal(err)
	}
	if page.BarSource != statuspages.BarSourceChecks {
		t.Fatalf("default bar source %q", page.BarSource)
	}
	if _, err := svc.PutComponents(ctx, a, page.ID, []statuspages.ComponentInput{
		{MonitorID: calm, PublicName: "Calm"}, {MonitorID: hurt, PublicName: "Hurt"},
		{MonitorID: down, PublicName: "Down"}, {MonitorID: silent, PublicName: "Silent"}}); err != nil {
		t.Fatal(err)
	}

	checks, err := svc.Preview(ctx, a, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if up := checks.Components[0].Uptime; up == nil || *up >= 100 {
		t.Fatalf("checks mode: failed checks must lower the uptime, got %v", up)
	}
	if checks.Components[3].Status != statuspages.Outage {
		t.Fatalf("checks mode: %v", checks.Components[3].Status)
	}

	bad := "pixels"
	if _, err := svc.Update(ctx, a, page.ID, statuspages.UpdateInput{BarSource: &bad}); err == nil {
		t.Fatal("an unknown bar source was accepted")
	}
	by := statuspages.BarSourceIncidents
	if p, err := svc.Update(ctx, a, page.ID, statuspages.UpdateInput{BarSource: &by}); err != nil || p.BarSource != by {
		t.Fatalf("update: %+v %v", p, err)
	}
	got, err := svc.Preview(ctx, a, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	c := got.Components
	if c[0].Uptime == nil || *c[0].Uptime != 100 || c[0].Status != statuspages.Operational {
		t.Fatalf("calm: failed checks without an incident must not show: %+v", c[0])
	}
	if c[1].Uptime == nil || *c[1].Uptime >= 100 || c[1].Status != statuspages.Operational {
		t.Fatalf("hurt: the incident lowers the uptime, the monitor is up: %+v", c[1])
	}
	if c[2].Status != statuspages.Outage || c[2].Uptime == nil || *c[2].Uptime >= 100 {
		t.Fatalf("down: %+v", c[2])
	}
	if c[3].Uptime == nil || *c[3].Uptime != 100 || c[3].Status != statuspages.Operational {
		t.Fatalf("silent: incidents off colour nothing: %+v", c[3])
	}

	// Reopened after an hour of recovery: the time the monitor was up is not down time.
	var reopened uuid.UUID
	if err := f.admin.QueryRow(ctx, `UPDATE incidents SET started_at = $3 WHERE tenant_id = $1 AND monitor_id = $2 RETURNING id`, tenant, hurt, now.Add(-125*time.Hour)).Scan(&reopened); err != nil {
		t.Fatal(err)
	}
	for _, e := range []struct {
		kind string
		at   time.Time
	}{{"created", now.Add(-125 * time.Hour)}, {"resolved", now.Add(-124 * time.Hour)}, {"reopened", now.Add(-time.Hour)}, {"resolved", end}} {
		f.exec(`INSERT INTO incident_events (id, tenant_id, incident_id, kind, at) VALUES ($1, $2, $3, $4, $5)`, uuidv7.New(), tenant, reopened, e.kind, e.at)
	}
	split, err := svc.Preview(ctx, a, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	// 1 h + 55 min of 30 days are down, 0.27 %; the whole span would be 17 %.
	if up := split.Components[1].Uptime; up == nil || *up < 99.5 || *up >= 100 {
		t.Fatalf("hurt after a reopening: uptime %v", up)
	}

	// An incident unpublished from the page stops colouring it too.
	f.exec(`INSERT INTO incident_status_page_exclusions (tenant_id, incident_id, status_page_id)
		SELECT tenant_id, id, $2 FROM incidents WHERE tenant_id = $1 AND monitor_id = $3`, tenant, page.ID, hurt)
	after, err := svc.Preview(ctx, a, page.ID)
	if err != nil {
		t.Fatal(err)
	}
	if up := after.Components[1].Uptime; up == nil || *up != 100 {
		t.Fatalf("hurt after unpublish: %v", up)
	}
}
