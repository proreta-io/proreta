package jobs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/jobs"
	"github.com/proreta-io/proreta/backend/internal/monitors"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const (
	tenantA         = "01920000-0000-7000-8000-00000000000a"
	tenantB         = "01920000-0000-7000-8000-00000000000b"
	userID          = "01920000-0000-7000-8000-0000000000ee"
	defaultLocation = "01920000-0000-7000-8000-000000000001"
	webhookA        = "https://hooks.slack.com/services/TAAA/BAAA/secretAAAA"
	webhookB        = "https://hooks.slack.com/services/TBBB/BBBB/secretBBBB"
)

// fakeSlack is the Slack side: it answers with the queued statuses (200 when the queue is empty)
// and records every message with the webhook path it was posted to.
type fakeSlack struct {
	mu         sync.Mutex
	statuses   []int
	retryAfter string
	posts      []post
	srv        *httptest.Server
}

type post struct{ path, text string }

func newFakeSlack(t *testing.T) *fakeSlack {
	f := &fakeSlack{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Text string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		f.posts = append(f.posts, post{r.URL.Path, body.Text})
		status := http.StatusOK
		if len(f.statuses) > 0 {
			status, f.statuses = f.statuses[0], f.statuses[1:]
		}
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", f.retryAfter)
		}
		f.mu.Unlock()
		w.WriteHeader(status)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeSlack) queue(statuses ...int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.statuses = append(f.statuses, statuses...)
}

func (f *fakeSlack) sent() []post {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.posts)
}

// Do sends the notifier's request to the fake server (the production guard refuses loopback).
func (f *fakeSlack) Do(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(f.srv.URL)
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host, out.Host = u.Scheme, u.Host, ""
	return f.srv.Client().Do(out)
}

type env struct {
	*pgtest.Env
	t     *testing.T
	ctx   context.Context
	admin *pgx.Conn
	keys  *crypto.Keyring
	slack *fakeSlack
	// channel ids by tenant
	channels map[string]uuid.UUID
	logs     *bytes.Buffer
	logMu    sync.Mutex
}

