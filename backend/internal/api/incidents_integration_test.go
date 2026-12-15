package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// want fails unless the response has the status (and, for a problem, the problem type suffix).
func want(t *testing.T, what string, r response, code int, problem string) {
	t.Helper()
	if r.code != code || problem != "" && r.body["type"] != "urn:proreta:problem:"+problem {
		t.Fatalf("%s: %d %s, want %d %s", what, r.code, r.raw, code, problem)
	}
}

// TestIntegrationIncidentOperations walks one incident through every operation of the API with
// the organization and project roles of a project world.
func TestIntegrationIncidentOperations(t *testing.T) {
	w := newProjectWorld(t, "apiincidents")
	c := w.c
	owner, maint, member, viewer := w.hdr("owner"), w.hdr("maintainer"), w.hdr("member"), w.hdr("viewer")

	// Create: validation, project scoping, project-direct roles.
	want(t, "no title", c.do(http.MethodPost, "/api/v1/projects/"+w.alpha+"/incidents", `{"title":" ","severity":"sev2"}`, member), http.StatusUnprocessableEntity, "validation")
	want(t, "viewer creates", c.do(http.MethodPost, "/api/v1/projects/"+w.alpha+"/incidents", `{"title":"x","severity":"sev2"}`, viewer), http.StatusForbidden, "")
	want(t, "aViewer creates", c.do(http.MethodPost, "/api/v1/projects/"+w.alpha+"/incidents", `{"title":"x","severity":"sev2"}`, w.hdr("aViewer")), http.StatusForbidden, "")
	want(t, "bMember in alpha", c.do(http.MethodPost, "/api/v1/projects/"+w.alpha+"/incidents", `{"title":"x","severity":"sev2"}`, w.hdr("bMember")), http.StatusNotFound, "")
	r := c.do(http.MethodPost, "/api/v1/projects/"+w.alpha+"/incidents",
		`{"title":"Checkout fails","severity":"sev2","monitorIds":["`+w.mAlpha+`"],"tags":["db"]}`, w.hdr("aMember"))
	want(t, "aMember creates", r, http.StatusCreated, "")
	id := r.body["id"].(string)
	if r.body["number"] != float64(1) || r.body["numberKind"] != "incident" || r.body["status"] != "investigating" || r.body["source"] != "manual" || r.body["visibility"] != "tenant" ||
		fmt.Sprint(r.body["monitorIds"]) != "["+w.mAlpha+"]" || fmt.Sprint(r.body["tags"]) != "[db]" {
		t.Fatalf("created: %s", r.raw)
	}
	inc := "/api/v1/incidents/" + id

	// Reads: every role that sees alpha, none of the others.
	for _, who := range []string{"owner", "maintainer", "member", "viewer", "aViewer", "pmix", "raised"} {
		want(t, who+" reads", c.do(http.MethodGet, inc, "", w.hdr(who)), http.StatusOK, "")
	}
	want(t, "bMember reads", c.do(http.MethodGet, inc, "", w.hdr("bMember")), http.StatusNotFound, "")
	if n := w.names(t, "/api/v1/incidents", w.hdr("bMember"), "id", nil); n != "" {
		t.Fatalf("bMember lists %s", n)
	}
	// Someone in no project holds incident.read nowhere: the role check answers first.
	want(t, "none reads", c.do(http.MethodGet, inc, "", w.hdr("none")), http.StatusForbidden, "forbidden")
	if n := w.names(t, "/api/v1/incidents?status=investigating&severity=sev2&source=manual", viewer, "id", nil); n != id {
		t.Fatalf("filtered list: %s", n)
	}
	if n := w.names(t, "/api/v1/incidents?status=resolved", viewer, "id", nil); n != "" {
		t.Fatalf("resolved list: %s", n)
	}
	if n := w.names(t, "/api/v1/projects/"+w.beta+"/incidents", owner, "id", nil); n != "" {
		t.Fatalf("beta list: %s", n)
	}
	want(t, "foreign project list", c.do(http.MethodGet, "/api/v1/projects/"+w.beta+"/incidents", "", w.hdr("aMember")), http.StatusNotFound, "")
	want(t, "bad cursor", c.do(http.MethodGet, "/api/v1/incidents?cursor=nope", "", viewer), http.StatusBadRequest, "")
	want(t, "limit too big", c.do(http.MethodGet, "/api/v1/incidents?limit=101", "", viewer), http.StatusBadRequest, "")

	// Changes.
	want(t, "viewer updates", c.do(http.MethodPatch, inc, `{"version":1,"title":"y"}`, viewer), http.StatusForbidden, "")
	r = c.do(http.MethodPatch, inc, `{"version":1,"title":"Checkout fails for EU","publicTitle":"Checkout outage"}`, member)
	want(t, "update", r, http.StatusOK, "")
	version := r.body["version"].(float64)
	r = c.do(http.MethodPatch, inc, `{"version":1,"title":"z"}`, member)
	want(t, "stale update", r, http.StatusConflict, "incident-conflict")
	if r.body["currentVersion"] != version {
		t.Fatalf("stale update: currentVersion %v, want %v", r.body["currentVersion"], version)
	}
	want(t, "bad severity", c.do(http.MethodPatch, inc, fmt.Sprintf(`{"version":%v,"severity":"sev9"}`, version), member), http.StatusBadRequest, "")
	want(t, "acknowledge", c.do(http.MethodPost, inc+"/acknowledge", "", member), http.StatusOK, "")
	if r := c.do(http.MethodPut, inc+"/commander", `{"userId":"`+w.people["aMember"].id+`"}`, member); r.code != http.StatusOK || r.body["commanderUserId"] != w.people["aMember"].id {
		t.Fatalf("commander: %d %s", r.code, r.raw)
	}
	want(t, "commander outside", c.do(http.MethodPut, inc+"/commander", `{"userId":"`+w.people["bMember"].id+`"}`, member), http.StatusUnprocessableEntity, "validation")
	if r := c.do(http.MethodPut, inc+"/tags", `{"tags":["db","eu"]}`, member); r.code != http.StatusOK || fmt.Sprint(r.body["tags"]) != "[db eu]" {
		t.Fatalf("tags: %d %s", r.code, r.raw)
	}
	want(t, "link foreign monitor", c.do(http.MethodPut, inc+"/monitors/"+w.mBeta, "", member), http.StatusUnprocessableEntity, "")
	want(t, "link", c.do(http.MethodPut, inc+"/monitors/"+w.hbAlpha, "", member), http.StatusOK, "")
	if r := c.do(http.MethodDelete, inc+"/monitors/"+w.hbAlpha, "", member); r.code != http.StatusOK || fmt.Sprint(r.body["monitorIds"]) != "["+w.mAlpha+"]" {
		t.Fatalf("unlink: %d %s", r.code, r.raw)
	}
	want(t, "bad transition", c.do(http.MethodPost, inc+"/status", `{"status":"investigating"}`, member), http.StatusConflict, "invalid-transition")
	want(t, "identified", c.do(http.MethodPost, inc+"/status", `{"status":"identified"}`, member), http.StatusOK, "")

	// Timeline: internal note, public update, evidence, redaction.
	want(t, "empty note", c.do(http.MethodPost, inc+"/events", `{"body":"   "}`, member), http.StatusUnprocessableEntity, "validation")
	note := c.do(http.MethodPost, inc+"/events", `{"body":"db failover"}`, member)
	want(t, "note", note, http.StatusCreated, "")
	want(t, "public update", c.do(http.MethodPost, inc+"/events", `{"body":"We are on it","audience":"public"}`, member), http.StatusCreated, "")
	want(t, "public evidence", c.do(http.MethodPost, inc+"/events", `{"body":"log","audience":"public","sha256":"`+strings.Repeat("a", 64)+`"}`, member), http.StatusUnprocessableEntity, "validation")
	want(t, "evidence", c.do(http.MethodPost, inc+"/events", `{"body":"log","sha256":"`+strings.Repeat("a", 64)+`"}`, member), http.StatusCreated, "")
	pub := c.do(http.MethodGet, inc+"/events?public=true", "", viewer)
	if pub.code != http.StatusOK || !strings.Contains(pub.raw, "We are on it") || strings.Contains(pub.raw, "db failover") {
		t.Fatalf("public events: %d %s", pub.code, pub.raw)
	}
	page := c.do(http.MethodGet, inc+"/events?limit=2", "", viewer)
	if items, _ := page.body["items"].([]any); page.code != http.StatusOK || len(items) != 2 || page.body["nextCursor"] == nil {
		t.Fatalf("events page: %d %s", page.code, page.raw)
	}
	first := page.body["items"].([]any)[0].(map[string]any)["id"].(string)
	if next := c.do(http.MethodGet, inc+"/events?limit=2&cursor="+page.body["nextCursor"].(string), "", viewer); next.code != http.StatusOK || strings.Contains(next.raw, first) {
		t.Fatalf("events next page: %d %s", next.code, next.raw)
	}
	noteID := note.body["id"].(string)
	want(t, "member redacts", c.do(http.MethodPost, inc+"/events/"+noteID+"/redact", `{"reason":"x"}`, member), http.StatusForbidden, "")
	if r := c.do(http.MethodPost, inc+"/events/"+noteID+"/redact", `{"reason":"wrong incident"}`, w.hdr("aMaint")); r.code != http.StatusOK || r.body["kind"] != "redacted" || r.body["data"].(map[string]any)["eventId"] != noteID {
		t.Fatalf("redact: %d %s", r.code, r.raw)
	}
	want(t, "redact twice", c.do(http.MethodPost, inc+"/events/"+noteID+"/redact", `{"reason":"x"}`, w.hdr("aMaint")), http.StatusConflict, "invalid-transition")

	// Follow-ups and deadlines.
	fu := c.do(http.MethodPost, inc+"/followups", `{"title":"Add replica","ownerUserId":"`+w.userIDs[authz.Member]+`","dueOn":"2027-01-15"}`, member)
	want(t, "follow-up", fu, http.StatusCreated, "")
	if r := c.do(http.MethodPatch, inc+"/followups/"+fu.body["id"].(string), `{"status":"completed","clear":["ownerUserId","dueOn"]}`, member); r.code != http.StatusOK ||
		r.body["status"] != "completed" || r.body["ownerUserId"] != nil || r.body["dueOn"] != nil || r.body["completedAt"] == nil {
		t.Fatalf("follow-up update: %d %s", r.code, r.raw)
	}
	if n := w.names(t, inc+"/followups", viewer, "title", nil); n != "Add replica" {
		t.Fatalf("follow-ups: %s", n)
	}
	want(t, "bad preset", c.do(http.MethodPost, inc+"/deadlines", `{"preset":"never"}`, member), http.StatusBadRequest, "")
	want(t, "deadline without awareAt", c.do(http.MethodPost, inc+"/deadlines", `{"preset":"gdpr_72h"}`, member), http.StatusUnprocessableEntity, "validation")
	cur := c.do(http.MethodGet, inc, "", member)
	want(t, "awareAt", c.do(http.MethodPatch, inc, fmt.Sprintf(`{"version":%v,"awareAt":"2026-12-01T10:00:00Z"}`, cur.body["version"]), member), http.StatusOK, "")
	dl := c.do(http.MethodPost, inc+"/deadlines", `{"preset":"gdpr_72h"}`, member)
	want(t, "deadline", dl, http.StatusCreated, "")
	if r := c.do(http.MethodPost, inc+"/deadlines/"+dl.body["id"].(string)+"/complete", "", member); r.code != http.StatusOK || r.body["doneAt"] == nil {
		t.Fatalf("complete deadline: %d %s", r.code, r.raw)
	}
	if n := w.names(t, inc+"/deadlines", viewer, "preset", nil); n != "gdpr_72h" {
		t.Fatalf("deadlines: %s", n)
	}

	// Status page: maintainers publish, members do not.
	pages := w.addStatusPages(t)
	want(t, "member publishes", c.do(http.MethodPut, inc+"/status-pages/"+pages.byProject["alpha"], "", member), http.StatusForbidden, "")
	want(t, "foreign page", c.do(http.MethodPut, inc+"/status-pages/"+pages.byProject["beta"], "", maint), http.StatusNotFound, "")
	if r := c.do(http.MethodPut, inc+"/status-pages/"+pages.byProject["alpha"], "", w.hdr("aMaint")); r.code != http.StatusOK ||
		fmt.Sprint(r.body["statusPageIds"]) != "["+pages.byProject["alpha"]+"]" {
		t.Fatalf("publish: %d %s", r.code, r.raw)
	}
	want(t, "unpublish", c.do(http.MethodDelete, inc+"/status-pages/"+pages.byProject["alpha"], "", maint), http.StatusOK, "")

	// Resolve, postmortem and its review.
	want(t, "postmortem before resolve", c.do(http.MethodGet, inc+"/postmortem", "", viewer), http.StatusNotFound, "")
	if r := c.do(http.MethodGet, "/api/v1/postmortem-template", "", viewer); r.code != http.StatusOK || r.body["bodyMd"] == "" {
		t.Fatalf("template: %d %s", r.code, r.raw)
	}
	// Only the creator, the commander or a maintainer resolves.
	want(t, "member resolves", c.do(http.MethodPost, inc+"/status", `{"status":"resolved"}`, member), http.StatusForbidden, "forbidden")
	want(t, "commander resolves", c.do(http.MethodPost, inc+"/status", `{"status":"resolved","body":"Fixed.","audience":"public"}`, w.hdr("aMember")), http.StatusOK, "")
	want(t, "resolved twice", c.do(http.MethodPost, inc+"/status", `{"status":"resolved"}`, member), http.StatusConflict, "")
	pm := c.do(http.MethodPut, inc+"/postmortem", `{"bodyMd":"What happened","publicBodyMd":"Summary"}`, member)
	want(t, "postmortem", pm, http.StatusOK, "")
	want(t, "viewer writes postmortem", c.do(http.MethodPut, inc+"/postmortem", `{"bodyMd":"x"}`, viewer), http.StatusForbidden, "")
	want(t, "skip review", c.do(http.MethodPost, inc+"/postmortem/status", fmt.Sprintf(`{"status":"published","version":%v}`, pm.body["version"]), maint), http.StatusConflict, "")
	r = c.do(http.MethodPost, inc+"/postmortem/status", fmt.Sprintf(`{"status":"in_review","version":%v}`, pm.body["version"]), member)
	want(t, "in review", r, http.StatusOK, "")
	if r := c.do(http.MethodGet, inc+"/postmortem", "", viewer); r.code != http.StatusOK || r.body["status"] != "in_review" || r.body["bodyMd"] != "What happened" {
		t.Fatalf("read postmortem: %d %s", r.code, r.raw)
	}

	// Stats: one project, a project the caller does not see is a 404.
	stats := "/api/v1/incident-stats?from=2026-06-01T00:00:00Z&to=2027-06-01T00:00:00Z"
	if r := c.do(http.MethodGet, stats+"&projectId="+w.alpha, "", w.hdr("aViewer")); r.code != http.StatusOK || r.body["total"] != float64(1) {
		t.Fatalf("stats: %d %s", r.code, r.raw)
	}
	want(t, "stats foreign project", c.do(http.MethodGet, stats+"&projectId="+w.beta, "", w.hdr("aViewer")), http.StatusNotFound, "")
	want(t, "stats without range", c.do(http.MethodGet, "/api/v1/incident-stats", "", viewer), http.StatusBadRequest, "")

	// Without a session, and from another organization.
	want(t, "anonymous", c.do(http.MethodGet, inc, "", nil), http.StatusUnauthorized, "")
	other, csrf := otherTenantSession(t, w.env)
	other["X-CSRF-Token"] = csrf
	want(t, "other tenant reads", c.do(http.MethodGet, inc, "", other), http.StatusNotFound, "")
	want(t, "other tenant posts", c.do(http.MethodPost, inc+"/events", `{"body":"x"}`, other), http.StatusNotFound, "")
	want(t, "other tenant creates", c.do(http.MethodPost, "/api/v1/projects/"+w.alpha+"/incidents", `{"title":"x","severity":"sev2"}`, other), http.StatusNotFound, "")
}

