package api_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// command is a private message with its own id; ask presses a button of the bot's answer to it.
func command(id, msg int64, text string, at time.Time) map[string]any {
	u := private(id, text)
	m := u["message"].(map[string]any)
	m["message_id"], m["date"] = msg, at.Unix()
	return u
}

func answerTo(cmd map[string]any, data string) map[string]any {
	c := cmd["message"].(map[string]any)
	id := c["from"].(map[string]any)["id"].(int64)
	return map[string]any{"callback_query": map[string]any{"id": "press", "from": from(id), "data": data,
		"message": map[string]any{"message_id": 88, "chat": c["chat"], "reply_to_message": c}}}
}

func privatePress(id int64, data string) map[string]any {
	return map[string]any{"callback_query": map[string]any{"id": "press", "from": from(id), "data": data,
		"message": map[string]any{"message_id": 89, "chat": map[string]any{"id": id, "type": "private"}}}}
}

// buttonsAfter sends an update and returns the texts of the answers and the buttons by their labels.
func (w *botWorld) buttonsAfter(u map[string]any) (string, map[string]string) {
	w.t.Helper()
	w.tg.take("sendMessage")
	w.tg.take("answerCallbackQuery")
	w.tg.push("7001", u)
	w.read.Step(context.Background())
	text, buttons := "", map[string]string{}
	for _, m := range w.tg.take("sendMessage") {
		text += m["text"].(string) + "\n"
		markup, _ := m["reply_markup"].(map[string]any)
		rows, _ := markup["inline_keyboard"].([]any)
		for _, r := range rows {
			b := r.([]any)[0].(map[string]any)
			data := b["callback_data"].(string)
			if len(data) > 64 {
				w.t.Fatalf("button data of %d bytes", len(data))
			}
			buttons[b["text"].(string)] = data
		}
	}
	for _, m := range w.tg.take("answerCallbackQuery") {
		text += m["text"].(string)
	}
	return text, buttons
}

// work runs the pager once and returns the messages by chat.
func (w *botWorld) work() map[string]map[string]any {
	w.t.Helper()
	w.tg.take("sendMessage")
	w.pager.RunOnce(context.Background())
	out := map[string]map[string]any{}
	for _, m := range w.tg.take("sendMessage") {
		chat := m["chat_id"].(string)
		if out[chat] != nil {
			w.t.Fatalf("two messages for %s: %v", chat, m)
		}
		out[chat] = m
	}
	return out
}

func textOf(m map[string]any) string {
	s, _ := m["text"].(string)
	return s
}

// later moves the pages back in time.
func (w *botWorld) later(d string) {
	pgtest.MustExec(w.t, w.admin, `UPDATE pages SET created_at = created_at - interval '`+d+`', next_at = next_at - interval '`+d+`', report_at = report_at - interval '`+d+`', ended_at = ended_at - interval '`+d+`'`)
}

func (w *botWorld) schedule(name string, projects []string, people ...string) string {
	w.t.Helper()
	id := w.call(http.StatusCreated, http.MethodPost, onCallPath, `{"name":"`+name+`","rotation":`+onCallRotation(people...)+`}`, "maintainer").body["id"].(string)
	// A schedule starts at the next full minute.
	pgtest.MustExec(w.t, w.admin, `UPDATE on_call_rotations SET starts_at = starts_at - interval '1 day' WHERE schedule_id = '`+id+`'`)
	for _, p := range projects {
		pgtest.MustExec(w.t, w.admin, `INSERT INTO on_call_projects (tenant_id, project_id, schedule_id) SELECT tenant_id, '`+p+`', id FROM on_call_schedules WHERE id = '`+id+`'`)
	}
	return id
}

const pageStates = `SELECT coalesce(string_agg(state, ',' ORDER BY created_at, id), '') FROM pages`