func newEnv(t *testing.T, name string) *env {
	keys, err := crypto.NewKeyring(map[string][]byte{"k1": bytes.Repeat([]byte{3}, 32)}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	e := &env{Env: pgtest.New(t, pgtest.DBName(name)), t: t, ctx: context.Background(), keys: keys, slack: newFakeSlack(t),
		channels: map[string]uuid.UUID{}, logs: &bytes.Buffer{}}
	e.admin = e.AdminConn(t)
	pgtest.MustExec(t, e.admin,
		`INSERT INTO tenants (id, slug, name) VALUES ('`+tenantA+`', 'a', 'A'), ('`+tenantB+`', 'b', 'B')`,
		`INSERT INTO users (id, email) VALUES ('`+userID+`', 'u@example.com')`)
	// Channels are configured through the owning service, so the stored value is the real envelope.
	channels := notify.NewService(e.Pool(t, e.APIURL, 2), keys, nil, "")
	for tenant, hook := range map[string]string{tenantA: webhookA, tenantB: webhookB} {
		c, err := channels.Create(e.ctx, notify.Actor{TenantID: uuid.MustParse(tenant), UserID: uuid.MustParse(userID), Access: authz.Actor{Role: authz.Owner}}, notify.CreateInput{Name: "alerts", WebhookURL: hook})
		if err != nil {
			t.Fatal(err)
		}
		e.channels[tenant] = c.ID
	}
	return e
}

func (e *env) Write(p []byte) (int, error) {
	e.logMu.Lock()
	defer e.logMu.Unlock()
	return e.logs.Write(p)
}

func (e *env) monitor(tenant, name string) uuid.UUID {
	e.t.Helper()
	id := uuid.New()
	pgtest.MustExec(e.t, e.admin,
		fmt.Sprintf(`INSERT INTO monitors (id, tenant_id, project_id, name, config)
			VALUES ('%s', '%s', (SELECT id FROM projects WHERE tenant_id = '%s' AND is_default), '%s', '{"url":"https://example.com/"}')`, id, tenant, tenant, name))
	return id
}

// deliver queues an outbox row like the incident service does and returns its id.
func (e *env) deliver(tenant string, monitor uuid.UUID, kind string, payload map[string]any) uuid.UUID {
	e.t.Helper()
	id := uuid.Must(uuid.NewV7())
	var incident *uuid.UUID
	if kind != notify.DeliveryTLSExpiring {
		inc := uuid.New()
		incident = &inc
		// A reminder is checked against its open incident and monitor; the other kinds get
		// manual incidents without a monitor, so several can be open for one monitor.
		if kind == notify.DeliveryReminder || kind == notify.DeliveryAcknowledged || payload["late"] == true {
			pgtest.MustExec(e.t, e.admin, fmt.Sprintf(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at) VALUES ('%s', '%s', '%s', now())`, inc, tenant, monitor))
		} else {
			pgtest.MustExec(e.t, e.admin, fmt.Sprintf(`INSERT INTO incidents (id, tenant_id, started_at, source, project_id, number, title)
				SELECT '%s', '%s', now(), 'manual', m.project_id, (SELECT coalesce(max(number), 0) + 1 FROM incidents WHERE project_id = m.project_id), 't'
				FROM monitors m WHERE m.id = '%s'`, inc, tenant, monitor))
		}
	}
	payload["monitorId"] = monitor
	raw, _ := json.Marshal(payload)
	if _, err := e.admin.Exec(e.ctx, `INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, incident_id, channel_id, payload)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, id, tenant, kind, monitor, incident, e.channels[tenant], raw); err != nil {
		e.t.Fatal(err)
	}
	return id
}

type row struct {
	status    string
	attempts  int
	lastError *string
	retryIn   time.Duration
}

func (e *env) row(id uuid.UUID) row {
	e.t.Helper()
	var r row
	if err := e.admin.QueryRow(e.ctx, `SELECT status, attempts, last_error, next_attempt_at - now() FROM notification_deliveries WHERE id = $1`, id).
		Scan(&r.status, &r.attempts, &r.lastError, &r.retryIn); err != nil {
		e.t.Fatal(err)
	}
	return r
}

func (e *env) makeDue() {
	pgtest.MustExec(e.t, e.admin, `UPDATE notification_deliveries SET next_attempt_at = now() WHERE status = 'pending'`)
}

// deliverer runs as proreta_worker. Its rate-limit waits are recorded in sleeps instead of slept.
func (e *env) deliverer(reg prometheus.Registerer, sleeps *[]time.Duration) *jobs.Deliverer {
	return e.delivererWithClock(reg, sleeps, nil)
}

func (e *env) delivererWithClock(reg prometheus.Registerer, sleeps *[]time.Duration, clk clock.Clock) *jobs.Deliverer {
	var mu sync.Mutex
	return jobs.NewDeliverer(jobs.DeliveryConfig{PublicURL: "https://proreta.example.com", Concurrency: 10}, jobs.DeliveryDeps{
		Pool:     e.Pool(e.t, e.WorkerURL, 4),
		Channels: notify.NewService(e.Pool(e.t, e.WorkerURL, 2), e.keys, nil, ""),
		Notifier: notify.NewSlackNotifier(e.slack),
		Metrics:  jobs.NewMetrics(reg),
		Log:      slog.New(slog.NewJSONHandler(e, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Clock:    clk,
		Sleep: func(_ context.Context, d time.Duration) error {
			if sleeps != nil {
				mu.Lock()
				*sleeps = append(*sleeps, d)
				mu.Unlock()
			}
			return nil
		},
	})
}

// metric returns the value of the series of name whose label values are exactly values (any order).
func metric(t *testing.T, reg *prometheus.Registry, name string, values ...string) float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
		for _, m := range f.GetMetric() {
			match := len(m.GetLabel()) == len(values)
			for _, l := range m.GetLabel() {
				match = match && slices.Contains(values, l.GetValue())
			}
			if !match {
				continue
			}
			switch {
			case m.GetCounter() != nil:
				return m.GetCounter().GetValue()
			case m.GetGauge() != nil:
				return m.GetGauge().GetValue()
			}
		}
	}
	return 0
}

func TestIntegrationDelivery(t *testing.T) {
	e := newEnv(t, "jobsdelivery")
	reg := prometheus.NewRegistry()
	var sleeps []time.Duration
	d := e.deliverer(reg, &sleeps)
	started := time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC)

	t.Run("success", func(t *testing.T) {
		m := e.monitor(tenantA, "Web")
		id := e.deliver(tenantA, m, notify.DeliveryOpened, map[string]any{"monitorName": "Web", "url": "https://web.example/", "reason": "timeout", "startedAt": started})
		if n := d.RunOnce(e.ctx); n != 1 {
			t.Fatalf("claimed %d", n)
		}
		if r := e.row(id); r.status != "sent" || r.attempts != 1 || r.lastError != nil {
			t.Fatalf("row = %+v", r)
		}
		p := e.slack.sent()
		if len(p) != 1 || p[0].path != "/services/TAAA/BAAA/secretAAAA" || !strings.HasPrefix(p[0].text, ":red_circle: *Web* is down\nhttps://web.example/") ||
			!strings.Contains(p[0].text, "<https://proreta.example.com/monitors/"+m.String()+"|Open in Proreta>") {
			t.Fatalf("posts = %+v", p)
		}
		if got := metric(t, reg, "proreta_jobs_deliveries_total", notify.TypeSlack, "sent"); got != 1 {
			t.Fatalf("sent metric = %v", got)
		}
	})

	t.Run("retry then success", func(t *testing.T) {
		// The deliverer's clock is an hour ahead of the database: the retry time is exactly
		// clock + backoff and far from the database's now, so neither check depends on how fast
		// the test runs (the earlier window of 0-3 s from the database clock was timing-sensitive).
		var dbNow time.Time
		if err := e.admin.QueryRow(e.ctx, `SELECT now()`).Scan(&dbNow); err != nil {
			t.Fatal(err)
		}
		clk := clock.NewFake(dbNow.Add(time.Hour))
		d := e.delivererWithClock(prometheus.NewRegistry(), nil, clk)
		m := e.monitor(tenantA, "Api")
		id := e.deliver(tenantA, m, notify.DeliveryResolved, map[string]any{"monitorName": "Api", "durationSeconds": 120})
		e.slack.queue(500)
		d.RunOnce(e.ctx)
		r := e.row(id)
		var retryAt time.Time
		if err := e.admin.QueryRow(e.ctx, `SELECT next_attempt_at FROM notification_deliveries WHERE id = $1`, id).Scan(&retryAt); err != nil {
			t.Fatal(err)
		}
		if r.status != "pending" || r.attempts != 1 || r.lastError == nil || *r.lastError != "http_status 500" || !retryAt.Equal(clk.Now().Add(jobs.Backoff(1))) {
			t.Fatalf("after 500: %+v, retry at %s, want %s", r, retryAt, clk.Now().Add(jobs.Backoff(1)))
		}
		if n := d.RunOnce(e.ctx); n != 0 {
			t.Fatalf("claimed %d before the retry time", n)
		}
		e.makeDue()
		d.RunOnce(e.ctx)
		if r := e.row(id); r.status != "sent" || r.attempts != 2 {
			t.Fatalf("after retry: %+v", r)
		}
	})

	t.Run("429 honours Retry-After", func(t *testing.T) {
		m := e.monitor(tenantA, "Rl")
		id := e.deliver(tenantA, m, notify.DeliveryResolved, map[string]any{"monitorName": "Rl", "durationSeconds": 5})
		e.slack.retryAfter = "45"
		e.slack.queue(429)
		d.RunOnce(e.ctx)
		r := e.row(id)
		if r.status != "pending" || r.retryIn < 40*time.Second || r.retryIn > 60*time.Second || r.attempts != 0 || *r.lastError != "rate_limited" {
			t.Fatalf("after 429: %+v", r)
		}
		// The channel waits, not only this message.
		other := e.deliver(tenantA, e.monitor(tenantA, "Rl2"), notify.DeliveryResolved, map[string]any{"monitorName": "Rl2", "durationSeconds": 5})
		if n := d.RunOnce(e.ctx); n != 0 {
			t.Fatalf("claimed %d from a channel that asked to wait", n)
		}
		e.makeDue()
		d.RunOnce(e.ctx)
		if a, b := e.row(id), e.row(other); a.status != "sent" || b.status != "sent" {
			t.Fatalf("after the wait: %+v, %+v", a, b)
		}
	})

	t.Run("a 429 sequence does not use up attempts but is bounded by age", func(t *testing.T) {
		m := e.monitor(tenantA, "Burst")
		id := e.deliver(tenantA, m, notify.DeliveryResolved, map[string]any{"monitorName": "Burst", "durationSeconds": 5})
		e.slack.retryAfter = "1"
		for i := 0; i < 2*jobs.MaxAttempts; i++ {
			e.slack.queue(429)
			e.makeDue()
			d.RunOnce(e.ctx)
			if r := e.row(id); r.status != "pending" || r.attempts != 0 || *r.lastError != "rate_limited" {
				t.Fatalf("after %d 429s: %+v", i+1, r)
			}
		}
		e.makeDue()
		d.RunOnce(e.ctx)
		if r := e.row(id); r.status != "sent" || r.attempts != 1 {
			t.Fatalf("after the burst: %+v", r)
		}

		old := e.deliver(tenantA, m, notify.DeliveryResolved, map[string]any{"monitorName": "Burst", "durationSeconds": 6})
		age := func(interval string) {
			pgtest.MustExec(t, e.admin, `UPDATE notification_deliveries SET created_at = now() - interval '`+interval+`' WHERE id = '`+old.String()+`'`)
		}
		age("23 hours")
		e.slack.queue(429)
		d.RunOnce(e.ctx)
		if r := e.row(old); r.status != "pending" || r.attempts != 0 {
			t.Fatalf("429 on a row of 23 hours: %+v", r)
		}
		age("25 hours")
		e.makeDue()
		e.slack.queue(429)
		d.RunOnce(e.ctx)
		if r := e.row(old); r.status != "failed" || r.attempts != 1 || *r.lastError != "rate_limited" {
			t.Fatalf("429 on a row older than a day: %+v", r)
		}
		// The channel waits also after the row ended.
		next := e.deliver(tenantA, e.monitor(tenantA, "Burst2"), notify.DeliveryResolved, map[string]any{"monitorName": "Burst2", "durationSeconds": 5})
		pgtest.MustExec(t, e.admin, `UPDATE notification_deliveries SET next_attempt_at = now() + interval '1 minute' WHERE id = '`+old.String()+`' AND next_attempt_at > now()`)
		if n := d.RunOnce(e.ctx); n != 0 || e.row(next).status != "pending" {
			t.Fatalf("claimed %d from a channel that asked to wait", n)
		}
		pgtest.MustExec(t, e.admin, `UPDATE notification_deliveries SET next_attempt_at = now() WHERE id = '`+old.String()+`'`)
		if d.RunOnce(e.ctx); e.row(next).status != "sent" {
			t.Fatalf("after the wait: %+v", e.row(next))
		}
		e.slack.retryAfter = ""
	})

	t.Run("five failures mark failed", func(t *testing.T) {
		m := e.monitor(tenantB, "Flaky")
		id := e.deliver(tenantB, m, notify.DeliveryResolved, map[string]any{"monitorName": "Flaky", "durationSeconds": 5})
		e.slack.queue(500, 502, 503, 500, 500)
		for i := 0; i < jobs.MaxAttempts; i++ {
			e.makeDue()
			d.RunOnce(e.ctx)
		}
		if r := e.row(id); r.status != "failed" || r.attempts != 5 {
			t.Fatalf("after five failures: %+v", r)
		}
		e.makeDue()
		if n := d.RunOnce(e.ctx); n != 0 {
			t.Fatal("a failed delivery was claimed again")
		}
	})

	t.Run("ordering per monitor", func(t *testing.T) {
		m := e.monitor(tenantB, "Ord")
		opened := e.deliver(tenantB, m, notify.DeliveryOpened, map[string]any{"monitorName": "Ord", "startedAt": started})
		resolved := e.deliver(tenantB, m, notify.DeliveryResolved, map[string]any{"monitorName": "Ord", "durationSeconds": 60})
		before := len(e.slack.sent())
		e.slack.queue(500)
		d.RunOnce(e.ctx)
		// opened failed and waits for its retry; resolved must not overtake it.
		e.makeDue()
		pgtest.MustExec(t, e.admin, `UPDATE notification_deliveries SET next_attempt_at = now() + interval '1 hour' WHERE id = '`+opened.String()+`'`)
		if n := d.RunOnce(e.ctx); n != 0 {
			t.Fatalf("resolved overtook opened (%d claimed)", n)
		}
		e.makeDue()
		d.RunOnce(e.ctx) // opened only: resolved was not eligible while opened was in flight
		d.RunOnce(e.ctx) // resolved
		p := e.slack.sent()[before:]
		if len(p) != 3 || !strings.Contains(p[0].text, "is down") || !strings.Contains(p[1].text, "is down") || !strings.Contains(p[2].text, "back up") {
			t.Fatalf("order = %+v", p)
		}
		if e.row(opened).status != "sent" || e.row(resolved).status != "sent" {
			t.Fatal("not both sent")
		}
	})

	t.Run("per-channel rate limit", func(t *testing.T) {
		sleeps = nil
		for i := range 3 {
			e.deliver(tenantA, e.monitor(tenantA, fmt.Sprintf("r%d", i)), notify.DeliveryResolved, map[string]any{"monitorName": "r", "durationSeconds": 1})
		}
		// A channel gives out two rows per claim; the limiter spaces the sends across claims.
		if n := d.RunOnce(e.ctx); n != 2 {
			t.Fatalf("claimed %d, want 2", n)
		}
		if n := d.RunOnce(e.ctx); n != 1 {
			t.Fatalf("second claim: %d, want 1", n)
		}
		slices.Sort(sleeps)
		if len(sleeps) < 2 || sleeps[len(sleeps)-1] < 1500*time.Millisecond {
			t.Fatalf("three messages to one channel waited %v; want about 1 s and 2 s", sleeps)
		}
	})

	t.Run("revoked webhook fails the delivery and the channel; later rows fail without sending", func(t *testing.T) {
		m1, m2 := e.monitor(tenantB, "G1"), e.monitor(tenantB, "G2")
		first := e.deliver(tenantB, m1, notify.DeliveryResolved, map[string]any{"monitorName": "G1", "durationSeconds": 1})
		e.slack.queue(404)
		d.RunOnce(e.ctx)
		if r := e.row(first); r.status != "failed" || r.attempts != 1 || *r.lastError != "webhook_not_found" {
			t.Fatalf("after 404: %+v", r)
		}
		var status string
		if err := e.admin.QueryRow(e.ctx, `SELECT status FROM notification_channels WHERE tenant_id = $1`, tenantB).Scan(&status); err != nil || status != "failed" {
			t.Fatalf("channel status %q %v", status, err)
		}
		before := len(e.slack.sent())
		second := e.deliver(tenantB, m2, notify.DeliveryResolved, map[string]any{"monitorName": "G2", "durationSeconds": 1})
		d.RunOnce(e.ctx)
		if r := e.row(second); r.status != "failed" || *r.lastError != "channel_failed" || len(e.slack.sent()) != before {
			t.Fatalf("delivery to a failed channel: %+v, posts %d -> %d", r, before, len(e.slack.sent()))
		}
		// Tenant A is unaffected.
		if err := e.admin.QueryRow(e.ctx, `SELECT status FROM notification_channels WHERE tenant_id = $1`, tenantA).Scan(&status); err != nil || status != "active" {
			t.Fatalf("tenant A channel %q", status)
		}
	})

	t.Run("outbox gauge and no secrets in logs", func(t *testing.T) {
		e.deliver(tenantA, e.monitor(tenantA, "P"), notify.DeliveryResolved, map[string]any{"monitorName": "P", "durationSeconds": 1})
		ctx, cancel := context.WithTimeout(e.ctx, 300*time.Millisecond)
		defer cancel()
		_ = d.Run(ctx) // refreshes the gauge at start, then delivers the row
		if got := metric(t, reg, "proreta_jobs_outbox_pending"); got != 1 {
			t.Fatalf("outbox_pending = %v", got)
		}
		e.logMu.Lock()
		logs := e.logs.String()
		e.logMu.Unlock()
		if !strings.Contains(logs, "webhook_not_found") || strings.Contains(logs, "secret") || strings.Contains(logs, "hooks.slack.com") || strings.Contains(logs, "127.0.0.1") {
			t.Fatalf("logs:\n%s", logs)
		}
	})
}

// The channel's mention goes in front of opened and reminder messages only, and a
// delivery to a deleted channel fails without sending.
func TestIntegrationDeliveryMentionReminderDeleted(t *testing.T) {
	e := newEnv(t, "jobsmention")
	d := e.deliverer(prometheus.NewRegistry(), nil)
	pgtest.MustExec(t, e.admin, `UPDATE notification_channels SET mention = '{@here,<@U0ABC>}' WHERE tenant_id = '`+tenantA+`'`)
	m := e.monitor(tenantA, "Web")
	opened := e.deliver(tenantA, m, notify.DeliveryOpened, map[string]any{"monitorName": "Web", "reason": "timeout"})
	d.RunOnce(e.ctx)
	reminder := e.deliver(tenantA, m, notify.DeliveryReminder, map[string]any{"monitorName": "Web", "durationSeconds": 1800})
	d.RunOnce(e.ctx)
	resolved := e.deliver(tenantA, m, notify.DeliveryResolved, map[string]any{"monitorName": "Web", "durationSeconds": 1900})
	d.RunOnce(e.ctx)
	for _, id := range []uuid.UUID{opened, reminder, resolved} {
		if r := e.row(id); r.status != "sent" {
			t.Fatalf("%s: %+v", id, r)
		}
	}
	p := e.slack.sent()
	if len(p) != 3 || !strings.HasPrefix(p[0].text, "<!here> <@U0ABC> :red_circle: *Web* is down\n") ||
		p[1].text != "<!here> <@U0ABC> :bell: *Web* is still down (30m)" || p[2].text != ":large_green_circle: *Web* is back up after 31m" {
		t.Fatalf("posts = %+v", p)
	}

	// A reminder whose incident resolved, or whose monitor was paused, after it was queued is not
	// sent.
	resolvedMon, pausedMon := e.monitor(tenantA, "Resolved"), e.monitor(tenantA, "Paused")
	late := e.deliver(tenantA, resolvedMon, notify.DeliveryReminder, map[string]any{"monitorName": "Resolved", "durationSeconds": 600})
	paused := e.deliver(tenantA, pausedMon, notify.DeliveryReminder, map[string]any{"monitorName": "Paused", "durationSeconds": 600})
	pgtest.MustExec(t, e.admin,
		`UPDATE incidents SET resolved_at = now(), resolve_reason = 'recovered' WHERE monitor_id = '`+resolvedMon.String()+`'`,
		`UPDATE monitors SET paused = true WHERE id = '`+pausedMon.String()+`'`)
	d.RunOnce(e.ctx)
	for _, id := range []uuid.UUID{late, paused} {
		if r := e.row(id); r.status != "failed" || r.lastError == nil || *r.lastError != "incident_resolved" {
			t.Fatalf("stale reminder %s: %+v", id, r)
		}
	}
	// Neither is one whose incident a person acknowledged meanwhile.
	ackMon := e.monitor(tenantA, "Taken")
	taken := e.deliver(tenantA, ackMon, notify.DeliveryReminder, map[string]any{"monitorName": "Taken", "durationSeconds": 600})
	pgtest.MustExec(t, e.admin, `UPDATE incidents SET acknowledged_at = now() WHERE monitor_id = '`+ackMon.String()+`'`)
	d.RunOnce(e.ctx)
	if r := e.row(taken); r.status != "failed" || r.lastError == nil || *r.lastError != "incident_acknowledged" {
		t.Fatalf("reminder of an acknowledged incident: %+v", r)
	}
	if len(e.slack.sent()) != 3 {
		t.Fatalf("stale reminders were sent: %d posts", len(e.slack.sent()))
	}

	pgtest.MustExec(t, e.admin, `UPDATE notification_channels SET deleted_at = now(), config_encrypted = NULL, status = 'failed' WHERE tenant_id = '`+tenantB+`'`)
	gone := e.deliver(tenantB, e.monitor(tenantB, "B"), notify.DeliveryResolved, map[string]any{"monitorName": "B", "durationSeconds": 1})
	d.RunOnce(e.ctx)
	if r := e.row(gone); r.status != "failed" || r.lastError == nil || *r.lastError != "channel_deleted" || len(e.slack.sent()) != 3 {
		t.Fatalf("delivery to a deleted channel: %+v, posts %d", r, len(e.slack.sent()))
	}
}

// The "down" of a replayed result is sent while its incident is open and dropped once the
// incident is over (its late "recovered" says it all); a live "down" is sent either way.
func TestIntegrationLateOpenedOfResolvedIncident(t *testing.T) {
	e := newEnv(t, "jobslate")
	reg := prometheus.NewRegistry()
	// A clock past the grace of late alerts; the grace itself is tested below.
	d := e.delivererWithClock(reg, nil, clock.NewFake(time.Now().Add(time.Hour)))
	over, open, live := e.monitor(tenantA, "Over"), e.monitor(tenantA, "Open"), e.monitor(tenantA, "Live")
	p := func(name string, late bool) map[string]any {
		return map[string]any{"monitorName": name, "reason": "timeout", "late": late}
	}
	lateOver := e.deliver(tenantA, over, notify.DeliveryOpened, p("Over", true))
	lateOpen := e.deliver(tenantA, open, notify.DeliveryOpened, p("Open", true))
	liveOver := e.deliver(tenantA, live, notify.DeliveryOpened, map[string]any{"monitorName": "Live", "reason": "timeout"})
	pgtest.MustExec(t, e.admin,
		`UPDATE incidents SET resolved_at = now(), resolve_reason = 'recovered' WHERE monitor_id = '`+over.String()+`'`,
		`UPDATE notification_deliveries SET incident_id = (SELECT id FROM incidents WHERE monitor_id = '`+over.String()+`') WHERE id = '`+liveOver.String()+`'`)
	for range 3 { // a claim hands out two rows per channel
		d.RunOnce(e.ctx)
	}
	if r := e.row(lateOver); r.status != "failed" || r.lastError == nil || *r.lastError != "late_incident_resolved" {
		t.Fatalf("late opened of a resolved incident: %+v", r)
	}
	for _, id := range []uuid.UUID{lateOpen, liveOver} {
		if r := e.row(id); r.status != "sent" {
			t.Fatalf("%s: %+v", id, r)
		}
	}
	posts := e.slack.sent()
	if len(posts) != 2 || !strings.Contains(posts[0].text, "*Open* is down (reported late)") || !strings.Contains(posts[1].text, "*Live* is down\n") {
		t.Fatalf("posts = %+v", posts)
	}
	for outcome, want := range map[string]float64{"sent": 1, "skipped_resolved": 1, "failed": 0} {
		if got := metric(t, reg, "proreta_specula_late_alerts_total", outcome); got != want {
			t.Errorf("late_alerts_total{%s} = %v, want %v", outcome, got, want)
		}
	}
}

// The "down" of a replayed result waits for the rest of the replay: a recovery that arrives
// within the grace turns it into a dropped, stale "down"; without one it is sent afterwards.
func TestIntegrationLateOpenedWaitsForRecovery(t *testing.T) {
	e := newEnv(t, "jobsgrace")
	reg := prometheus.NewRegistry()
	d := e.deliverer(reg, nil)
	a, b := e.monitor(tenantA, "A"), e.monitor(tenantA, "B")
	p := func(name string) map[string]any {
		return map[string]any{"monitorName": name, "reason": "timeout", "late": true}
	}
	recovers, stays := e.deliver(tenantA, a, notify.DeliveryOpened, p("A")), e.deliver(tenantA, b, notify.DeliveryOpened, p("B"))
	for range 2 {
		d.RunOnce(e.ctx)
	}
	for _, id := range []uuid.UUID{recovers, stays} {
		if r := e.row(id); r.status != "pending" || r.attempts != 0 || r.retryIn <= 0 || r.retryIn > 31*time.Second {
			t.Fatalf("a young late opened must wait without using an attempt: %+v", r)
		}
	}
	if n := len(e.slack.sent()); n != 0 {
		t.Fatalf("sent %d messages during the grace", n)
	}
	pgtest.MustExec(t, e.admin, `UPDATE incidents SET resolved_at = now(), resolve_reason = 'recovered' WHERE monitor_id = '`+a.String()+`'`,
		`UPDATE notification_deliveries SET created_at = now() - interval '1 minute', next_attempt_at = now()`)
	for range 3 {
		d.RunOnce(e.ctx)
	}
	if r := e.row(recovers); r.status != "failed" || r.lastError == nil || *r.lastError != "late_incident_resolved" {
		t.Fatalf("recovered during the grace: %+v", r)
	}
	if r := e.row(stays); r.status != "sent" {
		t.Fatalf("still down after the grace: %+v", r)
	}
	if posts := e.slack.sent(); len(posts) != 1 || !strings.Contains(posts[0].text, "*B* is down (reported late)") {
		t.Fatalf("posts = %+v", posts)
	}
}

// A delivery whose jobs process dies (lease expiry) every time ends as failed after
// jobs.MaxAttempts claims: claim_deliveries counts the requeue as an attempt, with the same
// maximum as the Go side. A finish with the claim token of an expired claim is rejected.
func TestIntegrationPoisonDeliveryFailsAfterMaxAttempts(t *testing.T) {
	e := newEnv(t, "jobspoison")
	id := e.deliver(tenantA, e.monitor(tenantA, "Poison"), notify.DeliveryResolved, map[string]any{"monitorName": "Poison", "durationSeconds": 1})
	worker := e.Conn(t, e.WorkerURL)
	claim := func() (string, bool) {
		var token string
		err := worker.QueryRow(e.ctx, `SELECT claim_token::text FROM claim_deliveries(10) WHERE id = $1`, id).Scan(&token)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false
		}
		if err != nil {
			t.Fatal(err)
		}
		return token, true
	}
	var tokens []string
	for i := range jobs.MaxAttempts {
		token, ok := claim()
		if !ok {
			t.Fatalf("claim %d: row not claimed", i+1)
		}
		tokens = append(tokens, token)
		pgtest.MustExec(t, e.admin, `UPDATE notification_deliveries SET lease_until = now() - interval '1 second' WHERE id = '`+id.String()+`'`)
	}
	if _, ok := claim(); ok {
		t.Fatal("poison row claimed after MaxAttempts expired leases")
	}
	if r := e.row(id); r.status != "failed" || r.attempts != jobs.MaxAttempts || r.lastError == nil || *r.lastError != "lease_expired" {
		t.Fatalf("poison row = %+v", r)
	}
	var recorded bool
	if err := worker.QueryRow(e.ctx, `SELECT finish_delivery($1, $2, 'sent', NULL, NULL)`, id, tokens[len(tokens)-1]).Scan(&recorded); err != nil || recorded {
		t.Fatalf("finish after requeue = %t (err %v), want false", recorded, err)
	}
}