// TestIntegrationRestrictedIncident: a security incident is invisible (404) to people of its project
// until a maintainer grants them access.
func TestIntegrationRestrictedIncident(t *testing.T) {
	w := newProjectWorld(t, "apiincrestricted")
	c := w.c
	r := c.do(http.MethodPost, "/api/v1/projects/"+w.alpha+"/incidents", `{"title":"Leaked token","publicTitle":"Security notice","severity":"sev1","source":"security"}`, w.hdr("aMaint"))
	want(t, "create", r, http.StatusCreated, "")
	if r.body["visibility"] != "restricted" || r.body["number"] != float64(1) || r.body["numberKind"] != "restricted" {
		t.Fatalf("visibility: %s", r.raw)
	}
	inc := "/api/v1/incidents/" + r.body["id"].(string)
	for _, path := range []string{"", "/events", "/followups", "/deadlines"} {
		want(t, "member reads "+path, c.do(http.MethodGet, inc+path, "", w.hdr("aMember")), http.StatusNotFound, "")
	}
	want(t, "member posts", c.do(http.MethodPost, inc+"/events", `{"body":"x"}`, w.hdr("aMember")), http.StatusNotFound, "")
	if n := w.names(t, "/api/v1/incidents", w.hdr("aMember"), "id", nil); n != "" {
		t.Fatalf("member lists %s", n)
	}
	want(t, "owner reads", c.do(http.MethodGet, inc, "", w.hdr("owner")), http.StatusOK, "")
	want(t, "member grants", c.do(http.MethodPut, inc+"/access/"+w.people["aMember"].id, "", w.hdr("aMember")), http.StatusForbidden, "forbidden")
	want(t, "raised grants", c.do(http.MethodPut, inc+"/access/"+w.people["aMember"].id, "", w.hdr("raised")), http.StatusNotFound, "")
	want(t, "grant", c.do(http.MethodPut, inc+"/access/"+w.people["aMember"].id, "", w.hdr("aMaint")), http.StatusNoContent, "")
	if n := w.names(t, inc+"/access", w.hdr("aMaint"), "userId", nil); n != w.people["aMember"].id {
		t.Fatalf("access: %s", n)
	}
	want(t, "member reads after grant", c.do(http.MethodGet, inc, "", w.hdr("aMember")), http.StatusOK, "")
	want(t, "revoke", c.do(http.MethodDelete, inc+"/access/"+w.people["aMember"].id, "", w.hdr("aMaint")), http.StatusNoContent, "")
	want(t, "member reads after revoke", c.do(http.MethodGet, inc, "", w.hdr("aMember")), http.StatusNotFound, "")
	pages := w.addStatusPages(t)
	want(t, "publish restricted", c.do(http.MethodPut, inc+"/status-pages/"+pages.byProject["alpha"], "", w.hdr("aMaint")), http.StatusConflict, "incident-restricted")
}

