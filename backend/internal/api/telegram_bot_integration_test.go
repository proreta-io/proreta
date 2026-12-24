package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/admin"
	"github.com/proreta-io/proreta/backend/internal/api"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/entitlements"
	"github.com/proreta-io/proreta/backend/internal/jobs"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/pages"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/telegram"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const (
	botToken     = "7001:BOTsecretBOTsecretBOTsecret"
	botToken2    = "7001:NEWsecretNEWsecretNEWsecret"
	otherBot     = "7002:OTHERsecretOTHERsecretOTHER"
	autoIncident = "01920000-0000-7000-8000-0000000000a1"
	groupChat    = int64(-1009000000001)
)

type botCall struct {
	token, method string
	params        map[string]any
}

// fakeBotAPI is a Bot API server with one queue of updates for each bot.
type fakeBotAPI struct {
	t       *testing.T
	mu      sync.Mutex
	srv     *httptest.Server
	nextID  int64
	nextMsg int64
	queue   map[string][]map[string]any
	calls   []botCall
	// fail answers a method with this status and body once for each entry.
	fail map[string][]string
	// polled runs while a getUpdates request is open.
	polled func()
}

func newFakeBotAPI(t *testing.T) *fakeBotAPI {
	f := &fakeBotAPI{t: t, nextID: 100, nextMsg: 500, queue: map[string][]map[string]any{}, fail: map[string][]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeBotAPI) serve(w http.ResponseWriter, r *http.Request) {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/bot"), "/", 2)
	token, method := parts[0], parts[1]
	id, _, _ := strings.Cut(token, ":")
	params := map[string]any{}
	_ = json.NewDecoder(r.Body).Decode(&params)
	if method == "getUpdates" && f.polled != nil {
		f.polled()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, botCall{token, method, params})
	// Only the answer to a link names the account by its address when it has no name.
	if text, _ := params["text"].(string); strings.Contains(text, "@example.com") && !strings.Contains(text, "is now linked to the Proreta account") {
		f.t.Errorf("%s shows an email address: %s", method, text)
	}
	if q := f.fail[method]; len(q) > 0 {
		f.fail[method] = q[1:]
		var a struct {
			Code int `json:"error_code"`
		}
		_ = json.Unmarshal([]byte(q[0]), &a)
		w.WriteHeader(a.Code)
		_, _ = io.WriteString(w, q[0])
		return
	}
	var result any = true
	switch method {
	case "getMe":
		n, _ := strconv.ParseInt(id, 10, 64)
		result = map[string]any{"id": n, "is_bot": true, "username": "proreta_" + id + "_bot"}
	case "getUpdates":
		offset := int64(params["offset"].(float64))
		// Telegram ignores an offset far above the last id.
		if q := f.queue[id]; len(q) > 0 && offset > q[len(q)-1]["update_id"].(int64)+10 {
			offset = 0
		}
		f.queue[id] = slices.DeleteFunc(f.queue[id], func(u map[string]any) bool { return u["update_id"].(int64) < offset })
		result = append([]map[string]any{}, f.queue[id]...)
	case "sendMessage":
		f.nextMsg++
		result = map[string]any{"message_id": f.nextMsg}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
}

func (f *fakeBotAPI) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != notify.TelegramHost {
		f.t.Errorf("request to %s", req.URL.Host)
	}
	u, _ := url.Parse(f.srv.URL)
	out := req.Clone(req.Context())
	out.URL.Scheme, out.URL.Host, out.Host = u.Scheme, u.Host, ""
	return f.srv.Client().Do(out)
}

func (f *fakeBotAPI) push(bot string, body map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	body["update_id"] = f.nextID
	f.queue[bot] = append(f.queue[bot], body)
}

func (f *fakeBotAPI) failNext(method string, answers ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fail[method] = answers
}

// take returns the calls since the last take, without getUpdates.
func (f *fakeBotAPI) take(method string) []map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string]any
	rest := f.calls[:0:0]
	for _, c := range f.calls {
		if c.method == method {
			out = append(out, c.params)
		} else {
			rest = append(rest, c)
		}
	}
	f.calls = rest
	return out
}

func from(id int64) map[string]any {
	return map[string]any{"id": id, "is_bot": false, "first_name": "T<" + strconv.FormatInt(id, 10) + ">", "username": "same_name"}
}

func private(id int64, text string) map[string]any {
	return map[string]any{"message": map[string]any{"message_id": 1, "date": time.Now().Unix(), "from": from(id), "chat": map[string]any{"id": id, "type": "private"}, "text": text}}
}

func inGroup(id int64, text string) map[string]any {
	return map[string]any{"message": map[string]any{"message_id": 1, "date": time.Now().Unix(), "from": from(id), "chat": map[string]any{"id": groupChat, "type": "supergroup", "title": "Ops <team>"}, "text": text}}
}

func pressed(id int64, data string) map[string]any {
	return map[string]any{"callback_query": map[string]any{"id": "press", "from": from(id), "data": data,
		"message": map[string]any{"message_id": 77, "chat": map[string]any{"id": groupChat, "type": "supergroup"},
			"reply_markup": map[string]any{"inline_keyboard": [][]map[string]any{{{"text": "Acknowledge", "callback_data": data}}}}}}}
}

// botWorld is a projectWorld whose server has the Telegram bot and a jobs process.
type botWorld struct {
	*projectWorld
	t     *testing.T
	tg    *fakeBotAPI
	svc   *telegram.Service
	clk   *clock.Fake
	read  *telegram.Reader
	bots  *jobs.Deliverer
	rest  *jobs.Deliverer
	pager *jobs.Pager
	admin *pgx.Conn
	logs  *lockedBuffer
	seen  *strings.Builder
}

func newBotWorld(t *testing.T, name string) *botWorld {
	t.Helper()
	w := &botWorld{t: t, tg: newFakeBotAPI(t), clk: clock.NewFake(time.Now()), logs: &lockedBuffer{}, seen: &strings.Builder{}}
	log := logging.New(w.logs, slog.LevelDebug)
	client := notify.NewTelegramNotifier(w.tg)
	var channels *notify.Service
	depsHook = func(pool *db.Pool, d *api.Deps) {
		channels = d.Channels.WithTelegram(client)
		adm, err := admin.NewService(pool, d.Auth, admin.Options{Logger: log, Registerer: prometheus.NewRegistry(), Channels: channels, Projects: d.Projects})
		if err != nil {
			t.Fatal(err)
		}
		d.Admin, d.Logger = adm, log
		w.svc = telegram.NewService(telegram.Deps{Pool: pool, Auth: d.Auth, Projects: d.Projects, Incidents: d.Incidents, Channels: channels, OnCall: oncall.NewService(pool, w.clk),
			Pages:        pages.NewService(pages.Deps{Pool: pool, Incidents: d.Incidents, OnCall: oncall.NewService(pool, w.clk), Channels: channels}),
			Entitlements: d.Entitlements.(*entitlements.Service), API: client, PublicURL: "https://proreta.example.com", Log: log, Clock: w.clk})
		d.Telegram = w.svc
		d.Clock = w.clk
	}
	t.Cleanup(func() { depsHook = nil })
	w.projectWorld = newProjectWorld(t, name)
	w.admin = w.env.AdminConn(t)
	pgtest.MustExec(t, w.admin, `UPDATE tenants SET limits = '{"max_channels": 50, "max_projects": 50}'`,
		`UPDATE users SET display_name = 'Name ' || split_part(email, '@', 1)`)
	w.read = w.reader()
	worker := w.env.Pool(t, w.env.WorkerURL, 6)
	deps := jobs.DeliveryDeps{Pool: worker, Channels: channels, Notifier: notify.NewSlackNotifier(noSlack{}), Telegram: client,
		Metrics: jobs.NewMetrics(prometheus.NewRegistry()), Log: log, Sleep: func(context.Context, time.Duration) error { return nil }}
	w.bots = jobs.NewDeliverer(jobs.DeliveryConfig{PublicURL: "https://proreta.example.com", Bot: true}, deps)
	w.rest = jobs.NewDeliverer(jobs.DeliveryConfig{PublicURL: "https://proreta.example.com"}, deps)
	w.pager = jobs.NewPager(worker, channels, client, "https://proreta.example.com", log)
	return w
}

