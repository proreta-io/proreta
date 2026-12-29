package api_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/incidents/machine"
	"github.com/proreta-io/proreta/backend/internal/pages/plan"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// autoWorld feeds check results as the worker does, and can put a rule in place of the setting.
type autoWorld struct {
	*botWorld
	pool *db.Pool
	inc  *incidents.Service
	// rule answers for the next incidents; nil reads the setting.
	rule plan.Rule
	at   time.Time
}

func newAutoWorld(t *testing.T, name string) *autoWorld {
	t.Helper()
	w := &autoWorld{botWorld: newBotWorld(t, name), at: time.Now().Add(-time.Hour)}
	w.setBot(botToken)
	w.pool = w.env.Pool(t, w.env.WorkerURL, 6)
	w.inc = incidents.NewService(scheduler.New()).WithPageRule(func(ctx context.Context, tx pgx.Tx, in plan.Incident) (*plan.Page, error) {
		if w.rule == nil {
			return plan.Decide(ctx, tx, in)
		}
		return w.rule(ctx, tx, in)
	})
	return w
}

func pageAfter(schedule string, delay time.Duration) plan.Rule {
	return func(context.Context, pgx.Tx, plan.Incident) (*plan.Page, error) {
		return &plan.Page{ScheduleID: uuid.MustParse(schedule), Delay: delay}, nil
	}
}

func (w *autoWorld) monitor(name string) string {
	w.t.Helper()
	return w.call(201, "POST", "/api/v1/monitors",
		`{"type":"http","projectId":"`+w.alpha+`","name":"`+name+`","http":{"url":"https://shop.example.com/","failureThreshold":1}}`, "owner").body["id"].(string)
}

func (w *autoWorld) check(monitor string, ok bool) error {
	w.at = w.at.Add(time.Second)
	res := machine.Result{OK: ok, CheckedAt: w.at}
	if !ok {
		res.ErrorKind = "timeout"
	}
	tenant := uuid.MustParse(w.one(`SELECT tenant_id::text FROM monitors WHERE id = $1`, monitor))
	location := uuid.MustParse(w.one(`SELECT location_id::text FROM monitor_locations WHERE monitor_id = $1`, monitor))
	return db.WithTenantTx(context.Background(), w.pool, tenant, func(tx pgx.Tx) error {
		_, err := w.inc.ApplyResult(context.Background(), tx, incidents.ResultInput{TenantID: tenant, MonitorID: uuid.MustParse(monitor), LocationID: location, Result: res, Now: time.Now()})
		return err
	})
}

