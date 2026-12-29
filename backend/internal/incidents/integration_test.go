package incidents_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/incidents/machine"
	"github.com/proreta-io/proreta/backend/internal/monitors"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const (
	tenantA         = "01920000-0000-7000-8000-00000000000a"
	tenantB         = "01920000-0000-7000-8000-00000000000b"
	defaultLocation = "01920000-0000-7000-8000-000000000001"
)

type fixture struct {
	t        *testing.T
	ctx      context.Context
	admin    *pgx.Conn
	worker   *db.Pool
	svc      *incidents.Service
	monitors *monitors.Service
	actor    monitors.Actor
	clock    time.Time
	late     bool // the next results are replayed ones
}

func newFixture(t *testing.T) *fixture {
	env := pgtest.New(t, pgtest.DBName("incidents"))
	ctx := context.Background()
	admin := env.AdminConn(t)
	user := uuid.New()
	pgtest.MustExec(t, admin,
		`INSERT INTO tenants (id, slug, name) VALUES ('`+tenantA+`', 'a', 'A'), ('`+tenantB+`', 'b', 'B')`,
		`INSERT INTO users (id, email) VALUES ('`+user.String()+`', 'owner@example.com')`)
	sched := scheduler.New()
	svc := incidents.NewService(sched)
	return &fixture{
		t: t, ctx: ctx, admin: admin, worker: env.Pool(t, env.WorkerURL, 4), svc: svc,
		monitors: monitors.NewService(env.Pool(t, env.APIURL, 4), sched, svc),
		actor:    monitors.Actor{TenantID: uuid.MustParse(tenantA), UserID: user, Access: authz.Actor{UserID: user, Role: authz.Owner}},
		clock:    time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC),
	}
}

