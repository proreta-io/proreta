package auth_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/projects"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
)

// A lower role revokes the open links its holder could not create any more, and only those.
func TestIntegrationDemotionRevokesInvitations(t *testing.T) {
	w := newInviteWorld(t, "auth_inv_demotion")
	projectsSvc := projects.NewService(w.env.Pool(t, w.env.APIURL, 4))
	owner := projects.Actor{TenantID: w.tenant, Access: authz.Actor{UserID: w.ownerID, Role: authz.Owner}}
	invite := func(a auth.Actor, role string, project *uuid.UUID) uuid.UUID {
		t.Helper()
		inv, _, _, err := w.svc.CreateInvitationFor(w.ctx, a, auth.InvitationInput{Role: role, ProjectID: project})
		if err != nil {
			t.Fatal(err)
		}
		return inv.ID
	}
	want := func(step string, id uuid.UUID, open bool) {
		t.Helper()
		var got bool
		if err := w.admin.QueryRow(w.ctx, `SELECT revoked_at IS NULL FROM invitations WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != open {
			t.Errorf("%s: open = %v, want %v", step, got, open)
		}
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	setRole := func(role string) {
		t.Helper()
		_, err := w.svc.ChangeRole(w.ctx, w.owner, w.maintainer.UserID, role)
		check(err)
	}
	putRole := func(a auth.Actor, role authz.Role) {
		t.Helper()
		_, err := projectsSvc.PutMember(w.ctx, owner, w.defaultProject, a.UserID, role)
		check(err)
	}

	setRole("owner")
	org, def, other := invite(w.maintainer, "maintainer", nil), invite(w.maintainer, "maintainer", &w.defaultProject), invite(w.maintainer, "viewer", &w.otherProject)
	projOwner := invite(w.maintainer, "owner", &w.defaultProject)
	foreign := invite(w.owner, "maintainer", nil)
	setRole("maintainer")
	want("owner to maintainer, organization", org, true)
	want("owner to maintainer, project maintainer", def, true)
	want("owner to maintainer, project owner", projOwner, false)
	putRole(w.maintainer, authz.Maintainer)
	setRole("viewer")
	want("to viewer, organization", org, false)
	want("to viewer, project with a direct role", def, true)
	want("to viewer, other project", other, false)
	want("link of someone else", foreign, true)
	putRole(w.maintainer, authz.Member)
	want("lower project role", def, false)

	left := invite(w.projMaintainerOnly, "viewer", &w.defaultProject)
	putRole(w.projMaintainerOnly, authz.Owner)
	want("raised project role", left, true)
	check(projectsSvc.RemoveMember(w.ctx, owner, w.defaultProject, w.projMaintainerOnly.UserID))
	want("removed from the project", left, false)

	// No organization role at all, through the platform admin's path.
	setRole("maintainer")
	last := invite(w.maintainer, "viewer", nil)
	if _, _, err := w.svc.SetMember(w.ctx, auth.PlatformActor(w.tenant, w.ownerID, testIP), w.maintainer.UserID, ""); err != nil {
		t.Fatal(err)
	}
	want("to no role", last, false)

	// A platform admin can still create the link, so it stays.
	setRole("maintainer")
	kept := invite(w.maintainer, "maintainer", nil)
	exec(t, w.admin, `UPDATE users SET is_platform_admin = true WHERE id = $1`, w.maintainer.UserID)
	setRole("viewer")
	want("platform admin", kept, true)
}

// Member changes, project changes, invitations and status pages of one organization take their locks
// in one order; a deadlock fails one of them.
func TestIntegrationMemberChangesDoNotDeadlock(t *testing.T) {
	w := newInviteWorld(t, "auth_inv_locks")
	pool := w.env.Pool(t, w.env.APIURL, 16)
	projectsSvc := projects.NewService(pool)
	access := authz.Actor{UserID: w.ownerID, Role: authz.Owner}
	owner := projects.Actor{TenantID: w.tenant, Access: access}
	pages := statuspages.NewService(pool, statuspages.Options{})
	roles := []authz.Role{authz.Viewer, authz.Maintainer}
	orgRoles := []string{"viewer", "maintainer"}
	ops := map[string]func(i int) error{
		"put project member": func(i int) error {
			_, err := projectsSvc.PutMember(w.ctx, owner, w.defaultProject, w.projOnly.UserID, roles[i%2])
			return err
		},
		"rename project": func(i int) error {
			name := fmt.Sprintf("Name %d", i)
			_, err := projectsSvc.Update(w.ctx, owner, w.defaultProject, projects.UpdateInput{Name: &name})
			return err
		},
		"change role": func(i int) error {
			_, err := w.svc.ChangeRole(w.ctx, w.owner, w.maintainer.UserID, orgRoles[i%2])
			return err
		},
		"invite and revoke": func(int) error {
			inv, _, _, err := w.svc.CreateInvitationFor(w.ctx, w.owner, auth.InvitationInput{Role: "viewer", ProjectID: &w.defaultProject})
			if err != nil {
				return err
			}
			return w.svc.RevokeInvitation(w.ctx, w.owner, inv.ID)
		},
		"create status page": func(i int) error {
			_, err := pages.Create(w.ctx, statuspages.Actor{TenantID: w.tenant, Access: access}, statuspages.CreateInput{Slug: fmt.Sprintf("lock-page-%d", i), Title: "T", ProjectID: &w.defaultProject})
			return err
		},
	}
	var wg sync.WaitGroup
	for name, op := range ops {
		wg.Go(func() {
			for i := range 40 {
				if err := op(i); err != nil {
					t.Errorf("%s: %v", name, err)
					return
				}
			}
		})
	}
	wg.Wait()
}

// A link created while its creator is demoted is either refused or revoked, never left open.
func TestIntegrationInvitationCreateRacesDemotion(t *testing.T) {
	w := newInviteWorld(t, "auth_inv_demotion_race")
	tx, err := w.admin.Begin(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(w.ctx) }()
	// A demotion in progress: it holds the tenant row and has not committed.
	if _, err := tx.Exec(w.ctx, `SELECT 1 FROM tenants WHERE id = $1 FOR UPDATE`, w.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(w.ctx, `UPDATE memberships SET role = 'viewer' WHERE tenant_id = $1 AND user_id = $2`, w.tenant, w.maintainer.UserID); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := w.svc.CreateInvitation(w.ctx, w.maintainer, auth.RoleMaintainer, "")
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("created without waiting for the demotion: %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := tx.Commit(w.ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil {
		t.Fatal("a demoted person created a maintainer link")
	}
}
