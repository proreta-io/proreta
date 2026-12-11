package auth_test

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

func TestIntegrationAPITokenLifecycle(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("auth_apitoken"))
	ctx := context.Background()
	admin := env.AdminConn(t)
	hash, _ := crypto.HashPassword("pw", cheap)
	svc := newBootstrapped(t, env, "admin", hash)
	p := principalOf(t, svc, mustLogin(t, svc, "admin", "pw"))
	ip := netip.MustParseAddr("192.0.2.7")

	secret, tok, err := svc.CreateAPIToken(ctx, p, auth.CreateAPITokenInput{Name: " ci ", Scope: auth.ScopeWrite, IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	if tok.Name != "ci" || tok.Scope != auth.ScopeWrite || !tok.ExpiresAt.After(tok.CreatedAt.AddDate(0, 0, 89)) {
		t.Fatalf("token = %+v", tok)
	}

	// Only the hash is stored.
	var stored int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM api_tokens WHERE token_hash = sha256(convert_to($1, 'UTF8'))`, secret).Scan(&stored); err != nil || stored != 1 {
		t.Fatalf("hash row count = %d, err %v", stored, err)
	}

	got, err := svc.AuthenticateAPIToken(ctx, secret)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if got.UserID != p.UserID || got.TenantID != p.TenantID || got.Role != p.Role || got.APITokenID != tok.ID ||
		got.APITokenScope != auth.ScopeWrite || got.SessionID != uuid.Nil || got.CSRFToken != "" {
		t.Fatalf("principal = %+v, want the user of %+v", got, p)
	}

	list, err := svc.ListAPITokens(ctx, p)
	if err != nil || len(list) != 1 || list[0].ID != tok.ID || list[0].LastUsedAt == nil {
		t.Fatalf("list = %+v, err %v (want one token with last_used_at set by the request)", list, err)
	}

	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action = 'api_token.created' AND metadata->>'scope' = 'write' AND NOT (metadata::text LIKE '%prt_%')`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit rows = %d, err %v", n, err)
	}

	// Another organization sees and revokes nothing of it.
	other := p
	other.TenantID = uuid.New()
	if l, err := svc.ListAPITokens(ctx, other); err != nil || len(l) != 0 {
		t.Fatalf("foreign list = %+v, err %v", l, err)
	}
	if err := svc.RevokeAPIToken(ctx, other, tok.ID, ip); !errors.Is(err, auth.ErrAPITokenNotFound) {
		t.Fatalf("foreign revoke: %v", err)
	}

	// The role is read on every request.
	pgtest.MustExec(t, admin, `UPDATE memberships SET role = 'viewer'`)
	if got, err := svc.AuthenticateAPIToken(ctx, secret); err != nil || got.Role != "viewer" {
		t.Fatalf("after demotion: %+v, %v", got, err)
	}
	pgtest.MustExec(t, admin, `UPDATE memberships SET role = 'owner'`)

	// Expired, inactive user, inactive tenant: all unauthenticated, and back again after the fix.
	for _, c := range []struct{ name, bad, good string }{
		{"expired", `UPDATE api_tokens SET expires_at = now() - interval '1 second'`, `UPDATE api_tokens SET expires_at = now() + interval '1 day'`},
		{"disabled user", `UPDATE users SET status = 'disabled'`, `UPDATE users SET status = 'active'`},
		{"suspended tenant", `UPDATE tenants SET status = 'suspended'`, `UPDATE tenants SET status = 'active'`},
	} {
		pgtest.MustExec(t, admin, c.bad)
		if _, err := svc.AuthenticateAPIToken(ctx, secret); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("%s: err = %v, want ErrUnauthenticated", c.name, err)
		}
		pgtest.MustExec(t, admin, c.good)
		if _, err := svc.AuthenticateAPIToken(ctx, secret); err != nil {
			t.Fatalf("%s restored: %v", c.name, err)
		}
	}

	// A session token, a malformed value and an unknown token are not API tokens.
	for _, bad := range []string{"", "prt_", mustLogin(t, svc, "admin", "pw"), "prt_" + mustLogin(t, svc, "admin", "pw")} {
		if _, err := svc.AuthenticateAPIToken(ctx, bad); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("AuthenticateAPIToken(%q) = %v, want ErrUnauthenticated", bad, err)
		}
	}

	if err := svc.RevokeAPIToken(ctx, p, tok.ID, ip); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIToken(ctx, secret); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("revoked token: %v", err)
	}
	if err := svc.RevokeAPIToken(ctx, p, tok.ID, ip); !errors.Is(err, auth.ErrAPITokenNotFound) {
		t.Fatalf("second revoke: %v", err)
	}
	if list, _ := svc.ListAPITokens(ctx, p); len(list) != 1 || list[0].RevokedAt == nil {
		t.Fatalf("revoked token must stay listed: %+v", list)
	}

	// Removing the membership removes its tokens.
	secret2, _, err := svc.CreateAPIToken(ctx, p, auth.CreateAPITokenInput{Name: "x", Scope: auth.ScopeRead, ExpiresInDays: 1})
	if err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, admin, `DELETE FROM memberships`)
	if _, err := svc.AuthenticateAPIToken(ctx, secret2); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("after membership removal: %v", err)
	}
}