// Two jobs processes claiming concurrently never deliver one row twice.
func TestIntegrationConcurrentDeliverersClaimOnce(t *testing.T) {
	e := newEnv(t, "jobsconcurrent")
	var ids []uuid.UUID
	for i := range 30 {
		tenant := tenantA
		if i%2 == 1 {
			tenant = tenantB
		}
		ids = append(ids, e.deliver(tenant, e.monitor(tenant, fmt.Sprintf("c%d", i)), notify.DeliveryResolved, map[string]any{"monitorName": "c", "durationSeconds": 1}))
	}
	d1, d2 := e.deliverer(prometheus.NewRegistry(), nil), e.deliverer(prometheus.NewRegistry(), nil)
	var claimed atomic.Int64
	var wg sync.WaitGroup
	for _, d := range []*jobs.Deliverer{d1, d2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// A channel is claimed two rows at a time and not while it has one in progress, so
			// a claimer that meets the other's channel gets nothing and asks again.
			for range 100 {
				claimed.Add(int64(d.RunOnce(e.ctx)))
				if claimed.Load() >= 30 {
					return
				}
				time.Sleep(5 * time.Millisecond)
			}
		}()
	}
	wg.Wait()
	if claimed.Load() != 30 || len(e.slack.sent()) != 30 {
		t.Fatalf("claimed %d, posted %d; want 30 each", claimed.Load(), len(e.slack.sent()))
	}
	for _, id := range ids {
		if r := e.row(id); r.status != "sent" || r.attempts != 1 {
			t.Fatalf("%s: %+v", id, r)
		}
	}
}

