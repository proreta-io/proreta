package api_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/api"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/mail"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const emailNotVerified = "urn:proreta:problem:email-not-verified"

// switchedFeatures is a FeatureSource the test changes between requests.
type switchedFeatures struct{ f mail.Features }

func (s *switchedFeatures) Features(context.Context) mail.Features { return s.f }

// While a verified email is required, a person with an unverified address cannot create a monitor, a
// channel or an invitation, with a session, an API token or an MCP tool; everybody else can.
func TestIntegrationRequireVerifiedEmail(t *testing.T) {
	domainsHook = func(cfg *api.Config, _ *statuspages.Options) { cfg.MCPEnabled = true }
	t.Cleanup(func() { domainsHook = nil })
	env := pgtest.New(t, pgtest.DBName("apirequireverified"))
	keys, err := crypto.NewKeyring(map[string][]byte{"k1": bytes.Repeat([]byte{7}, 32)}, "k1")
	if err != nil {
		t.Fatal(err)
	}
	features := &switchedFeatures{f: mail.Features(mail.AllFeatures)}
	require := func(on bool) { features.f.RequireVerified = on }
	c := newRegistrationServer(t, env, auth.Options{Mail: mail.NewQueue(keys, features, nil)}, true, &lockedBuffer{})
	db := env.AdminConn(t)

	cookie, csrf, reg := c.register("ada@example.com")
	if reg.body["emailVerificationRequired"] != false {
		t.Fatalf("registration with the switch off: %s", reg.raw)
	}
	sess := withCSRF(cookie, csrf)
	var project string
	if err := db.QueryRow(context.Background(), `SELECT p.id::text FROM projects p JOIN memberships m ON m.tenant_id = p.tenant_id
		JOIN users u ON u.id = m.user_id WHERE u.email = 'ada@example.com' AND p.is_default`).Scan(&project); err != nil {
		t.Fatal(err)
	}
	r := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"agent","scope":"write"}`, sess)
	token, _ := r.body["token"].(string)
	if r.code != http.StatusCreated {
		t.Fatalf("create token: %d %s", r.code, r.raw)
	}
	bearer := map[string]string{"Authorization": "Bearer " + token, "X-Forwarded-For": "198.51.100.41"}

	// bob belongs to the organization only through the project, as its maintainer.
	_, invite, _ := inviteInto(t, c, sess, project, "maintainer")
	joined := c.do(http.MethodPost, "/api/v1/auth/register", `{"email":"bob@example.com","password":"`+ownerPassword+`","inviteToken":"`+invite+`"}`, map[string]string{"X-Forwarded-For": "198.51.100.21"})
	if joined.code != http.StatusCreated || joined.body["role"] != nil {
		t.Fatalf("join the project: %d %s", joined.code, joined.raw)
	}
	bobCookie, bobCSRF := session(t, joined)
	bob := withCSRF(bobCookie, bobCSRF)

	const monitor = `{"type":"http","name":"m","http":{"url":"https://example.com/"}}`
	creates := []struct {
		name, path, body string
		hdr              map[string]string
	}{
		{"http monitor", "/api/v1/monitors", monitor, nil},
		{"heartbeat", "/api/v1/monitors", `{"type":"heartbeat","name":"h","heartbeat":{"expectedIntervalSeconds":3600,"graceSeconds":300}}`, nil},
		{"monitor with an API token", "/api/v1/monitors", monitor, bearer},
		{"channel", "/api/v1/channels", `{"name":"ops","webhookUrl":"https://hooks.slack.com/services/T000/B000/XXXXXXXX"}`, nil},
		{"organization invitation", "/api/v1/invitations", `{"role":"viewer"}`, nil},
		{"emailed invitation", "/api/v1/invitations", `{"role":"viewer","email":"%s@example.org"}`, nil},
		{"project invitation", "/api/v1/invitations", `{"role":"viewer","projectId":"` + project + `"}`, nil},
		{"monitor of a project maintainer", "/api/v1/monitors", `{"type":"http","name":"p","projectId":"` + project + `","http":{"url":"https://example.com/"}}`, bob},
		{"invitation of a project maintainer", "/api/v1/invitations", `{"role":"viewer","projectId":"` + project + `"}`, bob},
	}
	check := func(t *testing.T, own map[string]string, blocked bool) {
		t.Helper()
		for _, op := range creates {
			hdr := op.hdr
			if hdr == nil {
				hdr = own
			}
			// A new recipient each time: the emails to one are limited.
			body := strings.Replace(op.body, "%s", uuid.NewString(), 1)
			r := c.do(http.MethodPost, op.path, body, hdr)
			if blocked && (r.code != http.StatusForbidden || r.body["type"] != emailNotVerified) {
				t.Errorf("%s: %d %s, want 403 %s", op.name, r.code, r.raw, emailNotVerified)
			}
			if !blocked && r.code != http.StatusCreated {
				t.Errorf("%s: %d %s, want 201", op.name, r.code, r.raw)
			}
		}
		// The code links a group as a channel. This server has no bot, so an allowed request gets another refusal.
		if r := c.do(http.MethodPost, "/api/v1/telegram/group-codes", `{}`, own); (r.body["type"] == emailNotVerified) != blocked || r.code >= http.StatusInternalServerError {
			t.Errorf("Telegram group: %d %s, want blocked=%t", r.code, r.raw, blocked)
		}
		text, isError := callText(t, mcpSession(t, c.srv.URL, token), "createMonitor", map[string]any{"body": map[string]any{
			"type": "http", "name": "mcp", "http": map[string]any{"url": "https://example.com/"}}})
		if isError != blocked || strings.Contains(text, emailNotVerified) != blocked {
			t.Errorf("createMonitor tool: error=%t %s, want blocked=%t", isError, text, blocked)
		}
		if me := c.do(http.MethodGet, "/api/v1/auth/me", "", own); me.body["emailVerificationRequired"] != blocked {
			t.Errorf("me: %s, want emailVerificationRequired %t", me.raw, blocked)
		}
	}

	t.Run("switch off", func(t *testing.T) { check(t, sess, false) })

	require(true)
	t.Run("unverified", func(t *testing.T) {
		before := countRows(t, env, `SELECT (SELECT count(*) FROM monitors) + (SELECT count(*) FROM notification_channels) + (SELECT count(*) FROM invitations)`)
		check(t, sess, true)
		if after := countRows(t, env, `SELECT (SELECT count(*) FROM monitors) + (SELECT count(*) FROM notification_channels) + (SELECT count(*) FROM invitations)`); after != before {
			t.Errorf("rows = %d, want %d: a refused request stored something", after, before)
		}
		// Reading, editing and deleting still work.
		list := c.do(http.MethodGet, "/api/v1/monitors", "", sess)
		items, _ := list.body["items"].([]any)
		if list.code != http.StatusOK || len(items) == 0 {
			t.Fatalf("list: %d %s", list.code, list.raw)
		}
		id, _ := items[0].(map[string]any)["id"].(string)
		if r := c.do(http.MethodPatch, "/api/v1/monitors/"+id, `{"name":"renamed"}`, sess); r.code != http.StatusOK {
			t.Errorf("rename: %d %s", r.code, r.raw)
		}
		if r := c.do(http.MethodDelete, "/api/v1/monitors/"+id, "", sess); r.code != http.StatusNoContent {
			t.Errorf("delete: %d %s", r.code, r.raw)
		}
	})
	t.Run("granted platform admin", func(t *testing.T) {
		pgtest.MustExec(t, db, `UPDATE users SET is_platform_admin = true WHERE email LIKE '%@example.com'`)
		check(t, sess, false)
		pgtest.MustExec(t, db, `UPDATE users SET is_platform_admin = false WHERE email LIKE '%@example.com'`)
	})
	t.Run("login that is not an address", func(t *testing.T) {
		pgtest.MustExec(t, db, `UPDATE users SET email = split_part(email, '@', 1) WHERE email LIKE '%@example.com'`)
		check(t, sess, false)
		pgtest.MustExec(t, db, `UPDATE users SET email = email || '@example.com' WHERE email IN ('ada', 'bob')`)
	})
	// The same session, without a new sign-in: the state is read from the database.
	t.Run("verified", func(t *testing.T) {
		pgtest.MustExec(t, db, `UPDATE users SET email_verified_at = now() WHERE email LIKE '%@example.com'`)
		check(t, sess, false)
	})
}
