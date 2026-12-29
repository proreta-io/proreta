package worker_test

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/checks"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/worker"
)

// resultProber gives every check the same result.
type resultProber checks.Result

func (p resultProber) Probe(context.Context, checks.Request) checks.Result {
	res := checks.Result(p)
	res.CheckedAt = time.Now().UTC()
	return res
}

func (e *env) canaryWorker(p, canary checks.Prober, cfg worker.Config) (*worker.Worker, *prometheus.Registry) {
	log := slog.New(slog.NewTextHandler(&e.logs, nil))
	var c *worker.Canary
	if canary != nil {
		c = worker.NewCanary([]string{"https://one.example.com/", "https://two.example.com/"}, canary, log)
	}
	reg, sched := prometheus.NewRegistry(), scheduler.New()
	return worker.New(cfg, worker.Deps{
		Pool: e.Pool(e.t, e.WorkerURL, 4), Scheduler: sched, Incidents: incidents.NewService(sched).WithMetrics(incidents.NewMetrics(reg)),
		Prober: p, Canary: c, Metrics: worker.NewMetrics(reg), Log: log, Jitter: func() time.Duration { return 0 },
	}), reg
}

func TestIntegrationCanary(t *testing.T) {
	cfg := worker.Config{ClaimBatch: 10, Concurrency: 5, TenantConcurrency: 5, HostConcurrency: 5}
	timeout := resultProber{ErrorKind: checks.KindTimeout}
	answers := resultProber{ErrorKind: checks.KindUnexpectedStatus, StatusCode: 503}

	t.Run("offline: results are dropped and the leases released", func(t *testing.T) {
		e := newEnv(t, "workeroffline")
		e.monitor(tenantA, "https://a.example.com/", 1)
		e.monitor(tenantB, "https://b.example.com/", 1)
		w, reg := e.canaryWorker(timeout, timeout, cfg)
		w.RunOnce(e.ctx)
		if n := e.count(`SELECT (SELECT count(*) FROM check_results) + (SELECT count(*) FROM incidents) + (SELECT count(*) FROM notification_deliveries)`); n != 0 {
			t.Fatalf("%d rows written while offline", n)
		}
		if n := e.count(`SELECT count(*) FROM monitor_location_state WHERE lease_token IS NULL AND status = 'unknown' AND consecutive_failures = 0
			AND last_checked_at IS NULL AND next_run_at BETWEEN now() + interval '5 seconds' AND now() + interval '10 seconds'`); n != 2 {
			t.Fatalf("%d of 2 leases released with a delay", n)
		}
		if d, c := metric(t, reg, "proreta_worker_offline_discarded_total"), metric(t, reg, "proreta_worker_checks_total"); d != 2 || c != 0 {
			t.Fatalf("dropped %v, counted %v", d, c)
		}
		if n := strings.Count(e.logs.String(), "level=WARN"); n != 1 {
			t.Fatalf("%d warnings for one outage:\n%s", n, e.logs.String())
		}
	})

	// The same result with the canaries fine and with no canaries at all: the failure is recorded.
	for name, tc := range map[string]struct {
		db             string
		result, canary checks.Prober
	}{
		"target down, canaries answer":            {"workercanaryok", timeout, answers},
		"no canaries configured":                  {"workercanaryoff", timeout, nil},
		"status received, canaries do not answer": {"workercanarystatus", answers, timeout},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, tc.db)
			m := e.monitor(tenantA, "https://a.example.com/", 1)
			w, reg := e.canaryWorker(tc.result, tc.canary, cfg)
			w.RunOnce(e.ctx)
			if n := e.count(`SELECT count(*) FROM check_results WHERE monitor_id = $1 AND NOT ok`, m); n != 1 {
				t.Fatalf("%d failures recorded", n)
			}
			if n := e.count(`SELECT count(*) FROM incidents`); n != 1 {
				t.Fatalf("%d incidents", n)
			}
			if d := metric(t, reg, "proreta_worker_offline_discarded_total"); d != 0 {
				t.Fatalf("dropped %v", d)
			}
		})
	}

	t.Run("shutdown during a canary probe", func(t *testing.T) {
		e := newEnv(t, "workercanarystop")
		m := e.monitor(tenantA, "https://a.example.com/", 1)
		started := make(chan struct{}, 2)
		cfg := cfg
		cfg.DrainTimeout = 100 * time.Millisecond
		w, reg := e.canaryWorker(timeout, hangingProber{started}, cfg)
		ctx, cancel := context.WithCancel(e.ctx)
		errc := make(chan error, 1)
		go func() { errc <- w.Run(ctx) }()
		<-started
		cancel()
		select {
		case err := <-errc:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the worker did not stop")
		}
		if n := e.count(`SELECT count(*) FROM check_results`); n != 0 {
			t.Fatalf("%d results written", n)
		}
		if n := e.count(`SELECT count(*) FROM monitor_location_state WHERE monitor_id = $1 AND lease_token IS NULL AND next_run_at <= now()`, m); n != 1 {
			t.Fatal("the job was not given back at once")
		}
		if c := metric(t, reg, "proreta_worker_cancelled_checks_total"); c != 1 {
			t.Fatalf("cancelled %v", c)
		}
	})
}

// hangingProber blocks until its context ends.
type hangingProber struct{ started chan struct{} }

func (p hangingProber) Probe(ctx context.Context, _ checks.Request) checks.Result {
	p.started <- struct{}{}
	<-ctx.Done()
	return checks.Result{Cancelled: true, CheckedAt: time.Now().UTC()}
}
