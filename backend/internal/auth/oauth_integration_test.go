package auth_test

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

type oauthEnv struct {
	t     *testing.T
	ctx   context.Context
	svc   *auth.Service
	admin *pgx.Conn
	pool  *db.Pool
}

func newOAuthEnv(t *testing.T, name string, opts auth.Options) *oauthEnv {
	t.Helper()
	env := pgtest.New(t, pgtest.DBName(name))
	ctx := context.Background()
	opts.SessionTTL = time.Hour
	pool := env.Pool(t, env.APIURL, 8)
	e := &oauthEnv{t: t, ctx: ctx, admin: env.AdminConn(t), pool: pool}
	e.svc = e.service(opts)
	return e
}

// service builds another auth service on the same database (another configuration).
func (e *oauthEnv) service(opts auth.Options) *auth.Service {
	e.t.Helper()
	opts.SessionTTL = time.Hour
	svc, err := auth.NewService(e.pool, opts)
	if err != nil {
		e.t.Fatal(err)
	}
	hash, _ := crypto.HashPassword("admin password", cheap)
	if err := svc.BootstrapAdmin(e.ctx, "admin", hash); err != nil {
		e.t.Fatal(err)
	}
	return svc
}

var oauthIP = netip.MustParseAddr("198.51.100.20")

func (e *oauthEnv) login(in auth.OAuthLoginInput) (auth.LoginResult, error) {
	in.IP = oauthIP
	return e.svc.OAuthLogin(e.ctx, in)
}