func TestIntegrationTelegramPage(t *testing.T) {
	w := newBotWorld(t, "tgpage")
	w.setBot(botToken)
	w.link("aMember", 51)    // the caller
	w.link("maintainer", 52) // on call for Alpha
	w.link("aViewer", 53)
	onCall := w.userIDs["maintainer"]
	now := time.Now()

	// Nothing to page, and nobody who may.
	if out := w.say(command(51, 1, "/page Down", now)); !strings.Contains(out, "no project where you can page") {
		t.Fatalf("no schedule: %s", out)
	}
	if out := w.say(private(51, "/oncall")); !strings.Contains(out, "None of your projects") {
		t.Fatalf("no schedule: %s", out)
	}
	w.schedule("Night <ops>", []string{w.alpha}, onCall)
	w.schedule("Secret", []string{w.beta}, w.people["bMember"].id)
	out := w.say(private(51, "/oncall"))
	if !strings.Contains(out, "Night &lt;ops&gt; (Alpha): <b>Name p-maintainer</b>") || strings.Contains(out, "Secret") || strings.Contains(out, "bmember") {
		t.Fatalf("on call: %s", out)
	}
	for id, want := range map[int64]string{53: "no project where you can page", 99: "not linked"} {
		if out := w.say(command(id, 1, "/page Down", now)); !strings.Contains(out, want) {
			t.Fatalf("/page of %d: %s", id, out)
		}
	}
	if out := w.say(inGroup(51, "/page Down"), inGroup(51, "/oncall")); strings.Count(out, "private chat") != 2 {
		t.Fatalf("in a group: %s", out)
	}
	for text, want := range map[string]string{"/page": "Write what happened", "/page " + strings.Repeat("x", 501): "too long"} {
		if out := w.say(command(51, 1, text, now)); !strings.Contains(out, want) {
			t.Fatalf("%.20s: %s", text, out)
		}
	}
	if out := w.say(command(51, 1, "/page Down", now.Add(-6*time.Minute))); !strings.Contains(out, "too old") {
		t.Fatalf("an old command: %s", out)
	}

	// The question names the person. The press creates one incident and one page, whatever is pressed again.
	open := w.incident(w.alpha, "")
	secret := w.incident(w.alpha, `,"visibility":"restricted"`)
	cmd := command(51, 10, "/page Shop <down>", now)
	out, buttons := w.buttonsAfter(cmd)
	if !strings.Contains(out, "Name p-maintainer</b> is on call") || len(buttons) != 2 || buttons["About: Disk <full>"] == "" {
		t.Fatalf("question: %s %v", out, buttons)
	}
	fresh := buttons["Page about a new incident"]
	if out := w.say(answerTo(cmd, "e:"+strings.Split(fresh, ":")[1]+":"+strings.Split(buttonFor(t, w, secret), ":")[2])); !strings.Contains(out, "You cannot do this") {
		t.Fatalf("page about a restricted incident: %s", out)
	}
	// Somebody else, or a question without its command, starts nothing.
	forged := answerTo(cmd, fresh)
	forged["callback_query"].(map[string]any)["from"] = from(53)
	if out := w.say(forged, privatePress(51, fresh)); strings.Contains(out, "Paging") {
		t.Fatalf("forged: %s", out)
	}
	if got := w.one(pageStates); got != "" {
		t.Fatalf("pages: %s", got)
	}
	out = w.say(answerTo(cmd, fresh), answerTo(cmd, fresh), answerTo(cmd, buttons["About: Disk <full>"]))
	if strings.Count(out, "Paging <b>Name p-maintainer</b>") != 1 || strings.Count(out, "already started") != 2 {
		t.Fatalf("start: %s", out)
	}
	incident := w.one(`SELECT i.id::text FROM pages p JOIN incidents i ON i.id = p.incident_id WHERE i.title = 'Shop <down>' AND i.status = 'open' AND i.acknowledged_at IS NULL`)
	if got := w.one(`SELECT count(*)::text || ' ' || count(DISTINCT incident_id)::text FROM pages`); got != "1 1" {
		t.Fatalf("pages: %s", got)
	}

	// One message to the person, one to the caller; nothing more until it is time to repeat.
	sent := w.work()
	if m := sent["52"]; !strings.Contains(textOf(m), "Shop &lt;down&gt;") || !strings.Contains(textOf(m), "Name p-amember pages you") || !strings.HasPrefix(buttonOf(m), "p:") {
		t.Fatalf("page: %v", sent)
	}
	if !strings.Contains(textOf(sent["51"]), "Sent to <b>Name p-maintainer") {
		t.Fatalf("report: %v", sent)
	}
	answer := buttonOf(sent["52"])
	if sent = w.work(); len(sent) != 0 {
		t.Fatalf("again: %v", sent)
	}
	w.later("2 minutes")
	if sent = w.work(); len(sent) != 1 || !strings.Contains(textOf(sent["52"]), "Message 2 of 3") {
		t.Fatalf("repeat: %v", sent)
	}

	// Only the paged person answers.
	if out := w.say(privatePress(51, answer), privatePress(53, answer), privatePress(99, answer)); strings.Count(out, "not for you") != 2 || !strings.Contains(out, "not linked") {
		t.Fatalf("answers of others: %s", out)
	}
	out = w.say(privatePress(52, answer), privatePress(52, answer))
	if !strings.Contains(out, "You acknowledged the page. You acknowledged the incident.") || !strings.Contains(out, "This incident is already acknowledged") {
		t.Fatalf("answer: %s", out)
	}
	if got := w.acknowledgedBy(incident); got != "1 "+onCall {
		t.Fatalf("acknowledged: %s", got)
	}
	if sent = w.work(); len(sent) != 1 || !strings.Contains(textOf(sent["51"]), "acknowledged the page") {
		t.Fatalf("report of the answer: %v", sent)
	}
	w.later("20 minutes")
	if sent = w.work(); len(sent) != 0 {
		t.Fatalf("after the answer: %v", sent)
	}
	w.tg.take("editMessageReplyMarkup")
	w.bots.RunOnce(context.Background())
	if edits := w.tg.take("editMessageReplyMarkup"); len(edits) != 2 {
		t.Fatalf("buttons of the page: %v", edits)
	}
	if got := w.one(`SELECT string_agg(kind || ' ' || (data->>'userId'), ',' ORDER BY at, id) FROM incident_events WHERE kind IN ('paged', 'page_ended') AND incident_id = $1`, incident); got != "paged "+onCall+",page_ended "+onCall {
		t.Fatalf("timeline: %s", got)
	}
	if got := w.one(`SELECT string_agg(action || ' ' || (metadata->>'via'), ',' ORDER BY created_at, id) FROM audit_log WHERE action LIKE 'page.%'`); got != "page.created telegram,page.acknowledged telegram" {
		t.Fatalf("audit: %s", got)
	}

	// No answer: three messages, then the caller hears it. A second page about the incident waits for that.
	cmd = command(51, 11, "/page Disk", now)
	_, buttons = w.buttonsAfter(cmd)
	about := buttons["About: Disk <full>"]
	if out := w.say(answerTo(cmd, about)); !strings.Contains(out, "Paging") {
		t.Fatalf("existing incident: %s", out)
	}
	if out := w.say(answerTo(command(51, 12, "/page Disk again", now), about)); !strings.Contains(out, "already paged") {
		t.Fatalf("second page: %s", out)
	}
	for i := range 3 {
		if sent = w.work(); sent["52"] == nil {
			t.Fatalf("message %d: %v", i+1, sent)
		}
		answer = buttonOf(sent["52"])
		w.later("2 minutes")
	}
	if sent = w.work(); len(sent) != 1 || !strings.Contains(textOf(sent["51"]), "No answer</b> from <b>Name p-maintainer") || !strings.Contains(textOf(sent["51"]), "Messages sent: 3") {
		t.Fatalf("no answer: %v", sent)
	}
	// A late answer still counts, and the caller hears it, however late.
	w.later("3 hours")
	if out := w.say(privatePress(52, answer)); !strings.Contains(out, "You acknowledged the page") {
		t.Fatalf("late answer: %s", out)
	}
	if sent = w.work(); !strings.Contains(textOf(sent["51"]), "acknowledged the page") {
		t.Fatalf("report of the late answer: %v", sent)
	}
	if got := w.acknowledgedBy(open); got != "1 "+onCall {
		t.Fatalf("acknowledged: %s", got)
	}

	start := func(msg int64) string {
		t.Helper()
		c := command(51, msg, "/page Reason "+strconv.FormatInt(msg, 10), now)
		_, b := w.buttonsAfter(c)
		if out := w.say(answerTo(c, b["Page about a new incident"])); !strings.Contains(out, "Paging") {
			t.Fatalf("start %d: %s", msg, out)
		}
		return w.one(`SELECT id::text FROM incidents WHERE title = $1`, "Reason "+strconv.FormatInt(msg, 10))
	}
	state := func(incident string) string {
		return w.one(`SELECT state || ' ' || coalesce(detail, '') || ' ' || attempts FROM pages WHERE incident_id = $1`, incident)
	}

	w.clk.Advance(time.Minute) // past the limit of commands for one account

	// Somebody acknowledges, or resolves, in the web app.
	inc := start(20)
	w.work()
	w.call(200, "POST", "/api/v1/incidents/"+inc+"/acknowledge", "", "aMember")
	if sent = w.work(); !strings.Contains(textOf(sent["51"]), "Somebody acknowledged") || state(inc) != "acknowledged incident_acknowledged 1" {
		t.Fatalf("acknowledged elsewhere: %v %s", sent, state(inc))
	}
	inc = start(21)
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET status = 'resolved', resolved_at = now(), resolve_reason = 'recovered' WHERE id = '`+inc+`'`)
	if sent = w.work(); len(sent) != 1 || !strings.Contains(textOf(sent["51"]), "resolved") || state(inc) != "cancelled incident_resolved 0" {
		t.Fatalf("resolved: %v %s", sent, state(inc))
	}

	// 429 delays only the message; a blocked bot ends the page with its reason.
	inc = start(22)
	w.tg.failNext("sendMessage", `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":40}}`)
	w.work()
	if state(inc) != "waiting  0" {
		t.Fatalf("429: %s", state(inc))
	}
	w.later("41 seconds")
	if sent = w.work(); sent["52"] == nil || state(inc) != "active  1" {
		t.Fatalf("after 429: %v %s", sent, state(inc))
	}
	w.call(200, "POST", "/api/v1/incidents/"+inc+"/acknowledge", "", "aMember")
	w.work()
	inc = start(23)
	w.tg.failNext("sendMessage", `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`)
	if sent = w.work(); !strings.Contains(textOf(sent["51"]), "did not reach") || state(inc) != "failed bot_blocked 0" {
		t.Fatalf("blocked: %v %s", sent, state(inc))
	}
	// Telegram answers nothing for five minutes; a report that fails is sent later.
	inc = start(24)
	down := `{"ok":false,"error_code":502,"description":"Bad Gateway"}`
	w.tg.failNext("sendMessage", down)
	w.work()
	w.later("6 minutes")
	w.tg.failNext("sendMessage", down)
	w.work()
	if state(inc) != "failed not_sent 0" {
		t.Fatalf("outage: %s", state(inc))
	}
	w.later("1 minute")
	if sent = w.work(); !strings.Contains(textOf(sent["51"]), "did not reach") {
		t.Fatalf("late report: %v", sent)
	}

	// A jobs process that dies in the middle: the lease ends and the page goes out.
	inc = start(25)
	pgtest.MustExec(t, w.admin, `SELECT * FROM claim_pages(10)`)
	if sent = w.work(); len(sent) != 0 {
		t.Fatalf("two processes: %v", sent)
	}
	pgtest.MustExec(t, w.admin, `UPDATE pages SET lease_until = now() - interval '1 second' WHERE lease_until IS NOT NULL`)
	if sent = w.work(); sent["52"] == nil {
		t.Fatalf("after the lease: %v", sent)
	}
	// The person is removed between two messages.
	w.later("2 minutes")
	pgtest.MustExec(t, w.admin, `DELETE FROM memberships WHERE user_id = '`+onCall+`'`)
	if sent = w.work(); sent["52"] != nil || !strings.Contains(textOf(sent["51"]), "not an active member") || state(inc) != "failed not_member 1" {
		t.Fatalf("removed person: %v %s", sent, state(inc))
	}
	w.noSecrets()
}

