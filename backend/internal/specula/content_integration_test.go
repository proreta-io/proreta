package specula_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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
	"github.com/proreta-io/proreta/backend/internal/safehttp"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/specula/executor"
	"github.com/proreta-io/proreta/backend/internal/specula/gateway"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// syncBuffer collects the log lines of several goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// Pull mode, with a real executor: a monitor with a content rule is not claimed for an executor that
// did not announce http/content, one that did checks the rule, the response time limit is applied by
// the server, and the answer is in no table and no log.
func TestIntegrationSpeculaContent(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("speculacontent"))
	ctx := context.Background()
	admin := env.AdminConn(t)
	user := uuid.New()
	pgtest.MustExec(t, admin,
		`INSERT INTO tenants (id, slug, name) VALUES ('`+tenantA+`', 'a', 'A')`,
		`INSERT INTO users (id, email) VALUES ('`+user.String()+`', 'owner@example.com')`)
	keys, err := crypto.NewKeyring(map[string][]byte{"r1": bytes.Repeat([]byte{4}, 32)}, "r1")
	if err != nil {
		t.Fatal(err)
	}
	apiPool, worker := env.Pool(t, env.APIURL, 4), env.Pool(t, env.WorkerURL, 4)
	sched := scheduler.New()
	inc := incidents.NewService(sched)
	mon := monitors.NewService(apiPool, sched, inc).WithRequestKeys(keys)
	macts := monitors.Actor{TenantID: uuid.MustParse(tenantA), UserID: user, Access: authz.Actor{UserID: user, Role: authz.Owner}}
	s, token, err := specula.NewService(apiPool).Create(ctx, specula.Actor{TenantID: macts.TenantID, UserID: user}, specula.CreateInput{Name: "Prod", AllProjects: true})
	if err != nil {
		t.Fatal(err)
	}
	const answer = "answer-text-31d0"
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(60 * time.Millisecond)
		_, _ = io.WriteString(w, `{"status":"ok","note":"`+answer+`"}`)
	}))
	defer site.Close()
	create := func(name string, h monitors.HTTPSettings) uuid.UUID {
		t.Helper()
		h.URL, h.FailureThreshold = &site.URL, ptr(1)
		m, err := mon.Create(ctx, macts, monitors.CreateInput{Name: name, SpeculaID: &s.ID, HTTP: &h})
		if err != nil {
			t.Fatal(err)
		}
		pgtest.MustExec(t, admin, `UPDATE monitor_location_state SET next_run_at = now() - interval '1 minute' WHERE monitor_id = '`+m.ID.String()+`'`)
		return m.ID
	}
	want := map[uuid.UUID]string{
		create("good", monitors.HTTPSettings{Content: &checks.Content{Mode: "json_field", Field: "status", Value: "ok"}}): "ok",
		create("bad", monitors.HTTPSettings{Content: &checks.Content{Mode: "contains", Value: "ready"}}):                  checks.KindUnexpectedContent,
	}
	slow := create("slow", monitors.HTTPSettings{MaxResponseMs: ptr(20)})

	// Before http/content: only the monitor without a rule is claimed.
	pgtest.MustExec(t, admin, `UPDATE specula_agents SET capabilities = '{tcp,tcp/probe}' WHERE id = '`+s.ID.String()+`'`)
	var code string
	if err := admin.QueryRow(ctx, `SELECT l.code FROM probe_locations l JOIN specula_agents a ON a.location_id = l.id WHERE a.id = $1`, s.ID).Scan(&code); err != nil {
		t.Fatal(err)
	}
	if jobs, err := sched.Claim(ctx, worker, 10, code); err != nil || len(jobs) != 1 || jobs[0].MonitorID != slow {
		t.Fatalf("an executor without http/content was handed %+v (%v)", jobs, err)
	}
	pgtest.MustExec(t, admin, `UPDATE monitor_location_state SET lease_token = NULL, lease_until = NULL`)
	want[slow] = checks.KindSlowResponse

	var logs syncBuffer
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	gw := httptest.NewServer(withoutSchedule(gateway.New(gateway.Deps{
		Pool: worker, Scheduler: sched, Recorder: checkresult.Recorder{Scheduler: sched, Incidents: inc, Clock: clock.System{}},
		RequestKeys: keys, Log: log, Registerer: prometheus.NewRegistry(),
	})))
	defer gw.Close()
	exec := executor.New(executor.Config{
		BaseURL: gw.URL, Token: token, Version: "test", Hostname: "pod-1", Concurrency: 4, PollInterval: 100 * time.Millisecond,
		Prober: checks.NewHTTPSProber(safehttp.NewPrivateClient(safehttp.Options{MaxRedirects: 3})), Log: log,
	})
	runCtx, stop := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- exec.Run(runCtx) }()
	defer func() {
		stop()
		if err := <-done; err != nil {
			t.Logf("executor stopped: %v", err)
		}
	}()
	for id, kind := range want {
		var got string
		for deadline := time.Now().Add(20 * time.Second); got == "" && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			_ = admin.QueryRow(ctx, `SELECT CASE WHEN ok THEN 'ok' ELSE error_kind END FROM check_results WHERE monitor_id = $1 LIMIT 1`, id).Scan(&got)
		}
		if got != kind {
			t.Errorf("monitor %s: %q, want %q", id, got, kind)
		}
	}
	for _, table := range []string{"check_results", "incidents", "monitor_location_state", "notification_deliveries"} {
		var n int
		if err := admin.QueryRow(ctx, `SELECT count(*) FROM `+table+` AS x WHERE x::text LIKE '%`+answer+`%'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d rows hold the text of the answer (%v)", table, n, err)
		}
	}
	if strings.Contains(logs.String(), answer) {
		t.Error("a log holds the text of the answer")
	}
}
