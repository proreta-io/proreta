package auth_test

import (
	"errors"
	"net/netip"
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/auth"
)

// An invitation stops working once its creator leaves the organization, is removed from it, is
// disabled or is deleted; enabling the creator again does not bring it back.
func TestIntegrationInvitationNeedsActiveCreator(t *testing.T) {
	w := newInviteWorld(t, "auth_inv_creator")
	var adminID uuid.UUID
	if err := w.admin.QueryRow(w.ctx, `SELECT id FROM users WHERE is_system_admin`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	maintainer := func(email string) auth.Actor {
		res := w.register(email)
		exec(t, w.admin, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'maintainer')`, w.tenant, res.User.ID)
		// A second owner of the person's own organization, so disabling and deleting are allowed.
		exec(t, w.admin, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'owner')`, res.Tenant.ID, w.ownerID)
		return auth.Actor{TenantID: w.tenant, UserID: res.User.ID, IP: testIP}
	}
	invite := func(a auth.Actor) (uuid.UUID, string) {
		inv, token, err := w.svc.CreateInvitation(w.ctx, a, auth.RoleViewer, "")
		if err != nil {
			t.Fatal(err)
		}
		return inv.ID, token
	}
	ip := byte(1)
	refused := func(name, token string) {
		t.Helper()
		ip++ // failed lookups count against the per-IP invitation limit
		if _, err := w.svc.LookupInvitation(w.ctx, token, netip.AddrFrom4([4]byte{192, 0, 2, ip})); !errors.Is(err, auth.ErrInvitationInvalid) {
			t.Fatalf("%s: lookup %v", name, err)
		}
		if _, err := w.svc.Register(w.ctx, auth.RegisterInput{Email: name + "@example.net", Password: "a long enough password", IP: netip.AddrFrom4([4]byte{198, 51, 100, ip}), InviteToken: token}); !errors.Is(err, auth.ErrInvitationInvalid) {
			t.Fatalf("%s: register %v", name, err)
		}
	}

	removed, left, disabled, deleted := maintainer("removed@example.com"), maintainer("left@example.com"), maintainer("disabled@example.com"), maintainer("deleted@example.com")
	removedID, removedToken := invite(removed)
	_, leftToken := invite(left)
	_, disabledToken := invite(disabled)
	_, deletedToken := invite(deleted)
	_, ownerToken := invite(w.owner)

	if err := w.svc.RemoveMember(w.ctx, w.owner, removed.UserID); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.Leave(w.ctx, left); err != nil {
		t.Fatal(err)
	}
	exec(t, w.admin, `SELECT admin_set_user_status($1, $2, 'disabled', $3, NULL)`, adminID, disabled.UserID, uuid.New())
	exec(t, w.admin, `SELECT admin_set_user_status($1, $2, 'active', $3, NULL)`, adminID, disabled.UserID, uuid.New())
	exec(t, w.admin, `SELECT admin_delete_user($1, $2, $3, NULL)`, adminID, deleted.UserID, uuid.New())

	refused("removed", removedToken)
	refused("left", leftToken)
	refused("disabled", disabledToken)
	refused("deleted", deletedToken)

	// The list shows the link as revoked, so it no longer takes a member place either.
	list, err := w.svc.ListInvitations(w.ctx, w.tenant)
	if err != nil {
		t.Fatal(err)
	}
	for _, inv := range list {
		if inv.ID == removedID && inv.Status != auth.InvitationRevoked {
			t.Fatalf("removed creator's link is %s", inv.Status)
		}
	}
	// The links of an active creator are untouched.
	if _, err := w.svc.LookupInvitation(w.ctx, ownerToken, testIP); err != nil {
		t.Fatalf("owner's link: %v", err)
	}
}

// A user deleted while accepting an invitation ends with no membership: the accept either sees
// the deletion or holds the user until its membership is committed, which the deletion removes.
func TestIntegrationInvitationAcceptRacesUserDeletion(t *testing.T) {
	w := newInviteWorld(t, "auth_inv_accept_delete")
	var adminID uuid.UUID
	if err := w.admin.QueryRow(w.ctx, `SELECT id FROM users WHERE is_system_admin`).Scan(&adminID); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		want error
	}{{"accept", auth.ErrUnauthenticated}, {"password-join", auth.ErrInvalidCredentials}} {
		guest := w.register(c.name + "@example.org")
		// A second owner, so the deletion does not stop at the guest's own organization.
		exec(t, w.admin, `INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'owner')`, guest.Tenant.ID, w.ownerID)
		_, token, err := w.svc.CreateInvitation(w.ctx, w.owner, auth.RoleViewer, "")
		if err != nil {
			t.Fatal(err)
		}
		principal := w.principal(guest)

		del := w.env.AdminConn(t)
		tx, err := del.Begin(w.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(w.ctx, `SELECT admin_delete_user($1, $2, $3, NULL)`, adminID, guest.User.ID, uuid.New()); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() {
			var err error
			if c.name == "accept" {
				_, err = w.svc.AcceptInvitation(w.ctx, principal, token, testIP, "ua")
			} else {
				_, err = w.svc.Register(w.ctx, auth.RegisterInput{Email: guest.User.Login, Password: "a perfectly fine password", IP: testIP, InviteToken: token})
			}
			done <- err
		}()
		waitForLockWait(t, w.env, "")
		if err := tx.Commit(w.ctx); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !errors.Is(err, c.want) {
			t.Fatalf("%s: %v", c.name, err)
		}
		if n := w.count("memberships WHERE user_id = '" + guest.User.ID.String() + "'"); n != 0 {
			t.Fatalf("%s: the deleted user kept %d memberships", c.name, n)
		}
	}
}