// buttonFor is the acknowledge button of an incident, to take its encoded id from.
func buttonFor(t *testing.T, w *botWorld, incident string) string {
	t.Helper()
	return "a:x:" + strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(w.one(`SELECT encode(uuid_send($1::uuid), 'base64')`, incident)), "=")
}

func TestIntegrationTelegramPageProblems(t *testing.T) {
	w := newBotWorld(t, "tgpageproblem")
	w.setBot(botToken)
	w.link("owner", 61)
	maintainer, member := w.userIDs["maintainer"], w.userIDs["member"]
	alpha := w.schedule("A", []string{w.alpha}, member)
	now := time.Now()
	ask := func(msg int64) string { t.Helper(); return w.say(command(61, msg, "/page Down", now)) }

	if out := ask(1); !strings.Contains(out, "I page nobody") || !strings.Contains(out, "Name p-member") || !strings.Contains(out, "not linked a Telegram account") {
		t.Fatalf("not linked: %s", out)
	}
	w.link("member", 62)
	// The state is checked again when the button is pressed.
	cmd := command(61, 2, "/page Down", now)
	_, buttons := w.buttonsAfter(cmd)
	fresh := buttons["Page about a new incident"]
	if fresh == "" {
		t.Fatalf("buttons: %v", buttons)
	}
	pgtest.MustExec(t, w.admin, `DELETE FROM memberships WHERE user_id = '`+member+`'`)
	if out := w.say(answerTo(cmd, fresh)); !strings.Contains(out, "not active in the organization") {
		t.Fatalf("unavailable: %s", out)
	}
	if out := w.say(private(61, "/oncall")); !strings.Contains(out, "Name p-member") || !strings.Contains(out, "not active") {
		t.Fatalf("on call, unavailable: %s", out)
	}
	pgtest.MustExec(t, w.admin, `DELETE FROM on_call_projects WHERE schedule_id = '`+alpha+`'`)

	gap := w.call(201, "POST", onCallPath, `{"name":"Gap","rotation":{"timeZone":"UTC","shifts":[{"name":"S","start":"09:00","end":"09:00","days":[`+strconv.Itoa(int(now.Add(72*time.Hour).Weekday()+6)%7+1)+`],"turnDays":7,"firstDay":"2026-01-05","userIds":["`+maintainer+`"]}]}}`, "maintainer").body["id"].(string)
	pgtest.MustExec(t, w.admin, `INSERT INTO on_call_projects (tenant_id, project_id, schedule_id) SELECT tenant_id, '`+w.alpha+`', id FROM on_call_schedules WHERE id = '`+gap+`'`)
	if out := ask(3); !strings.Contains(out, "nobody is on call now") {
		t.Fatalf("gap: %s", out)
	}
	if out := w.say(private(61, "/oncall")); !strings.Contains(out, "<b>nobody</b>") {
		t.Fatalf("on call, gap: %s", out)
	}
	if got := w.one(`SELECT (SELECT count(*) FROM pages)::text || (SELECT count(*) FROM incidents)::text`); got != "00" {
		t.Fatalf("stored: %s", got)
	}
	pgtest.MustExec(t, w.admin, `DELETE FROM on_call_projects`)

	// Several projects and organizations: the bot asks, and each button stays in its organization.
	w.link("maintainer", 63)
	w.schedule("Mine", []string{w.alpha}, w.userIDs["owner"])
	w.schedule("Theirs", []string{w.beta}, maintainer)
	const second, sched = "01920000-0000-7000-8000-0000000000c1", "01920000-0000-7000-8000-0000000000c2"
	pgtest.MustExec(t, w.admin, `INSERT INTO tenants (id, slug, name) VALUES ('`+second+`', 'second', 'Second <org>')`,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+second+`', '`+w.userIDs["owner"]+`', 'owner'), ('`+second+`', '`+maintainer+`', 'viewer')`,
		`INSERT INTO on_call_schedules SELECT (jsonb_populate_record(s, '{"id":"`+sched+`","tenant_id":"`+second+`","name":"Other"}')).* FROM on_call_schedules s WHERE name = 'Theirs'`,
		`INSERT INTO on_call_rotations SELECT (jsonb_populate_record(r, jsonb_build_object('schedule_id', '`+sched+`', 'tenant_id', '`+second+`'))).* FROM on_call_rotations r JOIN on_call_schedules s ON s.id = r.schedule_id AND s.name = 'Theirs'`,
		`INSERT INTO on_call_projects (tenant_id, project_id, schedule_id) SELECT tenant_id, id, '`+sched+`' FROM projects WHERE tenant_id = '`+second+`'`)
	cmd = command(61, 4, "/page Down", now)
	out, buttons := w.buttonsAfter(cmd)
	if !strings.Contains(out, "Which project") || len(buttons) != 3 {
		t.Fatalf("several: %s %v", out, buttons)
	}
	var inSecond string
	for label, data := range buttons {
		switch {
		case strings.HasPrefix(label, "Alpha"):
			if out, _ := w.buttonsAfter(answerTo(cmd, data)); !strings.Contains(out, "on call yourself") {
				t.Fatalf("self: %s", out)
			}
		case strings.Contains(label, "(Second <org>)"):
			inSecond = data
		}
	}
	// The viewer of the second organization cannot page there, even with the button of somebody else.
	if out := w.say(answerTo(command(63, 5, "/page Down", now), strings.Replace(inSecond, "j:", "n:", 1))); !strings.Contains(out, "You cannot do this") {
		t.Fatalf("viewer: %s", out)
	}
	_, buttons = w.buttonsAfter(answerTo(cmd, inSecond))
	// An old question starts nothing.
	w.clk.Advance(16 * time.Minute)
	if out := w.say(answerTo(cmd, buttons["Page about a new incident"])); !strings.Contains(out, "too old") {
		t.Fatalf("late press: %s", out)
	}
	w.clk.Advance(-16 * time.Minute)
	if out := w.say(answerTo(cmd, buttons["Page about a new incident"])); !strings.Contains(out, "Paging <b>Name p-maintainer") {
		t.Fatalf("page in the second organization: %s", out)
	}
	if got := w.one(`SELECT string_agg(p.tenant_id::text || ' ' || i.tenant_id::text, ',') FROM pages p JOIN incidents i ON i.id = p.incident_id`); got != second+" "+second {
		t.Fatalf("organizations: %s", got)
	}
	sent := w.work()
	if !strings.Contains(textOf(sent["63"]), "Second &lt;org&gt;") {
		t.Fatalf("page: %v", sent)
	}
	// The person may only read incidents: the page is answered, the incident stays open.
	if out := w.say(privatePress(63, buttonOf(sent["63"]))); !strings.Contains(out, "You acknowledged the page, but not the incident.") {
		t.Fatalf("answer of a viewer: %s", out)
	}
	if got := w.one(pageStates); got != "acknowledged" {
		t.Fatalf("state: %s", got)
	}

	// One organization with many pages does not hold the page of another one.
	pgtest.MustExec(t, w.admin, `DELETE FROM pages`,
		`WITH i AS (INSERT INTO incidents (id, tenant_id, started_at, source, project_id, number, title) SELECT gen_random_uuid(), '`+second+`', now(), 'manual', p.id, 1000 + n, 'n' FROM generate_series(1, 30) n, projects p WHERE p.tenant_id = '`+second+`' RETURNING tenant_id, id)
		 INSERT INTO pages (tenant_id, id, key, origin, method, incident_id, incident_acknowledged, person_id, caller_id, reason, created_at)
		 SELECT tenant_id, id, id::text, 'manual', 'telegram', id, false, '`+maintainer+`', '`+w.userIDs["owner"]+`', 'noise', now() - interval '1 minute' FROM i`)
	own := w.incident(w.beta, "")
	pgtest.MustExec(t, w.admin, `INSERT INTO pages (tenant_id, id, key, origin, method, incident_id, incident_acknowledged, person_id, caller_id, reason)
		SELECT tenant_id, id, 'own', 'manual', 'telegram', id, false, '`+maintainer+`', '`+w.userIDs["owner"]+`', 'own' FROM incidents WHERE id = '`+own+`'`)
	w.pager.RunOnce(context.Background())
	if got := w.one(`SELECT state FROM pages WHERE key = 'own'`); got != "active" {
		t.Fatalf("the page of the other organization: %s", got)
	}
}