// One busy channel does not crowd out the others: its rows are handed out two at a time, the
// row of another tenant behind them is in the first claim, and the channel is skipped while one
// of its rows is in progress.
func TestIntegrationClaimDeliveriesFairAcrossChannels(t *testing.T) {
	e := newEnv(t, "jobsfair")
	for i := range 20 {
		e.deliver(tenantA, e.monitor(tenantA, fmt.Sprintf("hot%d", i)), notify.DeliveryResolved, map[string]any{"monitorName": "h", "durationSeconds": 1})
	}
	other := e.deliver(tenantB, e.monitor(tenantB, "other"), notify.DeliveryResolved, map[string]any{"monitorName": "o", "durationSeconds": 1})
	claim := func() map[uuid.UUID]bool {
		t.Helper()
		rows, err := e.admin.Query(e.ctx, `SELECT id FROM claim_deliveries(100)`)
		if err != nil {
			t.Fatal(err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			t.Fatal(err)
		}
		got := map[uuid.UUID]bool{}
		for _, id := range ids {
			got[id] = true
		}
		return got
	}
	got := claim()
	if len(got) != 3 || !got[other] {
		t.Fatalf("first claim = %d rows, other tenant's claimed = %v; want 2 of the hot channel plus the other row", len(got), got[other])
	}
	if again := claim(); len(again) != 0 {
		t.Fatalf("second claim = %d rows while both channels have rows in progress, want 0", len(again))
	}
}

func TestIntegrationHousekeeping(t *testing.T) {
	e := newEnv(t, "jobshousekeeping")
	reg := prometheus.NewRegistry()
	m := jobs.NewMetrics(reg)
	log := slog.New(slog.NewJSONHandler(e, nil))
	// Tasks run concurrently and the outside-transaction ones need a second connection each.
	pool := e.Pool(t, e.WorkerURL, 8)
	sched := scheduler.New()
	tasks := jobs.DefaultTasks(m, log, monitors.NewService(pool, sched, incidents.NewService(sched)))
	h := jobs.NewHousekeeper(pool, tasks, m, log, nil)
	task := func(name string) jobs.Task {
		for _, t := range tasks {
			if t.Name == name {
				return t
			}
		}
		t.Fatalf("no task %s", name)
		return jobs.Task{}
	}
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := e.admin.QueryRow(e.ctx, q, args...).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}

	t.Run("advisory lock: a second replica skips the task", func(t *testing.T) {
		pgtest.MustExec(t, e.admin,
			`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+tenantA+`', '`+userID+`', 'owner')`,
			`INSERT INTO sessions (id, user_id, tenant_id, token_hash, csrf_token, expires_at) VALUES
				(gen_random_uuid(), '`+userID+`', '`+tenantA+`', sha256('live'), 'c', now() + interval '1 hour'),
				(gen_random_uuid(), '`+userID+`', '`+tenantA+`', sha256('dead'), 'c', now() - interval '1 second')`)
		purge := task("purge_expired_sessions")
		holder := e.Conn(t, e.WorkerURL)
		if _, err := holder.Exec(e.ctx, `SELECT pg_advisory_lock($1)`, purge.LockKey); err != nil {
			t.Fatal(err)
		}
		if got := h.RunTask(e.ctx, purge); got != "skipped" {
			t.Fatalf("with the lock held elsewhere: %s", got)
		}
		if n := count(`SELECT count(*) FROM sessions`); n != 2 {
			t.Fatalf("skipped run purged sessions: %d left", n)
		}
		if _, err := holder.Exec(e.ctx, `SELECT pg_advisory_unlock($1)`, purge.LockKey); err != nil {
			t.Fatal(err)
		}
		if got := h.RunTask(e.ctx, purge); got != "ok" {
			t.Fatalf("after unlock: %s", got)
		}
		if n := count(`SELECT count(*) FROM sessions WHERE token_hash = sha256('live')`); n != 1 || count(`SELECT count(*) FROM sessions`) != 1 {
			t.Fatal("purge did not delete exactly the expired session")
		}
		if got := metric(t, reg, "proreta_jobs_housekeeping_runs_total", "purge_expired_sessions", "skipped"); got != 1 {
			t.Fatalf("skipped metric = %v", got)
		}
	})

	t.Run("a long task holds its lock outside a transaction", func(t *testing.T) {
		const key = 424242
		var state string
		long := jobs.Task{Name: "long_task", Every: time.Hour, LockKey: key,
			RunOutsideTx: func(ctx context.Context, _ *db.Pool, _ time.Time) (int, error) {
				// The worker role kills sessions that sit idle in a transaction after 30 s.
				err := e.admin.QueryRow(ctx, `SELECT a.state FROM pg_locks l JOIN pg_stat_activity a USING (pid)
					WHERE l.locktype = 'advisory' AND l.objid = $1 AND l.granted`, int32(key)).Scan(&state)
				return 0, err
			}}
		if got := h.RunTask(e.ctx, long); got != "ok" {
			t.Fatalf("run: %s (lock holder state %q)", got, state)
		}
		if state != "idle" {
			t.Fatalf("the lock is held by a session that is %q, which the server may kill", state)
		}
		var held int
		if err := e.admin.QueryRow(e.ctx, `SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND objid = $1`, int32(key)).Scan(&held); err != nil || held != 0 {
			t.Fatalf("lock left behind: %d %v", held, err)
		}
	})

	t.Run("purge_expired_sessions deletes a backlog in batches and keeps live sessions", func(t *testing.T) {
		pgtest.MustExec(t, e.admin,
			`INSERT INTO sessions (id, user_id, tenant_id, token_hash, csrf_token, expires_at)
				SELECT gen_random_uuid(), '`+userID+`', '`+tenantA+`', sha256(convert_to('old' || i, 'UTF8')), 'c', now() - interval '1 minute'
				FROM generate_series(1, 2500) AS i`,
			`INSERT INTO sessions (id, user_id, tenant_id, token_hash, csrf_token, expires_at)
				SELECT gen_random_uuid(), '`+userID+`', '`+tenantA+`', sha256(convert_to('new' || i, 'UTF8')), 'c', now() + interval '1 hour'
				FROM generate_series(1, 50) AS i`)
		liveBefore := count(`SELECT count(*) FROM sessions WHERE expires_at > now()`)
		var one int
		if err := e.Conn(t, e.WorkerURL).QueryRow(e.ctx, `SELECT purge_expired_sessions()`).Scan(&one); err != nil || one != jobs.PurgeBatch {
			t.Fatalf("one call deleted %d (err %v), want %d", one, err, jobs.PurgeBatch)
		}
		if got := h.RunTask(e.ctx, task("purge_expired_sessions")); got != "ok" {
			t.Fatalf("run: %s", got)
		}
		if n := count(`SELECT count(*) FROM sessions WHERE expires_at < now()`); n != 0 {
			t.Fatalf("%d expired sessions left", n)
		}
		if n := count(`SELECT count(*) FROM sessions WHERE expires_at > now()`); n != liveBefore {
			t.Fatalf("live sessions: %d, want %d", n, liveBefore)
		}
	})

	t.Run("enqueue_incident_reminders queues due reminders once, only after an opened", func(t *testing.T) {
		mon := e.monitor(tenantA, "Down")
		ch := e.channels[tenantA]
		pgtest.MustExec(t, e.admin,
			`UPDATE notification_channels SET reminder_minutes = 5 WHERE tenant_id = '`+tenantA+`'`,
			`INSERT INTO incidents (id, tenant_id, monitor_id, started_at) VALUES (gen_random_uuid(), '`+tenantA+`', '`+mon.String()+`', now() - interval '6 minutes')`)
		// A channel that was never sent the down message gets no reminder.
		for range 2 {
			if got := h.RunTask(e.ctx, task("enqueue_incident_reminders")); got != "ok" {
				t.Fatal(got)
			}
		}
		if n := count(`SELECT count(*) FROM notification_deliveries WHERE kind = 'reminder' AND monitor_id = $1 AND channel_id = $2`, mon, ch); n != 0 {
			t.Fatalf("reminders without an opened = %d, want 0", n)
		}
		pgtest.MustExec(t, e.admin,
			`INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, incident_id, channel_id, payload, status, sent_at, created_at)
			 SELECT gen_random_uuid(), tenant_id, 'opened', monitor_id, id, '`+ch.String()+`', '{}', 'sent', now(), started_at
			 FROM incidents WHERE monitor_id = '`+mon.String()+`'`)
		for range 2 {
			if got := h.RunTask(e.ctx, task("enqueue_incident_reminders")); got != "ok" {
				t.Fatal(got)
			}
		}
		if n := count(`SELECT count(*) FROM notification_deliveries WHERE kind = 'reminder' AND monitor_id = $1 AND channel_id = $2`, mon, ch); n != 1 {
			t.Fatalf("reminders = %d, want 1", n)
		}
	})

	t.Run("ensure_partitions recreates a missing future partition", func(t *testing.T) {
		var next string
		if err := e.admin.QueryRow(e.ctx, `SELECT 'check_results_p' || to_char(date_trunc('month', now() AT TIME ZONE 'UTC') + interval '2 months', 'YYYYMM')`).Scan(&next); err != nil {
			t.Fatal(err)
		}
		pgtest.MustExec(t, e.admin, `DROP TABLE `+pgx.Identifier{next}.Sanitize())
		if got := h.RunTask(e.ctx, task("ensure_partitions")); got != "ok" {
			t.Fatal(got)
		}
		if count(`SELECT count(*) FROM pg_class WHERE relname = $1`, next) != 1 {
			t.Fatalf("%s not recreated", next)
		}
	})

	t.Run("compute_rollups catches up the closed hours since the earliest raw hour", func(t *testing.T) {
		mon := e.monitor(tenantA, "R")
		pgtest.MustExec(t, e.admin,
			`INSERT INTO monitor_locations (tenant_id, monitor_id, location_id) VALUES ('`+tenantA+`', '`+mon.String()+`', '`+defaultLocation+`')`,
			`INSERT INTO check_results (tenant_id, monitor_id, location_id, checked_at, ok, latency_ms, error_kind) VALUES
				('`+tenantA+`', '`+mon.String()+`', '`+defaultLocation+`', date_trunc('hour', now(), 'UTC') - interval '90 minutes', true, 40, NULL),
				('`+tenantA+`', '`+mon.String()+`', '`+defaultLocation+`', date_trunc('hour', now(), 'UTC') - interval '80 minutes', false, NULL, 'timeout'),
				('`+tenantA+`', '`+mon.String()+`', '`+defaultLocation+`', date_trunc('hour', now(), 'UTC') - interval '5 hours', true, 40, NULL),
				('`+tenantA+`', '`+mon.String()+`', '`+defaultLocation+`', date_trunc('hour', now(), 'UTC') + interval '1 second', true, 40, NULL)`)
		for range 2 { // idempotent
			if got := h.RunTask(e.ctx, task("compute_rollups")); got != "ok" {
				t.Fatal(got)
			}
		}
		// No watermark yet: the first run starts at the earliest raw hour (5 hours ago), beyond
		// the 3-hour lookback, and never rolls up the open hour.
		rows, _ := e.admin.Query(e.ctx, `SELECT (date_trunc('hour', now(), 'UTC') - hour)::text || ':' || total || '/' || ok_count
			FROM result_rollups_hourly WHERE monitor_id = $1 ORDER BY hour`, mon)
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"05:00:00:1/1", "02:00:00:2/1"}; !slices.Equal(got, want) {
			t.Fatalf("rollups (age:total/ok) = %v, want %v", got, want)
		}
		if count(`SELECT count(*) FROM rollup_state WHERE watermark = date_trunc('hour', now(), 'UTC')`) != 1 {
			t.Fatal("watermark is not the start of the current hour")
		}
	})

	t.Run("compute_rollups lifts the role's statement timeout for its own transaction", func(t *testing.T) {
		var got string
		err := db.WithTx(e.ctx, pool, func(tx pgx.Tx) error {
			if _, err := task("compute_rollups").Run(e.ctx, tx, time.Now()); err != nil {
				return err
			}
			return tx.QueryRow(e.ctx, `SHOW statement_timeout`).Scan(&got)
		})
		if err != nil || got != "5min" {
			t.Fatalf("statement_timeout after the task = %q, %v; want 5min (the worker role has 30s)", got, err)
		}
	})

	t.Run("retention keeps and counts a partition with unrolled data, drops it once rolled up", func(t *testing.T) {
		mon := e.monitor(tenantA, "Old")
		withRollup, unrolled := "check_results_p202402", "check_results_p202403"
		for i, name := range []string{withRollup, unrolled} {
			lo := time.Date(2024, time.Month(2+i), 1, 0, 0, 0, 0, time.UTC)
			pgtest.MustExec(t, e.admin,
				fmt.Sprintf(`CREATE TABLE %s PARTITION OF check_results FOR VALUES FROM ('%s') TO ('%s')`, name, lo.Format(time.RFC3339), lo.AddDate(0, 1, 0).Format(time.RFC3339)),
				`ALTER TABLE `+name+` OWNER TO proreta_owner`,
				fmt.Sprintf(`INSERT INTO check_results (tenant_id, monitor_id, location_id, checked_at, ok, latency_ms) VALUES ('%s', '%s', '%s', '%s', true, 10)`,
					tenantA, mon, defaultLocation, lo.Add(3*time.Hour).Format(time.RFC3339)))
		}
		// The first month was rolled up (a backfill with the explicit range; the catch-up never
		// looks back more than 7 days); the second was not.
		worker := e.Conn(t, e.WorkerURL)
		if _, err := worker.Exec(e.ctx, `SELECT compute_rollups('2024-02-01T00:00:00Z', '2024-03-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		before := metric(t, reg, "proreta_jobs_partitions_kept_total", "rollups_incomplete")
		if got := h.RunTask(e.ctx, task("drop_expired_partitions")); got != "ok" {
			t.Fatal(got)
		}
		if count(`SELECT count(*) FROM pg_class WHERE relname = $1`, withRollup) != 0 {
			t.Fatal("rolled-up expired partition kept")
		}
		if count(`SELECT count(*) FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid WHERE c.relname = $1`, unrolled) != 1 {
			t.Fatal("partition with unrolled data was detached or dropped")
		}
		if got := metric(t, reg, "proreta_jobs_partitions_kept_total", "rollups_incomplete"); got != before+1 {
			t.Fatalf("kept metric = %v, want %v", got, before+1)
		}
		e.logMu.Lock()
		logs := e.logs.String()
		e.logMu.Unlock()
		if !strings.Contains(logs, `"msg":"retention kept an expired partition","partition":"`+unrolled+`","reason":"rollups_incomplete"`) {
			t.Fatalf("kept partition not logged:\n%s", logs)
		}

		// Once its hours are rolled up, the next run drops it and counts nothing more.
		if _, err := worker.Exec(e.ctx, `SELECT compute_rollups('2024-03-01T00:00:00Z', '2024-04-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		if got := h.RunTask(e.ctx, task("drop_expired_partitions")); got != "ok" {
			t.Fatal(got)
		}
		if count(`SELECT count(*) FROM pg_class WHERE relname = $1`, unrolled) != 0 {
			t.Fatal("partition kept after its rollups were completed")
		}
		if got := metric(t, reg, "proreta_jobs_partitions_kept_total", "rollups_incomplete"); got != before+1 {
			t.Fatalf("kept metric after the drop = %v, want %v", got, before+1)
		}
	})

	t.Run("drop_expired_partitions drops an old empty partition", func(t *testing.T) {
		old := "check_results_p202401"
		pgtest.MustExec(t, e.admin,
			`CREATE TABLE `+old+` PARTITION OF check_results FOR VALUES FROM ('2024-01-01T00:00:00Z') TO ('2024-02-01T00:00:00Z')`,
			`ALTER TABLE `+old+` OWNER TO proreta_owner`)
		if got := h.RunTask(e.ctx, task("drop_expired_partitions")); got != "ok" {
			t.Fatal(got)
		}
		if count(`SELECT count(*) FROM pg_class WHERE relname = $1`, old) != 0 {
			t.Fatal("expired partition kept")
		}
		if got := metric(t, reg, "proreta_jobs_housekeeping_last_success_timestamp_seconds", "drop_expired_partitions"); got < float64(time.Now().Add(-time.Minute).Unix()) {
			t.Fatalf("last success = %v", got)
		}
	})

	t.Run("Run executes every task at start and stops on cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(e.ctx)
		done := make(chan error, 1)
		go func() { done <- h.Run(ctx) }()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if metric(t, reg, "proreta_jobs_housekeeping_runs_total", "ensure_partitions", "ok") >= 2 &&
				metric(t, reg, "proreta_jobs_housekeeping_runs_total", "purge_expired_sessions", "ok") >= 2 {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"ensure_partitions", "compute_rollups", "drop_expired_partitions", "purge_expired_sessions"} {
			if metric(t, reg, "proreta_jobs_housekeeping_runs_total", name, "ok") < 2 {
				t.Errorf("%s did not run at start", name)
			}
		}
	})
}

