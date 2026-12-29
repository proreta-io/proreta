package api_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/admin"
	"github.com/proreta-io/proreta/backend/internal/api"
	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/monitors"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/platformsettings"
	"github.com/proreta-io/proreta/backend/internal/projects"
	"github.com/proreta-io/proreta/backend/internal/queries"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// newAdminServer wires the admin panel next to registration, monitors and heartbeats.
func newAdminServer(t *testing.T, env *pgtest.Env, logs *lockedBuffer) *client {
	t.Helper()
	return newAdminServerWith(t, env, logs, func(*api.Config) {})
}

// newAdminServerWith is newAdminServer with a change to the api configuration.
func newAdminServerWith(t *testing.T, env *pgtest.Env, logs *lockedBuffer, mod func(*api.Config)) *client {
	t.Helper()
	ctx := context.Background()
	pool := env.Pool(t, env.APIURL, 8)
	log := logging.New(logs, slog.LevelDebug)
	svc, err := auth.NewService(pool, auth.Options{SessionTTL: time.Hour, Logger: log})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := crypto.HashPassword(adminPassword, crypto.Argon2Params{Memory: 64, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.BootstrapAdmin(ctx, adminLogin, hash); err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, env.AdminConn(t), `UPDATE users SET password_must_change = false WHERE email = '`+adminLogin+`'`)
	registration := platformsettings.NewRegistration(pool, true, log)
	keys, err := crypto.NewKeyring(map[string][]byte{"k1": bytes.Repeat([]byte{7}, 32)}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	plansSvc, speculaSvc := plans.NewService(pool), specula.NewService(pool)
	channelsSvc := notify.NewService(pool, keys, &fakeSlack{}, "https://proreta.example.com")
	pagesSvc := statuspages.NewService(pool, statuspages.Options{HashParams: &testHashParams})
	adminSvc, err := admin.NewService(pool, svc, admin.Options{Logger: log, Registerer: prometheus.NewRegistry(), Registration: registration, Projects: projects.NewService(pool),
		Plans: plansSvc, Channels: channelsSvc, Specula: speculaSvc, StatusPages: pagesSvc})
	if err != nil {
		t.Fatal(err)
	}
	sched := scheduler.New()
	cfg := api.Config{Version: "test", Commit: "test", CookieSecure: true, TrustedProxyHops: 1, RegistrationEnabled: true, PublicURL: heartbeatPublicURL}
	mod(&cfg)
	h, err := api.NewHandler(cfg,
		api.Deps{Auth: svc, Monitors: monitors.NewService(pool, sched, incidents.NewService(sched)), Queries: queries.New(pool, nil),
			Plans: plansSvc, Projects: projects.NewService(pool), Specula: speculaSvc, Channels: channelsSvc, StatusPages: pagesSvc, Admin: adminSvc, Registration: registration, Logger: log, Pings: api.NewPingMetrics(prometheus.NewRegistry())})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &client{t: t, srv: srv}
}

// adminCalls are one concrete request per admin operation of the contract.
func adminCalls(t *testing.T, tenantID, userID string) []struct{ method, path, body string } {
	t.Helper()
	spec, err := gen.GetSpec()
	if err != nil {
		t.Fatal(err)
	}
	var out []struct{ method, path, body string }
	for _, path := range spec.Paths.InMatchingOrder() {
		if !strings.HasPrefix(path, "/api/v1/admin/") {
			continue
		}
		for method := range spec.Paths.Value(path).Operations() {
			body := ""
			switch {
			case strings.Contains(path, "/specula"):
				switch method {
				case http.MethodPost, http.MethodPatch:
					body = `{"name":"Prod"}`
				}
			case strings.Contains(path, "/auth-domains/") && method == http.MethodPatch:
				body = `{"enabled":false}`
			case strings.Contains(path, "/projects"):
				switch method {
				case http.MethodPost, http.MethodPatch:
					body = `{"name":"Payments"}`
				case http.MethodPut:
					body = `{"role":"member"}`
				}
			case method == http.MethodPatch:
				body = `{"status":"suspended"}`
			case method == http.MethodPut && strings.HasSuffix(path, "/email"):
				body = `{"host":"smtp.example.com","port":587,"tls":"starttls","from":"proreta@example.com"}`
			case method == http.MethodPut && strings.HasSuffix(path, "/telegram-bot"):
				body = `{"token":"7001:abcdefghijklmnopqrstuvwxyz"}`
			case method == http.MethodPut && strings.HasSuffix(path, "/features"):
				body = `{"sendInvitations":false,"sendEmailVerification":false,"allowPasswordReset":false}`
			case method == http.MethodPut && strings.HasSuffix(path, "/registration"):
				body = `{"enabled":false}`
			case method == http.MethodPut && strings.HasSuffix(path, "/retention"):
				body = `{"deliveryDays":10,"rollupMonths":6}`
			case method == http.MethodPost && (strings.HasSuffix(path, "/disable") || strings.HasSuffix(path, "/enable")):
				body = `{"reason":"abuse report"}`
			case method == http.MethodPost && strings.HasSuffix(path, "/plans"):
				body = `{"key":"gold","name":"Gold","limits":` + planLimitsJSON + `}`
			case method == http.MethodPut && strings.Contains(path, "/plans/"):
				body = `{"name":"Gold","limits":` + planLimitsJSON + `}`
			case method == http.MethodPut && strings.HasSuffix(path, "/platform-admin"):
				body = `{"enabled":true}`
			case method == http.MethodPut && strings.Contains(path, "/members/"):
				body = `{"role":"member"}`
			case method == http.MethodPost && strings.HasSuffix(path, "/members"):
				body = `{"email":"someone@example.com","role":"member"}`
			case method == http.MethodPost && strings.HasSuffix(path, "/admin/organizations"):
				body = `{"name":"New","ownerEmail":"someone@example.com"}`
			case method == http.MethodPost && strings.HasSuffix(path, "/invitations"):
				body = `{"role":"member"}`
			}
			out = append(out, struct{ method, path, body string }{method,
				strings.NewReplacer("{tenantId}", tenantID, "{organizationId}", tenantID, "{userId}", userID, "{invitationId}", userID, "{projectId}", userID, "{domainId}", userID, "{speculaId}", userID, "{key}", "capped").Replace(path), body})
		}
	}
	if len(out) != 61 {
		t.Fatalf("%d admin operations in the spec, want 61", len(out))
	}
	return out
}

// Every admin operation answers 401 without a session and 403 to a registered user (with a valid
// CSRF token), changes nothing, and the admin's own answers work.
func TestIntegrationAdminOperationsRefuseNonAdmins(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiadminguard"))
	logs := &lockedBuffer{}
	c := newAdminServer(t, env, logs)
	userCookie, userCSRF, reg := c.register("owner@tenant.example")
	tenant := reg.body["organization"].(map[string]any)["id"].(string)
	user := reg.body["user"].(map[string]any)["id"].(string)
	if v, ok := reg.body["user"].(map[string]any)["isPlatformAdmin"]; !ok || v != false {
		t.Fatalf("registered user isPlatformAdmin = %v (present %v)", v, ok)
	}
	for _, call := range adminCalls(t, tenant, user) {
		if r := c.do(call.method, call.path, call.body, map[string]string{"X-CSRF-Token": "x"}); r.code != http.StatusUnauthorized {
			t.Errorf("%s %s without session: %d %s", call.method, call.path, r.code, r.raw)
		}
		r := c.do(call.method, call.path, call.body, withCSRF(userCookie, userCSRF))
		if r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:forbidden" {
			t.Errorf("%s %s as a registered user: %d %s", call.method, call.path, r.code, r.raw)
		}
	}
	if n := countRows(t, env, `SELECT count(*) FROM tenants WHERE status <> 'active' OR deleted_at IS NOT NULL`); n != 0 {
		t.Fatalf("%d tenants changed by refused calls", n)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action LIKE 'admin.%'`); n != 0 {
		t.Fatalf("%d admin audit rows after refused calls", n)
	}
	// The registered user's session still works and its own data is untouched.
	if r := c.do(http.MethodGet, "/api/v1/monitors", "", userCookie); r.code != http.StatusOK {
		t.Fatalf("user session after refusals: %d", r.code)
	}

	adminCookie, adminCSRF := c.login()
	me := c.do(http.MethodGet, "/api/v1/auth/me", "", adminCookie)
	if me.body["user"].(map[string]any)["isPlatformAdmin"] != true {
		t.Fatalf("admin me: %s", me.raw)
	}
	// A CSRF token is still required from the admin (no exemption).
	if r := c.do(http.MethodDelete, "/api/v1/admin/organizations/"+tenant, "", adminCookie); r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:csrf" {
		t.Fatalf("admin delete without csrf: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodGet, "/api/v1/admin/stats", "", withCSRF(adminCookie, adminCSRF)); r.code != http.StatusOK {
		t.Fatalf("admin stats: %d %s", r.code, r.raw)
	}
}

// The platform admin turns self-service registration on and off without a restart; the choice
// wins over the environment value and can be removed again. Invitations are not affected.
func TestIntegrationAdminRegistrationSwitch(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiadminregistration"))
	c := newAdminServer(t, env, &lockedBuffer{})
	adminCookie, adminCSRF := c.login()
	ah := withCSRF(adminCookie, adminCSRF)
	const path = "/api/v1/admin/registration"

	r := c.do(http.MethodGet, path, "", ah)
	if r.code != http.StatusOK || r.body["effective"] != true || r.body["source"] != "environment" || r.body["environmentValue"] != true || r.body["updatedAt"] != nil {
		t.Fatalf("initial: %d %s", r.code, r.raw)
	}
	publicOpen := func() bool {
		return c.do(http.MethodGet, "/api/v1/public/config", "", nil).body["registrationEnabled"] == true
	}
	if !publicOpen() {
		t.Fatal("registration must follow the environment value at first")
	}

	r = c.do(http.MethodPut, path, `{"enabled":false}`, ah)
	if r.code != http.StatusOK || r.body["effective"] != false || r.body["source"] != "database" || r.body["environmentValue"] != true || r.body["updatedAt"] == nil {
		t.Fatalf("turn off: %d %s", r.code, r.raw)
	}
	if publicOpen() {
		t.Fatal("public config still offers registration")
	}
	if r := c.do(http.MethodPost, "/api/v1/auth/register", registerBody("late@tenant.example", ownerPassword), map[string]string{"X-Forwarded-For": "198.51.100.21"}); r.code != http.StatusForbidden ||
		r.body["type"] != "urn:proreta:problem:registration-disabled" {
		t.Fatalf("register while off: %d %s", r.code, r.raw)
	}
	// Unchanged value: nothing is written, nothing is audited.
	c.do(http.MethodPut, path, `{"enabled":false}`, ah)

	if r := c.do(http.MethodPut, path, `{}`, ah); r.code != http.StatusBadRequest {
		t.Fatalf("missing enabled: %d %s", r.code, r.raw)
	}

	r = c.do(http.MethodPut, path, `{"enabled":null}`, ah)
	if r.code != http.StatusOK || r.body["effective"] != true || r.body["source"] != "environment" {
		t.Fatalf("follow the environment: %d %s", r.code, r.raw)
	}
	if !publicOpen() {
		t.Fatal("registration did not reopen")
	}
	if r := c.do(http.MethodPost, "/api/v1/auth/register", registerBody("again@tenant.example", ownerPassword), map[string]string{"X-Forwarded-For": "198.51.100.22"}); r.code != http.StatusCreated {
		t.Fatalf("register while on: %d %s", r.code, r.raw)
	}

	// Two changes, two audit rows (the repeated value wrote none).
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'admin.registration_settings.updated'`); n != 2 {
		t.Fatalf("audit rows = %d, want 2 (environment to disabled, disabled to environment)", n)
	}
}

// The platform admin reads and changes the retention of finished data: defaults until a value is
// chosen, out-of-range numbers are refused (422 with the field), null returns to the default,
// and an unchanged request writes no audit row.
func TestIntegrationAdminRetentionSettings(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiadminretention"))
	c := newAdminServer(t, env, &lockedBuffer{})
	adminCookie, adminCSRF := c.login()
	ah := withCSRF(adminCookie, adminCSRF)
	const path = "/api/v1/admin/retention"

	r := c.do(http.MethodGet, path, "", ah)
	if r.code != http.StatusOK || r.body["deliveryDays"] != float64(30) || r.body["rollupMonths"] != float64(13) ||
		r.body["deliveryDefault"] != true || r.body["rollupDefault"] != true || r.body["updatedAt"] != nil {
		t.Fatalf("initial: %d %s", r.code, r.raw)
	}
	r = c.do(http.MethodPut, path, `{"deliveryDays":14,"rollupMonths":null}`, ah)
	if r.code != http.StatusOK || r.body["deliveryDays"] != float64(14) || r.body["deliveryDefault"] != false ||
		r.body["rollupMonths"] != float64(13) || r.body["rollupDefault"] != true || r.body["updatedAt"] == nil {
		t.Fatalf("set: %d %s", r.code, r.raw)
	}
	for _, body := range []string{`{"deliveryDays":6,"rollupMonths":null}`, `{"deliveryDays":366,"rollupMonths":null}`, `{"deliveryDays":null,"rollupMonths":3}`, `{"deliveryDays":null,"rollupMonths":61}`} {
		if r := c.do(http.MethodPut, path, body, ah); r.code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d %s, want 422", body, r.code, r.raw)
		}
	}
	if r := c.do(http.MethodPut, path, `{"deliveryDays":14}`, ah); r.code != http.StatusBadRequest {
		t.Fatalf("missing rollupMonths: %d %s", r.code, r.raw)
	}
	// Unchanged: nothing is audited.
	c.do(http.MethodPut, path, `{"deliveryDays":14,"rollupMonths":null}`, ah)
	r = c.do(http.MethodPut, path, `{"deliveryDays":null,"rollupMonths":null}`, ah)
	if r.code != http.StatusOK || r.body["deliveryDays"] != float64(30) || r.body["deliveryDefault"] != true {
		t.Fatalf("back to the defaults: %d %s", r.code, r.raw)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'admin.retention_settings.updated'`); n != 2 {
		t.Fatalf("audit rows = %d, want 2", n)
	}
}

func TestIntegrationAdminPanel(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiadmin"))
	logs := &lockedBuffer{}
	c := newAdminServer(t, env, logs)
	ctx := context.Background()
	adminCookie, adminCSRF := c.login()
	ah := withCSRF(adminCookie, adminCSRF)

	// Three registered tenants; the first gets an http monitor and a heartbeat.
	userCookie, userCSRF, reg := c.register("alice@alpha.example")
	tenantA := reg.body["organization"].(map[string]any)["id"].(string)
	userA := reg.body["user"].(map[string]any)["id"].(string)
	_, _, regB := c.register("bob@beta.example")
	tenantB := regB.body["organization"].(map[string]any)["id"].(string)
	c.register("carol@gamma.example")
	pgtest.MustExec(t, env.AdminConn(t), pgtest.CappedPlanSQL, `UPDATE tenants SET plan_key = 'capped' WHERE slug <> 'default'`)
	uh := withCSRF(userCookie, userCSRF)
	if r := c.do(http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"Site","http":{"url":"https://example.com"}}`, uh); r.code != http.StatusCreated {
		t.Fatalf("create monitor: %d %s", r.code, r.raw)
	}
	hb := c.do(http.MethodPost, "/api/v1/monitors", `{"type":"heartbeat","name":"Watchdog","heartbeat":{}}`, uh)
	if hb.code != http.StatusCreated {
		t.Fatalf("create heartbeat: %d %s", hb.code, hb.raw)
	}
	pingPath, _ := tokenOf(t, hb.body["heartbeat"].(map[string]any)["pingUrl"])

	t.Run("stats", func(t *testing.T) {
		r := c.do(http.MethodGet, "/api/v1/admin/stats", "", ah)
		if r.code != http.StatusOK || fmt.Sprint(r.body["organizations"]) != "map[active:4 deleted:0 suspended:0 total:4]" ||
			r.body["users"] != float64(4) || r.body["monitors"] != float64(1) || r.body["heartbeats"] != float64(1) {
			t.Fatalf("stats: %d %s", r.code, r.raw)
		}
		if !strings.Contains(r.raw, `{"key":"capped","name":"Capped","organizations":3}`) || !strings.Contains(r.raw, `{"key":"internal","name":"Internal","organizations":1}`) {
			t.Fatalf("stats plans: %s", r.raw)
		}
	})

	t.Run("list, search and pagination", func(t *testing.T) {
		r := c.do(http.MethodGet, "/api/v1/admin/organizations", "", ah)
		items, _ := r.body["items"].([]any)
		if r.code != http.StatusOK || len(items) != 4 || r.body["total"] != float64(4) || r.body["limit"] != float64(25) || r.body["offset"] != float64(0) {
			t.Fatalf("list: %d %s", r.code, r.raw)
		}
		first := items[0].(map[string]any)
		if first["name"] != "gamma.example" || first["planKey"] != "capped" || first["status"] != "active" || first["deletedAt"] != nil {
			t.Fatalf("newest first: %v", first)
		}
		r = c.do(http.MethodGet, "/api/v1/admin/organizations?limit=2&offset=2", "", ah)
		items, _ = r.body["items"].([]any)
		if len(items) != 2 || r.body["total"] != float64(4) || items[1].(map[string]any)["slug"] != "default" {
			t.Fatalf("page 2: %s", r.raw)
		}
		r = c.do(http.MethodGet, "/api/v1/admin/organizations?offset=40", "", ah)
		if items, _ := r.body["items"].([]any); len(items) != 0 || r.body["total"] != float64(4) {
			t.Fatalf("past the end: %s", r.raw)
		}
		r = c.do(http.MethodGet, "/api/v1/admin/organizations?query=ALICE%40alpha", "", ah)
		items, _ = r.body["items"].([]any)
		if len(items) != 1 || items[0].(map[string]any)["id"] != tenantA {
			t.Fatalf("search by member login: %s", r.raw)
		}
		a := items[0].(map[string]any)
		if a["users"] != float64(1) || a["monitors"] != float64(1) || a["heartbeats"] != float64(1) {
			t.Fatalf("usage of A: %v", a)
		}
		for _, q := range []string{"limit=0", "limit=101", "offset=-1", "includeDeleted=maybe", "query=" + strings.Repeat("x", 201)} {
			if r := c.do(http.MethodGet, "/api/v1/admin/organizations?"+q, "", ah); r.code != http.StatusBadRequest {
				t.Errorf("%s: %d %s", q, r.code, r.raw)
			}
		}
		if r := c.do(http.MethodGet, "/api/v1/admin/organizations/not-a-uuid", "", ah); r.code != http.StatusBadRequest {
			t.Errorf("bad id: %d", r.code)
		}
		if r := c.do(http.MethodGet, "/api/v1/admin/organizations/0192b9c4-7c5e-7000-8000-000000000999", "", ah); r.code != http.StatusNotFound {
			t.Errorf("unknown tenant: %d %s", r.code, r.raw)
		}
	})

	t.Run("validation and guard rails", func(t *testing.T) {
		for body, field := range map[string]string{
			`{}`:                     "planKey",
			`{"planKey":"gold"}`:     "planKey",
			`{"status":"paused"}`:    "status",
			`{"status":"SUSPENDED"}`: "status",
		} {
			r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, body, ah)
			fe, _ := r.body["fieldErrors"].([]any)
			if r.code != http.StatusUnprocessableEntity || len(fe) == 0 || fe[0].(map[string]any)["field"] != field {
				t.Errorf("%s: %d %s", body, r.code, r.raw)
			}
		}
		if r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, `{"plan":"capped"}`, ah); r.code != http.StatusBadRequest {
			t.Errorf("unknown field: %d", r.code)
		}
		var defaultID string
		if err := env.AdminConn(t).QueryRow(ctx, `SELECT id::text FROM tenants WHERE slug = 'default'`).Scan(&defaultID); err != nil {
			t.Fatal(err)
		}
		for _, rq := range []struct{ method, body string }{{http.MethodPatch, `{"status":"suspended"}`}, {http.MethodDelete, ""}} {
			r := c.do(rq.method, "/api/v1/admin/organizations/"+defaultID, rq.body, ah)
			if r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:protected-organization" {
				t.Errorf("%s default: %d %s", rq.method, r.code, r.raw)
			}
		}
		// The system admin changes its own password.
		var adminID string
		if err := env.AdminConn(t).QueryRow(ctx, `SELECT id::text FROM users WHERE email = 'admin'`).Scan(&adminID); err != nil {
			t.Fatal(err)
		}
		r := c.do(http.MethodPost, "/api/v1/admin/users/"+adminID+"/reset-password", "", ah)
		if r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:system-admin" || !strings.Contains(fmt.Sprint(r.body["detail"]), "Profile") {
			t.Fatalf("reset of the system admin: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodPost, "/api/v1/admin/users/0192b9c4-7c5e-7000-8000-000000000999/reset-password", "", ah); r.code != http.StatusNotFound {
			t.Fatalf("reset of an unknown user: %d %s", r.code, r.raw)
		}
	})

	t.Run("password reset", func(t *testing.T) {
		r := c.do(http.MethodGet, "/api/v1/admin/organizations/"+tenantA+"/users", "", ah)
		items, _ := r.body["items"].([]any)
		if r.code != http.StatusOK || len(items) != 1 || items[0].(map[string]any)["login"] != "alice@alpha.example" ||
			items[0].(map[string]any)["role"] != "owner" || items[0].(map[string]any)["isPlatformAdmin"] != false {
			t.Fatalf("users: %d %s", r.code, r.raw)
		}
		r = c.do(http.MethodPost, "/api/v1/admin/users/"+userA+"/reset-password", "", ah)
		password, _ := r.body["temporaryPassword"].(string)
		if r.code != http.StatusOK || len(password) < 20 {
			t.Fatalf("reset: %d %s", r.code, r.raw)
		}
		if r.header.Get("Cache-Control") != "no-store" {
			t.Fatalf("Cache-Control = %q", r.header.Get("Cache-Control"))
		}
		// The user's old session is gone, the old password fails, the temporary one works.
		if r := c.do(http.MethodGet, "/api/v1/monitors", "", userCookie); r.code != http.StatusUnauthorized {
			t.Fatalf("old session after reset: %d", r.code)
		}
		if r := c.do(http.MethodPost, "/api/v1/auth/login", `{"login":"alice@alpha.example","password":"`+ownerPassword+`"}`, nil); r.code != http.StatusUnauthorized {
			t.Fatalf("old password after reset: %d", r.code)
		}
		login := c.do(http.MethodPost, "/api/v1/auth/login", `{"login":"alice@alpha.example","password":"`+password+`"}`, nil)
		if login.code != http.StatusOK {
			t.Fatalf("temporary password login: %d %s", login.code, login.raw)
		}
		userCookie, userCSRF = session(t, login)
		uh = withCSRF(userCookie, userCSRF)
		// The temporary password has to be replaced before anything else works.
		if login.body["mustChangePassword"] != true {
			t.Fatalf("temporary password login: %s", login.raw)
		}
		if r := c.do(http.MethodGet, "/api/v1/monitors", "", userCookie); r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:password-change-required" {
			t.Fatalf("monitors with a temporary password: %d %s", r.code, r.raw)
		}
		cr := c.do(http.MethodPost, "/api/v1/auth/password", `{"currentPassword":"`+password+`","newPassword":"a fresh passphrase for alice"}`, uh)
		if cr.code != http.StatusOK || cr.body["mustChangePassword"] != false {
			t.Fatalf("change of the temporary password: %d %s", cr.code, cr.raw)
		}
		userCookie, userCSRF = session(t, cr)
		uh = withCSRF(userCookie, userCSRF)
		// The temporary password satisfies the registration policy (it could be registered).
		if r := c.do(http.MethodPost, "/api/v1/auth/register", registerBody("dave@delta.example", password), map[string]string{"X-Forwarded-For": "198.51.100.30"}); r.code != http.StatusCreated {
			t.Fatalf("temporary password against the policy: %d %s", r.code, r.raw)
		}
		if strings.Contains(logs.String(), password) {
			t.Fatal("the temporary password is in the logs")
		}
		var leaks int
		if err := env.AdminConn(t).QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE metadata::text LIKE '%' || $1 || '%' OR metadata::text LIKE '%argon2%'`, password).Scan(&leaks); err != nil || leaks != 0 {
			t.Fatalf("audit rows with the password or a hash: %d %v", leaks, err)
		}
		if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'admin.user.password_reset' AND tenant_id = $1 AND host(ip) IS NOT NULL`, tenantA); n != 1 {
			t.Fatalf("password reset audit rows: %d", n)
		}
	})

	t.Run("plan downgrade keeps data and blocks only new creations", func(t *testing.T) {
		r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, `{"planKey":"internal"}`, ah)
		if r.code != http.StatusOK || r.body["planKey"] != "internal" || r.body["planName"] != "Internal" {
			t.Fatalf("upgrade: %d %s", r.code, r.raw)
		}
		for i := range 3 {
			if r := c.do(http.MethodPost, "/api/v1/monitors", fmt.Sprintf(`{"type":"http","name":"m%d","http":{"url":"https://example.com/%d"}}`, i, i), uh); r.code != http.StatusCreated {
				t.Fatalf("create on internal: %d %s", r.code, r.raw)
			}
		}
		if r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, `{"planKey":"capped"}`, ah); r.code != http.StatusOK || r.body["monitors"] != float64(4) {
			t.Fatalf("downgrade: %d %s", r.code, r.raw)
		}
		u := c.do(http.MethodGet, "/api/v1/usage", "", userCookie)
		if fmt.Sprint(u.body["usage"]) != "map[channels:0 heartbeats:1 members:1 monitors:4 projects:1 specula:0 statusPageDomains:0 statusPages:0]" || fmt.Sprint(u.body["limits"]) != "map[channels:1 heartbeats:1 members:3 monitors:3 projects:50 specula:1 statusPageDomains:0 statusPages:1]" {
			t.Fatalf("usage over the limit: %s", u.raw)
		}
		if r := c.do(http.MethodPost, "/api/v1/monitors", `{"type":"http","name":"one more","http":{"url":"https://example.com/x"}}`, uh); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:plan-limit-reached" {
			t.Fatalf("create above the new limit: %d %s", r.code, r.raw)
		}
		// Existing monitors keep working: editing one is allowed.
		l := c.do(http.MethodGet, "/api/v1/monitors", "", userCookie)
		id := l.body["items"].([]any)[0].(map[string]any)["id"].(string)
		if r := c.do(http.MethodPatch, "/api/v1/monitors/"+id, `{"name":"renamed"}`, uh); r.code != http.StatusOK {
			t.Fatalf("edit above the limit: %d %s", r.code, r.raw)
		}
		if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'admin.organization.plan_changed' AND tenant_id = $1`, tenantA); n != 2 {
			t.Fatalf("plan audit rows: %d", n)
		}
	})

	t.Run("the internal plan can be assigned and is audited", func(t *testing.T) {
		if r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, `{"planKey":"internal"}`, ah); r.code != http.StatusOK || r.body["planKey"] != "internal" || r.body["planName"] != "Internal" {
			t.Fatalf("assign internal: %d %s", r.code, r.raw)
		}
		if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'admin.organization.plan_changed' AND tenant_id = $1 AND metadata->>'to' = 'internal'`, tenantA); n < 1 {
			t.Fatalf("internal audit rows: %d", n)
		}
	})

	t.Run("a plan change waits for a quota check holding the tenant row", func(t *testing.T) {
		admin := env.AdminConn(t)
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		// What plans.CheckCreate does in a create transaction.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM tenants WHERE id = $1 FOR UPDATE`, tenantB); err != nil {
			t.Fatal(err)
		}
		done := make(chan response, 1)
		go func() {
			done <- c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantB, `{"planKey":"internal"}`, ah)
		}()
		select {
		case r := <-done:
			t.Fatalf("plan change did not wait for the row lock: %d %s", r.code, r.raw)
		case <-time.After(300 * time.Millisecond):
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if r := <-done; r.code != http.StatusOK || r.body["planKey"] != "internal" {
			t.Fatalf("plan change after the lock: %d %s", r.code, r.raw)
		}
	})

	t.Run("suspension", func(t *testing.T) {
		r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, `{"status":"suspended"}`, ah)
		if r.code != http.StatusOK || r.body["status"] != "suspended" {
			t.Fatalf("suspend: %d %s", r.code, r.raw)
		}
		// The existing session is refused, a wrong password is the generic failure, the right
		// password is told about the suspension.
		if r := c.do(http.MethodGet, "/api/v1/monitors", "", userCookie); r.code != http.StatusUnauthorized {
			t.Fatalf("session of a suspended tenant: %d", r.code)
		}
		if r := c.do(http.MethodPost, "/api/v1/auth/login", `{"login":"alice@alpha.example","password":"wrong password here"}`, nil); r.code != http.StatusUnauthorized ||
			r.body["type"] != "urn:proreta:problem:invalid-credentials" {
			t.Fatalf("wrong password, suspended tenant: %d %s", r.code, r.raw)
		}
		// The ping of its heartbeat is answered like a paused one: 204, nothing recorded.
		if r := c.do(http.MethodGet, pingPath, "", nil); r.code != http.StatusNoContent {
			t.Fatalf("ping of a suspended tenant: %d %s", r.code, r.raw)
		}
		if n := countRows(t, env, `SELECT count(*) FROM heartbeat_tokens WHERE tenant_id = $1 AND last_ping_at IS NOT NULL`, tenantA); n != 0 {
			t.Fatalf("ping recorded for a suspended tenant")
		}
		r = c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, `{"status":"active"}`, ah)
		if r.code != http.StatusOK || r.body["status"] != "active" {
			t.Fatalf("unsuspend: %d %s", r.code, r.raw)
		}
		time.Sleep(1100 * time.Millisecond) // one ping per token per second
		if r := c.do(http.MethodGet, pingPath, "", nil); r.code != http.StatusNoContent {
			t.Fatalf("ping after unsuspend: %d", r.code)
		}
		if n := countRows(t, env, `SELECT count(*) FROM heartbeat_tokens WHERE tenant_id = $1 AND last_ping_at IS NOT NULL`, tenantA); n != 1 {
			t.Fatalf("ping not recorded after unsuspend")
		}
		if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE tenant_id = $1 AND action IN ('admin.organization.suspended', 'admin.organization.unsuspended')`, tenantA); n != 2 {
			t.Fatalf("suspension audit rows: %d", n)
		}
	})

	t.Run("soft delete", func(t *testing.T) {
		if r := c.do(http.MethodDelete, "/api/v1/admin/organizations/"+tenantA, "", ah); r.code != http.StatusNoContent {
			t.Fatalf("delete: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodDelete, "/api/v1/admin/organizations/"+tenantA, "", ah); r.code != http.StatusNoContent {
			t.Fatalf("delete again: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenantA, `{"planKey":"internal"}`, ah); r.code != http.StatusConflict ||
			r.body["type"] != "urn:proreta:problem:organization-deleted" {
			t.Fatalf("patch of a deleted tenant: %d %s", r.code, r.raw)
		}
		g := c.do(http.MethodGet, "/api/v1/admin/organizations/"+tenantA, "", ah)
		if g.code != http.StatusOK || g.body["deletedAt"] == nil || g.body["status"] != "suspended" || g.body["monitors"] != float64(4) {
			t.Fatalf("deleted tenant: %d %s", g.code, g.raw)
		}
		if r := c.do(http.MethodGet, "/api/v1/admin/organizations?query=alpha", "", ah); r.body["total"] != float64(0) {
			t.Fatalf("deleted tenant listed by default: %s", r.raw)
		}
		if r := c.do(http.MethodGet, "/api/v1/admin/organizations?query=alpha&includeDeleted=true", "", ah); r.body["total"] != float64(1) {
			t.Fatalf("deleted tenant with includeDeleted: %s", r.raw)
		}
		if r := c.do(http.MethodPost, "/api/v1/auth/login", `{"login":"alice@alpha.example","password":"wrong password here"}`, nil); r.code != http.StatusUnauthorized {
			t.Fatalf("wrong password, deleted tenant: %d %s", r.code, r.raw)
		}
		var password string
		r := c.do(http.MethodPost, "/api/v1/admin/users/"+userA+"/reset-password", "", ah)
		password, _ = r.body["temporaryPassword"].(string)
		if r.code != http.StatusOK {
			t.Fatalf("reset in a deleted tenant: %d %s", r.code, r.raw)
		}
		l := c.do(http.MethodPost, "/api/v1/auth/login", `{"login":"alice@alpha.example","password":"`+password+`"}`, nil)
		if l.code != http.StatusForbidden || l.body["type"] != "urn:proreta:problem:account-suspended" {
			t.Fatalf("right password, deleted tenant: %d %s", l.code, l.raw)
		}
		if n := countRows(t, env, `SELECT count(*) FROM monitors WHERE tenant_id = $1 AND deleted_at IS NULL`, tenantA); n != 5 {
			t.Fatalf("monitors of a deleted tenant: %d, want all 5 kept", n)
		}
	})

	// Other tenants are unaffected by all of it.
	if r := c.do(http.MethodPost, "/api/v1/auth/login", `{"login":"bob@beta.example","password":"`+ownerPassword+`"}`, nil); r.code != http.StatusOK {
		t.Fatalf("other tenant login: %d %s", r.code, r.raw)
	}
}

// The generated first password of the platform admin has to be replaced before the panel opens.
func TestIntegrationPlatformAdminFirstSignIn(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiadminfirst"))
	c := newAdminServer(t, env, &lockedBuffer{})
	pgtest.MustExec(t, env.AdminConn(t), `UPDATE users SET password_must_change = true WHERE email = '`+adminLogin+`'`)
	pgtest.MustExec(t, env.AdminConn(t), `UPDATE users SET email_verified_at = now() WHERE email = '`+adminLogin+`'`)
	cookie, csrf := c.login()
	h := withCSRF(cookie, csrf)
	if r := c.do(http.MethodGet, "/api/v1/auth/me", "", h); r.code != http.StatusOK || r.body["mustChangePassword"] != true {
		t.Fatalf("me: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodGet, "/api/v1/admin/stats", "", h); r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:password-change-required" {
		t.Fatalf("stats before the change: %d %s", r.code, r.raw)
	}
	r := c.do(http.MethodPost, "/api/v1/auth/password", `{"currentPassword":"`+adminPassword+`","newPassword":"a new admin passphrase"}`, h)
	if r.code != http.StatusOK || r.body["mustChangePassword"] != false {
		t.Fatalf("change: %d %s", r.code, r.raw)
	}
	if u, _ := r.body["user"].(map[string]any); u["emailVerified"] != true {
		t.Fatalf("a verified user's change response says unverified: %s", r.raw)
	}
	cookie, csrf = session(t, r)
	if r := c.do(http.MethodGet, "/api/v1/admin/stats", "", withCSRF(cookie, csrf)); r.code != http.StatusOK {
		t.Fatalf("stats after the change: %d %s", r.code, r.raw)
	}
}

const planLimitsJSON = `{"monitors":5,"heartbeats":2,"channels":2,"members":4,"projects":10,"statusPages":1,"specula":1,"statusPageDomains":2}`

// The platform admin creates, edits and deletes plans through the API: validation answers 422
// with the field, a duplicate key is 422 on key, a system plan or a plan in use cannot be
// deleted (409), an edit shows in the usage of the organizations on the plan at once, and the
// peak usage of an organization is reported for the edit form.
func TestIntegrationAdminPlans(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiadminplans"))
	c := newAdminServer(t, env, &lockedBuffer{})
	userCookie, userCSRF, reg := c.register("owner@tenant.example")
	tenant := reg.body["organization"].(map[string]any)["id"].(string)
	adminCookie, adminCSRF := c.login()
	ah := withCSRF(adminCookie, adminCSRF)
	const path = "/api/v1/admin/plans"

	r := c.do(http.MethodGet, path, "", ah)
	items, _ := r.body["items"].([]any)
	if r.code != http.StatusOK || len(items) != 1 {
		t.Fatalf("list: %d %s", r.code, r.raw)
	}
	if first := items[0].(map[string]any); first["system"] != true || first["deletable"] != false || first["limits"].(map[string]any)["specula"] == nil {
		t.Fatalf("first plan: %s", r.raw)
	}

	r = c.do(http.MethodPost, path, `{"key":"gold","name":"Gold","limits":`+planLimitsJSON+`}`, ah)
	if r.code != http.StatusCreated || r.body["key"] != "gold" || r.body["system"] != false || r.body["deletable"] != true || r.body["organizations"] != float64(0) {
		t.Fatalf("create: %d %s", r.code, r.raw)
	}
	for body, field := range map[string]string{
		`{"key":"gold","name":"Again","limits":` + planLimitsJSON + `}`: "key",
		`{"key":"silver","name":" ","limits":` + planLimitsJSON + `}`:   "name",
		`{"key":"silver","name":"Silver","limits":{"monitors":2147483648,"heartbeats":2,"channels":2,"members":4,"projects":10,"statusPages":1,"specula":1,"statusPageDomains":2}}`: "limits.monitors",
	} {
		r := c.do(http.MethodPost, path, body, ah)
		fe, _ := r.body["fieldErrors"].([]any)
		if r.code != http.StatusUnprocessableEntity || len(fe) == 0 || fe[0].(map[string]any)["field"] != field {
			t.Errorf("%s: %d %s, want 422 on %s", body, r.code, r.raw, field)
		}
	}
	// A bad key shape and a missing limit never reach the service (spec validation, 400).
	for _, body := range []string{
		`{"key":"Bad Key","name":"X","limits":` + planLimitsJSON + `}`,
		`{"key":"silver","name":"X","limits":{"monitors":1}}`,
		`{"key":"silver","name":"X","limits":{"monitors":-1,"heartbeats":2,"channels":2,"members":4,"projects":10,"statusPages":1,"specula":1,"statusPageDomains":2}}`,
		`{"key":"silver","name":"X","limits":{"monitors":1.5,"heartbeats":2,"channels":2,"members":4,"projects":10,"statusPages":1,"specula":1,"statusPageDomains":2}}`,
	} {
		if r := c.do(http.MethodPost, path, body, ah); r.code != http.StatusBadRequest {
			t.Errorf("%s: %d %s, want 400", body, r.code, r.raw)
		}
	}

	// Move the organization onto the plan, edit it, and see the usage change at once.
	if r := c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenant, `{"planKey":"gold"}`, ah); r.code != http.StatusOK {
		t.Fatalf("assign: %d %s", r.code, r.raw)
	}
	r = c.do(http.MethodGet, path+"/gold", "", ah)
	peak, _ := r.body["peakUsage"].(map[string]any)
	if r.code != http.StatusOK || r.body["organizations"] != float64(1) || r.body["deletable"] != false || peak["members"] != float64(1) || peak["projects"] != float64(1) {
		t.Fatalf("get: %d %s", r.code, r.raw)
	}
	r = c.do(http.MethodPut, path+"/gold", `{"name":"Gold plus","limits":{"monitors":7,"heartbeats":2,"channels":2,"members":4,"projects":10,"statusPages":1,"specula":2147483647,"statusPageDomains":2}}`, ah)
	if r.code != http.StatusOK || r.body["name"] != "Gold plus" || r.body["limits"].(map[string]any)["monitors"] != float64(7) {
		t.Fatalf("update: %d %s", r.code, r.raw)
	}
	u := c.do(http.MethodGet, "/api/v1/usage", "", withCSRF(userCookie, userCSRF))
	if u.code != http.StatusOK || u.body["plan"].(map[string]any)["name"] != "Gold plus" || u.body["limits"].(map[string]any)["monitors"] != float64(7) ||
		u.body["limits"].(map[string]any)["specula"] != float64(2147483647) {
		t.Fatalf("usage after the edit: %d %s", u.code, u.raw)
	}
	if r := c.do(http.MethodPut, path+"/nope", `{"name":"N","limits":`+planLimitsJSON+`}`, ah); r.code != http.StatusNotFound {
		t.Fatalf("update unknown: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodGet, path+"/nope", "", ah); r.code != http.StatusNotFound {
		t.Fatalf("get unknown: %d %s", r.code, r.raw)
	}

	for key, want := range map[string]string{"internal": "urn:proreta:problem:system-plan", "gold": "urn:proreta:problem:plan-in-use"} {
		if r := c.do(http.MethodDelete, path+"/"+key, "", ah); r.code != http.StatusConflict || r.body["type"] != want {
			t.Errorf("delete %s: %d %s, want 409 %s", key, r.code, r.raw, want)
		}
	}
	c.do(http.MethodPatch, "/api/v1/admin/organizations/"+tenant, `{"planKey":"internal"}`, ah)
	if r := c.do(http.MethodDelete, path+"/gold", "", ah); r.code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodDelete, path+"/gold", "", ah); r.code != http.StatusNotFound {
		t.Fatalf("delete again: %d %s", r.code, r.raw)
	}
	for action, want := range map[string]int{"admin.plan.created": 1, "admin.plan.updated": 1, "admin.plan.deleted": 1} {
		if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = '`+action+`'`); n != want {
			t.Errorf("%s audit rows = %d, want %d", action, n, want)
		}
	}
}

