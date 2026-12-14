package auth_test

import (
	"errors"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// With the member limit reached, an invitation for the address of an active member is still
// created, since using it takes no new place; every other invitation is refused as before.
func TestIntegrationInvitationForMemberIgnoresFullLimit(t *testing.T) {
	w := newInviteWorld(t, "auth_inv_member_limit")
	// Six members on a plan of three: the limit is reached.
	pgtest.MustExec(t, w.admin, pgtest.CappedPlanSQL, `UPDATE tenants SET plan_key = 'capped' WHERE id = '`+w.tenant.String()+`'`)
	exec(t, w.admin, `UPDATE users SET status = 'disabled' WHERE email = 'viewer@example.com'`)
	stranger := w.register("stranger@example.org")
	project := &w.defaultProject

	for _, c := range []struct {
		name string
		in   auth.InvitationInput
		ok   bool
	}{
		{"project link bound to a member", auth.InvitationInput{Role: auth.RoleViewer, ProjectID: project, Email: "Member@example.com", BindToEmail: true}, true},
		{"project link naming a member", auth.InvitationInput{Role: auth.RoleViewer, ProjectID: project, Email: "member@example.com", SendEmail: ptr(false)}, true},
		{"organization link for a projects-only member", auth.InvitationInput{Role: auth.RoleViewer, Email: "projviewer@example.com", BindToEmail: true}, true},
		{"no address", auth.InvitationInput{Role: auth.RoleViewer, ProjectID: project}, false},
		{"an account that is not a member", auth.InvitationInput{Role: auth.RoleViewer, ProjectID: project, Email: stranger.User.Login, BindToEmail: true}, false},
		{"a disabled member", auth.InvitationInput{Role: auth.RoleViewer, ProjectID: project, Email: "viewer@example.com", BindToEmail: true}, false},
	} {
		_, _, _, err := w.svc.CreateInvitationFor(w.ctx, w.owner, c.in)
		var limit *plans.LimitError
		if c.ok && err != nil || !c.ok && !errors.As(err, &limit) {
			t.Fatalf("%s: %v", c.name, err)
		}
	}

	// The member uses the link: a project role, no new membership.
	_, token, _, err := w.svc.CreateInvitationFor(w.ctx, w.owner, auth.InvitationInput{Role: auth.RoleMaintainer, ProjectID: project, Email: "member@example.com", BindToEmail: true})
	if err != nil {
		t.Fatal(err)
	}
	members := w.count("memberships WHERE tenant_id = '" + w.tenant.String() + "'")
	if _, err := w.svc.Register(w.ctx, auth.RegisterInput{Email: "member@example.com", Password: "a perfectly fine password", IP: testIP, InviteToken: token}); err != nil {
		t.Fatalf("member joins the project: %v", err)
	}
	if n := w.count("memberships WHERE tenant_id = '" + w.tenant.String() + "'"); n != members {
		t.Fatalf("memberships %d, want %d", n, members)
	}
	if n := w.count("project_members WHERE user_id = '" + w.member.UserID.String() + "'"); n != 1 {
		t.Fatalf("project roles %d", n)
	}
}