func (w *autoWorld) down(monitors ...string) {
	w.t.Helper()
	for _, m := range monitors {
		if err := w.check(m, false); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *autoWorld) up(monitors ...string) {
	w.t.Helper()
	for _, m := range monitors {
		if err := w.check(m, true); err != nil {
			w.t.Fatal(err)
		}
	}
}

// pass lets time pass for plans and pages.
func (w *autoWorld) pass(d string) {
	w.later(d)
	pgtest.MustExec(w.t, w.admin, `UPDATE page_plans SET due_at = due_at - interval '`+d+`'`)
}

func (w *autoWorld) current(monitor string) string {
	w.t.Helper()
	return w.one(`SELECT current_incident_id::text FROM monitor_state WHERE monitor_id = $1`, monitor)
}

const (
	planCount = `SELECT count(*)::text FROM page_plans`
	lastPage  = `SELECT state || ' ' || coalesce(detail, '') || ' ' || attempts FROM pages ORDER BY created_at DESC, id DESC LIMIT 1`
)

func (w *autoWorld) want(what, sql, want string) {
	w.t.Helper()
	if got := w.one(sql); got != want {
		w.t.Fatalf("%s: got %q, want %q\n%s", what, got, want, w.logs.String()[max(0, len(w.logs.String())-1500):])
	}
}

func TestIntegrationAutomaticPage(t *testing.T) {
	w := newAutoWorld(t, "autopage")
	w.link("maintainer", 52)
	onCall := w.userIDs["maintainer"]
	schedule := w.schedule("Night", []string{w.alpha}, onCall)
	a, b, c := w.monitor("Shop <a>"), w.monitor("Shop b"), w.monitor("Shop c")

	// The page of a new schedule is off.
	w.down(a)
	w.want("no setting", planCount, "0")
	w.up(a)
	pgtest.MustExec(t, w.admin, `INSERT INTO incident_settings (tenant_id, reopen_window_minutes) SELECT id, 0 FROM tenants ON CONFLICT (tenant_id) DO UPDATE SET reopen_window_minutes = 0`)

	// The incident and its plan are one transaction.
	w.rule = func(context.Context, pgx.Tx, plan.Incident) (*plan.Page, error) { return nil, errors.New("broken") }
	if err := w.check(a, false); err == nil {
		t.Fatal("a broken rule lost the page in silence")
	}
	w.want("rolled back", `SELECT count(*)::text FROM incidents WHERE resolved_at IS NULL`, "0")

	// A recovery or an acknowledge before the delay ends: no page.
	w.rule = pageAfter(schedule, 5*time.Minute)
	w.down(a, b)
	w.pass("4 minutes")
	if sent := w.work(); len(sent) != 0 {
		t.Fatalf("before the delay: %v", sent)
	}
	w.up(a)
	w.call(200, "POST", "/api/v1/incidents/"+w.current(b)+"/acknowledge", "", "aMember")
	w.pass("2 minutes")
	if sent := w.work(); len(sent) != 0 {
		t.Fatalf("over before the delay: %v", sent)
	}
	w.want("no page", `SELECT count(*)::text FROM pages`, "0")
	w.want("plans dropped", planCount, "0")
	w.up(b)

	// Notifications off: no plan; turned off during the delay: no page.
	pgtest.MustExec(t, w.admin, `UPDATE monitors SET notifications_enabled = false WHERE id = '`+a+`'`)
	w.down(a, b)
	w.want("one plan", planCount, "1")
	pgtest.MustExec(t, w.admin, `UPDATE monitors SET notifications_enabled = false WHERE id = '`+b+`'`)
	w.pass("6 minutes")
	w.work()
	w.want("notifications off", `SELECT count(*)::text FROM pages`, "0")
	pgtest.MustExec(t, w.admin, `UPDATE monitors SET notifications_enabled = true`)
	w.up(a, b)

	// The first message shows everything that is down, the next one what is new.
	w.down(a)
	w.pass("3 minutes")
	w.down(b)
	w.pass("3 minutes")
	sent := w.work()
	text := textOf(sent["52"])
	if len(sent) != 1 || !strings.Contains(text, "2 monitors are down") || !strings.Contains(text, "Shop &lt;a&gt;") || !strings.Contains(text, "Shop b") {
		t.Fatalf("first message: %v", sent)
	}
	w.want("no plans left", planCount, "0")
	w.down(c)
	w.pass("6 minutes")
	first := buttonOf(sent["52"])
	w.up(a) // one recovery does not end the page
	sent = w.work()
	if text = textOf(sent["52"]); strings.Contains(text, "&lt;a&gt;") || !strings.Contains(text, "Shop b") || !strings.Contains(text, "Shop c") {
		t.Fatalf("second message: %v", sent)
	}
	const stale = `SELECT count(*)::text FROM telegram_take_stale_buttons(100)`
	w.want("the buttons stay while something is down", stale, "0")
	w.want("one page", `SELECT count(*)::text FROM pages`, "1")
	w.want("one page event", `SELECT count(*)::text FROM incident_events WHERE kind = 'paged' AND actor_user_id IS NULL`, "3")

	// /page about a listed incident starts nothing.
	w.link("aMember", 51)
	cmd := command(51, 10, "/page Shop", time.Now())
	_, buttons := w.buttonsAfter(cmd)
	var press string
	for label, data := range buttons {
		if strings.HasPrefix(label, "About: ") {
			press = data
		}
	}
	if out := w.say(answerTo(cmd, press)); !strings.Contains(out, "already paged") {
		t.Fatalf("a second page: %v %s", buttons, out)
	}

	// The button of the first message still works and acknowledges both.
	ib, ic := w.current(b), w.current(c)
	if out := w.say(privatePress(52, first)); !strings.Contains(out, "You acknowledged the page and its 2 incidents") {
		t.Fatalf("answer: %s", out)
	}
	for _, id := range []string{ib, ic} {
		if got := w.acknowledgedBy(id); got != "1 "+onCall {
			t.Fatalf("acknowledged: %s", got)
		}
	}
	// Nothing follows, also after a restart and much later.
	w.pass("3 hours")
	if sent = w.work(); len(sent) != 0 {
		t.Fatalf("after the answer: %v", sent)
	}
	w.want("answered", lastPage, "acknowledged  2")
	w.want("the buttons go", stale, "2")
	w.up(b, c)

	// An answer covers only what a message showed.
	w.down(a)
	w.pass("6 minutes")
	first = buttonOf(w.work()["52"])
	w.down(b)
	if out := w.say(privatePress(52, first)); !strings.Contains(out, "You acknowledged the page. You acknowledged the incident") {
		t.Fatalf("answer: %s", out)
	}
	if got := w.acknowledgedBy(w.current(b)); got != "0 " {
		t.Fatalf("acknowledged an incident that no message showed: %s", got)
	}
	w.pass("6 minutes")
	if sent = w.work(); !strings.Contains(textOf(sent["52"]), "A monitor is down") || !strings.Contains(textOf(sent["52"]), "Shop b") {
		t.Fatalf("the next page: %v", sent)
	}
	// Everything recovers: the page ends.
	w.up(a, b)
	if sent = w.work(); len(sent) != 0 {
		t.Fatalf("after the recovery: %v", sent)
	}
	w.want("recovered", lastPage, "cancelled incident_resolved 1")

	// Three messages without an answer; the same incident pages nobody again. A late answer counts.
	w.down(a)
	for i := range 3 {
		w.pass("6 minutes")
		if sent = w.work(); sent["52"] == nil {
			t.Fatalf("message %d: %v", i+1, sent)
		}
		first = buttonOf(sent["52"])
	}
	w.pass("2 minutes")
	w.work()
	w.want("no answer", lastPage, "no_answer  3")
	w.pass("1 hour")
	if sent = w.work(); len(sent) != 0 {
		t.Fatalf("after no answer: %v", sent)
	}
	w.one(stale) // those of the earlier pages
	w.want("a late answer is possible", `SELECT count(*)::text FROM telegram_messages m JOIN pages p ON p.id = m.page_id WHERE m.has_button AND p.state = 'no_answer'`, "3")
	if out := w.say(privatePress(52, first)); !strings.Contains(out, "You acknowledged the page") {
		t.Fatalf("late answer: %s", out)
	}
	w.up(a)

	// Nobody on call: a trace in the timeline, no message.
	pgtest.MustExec(t, w.admin, `UPDATE on_call_rotations SET shifts = '[]'`)
	w.down(a)
	w.pass("6 minutes")
	if sent = w.work(); len(sent) != 0 {
		t.Fatalf("nobody on call: %v", sent)
	}
	w.want("nobody on call", lastPage, "failed nobody_on_call 0")
	w.want("trace", `SELECT count(*)::text FROM incident_events WHERE kind = 'page_ended' AND data ->> 'reason' = 'nobody_on_call'`, "1")
	w.noSecrets()
}

// A failure of many monitors at the moment when several jobs processes run: one page, one message.
func TestIntegrationAutomaticPageManyMonitors(t *testing.T) {
	w := newAutoWorld(t, "autopagemany")
	w.link("maintainer", 52)
	w.rule = pageAfter(w.schedule("Night", []string{w.alpha}, w.userIDs["maintainer"]), 5*time.Minute)
	var all []string
	for i := range 25 {
		all = append(all, w.monitor(fmt.Sprintf("Shop %02d", i)))
	}
	w.down(all...)
	w.pass("6 minutes")
	w.tg.take("sendMessage")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { w.pager.RunOnce(context.Background()) })
	}
	wg.Wait()
	w.pager.RunOnce(context.Background())
	sent := w.tg.take("sendMessage")
	if len(sent) != 1 || !strings.Contains(textOf(sent[0]), "25 monitors are down") || !strings.Contains(textOf(sent[0]), "and 15 more") {
		t.Fatalf("messages: %v", sent)
	}
	w.want("one page", `SELECT (SELECT count(*) FROM pages) || ' ' || (SELECT count(*) FROM page_incidents)`, "1 25")

	// jobs dies with the page in hand and comes back after an hour: the page goes on.
	w.pass("2 minutes")
	pgtest.MustExec(t, w.admin, `SELECT * FROM claim_pages(10)`)
	w.pass("1 hour")
	if got := w.work(); len(got) != 0 {
		t.Fatalf("the lease is still held: %v", got)
	}
	pgtest.MustExec(t, w.admin, `UPDATE pages SET lease_until = now() - interval '1 second' WHERE lease_until IS NOT NULL`)
	got := w.work()
	if !strings.Contains(textOf(got["52"]), "25 monitors are down") {
		t.Fatalf("after the restart: %v", got)
	}
	if out := w.say(privatePress(52, buttonOf(got["52"]))); !strings.Contains(out, "its 25 incidents") {
		t.Fatalf("answer: %s", out)
	}
	w.want("all acknowledged", `SELECT count(*)::text FROM incidents WHERE resolved_at IS NULL AND acknowledged_at IS NULL`, "0")

	// jobs was off when the delay ended, and Telegram refuses for ten minutes after that.
	w.up(all...)
	w.down(all[0])
	w.pass("2 hours")
	down := `{"ok":false,"error_code":502,"description":"Bad Gateway"}`
	for range 2 {
		w.tg.failNext("sendMessage", down)
		w.work()
		w.pass("6 minutes")
	}
	if got = w.work(); !strings.Contains(textOf(got["52"]), "A monitor is down") {
		t.Fatalf("after the outage: %v", got)
	}

	// A manual page about an incident holds its automatic page back.
	w.up(all[0])
	w.work()
	w.link("aMember", 51)
	w.down(all[1])
	cmd := command(51, 20, "/page Shop", time.Now())
	_, buttons := w.buttonsAfter(cmd)
	for label, data := range buttons {
		if strings.HasPrefix(label, "About: ") {
			if out := w.say(answerTo(cmd, data)); !strings.Contains(out, "Paging") {
				t.Fatalf("manual page: %s", out)
			}
		}
	}
	pgtest.MustExec(t, w.admin, `UPDATE page_plans SET due_at = now()`)
	w.pager.RunOnce(context.Background())
	w.want("only the manual page runs", `SELECT string_agg(origin, ',') FROM pages WHERE state IN ('waiting', 'active')`, "manual")
	w.want("the plan waits", planCount, "1")

	// A suspended organization pages nobody.
	pgtest.MustExec(t, w.admin, `UPDATE tenants SET status = 'suspended'`)
	w.work() // ends the manual page
	w.work()
	w.want("suspended", planCount, "0")
}