func TestIntegrationTelegramPageMergedAndSuspended(t *testing.T) {
	w := newBotWorld(t, "tgpagemerge")
	w.setBot(botToken)
	w.link("owner", 81)
	w.link("maintainer", 82)
	w.schedule("A", []string{w.alpha}, w.userIDs["maintainer"])
	org := w.call(201, "POST", "/api/v1/incidents", `{"title":"Org wide","severity":"sev2","projectIds":["`+w.alpha+`"]}`, "owner").body["id"].(string)
	first, second := w.incident(w.alpha, ""), w.incident(w.alpha, "")
	start := func(msg int64, incident string) {
		t.Helper()
		cmd := command(81, msg, "/page Down", time.Now())
		_, buttons := w.buttonsAfter(cmd)
		if buttons["About: Org wide"] != "" || len(buttons) < 2 {
			t.Fatalf("an incident without a project is offered (%s): %v", org, buttons)
		}
		data := "e:" + strings.Split(buttons["Page about a new incident"], ":")[1] + ":" + strings.Split(buttonFor(t, w, incident), ":")[2]
		if out := w.say(answerTo(cmd, data)); !strings.Contains(out, "Paging") {
			t.Fatalf("start: %s", out)
		}
	}

	// The page goes on after a merge, and the answer acknowledges the incident that is left.
	start(1, first)
	w.work()
	w.call(200, "POST", "/api/v1/incidents/"+first+"/merge", `{"intoId":"`+second+`"}`, "owner")
	w.later("2 minutes")
	sent := w.work()
	if !strings.Contains(textOf(sent["82"]), "Message 2 of 3") {
		t.Fatalf("after the merge: %v", sent)
	}
	if out := w.say(privatePress(82, buttonOf(sent["82"]))); !strings.Contains(out, "You acknowledged the page. You acknowledged the incident.") {
		t.Fatalf("answer: %s", out)
	}
	if got := w.acknowledgedBy(second); got != "1 "+w.userIDs["maintainer"] {
		t.Fatalf("acknowledged: %s", got)
	}
	w.work()

	// A page about an acknowledged incident goes on when that is merged into another one that was
	// acknowledged before the page. Unanswered, its buttons go away with the incident that is left.
	third, fourth := w.incident(w.alpha, ""), w.incident(w.alpha, "")
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET acknowledged_at = now() - interval '1 hour' WHERE id IN ('`+third+`', '`+fourth+`')`)
	start(3, third)
	w.work()
	w.call(200, "POST", "/api/v1/incidents/"+third+"/merge", `{"intoId":"`+fourth+`"}`, "owner")
	for range 2 {
		w.later("2 minutes")
		if sent = w.work(); !strings.Contains(textOf(sent["82"]), "of 3") {
			t.Fatalf("an acknowledge from before the page ended it: %v", sent)
		}
	}
	w.later("2 minutes")
	w.work()
	buttons := func() string {
		return w.one(`SELECT count(*)::text FROM telegram_messages m JOIN pages p ON p.id = m.page_id WHERE m.has_button AND p.incident_id = $1`, third)
	}
	if got := w.one(`SELECT state FROM pages WHERE incident_id = $1`, third); got != "no_answer" || buttons() != "3" {
		t.Fatalf("unanswered: %s, %s buttons", got, buttons())
	}
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET status = 'resolved', resolved_at = now(), resolve_reason = 'recovered' WHERE id = '`+fourth+`'`)
	w.bots.RunOnce(context.Background())
	if buttons() != "0" {
		t.Fatalf("%s buttons stay", buttons())
	}

	// Suspended while the page runs: the caller hears that it ended.
	start(2, w.incident(w.alpha, ""))
	w.work()
	pgtest.MustExec(t, w.admin, `UPDATE tenants SET status = 'suspended'`)
	if sent = w.work(); len(sent) != 1 || !strings.Contains(textOf(sent["81"]), "suspended") {
		t.Fatalf("suspended: %v", sent)
	}
}