type noSlack struct{}

func (noSlack) Do(req *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("ok")), Request: req}, nil
}

func (w *botWorld) reader() *telegram.Reader {
	r := w.svc.NewReader()
	r.Wait = func(context.Context, time.Duration) {}
	return r
}

func (w *botWorld) call(want int, method, path, body, who string) response {
	w.t.Helper()
	r := w.c.do(method, path, body, w.hdr(who))
	w.seen.WriteString(r.raw)
	if r.code != want {
		w.t.Fatalf("%s %s as %s: %d %s, want %d", method, path, who, r.code, r.raw, want)
	}
	return r
}

// say sends updates to the bot, reads them and returns the texts of the answers.
func (w *botWorld) say(updates ...map[string]any) string {
	w.t.Helper()
	w.tg.take("sendMessage")
	w.tg.take("answerCallbackQuery")
	for _, u := range updates {
		w.tg.push("7001", u)
	}
	w.read.Step(context.Background())
	var out []string
	for _, m := range append(w.tg.take("sendMessage"), w.tg.take("answerCallbackQuery")...) {
		out = append(out, m["text"].(string))
	}
	return strings.Join(out, "\n")
}

func codeOf(t *testing.T, r response) string {
	t.Helper()
	u, err := url.Parse(r.body["url"].(string))
	if err != nil {
		t.Fatal(err)
	}
	code := u.Query().Get("start") + u.Query().Get("startgroup")
	if u.Host != "t.me" || len(code) < 40 || len(code) > 64 {
		t.Fatalf("code url %s", u)
	}
	return code
}

func (w *botWorld) link(who string, id int64) {
	w.t.Helper()
	code := codeOf(w.t, w.call(http.StatusCreated, http.MethodPost, "/api/v1/telegram/account/codes", "", who))
	if out := w.say(private(id, "/start "+code)); !strings.Contains(out, "is now linked") {
		w.t.Fatalf("link %s: %s", who, out)
	}
}

func (w *botWorld) linkGroup(who string, id int64, body string) string {
	w.t.Helper()
	code := codeOf(w.t, w.call(http.StatusCreated, http.MethodPost, "/api/v1/telegram/group-codes", body, who))
	if out := w.say(inGroup(id, "/start@proreta_7001_bot "+code)); !strings.Contains(out, "This group is now linked") {
		w.t.Fatalf("link group: %s\n%s", out, w.logs.String()[max(0, len(w.logs.String())-1500):])
	}
	var ch string
	if err := w.admin.QueryRow(context.Background(), `SELECT id FROM notification_channels WHERE type = 'telegram_bot' AND deleted_at IS NULL ORDER BY updated_at DESC LIMIT 1`).Scan(&ch); err != nil {
		w.t.Fatal(err)
	}
	w.call(http.StatusOK, http.MethodPatch, "/api/v1/channels/"+ch, `{"events":["down","recovered","incident_opened","incident_updated","incident_resolved"]}`, "owner")
	return ch
}

func (w *botWorld) one(sql string, args ...any) string {
	w.t.Helper()
	var out string
	if err := w.admin.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
	return out
}

func (w *botWorld) incident(project, extra string) string {
	w.t.Helper()
	r := w.call(http.StatusCreated, http.MethodPost, "/api/v1/projects/"+project+"/incidents", `{"title":"Disk <full>","severity":"sev2"`+extra+`}`, "owner")
	id := r.body["id"].(string)
	pgtest.MustExec(w.t, w.admin, `UPDATE incidents SET status = 'open', acknowledged_at = NULL WHERE id = '`+id+`'`)
	return id
}

// deliver runs the bot queue until it is empty; the pause between messages of a group is skipped.
func (w *botWorld) deliver() []map[string]any {
	w.t.Helper()
	w.tg.take("sendMessage")
	for range 20 {
		pgtest.MustExec(w.t, w.admin, `UPDATE notification_deliveries SET sent_at = sent_at - interval '10 seconds' WHERE sent_at IS NOT NULL`)
		if w.bots.RunOnce(context.Background()) == 0 {
			break
		}
	}
	return w.tg.take("sendMessage")
}

func buttonOf(m map[string]any) string {
	markup, _ := m["reply_markup"].(map[string]any)
	rows, _ := markup["inline_keyboard"].([]any)
	if len(rows) == 0 {
		return ""
	}
	return rows[0].([]any)[0].(map[string]any)["callback_data"].(string)
}

func (w *botWorld) acknowledgedBy(incident string) string {
	w.t.Helper()
	return w.one(`SELECT count(*)::text || ' ' || coalesce(max(e.actor_user_id::text), '') FROM incident_events e WHERE e.incident_id = $1 AND e.kind = 'acknowledged'`, incident)
}

func (w *botWorld) setBot(token string) {
	w.t.Helper()
	w.call(http.StatusOK, http.MethodPut, "/api/v1/admin/telegram-bot", `{"token":"`+token+`"}`, "owner")
}

// noSecrets checks that no token and no code reached a response, a log line or a stored row.
func (w *botWorld) noSecrets() {
	w.t.Helper()
	stored := w.one(`SELECT coalesce((SELECT string_agg(metadata::text || coalesce(entity_id, ''), ' ') FROM audit_log), '') ||
		coalesce((SELECT string_agg(last_error, ' ') FROM notification_deliveries), '') || coalesce((SELECT string_agg(last_error, ' ') FROM telegram_bot), '')`)
	for where, text := range map[string]string{"logs": w.logs.String(), "responses": w.seen.String(), "rows": stored} {
		for _, secret := range []string{"BOTsecret", "NEWsecret", "OTHERsecret", "/start"} {
			if i := strings.Index(text, secret); i >= 0 {
				w.t.Fatalf("%s hold %q: %s", where, secret, text[max(0, i-200):min(len(text), i+100)])
			}
		}
	}
}