// What happens to the incidents of a running page: reopened, merged, deleted.
func TestIntegrationAutomaticPageChangedIncidents(t *testing.T) {
	w := newAutoWorld(t, "autopagechange")
	w.link("maintainer", 52)
	w.link("aMember", 51)
	w.rule = pageAfter(w.schedule("Night", []string{w.alpha}, w.userIDs["maintainer"]), 5*time.Minute)
	a, b := w.monitor("Shop a"), w.monitor("Shop b")
	const unacknowledged = `SELECT count(*)::text FROM incidents WHERE resolved_at IS NULL AND acknowledged_at IS NULL AND merged_into_id IS NULL`

	// An incident that opens again is a new outage: the button of the first message does not cover it.
	w.down(a, b)
	w.pass("6 minutes")
	first := buttonOf(w.work()["52"])
	again := w.current(a)
	w.up(a)
	w.down(a)
	if w.current(a) != again {
		t.Fatal("the incident did not open again")
	}
	if out := w.say(privatePress(52, first)); !strings.Contains(out, "You acknowledged the page. You acknowledged the incident") {
		t.Fatalf("answer: %s", out)
	}
	if out := w.say(privatePress(52, first)); !strings.Contains(out, "Nothing on it is open") {
		t.Fatalf("second press: %s", out)
	}
	w.want("the new outage waits", unacknowledged, "1")
	w.pass("6 minutes")
	if sent := w.work(); !strings.Contains(textOf(sent["52"]), "Shop a") {
		t.Fatalf("the new outage pages nobody: %v", sent)
	}
	// Ended pages leave the work index of jobs.
	w.up(a, b)
	w.work()
	w.want("work index", `SELECT count(*)::text FROM pages WHERE reported_state <> state`, "0")

	// The incident is merged, and the one that is left becomes restricted with a new title.
	pgtest.MustExec(t, w.admin, `UPDATE incident_settings SET reopen_window_minutes = 0`, `INSERT INTO incident_settings (tenant_id, reopen_window_minutes) SELECT id, 0 FROM tenants ON CONFLICT DO NOTHING`)
	w.down(a, b)
	w.pass("6 minutes")
	w.work()
	target := w.call(201, "POST", "/api/v1/projects/"+w.alpha+"/incidents", `{"title":"Shop outage","severity":"sev2"}`, "owner").body["id"].(string)
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET status = 'open', acknowledged_at = NULL WHERE id = '`+target+`'`)
	w.call(200, "POST", "/api/v1/incidents/"+w.current(a)+"/merge", `{"intoId":"`+target+`"}`, "owner")
	cmd := command(51, 30, "/page Shop", time.Now())
	_, buttons := w.buttonsAfter(cmd)
	if out := w.say(answerTo(cmd, buttons["About: Shop outage"])); !strings.Contains(out, "already paged") {
		t.Fatalf("a second page about the merged incident: %v %s", buttons, out)
	}
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET title = 'SECRET breach', visibility = 'restricted' WHERE id = '`+target+`'`)
	w.pass("2 minutes")
	sent := w.work()
	if text := textOf(sent["52"]); !strings.Contains(text, "2 monitors are down") || !strings.Contains(text, "Shop a") || strings.Contains(text, "SECRET") || strings.Contains(text, target) {
		t.Fatalf("restricted: %v", sent)
	}
	if out := w.say(privatePress(52, buttonOf(sent["52"]))); !strings.Contains(out, "but not 1 of its 2 incidents") || strings.Contains(out, "SECRET") {
		t.Fatalf("answer: %s", out)
	}
	w.want("the restricted one stays", unacknowledged, "1")
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET status = 'resolved', resolved_at = now(), resolve_reason = 'recovered' WHERE id = '`+target+`'`)
	w.up(a, b)
	w.work()

	// The first incident is deleted: the page goes on about the others, with its button.
	w.down(a, b)
	w.pass("6 minutes")
	w.work()
	page := w.one(`SELECT id::text FROM pages WHERE state = 'active'`)
	gone := w.one(`SELECT incident_id::text FROM pages WHERE id = $1`, page)
	other := b
	if w.current(b) == gone {
		w.up(b)
		other = a
	} else {
		w.up(a)
	}
	w.call(204, "DELETE", "/api/v1/incidents/"+gone, "", "owner")
	if got := w.one(`SELECT p.state || ' ' || (p.incident_id = $2)::text || ' ' || (SELECT count(*) FROM telegram_messages m WHERE m.page_id = p.id AND m.has_button AND m.incident_id = p.incident_id)
		FROM pages p WHERE p.id = $1`, page, w.current(other)); got != "active true 1" {
		t.Fatalf("after the delete: %s", got)
	}
	w.pass("2 minutes")
	if sent = w.work(); !strings.Contains(textOf(sent["52"]), "Message 2 of 3") {
		t.Fatalf("after the delete: %v", sent)
	}
}

// A page that cannot start does not keep the plans of others back.
func TestIntegrationAutomaticPagePostponed(t *testing.T) {
	w := newAutoWorld(t, "autopagewait")
	w.link("maintainer", 52)
	schedule := w.schedule("Night", []string{w.alpha}, w.userIDs["maintainer"])
	w.rule = pageAfter(schedule, 5*time.Minute)
	w.down(w.monitor("Shop"))
	w.pass("6 minutes")
	pgtest.MustExec(t, w.admin, `ALTER TABLE on_call_rotations RENAME TO away`)
	w.work()
	w.want("not started", `SELECT count(*)::text FROM pages`, "0")
	w.want("postponed", `SELECT count(*)::text FROM page_plans WHERE due_at > now() + interval '50 seconds'`, "1")
	w.want("nothing is due", `SELECT count(*)::text FROM due_page_plans(10)`, "0")
}

// Incidents that open while a page runs: with its last message, and with a manual page during the send.
func TestIntegrationAutomaticPageLateIncidents(t *testing.T) {
	w := newAutoWorld(t, "autopagelate")
	w.link("maintainer", 52)
	w.rule = pageAfter(w.schedule("Night", []string{w.alpha}, w.userIDs["maintainer"]), 5*time.Minute)
	a, b, c := w.monitor("Shop a"), w.monitor("Shop b"), w.monitor("Shop c")

	w.down(a)
	w.pass("6 minutes")
	w.work()
	// /page about c is stored while the second message leaves.
	w.down(c)
	pgtest.MustExec(t, w.admin, `CREATE FUNCTION manual_meanwhile() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$ BEGIN
			INSERT INTO pages (tenant_id, id, key, origin, method, incident_id, incident_acknowledged, person_id, caller_id, reason)
			SELECT NEW.tenant_id, gen_random_uuid(), 'meanwhile', 'manual', 'telegram', '`+w.current(c)+`', false, NEW.person_id, '`+w.userIDs["owner"]+`', 'x';
			RETURN NULL; END $$`,
		`CREATE TRIGGER manual_meanwhile AFTER UPDATE OF attempts ON pages FOR EACH ROW WHEN (NEW.origin = 'automatic' AND NEW.attempts = 2) EXECUTE FUNCTION manual_meanwhile()`)
	w.pass("2 minutes")
	w.tg.take("sendMessage")
	w.pager.RunOnce(context.Background())
	w.want("only the manual page has it", `SELECT (SELECT count(*) FROM page_incidents WHERE incident_id = '`+w.current(c)+`') || ' ' || (SELECT count(*) FROM page_plans)`, "0 1")
	pgtest.MustExec(t, w.admin, `DROP TRIGGER manual_meanwhile ON pages`, `UPDATE pages SET state = 'failed', reported_state = 'failed', ended_at = now() WHERE origin = 'manual'`)
	w.up(c)

	// The last message shows nothing new; what is new gets a page of its own with all its messages.
	w.down(b)
	w.pass("2 minutes")
	if text := textOf(w.work()["52"]); !strings.Contains(text, "Message 3 of 3") || strings.Contains(text, "Shop b") {
		t.Fatalf("last message: %s", text)
	}
	w.pass("5 minutes")
	w.work() // ends the page
	for i := range 3 {
		text := textOf(w.work()["52"])
		if !strings.Contains(text, "A monitor is down") || !strings.Contains(text, "Shop b") {
			t.Fatalf("message %d about the new one: %s", i+1, text)
		}
		w.pass("2 minutes")
	}
}

// Which schedule an incident pages: the main one for every project, or the one of the project.
func TestIntegrationAutomaticPageSetting(t *testing.T) {
	w := newAutoWorld(t, "autopagesetting")
	pgtest.MustExec(t, w.admin, `INSERT INTO incident_settings (tenant_id, reopen_window_minutes) SELECT id, 0 FROM tenants ON CONFLICT (tenant_id) DO UPDATE SET reopen_window_minutes = 0`)
	ops, team := w.schedule("Operations", nil, w.userIDs["maintainer"]), w.schedule("Team", []string{w.alpha}, w.userIDs["member"])
	patch := func(want int, schedule, body, who string) response {
		t.Helper()
		return w.call(want, "PATCH", onCallPath+"/"+schedule, body, who)
	}
	monitor := func(project string) string {
		return w.call(201, "POST", "/api/v1/monitors",
			`{"type":"http","projectId":"`+project+`","name":"M","http":{"url":"https://shop.example.com/","failureThreshold":1}}`, "owner").body["id"].(string)
	}
	a, b := monitor(w.alpha), monitor(w.beta)
	// planned is the schedule and the delay in minutes that a failure of the monitor plans, "" for none.
	planned := func(m string) string {
		t.Helper()
		w.down(m)
		got := w.one(`SELECT coalesce((SELECT schedule_id || ' ' || round(extract(epoch FROM due_at - now()) / 60) FROM page_plans), '')`)
		w.up(m)
		pgtest.MustExec(t, w.admin, `DELETE FROM page_plans`)
		return got
	}
	want := func(what, wantA, wantB string) {
		t.Helper()
		if gotA, gotB := planned(a), planned(b); gotA != wantA || gotB != wantB {
			t.Fatalf("%s: alpha %q, beta %q, want %q and %q", what, gotA, gotB, wantA, wantB)
		}
	}
	const on = `{"automaticPage":{"enabled":true,"delayMinutes":7}}`

	want("off by default", "", "")
	patch(403, team, on, "member")
	if r := patch(200, team, on, "maintainer"); r.body["main"] != false || !strings.Contains(r.raw, `"automaticPage":{"delayMinutes":7,"enabled":true}`) {
		t.Fatalf("setting: %s", r.raw)
	}
	want("no main schedule", team+" 7", "")

	// The main schedule decides for all projects, also when its page is off.
	patch(200, ops, `{"main":true}`, "maintainer")
	want("main with the page off", "", "")
	patch(200, ops, `{"automaticPage":{"enabled":true,"delayMinutes":0}}`, "maintainer")
	want("main", ops+" 0", ops+" 0")

	// A monitor that does not page, and a plan without the feature.
	w.call(200, "PATCH", "/api/v1/monitors/"+a, `{"pageOnCall":false}`, "owner")
	want("monitor off", "", ops+" 0")
	w.call(200, "PATCH", "/api/v1/monitors/"+a, `{"pageOnCall":true}`, "owner")
	pgtest.MustExec(t, w.admin, `UPDATE plans SET features = '{}'`)
	want("no feature", "", "")
	patch(403, team, on, "maintainer")
	patch(200, team, `{"automaticPage":{"enabled":false,"delayMinutes":7}}`, "maintainer")
	pgtest.MustExec(t, w.admin, `UPDATE plans SET features = '{incident_management}'`)

	// Another main schedule takes the place, and the main one cannot be deleted.
	patch(200, team, `{"main":true,"automaticPage":{"enabled":true,"delayMinutes":9}}`, "maintainer")
	w.want("one main", `SELECT string_agg(id::text, ',') FROM on_call_schedules WHERE main`, team)
	w.want("audit", `SELECT count(*)::text FROM audit_log WHERE action = 'on_call.schedule_updated' AND metadata ->> 'previousMainScheduleId' = '`+ops+`'`, "1")
	want("another main", team+" 9", team+" 9")
	pgtest.MustExec(t, w.admin, `DELETE FROM on_call_projects`)
	w.call(409, "DELETE", onCallPath+"/"+team, "", "maintainer")
	patch(200, team, `{"main":false}`, "maintainer")
	want("no main again", "", "")
	w.call(204, "DELETE", onCallPath+"/"+team, "", "maintainer")
}