func (f *fixture) createMonitor(threshold int, notify bool) uuid.UUID {
	f.t.Helper()
	url := "https://shop.example.com/health?token=s3cr3t"
	m, err := f.monitors.Create(f.ctx, f.actor, monitors.CreateInput{
		Name: "Shop", HTTP: &monitors.HTTPSettings{URL: &url, FailureThreshold: &threshold}, NotificationsEnabled: &notify,
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return m.ID
}

// apply feeds one result through the service as the worker does, one minute after the last.
func (f *fixture) apply(monitor uuid.UUID, res machine.Result) machine.Output {
	f.t.Helper()
	out, err := f.applyErr(tenantA, monitor, res)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *fixture) applyErr(tenant string, monitor uuid.UUID, res machine.Result) (machine.Output, error) {
	if res.CheckedAt.IsZero() {
		f.clock = f.clock.Add(time.Minute)
		res.CheckedAt = f.clock
	}
	var out machine.Output
	err := db.WithTenantTx(f.ctx, f.worker, uuid.MustParse(tenant), func(tx pgx.Tx) error {
		var err error
		out, err = f.svc.ApplyResult(f.ctx, tx, incidents.ResultInput{
			TenantID: uuid.MustParse(tenant), MonitorID: monitor, LocationID: uuid.MustParse(defaultLocation), Result: res, Now: res.CheckedAt, Late: f.late,
		})
		return err
	})
	return out, err
}

type state struct {
	status, locStatus string
	failures          int
	lastError         *string
	current           *uuid.UUID
	warned            *time.Time
}

func (f *fixture) state(monitor uuid.UUID) state {
	f.t.Helper()
	var s state
	if err := f.admin.QueryRow(f.ctx, `SELECT ms.status, ls.status, ls.consecutive_failures, ms.last_error_kind, ms.current_incident_id, ms.tls_warned_not_after
		FROM monitor_state ms JOIN monitor_location_state ls ON ls.monitor_id = ms.monitor_id WHERE ms.monitor_id = $1`, monitor).
		Scan(&s.status, &s.locStatus, &s.failures, &s.lastError, &s.current, &s.warned); err != nil {
		f.t.Fatal(err)
	}
	return s
}

type delivery struct {
	kind     string
	incident *uuid.UUID
	payload  map[string]any
}

func (f *fixture) deliveries(monitor uuid.UUID) []delivery {
	f.t.Helper()
	rows, _ := f.admin.Query(f.ctx, `SELECT kind, incident_id, payload FROM notification_deliveries WHERE monitor_id = $1 ORDER BY created_at, id`, monitor)
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (delivery, error) {
		var d delivery
		var raw []byte
		if err := r.Scan(&d.kind, &d.incident, &raw); err != nil {
			return d, err
		}
		return d, json.Unmarshal(raw, &d.payload)
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *fixture) incident(id uuid.UUID) (resolved bool, reason *string, cause *string) {
	f.t.Helper()
	if err := f.admin.QueryRow(f.ctx, `SELECT resolved_at IS NOT NULL, resolve_reason, reason FROM incidents i
		JOIN incident_monitors im ON im.incident_id = i.id WHERE i.id = $1`, id).Scan(&resolved, &reason, &cause); err != nil {
		f.t.Fatal(err)
	}
	return resolved, reason, cause
}

func (f *fixture) addSlack(tenant string) {
	f.t.Helper()
	// In the tenant's Default project, where monitors without a project choice live.
	pgtest.MustExec(f.t, f.admin, `INSERT INTO notification_channels (id, tenant_id, type, config_encrypted, project_id)
		VALUES (gen_random_uuid(), '`+tenant+`', 'slack_webhook', '\x01', (SELECT id FROM projects WHERE tenant_id = '`+tenant+`' AND is_default))`)
}

func failed(kind string) machine.Result { return machine.Result{ErrorKind: kind} }

func TestIntegrationIncidentLifecycle(t *testing.T) {
	f := newFixture(t)
	m := f.createMonitor(2, true)

	// No Slack channel yet: the incident opens but nothing is queued.
	f.apply(m, machine.Result{OK: true})
	if out := f.apply(m, failed("timeout")); out.Transition != machine.None {
		t.Fatalf("first failure: %s", out.Transition)
	}
	if out := f.apply(m, failed("connect")); out.Transition != machine.Opened || len(out.Emit) != 1 {
		t.Fatalf("second failure: %s %v", out.Transition, out.Emit)
	}
	s := f.state(m)
	if s.status != "down" || s.locStatus != "down" || s.failures != 2 || s.current == nil || s.lastError == nil || *s.lastError != "connect" {
		t.Fatalf("after opening: %+v", s)
	}
	if resolved, _, cause := f.incident(*s.current); resolved || cause == nil || *cause != "connect" {
		t.Fatalf("incident resolved=%t cause=%v", resolved, cause)
	}
	if d := f.deliveries(m); len(d) != 0 {
		t.Fatalf("deliveries without a channel: %v", d)
	}

	// With a channel: recovery resolves and queues "resolved" with a payload free of secrets.
	f.addSlack(tenantA)
	opened := *s.current
	if out := f.apply(m, machine.Result{OK: true}); out.Transition != machine.Resolved {
		t.Fatalf("recovery: %s", out.Transition)
	}
	s = f.state(m)
	if s.status != "up" || s.current != nil || s.lastError != nil || s.failures != 0 {
		t.Fatalf("after recovery: %+v", s)
	}
	if resolved, reason, _ := f.incident(opened); !resolved || reason == nil || *reason != incidents.ReasonRecovered {
		t.Fatalf("incident resolved=%t reason=%v", resolved, reason)
	}
	// The channel was added during the incident and never got the opened: no resolved either.
	if d := f.deliveries(m); len(d) != 0 {
		t.Fatalf("resolved to a channel that missed the opened: %+v", d)
	}

	// Down again: "opened" is queued in the same transaction as the incident.
	f.apply(m, failed("timeout"))
	f.apply(m, failed("timeout"))
	d := f.deliveries(m)
	second := *f.state(m).current
	if len(d) != 1 || d[0].kind != "opened" || d[0].payload["reason"] != "timeout" || d[0].incident == nil || *d[0].incident != second {
		t.Fatalf("opened delivery: %+v", d)
	}

	// A result older than the last one changes nothing.
	if out := f.apply(m, machine.Result{OK: true, CheckedAt: f.clock.Add(-time.Hour)}); !out.Ignored || f.state(m).status != "down" {
		t.Fatal("out-of-order result was applied")
	}

	// TLS warning once per certificate.
	notAfter := f.clock.Add(10 * 24 * time.Hour)
	for range 2 {
		f.apply(m, machine.Result{OK: true, TLSNotAfter: &notAfter})
	}
	d = f.deliveries(m)
	kinds := []string{}
	for _, x := range d {
		kinds = append(kinds, x.kind)
	}
	if fmt.Sprint(kinds) != "[opened resolved tls_expiring]" || d[2].payload["daysLeft"] == nil || d[2].incident != nil {
		t.Fatalf("deliveries %v, last %+v", kinds, d[len(d)-1])
	}
	// The resolved payload is free of secrets and names the incident.
	if d[1].incident == nil || *d[1].incident != second || d[1].payload["url"] != "https://shop.example.com/health" ||
		d[1].payload["monitorName"] != "Shop" || d[1].payload["durationSeconds"] == nil {
		t.Fatalf("resolved delivery: %+v", d[1])
	}
	raw, _ := json.Marshal(d[1].payload)
	if strings.Contains(string(raw), "s3cr3t") {
		t.Fatalf("payload leaks the query string: %s", raw)
	}
	if w := f.state(m).warned; w == nil || !w.Equal(notAfter) {
		t.Fatalf("tls_warned_not_after = %v", w)
	}

	// Another tenant's transaction cannot see the monitor.
	if _, err := f.applyErr(tenantB, m, failed("dns")); !errors.Is(err, incidents.ErrMonitorNotFound) {
		t.Fatalf("other tenant: err = %v, want ErrMonitorNotFound", err)
	}
}

// Two servers behind one address show different certificates in turn: one warning a day, not one a check.
func TestIntegrationTLSWarningOnceADay(t *testing.T) {
	f := newFixture(t)
	f.addSlack(tenantA)
	m := f.createMonitor(1, true)
	first, second := f.clock.Add(9*24*time.Hour), f.clock.Add(10*24*time.Hour)
	alternate := func(want int) {
		t.Helper()
		for range 3 {
			f.apply(m, machine.Result{OK: true, TLSNotAfter: &first})
			f.apply(m, machine.Result{OK: true, TLSNotAfter: &second})
		}
		if d := f.deliveries(m); len(d) != want {
			t.Fatalf("%d warnings, want %d: %+v", len(d), want, d)
		}
	}
	alternate(1)
	// The row has the time of the database, the results have the clock of the fixture.
	pgtest.MustExec(t, f.admin, `UPDATE notification_deliveries SET created_at = '`+f.clock.Add(-23*time.Hour).Format(time.RFC3339)+`'`)
	alternate(1)
	pgtest.MustExec(t, f.admin, `UPDATE notification_deliveries SET created_at = '`+f.clock.Add(-25*time.Hour).Format(time.RFC3339)+`'`)
	alternate(2)
}

// A late result marks the incident it opens or resolves, also for a monitor without a channel
// (the outbox carries the marker only when a channel exists); a live result does not.
func TestIntegrationLateMarkerOnIncident(t *testing.T) {
	f := newFixture(t)
	// Each failure must open its own incident here, so none is reopened.
	pgtest.MustExec(t, f.admin, `INSERT INTO incident_settings (tenant_id, reopen_window_minutes) VALUES ('`+tenantA+`', 0)`)
	m := f.createMonitor(1, false)
	marks := func(id uuid.UUID) (opened, resolved bool) {
		f.t.Helper()
		if err := f.admin.QueryRow(f.ctx, `SELECT opened_late, resolved_late FROM incidents WHERE id = $1`, id).Scan(&opened, &resolved); err != nil {
			f.t.Fatal(err)
		}
		return
	}
	f.apply(m, failed("dns"))
	live := *f.state(m).current
	f.late = true
	f.apply(m, machine.Result{OK: true})
	if o, r := marks(live); o || !r {
		t.Fatalf("opened live, resolved late: opened_late=%v resolved_late=%v", o, r)
	}
	f.apply(m, failed("timeout"))
	late := *f.state(m).current
	f.late = false
	f.apply(m, machine.Result{OK: true})
	if o, r := marks(late); !o || r {
		t.Fatalf("opened late, resolved live: opened_late=%v resolved_late=%v", o, r)
	}
}

func TestIntegrationNotifyOff(t *testing.T) {
	f := newFixture(t)
	f.addSlack(tenantA)
	m := f.createMonitor(1, false)
	if out := f.apply(m, failed("dns")); out.Transition != machine.Opened || len(out.Emit) != 0 {
		t.Fatalf("notify off: %s %v", out.Transition, out.Emit)
	}
	f.apply(m, machine.Result{OK: true})
	if d := f.deliveries(m); len(d) != 0 {
		t.Fatalf("deliveries with notifications disabled: %v", d)
	}
}

// A monitor with incidents off goes down without an incident or a notification; turning the switch
// off while an incident is open still lets the recovery resolve it.
func TestIntegrationIncidentsOff(t *testing.T) {
	f := newFixture(t)
	f.addSlack(tenantA)
	off, on := false, true
	url, threshold := "https://shop.example.com/health", 1
	m, err := f.monitors.Create(f.ctx, f.actor, monitors.CreateInput{
		Name: "Quiet", HTTP: &monitors.HTTPSettings{URL: &url, FailureThreshold: &threshold}, IncidentsEnabled: &off,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out := f.apply(m.ID, failed("dns")); out.Transition != machine.None || len(out.Emit) != 0 {
		t.Fatalf("incidents off: %s %v", out.Transition, out.Emit)
	}
	if s := f.state(m.ID); s.status != "down" || s.current != nil {
		t.Fatalf("state = %+v", s)
	}
	if d := f.deliveries(m.ID); len(d) != 0 {
		t.Fatalf("deliveries without incidents: %v", d)
	}
	f.apply(m.ID, machine.Result{OK: true})

	// Switch it back on, open an incident, switch it off again: recovery still resolves it.
	if _, err := f.monitors.Update(f.ctx, f.actor, m.ID, monitors.UpdateInput{IncidentsEnabled: &on}); err != nil {
		t.Fatal(err)
	}
	f.apply(m.ID, failed("dns"))
	if f.state(m.ID).current == nil {
		t.Fatal("no incident with incidents on")
	}
	if _, err := f.monitors.Update(f.ctx, f.actor, m.ID, monitors.UpdateInput{IncidentsEnabled: &off}); err != nil {
		t.Fatal(err)
	}
	if out := f.apply(m.ID, machine.Result{OK: true}); out.Transition != machine.Resolved || f.state(m.ID).current != nil {
		t.Fatalf("recovery after switching off: %s", out.Transition)
	}
}

// A failure shortly after a recovery reopens the incident and tells the channels again; after the
// window, with the window off, or after a pause, a new incident is opened.
func TestIntegrationIncidentReopens(t *testing.T) {
	f := newFixture(t)
	f.addSlack(tenantA)
	events := func(id uuid.UUID, kind string) (n int) {
		f.t.Helper()
		if err := f.admin.QueryRow(f.ctx, `SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = $2`, id, kind).Scan(&n); err != nil {
			f.t.Fatal(err)
		}
		return n
	}

	m := f.createMonitor(1, true)
	f.apply(m, failed("timeout"))
	first := *f.state(m).current
	pgtest.MustExec(t, f.admin, `UPDATE incidents SET acknowledged_at = now() WHERE id = '`+first.String()+`'`)
	f.apply(m, machine.Result{OK: true})
	if st := f.state(m); st.current != nil {
		t.Fatal("incident open after recovery")
	}
	if out := f.apply(m, failed("dns")); out.Transition != machine.Opened {
		t.Fatalf("transition = %s", out.Transition)
	}
	if cur := f.state(m).current; cur == nil || *cur != first {
		t.Fatalf("current incident = %v, want the reopened %s", cur, first)
	}
	if resolved, _, _ := f.incident(first); resolved {
		t.Fatal("reopened incident is resolved")
	}
	var status string
	if err := f.admin.QueryRow(f.ctx, `SELECT status FROM incidents WHERE id = $1`, first).Scan(&status); err != nil || status != "open" {
		t.Fatalf("status = %q, %v", status, err)
	}
	// The acknowledge was about the last outage: this one gets reminders until somebody takes it.
	var acknowledged bool
	if err := f.admin.QueryRow(f.ctx, `SELECT acknowledged_at IS NOT NULL FROM incidents WHERE id = $1`, first).Scan(&acknowledged); err != nil || acknowledged {
		t.Fatalf("reopened incident is still acknowledged (%v)", err)
	}
	if events(first, "reopened") != 1 {
		t.Fatal("no reopened event")
	}
	d := f.deliveries(m)
	if len(d) != 3 || d[2].kind != "opened" || d[2].payload["reopened"] != true || d[0].payload["reopened"] != nil {
		t.Fatalf("deliveries: %v", d)
	}
	f.apply(m, machine.Result{OK: true})
	if d := f.deliveries(m); len(d) != 4 || d[3].kind != "resolved" || d[3].incident == nil || *d[3].incident != first {
		t.Fatalf("deliveries after the second recovery: %v", d)
	}

	// Past the window: a new incident.
	f.clock = f.clock.Add(11 * time.Minute)
	f.apply(m, failed("dns"))
	if cur := f.state(m).current; cur == nil || *cur == first {
		t.Fatalf("incident after the window = %v", cur)
	}

	// Off: a new incident right away.
	third := *f.state(m).current
	f.apply(m, machine.Result{OK: true})
	pgtest.MustExec(t, f.admin, `INSERT INTO incident_settings (tenant_id, reopen_window_minutes) VALUES ('`+tenantA+`', 0)`)
	f.apply(m, failed("dns"))
	if cur := f.state(m).current; cur == nil || *cur == third {
		t.Fatalf("incident with reopening off = %v", cur)
	}

	// A pause resolves without reopening, even inside the window.
	pgtest.MustExec(t, f.admin, `UPDATE incident_settings SET reopen_window_minutes = 10 WHERE tenant_id = '`+tenantA+`'`)
	p := f.createMonitor(1, true)
	f.apply(p, failed("timeout"))
	paused := *f.state(p).current
	if _, err := f.monitors.Pause(f.ctx, f.actor, p); err != nil {
		t.Fatal(err)
	}
	if _, err := f.monitors.Resume(f.ctx, f.actor, p); err != nil {
		t.Fatal(err)
	}
	f.apply(p, failed("timeout"))
	if cur := f.state(p).current; cur == nil || *cur == paused {
		t.Fatalf("incident after a pause = %v", cur)
	}
}

// An incident merged into another one sends no reminder, closes without a "resolved" message and
// is not reopened by the next failure.
func TestIntegrationMergedIncidentStaysQuiet(t *testing.T) {
	f := newFixture(t)
	f.addSlack(tenantA)
	pgtest.MustExec(t, f.admin, `UPDATE notification_channels SET reminder_minutes = 5`)
	merged, kept := f.createMonitor(1, true), f.createMonitor(1, true)
	f.apply(merged, failed("timeout"))
	f.apply(kept, failed("timeout"))
	mergedID, keptID := *f.state(merged).current, *f.state(kept).current
	pgtest.MustExec(t, f.admin, `UPDATE incidents SET merged_into_id = '`+keptID.String()+`' WHERE id = '`+mergedID.String()+`'`)
	pgtest.MustExec(t, f.admin, `UPDATE notification_deliveries SET status = 'sent', sent_at = now(), created_at = now() - interval '1 hour'`)

	var n int
	if err := f.admin.QueryRow(f.ctx, `SELECT enqueue_incident_reminders(100)`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("reminders = %d, %v; want one, for the incident that was not merged", n, err)
	}
	if err := f.admin.QueryRow(f.ctx, `SELECT count(*) FROM notification_deliveries WHERE kind = 'reminder' AND incident_id = $1`, mergedID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("reminders of the merged incident = %d, %v", n, err)
	}

	f.apply(merged, machine.Result{OK: true})
	for _, d := range f.deliveries(merged) {
		if d.kind == "resolved" {
			t.Fatalf("a merged incident sent %v", d)
		}
	}
	if resolved, reason, _ := f.incident(mergedID); !resolved || reason == nil || *reason != incidents.ReasonRecovered {
		t.Fatalf("merged incident after recovery: %v %v", resolved, reason)
	}
	f.apply(merged, failed("timeout"))
	if cur := f.state(merged).current; cur == nil || *cur == mergedID {
		t.Fatalf("the next failure reopened the merged incident: %v", cur)
	}
}

func TestIntegrationPauseAndDeleteResolveIncidents(t *testing.T) {
	f := newFixture(t)
	f.addSlack(tenantA)
	for _, c := range []struct {
		reason string
		action func(id uuid.UUID) error
	}{
		{incidents.ReasonPaused, func(id uuid.UUID) error { _, err := f.monitors.Pause(f.ctx, f.actor, id); return err }},
		{incidents.ReasonDeleted, func(id uuid.UUID) error { return f.monitors.Delete(f.ctx, f.actor, id) }},
	} {
		t.Run(c.reason, func(t *testing.T) {
			m := f.createMonitor(1, true)
			f.apply(m, failed("timeout"))
			open := f.state(m).current
			if open == nil {
				t.Fatal("no incident opened")
			}
			if err := c.action(m); err != nil {
				t.Fatal(err)
			}
			if resolved, reason, _ := f.incident(*open); !resolved || reason == nil || *reason != c.reason {
				t.Fatalf("incident resolved=%t reason=%v, want %s", resolved, reason, c.reason)
			}
			if s := f.state(m); s.current != nil {
				t.Fatalf("current incident still set: %+v", s)
			}
			// Only the "opened" row: pause and delete never notify.
			if d := f.deliveries(m); len(d) != 1 || d[0].kind != "opened" {
				t.Fatalf("deliveries %+v", d)
			}
			// A late result of a paused or deleted monitor is ignored.
			if out := f.apply(m, machine.Result{OK: true}); !out.Ignored {
				t.Fatal("result for a paused/deleted monitor was applied")
			}
		})
	}

	t.Run("pause without an open incident", func(t *testing.T) {
		m := f.createMonitor(2, true)
		if _, err := f.monitors.Pause(f.ctx, f.actor, m); err != nil {
			t.Fatal(err)
		}
	})
}

// Each emitted kind is queued once per active channel of the monitor that receives its event:
// every live active channel when the monitor selects none, otherwise only the selected ones.
func TestIntegrationDeliveryPerChannel(t *testing.T) {
	f := newFixture(t)
	channel := func(tenant, name, cols, vals string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if !strings.Contains(cols, "project_id") {
			cols, vals = cols+", project_id", vals+", "+`(SELECT id FROM projects WHERE tenant_id = '`+tenant+`' AND is_default)`
		}
		pgtest.MustExec(t, f.admin, `INSERT INTO notification_channels (id, tenant_id, type, config_encrypted, name`+cols+`)
			VALUES ('`+id.String()+`', '`+tenant+`', 'slack_webhook', '\x01', '`+name+`'`+vals+`)`)
		return id
	}
	all := channel(tenantA, "all", "", "")
	downOnly := channel(tenantA, "down", ", events", ", '{down}'")
	recoveredOnly := channel(tenantA, "recovered", ", events", ", '{recovered}'")
	channel(tenantA, "failed", ", status", ", 'failed'")
	channel(tenantA, "deleted", ", deleted_at, status", ", now(), 'failed'")
	other := channel(tenantB, "other tenant", "", "")
	names := map[uuid.UUID]string{all: "all", downOnly: "down", recoveredOnly: "recovered"}
	sent := func(monitor uuid.UUID) string {
		t.Helper()
		rows, err := f.admin.Query(f.ctx, `SELECT kind, channel_id FROM notification_deliveries WHERE monitor_id = $1 ORDER BY created_at, id`, monitor)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for rows.Next() {
			var kind string
			var ch uuid.UUID
			if err := rows.Scan(&kind, &ch); err != nil {
				t.Fatal(err)
			}
			n, ok := names[ch]
			if !ok {
				n = ch.String()
			}
			out = append(out, kind+":"+n)
		}
		return strings.Join(out, " ")
	}
	cycle := func(m uuid.UUID) {
		f.apply(m, failed("timeout"))
		f.apply(m, machine.Result{OK: true})
	}

	everyChannel := f.createMonitor(1, true)
	cycle(everyChannel)
	if got := sent(everyChannel); got != "opened:all opened:down resolved:all resolved:recovered" {
		t.Fatalf("no selection: %s", got)
	}

	url := "https://shop.example.com/selected"
	sel := []uuid.UUID{recoveredOnly, downOnly}
	m, err := f.monitors.Create(f.ctx, f.actor, monitors.CreateInput{Name: "Selected", HTTP: &monitors.HTTPSettings{URL: &url, FailureThreshold: ptr(1)}, ChannelIDs: &sel})
	if err != nil {
		t.Fatal(err)
	}
	cycle(m.ID)
	if got := sent(m.ID); got != "opened:down resolved:recovered" {
		t.Fatalf("selection: %s", got)
	}

	// Another tenant's channel cannot be selected.
	bad := []uuid.UUID{other}
	if _, err := f.monitors.Update(f.ctx, f.actor, m.ID, monitors.UpdateInput{ChannelIDs: &bad}); err == nil || !strings.Contains(err.Error(), "channelIds") {
		t.Fatalf("other tenant's channel: %v", err)
	}
	// Clearing the selection goes back to every channel.
	none := []uuid.UUID{}
	if _, err := f.monitors.Update(f.ctx, f.actor, m.ID, monitors.UpdateInput{ChannelIDs: &none}); err != nil {
		t.Fatal(err)
	}
	cycle(m.ID)
	if got := sent(m.ID); got != "opened:down resolved:recovered opened:all opened:down resolved:all resolved:recovered" {
		t.Fatalf("cleared selection: %s", got)
	}

	// A resolved follows the opened, not the route: after the selection moved to a channel created
	// during the incident, the channels that saw the opened still get the resolved and the new one gets none.
	moved, err := f.monitors.Create(f.ctx, f.actor, monitors.CreateInput{Name: "Moved", HTTP: &monitors.HTTPSettings{URL: &url, FailureThreshold: ptr(1)}})
	if err != nil {
		t.Fatal(err)
	}
	f.apply(moved.ID, failed("timeout"))
	midway := channel(tenantA, "midway", "", "")
	names[midway] = "midway"
	away := []uuid.UUID{midway}
	if _, err := f.monitors.Update(f.ctx, f.actor, moved.ID, monitors.UpdateInput{ChannelIDs: &away}); err != nil {
		t.Fatal(err)
	}
	f.apply(moved.ID, machine.Result{OK: true})
	if got := sent(moved.ID); got != "opened:all opened:down resolved:all" {
		t.Fatalf("moved during an incident: %s", got)
	}
}

func ptr[T any](v T) *T { return &v }

// A reopened incident is a new outage: a page it was unpublished from shows it again, also after
// it recovers.
func TestIntegrationReopenClearsPageExclusions(t *testing.T) {
	f := newFixture(t)
	m := f.createMonitor(1, false)
	f.apply(m, failed("timeout"))
	first := *f.state(m).current
	f.apply(m, machine.Result{OK: true})
	page := uuid.New()
	pgtest.MustExec(t, f.admin,
		`INSERT INTO status_pages (id, tenant_id, slug, title, project_id, published) SELECT '`+page.String()+`', tenant_id, 'shop', 'Shop', project_id, true FROM monitors WHERE id = '`+m.String()+`'`,
		`INSERT INTO status_page_components (id, tenant_id, page_id, monitor_id, public_name, position) VALUES (gen_random_uuid(), '`+tenantA+`', '`+page.String()+`', '`+m.String()+`', 'Shop', 0)`,
		`INSERT INTO incident_status_page_exclusions (tenant_id, incident_id, status_page_id) VALUES ('`+tenantA+`', '`+first.String()+`', '`+page.String()+`')`)
	excluded := func() (n int) {
		t.Helper()
		if err := f.admin.QueryRow(f.ctx, `SELECT count(*) FROM incident_status_page_exclusions WHERE incident_id = $1`, first).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	f.apply(m, failed("dns"))
	if cur := f.state(m).current; cur == nil || *cur != first {
		t.Fatalf("current incident = %v, want the reopened %s", cur, first)
	}
	if n := excluded(); n != 0 {
		t.Fatalf("reopened incident still left off %d page(s)", n)
	}
	f.apply(m, machine.Result{OK: true})
	if n := excluded(); n != 0 {
		t.Fatalf("recovered incident left off %d page(s)", n)
	}
}
