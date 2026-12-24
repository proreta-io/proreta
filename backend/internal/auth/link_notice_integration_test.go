package auth_test

import (
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// linkedBySignIn is true only in the session of the sign-in that linked a provider to an existing
// account with a password.
func TestIntegrationLinkedBySignIn(t *testing.T) {
	now := clock.NewFake(time.Now())
	e := newOAuthEnv(t, "auth_link_notice", auth.Options{Clock: now})
	const pwd = "a long enough password"
	notice := func(name string, res auth.LoginResult, want bool) {
		t.Helper()
		info, err := e.svc.Me(e.ctx, e.principal(res))
		if err != nil {
			t.Fatal(err)
		}
		if info.LinkedBySignIn != want {
			t.Fatalf("%s: linkedBySignIn = %v, want %v", name, info.LinkedBySignIn, want)
		}
	}
	register := func(email string, verified bool) auth.LoginResult {
		t.Helper()
		res, err := e.svc.Register(e.ctx, auth.RegisterInput{Email: email, Password: pwd, IP: oauthIP})
		if err != nil {
			t.Fatal(err)
		}
		if verified {
			pgtest.MustExec(t, e.admin, `UPDATE users SET email_verified_at = now() WHERE id = '`+res.User.ID.String()+`'`)
		}
		return res
	}
	signIn := func(id auth.OAuthIdentity) auth.LoginResult {
		t.Helper()
		res, err := e.login(auth.OAuthLoginInput{Identity: id, RegistrationEnabled: true})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	passwordLogin := func(email string) auth.LoginResult {
		t.Helper()
		res, err := e.svc.Login(e.ctx, auth.LoginInput{Login: email, Password: pwd, IP: oauthIP})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	notice("no identity", register("none@corp.example", true), false)

	reg := register("ceo@corp.example", true)
	linked := signIn(google("g-ceo", "ceo@corp.example", ""))
	if linked.User.ID != reg.User.ID {
		t.Fatal("the sign-in did not link the account")
	}
	notice("the linking sign-in", linked, true)
	notice("a password sign-in right after the link", passwordLogin("ceo@corp.example"), false)

	// The window, seen from the linking session.
	for _, c := range []struct {
		age  string
		want bool
	}{{"4 seconds", true}, {"6 seconds", false}, {"-1 second", false}} {
		pgtest.MustExec(t, e.admin, `UPDATE auth_identities AS i SET created_at = s.created_at - interval '`+c.age+`'
			FROM sessions AS s WHERE s.user_id = i.user_id AND NOT s.opened_with_password AND i.subject = 'g-ceo'`)
		notice("an identity older by "+c.age, linked, c.want)
	}
	pgtest.MustExec(t, e.admin, `UPDATE auth_identities AS i SET created_at = s.created_at
		FROM sessions AS s WHERE s.user_id = i.user_id AND NOT s.opened_with_password AND i.subject = 'g-ceo'`)

	now.Advance(10 * time.Second)
	notice("a second provider sign-in", signIn(google("g-ceo", "ceo@corp.example", "")), false)
	notice("the linking session later", linked, true)

	// Linked on the profile page: neither that session nor the next provider sign-in.
	acc := register("acc@corp.example", true)
	if err := e.svc.LinkIdentity(e.ctx, e.principal(acc), google("g-acc", "acc@corp.example", ""), oauthIP); err != nil {
		t.Fatal(err)
	}
	notice("the session that linked a provider", acc, false)
	now.Advance(10 * time.Second)
	notice("a provider sign-in after that", signIn(google("g-acc", "acc@corp.example", "")), false)

	// A second provider linked on the profile page of a provider session, then a switch at once.
	two := signIn(google("g-acc", "acc@corp.example", ""))
	if err := e.svc.LinkIdentity(e.ctx, e.principal(two), github("gh-acc", "acc@corp.example"), oauthIP); err != nil {
		t.Fatal(err)
	}
	switched, err := e.svc.SwitchOrganization(e.ctx, e.principal(two), two.Tenant.ID, oauthIP, "ua")
	if err != nil {
		t.Fatal(err)
	}
	notice("a switch right after linking a second provider", switched, false)

	notice("an account the sign-in created", signIn(google("g-new", "new@corp.example", "")), false)

	// The password of an address nobody had verified is removed by the link: there is none to change.
	register("open@corp.example", false)
	notice("a link that removed the password", signIn(google("g-open", "open@corp.example", "")), false)
}