// Deleting an account erases the person and keeps a tombstone: the old session and password stop
// working, the address registers again as a new account, the tombstone is hidden from the default
// list and the guards answer their problem types.
func TestIntegrationAdminDeleteUser(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiadmindeleteuser"))
	c := newAdminServer(t, env, &lockedBuffer{})
	const email = "alice@gone.example"
	userCookie, _, reg := c.register(email)
	tenant := reg.body["organization"].(map[string]any)["id"].(string)
	user := reg.body["user"].(map[string]any)["id"].(string)
	adminCookie, adminCSRF := c.login()
	ah := withCSRF(adminCookie, adminCSRF)
	problem := func(r response) any { return r.body["type"] }

	orgName := reg.body["organization"].(map[string]any)["name"].(string)
	if r := c.do(http.MethodDelete, "/api/v1/admin/users/"+user, "", ah); r.code != http.StatusConflict || problem(r) != "urn:proreta:problem:last-owner" ||
		r.body["detail"] != "The user is the only active owner of "+orgName+". Make another member an owner first." {
		t.Fatalf("delete the only owner: %d %s", r.code, r.raw)
	}
	adminID := c.do(http.MethodGet, "/api/v1/auth/me", "", adminCookie).body["user"].(map[string]any)["id"].(string)
	if r := c.do(http.MethodDelete, "/api/v1/admin/users/"+adminID, "", ah); r.code != http.StatusConflict || problem(r) != "urn:proreta:problem:system-admin" || !strings.Contains(r.raw, "cannot be deleted") {
		t.Fatalf("delete the system admin: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodDelete, "/api/v1/admin/users/01920000-0000-7000-8000-0000000000ff", "", ah); r.code != http.StatusNotFound {
		t.Fatalf("delete an unknown user: %d %s", r.code, r.raw)
	}
	// A deleted organization does not need an owner.
	if r := c.do(http.MethodDelete, "/api/v1/admin/organizations/"+tenant, "", ah); r.code != http.StatusNoContent {
		t.Fatalf("delete the organization: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodDelete, "/api/v1/admin/users/"+user, "", ah); r.code != http.StatusNoContent {
		t.Fatalf("delete the user: %d %s", r.code, r.raw)
	}
	if r := c.do(http.MethodDelete, "/api/v1/admin/users/"+user, "", ah); r.code != http.StatusNoContent {
		t.Fatalf("delete the user twice: %d %s", r.code, r.raw)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'admin.user.deleted'`); n != 1 {
		t.Fatalf("audit rows = %d, want 1", n)
	}

	if r := c.do(http.MethodGet, "/api/v1/monitors", "", userCookie); r.code != http.StatusUnauthorized {
		t.Fatalf("old session after the deletion: %d", r.code)
	}
	if r := c.do(http.MethodPost, "/api/v1/auth/login", `{"login":"`+email+`","password":"`+ownerPassword+`"}`, nil); r.code != http.StatusUnauthorized {
		t.Fatalf("old password after the deletion: %d %s", r.code, r.raw)
	}
	listed := func(query string) (found bool, status, login string) {
		t.Helper()
		r := c.do(http.MethodGet, "/api/v1/admin/users"+query, "", ah)
		if r.code != http.StatusOK {
			t.Fatalf("list users%s: %d %s", query, r.code, r.raw)
		}
		for _, it := range r.body["items"].([]any) {
			if m := it.(map[string]any); m["id"] == user {
				return true, m["status"].(string), m["login"].(string)
			}
		}
		return false, "", ""
	}
	if found, _, _ := listed(""); found {
		t.Fatal("the tombstone is listed by default")
	}
	if found, status, login := listed("?status=deleted"); !found || status != "deleted" || login != "deleted-"+user+"@deleted.invalid" {
		t.Fatalf("tombstone in the deleted list: %v %s %s", found, status, login)
	}
	if r := c.do(http.MethodPost, "/api/v1/admin/users/"+user+"/enable", "", ah); r.code != http.StatusNotFound {
		t.Fatalf("enable the tombstone: %d %s", r.code, r.raw)
	}

	// The address is free again, the placeholder domain is not.
	_, _, again := c.register(email)
	if again.body["user"].(map[string]any)["id"] == user {
		t.Fatal("re-registration reused the old account")
	}
	if r := c.do(http.MethodPost, "/api/v1/auth/register", registerBody("x@deleted.invalid", ownerPassword), map[string]string{"X-Forwarded-For": "198.51.100.21"}); r.code != http.StatusUnprocessableEntity {
		t.Fatalf("register a placeholder address: %d %s", r.code, r.raw)
	}
}