func (e *oauthEnv) principal(res auth.LoginResult) auth.Principal {
	e.t.Helper()
	p, err := e.svc.Authenticate(e.ctx, res.Token)
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *oauthEnv) adminLogin() auth.LoginResult {
	e.t.Helper()
	res, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "admin", Password: "admin password", IP: oauthIP})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func (e *oauthEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.admin.QueryRow(e.ctx, sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func google(sub, email, hd string) auth.OAuthIdentity {
	return auth.OAuthIdentity{Provider: "google", Subject: sub, Email: email, HostedDomain: hd, DisplayName: "G " + sub}
}

func github(sub, email string) auth.OAuthIdentity {
	return auth.OAuthIdentity{Provider: "github", Subject: sub, Email: email}
}

func TestIntegrationOAuthLoginRules(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_login", auth.Options{})

	// Nothing allows a new account: not_invited, audited, nothing written.
	if _, err := e.login(auth.OAuthLoginInput{Identity: google("g-1", "new@example.com", "")}); !errors.Is(err, auth.ErrOAuthNotInvited) {
		t.Fatalf("no invite, registration off: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'new@example.com'`); n != 0 {
		t.Fatal("user created without permission")
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.oauth_login_failed' AND metadata->>'reason' = 'not_invited'`); n != 1 {
		t.Fatalf("not_invited audit rows = %d", n)
	}

	// A verified password account with the same email is linked, whatever its email state:
	// nothing is removed, the password keeps working.
	pw, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "victim@example.com", Password: "a long enough password", IP: oauthIP})
	if err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, e.admin, `UPDATE users SET email_verified_at = now() WHERE id = '`+pw.User.ID.String()+`'`)
	linkedRes, err := e.login(auth.OAuthLoginInput{Identity: google("g-victim", "Victim@Example.com", "")})
	if err != nil || linkedRes.User.ID != pw.User.ID {
		t.Fatalf("existing verified account: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM auth_identities WHERE user_id = $1`, pw.User.ID); n != 1 {
		t.Fatal("identity not linked to the matching account")
	}

	// Registration open: a new organization with the user as owner, verified email, no password.
	res, err := e.login(auth.OAuthLoginInput{Identity: google("g-2", "Owner@Example.org", ""), RegistrationEnabled: true, UserAgent: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Role != auth.RoleOwner || res.User.Login != "owner@example.org" || res.Token == "" || res.Tenant.Slug == "default" {
		t.Fatalf("registered: %+v", res.SessionInfo)
	}
	var verified *time.Time
	var hash *string
	if err := e.admin.QueryRow(e.ctx, `SELECT email_verified_at, password_hash FROM users WHERE id = $1`, res.User.ID).Scan(&verified, &hash); err != nil {
		t.Fatal(err)
	}
	if verified == nil || hash != nil {
		t.Fatalf("oauth user: verified=%v password=%v", verified, hash)
	}
	if n := e.count(`SELECT count(*) FROM projects WHERE tenant_id = $1 AND is_default`, res.Tenant.ID); n != 1 {
		t.Fatal("registered organization has no Default project")
	}

	// The next sign-in finds the user by subject, even when the provider reports another email.
	again, err := e.login(auth.OAuthLoginInput{Identity: google("g-2", "renamed@example.org", "")})
	if err != nil {
		t.Fatal(err)
	}
	if again.User.ID != res.User.ID || again.Tenant.ID != res.Tenant.ID {
		t.Fatalf("second sign-in: %+v", again.SessionInfo)
	}
	var email string
	var last *time.Time
	if err := e.admin.QueryRow(e.ctx, `SELECT email, last_login_at FROM auth_identities WHERE provider = 'google' AND subject = 'g-2'`).Scan(&email, &last); err != nil {
		t.Fatal(err)
	}
	if email != "renamed@example.org" || last == nil {
		t.Fatalf("identity not refreshed: %s %v", email, last)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.oauth_login_succeeded' AND actor_user_id = $1`, res.User.ID); n != 2 {
		t.Fatalf("oauth_login audit rows = %d", n)
	}

	// The same subject at another provider is another identity.
	if _, err := e.login(auth.OAuthLoginInput{Identity: github("g-2", "owner@example.org")}); !errors.Is(err, auth.ErrOAuthAccountExists) {
		t.Fatalf("github with an existing email: %v", err)
	}

	// Emails that are not valid logins are refused.
	if _, err := e.login(auth.OAuthLoginInput{Identity: github("77", "weird name@example.org"), RegistrationEnabled: true}); !errors.Is(err, auth.ErrOAuthEmailUnusable) {
		t.Fatalf("unusable email: %v", err)
	}

	// A disabled user cannot sign in with its identity.
	pgtest.MustExec(t, e.admin, `UPDATE users SET status = 'disabled' WHERE id = '`+res.User.ID.String()+`'`)
	if _, err := e.login(auth.OAuthLoginInput{Identity: google("g-2", "renamed@example.org", "")}); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("disabled user: %v", err)
	}
}

func TestIntegrationOAuthInvitation(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_invite", auth.Options{})
	admin := e.adminLogin()
	actor := auth.Actor{TenantID: admin.Tenant.ID, UserID: admin.User.ID}
	_, token, err := e.svc.CreateInvitation(e.ctx, actor, auth.RoleMember, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CheckInvitation(e.ctx, "not-a-token", oauthIP); !errors.Is(err, auth.ErrInvitationInvalid) {
		t.Fatalf("bad token: %v", err)
	}
	h, err := e.svc.CheckInvitation(e.ctx, token, oauthIP)
	if err != nil {
		t.Fatal(err)
	}

	// An email of an account that has another identity is still account_exists with an invitation,
	// and the invitation stays open.
	taken, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "taken@example.com", Password: "a long enough password", IP: oauthIP})
	if err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, e.admin, `INSERT INTO auth_identities (user_id, provider, subject, email) VALUES ('`+taken.User.ID.String()+`', 'google', 'g-taken', 'taken@example.com')`)
	if _, err := e.login(auth.OAuthLoginInput{Identity: github("1", "taken@example.com"), InviteHash: h}); !errors.Is(err, auth.ErrOAuthAccountExists) {
		t.Fatalf("invited sign-in with a taken email: %v", err)
	}
	res, err := e.login(auth.OAuthLoginInput{Identity: github("1001", "invited@example.com"), InviteHash: h})
	if err != nil {
		t.Fatal(err)
	}
	if res.Tenant.ID != admin.Tenant.ID || res.Role != auth.RoleMember {
		t.Fatalf("invited sign-in: %+v", res.SessionInfo)
	}
	if n := e.count(`SELECT count(*) FROM invitations WHERE accepted_by = $1`, res.User.ID); n != 1 {
		t.Fatal("invitation not used up")
	}
	// The invitation is used: another identity cannot reuse it.
	if _, err := e.login(auth.OAuthLoginInput{Identity: github("1002", "second@example.com"), InviteHash: h}); !errors.Is(err, auth.ErrInvitationInvalid) {
		t.Fatalf("reused invitation: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE email = 'second@example.com'`); n != 0 {
		t.Fatal("user created with a used invitation")
	}

	// A linked user joins another organization through an invitation.
	other, err := e.login(auth.OAuthLoginInput{Identity: google("g-org", "boss@example.net", ""), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	_, token2, err := e.svc.CreateInvitation(e.ctx, auth.Actor{TenantID: other.Tenant.ID, UserID: other.User.ID}, auth.RoleViewer, "")
	if err != nil {
		t.Fatal(err)
	}
	h2, _ := e.svc.CheckInvitation(e.ctx, token2, oauthIP)
	joined, err := e.login(auth.OAuthLoginInput{Identity: github("1001", "invited@example.com"), InviteHash: h2})
	if err != nil {
		t.Fatal(err)
	}
	if joined.User.ID != res.User.ID || joined.Tenant.ID != other.Tenant.ID || joined.Role != auth.RoleViewer {
		t.Fatalf("linked user joining: %+v", joined.SessionInfo)
	}
}

func TestIntegrationOAuthDomainAutoClaim(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_autoclaim", auth.Options{AllowedDomains: []string{"acme.example"}})
	first, err := e.login(auth.OAuthLoginInput{Identity: google("g-first", "ann@acme.example", "acme.example"), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if first.Role != auth.RoleOwner {
		t.Fatalf("first user: %+v", first.SessionInfo)
	}
	if n := e.count(`SELECT count(*) FROM org_auth_domains WHERE tenant_id = $1 AND domain = 'acme.example' AND enabled AND default_role = 'viewer'`, first.Tenant.ID); n != 1 {
		t.Fatalf("domain claims after the first sign-in: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'organization.auth_domain_changed' AND tenant_id = $1`, first.Tenant.ID); n != 1 {
		t.Fatalf("claim audit rows: %d", n)
	}
	second, err := e.login(auth.OAuthLoginInput{Identity: google("g-second", "bob@acme.example", "acme.example"), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if second.Tenant.ID != first.Tenant.ID || second.Role != auth.RoleViewer {
		t.Fatalf("second user did not join: %+v", second.SessionInfo)
	}

	// A domain off the allow-list claims nothing.
	other, err := e.login(auth.OAuthLoginInput{Identity: google("g-other", "cy@other.example", "other.example"), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM org_auth_domains WHERE tenant_id = $1`, other.Tenant.ID); n != 0 {
		t.Fatalf("claim of a domain off the list: %d", n)
	}
}

func TestIntegrationOAuthDomains(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_domains", auth.Options{AllowedDomains: []string{"example.com", "proof.example"}})
	admin := e.adminLogin()
	ap := e.principal(admin)
	owner := auth.Actor{TenantID: admin.Tenant.ID, UserID: admin.User.ID}

	// Claiming is limited to the operator's list; without a list it is off.
	off0 := e.service(auth.Options{})
	if _, err := off0.CreateAuthDomain(e.ctx, owner, "example.com", "", true); !errors.Is(err, auth.ErrDomainNotAllowed) {
		t.Fatalf("claim with an empty allow-list: %v", err)
	}
	// Claiming needs a fresh Google Workspace sign-in with that hd (proof of control).
	if _, err := e.svc.CreateAuthDomain(e.ctx, owner, "Example.com", "", true); !errors.Is(err, auth.ErrDomainNotVerified) {
		t.Fatalf("claim without proof: %v", err)
	}
	if err := e.svc.LinkIdentity(e.ctx, ap, google("g-admin", "it@example.com", "example.com"), oauthIP); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateAuthDomain(e.ctx, owner, "other.example", "", true); !errors.Is(err, auth.ErrDomainNotAllowed) {
		t.Fatalf("claim of a domain off the list: %v", err)
	}
	if _, err := e.svc.CreateAuthDomain(e.ctx, owner, "proof.example", "", true); !errors.Is(err, auth.ErrDomainNotVerified) {
		t.Fatalf("claim of an allowed domain without its proof: %v", err)
	}
	if _, err := e.svc.CreateAuthDomain(e.ctx, owner, "not a domain", "", true); err == nil {
		t.Fatal("invalid domain accepted")
	}
	if _, err := e.svc.CreateAuthDomain(e.ctx, owner, "example.com", auth.RoleMaintainer, true); err == nil {
		t.Fatal("a new claim with the maintainer role was accepted")
	}
	// A proof older than the window does not count; a new link or sign-in refreshes it.
	pgtest.MustExec(t, e.admin, `UPDATE auth_identities SET last_login_at = now() - interval '11 minutes' WHERE subject = 'g-admin'`)
	if _, err := e.svc.CreateAuthDomain(e.ctx, owner, "example.com", "", true); !errors.Is(err, auth.ErrDomainNotVerified) {
		t.Fatalf("claim with a stale proof: %v", err)
	}
	if err := e.svc.LinkIdentity(e.ctx, ap, google("g-admin", "it@example.com", "example.com"), oauthIP); err != nil {
		t.Fatal(err)
	}
	d, err := e.svc.CreateAuthDomain(e.ctx, owner, "Example.com.", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if d.Domain != "example.com" || d.DefaultRole != auth.RoleViewer || !d.Enabled {
		t.Fatalf("domain: %+v", d)
	}

	// Another organization's owner with proof still cannot take it (global unique).
	rival, err := e.login(auth.OAuthLoginInput{Identity: google("g-rival", "rival@example.com", "example.com"), RegistrationEnabled: false})
	if err != nil {
		// Joined the admin's organization through the domain, so it is not an owner anywhere.
		t.Fatal(err)
	}
	if rival.Tenant.ID != admin.Tenant.ID || rival.Role != auth.RoleViewer {
		t.Fatalf("domain join: %+v", rival.SessionInfo)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'member.joined' AND actor_user_id = $1 AND metadata->>'via' = 'auth_domain'`, rival.User.ID); n != 1 {
		t.Fatal("domain join not audited")
	}
	second, err := e.login(auth.OAuthLoginInput{Identity: google("g-second", "boss@second.example", "second.example"), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	secondOwner := auth.Actor{TenantID: second.Tenant.ID, UserID: second.User.ID}
	pgtest.MustExec(t, e.admin, `UPDATE auth_identities SET hosted_domain = 'example.com', last_login_at = now() WHERE subject = 'g-second'`)
	if _, err := e.svc.CreateAuthDomain(e.ctx, secondOwner, "example.com", "", true); !errors.Is(err, auth.ErrDomainTaken) {
		t.Fatalf("second claim: %v", err)
	}

	// Cross-tenant isolation: the second organization neither sees nor changes the first's domain.
	list, err := e.svc.ListAuthDomains(e.ctx, second.Tenant.ID)
	if err != nil || len(list) != 0 {
		t.Fatalf("second organization lists %v %v", list, err)
	}
	member := "member"
	if _, err := e.svc.UpdateAuthDomain(e.ctx, secondOwner, d.ID, &member, nil); !errors.Is(err, auth.ErrAuthDomainNotFound) {
		t.Fatalf("cross-tenant update: %v", err)
	}
	if err := e.svc.DeleteAuthDomain(e.ctx, secondOwner, d.ID); !errors.Is(err, auth.ErrAuthDomainNotFound) {
		t.Fatalf("cross-tenant delete: %v", err)
	}
	// Only owners: a member of the first organization is refused by the service as well.
	if _, err := e.svc.UpdateAuthDomain(e.ctx, auth.Actor{TenantID: admin.Tenant.ID, UserID: rival.User.ID}, d.ID, &member, nil); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("viewer update: %v", err)
	}

	// hd rules: another hd, no hd (Gmail), a GitHub account and email_verified handled upstream.
	for name, id := range map[string]auth.OAuthIdentity{
		"hd mismatch": google("g-x", "x@other.example", "other.example"),
		"no hd":       google("g-y", "y@consumer.example", ""),
		"github":      github("555", "z@example.com"),
	} {
		if _, err := e.login(auth.OAuthLoginInput{Identity: id}); !errors.Is(err, auth.ErrOAuthNotInvited) {
			t.Errorf("%s: %v, want not_invited", name, err)
		}
	}

	// Role change applies to the next joiner; a disabled domain joins nobody.
	if _, err := e.svc.UpdateAuthDomain(e.ctx, owner, d.ID, &member, nil); err != nil {
		t.Fatal(err)
	}
	m, err := e.login(auth.OAuthLoginInput{Identity: google("g-m", "m@example.com", "example.com")})
	if err != nil || m.Role != auth.RoleMember {
		t.Fatalf("member join: %v %+v", err, m.SessionInfo)
	}
	// A join through the domain needs a free place: the capped plan holds 3 members and the
	// organization has them now (admin, the two domain joiners).
	pgtest.MustExec(t, e.admin, pgtest.CappedPlanSQL, `UPDATE tenants SET plan_key = 'capped' WHERE id = '`+admin.Tenant.ID.String()+`'`)
	var full *plans.LimitError
	if _, err := e.login(auth.OAuthLoginInput{Identity: google("g-full", "full@example.com", "example.com")}); !errors.As(err, &full) {
		t.Fatalf("domain join into a full organization: %v", err)
	}
	// A stored claim stops joining once the operator removes the domain from the list.
	if _, err := off0.OAuthLogin(e.ctx, auth.OAuthLoginInput{Identity: google("g-o", "o@example.com", "example.com"), IP: oauthIP}); !errors.Is(err, auth.ErrOAuthNotInvited) {
		t.Fatalf("join through a domain removed from the list: %v", err)
	}
	off := false
	if _, err := e.svc.UpdateAuthDomain(e.ctx, owner, d.ID, nil, &off); err != nil {
		t.Fatal(err)
	}
	if _, err := e.login(auth.OAuthLoginInput{Identity: google("g-n", "n@example.com", "example.com")}); !errors.Is(err, auth.ErrOAuthNotInvited) {
		t.Fatalf("disabled domain: %v", err)
	}
	if err := e.svc.DeleteAuthDomain(e.ctx, owner, d.ID); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'organization.auth_domain_changed' AND tenant_id = $1`, admin.Tenant.ID); n != 4 {
		t.Fatalf("domain audit rows = %d, want 4", n)
	}
}

func TestIntegrationOAuthLinkUnlink(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_link", auth.Options{})
	admin := e.adminLogin()
	ap := e.principal(admin)

	// An OAuth-only user cannot remove its only identity.
	u, err := e.login(auth.OAuthLoginInput{Identity: google("g-1", "solo@example.com", ""), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	up := e.principal(u)
	if err := e.svc.UnlinkIdentity(e.ctx, up, "google", oauthIP); !errors.Is(err, auth.ErrLastLoginMethod) {
		t.Fatalf("unlink the only identity: %v", err)
	}
	if err := e.svc.UnlinkIdentity(e.ctx, up, "github", oauthIP); !errors.Is(err, auth.ErrIdentityNotFound) {
		t.Fatalf("unlink a missing identity: %v", err)
	}

	// Linking: someone else's identity, a second identity of one provider, the same one again.
	if err := e.svc.LinkIdentity(e.ctx, ap, google("g-1", "solo@example.com", ""), oauthIP); !errors.Is(err, auth.ErrIdentityInUse) {
		t.Fatalf("link another user's identity: %v", err)
	}
	if err := e.svc.LinkIdentity(e.ctx, up, github("9", "solo@example.com"), oauthIP); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.LinkIdentity(e.ctx, up, github("9", "solo@example.com"), oauthIP); err != nil {
		t.Fatalf("relinking the same identity: %v", err)
	}
	if err := e.svc.LinkIdentity(e.ctx, up, github("10", "solo@example.com"), oauthIP); !errors.Is(err, auth.ErrAlreadyLinked) {
		t.Fatalf("second github identity: %v", err)
	}
	// Two concurrent links of one provider for one user: exactly one wins, the other is
	// already_linked whether it loses at the check or at the unique index.
	pw2, err := e.login(auth.OAuthLoginInput{Identity: google("g-race", "race@example.com", ""), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	rp := e.principal(pw2)
	errs := make(chan error, 2)
	for _, sub := range []string{"r-1", "r-2"} {
		go func() { errs <- e.svc.LinkIdentity(e.ctx, rp, github(sub, "race@example.com"), oauthIP) }()
	}
	e1, e2 := <-errs, <-errs
	if (e1 == nil) == (e2 == nil) || !errors.Is(errors.Join(e1, e2), auth.ErrAlreadyLinked) {
		t.Fatalf("concurrent links: %v, %v", e1, e2)
	}
	m, err := e.svc.ListIdentities(e.ctx, up)
	if err != nil || len(m.Identities) != 2 || m.PasswordSet || !m.PasswordLoginEnabled {
		t.Fatalf("identities: %+v %v", m, err)
	}
	// With two identities one may go, then the other is the last.
	if err := e.svc.UnlinkIdentity(e.ctx, up, "google", oauthIP); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.UnlinkIdentity(e.ctx, up, "github", oauthIP); !errors.Is(err, auth.ErrLastLoginMethod) {
		t.Fatalf("unlink the last identity: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action IN ('auth.identity_linked', 'auth.identity_unlinked') AND actor_user_id = $1`, u.User.ID); n != 2 {
		t.Fatalf("link audit rows = %d", n)
	}

	// A password user may unlink its only identity; linking with its own email marks it verified.
	pw, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "pw@example.com", Password: "a long enough password", IP: oauthIP})
	if err != nil {
		t.Fatal(err)
	}
	pp := e.principal(pw)
	if err := e.svc.LinkIdentity(e.ctx, pp, google("g-pw", "PW@example.com", ""), oauthIP); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND email_verified_at IS NOT NULL`, pw.User.ID); n != 1 {
		t.Fatal("linking with the same verified email did not mark it verified")
	}
	// Now the password user signs in with Google directly.
	if res, err := e.login(auth.OAuthLoginInput{Identity: google("g-pw", "pw@example.com", "")}); err != nil || res.User.ID != pw.User.ID {
		t.Fatalf("sign-in after link: %v", err)
	}
	if err := e.svc.UnlinkIdentity(e.ctx, pp, "google", oauthIP); err != nil {
		t.Fatalf("password user unlink: %v", err)
	}
}

func TestIntegrationPasswordLoginDisabled(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_pwoff", auth.Options{PasswordLoginDisabled: true})
	// The break-glass admin keeps the password.
	admin := e.adminLogin()
	if _, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "x@example.com", Password: "a long enough password", IP: oauthIP}); !errors.Is(err, auth.ErrPasswordLoginDisabled) {
		t.Fatalf("register: %v", err)
	}
	u, err := e.login(auth.OAuthLoginInput{Identity: google("g-1", "u@example.com", ""), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, e.admin, `UPDATE users SET password_hash = (SELECT password_hash FROM users WHERE email = 'admin') WHERE email = 'u@example.com'`)
	if _, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "u@example.com", Password: "admin password", IP: oauthIP}); !errors.Is(err, auth.ErrPasswordLoginDisabled) {
		t.Fatalf("non-admin password login: %v", err)
	}
	// A password that cannot be used does not count for the unlink guard; the admin's does.
	up := e.principal(u)
	if err := e.svc.UnlinkIdentity(e.ctx, up, "google", oauthIP); !errors.Is(err, auth.ErrLastLoginMethod) {
		t.Fatalf("unlink with an unusable password: %v", err)
	}
	ap := e.principal(admin)
	if err := e.svc.LinkIdentity(e.ctx, ap, github("1", "admin@example.com"), oauthIP); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.UnlinkIdentity(e.ctx, ap, "github", oauthIP); err != nil {
		t.Fatalf("admin unlink: %v", err)
	}
}

func TestIntegrationOAuthRateLimit(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_limit", auth.Options{IPLimiter: auth.NewLimiter(2, time.Minute, 100, clock.System{})})
	release, err := e.svc.ReserveOAuthAttempt(e.ctx, oauthIP)
	if err != nil {
		t.Fatal(err)
	}
	release()
	for i := 0; i < 2; i++ {
		if _, err := e.svc.ReserveOAuthAttempt(e.ctx, oauthIP); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.svc.ReserveOAuthAttempt(e.ctx, oauthIP); !errors.Is(err, auth.ErrRateLimited) {
		t.Fatalf("third failed attempt: %v", err)
	}
	// The password login of the same address shares the bucket.
	if _, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "admin", Password: "admin password", IP: oauthIP}); !errors.Is(err, auth.ErrRateLimited) {
		t.Fatalf("password login after oauth failures: %v", err)
	}
}

// A provider sign-in whose verified email matches an account links to it and keeps everything:
// the password, the memberships and the data. Sessions that existed before the link end.
func TestIntegrationOAuthLinksMatchingAccount(t *testing.T) {
	for _, verified := range []bool{false, true} {
		t.Run(fmt.Sprintf("verified=%v", verified), func(t *testing.T) {
			e := newOAuthEnv(t, fmt.Sprintf("auth_oauth_link_%v", verified), auth.Options{})
			const pwd = "a long enough password"
			first, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "ceo@corp.example", Password: pwd, IP: oauthIP})
			if err != nil {
				t.Fatal(err)
			}
			other, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "ceo@corp.example", Password: pwd, IP: oauthIP})
			if err != nil {
				t.Fatal(err)
			}
			uid := first.User.ID.String()
			if verified {
				pgtest.MustExec(t, e.admin, `UPDATE users SET email_verified_at = now() WHERE id = '`+uid+`'`)
			}
			// Open links of the account: a reset and a verification the squatter could still use.
			pgtest.MustExec(t, e.admin,
				`INSERT INTO password_resets (token_hash, user_id, email, expires_at) VALUES (sha256('pr'::bytea), '`+uid+`', 'ceo@corp.example', now() + interval '1 day')`,
				`INSERT INTO email_verifications (token_hash, user_id, email, expires_at) VALUES (sha256('ev'::bytea), '`+uid+`', 'ceo@corp.example', now() + interval '1 day')`)
			projects := e.count(`SELECT count(*) FROM projects WHERE tenant_id = $1`, first.Tenant.ID)

			res, err := e.login(auth.OAuthLoginInput{Identity: google("g-ceo", "CEO@corp.example", "")})
			if err != nil {
				t.Fatalf("link: %v", err)
			}
			if res.User.ID != first.User.ID || res.Tenant.ID != first.Tenant.ID || res.Role != auth.RoleOwner || !res.User.EmailVerified {
				t.Fatalf("linked session: %+v", res.SessionInfo)
			}
			// Every earlier session ended; the one of this sign-in works.
			for name, tok := range map[string]string{"registration": first.Token, "password login": other.Token} {
				if _, err := e.svc.Authenticate(e.ctx, tok); !errors.Is(err, auth.ErrUnauthenticated) {
					t.Fatalf("%s session after the link: %v", name, err)
				}
			}
			e.principal(res)
			// Memberships and data are intact. The password stays for an address that was verified
			// before; otherwise whoever registered it never proved it, and it is gone.
			_, loginErr := e.svc.Login(e.ctx, auth.LoginInput{Login: "ceo@corp.example", Password: pwd, IP: oauthIP})
			if verified && loginErr != nil {
				t.Fatalf("password after the link: %v", loginErr)
			}
			if !verified && loginErr == nil {
				t.Fatal("the password of an address nobody had verified still works after the link")
			}
			if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND (password_hash IS NOT NULL) = $2 AND email_verified_at IS NOT NULL`, uid, verified); n != 1 {
				t.Fatal("password kept or removed the wrong way, or email not verified")
			}
			if !verified {
				if n := e.count(`SELECT count(*) FROM password_resets WHERE user_id = $1 AND used_at IS NULL`, uid); n != 0 {
					t.Fatalf("%d open password resets after the link", n)
				}
				if n := e.count(`SELECT count(*) FROM email_verifications WHERE user_id = $1 AND used_at IS NULL`, uid); n != 0 {
					t.Fatalf("%d open email verifications after the link", n)
				}
			}
			if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.identity_linked' AND entity_id = $1 AND (metadata->>'passwordRemoved')::boolean = $2`, uid, !verified); n != 1 {
				t.Fatalf("auth.identity_linked rows with passwordRemoved=%v: %d", !verified, n)
			}
			if n := e.count(`SELECT count(*) FROM memberships WHERE user_id = $1 AND tenant_id = $2`, uid, first.Tenant.ID); n != 1 {
				t.Fatalf("memberships = %d, want the one kept", n)
			}
			if n := e.count(`SELECT count(*) FROM projects WHERE tenant_id = $1`, first.Tenant.ID); n != projects {
				t.Fatalf("projects = %d, want %d", n, projects)
			}
			if n := e.count(`SELECT count(*) FROM auth_identities WHERE user_id = $1 AND provider = 'google'`, uid); n != 1 {
				t.Fatal("identity not linked")
			}
			if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'auth.identity_linked' AND entity_id = $1 AND metadata->>'via' = 'sign_in' AND metadata->>'provider' = 'google'`, uid); n != 1 {
				t.Fatalf("auth.identity_linked rows = %d", n)
			}
			// The next sign-in is an ordinary one and ends nothing.
			again, err := e.login(auth.OAuthLoginInput{Identity: google("g-ceo", "ceo@corp.example", "")})
			if err != nil {
				t.Fatal(err)
			}
			e.principal(res)
			e.principal(again)
			// A second provider can still be linked from the account page.
			if err := e.svc.LinkIdentity(e.ctx, e.principal(res), github("gh-ceo", "ceo@corp.example"), oauthIP); err != nil {
				t.Fatalf("second provider: %v", err)
			}
			if n := e.count(`SELECT count(*) FROM auth_identities WHERE user_id = $1`, uid); n != 2 {
				t.Fatalf("identities = %d, want 2", n)
			}
		})
	}
}

// What the sign-in must not link: an account with another identity, a disabled one, the admin
// accounts. All answer account_exists and stay as they were.
func TestIntegrationOAuthLinkNever(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_link_never", auth.Options{})
	const pwd = "a long enough password"
	register := func(email string) auth.LoginResult {
		res, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: email, Password: pwd, IP: oauthIP})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	untouched := func(name, email string, res auth.LoginResult, sessionLives bool) {
		t.Helper()
		_, err := e.login(auth.OAuthLoginInput{Identity: google("g-"+name, email, "")})
		if !errors.Is(err, auth.ErrOAuthAccountExists) {
			t.Fatalf("%s: %v, want account_exists", name, err)
		}
		if _, err := e.svc.Authenticate(e.ctx, res.Token); sessionLives && err != nil {
			t.Fatalf("%s: session revoked: %v", name, err)
		}
		if n := e.count(`SELECT count(*) FROM users WHERE id = $1 AND password_hash IS NOT NULL`, res.User.ID); n != 1 {
			t.Fatalf("%s: password cleared", name)
		}
		if n := e.count(`SELECT count(*) FROM auth_identities WHERE subject = $1`, "g-"+name); n != 0 {
			t.Fatalf("%s: identity linked", name)
		}
	}

	withID := register("withid@corp.example")
	pgtest.MustExec(t, e.admin, `INSERT INTO auth_identities (user_id, provider, subject, email) VALUES ('`+withID.User.ID.String()+`', 'github', 'gh-1', 'withid@corp.example')`)
	untouched("withid", "withid@corp.example", withID, true)

	pa := register("pa@corp.example")
	pgtest.MustExec(t, e.admin, `UPDATE users SET is_platform_admin = true WHERE id = '`+pa.User.ID.String()+`'`)
	untouched("pa", "pa@corp.example", pa, true)

	sa := register("sa@corp.example")
	// Only one user may be the system admin: the flag moves.
	pgtest.MustExec(t, e.admin, `UPDATE users SET is_platform_admin = false, is_system_admin = false WHERE is_system_admin`)
	pgtest.MustExec(t, e.admin, `UPDATE users SET is_platform_admin = true, is_system_admin = true WHERE id = '`+sa.User.ID.String()+`'`)
	untouched("sa", "sa@corp.example", sa, true)

	off := register("off@corp.example")
	pgtest.MustExec(t, e.admin, `UPDATE users SET status = 'disabled' WHERE id = '`+off.User.ID.String()+`'`)
	untouched("off", "off@corp.example", off, false)
}

// The link happens before the invitation is looked at. A refused invitation leaves the account
// linked and otherwise unchanged; the user signs in with the provider afterwards.
func TestIntegrationOAuthLinkThenInvitationRefused(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_link_invite", auth.Options{})
	admin := e.adminLogin()
	actor := auth.Actor{TenantID: admin.Tenant.ID, UserID: admin.User.ID}
	_, token, err := e.svc.CreateInvitation(e.ctx, actor, auth.RoleMember, "")
	if err != nil {
		t.Fatal(err)
	}
	h, err := e.svc.CheckInvitation(e.ctx, token, oauthIP)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.login(auth.OAuthLoginInput{Identity: github("1001", "first@example.com"), InviteHash: h}); err != nil {
		t.Fatal(err)
	}
	const pwd = "a long enough password"
	mine, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "mine@example.com", Password: pwd, IP: oauthIP})
	if err != nil {
		t.Fatal(err)
	}
	// The invitation is used up: refused after the link.
	if _, err := e.login(auth.OAuthLoginInput{Identity: github("1002", "mine@example.com"), InviteHash: h}); !errors.Is(err, auth.ErrInvitationInvalid) {
		t.Fatalf("used invitation: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM auth_identities WHERE user_id = $1 AND provider = 'github'`, mine.User.ID); n != 1 {
		t.Fatal("identity not linked before the invitation was refused")
	}
	if n := e.count(`SELECT count(*) FROM memberships WHERE user_id = $1`, mine.User.ID); n != 1 {
		t.Fatalf("memberships = %d, want the own one only", n)
	}
	if n := e.count(`SELECT count(*) FROM memberships WHERE user_id = $1 AND tenant_id = $2`, mine.User.ID, admin.Tenant.ID); n != 0 {
		t.Fatal("joined the organization of a refused invitation")
	}
	// Registered with an address nobody verified, so the link removed its password.
	if _, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "mine@example.com", Password: pwd, IP: oauthIP}); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("password after the link of an unverified address: %v", err)
	}
	if res, err := e.login(auth.OAuthLoginInput{Identity: github("1002", "mine@example.com")}); err != nil || res.User.ID != mine.User.ID {
		t.Fatalf("sign-in after the link: %v", err)
	}
}

func TestIntegrationOAuthLinkConcurrent(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_link_race", auth.Options{})
	if _, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "race@corp.example", Password: "a long enough password", IP: oauthIP}); err != nil {
		t.Fatal(err)
	}
	const n = 5
	errs := make(chan error, n)
	for i := range n {
		go func() {
			_, err := e.login(auth.OAuthLoginInput{Identity: google(fmt.Sprintf("g-race-%d", i), "race@corp.example", "")})
			errs <- err
		}()
	}
	wins := 0
	for range n {
		err := <-errs
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, auth.ErrOAuthAccountExists):
			t.Fatalf("loser: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("winners = %d, want 1", wins)
	}
	if c := e.count(`SELECT count(*) FROM auth_identities WHERE email = 'race@corp.example'`); c != 1 {
		t.Fatalf("identities = %d", c)
	}
}