type blockingNotifier struct {
	started chan struct{}
	release chan struct{}
}

func (b *blockingNotifier) Send(ctx context.Context, _, _ string) error {
	b.started <- struct{}{}
	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return &notify.SendError{Kind: notify.KindTimeout}
	}
}

// Shutdown stops claiming but lets a send in flight finish and be recorded; a send that outlives
// the drain timeout is abandoned without recording a failure (its lease expires).
func TestIntegrationGracefulShutdown(t *testing.T) {
	e := newEnv(t, "jobsshutdown")
	run := func(drain time.Duration, n *blockingNotifier) (uuid.UUID, func() error, context.CancelFunc) {
		id := e.deliver(tenantA, e.monitor(tenantA, "S"), notify.DeliveryResolved, map[string]any{"monitorName": "S", "durationSeconds": 1})
		d := jobs.NewDeliverer(jobs.DeliveryConfig{PublicURL: "https://proreta.example.com", DrainTimeout: drain, PollInterval: 20 * time.Millisecond}, jobs.DeliveryDeps{
			Pool: e.Pool(t, e.WorkerURL, 4), Channels: notify.NewService(e.Pool(t, e.WorkerURL, 2), e.keys, nil, ""),
			Notifier: n, Metrics: jobs.NewMetrics(prometheus.NewRegistry()), Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		})
		ctx, cancel := context.WithCancel(e.ctx)
		done := make(chan error, 1)
		go func() { done <- d.Run(ctx) }()
		return id, func() error { return <-done }, cancel
	}

	n := &blockingNotifier{started: make(chan struct{}, 1), release: make(chan struct{})}
	id, wait, cancel := run(5*time.Second, n)
	<-n.started
	cancel()
	time.Sleep(100 * time.Millisecond)
	close(n.release)
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	if r := e.row(id); r.status != "sent" {
		t.Fatalf("in-flight send not recorded at shutdown: %+v", r)
	}

	n = &blockingNotifier{started: make(chan struct{}, 1), release: make(chan struct{})}
	id, wait, cancel = run(100*time.Millisecond, n)
	<-n.started
	cancel()
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	if r := e.row(id); r.status != "in_progress" || r.attempts != 0 {
		t.Fatalf("abandoned send was recorded: %+v", r)
	}
}

