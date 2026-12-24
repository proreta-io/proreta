package api_test

import (
	"net/http"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

func TestIntegrationMonitorGapsAPI(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apimonitorgaps"))
	c := newServer(t, env, auth.Options{})
	cookie, csrf := c.login()

	r := c.do(http.MethodPost, "/api/v1/specula", `{"name":"Prod"}`, withCSRF(cookie, csrf))
	if r.code != http.StatusCreated {
		t.Fatalf("create Specula: %d %s", r.code, r.raw)
	}
	specula := r.body["specula"].(map[string]any)["id"].(string)
	r = c.do(http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"m","http":{"url":"https://example.com/"}}`, withCSRF(cookie, csrf))
	if r.code != http.StatusCreated {
		t.Fatalf("create monitor: %d %s", r.code, r.raw)
	}
	monitor := r.body["id"].(string)
	path := "/api/v1/monitors/" + monitor + "/gaps"

	// At the cloud location: an empty list, not null.
	r = c.do(http.MethodGet, path, "", cookie)
	if items, ok := r.body["items"].([]any); r.code != http.StatusOK || !ok || len(items) != 0 {
		t.Fatalf("without a Specula: %d %s", r.code, r.raw)
	}

	// Ten slots of a schedule that ended half an hour ago, no result, and what the Specula reported.
	pgtest.MustExec(t, env.AdminConn(t),
		`INSERT INTO monitor_locations (tenant_id, monitor_id, location_id) SELECT tenant_id, '`+monitor+`', location_id FROM specula_agents WHERE id = '`+specula+`'`,
		`INSERT INTO monitor_schedule_epochs (tenant_id, monitor_id, location_id, epoch, anchor, interval_seconds, active_from, active_until)
		 SELECT tenant_id, '`+monitor+`', location_id, 1, extract(epoch FROM date_trunc('minute', now()) - interval '40 minutes')::bigint, 60,
		        date_trunc('minute', now()) - interval '40 minutes', date_trunc('minute', now()) - interval '30 minutes' FROM specula_agents WHERE id = '`+specula+`'`,
		`INSERT INTO specula_slot_losses (tenant_id, specula_id, hour, kind, reason, count)
		 SELECT tenant_id, id, date_trunc('hour', date_trunc('minute', now()) - interval '40 minutes', 'UTC'), 'missed', 'scheduleExpired', 10 FROM specula_agents WHERE id = '`+specula+`'`)
	r = c.do(http.MethodGet, path+"?range=7d", "", cookie)
	items, _ := r.body["items"].([]any)
	if r.code != http.StatusOK || len(items) != 1 {
		t.Fatalf("one gap: %d %s", r.code, r.raw)
	}
	if g := items[0].(map[string]any); g["skippedSlots"] != 10.0 || g["reason"] != "scheduleExpired" || g["from"].(string) >= g["to"].(string) {
		t.Errorf("gap: %s", r.raw)
	}
}