func TestIntegrationTelegramOnCallContacts(t *testing.T) {
	w := newBotWorld(t, "tgcontacts")
	want := func(bot bool, who ...authz.Role) {
		t.Helper()
		r := w.call(http.StatusOK, http.MethodGet, "/api/v1/on-call/contacts", "", "viewer")
		got := map[any]bool{}
		for _, id := range r.body["telegramUserIds"].([]any) {
			got[id] = true
		}
		ok := r.body["telegramBot"] == bot && len(r.body) == 2 && len(got) == len(who)
		for _, name := range who {
			ok = ok && got[w.userIDs[name]]
		}
		if !ok {
			t.Fatalf("want bot %v and %v, got %s", bot, who, r.raw)
		}
	}
	want(false)
	w.setBot(botToken)
	// Opening the bot without a code links nothing.
	w.say(private(90, "/start"))
	want(true)
	w.link("owner", 91)
	w.link("member", 92)
	want(true, "owner", "member")

	// A linked person of another organization stays invisible.
	pgtest.MustExec(t, w.admin,
		`INSERT INTO users (id, email, display_name) VALUES ('01920000-0000-7000-8000-0000000000c1', 'elsewhere@example.com', 'Elsewhere')`,
		`INSERT INTO tenants (id, name, slug) VALUES ('01920000-0000-7000-8000-0000000000c2', 'Elsewhere', 'elsewhere')`,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('01920000-0000-7000-8000-0000000000c2', '01920000-0000-7000-8000-0000000000c1', 'owner')`,
		`INSERT INTO telegram_accounts (user_id, telegram_user_id, bot_id, name) VALUES ('01920000-0000-7000-8000-0000000000c1', 93, 7001, 'Elsewhere')`)
	want(true, "owner", "member")

	// Another bot cannot write to people who linked the earlier one.
	w.setBot(otherBot)
	want(true)
	w.setBot(botToken)
	want(true, "owner", "member")
	w.call(http.StatusNoContent, http.MethodDelete, "/api/v1/admin/telegram-bot", "", "owner")
	want(false)
	w.setBot(botToken)

	pgtest.MustExec(t, w.admin, `UPDATE users SET status = 'disabled' WHERE id = '`+w.userIDs["member"]+`'`)
	want(true, "owner")
}

// The bot shows no email address: not everybody who reads it may see the address in Proreta.
func TestIntegrationTelegramHidesEmail(t *testing.T) {
	w := newBotWorld(t, "tgnames")
	w.setBot(botToken)
	pgtest.MustExec(t, w.admin, `UPDATE users SET display_name = ''`)
	w.link("owner", 71)
	w.link("maintainer", 72)
	ch := w.linkGroup("maintainer", 72, `{"projectId":"`+w.alpha+`"}`)
	w.schedule("A", []string{w.alpha}, w.userIDs["maintainer"])
	const nameless = "a member without a display name"
	if out := w.say(private(71, "/oncall")); !strings.Contains(out, nameless) {
		t.Fatalf("on call: %s", out)
	}
	cmd := command(71, 1, "/page Down", time.Now())
	out, buttons := w.buttonsAfter(cmd)
	if !strings.Contains(out, nameless) {
		t.Fatalf("question: %s", out)
	}
	if out = w.say(answerTo(cmd, buttons["Page about a new incident"])); !strings.Contains(out, "Paging <b>"+nameless) {
		t.Fatalf("start: %s", out)
	}
	sent := w.work()
	if !strings.Contains(textOf(sent["72"]), nameless+" pages you") {
		t.Fatalf("page: %v", sent)
	}
	w.deliver()
	w.say(privatePress(72, buttonOf(sent["72"])))
	if group := w.deliver(); len(group) != 1 || !strings.Contains(textOf(group[0]), nameless) {
		t.Fatalf("group %s: %v", ch, group)
	}
}

// One command pages about one project: after a choice the question has no buttons.
func TestIntegrationTelegramPageOneProject(t *testing.T) {
	w := newBotWorld(t, "tgpageone")
	w.setBot(botToken)
	w.link("owner", 71)
	w.schedule("A", []string{w.alpha, w.beta}, w.userIDs["maintainer"])
	cmd := command(71, 1, "/page Down", time.Now())
	_, buttons := w.buttonsAfter(cmd)
	if len(buttons) != 2 {
		t.Fatalf("projects: %v", buttons)
	}
	w.tg.take("editMessageReplyMarkup")
	for _, data := range buttons {
		w.say(answerTo(cmd, data))
		break
	}
	if edits := w.tg.take("editMessageReplyMarkup"); len(edits) != 1 || edits[0]["message_id"] != float64(88) || buttonOf(edits[0]) != "" {
		t.Fatalf("the choices stay: %v", edits)
	}
}

// A page ends when its incident becomes restricted, and page_contact knows only the people of the
// organization and of its pages.
func TestIntegrationTelegramPageRestricted(t *testing.T) {
	w := newBotWorld(t, "tgpagehide")
	w.setBot(botToken)
	w.link("owner", 71)
	w.link("maintainer", 72)
	w.schedule("A", []string{w.alpha}, w.userIDs["maintainer"])
	cmd := command(71, 1, "/page Down", time.Now())
	_, buttons := w.buttonsAfter(cmd)
	w.say(answerTo(cmd, buttons["Page about a new incident"]))
	button := buttonOf(w.work()["72"])
	pgtest.MustExec(t, w.admin, `UPDATE incidents SET visibility = 'restricted'`)
	w.later("2 minutes")
	if sent := w.work(); len(sent) != 1 || !strings.Contains(textOf(sent["71"]), "The incident is restricted now") {
		t.Fatalf("restricted: %v", sent)
	}
	if out := w.say(privatePress(72, button)); !strings.Contains(out, "the incident is restricted now") {
		t.Fatalf("a late answer: %s", out)
	}
	if got := w.one(`SELECT state || ' ' || detail FROM pages`); got != "cancelled incident_restricted" {
		t.Fatalf("state: %s", got)
	}

	pgtest.MustExec(t, w.admin, `INSERT INTO users (id, email, display_name) VALUES ('01920000-0000-7000-8000-0000000000c1', 'elsewhere@example.com', 'Elsewhere')`)
	contacts := func(user string) string {
		var n string
		if err := db.WithTenantTx(context.Background(), w.env.Pool(t, w.env.WorkerURL, 1), uuid.MustParse(w.one(`SELECT tenant_id::text FROM pages`)), func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(), `SELECT count(*) || ' ' || coalesce(string_agg(member::text, ''), '') FROM page_contact($1)`, user).Scan(&n)
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if got := contacts("01920000-0000-7000-8000-0000000000c1"); got != "0 " {
		t.Fatalf("a stranger: %s", got)
	}
	pgtest.MustExec(t, w.admin, `DELETE FROM memberships WHERE user_id = '`+w.userIDs["maintainer"]+`'`)
	if got := contacts(w.userIDs["maintainer"]); got != "1 false" {
		t.Fatalf("a former member in a page: %s", got)
	}
}
