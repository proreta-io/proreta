package worker_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/checks"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/monitorrequest"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
	"github.com/proreta-io/proreta/backend/internal/worker"
)

// Proreta's own worker checks the sealed content rule, fails an answer over the time limit, opens
// the incident with that reason, and keeps the answer out of the database and the log.
func TestIntegrationWorkerContentAndTimeLimit(t *testing.T) {
	e := newEnv(t, "workercontent")
	const answer = "answer-text-9a77"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(80 * time.Millisecond)
		}
		_, _ = io.WriteString(w, `{"status":"ok","note":"`+answer+`"}`)
	}))
	defer srv.Close()
	keys, err := crypto.NewKeyring(map[string][]byte{"r1": bytes.Repeat([]byte{4}, 32)}, "r1")
	if err != nil {
		t.Fatal(err)
	}
	monitor := func(path string, c *checks.Content, limit int) uuid.UUID {
		id := e.monitor(tenantA, srv.URL+path, 1)
		if c != nil {
			sealed, err := monitorrequest.Seal(keys, uuid.MustParse(tenantA), id, monitorrequest.Secrets{Content: c})
			if err != nil {
				t.Fatal(err)
			}
			pgtest.MustExec(t, e.admin, fmt.Sprintf(`UPDATE monitors SET config = config || '{"request":"%s"}' WHERE id = '%s'`, sealed, id))
		}
		if limit > 0 {
			pgtest.MustExec(t, e.admin, fmt.Sprintf(`UPDATE monitors SET config = config || '{"maxResponseMs":%d}' WHERE id = '%s'`, limit, id))
		}
		return id
	}
	want := map[uuid.UUID]string{
		monitor("/", &checks.Content{Mode: checks.ContentJSONField, Field: "status", Value: "ok"}, 10000): "",
		monitor("/", &checks.Content{Mode: checks.ContentNotContains, Value: "status"}, 0):                checks.KindUnexpectedContent,
		monitor("/slow", nil, 20):    checks.KindSlowResponse,
		monitor("/slow", nil, 10000): "",
		monitor("/slow", nil, 0):     "",
		// Both fail: the content is checked first.
		monitor("/slow", &checks.Content{Mode: checks.ContentContains, Value: "absent"}, 20): checks.KindUnexpectedContent,
	}

	sched := scheduler.New()
	w := worker.New(worker.Config{ClaimBatch: 100, Concurrency: 50, TenantConcurrency: 10, HostConcurrency: 10,
		PollInterval: 50 * time.Millisecond, FlushInterval: 20 * time.Millisecond}, worker.Deps{
		Pool: e.Pool(t, e.WorkerURL, 4), Scheduler: sched, Incidents: incidents.NewService(sched),
		Prober: checks.NewHTTPSProber(srv.Client()), RequestKeys: keys,
		Metrics: worker.NewMetrics(prometheus.NewRegistry()), Log: slog.New(slog.NewTextHandler(&e.logs, nil)), Jitter: func() time.Duration { return 0 },
	})
	w.RunOnce(context.Background())
	for id, kind := range want {
		if n := e.count(`SELECT count(*) FROM check_results WHERE monitor_id = $1 AND ok = ($2 = '') AND COALESCE(error_kind, '') = $2 AND status_code = 200 AND latency_ms IS NOT NULL`, id, kind); n != 1 {
			t.Errorf("monitor %s: no result with kind %q", id, kind)
		}
		opened := 0
		if kind != "" {
			opened = 1
		}
		if n := e.count(`SELECT count(*) FROM incidents WHERE monitor_id = $1 AND reason = $2`, id, kind); n != opened {
			t.Errorf("monitor %s: %d incidents with reason %q, want %d", id, n, kind, opened)
		}
	}
	for _, table := range []string{"check_results", "incidents", "monitor_state", "monitor_location_state", "notification_deliveries"} {
		if n := e.count(`SELECT count(*) FROM ` + table + ` AS x WHERE x::text LIKE '%` + answer + `%'`); n != 0 {
			t.Errorf("%s holds the text of the answer", table)
		}
	}
	if strings.Contains(e.logs.String(), answer) {
		t.Error("the log holds the text of the answer")
	}
}
