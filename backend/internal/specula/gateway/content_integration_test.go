package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/checkresult"
	"github.com/proreta-io/proreta/backend/internal/checks"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/monitors"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/specula/gateway"
	"github.com/proreta-io/proreta/backend/internal/specula/wire"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// Schedule mode: a monitor with a content rule goes only to an executor that announced http/content
// (one with an expect rule: tcp/probe), and a passed check of any other executor (a downgraded one with a cached schedule) is not stored.
// The response time limit needs no capability: the server applies it to every report.
func TestIntegrationScheduleContent(t *testing.T) {
	pg := pgtest.New(t, pgtest.DBName("speculaschedcontent"))
	ctx := context.Background()
	admin := pg.AdminConn(t)
	user := uuid.New()
	pgtest.MustExec(t, admin,
		`INSERT INTO tenants (id, slug, name) VALUES ('`+tenantA+`', 'a', 'A')`,
		`INSERT INTO users (id, email) VALUES ('`+user.String()+`', 'owner@example.com')`)
	apiPool, worker := pg.Pool(t, pg.APIURL, 4), pg.Pool(t, pg.WorkerURL, 4)
	keys, err := crypto.NewKeyring(map[string][]byte{"r1": bytes.Repeat([]byte{6}, 32)}, "r1")
	if err != nil {
		t.Fatal(err)
	}
	sched := scheduler.New()
	inc := incidents.NewService(sched)
	mon := monitors.NewService(apiPool, sched, inc).WithRequestKeys(keys)
	s, token, err := specula.NewService(apiPool).Create(ctx, specula.Actor{TenantID: uuid.MustParse(tenantA), UserID: user}, specula.CreateInput{Name: "A", AllProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	url, limit := "http://svc.internal/health", 500
	create := func(name string, h monitors.HTTPSettings) uuid.UUID {
		t.Helper()
		h.URL = &url
		m, err := mon.Create(ctx, monitors.Actor{TenantID: uuid.MustParse(tenantA), UserID: user, Access: authz.Actor{UserID: user, Role: authz.Owner}},
			monitors.CreateInput{Name: name, SpeculaID: &s.ID, HTTP: &h})
		if err != nil {
			t.Fatal(err)
		}
		return m.ID
	}
	content := create("content", monitors.HTTPSettings{Content: &checks.Content{Mode: "json_field", Field: "status", Value: "ok"}})
	limited := create("limited", monitors.HTTPSettings{MaxResponseMs: &limit})
	pgtest.MustExec(t, admin, `UPDATE monitor_schedule_epochs SET active_from = now() - interval '1 hour', anchor = floor(extract(epoch FROM now() - interval '1 hour'))::bigint + 7`)
	srv := httptest.NewServer(gateway.New(gateway.Deps{
		Limits: openLimits, Pool: worker, Scheduler: sched, Recorder: checkresult.Recorder{Scheduler: sched, Incidents: inc, Clock: clock.System{}},
		RequestKeys: keys, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Registerer: prometheus.NewRegistry(), ScheduleTTL: time.Millisecond,
	}))
	defer srv.Close()
	caps := func(c string) {
		pgtest.MustExec(t, admin, `UPDATE specula_agents SET capabilities = '`+c+`' WHERE id = '`+s.ID.String()+`'`)
		time.Sleep(10 * time.Millisecond)
	}
	schedule := func() map[uuid.UUID]wire.ScheduledMonitor {
		t.Helper()
		a, b := getSchedule(t, srv, token, "")
		var sc wire.Schedule
		if a.StatusCode != http.StatusOK || json.Unmarshal(b, &sc) != nil {
			t.Fatalf("schedule: %d %s", a.StatusCode, b)
		}
		out := map[uuid.UUID]wire.ScheduledMonitor{}
		for _, m := range sc.Monitors {
			out[m.MonitorID] = m
		}
		return out
	}
	// report sends a result for the slot k intervals ago and returns its outcome.
	report := func(id uuid.UUID, k int64, latency int, kind string) string {
		t.Helper()
		var anchor, interval int64
		if err := admin.QueryRow(ctx, `SELECT anchor, interval_seconds FROM monitor_schedule_epochs WHERE monitor_id = $1`, id).Scan(&anchor, &interval); err != nil {
			t.Fatal(err)
		}
		slot := anchor + ((time.Now().Unix()-anchor)/interval-k)*interval
		code, b := call(t, srv, token, "/reports", wire.ReportsRequest{Results: []wire.Report{
			{MonitorID: id, Epoch: 1, Slot: slot, OK: kind == "", StatusCode: 200, LatencyMs: latency, ErrorKind: kind}}})
		var out wire.ReportsResponse
		if code != http.StatusOK || json.Unmarshal(b, &out) != nil || len(out.Outcomes) != 1 {
			t.Fatalf("reports: %d %s", code, b)
		}
		return out.Outcomes[0].Outcome
	}
	kinds := func(id uuid.UUID) (out string) {
		t.Helper()
		if err := admin.QueryRow(ctx, `SELECT COALESCE(string_agg(COALESCE(error_kind, 'ok'), ',' ORDER BY checked_at), '') FROM check_results WHERE monitor_id = $1`, id).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	caps(`{tcp,tcp/probe,schedule/1}`)
	if got := schedule(); len(got) != 1 || got[limited].MonitorID != limited {
		t.Errorf("an older executor was served %+v", got)
	}
	if o := report(content, 5, 20, ""); o != wire.OutcomeSuperseded || kinds(content) != "" {
		t.Errorf("a pass from an older executor: %s, stored %q", o, kinds(content))
	}
	for k, latency := range []int64{500, 501} {
		if o := report(limited, int64(5-k), int(latency), ""); o != wire.OutcomeRecorded {
			t.Errorf("limited: %s", o)
		}
	}
	if got := kinds(limited); got != "ok,slow_response" {
		t.Errorf("limited: stored %q", got)
	}

	caps(`{tcp,tcp/probe,http/content,schedule/1}`)
	got := schedule()
	if c := got[content].Content; len(got) != 2 || c == nil || *c != (wire.HTTPContent{Mode: "json_field", Field: "status", Value: "ok"}) || got[limited].Content != nil {
		t.Fatalf("schedule = %+v", got)
	}
	if o := report(content, 4, 20, ""); o != wire.OutcomeRecorded {
		t.Errorf("a pass from a current executor: %s", o)
	}
	if o := report(content, 3, 20, checks.KindUnexpectedContent); o != wire.OutcomeRecorded || kinds(content) != "ok,unexpected_content" {
		t.Errorf("a failure from a current executor: %s, stored %q", o, kinds(content))
	}
	// The kind of the time limit belongs to the server, an executor may not report it.
	if o := report(limited, 2, 20, checks.KindSlowResponse); o != wire.OutcomeRejected {
		t.Errorf("slow_response from an executor: %s", o)
	}

	// The same for a tcp monitor with an expect rule and tcp/probe.
	host, port := "svc.internal", 3000
	m, err := mon.Create(ctx, monitors.Actor{TenantID: uuid.MustParse(tenantA), UserID: user, Access: authz.Actor{UserID: user, Role: authz.Owner}},
		monitors.CreateInput{Type: monitors.TypeTCP, Name: "probe", SpeculaID: &s.ID, TCP: &monitors.TCPSettings{Host: &host, Port: &port,
			Expect: &monitors.TCPExpect{Mode: "contains", Value: "ok"}}})
	if err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, admin, `UPDATE monitor_schedule_epochs SET active_from = now() - interval '1 hour', anchor = floor(extract(epoch FROM now() - interval '1 hour'))::bigint + 7 WHERE monitor_id = '`+m.ID.String()+`'`)
	caps(`{tcp,http/content,schedule/1}`)
	if o := report(m.ID, 5, 20, ""); o != wire.OutcomeSuperseded || kinds(m.ID) != "" {
		t.Errorf("a tcp pass from an older executor: %s, stored %q", o, kinds(m.ID))
	}
	caps(`{tcp,tcp/probe,http/content,schedule/1}`)
	if o := report(m.ID, 5, 20, ""); o != wire.OutcomeRecorded {
		t.Errorf("a tcp pass from a current executor: %s", o)
	}
}
