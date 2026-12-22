package jobs_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/jobs"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const telegramToken = "123456:TESTsecretTESTsecret"

type telegramAnswer struct {
	status int
	body   string
}

// fakeTelegram answers like the Bot API: the queued answers, then success.
type fakeTelegram struct {
	mu      sync.Mutex
	answers []telegramAnswer
	paths   []string
	texts   []string
	srv     *httptest.Server
}

func newFakeTelegram(t *testing.T) *fakeTelegram {
	f := &fakeTelegram{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.paths, f.texts = append(f.paths, r.URL.Path), append(f.texts, body.Text)
		a := telegramAnswer{http.StatusOK, `{"ok":true,"result":{}}`}
		if len(f.answers) > 0 {
			a, f.answers = f.answers[0], f.answers[1:]
		}
		w.WriteHeader(a.status)
		_, _ = io.WriteString(w, a.body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeTelegram) Do(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(f.srv.URL)
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host, out.Host = u.Scheme, u.Host, ""
	return f.srv.Client().Do(out)
}

func TestIntegrationTelegramDelivery(t *testing.T) {
	e := newEnv(t, "jobstelegram")
	tg := newFakeTelegram(t)
	reg := prometheus.NewRegistry()
	d := jobs.NewDeliverer(jobs.DeliveryConfig{PublicURL: "https://proreta.example.com", Concurrency: 10}, jobs.DeliveryDeps{
		Pool:     e.Pool(t, e.WorkerURL, 4),
		Channels: notify.NewService(e.Pool(t, e.WorkerURL, 2), e.keys, nil, ""),
		Notifier: notify.NewSlackNotifier(e.slack),
		Telegram: notify.NewTelegramNotifier(tg),
		Metrics:  jobs.NewMetrics(reg),
		Log:      slog.New(slog.NewJSONHandler(e, &slog.HandlerOptions{Level: slog.LevelDebug})),
		Clock:    clock.System{},
		Sleep:    func(context.Context, time.Duration) error { return nil },
	})
	pgtest.MustExec(t, e.admin, `UPDATE tenants SET limits = '{"max_channels": 10}' WHERE id = '`+tenantA+`'`)
	owner := notify.Actor{TenantID: uuid.MustParse(tenantA), UserID: uuid.MustParse(userID), Access: authz.Actor{Role: authz.Owner}}
	token, chat := telegramToken, "-1001234567890"
	svc := notify.NewService(e.Pool(t, e.APIURL, 2), e.keys, nil, "")
	ch, err := svc.Create(e.ctx, owner, notify.CreateInput{Type: notify.TypeTelegram, Name: "tg", BotToken: &token, ChatID: &chat})
	if err != nil {
		t.Fatal(err)
	}
	e.channels[tenantA] = ch.ID
	m := e.monitor(tenantA, "API")
	send := func(answers ...telegramAnswer) uuid.UUID {
		t.Helper()
		tg.mu.Lock()
		tg.answers = answers
		tg.mu.Unlock()
		id := e.deliver(tenantA, m, notify.DeliveryResolved, map[string]any{"monitorName": "A <b>", "durationSeconds": 60})
		if n := d.RunOnce(e.ctx); n != 1 {
			t.Fatalf("claimed %d", n)
		}
		return id
	}
	want := func(id uuid.UUID, status, lastError, channel string) {
		t.Helper()
		r := e.row(id)
		got := ""
		if r.lastError != nil {
			got = *r.lastError
		}
		c, err := svc.Get(e.ctx, owner.TenantID, authz.Scope{All: true}, ch.ID)
		if err != nil || r.status != status || got != lastError || c.Status != channel {
			t.Fatalf("delivery %s %q, channel %s, %v; want %s %q, %s", r.status, got, c.Status, err, status, lastError, channel)
		}
	}

	id := send()
	want(id, "sent", "", "active")
	if len(tg.paths) != 1 || tg.paths[0] != "/bot"+telegramToken+"/sendMessage" || tg.texts[0] != "🟢 <b>A &lt;b&gt;</b> is back up after 1m" {
		t.Fatalf("calls = %v %v", tg.paths, tg.texts)
	}
	if len(e.slack.sent()) != 0 {
		t.Fatal("a Slack message was sent for a Telegram channel")
	}
	if v := metric(t, reg, "proreta_jobs_deliveries_total", notify.TypeTelegram, "sent"); v != 1 {
		t.Fatalf("sent metric = %v", v)
	}

	// 429: retry_after of the body decides, and no attempt is used up.
	before := time.Now()
	id = send(telegramAnswer{429, `{"ok":false,"error_code":429,"parameters":{"retry_after":120}}`})
	want(id, "pending", "rate_limited", "active")
	var next time.Time
	var attempts int
	if err := e.admin.QueryRow(e.ctx, `SELECT next_attempt_at, attempts FROM notification_deliveries WHERE id = $1`, id).Scan(&next, &attempts); err != nil {
		t.Fatal(err)
	}
	if wait := next.Sub(before); wait < 119*time.Second || wait > 155*time.Second || attempts != 0 {
		t.Fatalf("429 retried after %v, attempts %d", wait, attempts)
	}
	e.makeDue()
	d.RunOnce(e.ctx)
	want(id, "sent", "", "active")

	// A temporary error is retried and leaves the channel alone.
	id = send(telegramAnswer{502, `<html>bad gateway</html>`})
	want(id, "pending", "http_status 502", "active")
	e.makeDue()
	d.RunOnce(e.ctx)
	want(id, "sent", "", "active")

	// Permanent errors fail the channel; a chat id, even the same one, makes it active again.
	for kind, a := range map[string]telegramAnswer{
		"bad_token":      {401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`},
		"chat_not_found": {400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`},
		"bot_blocked":    {403, `{"ok":false,"error_code":403,"description":"Forbidden: bot was kicked from the group chat"}`},
	} {
		want(send(a), "failed", kind, "failed")
		if c, err := svc.Update(e.ctx, owner, ch.ID, notify.UpdateInput{ChatID: &chat}); err != nil || c.Status != notify.StatusActive {
			t.Fatalf("%s: reactivate: %+v %v", kind, c, err)
		}
	}

	e.logMu.Lock()
	defer e.logMu.Unlock()
	if out := e.logs.String(); strings.Contains(out, "TESTsecret") || strings.Contains(out, "Forbidden") || !strings.Contains(out, "bot_blocked") {
		t.Fatalf("logs: %s", out)
	}
	var stored string
	if err := e.admin.QueryRow(e.ctx, `SELECT COALESCE(string_agg(last_error, ' '), '') || (SELECT string_agg(metadata::text, ' ') FROM audit_log) FROM notification_deliveries`).Scan(&stored); err != nil ||
		strings.Contains(stored, "TESTsecret") {
		t.Fatalf("stored = %s %v", stored, err)
	}
}
