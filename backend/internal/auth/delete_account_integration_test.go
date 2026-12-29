package auth_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/auth"
)

// A member change of the person holds the organization and then needs the user row, which the deletion
// holds while it waits for the organization: the deletion gives way and runs again.
func TestIntegrationDeleteAccountRetriesAfterDeadlock(t *testing.T) {
	w := newInviteWorld(t, "auth_delete_deadlock")
	person := w.register("leaver@example.org")
	principal := w.principal(person)

	tx, err := w.env.AdminConn(t).Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Only the deletion looks for the deadlock, so it is always the one rolled back.
	if _, err := tx.Exec(w.ctx, `SET LOCAL deadlock_timeout = '30s'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(w.ctx, `SELECT 1 FROM tenants WHERE id = $1 FOR UPDATE`, person.Tenant.ID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- w.svc.DeleteAccount(w.ctx, principal, auth.DeleteAccountInput{
			Current: "a perfectly fine password", Confirmed: []uuid.UUID{person.Tenant.ID}, IP: testIP,
		})
	}()
	waitForLockWait(t, w.env, "auth_delete_account")
	// The lock of the audit row's foreign key.
	if _, err := tx.Exec(w.ctx, `SELECT 1 FROM users WHERE id = $1 FOR KEY SHARE`, person.User.ID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(w.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("deletion: %v", err)
	}
	if n := w.count("users WHERE status = 'deleted' AND id = '" + person.User.ID.String() + "'"); n != 1 {
		t.Fatal("the account was not deleted")
	}
}

// The platform admin cannot add a person whose account is being deleted, or is deleted. A disabled
// person can still be added.
func TestIntegrationSetMemberRefusesDeletedUser(t *testing.T) {
	w := newInviteWorld(t, "auth_set_member_deleted")
	var adminID uuid.UUID
	if err := w.admin.QueryRow(w.ctx, `SELECT id FROM users WHERE is_system_admin`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	platform := auth.PlatformActor(w.tenant, adminID, testIP)
	person, disabled := w.register("leaver@example.org"), w.register("disabled@example.org")

	tx, err := w.env.AdminConn(t).Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	p := w.principal(person)
	if _, err := tx.Exec(w.ctx, `SELECT set_config('app.tenant_id', $1, true)`, p.TenantID.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(w.ctx, `SELECT auth_delete_account($1, $2, $3, NULL)`, p.UserID, p.SessionID, []uuid.UUID{p.TenantID}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := w.svc.SetMember(w.ctx, platform, p.UserID, auth.RoleOwner)
		done <- err
	}()
	waitForLockWait(t, w.env, "")
	if err := tx.Commit(w.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, auth.ErrUserNotFound) {
		t.Fatalf("add during the deletion: %v, want ErrUserNotFound", err)
	}
	if _, _, err := w.svc.SetMember(w.ctx, platform, p.UserID, auth.RoleViewer); !errors.Is(err, auth.ErrUserNotFound) {
		t.Fatalf("add a deleted user: %v, want ErrUserNotFound", err)
	}
	if n := w.count("memberships WHERE user_id = '" + p.UserID.String() + "'"); n != 0 {
		t.Fatalf("the deleted user has %d memberships", n)
	}
	exec(t, w.admin, `UPDATE users SET status = 'disabled' WHERE id = $1`, disabled.User.ID)
	if m, _, err := w.svc.SetMember(w.ctx, platform, disabled.User.ID, auth.RoleViewer); err != nil || m.Status != "disabled" {
		t.Fatalf("add a disabled user: %+v %v", m, err)
	}
}