func TestIntegrationTelegramBotAdmin(t *testing.T) {
	w := newBotWorld(t, "tgadmin")
	const path = "/api/v1/admin/telegram-bot"

	// Off until an admin sets a bot: no request leaves, and nothing can be linked.
	w.read.Step(context.Background())
	w.bots.RunOnce(context.Background())
	if n := len(w.tg.calls); n != 0 {
		t.Fatalf("%d requests without a bot", n)
	}
	if r := w.call(200, "GET", path, "", "owner"); r.body["configured"] != false || r.body["username"] != nil {
		t.Fatalf("no bot: %s", r.raw)
	}
	if r := w.call(409, "POST", "/api/v1/telegram/account/codes", "", "viewer"); r.body["type"] != "urn:proreta:problem:telegram-bot-missing" {
		t.Fatalf("code without a bot: %s", r.raw)
	}
	w.call(409, "POST", "/api/v1/telegram/group-codes", `{}`, "owner")
	w.call(409, "POST", path+"/test", "", "owner")

	// Only the platform admin.
	for _, who := range []string{"maintainer", "viewer", "aOwner"} {
		w.call(403, "GET", path, "", who)
		w.call(403, "PUT", path, `{"token":"`+botToken+`"}`, who)
		w.call(403, "DELETE", path, "", who)
		w.call(403, "POST", path+"/test", "", who)
	}

	if r := w.call(422, "PUT", path, `{"token":"BADsecret/../x"}`, "owner"); fieldErrorsOf(r)["token"] == "" || strings.Contains(r.raw, "BADsecret") {
		t.Fatalf("bad token: %s", r.raw)
	}
	w.tg.failNext("getMe", `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
	if r := w.call(422, "PUT", path, `{"token":"`+botToken+`"}`, "owner"); fieldErrorsOf(r)["token"] == "" {
		t.Fatalf("unknown token: %s", r.raw)
	}
	r := w.call(200, "PUT", path, `{"token":"`+botToken+`"}`, "owner")
	if r.body["username"] != "proreta_7001_bot" || r.body["botId"] != "7001" || r.body["configured"] != true {
		t.Fatalf("set: %s", r.raw)
	}
	if got := w.one(`SELECT (position('BOTsecret'::bytea IN token_sealed))::text FROM telegram_bot`); got != "0" {
		t.Fatal("the token is stored in the clear")
	}

	// The test reaches the admin once their account is linked.
	w.clk.Advance(time.Minute)
	if r := w.call(200, "POST", path+"/test", "", "owner"); r.body["messageSent"] != false {
		t.Fatalf("test without an account: %s", r.raw)
	}
	w.call(429, "POST", path+"/test", "", "owner")
	w.link("owner", 11)
	w.clk.Advance(time.Minute)
	if r := w.call(200, "POST", path+"/test", "", "owner"); r.body["messageSent"] != true {
		t.Fatalf("test: %s", r.raw)
	}

	// A failed read is shown by its kind, and cleared by the next good one.
	w.tg.failNext("getUpdates", `{"ok":false,"error_code":409,"description":"Conflict: terminated by other getUpdates request"}`)
	w.read.Step(context.Background())
	if r := w.call(200, "GET", path, "", "owner"); r.body["error"] != "conflict" || r.body["lastReadAt"] == nil {
		t.Fatalf("conflict: %s", r.raw)
	}
	w.read.Step(context.Background())
	if r := w.call(200, "GET", path, "", "owner"); r.body["error"] != nil {
		t.Fatalf("after the conflict: %s", r.raw)
	}

	w.call(204, "DELETE", path, "", "owner")
	w.call(204, "DELETE", path, "", "owner")
	if got := w.one(`SELECT string_agg(action || ' ' || metadata::text, '; ' ORDER BY created_at, id) FROM audit_log WHERE action LIKE 'admin.telegram%'`); got !=
		`admin.telegram_bot.updated {"replaced": false, "username": "proreta_7001_bot"}; admin.telegram_bot.removed {"username": "proreta_7001_bot"}` {
		t.Fatalf("audit: %s", got)
	}
	w.noSecrets()
}

func TestIntegrationTelegramLinks(t *testing.T) {
	w := newBotWorld(t, "tglinks")
	w.setBot(botToken)

	// A code works once, in a private chat, for ten minutes, and the newest one only.
	first := codeOf(t, w.call(201, "POST", "/api/v1/telegram/account/codes", "", "member"))
	second := codeOf(t, w.call(201, "POST", "/api/v1/telegram/account/codes", "", "member"))
	if out := w.say(private(21, "/start "+first)); !strings.Contains(out, "wrong, used or expired") {
		t.Fatalf("replaced code: %s", out)
	}
	if out := w.say(inGroup(21, "/start@proreta_7001_bot "+second)); strings.Contains(out, "linked to the Proreta account") {
		t.Fatalf("account code in a group: %s", out)
	}
	w.clk.Advance(11 * time.Minute)
	if out := w.say(private(21, "/start "+second)); !strings.Contains(out, "wrong, used or expired") {
		t.Fatalf("expired code: %s", out)
	}
	w.clk.Advance(16 * time.Minute)
	w.link("member", 21)
	a := w.call(200, "GET", "/api/v1/telegram/account", "", "member")
	if a.body["linked"] != true || a.body["active"] != true || a.body["name"] != "T<21>" || a.body["botUsername"] != "proreta_7001_bot" {
		t.Fatalf("account: %s", a.raw)
	}

	// The link of somebody else does not take a Telegram account from its user. The code stays usable.
	stranger := codeOf(t, w.call(201, "POST", "/api/v1/telegram/account/codes", "", "viewer"))
	if out := w.say(private(21, "/start "+stranger)); !strings.Contains(out, "linked to another Proreta account") {
		t.Fatalf("the account of another user: %s", out)
	}
	linked := func(who string) bool {
		return w.call(200, "GET", "/api/v1/telegram/account", "", who).body["linked"] == true
	}
	if !linked("member") || linked("viewer") {
		t.Fatal("the Telegram account moved to another user")
	}
	w.call(204, "DELETE", "/api/v1/telegram/account", "", "member")
	if out := w.say(private(21, "/start "+stranger)); !strings.Contains(out, "is now linked") || !linked("viewer") {
		t.Fatalf("after the disconnect: %s", out)
	}
	// The user who had it is disabled: the account is free.
	pgtest.MustExec(t, w.admin, `UPDATE users SET status = 'disabled' WHERE id = '`+w.userIDs["viewer"]+`'`)
	w.link("member", 21)
	pgtest.MustExec(t, w.admin, `UPDATE users SET status = 'active' WHERE id = '`+w.userIDs["viewer"]+`'`)

	// Five wrong codes stop the account, also for a right one.
	good := codeOf(t, w.call(201, "POST", "/api/v1/telegram/account/codes", "", "maintainer"))
	for range 5 {
		w.say(private(22, "/start "+strings.Repeat("x", 43)))
	}
	if out := w.say(private(22, "/start "+good)); !strings.Contains(out, "Too many wrong codes") {
		t.Fatalf("sixth code: %s", out)
	}
	w.link("maintainer", 23)

	// Making codes needs a session and, for a group, channel.manage in the project.
	w.call(403, "POST", "/api/v1/telegram/group-codes", `{"projectId":"`+w.alpha+`"}`, "aMember")
	w.call(403, "POST", "/api/v1/telegram/group-codes", `{"organizationWide":true}`, "aMaint")
	w.call(422, "POST", "/api/v1/telegram/group-codes", `{"projectId":"`+w.beta+`"}`, "aMaint")
	w.call(422, "POST", "/api/v1/telegram/group-codes", `{"projectId":"`+w.alpha+`","organizationWide":true}`, "maintainer")
	w.call(422, "POST", "/api/v1/telegram/group-codes", `{"channelId":"`+w.chAlpha+`"}`, "maintainer")
	w.call(422, "POST", "/api/v1/channels", `{"type":"telegram_bot","name":"x"}`, "maintainer")
	tok := w.call(201, "POST", "/api/v1/auth/api-tokens", `{"name":"t","scope":"write"}`, "maintainer").body["token"].(string)
	for _, p := range []string{"/api/v1/telegram/account/codes", "/api/v1/telegram/group-codes"} {
		if r := w.c.do("POST", p, `{}`, map[string]string{"Authorization": "Bearer " + tok}); r.code != 401 && r.code != 403 {
			t.Fatalf("API token made a code: %d %s", r.code, r.raw)
		}
	}

	// A group code belongs to the person who made it.
	group := codeOf(t, w.call(201, "POST", "/api/v1/telegram/group-codes", `{"projectId":"`+w.alpha+`"}`, "maintainer"))
	if out := w.say(inGroup(99, "/start "+group)); !strings.Contains(out, "not linked") {
		t.Fatalf("an unlinked person linked a group: %s", out)
	}
	if out := w.say(inGroup(21, "/start "+group)); !strings.Contains(out, "wrong, used or expired") {
		t.Fatalf("another member used the code: %s", out)
	}
	anonymous := inGroup(1087968824, "/link@proreta_7001_bot "+group)
	anonymous["message"].(map[string]any)["sender_chat"] = map[string]any{"id": groupChat, "type": "supergroup"}
	if out := w.say(anonymous); !strings.Contains(out, "anonymous") {
		t.Fatalf("anonymous admin: %s", out)
	}
	if out := w.say(inGroup(23, "/link@another_bot "+group)); out != "" {
		t.Fatalf("a command for another bot: %s", out)
	}
	if n := w.one(`SELECT count(*)::text FROM notification_channels WHERE type = 'telegram_bot'`); n != "0" {
		t.Fatalf("%s groups linked", n)
	}
	if out := w.say(inGroup(23, "/link@proreta_7001_bot "+group)); !strings.Contains(out, "<b>Ops &lt;team&gt;</b>") {
		t.Fatalf("link: %s", out)
	}
	if out := w.say(inGroup(23, "/link@proreta_7001_bot "+group)); !strings.Contains(out, "wrong, used or expired") {
		t.Fatalf("used group code: %s", out)
	}
	// The same group and project keep the channel; it shows up in the list and has limits of its own.
	ch := w.linkGroup("maintainer", 23, `{"projectId":"`+w.alpha+`"}`)
	if n := w.one(`SELECT count(*)::text FROM notification_channels WHERE type = 'telegram_bot'`); n != "1" {
		t.Fatalf("%s channels for one group", n)
	}
	r := w.call(200, "GET", "/api/v1/channels/"+ch, "", "maintainer")
	if r.body["type"] != "telegram_bot" || r.body["name"] != "Ops <team>" || r.body["projectId"] != w.alpha || r.body["chatId"] != strconv.FormatInt(groupChat, 10) {
		t.Fatalf("channel: %s", r.raw)
	}
	for body, field := range map[string]string{`{"allowRestricted":true}`: "allowRestricted", `{"chatId":"42"}`: "chatId", `{"botToken":"` + botToken + `"}`: "botToken", `{"webhookUrl":"https://x.example"}`: "webhookUrl"} {
		if r := w.call(422, "PATCH", "/api/v1/channels/"+ch, body, "maintainer"); fieldErrorsOf(r)[field] == "" {
			t.Fatalf("%s: %s", body, r.raw)
		}
	}
	w.call(200, "PATCH", "/api/v1/channels/"+ch, `{"name":"ops","reminderMinutes":15}`, "maintainer")
	w.call(204, "POST", "/api/v1/channels/"+ch+"/test", "", "maintainer")

	// The rights of the moment count: a code made before a demotion does not work after it.
	late := codeOf(t, w.call(201, "POST", "/api/v1/telegram/group-codes", `{"organizationWide":true}`, "maintainer"))
	w.call(200, "PATCH", "/api/v1/members/"+w.userIDs[authz.Maintainer], `{"role":"viewer"}`, "owner")
	if out := w.say(inGroup(23, "/start "+late)); !strings.Contains(out, "does not allow") {
		t.Fatalf("a viewer linked a group: %s", out)
	}
	w.call(204, "DELETE", "/api/v1/telegram/account", "", "maintainer")
	w.call(204, "DELETE", "/api/v1/telegram/account", "", "maintainer")
	if got := w.one(`SELECT count(*) FILTER (WHERE action = 'account.telegram_linked')::text || ' ' || count(*) FILTER (WHERE action = 'account.telegram_unlinked')::text
		|| ' ' || count(*) FILTER (WHERE action = 'channel.created' AND metadata->>'via' = 'telegram')::text FROM audit_log`); got != "4 3 1" {
		t.Fatalf("audit rows: %s", got)
	}
	w.noSecrets()
}

func TestIntegrationTelegramAcknowledge(t *testing.T) {
	w := newBotWorld(t, "tgack")
	w.setBot(botToken)
	w.link("maintainer", 31)
	w.link("aMember", 32)
	w.link("aViewer", 33)
	w.link("bMember", 34)
	ch := w.linkGroup("maintainer", 31, `{"projectId":"`+w.alpha+`"}`)

	id := w.incident(w.alpha, "")
	// A jobs process of the previous version claims with claim_deliveries only: the message waits.
	w.rest.RunOnce(context.Background())
	if s := w.one(`SELECT status FROM notification_deliveries WHERE channel_id = $1`, ch); s != "pending" {
		t.Fatalf("the default queue took a bot message: %s", s)
	}
	sent := w.deliver()
	if len(sent) != 1 || !strings.Contains(sent[0]["text"].(string), "Disk &lt;full&gt;") || sent[0]["chat_id"] != strconv.FormatInt(groupChat, 10) {
		t.Fatalf("sent %v", sent)
	}
	button := buttonOf(sent[0])
	if button == "" || len(button) > 64 {
		t.Fatalf("button %q", button)
	}

	// Presence in the group gives nothing.
	for id2, want := range map[int64]string{99: "not linked", 33: "You cannot do this", 34: "You cannot do this"} {
		if out := w.say(pressed(id2, button)); !strings.Contains(out, want) {
			t.Fatalf("press of %d: %s", id2, out)
		}
	}
	for _, data := range []string{"", "a", "a:x:y", "z:" + button[2:], button + ":x", "a:AAAAAAAAAAAAAAAAAAAAAA:" + button[25:]} {
		if out := w.say(pressed(32, data)); out == "" || strings.Contains(out, "acknowledged") {
			t.Fatalf("forged data %q: %s", data, out)
		}
	}
	if got := w.acknowledgedBy(id); got != "0 " {
		t.Fatalf("acknowledged by somebody without the right: %s", got)
	}

	// The first press counts; a second one, by anybody, changes nothing.
	if out := w.say(pressed(32, button), pressed(32, button)); !strings.Contains(out, "You acknowledged") || !strings.Contains(out, "already acknowledged") {
		t.Fatalf("double press: %s", out)
	}
	w.say(pressed(31, button))
	if got := w.acknowledgedBy(id); got != "1 "+w.people["aMember"].id {
		t.Fatalf("acknowledged: %s", got)
	}
	if got := w.one(`SELECT string_agg(metadata->>'via', ',') FROM audit_log WHERE action = 'incident.acknowledged'`); got != "telegram" {
		t.Fatalf("audit via %s", got)
	}
	if edits := w.tg.take("editMessageReplyMarkup"); len(edits) == 0 || buttonOf(edits[0]) != "" {
		t.Fatalf("the pressed button stays: %v", edits)
	}
	// The group learns who it was, as an answer to the first message, which loses its button.
	sent = w.deliver()
	if len(sent) != 1 || !strings.Contains(sent[0]["text"].(string), "Name p-amember") || buttonOf(sent[0]) != "" || sent[0]["reply_parameters"] == nil {
		t.Fatalf("acknowledged message: %v", sent)
	}
	if edits := w.tg.take("editMessageReplyMarkup"); len(edits) != 1 {
		t.Fatalf("edits by jobs: %v", edits)
	}
	w.bots.RunOnce(context.Background())
	if edits := w.tg.take("editMessageReplyMarkup"); len(edits) != 0 {
		t.Fatalf("the button is removed again: %v", edits)
	}

	// The incident of a monitor: its reminder has the button, and the group learns who acknowledged it.
	pgtest.MustExec(t, w.admin, `INSERT INTO incidents (id, tenant_id, monitor_id, started_at) SELECT '`+autoIncident+`', tenant_id, id, now() FROM monitors WHERE id = '`+w.mAlpha+`'`)
	for _, kind := range []string{"opened", "reminder"} {
		pgtest.MustExec(t, w.admin, `INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, incident_id, channel_id, payload, created_at)
			SELECT gen_random_uuid(), tenant_id, '`+kind+`', id, '`+autoIncident+`', '`+ch+`', '{"monitorName":"m <alpha>","incidentId":"`+autoIncident+`","reason":"timeout","durationSeconds":60}', now() FROM monitors WHERE id = '`+w.mAlpha+`'`)
	}
	sent = w.deliver()
	if len(sent) != 2 || buttonOf(sent[0]) == "" || buttonOf(sent[1]) != buttonOf(sent[0]) {
		t.Fatalf("messages of a monitor incident: %v", sent)
	}
	if out := w.say(pressed(32, buttonOf(sent[1]))); !strings.Contains(out, "You acknowledged") {
		t.Fatalf("monitor incident: %s", out)
	}
	if sent = w.deliver(); len(sent) != 1 || !strings.Contains(sent[0]["text"].(string), "Name p-amember") {
		t.Fatalf("acknowledged monitor incident: %v", sent)
	}
	if edits := w.tg.take("editMessageReplyMarkup"); len(edits) != 3 { // the pressed one, then both by jobs
		t.Fatalf("buttons of the monitor incident: %v", edits)
	}

	// A late press, after the incident was resolved in the web app without an acknowledge.
	id = w.incident(w.alpha, "")
	button = buttonOf(w.deliver()[0])
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET status = 'resolved', resolved_at = now(), resolve_reason = 'recovered' WHERE id = '`+id+`'`)
	if out := w.say(pressed(32, button)); !strings.Contains(out, "already resolved") {
		t.Fatalf("late press: %s", out)
	}

	// A removed member loses the bot with the membership; so does a disabled or a password-locked account.
	id = w.incident(w.alpha, "")
	button = buttonOf(w.deliver()[0])
	for undo, change := range map[string]string{
		`UPDATE users SET status = 'active' WHERE id = '%s'`:                   `UPDATE users SET status = 'disabled' WHERE id = '%s'`,
		`UPDATE users SET password_must_change = false WHERE id = '%s'`:        `UPDATE users SET password_must_change = true WHERE id = '%s'`,
		`UPDATE tenants SET status = 'active' WHERE '%s' <> ''`:                `UPDATE tenants SET status = 'suspended' WHERE '%s' <> ''`,
		`UPDATE plans SET features = '{incident_management}' WHERE '%s' <> ''`: `UPDATE plans SET features = '{}' WHERE '%s' <> ''`,
	} {
		pgtest.MustExec(t, w.admin, fmt.Sprintf(change, w.people["aMember"].id))
		if out := w.say(pressed(32, button)); out == "" || strings.Contains(out, "acknowledged") {
			t.Fatalf("%s: %s", change, out)
		}
		pgtest.MustExec(t, w.admin, fmt.Sprintf(undo, w.people["aMember"].id))
	}
	w.call(204, "DELETE", "/api/v1/members/"+w.people["aMember"].id, "", "owner")
	if out := w.say(pressed(32, button)); !strings.Contains(out, "You cannot do this") {
		t.Fatalf("a removed member: %s", out)
	}
	if out := w.say(private(32, "/incidents")); !strings.Contains(out, "No open incidents") {
		t.Fatalf("list of a removed member: %s", out)
	}
	if got := w.acknowledgedBy(id); got != "0 " {
		t.Fatalf("acknowledged: %s", got)
	}
	w.noSecrets()
}

