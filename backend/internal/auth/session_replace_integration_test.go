package auth_test

import (
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/auth"
)

// Switching the organization and accepting an invitation replace the session in one transaction: the
// old one ends with the new one, a failed deletion leaves only the old one, and a session that has
// already ended opens nothing.
func TestIntegrationReplaceSession(t *testing.T) {
	w := newInviteWorld(t, "auth_replace_session")
	sessions := func(id uuid.UUID) int {
		t.Helper()
		var n int
		if err := w.admin.QueryRow(w.ctx, `SELECT count(*) FROM sessions WHERE user_id = $1`, id).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// Each case returns a user with one session and the operation that replaces it.
	type replace func(auth.Principal) (auth.LoginResult, error)
	cases := []struct {
		name    string
		prepare func(user auth.LoginResult) replace
	}{
		{"switch", func(user auth.LoginResult) replace {
			exec(t, w.admin, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'viewer')`, w.tenant, user.User.ID)
			return func(p auth.Principal) (auth.LoginResult, error) {
				return w.svc.SwitchOrganization(w.ctx, p, w.tenant, testIP, "ua")
			}
		}},
		{"accept", func(auth.LoginResult) replace {
			_, token, err := w.svc.CreateInvitation(w.ctx, w.owner, auth.RoleViewer, "")
			if err != nil {
				t.Fatal(err)
			}
			return func(p auth.Principal) (auth.LoginResult, error) {
				return w.svc.AcceptInvitation(w.ctx, p, token, testIP, "ua")
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			user := w.register(c.name + "@example.org")
			run := c.prepare(user)
			p := w.principal(user)
			members := w.count("memberships")

			exec(t, w.admin, `REVOKE EXECUTE ON FUNCTION auth_delete_session(uuid, uuid) FROM proreta_api`)
			_, err := run(p)
			exec(t, w.admin, `GRANT EXECUTE ON FUNCTION auth_delete_session(uuid, uuid) TO proreta_api`)
			if err == nil {
				t.Fatal("a failed deletion was not reported")
			}
			if w.principal(user).SessionID != p.SessionID || sessions(user.User.ID) != 1 || w.count("memberships") != members {
				t.Fatalf("after a failed deletion: %d sessions, want the old one only", sessions(user.User.ID))
			}

			res, err := run(p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.svc.Authenticate(w.ctx, user.Token); !errors.Is(err, auth.ErrUnauthenticated) {
				t.Fatalf("the replaced session: %v", err)
			}
			if got := w.principal(res); got.TenantID != w.tenant || sessions(user.User.ID) != 1 {
				t.Fatalf("new session in %s, %d sessions", got.TenantID, sessions(user.User.ID))
			}
		})
		t.Run(c.name+" with a session that has ended", func(t *testing.T) {
			user := w.register(c.name + "-ended@example.org")
			run := c.prepare(user)
			p := w.principal(user)
			members := w.count("memberships")
			if err := w.svc.Logout(w.ctx, p, testIP); err != nil {
				t.Fatal(err)
			}
			if _, err := run(p); !errors.Is(err, auth.ErrUnauthenticated) {
				t.Fatalf("an ended session: %v", err)
			}
			if sessions(user.User.ID) != 0 || w.count("memberships") != members {
				t.Fatal("an ended session opened a new one or joined the organization")
			}
		})
	}

	t.Run("parallel switches", func(t *testing.T) {
		user := w.register("parallel@example.org")
		run := cases[0].prepare(user)
		p := w.principal(user)
		errs := make([]error, 4)
		var wg sync.WaitGroup
		for i := range errs {
			wg.Go(func() { _, errs[i] = run(p) })
		}
		wg.Wait()
		won := 0
		for _, err := range errs {
			if err == nil {
				won++
			} else if !errors.Is(err, auth.ErrUnauthenticated) {
				t.Fatal(err)
			}
		}
		if won != 1 || sessions(user.User.ID) != 1 {
			t.Fatalf("%d switches won, %d sessions, want one of each", won, sessions(user.User.ID))
		}
	})

	// The first operation waits for a row it locks, a password change of the same session for the user;
	// then both go on: the first one wins and the change is refused, without a deadlock.
	for _, first := range []struct {
		name string
		hold string
		run  func(auth.Principal) error
	}{
		{"switch", `SELECT 1 FROM users WHERE id = $1 AND $2::uuid IS NOT NULL FOR UPDATE`, func(p auth.Principal) error {
			_, err := w.svc.SwitchOrganization(w.ctx, p, p.TenantID, testIP, "ua")
			return err
		}},
		{"logout", `SELECT 1 FROM sessions WHERE user_id = $1 AND id = $2 FOR UPDATE`, func(p auth.Principal) error { return w.svc.Logout(w.ctx, p, testIP) }},
	} {
		t.Run("a password change during a "+first.name, func(t *testing.T) {
			user := w.register("change-" + first.name + "@example.org")
			p := w.principal(user)
			tx, err := w.env.AdminConn(t).Begin(w.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(w.ctx, first.hold, user.User.ID, p.SessionID); err != nil {
				t.Fatal(err)
			}
			done, changed := make(chan error, 1), make(chan error, 1)
			go func() { done <- first.run(p) }()
			waitForLockWait(t, w.env, "")
			go func() {
				_, err := w.svc.ChangePassword(w.ctx, p, auth.ChangePasswordInput{Current: "a perfectly fine password", New: strongPassword, IP: testIP})
				changed <- err
			}()
			waitForLockWait(t, w.env, "LockUserForPasswordChange")
			if err := tx.Commit(w.ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatalf("%s: %v", first.name, err)
			}
			if err := <-changed; !errors.Is(err, auth.ErrUnauthenticated) {
				t.Fatalf("password change of an ended session: %v", err)
			}
		})
	}

	// The removal deletes the session that the switch replaces, and the membership it needs.
	t.Run("a switch during the removal of the member", func(t *testing.T) {
		user := w.register("removed@example.org")
		res, err := cases[0].prepare(user)(w.principal(user))
		if err != nil {
			t.Fatal(err)
		}
		p := w.principal(res)
		tx, err := w.env.AdminConn(t).Begin(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(w.ctx, `SELECT 1 FROM memberships WHERE tenant_id = $1 AND user_id = $2 FOR UPDATE`, w.tenant, user.User.ID); err != nil {
			t.Fatal(err)
		}
		removed, switched := make(chan error, 1), make(chan error, 1)
		go func() { removed <- w.svc.RemoveMember(w.ctx, w.owner, user.User.ID) }()
		waitForLockWait(t, w.env, "LockMember")
		go func() {
			_, err := w.svc.SwitchOrganization(w.ctx, p, w.tenant, testIP, "ua")
			switched <- err
		}()
		waitForLockWait(t, w.env, "FROM tenants")
		if err := tx.Commit(w.ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-removed; err != nil {
			t.Fatalf("removal: %v", err)
		}
		if err := <-switched; !errors.Is(err, auth.ErrOrganizationNotFound) || sessions(user.User.ID) != 0 {
			t.Fatalf("switch of a removed member: %v, %d sessions", err, sessions(user.User.ID))
		}
	})

	t.Run("only the session of the user", func(t *testing.T) {
		a, b := w.register("a@example.org"), w.register("b@example.org")
		pb := w.principal(b)
		var n int
		if err := w.admin.QueryRow(w.ctx, `SELECT auth_delete_session($1, $2)`, pb.SessionID, a.User.ID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("deleted %d sessions of another user, %v", n, err)
		}
		w.principal(b)
	})
}
