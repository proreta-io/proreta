package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// A token reaches only the operations that list bearerAuth, as the user it belongs to, narrowed by
// its scope, and never the session-only ones (including the token management itself).
func TestIntegrationAPITokenOverHTTP(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apitokenhttp"))
	c := newRegistrationServer(t, env, auth.Options{}, true, &lockedBuffer{})
	const xff = "198.51.100.41"
	cookie, csrf, _ := c.register("tokens@example.com")
	sess := map[string]string{"Cookie": cookie["Cookie"], "X-CSRF-Token": csrf, "X-Forwarded-For": xff}
	bearer := func(tok string) map[string]string {
		return map[string]string{"Authorization": "Bearer " + tok, "X-Forwarded-For": xff}
	}
	create := func(scope string) (string, string) {
		t.Helper()
		r := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"agent","scope":"`+scope+`"}`, sess)
		if r.code != http.StatusCreated {
			t.Fatalf("create %s token: %d %s", scope, r.code, r.raw)
		}
		tok, _ := r.body["token"].(string)
		meta, _ := r.body["apiToken"].(map[string]any)
		id, _ := meta["id"].(string)
		if !strings.HasPrefix(tok, "prt_") || id == "" {
			t.Fatalf("create %s token: %s", scope, r.raw)
		}
		return tok, id
	}
	write, writeID := create("write")
	read, _ := create("read")

	const monitor = `{"type":"http","name":"agent monitor","http":{"url":"https://example.com/"}}`
	const randomID = "0192b9c4-7c5e-7000-8000-0000000000ff"

	// Allowed: reads with either scope, a write with the write scope, without a CSRF token.
	for _, tok := range []string{write, read} {
		if r := c.do(http.MethodGet, "/api/v1/monitors", "", bearer(tok)); r.code != http.StatusOK {
			t.Errorf("list monitors: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodGet, "/api/v1/permissions", "", bearer(tok)); r.code != http.StatusOK {
			t.Errorf("permissions: %d %s", r.code, r.raw)
		}
	}
	if r := c.do(http.MethodPost, "/api/v1/monitors", monitor, bearer(write)); r.code == http.StatusUnauthorized || r.code == http.StatusForbidden || r.code == http.StatusBadRequest {
		t.Errorf("create monitor with a write token: %d %s", r.code, r.raw)
	}
	// A change made with a token is audited as the token's user and names the token.
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'monitor.created' AND metadata->>'via' = 'api_token' AND metadata->>'tokenId' = $1`, writeID); n != 1 {
		t.Errorf("monitor.created rows naming the token = %d, want 1", n)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'api_token.created' AND metadata ? 'via'`); n != 0 {
		t.Errorf("a session action carries a token marker: %d rows", n)
	}
	if r := c.do(http.MethodPost, "/api/v1/monitors/"+randomID+"/pause", "", bearer(write)); r.code != http.StatusNotFound {
		t.Errorf("pause an unknown monitor: %d %s", r.code, r.raw)
	}

	// The read scope cannot write: 403 with its own problem type.
	if r := c.do(http.MethodPost, "/api/v1/monitors", monitor, bearer(read)); r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:insufficient-scope" {
		t.Errorf("create monitor with a read token: %d %s", r.code, r.raw)
	}

	// Session-only operations and operations outside the allowlist are closed to a token.
	for _, call := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/v1/auth/me", ""},
		{http.MethodGet, "/api/v1/auth/api-tokens", ""},
		{http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"x","scope":"read"}`},
		{http.MethodDelete, "/api/v1/auth/api-tokens/" + writeID, ""},
		{http.MethodDelete, "/api/v1/channels/" + randomID, ""},
		{http.MethodPost, "/api/v1/invitations", `{"role":"member"}`},
		{http.MethodGet, "/api/v1/admin/stats", ""},
	} {
		if r := c.do(call.method, call.path, call.body, bearer(write)); r.code != http.StatusUnauthorized {
			t.Errorf("%s %s with a token: %d %s, want 401", call.method, call.path, r.code, r.raw)
		}
	}

	// A bad bearer is refused even next to a valid session; a foreign Authorization header is ignored.
	bad := bearer("prt_" + strings.Repeat("A", 43))
	bad["Cookie"], bad["X-CSRF-Token"] = sess["Cookie"], sess["X-CSRF-Token"]
	if r := c.do(http.MethodGet, "/api/v1/monitors", "", bad); r.code != http.StatusUnauthorized {
		t.Errorf("unknown token with a session: %d %s", r.code, r.raw)
	}
	basic := map[string]string{"Authorization": "Basic dXNlcjpwYXNz", "Cookie": sess["Cookie"], "X-CSRF-Token": csrf, "X-Forwarded-For": xff}
	if r := c.do(http.MethodGet, "/api/v1/monitors", "", basic); r.code != http.StatusOK {
		t.Errorf("session next to a basic-auth header: %d %s", r.code, r.raw)
	}

	// The session lists both tokens, never a secret; revoking stops the token at once.
	r := c.do(http.MethodGet, "/api/v1/auth/api-tokens", "", sess)
	if items, _ := r.body["items"].([]any); r.code != http.StatusOK || len(items) != 2 || strings.Contains(r.raw, "prt_") {
		t.Fatalf("list tokens: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodDelete, "/api/v1/auth/api-tokens/"+writeID, "", sess); r.code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodGet, "/api/v1/monitors", "", bearer(write)); r.code != http.StatusUnauthorized {
		t.Errorf("revoked token: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodDelete, "/api/v1/auth/api-tokens/"+writeID, "", sess); r.code != http.StatusNotFound {
		t.Errorf("second revoke: %d %s", r.code, r.raw)
	}
}

func TestIntegrationAPITokenRateLimitOverHTTP(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apitokenrate"))
	c := newRegistrationServer(t, env, auth.Options{}, true, &lockedBuffer{})
	cookie, csrf, _ := c.register("rate@example.com")
	r := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"loop","scope":"read"}`,
		map[string]string{"Cookie": cookie["Cookie"], "X-CSRF-Token": csrf, "X-Forwarded-For": "198.51.100.42"})
	tok, _ := r.body["token"].(string)
	if r.code != http.StatusCreated || tok == "" {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	var limited response
	for range 130 {
		got := c.do(http.MethodGet, "/api/v1/permissions", "", map[string]string{"Authorization": "Bearer " + tok, "X-Forwarded-For": "198.51.100.42"})
		if got.code == http.StatusTooManyRequests {
			limited = got
			break
		}
	}
	if limited.code != http.StatusTooManyRequests || limited.header.Get("Retry-After") == "" || limited.body["type"] != "urn:proreta:problem:rate-limited" {
		t.Fatalf("after 130 requests: %d %v %s, want 429 rate-limited with Retry-After", limited.code, limited.header, limited.raw)
	}
}

// The created-incident metric tells an API token from a session.
func TestIntegrationCreatedIncidentMetricSource(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apitokenmetric"))
	reg := prometheus.NewRegistry()
	c := newRegistrationServer(t, env, auth.Options{Registerer: reg}, true, &lockedBuffer{})
	cookie, csrf, _ := c.register("metric@example.com")
	sess := map[string]string{"Cookie": cookie["Cookie"], "X-CSRF-Token": csrf, "X-Forwarded-For": "198.51.100.43"}
	r := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"ci","scope":"write"}`, sess)
	want(t, "create token", r, http.StatusCreated, "")
	token := map[string]string{"Authorization": "Bearer " + r.body["token"].(string), "X-Forwarded-For": "198.51.100.43"}
	const path, body = "/api/v1/incidents", `{"title":"x","severity":"sev2"}`
	want(t, "with the session", c.do(http.MethodPost, path, body, sess), http.StatusCreated, "")
	for range 2 {
		want(t, "with the token", c.do(http.MethodPost, path, body, token), http.StatusCreated, "")
	}
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, mf := range mfs {
		for _, m := range mf.GetMetric() {
			if mf.GetName() == "proreta_incidents_created_total" && m.GetLabel()[0].GetValue() == "operational" {
				got[m.GetLabel()[1].GetValue()] = m.GetCounter().GetValue()
			}
		}
	}
	if got["manual"] != 1 || got["api"] != 2 {
		t.Fatalf("counted %v, want manual 1 and api 2", got)
	}
}