// TestIntegrationDeliveryRouteChanged checks that a delivery queued for a channel that no longer
// serves the monitor (the monitor or the channel moved to another project afterwards) is failed
// with route_changed instead of sent; an organization-wide channel serves every project.
func TestIntegrationDeliveryRouteChanged(t *testing.T) {
	e := newEnv(t, "jobsroute")
	d := e.deliverer(prometheus.NewRegistry(), nil)
	other := uuid.New()
	pgtest.MustExec(t, e.admin, `INSERT INTO projects (id, tenant_id, name, slug) VALUES ('`+other.String()+`', '`+tenantA+`', 'Other', 'other')`)
	moved := e.monitor(tenantA, "Moved")
	queued := e.deliver(tenantA, moved, notify.DeliveryOpened, map[string]any{"monitorName": "Moved", "reason": "timeout"})
	pgtest.MustExec(t, e.admin, `UPDATE monitors SET project_id = '`+other.String()+`' WHERE id = '`+moved.String()+`'`)
	d.RunOnce(e.ctx)
	if r := e.row(queued); r.status != "failed" || r.lastError == nil || *r.lastError != "route_changed" || len(e.slack.sent()) != 0 {
		t.Fatalf("delivery after the monitor moved: %+v, posts %d", r, len(e.slack.sent()))
	}

	// The same channel made organization-wide serves the moved monitor again.
	again := e.deliver(tenantA, moved, notify.DeliveryOpened, map[string]any{"monitorName": "Moved", "reason": "timeout"})
	pgtest.MustExec(t, e.admin, `UPDATE notification_channels SET project_id = NULL WHERE id = '`+e.channels[tenantA].String()+`'`)
	d.RunOnce(e.ctx)
	if r := e.row(again); r.status != "sent" || len(e.slack.sent()) != 1 {
		t.Fatalf("delivery to an organization-wide channel: %+v, posts %d", r, len(e.slack.sent()))
	}

	// A channel moved away from the monitor's project after queueing: an opened is failed, a
	// resolved is still sent (it was queued because the channel got the opened).
	stay := e.monitor(tenantA, "Stay")
	late := e.deliver(tenantA, stay, notify.DeliveryOpened, map[string]any{"monitorName": "Stay", "reason": "timeout"})
	recovered := e.deliver(tenantA, stay, notify.DeliveryResolved, map[string]any{"monitorName": "Stay", "durationSeconds": 60})
	pgtest.MustExec(t, e.admin, `UPDATE notification_channels SET project_id = '`+other.String()+`' WHERE id = '`+e.channels[tenantA].String()+`'`)
	d.RunOnce(e.ctx)
	d.RunOnce(e.ctx) // the resolved waits for the older row of its monitor
	if r := e.row(late); r.status != "failed" || r.lastError == nil || *r.lastError != "route_changed" {
		t.Fatalf("opened after the channel moved: %+v", r)
	}
	if r := e.row(recovered); r.status != "sent" || len(e.slack.sent()) != 2 {
		t.Fatalf("resolved after the channel moved: %+v, posts %d", r, len(e.slack.sent()))
	}
}