// Parallel callbacks of one identity (a double click, a retried redirect) all sign in as the same
// user, whether the first one links an existing account or creates a new one.
func TestIntegrationOAuthSameIdentityConcurrent(t *testing.T) {
	for _, existing := range []bool{true, false} {
		t.Run(fmt.Sprintf("existing=%v", existing), func(t *testing.T) {
			e := newOAuthEnv(t, fmt.Sprintf("auth_oauth_same_race_%v", existing), auth.Options{})
			if existing {
				if _, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "same@corp.example", Password: "a long enough password", IP: oauthIP}); err != nil {
					t.Fatal(err)
				}
			}
			const n = 8
			type result struct {
				res auth.LoginResult
				err error
			}
			out := make(chan result, n)
			start := make(chan struct{})
			for range n {
				go func() {
					<-start
					res, err := e.login(auth.OAuthLoginInput{Identity: google("g-same", "same@corp.example", ""), RegistrationEnabled: true})
					out <- result{res, err}
				}()
			}
			close(start)
			var users []string
			var results []auth.LoginResult
			for range n {
				r := <-out
				if r.err != nil {
					t.Fatalf("callback: %v", r.err)
				}
				users = append(users, r.res.User.ID.String())
				results = append(results, r.res)
			}
			// No callback ended another one's session (the link revokes only sessions from before it).
			for _, r := range results {
				e.principal(r)
			}
			for _, u := range users {
				if u != users[0] {
					t.Fatalf("callbacks signed in as different users: %v", users)
				}
			}
			if c := e.count(`SELECT count(*) FROM auth_identities WHERE subject = 'g-same'`); c != 1 {
				t.Fatalf("identities = %d", c)
			}
		})
	}
}

