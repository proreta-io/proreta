package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

func TestIntegrationHTTPContentAPI(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apicontent"))
	c := newServerKeys(t, env, auth.Options{}, requestKeyring(t))
	cookie, csrf := c.login()
	unsafe := withCSRF(cookie, csrf)

	plain := c.do(http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"Plain","http":{"url":"https://example.com"}}`, unsafe)
	if h, _ := plain.body["http"].(map[string]any); plain.code != http.StatusCreated || h["content"] != nil || h["maxResponseMs"] != nil {
		t.Errorf("a monitor without the settings: %d %s", plain.code, plain.raw)
	}
	empty := c.do(http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"E","http":{"url":"https://example.com","content":{"mode":"contains","value":""}}}`, unsafe)
	if empty.code != http.StatusUnprocessableEntity || !strings.Contains(empty.raw, `"field":"http.content"`) {
		t.Errorf("create with an empty value: %d %s", empty.code, empty.raw)
	}
	r := c.do(http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"API","http":{"url":"https://example.com",`+
		`"content":{"mode":"json_field","field":"status","value":"ok"},"maxResponseMs":800}}`, unsafe)
	if r.code != http.StatusCreated {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	id, _ := r.body["id"].(string)
	path := "/api/v1/monitors/" + id
	for name, got := range map[string]response{"create": r, "get": c.do(http.MethodGet, path, "", cookie)} {
		h, _ := got.body["http"].(map[string]any)
		content, _ := h["content"].(map[string]any)
		if content["mode"] != "json_field" || content["field"] != "status" || content["value"] != "ok" || h["maxResponseMs"] != 800.0 {
			t.Errorf("%s: http = %v", name, h)
		}
	}
	for name, body := range map[string]string{
		"HEAD":          `{"http":{"method":"HEAD"}}`,
		"no field":      `{"http":{"content":{"mode":"json_field","value":"ok"}}}`,
		"field unused":  `{"http":{"content":{"mode":"contains","field":"a","value":"ok"}}}`,
		"unknown mode":  `{"http":{"content":{"mode":"regex","value":"ok"}}}`,
		"limit too big": `{"http":{"maxResponseMs":10001}}`,
	} {
		if u := c.do(http.MethodPatch, path, body, unsafe); u.code != http.StatusUnprocessableEntity && u.code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, u.code, u.raw)
		}
	}
	u := c.do(http.MethodPatch, path, `{"http":{"content":{"mode":"contains","value":""},"maxResponseMs":0}}`, unsafe)
	if h, _ := u.body["http"].(map[string]any); u.code != http.StatusOK || h["content"] != nil || h["maxResponseMs"] != nil {
		t.Errorf("remove: %d %s", u.code, u.raw)
	}
}

// A Specula that connected and cannot run the check of a monitor: the API says so, and only then.
func TestIntegrationSpeculaUpgradeRequired(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiupgrade"))
	c := newServerKeys(t, env, auth.Options{}, requestKeyring(t))
	cookie, csrf := c.login()
	unsafe := withCSRF(cookie, csrf)
	admin := env.AdminConn(t)
	s := c.do(http.MethodPost, "/api/v1/specula", `{"name":"Office","allProjects":true}`, unsafe)
	sp, _ := s.body["specula"].(map[string]any)
	speculaID, _ := sp["id"].(string)
	if s.code != http.StatusCreated || speculaID == "" {
		t.Fatalf("specula: %d %s", s.code, s.raw)
	}
	create := func(body string) string {
		t.Helper()
		r := c.do(http.MethodPost, "/api/v1/monitors", strings.Replace(body, "{", `{"location":{"type":"specula","speculaId":"`+speculaID+`"},`, 1), unsafe)
		id, _ := r.body["id"].(string)
		if r.code != http.StatusCreated {
			t.Fatalf("create: %d %s", r.code, r.raw)
		}
		return id
	}
	content := create(`{"type":"http","name":"C","http":{"url":"http://svc.internal","content":{"mode":"contains","value":"ok"}}}`)
	limit := create(`{"type":"http","name":"L","http":{"url":"http://svc.internal","maxResponseMs":500}}`)
	tcp := create(`{"type":"tcp","name":"T","tcp":{"host":"svc.internal","port":22}}`)
	probe := create(`{"type":"tcp","name":"P","tcp":{"host":"svc.internal","port":22,"expect":{"mode":"contains","value":"SSH"}}}`)
	for _, step := range []struct {
		name, seen, caps string
		upgrade          map[string]bool
	}{
		{"never connected", "NULL", "{}", nil},
		{"0.x", "now()", "{}", map[string]bool{content: true, tcp: true, probe: true}},
		{"tcp only", "now()", "{tcp}", map[string]bool{content: true, probe: true}},
		{"before content", "now()", "{tcp,tcp/probe,schedule/1}", map[string]bool{content: true}},
		{"current", "now()", "{tcp,tcp/probe,http/content,schedule/1}", nil},
		{"revoked", "now(), revoked_at = now()", "{}", nil},
	} {
		pgtest.MustExec(t, admin, `UPDATE specula_agents SET last_seen_at = `+step.seen+`, capabilities = '`+step.caps+`' WHERE id = '`+speculaID+`'`)
		for _, id := range []string{content, limit, tcp, probe} {
			r := c.do(http.MethodGet, "/api/v1/monitors/"+id, "", cookie)
			loc, _ := r.body["location"].(map[string]any)
			if got := loc["upgradeRequired"] == true; got != step.upgrade[id] {
				t.Errorf("%s: %v upgradeRequired = %v", step.name, r.body["name"], loc["upgradeRequired"])
			}
		}
	}
}
