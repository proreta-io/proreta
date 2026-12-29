package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/api"
	"github.com/proreta-io/proreta/backend/internal/oauth"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const accountDeletionPath = "/api/v1/auth/account-deletion"

func deleteAccountBody(password string, organizations ...string) string {
	ids := ""
	if len(organizations) > 0 {
		ids = `"` + strings.Join(organizations, `","`) + `"`
	}
	if password == "" {
		return `{"organizationIds":[` + ids + `]}`
	}
	return fmt.Sprintf(`{"currentPassword":%q,"organizationIds":[%s]}`, password, ids)
}

func TestIntegrationDeleteAccount(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apideleteaccount"))
	c := newRegistrationServer(t, env, membersOpts(), true, &lockedBuffer{})
	const email = "leaver@example.com"
	cookie, csrf, reg := c.register(email)
	h := withCSRF(cookie, csrf)
	org := reg.body["organization"].(map[string]any)
	orgID, orgName := org["id"].(string), org["name"].(string)
	post := func(body string, hdr map[string]string) response {
		t.Helper()
		return c.do(http.MethodPost, accountDeletionPath, body, hdr)
	}
	want := func(name string, r response, code int, problem string) {
		t.Helper()
		if r.code != code || r.body["type"] != "urn:proreta:problem:"+problem {
			t.Fatalf("%s: %d %s, want %d %s", name, r.code, r.raw, code, problem)
		}
	}
	ok := deleteAccountBody(ownerPassword, orgID)

	want("no session", post(ok, nil), http.StatusUnauthorized, "unauthenticated")
	want("wrong csrf", post(ok, withCSRF(cookie, "wrong")), http.StatusForbidden, "csrf")
	tok := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"ci","scope":"write"}`, h)
	bearer := map[string]string{"Authorization": "Bearer " + tok.body["token"].(string)}
	want("API token", post(ok, bearer), http.StatusUnauthorized, "unauthenticated")
	want("API token reads", c.do(http.MethodGet, accountDeletionPath, "", bearer), http.StatusUnauthorized, "unauthenticated")
	for name, pw := range map[string]string{"no password": "", "wrong password": "not my password"} {
		r := post(deleteAccountBody(pw, orgID), h)
		want(name, r, http.StatusUnprocessableEntity, "validation")
		if !strings.Contains(r.raw, `"currentPassword"`) {
			t.Fatalf("%s: %s", name, r.raw)
		}
	}
	r := post(deleteAccountBody(ownerPassword), h)
	want("not confirmed", r, http.StatusConflict, "organizations-changed")
	if !strings.Contains(r.raw, orgName) {
		t.Fatalf("the refusal does not name the organization: %s", r.raw)
	}
	want("system admin", post(deleteAccountBody(adminPassword), adminSession(c)), http.StatusConflict, "system-admin")

	// Somebody else in the organization: the owner cannot go, the other person can.
	token, _ := invite(t, c, h, "viewer")
	other, _ := joinByRegister(t, c, token, "stays@example.com")
	preview := func() string {
		t.Helper()
		return c.do(http.MethodGet, accountDeletionPath, "", cookie).raw
	}
	if raw := preview(); !strings.Contains(raw, orgID) || !strings.Contains(raw, `"needsOwner":true`) {
		t.Fatalf("preview with another member: %s", raw)
	}
	r = post(ok, h)
	want("last owner", r, http.StatusConflict, "last-owner")
	if r.body["detail"] != "You are the only active owner of "+orgName+". Make another member an owner, or remove the other people first. The default organization always needs another owner." {
		t.Fatalf("last owner detail: %s", r.raw)
	}
	if r := post(deleteAccountBody(ownerPassword), other); r.code != http.StatusNoContent {
		t.Fatalf("a member deletes the account: %d %s", r.code, r.raw)
	}
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'user.deleted' AND tenant_id = $1`, orgID); n != 1 {
		t.Fatalf("user.deleted rows = %d, want 1", n)
	}
	// The advice of the refusal works: with the other people removed the account can go.
	token, _ = invite(t, c, h, "viewer")
	removed, _ := joinByRegister(t, c, token, "removed@example.com")
	want("last owner again", post(ok, h), http.StatusConflict, "last-owner")
	if r := c.do(http.MethodDelete, "/api/v1/members/"+userIDOf(t, c, removed), "", h); r.code != http.StatusNoContent {
		t.Fatalf("remove the member: %d %s", r.code, r.raw)
	}
	if raw := preview(); !strings.Contains(raw, `"needsOwner":false`) {
		t.Fatalf("preview alone: %s", raw)
	}

	// Two confirmations at once: one deletes, the other finds no session.
	codes := make([]response, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = c.do(http.MethodPost, accountDeletionPath, ok, h) })
	}
	wg.Wait()
	if codes[0].code+codes[1].code != http.StatusNoContent+http.StatusUnauthorized {
		t.Fatalf("double call: %d %s, %d %s", codes[0].code, codes[0].raw, codes[1].code, codes[1].raw)
	}
	for _, r := range codes {
		if r.code == http.StatusNoContent && sessionCookie(t, r).MaxAge >= 0 {
			t.Fatal("the session cookie was not cleared")
		}
	}
	want("old session", c.do(http.MethodGet, "/api/v1/auth/me", "", cookie), http.StatusUnauthorized, "unauthenticated")
	if n := countRows(t, env, `SELECT count(*) FROM audit_log WHERE action = 'organization.deleted' AND tenant_id = $1`, orgID); n != 1 {
		t.Fatalf("organization.deleted rows = %d, want 1", n)
	}
	// The address is free again.
	c.register(email)

	// Wrong passwords are limited per account, like those of a password change.
	cookie, csrf, reg = c.register("guesser@example.com")
	h = withCSRF(cookie, csrf)
	orgID = reg.body["organization"].(map[string]any)["id"].(string)
	for range 10 {
		want("guess", post(deleteAccountBody("a guess", orgID), h), http.StatusUnprocessableEntity, "validation")
	}
	r = post(deleteAccountBody(ownerPassword, orgID), h)
	want("after too many guesses", r, http.StatusTooManyRequests, "rate-limited")
	if r.header.Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After")
	}
}

