package api_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/authz"
)

const onCallPath = "/api/v1/on-call/schedules"

// onCallRotation is one shift of 24 hours, every day, a week each, from the Monday 2026-01-05.
func onCallRotation(userIDs ...string) string {
	return `{"timeZone":"Europe/Kyiv","shifts":[{"name":"All day","start":"09:00","end":"09:00","days":[1,2,3,4,5,6,7],"turnDays":7,"firstDay":"2026-01-05","userIds":["` +
		strings.Join(userIDs, `","`) + `"]}]}`
}

func wantFieldError(t *testing.T, r response, field string) {
	t.Helper()
	fe, _ := r.body["fieldErrors"].([]any)
	if r.code != http.StatusUnprocessableEntity || len(fe) != 1 || fe[0].(map[string]any)["field"] != field {
		t.Errorf("want a field error on %s, got %d %s", field, r.code, r.raw)
	}
}

// onCallPerson returns who is on call in an answer that has "now".
func onCallPerson(r response) map[string]any {
	now, _ := r.body["now"].(map[string]any)
	p, _ := now["person"].(map[string]any)
	return p
}

func TestIntegrationOnCallAPI(t *testing.T) {
	w := newProjectWorld(t, "oncall")
	c, owner, maintainer := w.c, w.hdr("owner"), w.hdr("maintainer")
	member, viewer := w.userIDs[authz.Member], w.userIDs[authz.Viewer]
	create := func(name, rotation string) response {
		return c.do(http.MethodPost, onCallPath, `{"name":"`+name+`","rotation":`+rotation+`}`, maintainer)
	}
	r := create(" Backend ", onCallRotation(member))
	if r.code != http.StatusCreated || r.body["name"] != "Backend" || r.body["planned"] != nil || onCallPerson(r)["userId"] != member {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	id := r.body["id"].(string)
	path := onCallPath + "/" + id
	shift := r.body["current"].(map[string]any)["shifts"].([]any)[0].(map[string]any)
	if shift["start"] != "09:00" || shift["firstDay"] != "2026-01-05" || shift["turnDays"] != 7.0 {
		t.Fatalf("shift: %v", shift)
	}
	// One person for ever: nothing changes, and there is no gap.
	if now := r.body["now"].(map[string]any); now["until"] != nil || now["shift"] != "All day" || now["override"] != false || !strings.Contains(r.raw, `"gaps":[]`) {
		t.Fatalf("now: %s", r.raw)
	}

	t.Run("validation", func(t *testing.T) {
		ok := onCallRotation(member)
		for name, tc := range map[string]struct{ rotation, field string }{
			"time zone":            {strings.Replace(ok, "Europe/Kyiv", "Europe/Nowhere", 1), "rotation.timeZone"},
			"the zone of the host": {strings.Replace(ok, "Europe/Kyiv", "Local", 1), "rotation.timeZone"},
			"a zone directory":     {strings.Replace(ok, "Europe/Kyiv", "right/Europe/Kyiv", 1), "rotation.timeZone"},
			"first day":            {strings.Replace(ok, "2026-01-05", "0001-01-01", 1), "rotation.shifts.0.firstDay"},
			"unknown person":       {onCallRotation(member, "0192b9c4-7c5e-7000-8000-0000000000aa"), "rotation.shifts.0.userIds.1"},
			"overlap": {strings.Replace(ok, `"shifts":[`, `"shifts":[{"name":"Lunch","start":"12:00","end":"13:00","days":[3],"turnDays":1,"firstDay":"2026-01-05","userIds":["`+viewer+`"]},`, 1),
				"rotation.shifts"},
		} {
			t.Run(name, func(t *testing.T) { wantFieldError(t, create("Other", tc.rotation), tc.field) })
		}
		wantFieldError(t, create("backEND", ok), "name")
		// The contract keeps the ranges: a turn of no days would divide by zero.
		for _, bad := range []string{
			strings.Replace(ok, `"turnDays":7`, `"turnDays":0`, 1), strings.Replace(ok, `"09:00"`, `"24:00"`, 1),
			strings.Replace(ok, `[1,2,3,4,5,6,7]`, `[0]`, 1), strings.Replace(ok, `[1,2,3,4,5,6,7]`, `[1,1]`, 1),
			strings.Replace(ok, `"`+member+`"`, ``, 1), `{"timeZone":"UTC","shifts":[]}`,
		} {
			if r := create("Other", bad); r.code != http.StatusBadRequest {
				t.Errorf("%s: %d %s", bad, r.code, r.raw)
			}
		}
	})

	t.Run("a project selects one schedule", func(t *testing.T) {
		alpha := "/api/v1/projects/" + w.alpha + "/on-call"
		if r := c.do(http.MethodGet, alpha, "", owner); r.code != http.StatusOK || r.body["schedule"] != nil || r.body["now"] != nil {
			t.Fatalf("no schedule: %d %s", r.code, r.raw)
		}
		body := `{"scheduleId":"` + id + `"}`
		// Who may choose, written out: a role in the project of maintainer or higher and a role in the
		// organization. "raised" is a viewer of the organization and maintainer of alpha.
		for who, want := range map[string]int{
			"owner": 200, "maintainer": 200, "raised": 200, "member": 403, "viewer": 403, "mixOwner": 403,
			"aOwner": 403, "aMaint": 403, "aMember": 403, "aViewer": 403, "bMember": 403, "none": 403,
		} {
			if r := c.do(http.MethodPut, alpha, body, w.hdr(who)); r.code != want {
				t.Errorf("select as %s: %d %s, want %d", who, r.code, r.raw, want)
			}
		}
		wantFieldError(t, c.do(http.MethodPut, alpha, `{"scheduleId":"0192b9c4-7c5e-7000-8000-0000000000aa"}`, owner), "scheduleId")

		// A person with only a project role sees who is on call, and nothing else of the schedule.
		r := c.do(http.MethodGet, alpha, "", w.hdr("aViewer"))
		if sc, _ := r.body["schedule"].(map[string]any); r.code != http.StatusOK || sc["name"] != "Backend" || sc["timeZone"] != "Europe/Kyiv" || onCallPerson(r)["userId"] != member || len(r.body) != 2 {
			t.Fatalf("on call for a project role: %d %s", r.code, r.raw)
		}
		if strings.Contains(r.raw, "@") {
			t.Fatalf("the answer shows a login: %s", r.raw)
		}
		if r := c.do(http.MethodGet, alpha, "", w.hdr("bMember")); r.code != http.StatusNotFound {
			t.Errorf("on call of a project the person does not see: %d", r.code)
		}
		if r := c.do(http.MethodGet, path, "", w.hdr("aOwner")); r.code != http.StatusForbidden {
			t.Errorf("schedule for a project owner without an organization role: %d", r.code)
		}
		if r := c.do(http.MethodGet, path, "", w.hdr("viewer")); r.code != http.StatusOK || !strings.Contains(r.raw, `"projectIds":["`+w.alpha+`"]`) {
			t.Errorf("schedule for a viewer: %d %s", r.code, r.raw)
		}

		// In use: not deleted. A deleted project does not hold the schedule.
		if r := c.do(http.MethodDelete, path, "", maintainer); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:on-call-schedule-in-use" {
			t.Fatalf("delete in use: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodPut, alpha, `{"scheduleId":null}`, owner); r.code != http.StatusOK || r.body["schedule"] != nil {
			t.Fatalf("clear: %d %s", r.code, r.raw)
		}
		p := c.do(http.MethodPost, "/api/v1/projects", `{"name":"Short lived"}`, owner)
		other := create("Short lived", onCallRotation(viewer))
		short := "/api/v1/projects/" + p.body["id"].(string)
		if r := c.do(http.MethodPut, short+"/on-call", `{"scheduleId":"`+other.body["id"].(string)+`"}`, owner); r.code != http.StatusOK {
			t.Fatalf("select: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodDelete, short, "", owner); r.code != http.StatusNoContent {
			t.Fatalf("delete project: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodGet, short+"/on-call", "", owner); r.code != http.StatusNotFound {
			t.Errorf("on call of a deleted project: %d", r.code)
		}
		if r := c.do(http.MethodDelete, onCallPath+"/"+other.body["id"].(string), "", maintainer); r.code != http.StatusNoContent {
			t.Fatalf("delete after its project: %d %s", r.code, r.raw)
		}
	})

	t.Run("override", func(t *testing.T) {
		at := func(d time.Duration) string { return time.Now().Add(d).UTC().Format(time.RFC3339) }
		body := func(user string, from, to time.Duration) string {
			return `{"userId":"` + user + `","startsAt":"` + at(from) + `","endsAt":"` + at(to) + `"}`
		}
		r := c.do(http.MethodPost, path+"/overrides", body(viewer, -time.Hour, time.Hour), maintainer)
		if now, _ := r.body["now"].(map[string]any); r.code != http.StatusCreated || onCallPerson(r)["userId"] != viewer || now["override"] != true || now["shift"] != nil || now["until"] == nil {
			t.Fatalf("override: %d %s", r.code, r.raw)
		}
		o := r.body["overrides"].([]any)[0].(map[string]any)["id"].(string)
		wantFieldError(t, c.do(http.MethodPost, path+"/overrides", body(member, 0, 2*time.Hour), maintainer), "startsAt")
		wantFieldError(t, c.do(http.MethodPost, path+"/overrides", body(member, 3*time.Hour, 2*time.Hour), maintainer), "endsAt")
		wantFieldError(t, c.do(http.MethodPost, path+"/overrides", body(member, -3*time.Hour, -2*time.Hour), maintainer), "endsAt")
		wantFieldError(t, c.do(http.MethodPost, path+"/overrides", body("0192b9c4-7c5e-7000-8000-0000000000aa", 2*time.Hour, 3*time.Hour), maintainer), "userId")
		if r := c.do(http.MethodDelete, path+"/overrides/"+o, "", maintainer); r.code != http.StatusNoContent {
			t.Fatalf("delete override: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodDelete, path+"/overrides/"+o, "", maintainer); r.code != http.StatusNotFound {
			t.Errorf("delete it again: %d", r.code)
		}
		if r := c.do(http.MethodGet, path, "", owner); onCallPerson(r)["userId"] != member {
			t.Errorf("after the override: %s", r.raw)
		}
	})

	t.Run("another organization", func(t *testing.T) {
		cookie, csrf, _ := c.register("stranger@example.org")
		stranger := withCSRF(cookie, csrf)
		sid := userIDOf(t, c, stranger)
		theirs := c.do(http.MethodPost, onCallPath, `{"name":"Backend","rotation":`+onCallRotation(sid)+`}`, stranger)
		if theirs.code != http.StatusCreated {
			t.Fatalf("their schedule: %d %s", theirs.code, theirs.raw)
		}
		if r := c.do(http.MethodGet, onCallPath, "", stranger); strings.Contains(r.raw, id) || strings.Contains(r.raw, member) {
			t.Errorf("the list shows another organization: %s", r.raw)
		}
		for _, call := range [][3]string{
			{http.MethodGet, path, ""}, {http.MethodPatch, path, `{"name":"x"}`}, {http.MethodDelete, path, ""},
			{http.MethodPost, path + "/overrides", `{"userId":"` + sid + `","startsAt":"2026-01-05T00:00:00Z","endsAt":"` + time.Now().Add(time.Hour).UTC().Format(time.RFC3339) + `"}`},
			{http.MethodGet, "/api/v1/projects/" + w.alpha + "/on-call", ""},
			{http.MethodPut, "/api/v1/projects/" + w.alpha + "/on-call", `{"scheduleId":"` + theirs.body["id"].(string) + `"}`},
		} {
			if r := c.do(call[0], call[1], call[2], stranger); r.code != http.StatusNotFound {
				t.Errorf("%s %s from another organization: %d %s", call[0], call[1], r.code, r.raw)
			}
		}
		// Neither a schedule nor a person of another organization can be named.
		wantFieldError(t, c.do(http.MethodPut, "/api/v1/projects/"+w.alpha+"/on-call", `{"scheduleId":"`+theirs.body["id"].(string)+`"}`, owner), "scheduleId")
		wantFieldError(t, create("Foreign", onCallRotation(sid)), "rotation.shifts.0.userIds.0")
		wantFieldError(t, c.do(http.MethodPost, path+"/overrides", `{"userId":"`+sid+`","startsAt":"2026-01-05T00:00:00Z","endsAt":"`+time.Now().Add(time.Hour).UTC().Format(time.RFC3339)+`"}`, owner), "userId")
	})

	// Somebody with only a project role can be on call.
	if r := c.do(http.MethodPost, path+"/overrides", `{"userId":"`+w.people["aMember"].id+`","startsAt":"`+time.Now().Add(48*time.Hour).UTC().Format(time.RFC3339)+`","endsAt":"`+time.Now().Add(49*time.Hour).UTC().Format(time.RFC3339)+`"}`, maintainer); r.code != http.StatusCreated {
		t.Errorf("override with a project role: %d %s", r.code, r.raw)
	}

	// A person who leaves keeps the place in the list: the turns of the others do not move, and the
	// answer says that the person is not available.
	t.Run("a removed and a deleted person", func(t *testing.T) {
		three := onCallRotation(member, viewer, w.userIDs[authz.Maintainer])
		r := create("Three", three)
		if r.code != http.StatusCreated {
			t.Fatalf("create: %d %s", r.code, r.raw)
		}
		before := onCallPerson(r)["userId"]
		threePath := onCallPath + "/" + r.body["id"].(string)
		if r := c.do(http.MethodDelete, "/api/v1/members/"+member, "", owner); r.code != http.StatusNoContent {
			t.Fatalf("remove member: %d %s", r.code, r.raw)
		}
		if n := countRows(t, w.env, `SELECT count(*) FROM admin_delete_user((SELECT id FROM users WHERE is_system_admin), $1, gen_random_uuid(), NULL)`, viewer); n != 1 {
			t.Fatalf("delete account: %d", n)
		}
		r = c.do(http.MethodGet, threePath, "", owner)
		if r.code != http.StatusOK || onCallPerson(r)["userId"] != before {
			t.Fatalf("the person on call moved from %v: %s", before, r.raw)
		}
		// The list itself is untouched, whoever is on call this week.
		kept, _ := r.body["current"].(map[string]any)["shifts"].([]any)[0].(map[string]any)["userIds"].([]any)
		if len(kept) != 3 || kept[0] != member || kept[1] != viewer || kept[2] != w.userIDs[authz.Maintainer] {
			t.Errorf("the list changed: %v", kept)
		}
		available := map[string]any{}
		for _, p := range r.body["people"].([]any) {
			available[p.(map[string]any)["userId"].(string)] = p.(map[string]any)["available"]
		}
		if available[member] != false || available[viewer] != false || available[w.userIDs[authz.Maintainer]] != true {
			t.Errorf("available: %v", available)
		}
		// The schedule with one person: still that person, marked.
		if p := onCallPerson(c.do(http.MethodGet, path, "", owner)); p["userId"] != member || p["available"] != false {
			t.Errorf("a removed person on call: %v", p)
		}
		// New settings must replace them; a rename alone is allowed.
		r = c.do(http.MethodPatch, threePath, `{"rotation":`+three+`}`, owner)
		if fe, _ := r.body["fieldErrors"].([]any); r.code != http.StatusUnprocessableEntity || len(fe) != 2 {
			t.Errorf("settings with removed people: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodPatch, threePath, `{"name":"Renamed"}`, owner); r.code != http.StatusOK || r.body["name"] != "Renamed" {
			t.Errorf("rename: %d %s", r.code, r.raw)
		}
	})

	for action, want := range map[string]int{
		"on_call.schedule_created": 4, "on_call.schedule_updated": 1, "on_call.schedule_deleted": 1,
		"on_call.override_created": 2, "on_call.override_deleted": 1, "project.on_call_schedule_changed": 3,
	} {
		if n := countRows(t, w.env, `SELECT count(*) FROM audit_log WHERE action = $1`, action); n != want {
			t.Errorf("audit rows of %s: %d, want %d", action, n, want)
		}
	}
}
