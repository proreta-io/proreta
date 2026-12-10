package api_test

import (
	"net/http"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// A person with no organization role and no project reaches the organization's incidents only
// through the incident access: read, then work; never projects or monitors.
func TestIntegrationOrganizationIncidentAccess(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("orgincaccess"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	owner := adminSession(c)

	created := c.do(http.MethodPost, "/api/v1/incidents", `{"title":"Database down","severity":"sev1"}`, owner)
	if created.code != http.StatusCreated || created.body["projectId"] != nil || created.body["number"] != float64(1) {
		t.Fatalf("create: %d %s", created.code, created.raw)
	}
	id := created.body["id"].(string)

	token, _ := invite(t, c, owner, "viewer")
	qa, _ := joinByRegister(t, c, token, "qa@example.com")
	qaID := userIDOf(t, c, qa)
	if r := c.do(http.MethodPatch, "/api/v1/members/"+qaID, `{"role":null}`, owner); r.code != http.StatusOK {
		t.Fatalf("drop role: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodGet, "/api/v1/incidents", "", qa); r.code != http.StatusForbidden {
		t.Fatalf("no access, list: %d %s", r.code, r.raw)
	}

	set := func(body string) {
		t.Helper()
		if r := c.do(http.MethodPut, "/api/v1/members/"+qaID+"/incident-access", body, owner); r.code != http.StatusOK {
			t.Fatalf("set %s: %d %s", body, r.code, r.raw)
		}
	}
	set(`{"incidentAccess":"read"}`)
	list := c.do(http.MethodGet, "/api/v1/incidents?organization=true", "", qa)
	if items, _ := list.body["items"].([]any); list.code != http.StatusOK || len(items) != 1 {
		t.Fatalf("read, list: %d %s", list.code, list.raw)
	}
	if r := c.do(http.MethodGet, "/api/v1/incidents/"+id, "", qa); r.code != http.StatusOK {
		t.Fatalf("read, get: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPost, "/api/v1/incidents", `{"title":"x","severity":"sev3"}`, qa); r.code != http.StatusForbidden {
		t.Fatalf("read, create: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodPost, "/api/v1/incidents/"+id+"/status", `{"status":"identified"}`, qa); r.code != http.StatusForbidden {
		t.Fatalf("read, status: %d %s", r.code, r.raw)
	}
	// Projects and their monitors stay closed.
	for _, path := range []string{"/api/v1/projects", "/api/v1/monitors"} {
		r := c.do(http.MethodGet, path, "", qa)
		if items, _ := r.body["items"].([]any); r.code == http.StatusOK && len(items) != 0 {
			t.Fatalf("%s lists %d items", path, len(items))
		}
	}

	set(`{"incidentAccess":"work"}`)
	if r := c.do(http.MethodPost, "/api/v1/incidents", `{"title":"From QA","severity":"sev3"}`, qa); r.code != http.StatusCreated || r.body["number"] != float64(2) {
		t.Fatalf("work, create: %d %s", r.code, r.raw)
	}
	set(`{"incidentAccess":null}`)
	if r := c.do(http.MethodGet, "/api/v1/incidents/"+id, "", qa); r.code == http.StatusOK {
		t.Fatalf("access taken away, get: %d %s", r.code, r.raw)
	}
	// Only maintainers and owners give it.
	vtoken, _ := invite(t, c, owner, "viewer")
	viewer, _ := joinByRegister(t, c, vtoken, "viewer@example.com")
	if r := c.do(http.MethodPut, "/api/v1/members/"+qaID+"/incident-access", `{"incidentAccess":"read"}`, viewer); r.code != http.StatusForbidden {
		t.Fatalf("viewer gives access: %d %s", r.code, r.raw)
	}
}