func TestIntegrationTelegramRestrictedAndList(t *testing.T) {
	w := newBotWorld(t, "tgsecret")
	w.setBot(botToken)
	w.link("owner", 41)
	w.link("bMember", 42)
	ch := w.linkGroup("owner", 41, `{"projectId":"`+w.alpha+`"}`)

	// Neither a restricted nor a security incident is queued for a group.
	w.incident(w.alpha, `,"visibility":"restricted"`)
	w.incident(w.alpha, `,"source":"security"`)
	w.incident(w.alpha, `,"source":"security","visibility":"tenant"`)
	if n := w.one(`SELECT count(*)::text FROM notification_deliveries WHERE channel_id = $1`, ch); n != "0" {
		t.Fatalf("%s secret messages queued", n)
	}
	// One that becomes restricted after it was queued is not sent.
	hidden := w.incident(w.alpha, "")
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET visibility = 'restricted' WHERE id = '`+hidden+`'`)
	if sent := w.deliver(); len(sent) != 0 {
		t.Fatalf("restricted incident in a group: %v", sent)
	}
	if _, err := w.admin.Exec(context.Background(), `UPDATE notification_channels SET allow_restricted = true WHERE id = $1`, ch); err == nil {
		t.Fatal("a linked group may allow restricted incidents")
	}

	open := w.incident(w.alpha, "")
	w.deliver()
	out := w.say(private(41, "/incidents"))
	if !strings.Contains(out, "Disk &lt;full&gt;") || !strings.Contains(out, "/incidents/"+open) || strings.Contains(out, hidden) || !strings.Contains(out, "Not shown here: 4 ") {
		t.Fatalf("list: %s", out)
	}
	if out := w.say(private(42, "/incidents")); !strings.Contains(out, "No open incidents") {
		t.Fatalf("a member of another project sees: %s", out)
	}
	if out := w.say(inGroup(41, "/incidents")); strings.Contains(out, "Disk") {
		t.Fatalf("list in a group: %s", out)
	}
	if out := w.say(private(43, "/incidents")); !strings.Contains(out, "not linked") {
		t.Fatalf("list of an unlinked person: %s", out)
	}
	if out := w.say(inGroup(41, "good morning")); out != "" {
		t.Fatalf("answer to a talk: %s", out)
	}
}

func TestIntegrationTelegramReader(t *testing.T) {
	w := newBotWorld(t, "tgreader")
	ctx := context.Background()
	w.setBot(botToken)
	w.link("owner", 51)
	w.linkGroup("owner", 51, `{"projectId":"`+w.alpha+`"}`)
	id := w.incident(w.alpha, "")
	button := buttonOf(w.deliver()[0])

	// A second reader makes no request while the first one holds the lease.
	second := w.reader()
	w.tg.take("getUpdates")
	w.tg.push("7001", pressed(51, button))
	second.Step(ctx)
	if n := len(w.tg.take("getUpdates")); n != 0 {
		t.Fatalf("the second reader made %d requests", n)
	}
	if got := w.acknowledgedBy(id); got != "0 " {
		t.Fatal("the second reader handled an update")
	}

	// The first reader dies after the change and before the confirmation: the lease ends, the
	// second reader gets the same update again, and it changes nothing twice.
	offset := w.one(`SELECT update_offset::text FROM telegram_bot`)
	w.read.Step(ctx)
	pgtest.MustExec(t, w.admin, `UPDATE telegram_bot SET update_offset = `+offset+`, lease_until = now() - interval '1 second'`)
	w.tg.push("7001", pressed(51, button))
	second.Step(ctx)
	if got := w.acknowledgedBy(id); got != "1 "+w.userIDs[authz.Owner] {
		t.Fatalf("after a restart: %s", got)
	}
	if got := w.one(`SELECT update_offset::text FROM telegram_bot`); got == offset {
		t.Fatal("the offset did not move")
	}
	w.tg.take("getUpdates")
	w.read.Step(ctx) // the old reader comes back and has lost the lease
	if n := len(w.tg.take("getUpdates")); n != 0 {
		t.Fatal("two readers")
	}

	// A lease that is lost while a request is open: its updates are left to the new reader.
	id = w.incident(w.alpha, "")
	button = buttonOf(w.deliver()[1])
	w.tg.push("7001", pressed(51, button))
	w.tg.polled = func() {
		w.tg.polled = nil
		pgtest.MustExec(t, w.admin, `UPDATE telegram_bot SET reader_id = gen_random_uuid()`)
	}
	second.Step(ctx)
	if got := w.acknowledgedBy(id); got != "0 " {
		t.Fatal("a reader without the lease handled an update")
	}
	pgtest.MustExec(t, w.admin, `UPDATE telegram_bot SET reader_id = NULL, lease_until = NULL`)
	w.read.Step(ctx)
	if got := w.acknowledgedBy(id); !strings.HasPrefix(got, "1 ") {
		t.Fatal("the update is lost")
	}

	// An update that always fails is skipped after three tries and does not block the next one.
	w.incident(w.alpha, "")
	button = ""
	for _, m := range w.deliver() {
		if b := buttonOf(m); b != "" {
			button = b
		}
	}
	pgtest.MustExec(t, w.admin, `CREATE FUNCTION refuse_ack() RETURNS trigger LANGUAGE plpgsql AS 'BEGIN IF NEW.acknowledged_at IS NOT NULL THEN RAISE EXCEPTION ''refused''; END IF; RETURN NEW; END'`,
		`CREATE TRIGGER refuse_ack BEFORE UPDATE ON incidents FOR EACH ROW EXECUTE FUNCTION refuse_ack()`)
	if out := w.say(pressed(51, button), private(51, "/help")); !strings.Contains(out, "/incidents shows") || !strings.Contains(out, "could not do this") {
		t.Fatalf("after a failing update: %s", out)
	}
	if n := strings.Count(w.logs.String(), "telegram update failed; trying again"); n != 2 {
		t.Fatalf("%d repeats", n)
	}
	pgtest.MustExec(t, w.admin, `DROP TRIGGER refuse_ack ON incidents`)

	// Garbage does not stop the reader.
	w.tg.push("7001", map[string]any{"message": "not an object"})
	if out := w.say(private(51, "/help")); !strings.Contains(out, "/incidents shows") {
		t.Fatalf("after garbage: %s", out)
	}

	// One person cannot keep the bot busy.
	flood := make([]map[string]any, 60)
	for i := range flood {
		flood[i] = private(52, "/help")
	}
	if n := strings.Count(w.say(flood...), "/incidents shows"); n != 30 {
		t.Fatalf("%d answers to a flood", n)
	}

	// Stopping gives the lease back at once.
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if err := w.read.Run(stopped); err != nil {
		t.Fatal(err)
	}
	if got := w.one(`SELECT (reader_id IS NULL)::text FROM telegram_bot`); got != "true" {
		t.Fatal("the lease is still held")
	}
	w.noSecrets()
}

func TestIntegrationTelegramReplacedBot(t *testing.T) {
	w := newBotWorld(t, "tgreplace")
	w.setBot(botToken)
	w.link("owner", 61)
	ch := w.linkGroup("owner", 61, `{"projectId":"`+w.alpha+`"}`)
	status := func() string { return w.one(`SELECT status FROM notification_channels WHERE id = $1`, ch) }
	active := func() any { return w.call(200, "GET", "/api/v1/telegram/account", "", "owner").body["active"] }
	id := w.incident(w.alpha, "")
	button := buttonOf(w.deliver()[0])

	// A new token of the same bot keeps the links and the place in the updates.
	offset := w.one(`SELECT update_offset::text FROM telegram_bot`)
	w.setBot(botToken2)
	if status() != "active" || active() != true || w.one(`SELECT update_offset::text FROM telegram_bot`) != offset {
		t.Fatal("a new token of the same bot changed the links")
	}

	// Another bot: the group fails, the account is inactive, and an old update does nothing.
	w.setBot(otherBot)
	if status() != "failed" || active() != false {
		t.Fatalf("after another bot: %s %v", status(), active())
	}
	w.tg.push("7002", pressed(61, button))
	w.read.Step(context.Background())
	if got := w.acknowledgedBy(id); got != "0 " {
		t.Fatalf("a link of the earlier bot works: %s", got)
	}
	w.incident(w.alpha, "")
	if sent := w.deliver(); len(sent) != 0 {
		t.Fatalf("sent through another bot: %v", sent)
	}

	// The bot changes while a request is open: the updates of the old bot are dropped.
	w.setBot(botToken)
	if status() != "active" || active() != true {
		t.Fatal("the links did not come back with the bot")
	}
	w.tg.push("7001", pressed(61, button))
	w.tg.polled = func() {
		w.tg.polled = nil
		w.setBot(botToken2)
	}
	w.read.Step(context.Background())
	if got := w.acknowledgedBy(id); got != "0 " {
		t.Fatal("an update read with the old token was handled")
	}
	w.read.Step(context.Background())
	if got := w.acknowledgedBy(id); !strings.HasPrefix(got, "1 ") {
		t.Fatal("the update is lost after the token changed")
	}

	w.call(204, "DELETE", "/api/v1/admin/telegram-bot", "", "owner")
	if status() != "failed" || active() != false {
		t.Fatal("links without a bot")
	}
	w.noSecrets()
}

// TestIntegrationTelegramQueue: one group gets one message at a time, a 429 holds back only its own
// group, and the organizations take turns.
func TestIntegrationTelegramQueue(t *testing.T) {
	w := newBotWorld(t, "tgqueue")
	ctx := context.Background()
	w.setBot(botToken)
	w.link("owner", 71)
	w.linkGroup("owner", 71, `{"projectId":"`+w.alpha+`"}`)
	w.incident(w.alpha, "")
	w.incident(w.alpha, "")
	if n := w.bots.RunOnce(ctx); n != 1 {
		t.Fatalf("claimed %d messages of one group", n)
	}
	if n := w.bots.RunOnce(ctx); n != 0 {
		t.Fatalf("claimed %d messages within three seconds", n)
	}
	w.deliver()

	// Another organization: many groups with old messages, and one new message of the first one.
	const other = "01920000-0000-7000-8000-0000000000f1"
	pgtest.MustExec(t, w.admin, `INSERT INTO tenants (id, slug, name) VALUES ('`+other+`', 'noisy', 'Noisy')`,
		`INSERT INTO notification_channels (id, tenant_id, type, name, telegram_chat_id, telegram_bot_id, project_id)
		 SELECT gen_random_uuid(), '`+other+`', 'telegram_bot', 'g' || n, (-5000 - n)::text, 7001, p.id FROM generate_series(1, 30) n, projects p WHERE p.tenant_id = '`+other+`' AND p.is_default`,
		`INSERT INTO incidents (id, tenant_id, started_at, source, project_id, number, title)
		 SELECT '01920000-0000-7000-8000-0000000000f2', '`+other+`', now(), 'manual', p.id, 1, 'noise' FROM projects p WHERE p.tenant_id = '`+other+`' AND p.is_default`,
		`INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, incident_id, channel_id, payload, created_at)
		 SELECT gen_random_uuid(), '`+other+`', 'incident_opened', NULL, '01920000-0000-7000-8000-0000000000f2', c.id,
		        '{"incidentId":"01920000-0000-7000-8000-0000000000f2","incidentNumber":1,"title":"noise"}', now() - interval '10 minutes'
		 FROM notification_channels c WHERE c.tenant_id = '`+other+`'`)
	pgtest.MustExec(t, w.admin, `UPDATE notification_deliveries SET sent_at = sent_at - interval '10 seconds' WHERE sent_at IS NOT NULL`)
	w.incident(w.alpha, "")
	w.tg.take("sendMessage")
	w.bots.RunOnce(ctx)
	first := w.tg.take("sendMessage")
	if !slices.ContainsFunc(first, func(m map[string]any) bool { return strings.Contains(m["text"].(string), "Disk") }) {
		t.Fatalf("one organization delays the other: %d messages without it", len(first))
	}

	// A 429 delays one message and uses up no attempt; the channel stays active.
	pgtest.MustExec(t, w.admin, `UPDATE notification_deliveries SET sent_at = sent_at - interval '10 seconds' WHERE sent_at IS NOT NULL`)
	w.tg.failNext("sendMessage", `{"ok":false,"error_code":429,"parameters":{"retry_after":60}}`)
	before := w.one(`SELECT count(*)::text FROM notification_deliveries WHERE status = 'pending'`)
	if n := w.bots.RunOnce(ctx); n < 2 {
		t.Fatalf("claimed %d", n)
	}
	if got := w.one(`SELECT count(*)::text FROM notification_deliveries WHERE status = 'pending' AND last_error = 'rate_limited' AND attempts = 0 AND next_attempt_at > now() + interval '50 seconds'`); got != "1" {
		t.Fatalf("throttled rows %s (pending before: %s)", got, before)
	}
	if got := w.one(`SELECT count(*)::text FROM notification_channels WHERE type = 'telegram_bot' AND status = 'failed'`); got != "0" {
		t.Fatal("a 429 failed a channel")
	}
}

// After a week without updates Telegram starts again at a random id, which can be lower.
func TestIntegrationTelegramOffsetGoesBack(t *testing.T) {
	w := newBotWorld(t, "tgoffset")
	w.setBot(botToken)
	pgtest.MustExec(t, w.admin, `UPDATE telegram_bot SET update_offset = 900000000`)
	for range 2 {
		if out := w.say(private(71, "/help")); strings.Count(out, "/incidents shows") != 1 {
			t.Fatalf("answers: %s", out)
		}
	}
	w.tg.take("sendMessage")
	w.read.Step(context.Background())
	if again := w.tg.take("sendMessage"); len(again) != 0 {
		t.Fatalf("the update is handled again: %v", again)
	}
}

func TestIntegrationTelegramBotOutages(t *testing.T) {
	w := newBotWorld(t, "tgoutage")
	w.setBot(botToken)
	w.link("owner", 72)
	ch := w.linkGroup("owner", 72, `{"projectId":"`+w.alpha+`"}`)
	status := func() string { return w.one(`SELECT status FROM notification_channels WHERE id = $1`, ch) }

	// The token is revoked before the new one is stored: the alert waits, and the group stays linked.
	w.incident(w.alpha, "")
	w.tg.failNext("sendMessage", `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
	w.bots.RunOnce(context.Background())
	if got := w.one(`SELECT status || ' ' || last_error || ' ' || attempts FROM notification_deliveries WHERE channel_id = $1`, ch); got != "pending bad_token 0" || status() != "active" {
		t.Fatalf("after a revoked token: %s, channel %s", got, status())
	}
	// After an hour it ends, and the metric of the operator's alert counts it as failed.
	old := w.incident(w.alpha, "")
	pgtest.MustExec(t, w.admin, `UPDATE notification_deliveries SET created_at = now() - interval '61 minutes' WHERE incident_id = '`+old+`'`)
	w.tg.failNext("sendMessage", `{"ok":false,"error_code":401,"description":"Unauthorized"}`)
	w.bots.RunOnce(context.Background())
	if got := w.one(`SELECT status FROM notification_deliveries WHERE incident_id = $1`, old); got != "failed" || status() != "active" || !strings.Contains(w.logs.String(), `"status":"failed","error_kind":"bad_token"`) {
		t.Fatalf("after an hour: %s, channel %s", got, status())
	}
	w.setBot(botToken2)
	pgtest.MustExec(t, w.admin, `UPDATE notification_deliveries SET next_attempt_at = now()`)
	if sent := w.deliver(); len(sent) != 1 {
		t.Fatalf("the alert is lost: %v", sent)
	}

	// A group that became a supergroup: the new id is stored, and the button goes away there.
	id := w.incident(w.alpha, "")
	w.tg.failNext("sendMessage", `{"ok":false,"error_code":400,"description":"Bad Request: group chat was upgraded to a supergroup chat","parameters":{"migrate_to_chat_id":-100555}}`)
	w.deliver()
	if got := w.one(`SELECT telegram_chat_id FROM notification_channels WHERE id = $1`, ch); got != "-100555" {
		t.Fatalf("chat id: %s", got)
	}
	w.tg.take("editMessageReplyMarkup")
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET acknowledged_at = now() WHERE id = '`+id+`'`)
	w.bots.RunOnce(context.Background())
	if edits := w.tg.take("editMessageReplyMarkup"); len(edits) != 1 || edits[0]["chat_id"] != "-100555" {
		t.Fatalf("button in the new chat: %v", edits)
	}

	// The bot is removed and set again while a request is open: no second reader starts.
	second := w.reader()
	w.tg.polled = func() {
		w.tg.polled = nil
		w.call(204, "DELETE", "/api/v1/admin/telegram-bot", "", "owner")
		if got := w.one(`SELECT (token_sealed IS NULL)::text FROM telegram_bot`); got != "true" {
			t.Error("the token of a removed bot is kept")
		}
		w.setBot(botToken)
		w.tg.take("getUpdates")
		second.Step(context.Background())
		if n := len(w.tg.take("getUpdates")); n != 0 {
			t.Errorf("%d requests of a second reader", n)
		}
	}
	w.read.Step(context.Background())
	if out := w.say(private(72, "/help")); !strings.Contains(out, "/incidents shows") {
		t.Fatalf("the first reader does not go on: %s", out)
	}
	w.noSecrets()
}

// The link and the open codes end with the sessions, in every organization of the person and only for them.
func TestIntegrationTelegramEndsWithTheSessions(t *testing.T) {
	w := newBotWorld(t, "tgrevoke")
	w.setBot(botToken)
	const elsewhere = `01920000-0000-7000-8000-0000000000c2`
	pgtest.MustExec(t, w.admin, `INSERT INTO tenants (id, name, slug) VALUES ('`+elsewhere+`', 'Elsewhere', 'elsewhere')`)
	state := func(who string) string {
		return w.one(`SELECT (SELECT count(*) FROM telegram_accounts WHERE user_id = $1) || ' ' || (SELECT count(*) FROM telegram_account_codes WHERE user_id = $1)
			|| ' ' || (SELECT count(*) FROM telegram_group_codes WHERE user_id = $1)`, w.userIDs[authz.Role(who)])
	}
	fill := func(who string, id int64) string {
		t.Helper()
		w.link(who, id)
		w.call(201, "POST", "/api/v1/telegram/group-codes", `{"projectId":"`+w.alpha+`"}`, who)
		pgtest.MustExec(t, w.admin, `INSERT INTO telegram_group_codes (tenant_id, code_hash, user_id, expires_at)
			VALUES ('`+elsewhere+`', sha256('`+who+`'), '`+w.userIDs[authz.Role(who)]+`', now() + interval '1 hour')`)
		code := codeOf(t, w.call(201, "POST", "/api/v1/telegram/account/codes", "", who))
		if got := state(who); got != "1 1 2" {
			t.Fatalf("before, %s: %s", who, got)
		}
		return code
	}
	fill("owner", 11)
	code := fill("maintainer", 12)

	// A person changes the password: whoever had the session keeps neither the bot nor a code.
	w.call(200, "POST", "/api/v1/auth/password", `{"currentPassword":"`+ownerPassword+`","newPassword":"another long password 42"}`, "maintainer")
	if got := state("maintainer"); got != "0 0 0" {
		t.Fatalf("after the password change: %s", got)
	}
	if out := w.say(private(12, "/start "+code)); !strings.Contains(out, "wrong, used or expired") {
		t.Fatalf("a code from before the change: %s", out)
	}
	if out := w.say(private(12, "/incidents")); !strings.Contains(out, "not linked") {
		t.Fatalf("the bot after the change: %s", out)
	}
	if got := state("owner"); got != "1 1 2" {
		t.Fatalf("another person: %s", got)
	}

	// The same function ends the sessions for a reset, a sign-out by an admin and a disabled account.
	if got := w.one(`SELECT (auth_revoke_user_sessions($1) > 0)::text || ' ' || coalesce(current_setting('app.tenant_id', true), '')`, w.userIDs["owner"]); got != "true " {
		t.Fatalf("revoke: %q", got)
	}
	if got := state("owner"); got != "0 0 0" {
		t.Fatalf("after the revoke: %s", got)
	}
}

// One update counts once against the limit, and a request over the limit gets one answer.
func TestIntegrationTelegramRequestLimit(t *testing.T) {
	w := newBotWorld(t, "tglimit")
	w.setBot(botToken)
	w.link("member", 21) // the first request
	for n := range 28 {
		if out := w.say(private(21, "/incidents")); out == "" || strings.Contains(out, "Too many requests") {
			t.Fatalf("request %d: %s", n+2, out)
		}
	}
	// The last request of the minute fails twice in the database and is still answered.
	pgtest.MustExec(t, w.admin, `ALTER TABLE telegram_accounts RENAME TO away`)
	tries := 0
	w.read.Wait = func(context.Context, time.Duration) {
		if tries++; tries == 2 {
			pgtest.MustExec(t, w.admin, `ALTER TABLE away RENAME TO telegram_accounts`)
		}
	}
	if out := w.say(private(21, "/incidents")); tries != 2 || out == "" || strings.Contains(out, "Too many") || strings.Contains(out, "could not") {
		t.Fatalf("after %d errors: %q", tries, out)
	}
	if out := w.say(private(21, "/incidents"), pressed(21, "a:x:y")); strings.Count(out, "Too many requests") != 1 || strings.Contains(out, "\n") {
		t.Fatalf("over the limit: %q", out)
	}
	w.clk.Advance(time.Minute)
	// The talk of a group and the commands of its other bots are no requests.
	for range 32 {
		if out := w.say(inGroup(21, "hello"), inGroup(21, "/roll")); out != "" {
			t.Fatalf("group talk: %s", out)
		}
	}
	if out := w.say(private(21, "/incidents")); out == "" || strings.Contains(out, "Too many") {
		t.Fatalf("the next minute: %q", out)
	}
}

// An admin action locks the user and then ends the codes; a link in progress waits for it.
func TestIntegrationTelegramLinkDuringRevoke(t *testing.T) {
	w := newBotWorld(t, "tgrace")
	w.setBot(botToken)
	ctx := context.Background()
	code := codeOf(t, w.call(201, "POST", "/api/v1/telegram/account/codes", "", "maintainer"))
	tx, err := w.env.AdminConn(t).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	user := w.userIDs["maintainer"]
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, user); err != nil {
		t.Fatal(err)
	}
	answer := make(chan string, 1)
	go func() { answer <- w.say(private(12, "/start "+code)) }()
	time.Sleep(300 * time.Millisecond)
	if _, err := tx.Exec(ctx, `SELECT auth_revoke_user_sessions($1)`, user); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if out := <-answer; !strings.Contains(out, "wrong, used or expired") {
		t.Fatalf("link: %s", out)
	}
}
