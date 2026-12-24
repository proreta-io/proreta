package auth_test

import (
	"errors"
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// The current password may be left out only in the session a provider sign-in has just opened, and only
// when the provider proved the address of the account.
func TestIntegrationChangePasswordAfterProviderSignIn(t *testing.T) {
	now := clock.NewFake(time.Now().Truncate(time.Microsecond))
	e := newOAuthEnv(t, "auth_provider_password", auth.Options{Clock: now})
	const oldPwd, newPwd = "somebody else chose this", "the owner chose this one"

	account := func(email, subject, providerEmail string) auth.LoginResult {
		t.Helper()
		res, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: email, Password: oldPwd, IP: oauthIP})
		if err != nil {
			t.Fatal(err)
		}
		pgtest.MustExec(t, e.admin, `UPDATE users SET email_verified_at = now() WHERE id = '`+res.User.ID.String()+`'`)
		if err := e.svc.LinkIdentity(e.ctx, e.principal(res), google(subject, providerEmail, ""), oauthIP); err != nil {
			t.Fatal(err)
		}
		now.Advance(time.Second)
		return res
	}
	signIn := func(subject, email string) auth.LoginResult {
		t.Helper()
		res, err := e.login(auth.OAuthLoginInput{Identity: google(subject, email, "")})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	change := func(res auth.LoginResult, current, next string) (auth.LoginResult, error) {
		t.Helper()
		return e.svc.ChangePassword(e.ctx, e.principal(res), auth.ChangePasswordInput{Current: current, New: next, IP: oauthIP})
	}
	refused := func(name string, res auth.LoginResult) {
		t.Helper()
		info, err := e.svc.Me(e.ctx, e.principal(res))
		if err != nil {
			t.Fatal(err)
		}
		if info.CurrentPasswordOptional {
			t.Fatalf("%s: the session says the current password is optional", name)
		}
		if _, err := change(res, "", newPwd); !fieldErrorOn(err, "currentPassword") {
			t.Fatalf("%s: %v, want an error on currentPassword", name, err)
		}
	}

	// The password session, also after it linked a provider itself.
	pwdSession := account("ada@corp.example", "g-ada", "ada@corp.example")
	refused("a password session that linked a provider", pwdSession)

	// Another session of the user does not profit from the sign-in, at the same moment either.
	fresh := signIn("g-ada", "ada@corp.example")
	refused("a password session next to a provider sign-in", pwdSession)

	// A replaced session has a new creation time, which must not start a new window.
	now.Advance(time.Second)
	switched, err := e.svc.SwitchOrganization(e.ctx, e.principal(fresh), fresh.Tenant.ID, oauthIP, "ua")
	if err != nil {
		t.Fatal(err)
	}
	refused("a session after an organization switch", switched)

	// The end of the window.
	late := signIn("g-ada", "ada@corp.example")
	now.Advance(10 * time.Minute)
	refused("ten minutes later", late)

	// An earlier provider session loses the exception to a later one.
	first := signIn("g-ada", "ada@corp.example")
	now.Advance(time.Second)
	res := signIn("g-ada", "ada@corp.example")
	refused("an earlier provider session", first)

	// A provider account with another address proves nothing about the login.
	account("eve@corp.example", "g-eve", "eve@home.example")
	refused("a provider with another address", signIn("g-eve", "eve@home.example"))

	// A password issued by somebody else is still asked for.
	pgtest.MustExec(t, e.admin, `UPDATE users SET password_must_change = true WHERE email = 'ada@corp.example'`)
	refused("a required change", res)
	pgtest.MustExec(t, e.admin, `UPDATE users SET password_must_change = false WHERE email = 'ada@corp.example'`)

	now.Advance(9 * time.Minute)
	if info, err := e.svc.Me(e.ctx, e.principal(res)); err != nil || !info.CurrentPasswordOptional {
		t.Fatalf("a fresh provider session: %+v %v, want the current password optional", info, err)
	}
	if _, err := change(res, "not the password", newPwd); !fieldErrorOn(err, "currentPassword") {
		t.Fatalf("a wrong current password in a fresh session: %v", err)
	}
	if _, err := change(res, "", "short"); !fieldErrorOn(err, "newPassword") {
		t.Fatalf("a short password: %v", err)
	}
	if _, err := change(res, "", oldPwd); !fieldErrorOn(err, "newPassword") {
		t.Fatalf("the unchanged password: %v", err)
	}
	changed, err := change(res, "", newPwd)
	if err != nil {
		t.Fatal(err)
	}
	refused("the session after the change", changed)
	if _, err := e.svc.Authenticate(e.ctx, pwdSession.Token); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("the password session after the change: %v, want it ended", err)
	}
	if _, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "ada@corp.example", Password: oldPwd, IP: oauthIP}); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("sign-in with the old password: %v", err)
	}
	if _, err := e.svc.Login(e.ctx, auth.LoginInput{Login: "ada@corp.example", Password: newPwd, IP: oauthIP}); err != nil {
		t.Fatalf("sign-in with the new password: %v", err)
	}
	var via string
	if err := e.admin.QueryRow(e.ctx, `SELECT metadata->>'via' FROM audit_log WHERE action = 'auth.password_changed'`).Scan(&via); err != nil || via != "provider_sign_in" {
		t.Fatalf("audit via = %q %v", via, err)
	}
}