// The retention tasks read the effective retention at every run: the defaults (30 days, 13
// months) until the platform admin chooses a value, which moves the cut. Only finished
// deliveries go, and a purge larger than one batch is finished by one run.
func TestIntegrationRetentionTasks(t *testing.T) {
	e := newEnv(t, "jobsretention")
	pool := e.Pool(t, e.WorkerURL, 2)
	reg := prometheus.NewRegistry()
	m := jobs.NewMetrics(reg)
	tasks := jobs.DefaultTasks(m, slog.New(slog.DiscardHandler), nil)
	task := func(name string) jobs.Task {
		for _, tk := range tasks {
			if tk.Name == name {
				return tk
			}
		}
		t.Fatalf("no %s task", name)
		return jobs.Task{}
	}
	h := jobs.NewHousekeeper(pool, tasks, m, slog.New(slog.DiscardHandler), nil)
	run := func(name string) {
		t.Helper()
		if got := h.RunTask(e.ctx, task(name)); got != "ok" {
			t.Fatalf("%s = %s", name, got)
		}
	}
	count := func(q string) (n int) {
		t.Helper()
		if err := e.admin.QueryRow(e.ctx, q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	mon := e.monitor(tenantA, "m")
	row := func(status, age string, n int) {
		t.Helper()
		sentAt, lease, token := "NULL", "NULL", "NULL"
		switch status {
		case "sent":
			sentAt = "now()"
		case "in_progress":
			lease, token = "now() + interval '1 hour'", "gen_random_uuid()"
		}
		pgtest.MustExec(t, e.admin, fmt.Sprintf(`INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, channel_id, payload, status, created_at, sent_at, lease_until, claim_token)
			SELECT gen_random_uuid(), '%s', 'tls_expiring', '%s', '%s', '{}', '%s', now() - interval '%s', %s, %s, %s FROM generate_series(1, %d)`,
			tenantA, mon, e.channels[tenantA], status, age, sentAt, lease, token, n))
	}
	row("sent", "40 days", 2500)
	row("failed", "31 days", 3)
	row("pending", "60 days", 2)
	row("in_progress", "60 days", 2)
	row("sent", "20 days", 4)
	run("purge_notification_deliveries")
	if got := count(`SELECT count(*) FROM notification_deliveries`); got != 8 {
		t.Fatalf("rows after the default purge = %d, want 8 (4 sent 20 days ago, 4 unfinished)", got)
	}
	// The admin shortens the retention to 7 days: the 20 day old rows go, the unfinished stay.
	pgtest.MustExec(t, e.admin, `UPDATE platform_settings SET delivery_retention_days = 7`)
	run("purge_notification_deliveries")
	if got := count(`SELECT count(*) FROM notification_deliveries WHERE status IN ('pending', 'in_progress')`); got != 4 {
		t.Fatalf("unfinished rows = %d, want 4", got)
	}
	if got := count(`SELECT count(*) FROM notification_deliveries`); got != 4 {
		t.Fatalf("rows after the 7 day purge = %d, want 4", got)
	}

	rollup := func(age string) {
		pgtest.MustExec(t, e.admin, `INSERT INTO result_rollups_hourly (tenant_id, monitor_id, location_id, hour, total, ok_count, latency_sum_ms, latency_histogram)
			VALUES ('`+tenantA+`', '`+mon.String()+`', gen_random_uuid(), date_trunc('hour', now() - interval '`+age+`', 'UTC'), 1, 1, 10, '{0,0,0,0,0,0,0,0,0,0,0}')`)
	}
	rollup("14 months")
	rollup("12 months")
	rollup("5 months")
	run("purge_result_rollups")
	if got := count(`SELECT count(*) FROM result_rollups_hourly`); got != 2 {
		t.Fatalf("rollups after the default purge = %d, want 2 (13 months)", got)
	}
	pgtest.MustExec(t, e.admin, `UPDATE platform_settings SET rollup_retention_months = 4`)
	run("purge_result_rollups")
	if got := count(`SELECT count(*) FROM result_rollups_hourly`); got != 0 {
		t.Fatalf("rollups after the 4 month purge = %d, want 0", got)
	}
}

// A task that never finishes delays neither another task nor its own lock.
func TestIntegrationHousekeeperTasksAreIndependent(t *testing.T) {
	e := newEnv(t, "jobshkparallel")
	m := jobs.NewMetrics(prometheus.NewRegistry())
	pool := e.Pool(t, e.WorkerURL, 4)
	release := make(chan struct{})
	var fast atomic.Int32
	tasks := []jobs.Task{
		{Name: "blocked", Every: time.Hour, LockKey: 1, Run: func(ctx context.Context, _ pgx.Tx, _ time.Time) (int, error) {
			select {
			case <-release:
			case <-ctx.Done():
			}
			return 0, nil
		}},
		{Name: "fast", Every: 20 * time.Millisecond, LockKey: 2, Run: func(context.Context, pgx.Tx, time.Time) (int, error) {
			fast.Add(1)
			return 0, nil
		}},
	}
	h := jobs.NewHousekeeper(pool, tasks, m, slog.New(slog.DiscardHandler), nil)
	h.Poll = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(e.ctx)
	done := make(chan struct{})
	go func() { _ = h.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for fast.Load() < 5 {
		if time.Now().After(deadline) {
			t.Fatalf("fast task ran %d times while another task was blocked", fast.Load())
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	cancel()
	<-done
}