func TestIntegrationAPITokenValidation(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("auth_apitoken_val"))
	hash, _ := crypto.HashPassword("pw", cheap)
	svc := newBootstrapped(t, env, "admin", hash)
	p := principalOf(t, svc, mustLogin(t, svc, "admin", "pw"))
	for field, in := range map[string]auth.CreateAPITokenInput{
		"name":          {Name: " ", Scope: auth.ScopeRead},
		"scope":         {Name: "a", Scope: "admin"},
		"expiresInDays": {Name: "a", Scope: auth.ScopeRead, ExpiresInDays: auth.MaxAPITokenDays + 1},
	} {
		if _, _, err := svc.CreateAPIToken(context.Background(), p, in); !fieldErrorOn(err, field) {
			t.Errorf("%s: err = %v, want a field error", field, err)
		}
	}
}

func TestIntegrationAPITokenRevokedWithPassword(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("auth_apitoken_pw"))
	ctx := context.Background()
	hash, _ := crypto.HashPassword("pw", cheap)
	svc := newBootstrapped(t, env, "admin", hash)
	p := principalOf(t, svc, mustLogin(t, svc, "admin", "pw"))
	secret, _, err := svc.CreateAPIToken(ctx, p, auth.CreateAPITokenInput{Name: "ci", Scope: auth.ScopeRead, IP: testIP})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIToken(ctx, secret); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangePassword(ctx, p, auth.ChangePasswordInput{Current: "pw", New: strongPassword, IP: testIP}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIToken(ctx, secret); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("token after a password change: %v, want unauthenticated", err)
	}
	// The row stays, marked revoked, so the list shows what happened.
	list, err := svc.ListAPITokens(ctx, principalOf(t, svc, mustLogin(t, svc, "admin", strongPassword)))
	if err != nil || len(list) != 1 || list[0].RevokedAt == nil {
		t.Fatalf("list = %+v, err %v", list, err)
	}
}

func TestIntegrationAPITokenRateLimit(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("auth_apitoken_rate"))
	ctx := context.Background()
	hash, _ := crypto.HashPassword("pw", cheap)
	svc, err := auth.NewService(env.Pool(t, env.APIURL, 8), auth.Options{
		SessionTTL: time.Hour, APITokenLimiter: auth.NewLimiter(2, time.Minute, 100, clock.System{}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.BootstrapAdmin(ctx, "admin", hash); err != nil {
		t.Fatal(err)
	}
	p := principalOf(t, svc, mustLogin(t, svc, "admin", "pw"))
	a, _, _ := svc.CreateAPIToken(ctx, p, auth.CreateAPITokenInput{Name: "a", Scope: auth.ScopeRead, IP: testIP})
	b, _, _ := svc.CreateAPIToken(ctx, p, auth.CreateAPITokenInput{Name: "b", Scope: auth.ScopeRead, IP: testIP})
	for range 2 {
		if _, err := svc.AuthenticateAPIToken(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	var rl *auth.RateLimitedError
	if _, err := svc.AuthenticateAPIToken(ctx, a); !errors.As(err, &rl) || rl.RetryAfter <= 0 {
		t.Fatalf("third request: %v, want a rate limit with a wait", err)
	}
	// The limit is per token: another token of the same user is not affected.
	if _, err := svc.AuthenticateAPIToken(ctx, b); err != nil {
		t.Fatalf("other token: %v", err)
	}
}