// A panel reset flags the user, but with password login off the flag cannot be cleared
// (changePassword is refused), so it must not lock the user out.
func TestIntegrationMustChangeIgnoredWhilePasswordLoginIsOff(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_mustchange", auth.Options{PasswordLoginDisabled: true})
	u, err := e.login(auth.OAuthLoginInput{Identity: google("g-mc", "mc@example.com", ""), RegistrationEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, e.admin, `UPDATE users SET password_must_change = true WHERE id = '`+u.User.ID.String()+`'`)

	res, err := e.login(auth.OAuthLoginInput{Identity: google("g-mc", "mc@example.com", "")})
	if err != nil {
		t.Fatal(err)
	}
	if res.User.MustChangePassword {
		t.Fatal("sign-in: MustChangePassword = true while password login is off")
	}
	if p := e.principal(res); p.MustChangePassword {
		t.Fatal("request: MustChangePassword = true while password login is off")
	}

	// With password login on, a password session of the same user is forced.
	on := e.service(auth.Options{})
	if p, err := on.Authenticate(e.ctx, res.Token); err != nil || p.MustChangePassword {
		t.Fatalf("provider session with password login on: %v, flag = %v", err, p.MustChangePassword)
	}
}

// A reset password is temporary: only a session opened with it is forced to replace it. A
// provider sign-in of the same user is not, does not clear the flag, and can still change the
// password; the password session is forced again, and changing the password clears the flag.
func TestIntegrationMustChangeOnlyInPasswordSessions(t *testing.T) {
	e := newOAuthEnv(t, "auth_oauth_mustchange_modes", auth.Options{})
	const pwd, next = "a long enough password", "another long password"
	reg, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: "both@example.com", Password: pwd, IP: oauthIP})
	if err != nil {
		t.Fatal(err)
	}
	uid := reg.User.ID.String()
	pgtest.MustExec(t, e.admin, `UPDATE users SET password_must_change = true, email_verified_at = now() WHERE id = '`+uid+`'`) // verified, so the link keeps the password

	viaProvider, err := e.login(auth.OAuthLoginInput{Identity: google("g-both", "both@example.com", "")})
	if err != nil {
		t.Fatal(err)
	}
	if viaProvider.User.MustChangePassword || e.principal(viaProvider).MustChangePassword {
		t.Fatal("provider session forced to change the password")
	}
	if info, err := e.svc.Me(e.ctx, e.principal(viaProvider)); err != nil || info.User.MustChangePassword {
		t.Fatalf("provider session, me: %v, flag = %v", err, info.User.MustChangePassword)
	}
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND password_must_change`, uid) != 1 {
		t.Fatal("a provider sign-in cleared the flag")
	}

	viaPassword, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "both@example.com", Password: pwd, IP: oauthIP})
	if err != nil || !viaPassword.User.MustChangePassword || !e.principal(viaPassword).MustChangePassword {
		t.Fatalf("password session: %v, flag = %v", err, viaPassword.User.MustChangePassword)
	}
	// Both sessions live at once, each with its own rule.
	if e.principal(viaProvider).MustChangePassword || !e.principal(viaPassword).MustChangePassword {
		t.Fatal("the rule of one session leaked into the other")
	}
	// Switching organization keeps how the session was opened.
	if sw, err := e.svc.SwitchOrganization(e.ctx, e.principal(viaPassword), viaPassword.Tenant.ID, oauthIP, ""); err != nil || !sw.User.MustChangePassword || !e.principal(sw).MustChangePassword {
		t.Fatalf("switched password session: %v", err)
	}

	// A provider session can change the password (the replacement session is a password one
	// with the flag cleared).
	changed, err := e.svc.ChangePassword(e.ctx, e.principal(viaProvider), auth.ChangePasswordInput{Current: pwd, New: next, IP: oauthIP})
	if err != nil || changed.User.MustChangePassword || e.principal(changed).MustChangePassword {
		t.Fatalf("change password in a provider session: %v", err)
	}
	if e.count(`SELECT count(*) FROM users WHERE id = $1 AND password_must_change`, uid) != 0 {
		t.Fatal("flag not cleared by changePassword")
	}
	if res, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "both@example.com", Password: next, IP: oauthIP}); err != nil || res.User.MustChangePassword {
		t.Fatalf("login after the change: %v", err)
	}
}