// TestIntegrationSecurityFindings covers the findings register: create, read, merge-update, clear.
func TestIntegrationSecurityFindings(t *testing.T) {
	w := newProjectWorld(t, "apifindings")
	c := w.c
	body := `{"projectId":"` + w.alpha + `","title":"XSS in search","severity":"high","cvssScore":7.4,"component":"web","dueOn":"2027-02-01"}`
	want(t, "member creates", c.do(http.MethodPost, "/api/v1/security-findings", body, w.hdr("member")), http.StatusForbidden, "")
	want(t, "bad score", c.do(http.MethodPost, "/api/v1/security-findings", strings.Replace(body, "7.4", "7.45", 1), w.hdr("aMaint")), http.StatusUnprocessableEntity, "validation")
	want(t, "score above 10", c.do(http.MethodPost, "/api/v1/security-findings", strings.Replace(body, "7.4", "11", 1), w.hdr("aMaint")), http.StatusBadRequest, "")
	r := c.do(http.MethodPost, "/api/v1/security-findings", body, w.hdr("aMaint"))
	want(t, "create", r, http.StatusCreated, "")
	if r.body["cvssScore"] != 7.4 || r.body["status"] != "open" || r.body["number"] != float64(1) {
		t.Fatalf("created: %s", r.raw)
	}
	f := "/api/v1/security-findings/" + r.body["id"].(string)
	want(t, "read", c.do(http.MethodGet, f, "", w.hdr("aMaint")), http.StatusOK, "")
	want(t, "outside reads", c.do(http.MethodGet, f, "", w.hdr("bMember")), http.StatusNotFound, "")
	r = c.do(http.MethodPatch, f, `{"version":1,"status":"fixed","clear":["cvssScore","dueOn"]}`, w.hdr("aMaint"))
	if r.code != http.StatusOK || r.body["status"] != "fixed" || r.body["title"] != "XSS in search" || r.body["component"] != "web" ||
		r.body["cvssScore"] != nil || r.body["dueOn"] != nil {
		t.Fatalf("update: %d %s", r.code, r.raw)
	}
	r = c.do(http.MethodPatch, f, `{"version":1,"title":"x"}`, w.hdr("aMaint"))
	want(t, "stale", r, http.StatusConflict, "incident-conflict")
	if r.body["currentVersion"] != float64(2) {
		t.Fatalf("stale: currentVersion %v", r.body["currentVersion"])
	}
	if n := w.names(t, "/api/v1/security-findings?projectId="+w.alpha, w.hdr("aMaint"), "title", nil); n != "XSS in search" {
		t.Fatalf("list: %s", n)
	}
	want(t, "list foreign project", c.do(http.MethodGet, "/api/v1/security-findings?projectId="+w.beta, "", w.hdr("aMaint")), http.StatusNotFound, "")
	// A move names exactly one target.
	want(t, "move nowhere", c.do(http.MethodPost, f+"/move", `{"version":2}`, w.hdr("aMaint")), http.StatusUnprocessableEntity, "validation")
	want(t, "move twice", c.do(http.MethodPost, f+"/move", `{"version":2,"organization":true,"projectId":"`+w.beta+`"}`, w.hdr("aMaint")), http.StatusUnprocessableEntity, "validation")
	want(t, "move by a project maintainer", c.do(http.MethodPost, f+"/move", `{"version":2,"organization":true}`, w.hdr("aMaint")), http.StatusForbidden, "")
	r = c.do(http.MethodPost, f+"/move", `{"version":2,"organization":true}`, w.hdr("owner"))
	if r.code != http.StatusOK || r.body["projectId"] != nil || r.body["number"] != float64(1) || r.body["version"] != float64(3) {
		t.Fatalf("move to the organization: %d %s", r.code, r.raw)
	}
}