// Without a password only a provider sign-in of the last minutes proves the identity.
func TestIntegrationDeleteAccountProviderSession(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apideleteaccountoauth"))
	s := newOAuthServer(t, env, membersOpts(), api.Config{RegistrationEnabled: true})
	id := oauth.Identity{Provider: "google", Subject: "g-leaver", Email: "leaver@example.com"}
	signIn := func(code string) map[string]string {
		t.Helper()
		s.google.on(code, id)
		stateCookie, state := s.start("google", `{}`, nil)
		res := s.callback("google", q(code, state), stateCookie, nil)
		sc := res.cookies[api.SessionCookie]
		if sc == nil {
			t.Fatalf("no session: %s", res.location)
		}
		cookie := map[string]string{"Cookie": api.SessionCookie + "=" + sc.Value}
		return withCSRF(cookie, s.do(http.MethodGet, "/api/v1/auth/me", "", cookie).body["csrfToken"].(string))
	}
	h := signIn("one")
	orgID := meOf(t, s.client, h).body["organization"].(map[string]any)["id"].(string)
	pgtestExec(t, env, `UPDATE sessions SET created_at = created_at - interval '11 minutes'`)
	pgtestExec(t, env, `UPDATE auth_identities SET last_login_at = last_login_at - interval '11 minutes'`)
	if r := s.do(http.MethodPost, accountDeletionPath, deleteAccountBody("", orgID), h); r.code != http.StatusConflict || r.body["type"] != "urn:proreta:problem:no-password" {
		t.Fatalf("old provider session: %d %s", r.code, r.raw)
	}
	if r := s.do(http.MethodPost, accountDeletionPath, deleteAccountBody("", orgID), signIn("two")); r.code != http.StatusNoContent {
		t.Fatalf("fresh provider session: %d %s", r.code, r.raw)
	}
}
