package auth_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

type fakeChallenge struct {
	ok    bool
	err   error
	calls int
}

func (f *fakeChallenge) Verify(context.Context, string) (bool, error) {
	f.calls++
	return f.ok, f.err
}

const (
	registerPassword = "a perfectly fine password"
	registerAdmin    = "boss@example.com"
)

// registerEnv is a service with an email address as admin login and one organization, whose owner
// registered from another client address than the tests use.
type registerEnv struct {
	ctx   context.Context
	svc   *auth.Service
	admin *pgx.Conn
	owner auth.Actor
}

func newRegisterEnv(t *testing.T, name string, opts auth.Options) *registerEnv {
	t.Helper()
	env := pgtest.New(t, pgtest.DBName(name))
	opts.SessionTTL = time.Hour
	svc, err := auth.NewService(env.Pool(t, env.APIURL, 8), opts)
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := crypto.HashPassword("pw", cheap)
	ctx := context.Background()
	if err := svc.BootstrapAdmin(ctx, registerAdmin, hash); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Register(ctx, auth.RegisterInput{Email: "owner@example.com", Password: registerPassword, IP: testIP, ChallengeToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	return &registerEnv{ctx: ctx, svc: svc, admin: env.AdminConn(t), owner: auth.Actor{TenantID: res.Tenant.ID, UserID: res.User.ID, IP: testIP}}
}

func TestIntegrationRegistrationLimit(t *testing.T) {
	w := newRegisterEnv(t, "auth_register_limit", auth.Options{})
	svc := w.svc
	ip := netip.MustParseAddr("192.0.2.77")
	register := func(email, password, invite string, ip netip.Addr) error {
		_, err := svc.Register(w.ctx, auth.RegisterInput{Email: email, Password: password, IP: ip, InviteToken: invite})
		return err
	}
	// Policy failures count against nothing.
	for range 10 {
		var verr *validation.Error
		if err := register("a@example.net", "short", "", ip); !errors.As(err, &verr) {
			t.Fatal(err)
		}
	}
	if err := register("a@example.net", registerPassword, "", ip); err != nil {
		t.Fatal(err)
	}
	// A taken address counts, the configured admin login exactly like it.
	for _, email := range []string{"a@example.net", registerAdmin, "a@example.net", registerAdmin} {
		if err := register(email, registerPassword, "", ip); !errors.Is(err, auth.ErrEmailTaken) {
			t.Fatalf("%s: %v", email, err)
		}
	}
	for _, email := range []string{"b@example.net", "a@example.net", registerAdmin} {
		var rl *auth.RateLimitedError
		if err := register(email, registerPassword, "", ip); !errors.As(err, &rl) || rl.RetryAfter > time.Hour || rl.RetryAfter < 50*time.Minute {
			t.Fatalf("sixth attempt with %s: %v", email, err)
		}
	}
	// Another address, an invitation and a login from the limited address still work.
	if err := register("b@example.net", registerPassword, "", netip.MustParseAddr("192.0.2.78")); err != nil {
		t.Fatal(err)
	}
	_, token, _, err := w.svc.CreateInvitationFor(w.ctx, w.owner, auth.InvitationInput{Role: auth.RoleViewer})
	if err != nil {
		t.Fatal(err)
	}
	if err := register("guest@example.net", registerPassword, token, ip); err != nil {
		t.Fatalf("invited: %v", err)
	}
	if _, err := svc.Login(w.ctx, auth.LoginInput{Login: "a@example.net", Password: registerPassword, IP: ip}); err != nil {
		t.Fatalf("login: %v", err)
	}
}

// The configured admin login gets the same answer as any other taken address, so nobody can find it.
func TestIntegrationRegisterDoesNotRevealAdminLogin(t *testing.T) {
	w := newRegisterEnv(t, "auth_register_oracle", auth.Options{})
	_, invite, _, err := w.svc.CreateInvitationFor(w.ctx, w.owner, auth.InvitationInput{Role: auth.RoleViewer})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, invite string
		emails       []string
		want         error
	}{
		{"unknown invitation", "bogus", []string{registerAdmin, "owner@example.com", "nobody@example.net"}, auth.ErrInvitationInvalid},
		{"open invitation, wrong password", invite, []string{registerAdmin, "owner@example.com"}, auth.ErrInvalidCredentials},
		{"no invitation", "", []string{registerAdmin, "owner@example.com"}, auth.ErrEmailTaken},
	} {
		for _, email := range tc.emails {
			if _, err := w.svc.Register(w.ctx, auth.RegisterInput{Email: email, Password: "another fine password", IP: netip.MustParseAddr("192.0.2.77"), InviteToken: tc.invite}); !errors.Is(err, tc.want) {
				t.Errorf("%s, %s: %v, want %v", tc.name, email, err, tc.want)
			}
		}
	}
}

// While the challenge cannot be checked, the registration attempts stay counted, which bounds the
// outgoing calls, and the sign-in of the same address works.
func TestIntegrationRegistrationChallengeOutage(t *testing.T) {
	ch, logs := &fakeChallenge{ok: true}, &bytes.Buffer{}
	ip := netip.MustParseAddr("192.0.2.77")
	clk := &fakeClock{now: time.Now().UTC()}
	w := newRegisterEnv(t, "auth_register_outage", auth.Options{
		Challenge: ch, Clock: clk, IPLimiter: auth.NewLimiter(1, time.Hour, 100, clk), Logger: slog.New(slog.NewTextHandler(logs, nil)),
	})
	ch.err, ch.calls = errors.New("unreachable"), 0
	in := auth.RegisterInput{Email: "a@example.net", Password: registerPassword, IP: ip, ChallengeToken: "tok"}

	// A client that goes away is no outage.
	gone, cancel := context.WithCancel(w.ctx)
	cancel()
	if _, err := w.svc.Register(gone, in); !errors.Is(err, context.Canceled) || strings.Contains(logs.String(), "level=ERROR") {
		t.Fatalf("cancelled: %v\n%s", err, logs)
	}
	for range 4 {
		if _, err := w.svc.Register(w.ctx, in); !errors.Is(err, auth.ErrChallengeUnavailable) {
			t.Fatal(err)
		}
	}
	if _, err := w.svc.Register(w.ctx, in); !errors.Is(err, auth.ErrRateLimited) || ch.calls != 5 {
		t.Fatalf("sixth attempt: %v after %d calls", err, ch.calls)
	}
	if _, err := w.svc.Login(w.ctx, auth.LoginInput{Login: "owner@example.com", Password: registerPassword, IP: ip}); err != nil {
		t.Fatalf("sign-in during the outage: %v", err)
	}
}

func TestIntegrationRegistrationChallenge(t *testing.T) {
	ch := &fakeChallenge{ok: true}
	w := newRegisterEnv(t, "auth_register_challenge", auth.Options{Challenge: ch})
	svc := w.svc
	ch.ok, ch.calls = false, 0
	ip := netip.MustParseAddr("192.0.2.77")
	register := func(email, challenge, invite string) error {
		_, err := svc.Register(w.ctx, auth.RegisterInput{Email: email, Password: registerPassword, IP: ip, ChallengeToken: challenge, InviteToken: invite})
		return err
	}
	users := func() (n int) {
		if err := w.admin.QueryRow(w.ctx, `SELECT count(*) FROM users`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := users()
	// No token: refused without a call to the verifier and without using up the limit.
	for range 10 {
		if err := register("a@example.net", "", ""); !errors.Is(err, auth.ErrChallengeFailed) {
			t.Fatal(err)
		}
	}
	if ch.calls != 0 {
		t.Fatalf("%d calls without a token", ch.calls)
	}
	// A refused token counts, and the answer does not reveal a taken address.
	ch.err = nil
	for _, email := range []string{"a@example.net", registerAdmin} {
		if err := register(email, "tok", ""); !errors.Is(err, auth.ErrChallengeFailed) {
			t.Fatalf("%s: %v", email, err)
		}
	}
	if n := users(); n != before {
		t.Fatalf("users %d, want %d", n, before)
	}
	ch.ok = true
	if err := register("a@example.net", "tok", ""); err != nil {
		t.Fatal(err)
	}
	// An invitation needs no challenge.
	calls := ch.calls
	_, token, _, err := w.svc.CreateInvitationFor(w.ctx, w.owner, auth.InvitationInput{Role: auth.RoleViewer})
	if err != nil {
		t.Fatal(err)
	}
	if err := register("guest@example.net", "", token); err != nil || ch.calls != calls {
		t.Fatalf("invited: %v, %d calls", err, ch.calls-calls)
	}
	// The last two attempts of the hour, then the limit answers before the verifier is asked.
	ch.ok = false
	for range 2 {
		_ = register("b@example.net", "tok", "")
	}
	calls = ch.calls
	if err := register("b@example.net", "tok", ""); !errors.Is(err, auth.ErrRateLimited) || ch.calls != calls {
		t.Fatalf("over the limit: %v, %d calls", err, ch.calls-calls)
	}
}