// TestIntegrationIncidentFeatureUnavailable: without the paid feature every incident operation is
// refused with feature-unavailable.
func TestIntegrationIncidentFeatureUnavailable(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiincfeature"))
	c := newServer(t, env, auth.Options{})
	cookie, csrf := c.login()
	hdr := withCSRF(cookie, csrf)
	want(t, "list", c.do(http.MethodGet, "/api/v1/incidents", "", hdr), http.StatusForbidden, "feature-unavailable")
	want(t, "template", c.do(http.MethodGet, "/api/v1/postmortem-template", "", hdr), http.StatusForbidden, "feature-unavailable")
	want(t, "findings", c.do(http.MethodGet, "/api/v1/security-findings", "", hdr), http.StatusForbidden, "feature-unavailable")
}

// TestIntegrationChannelAllowRestricted: the channel flag is read, set and changed through the API.
func TestIntegrationChannelAllowRestricted(t *testing.T) {
	w := newProjectWorld(t, "apichrestricted")
	c := w.c
	if r := c.do(http.MethodGet, "/api/v1/channels/"+w.chAlpha, "", w.hdr("owner")); r.code != http.StatusOK || r.body["allowRestricted"] != false {
		t.Fatalf("default: %d %s", r.code, r.raw)
	}
	r := c.do(http.MethodPost, "/api/v1/channels", `{"name":"sec","webhookUrl":"https://hooks.slack.com/services/T000/B000/sec","projectId":"`+w.alpha+`","allowRestricted":true,"events":["incident_opened"]}`, w.hdr("owner"))
	if r.code != http.StatusCreated || r.body["allowRestricted"] != true {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPatch, "/api/v1/channels/"+r.body["id"].(string), `{"allowRestricted":false}`, w.hdr("owner")); r.code != http.StatusOK || r.body["allowRestricted"] != false {
		t.Fatalf("update: %d %s", r.code, r.raw)
	}
}
