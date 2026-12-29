package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/projects"
)

// roleError is a request refused by the operation table because no role of the actor holds the
// permission the operation needs; required is the lowest role that does.
type roleError struct{ required authz.Role }

func (e *roleError) Error() string { return fmt.Sprintf("forbidden: needs role %s", e.required) }

// errPasswordChangeRequired is a request refused because the user has to change the password first.
var errPasswordChangeRequired = errors.New("password change required")

// verifiedEmailOperations are refused to a person with an unverified address while the platform admin
// requires a verified one. The platform admin's own operations are not among them.
var verifiedEmailOperations = map[string]bool{"CreateMonitor": true, "CreateChannel": true, "CreateTelegramGroupCode": true, "CreateInvitation": true}

// authorize is the strict-handler middleware that applies the operation table of internal/authz
// to every operation by its operation id: unknown operations are refused, public ones pass, and
// every other one needs a session whose permissions cover the operation: through the
// organization role or, for a project-scope permission, in at least one project. Operations that
// name a project are checked again for that project by the service. It runs after the request
// validator, so the session (and the CSRF token) were already checked.
func (s *server) authorize(f gen.StrictHandlerFunc, operationID string) gen.StrictHandlerFunc {
	needRole, known := authz.MinRole(operationID)
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		if !known {
			s.log.ErrorContext(ctx, "operation missing from the authorization table; refused", "operation", operationID)
			return nil, &roleError{required: authz.Owner}
		}
		if needRole == authz.Public {
			return f(ctx, w, r, req)
		}
		p, err := s.resolve(r)
		if err != nil {
			return nil, err
		}
		if p.MustChangePassword && !authz.AllowedWhileMustChangePassword(operationID) {
			return nil, errPasswordChangeRequired
		}
		actor := authz.Actor{UserID: p.UserID, Role: authz.Role(p.Role)}
		if perm, _ := authz.PermissionOf(operationID); perm == authz.PlatformAdmin {
			// The flag is read again here, not trusted from the path-prefix middleware.
			if actor.PlatformAdmin, err = s.auth.IsPlatformAdmin(ctx, p.UserID); err != nil {
				return nil, err
			}
		}
		allowed := authz.Can(actor, operationID)
		if !allowed && authz.LevelOfOperation(operationID) == authz.LevelProject {
			// Only now the direct project roles are needed (one query, cached for the request).
			full, err := s.accessFor(r)
			if err != nil {
				return nil, err
			}
			allowed = authz.Can(full, operationID)
		}
		if !allowed {
			s.log.WarnContext(ctx, "operation refused by role", "operation", operationID, "role", p.Role, "required", string(needRole))
			return nil, &roleError{required: needRole}
		}
		if verifiedEmailOperations[operationID] {
			if err := s.auth.RequireVerifiedEmail(ctx, p.UserID); err != nil {
				return nil, err
			}
		}
		return f(ctx, w, r, req)
	}
}

func (s *server) memberActor(ctx context.Context) (auth.Actor, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return auth.Actor{}, err
	}
	return auth.Actor{TenantID: p.TenantID, UserID: p.UserID, IP: httpx.ClientIP(httpRequest(ctx), s.cfg.TrustedProxyHops)}, nil
}

func (s *server) ListMembers(ctx context.Context, req gen.ListMembersRequestObject) (gen.ListMembersResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	page, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	var list []auth.Member
	var next string
	if authz.Has(authz.Role(p.Role), "organization.members.read") {
		list, next, err = s.auth.ListMembers(ctx, p.TenantID, page)
	} else {
		// Only through projects: the directory is limited to the people they share a project with.
		var scope authz.Scope
		if scope, err = s.scope(ctx); err == nil {
			list, next, err = s.auth.ListMembersInProjects(ctx, p.TenantID, scope.IDs, page)
		}
	}
	if err != nil {
		return nil, err
	}
	// Logins are email addresses: owners and maintainers only.
	showLogins := authz.Role(p.Role).AtLeast(authz.Maintainer)
	out := gen.ListMembers200JSONResponse{Items: make([]gen.Member, len(list)), NextCursor: nextCursor(next)}
	for i, m := range list {
		out.Items[i] = toMember(m, showLogins)
	}
	return out, nil
}

func (s *server) UpdateMember(ctx context.Context, req gen.UpdateMemberRequestObject) (gen.UpdateMemberResponseObject, error) {
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.auth.ChangeRole(ctx, a, req.UserId, roleString(req.Body.Role))
	if err != nil {
		return nil, err
	}
	return gen.UpdateMember200JSONResponse(toMember(m, true)), nil
}

func (s *server) SetMemberIncidentAccess(ctx context.Context, req gen.SetMemberIncidentAccessRequestObject) (gen.SetMemberIncidentAccessResponseObject, error) {
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	access := ""
	if req.Body.IncidentAccess != nil {
		access = string(*req.Body.IncidentAccess)
	}
	m, err := s.auth.SetIncidentAccess(ctx, a, req.UserId, access)
	if err != nil {
		return nil, err
	}
	return gen.SetMemberIncidentAccess200JSONResponse(toMember(m, true)), nil
}

func (s *server) SetMemberSecurityAccess(ctx context.Context, req gen.SetMemberSecurityAccessRequestObject) (gen.SetMemberSecurityAccessResponseObject, error) {
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	access := ""
	if req.Body.SecurityAccess != nil {
		access = string(*req.Body.SecurityAccess)
	}
	m, err := s.auth.SetSecurityAccess(ctx, a, req.UserId, access)
	if err != nil {
		return nil, err
	}
	return gen.SetMemberSecurityAccess200JSONResponse(toMember(m, true)), nil
}

func (s *server) RemoveMember(ctx context.Context, req gen.RemoveMemberRequestObject) (gen.RemoveMemberResponseObject, error) {
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.auth.RemoveMember(ctx, a, req.UserId); err != nil {
		return nil, err
	}
	return gen.RemoveMember204Response{}, nil
}

func (s *server) LeaveOrganization(ctx context.Context, _ gen.LeaveOrganizationRequestObject) (gen.LeaveOrganizationResponseObject, error) {
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.auth.Leave(ctx, a); err != nil {
		return nil, err
	}
	cleared := s.sessionCookie("", time.Time{}).String()
	return gen.LeaveOrganization204Response{Headers: gen.LeaveOrganization204ResponseHeaders{SetCookie: &cleared}}, nil
}

func (s *server) DeleteOrganization(ctx context.Context, _ gen.DeleteOrganizationRequestObject) (gen.DeleteOrganizationResponseObject, error) {
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.auth.DeleteOrganization(ctx, a); err != nil {
		return nil, err
	}
	cleared := s.sessionCookie("", time.Time{}).String()
	return gen.DeleteOrganization204Response{Headers: gen.DeleteOrganization204ResponseHeaders{SetCookie: &cleared}}, nil
}

func (s *server) ListInvitations(ctx context.Context, req gen.ListInvitationsRequestObject) (gen.ListInvitationsResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	a, err := s.access(ctx)
	if err != nil {
		return nil, err
	}
	// Organization owners and maintainers see everything; a project owner or maintainer only the
	// invitations into their projects.
	scope := authz.Scope{All: a.Holds("organization.members.manage")}
	if !scope.All {
		scope = a.ScopeFor("project.members.manage")
	}
	if req.Params.ProjectId != nil && !a.Sees(*req.Params.ProjectId) {
		return nil, projects.ErrNotFound
	}
	list, err := s.auth.ListInvitationsIn(ctx, p.TenantID, scope, req.Params.ProjectId)
	if err != nil {
		return nil, err
	}
	showLogins := authz.Role(p.Role).AtLeast(authz.Maintainer)
	out := gen.ListInvitations200JSONResponse{Items: make([]gen.Invitation, len(list))}
	for i, inv := range list {
		out.Items[i] = toInvitation(inv, showLogins)
	}
	return out, nil
}

// CreateInvitation answers the invitation link once. The token is in the URL fragment, which
// browsers never send to a server, so opening the link does not put it in any access log.
func (s *server) CreateInvitation(ctx context.Context, req gen.CreateInvitationRequestObject) (gen.CreateInvitationResponseObject, error) {
	if err := organizationInvitationRole(req.Body.ProjectId, req.Body.Role); err != nil {
		return nil, err
	}
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	var label string
	if req.Body.Label != nil {
		label = *req.Body.Label
	}
	var email string
	if req.Body.Email != nil {
		email = *req.Body.Email
	}
	inv, token, emailed, err := s.auth.CreateInvitationFor(ctx, a, auth.InvitationInput{Role: string(req.Body.Role), ProjectID: req.Body.ProjectId, Label: label, Email: email, SendEmail: req.Body.SendEmail, BindToEmail: req.Body.BindToEmail != nil && *req.Body.BindToEmail, Expiry: expiryOf(req.Body.ExpiresIn)})
	if err != nil {
		return nil, err
	}
	return gen.CreateInvitation201JSONResponse{Invitation: toInvitation(inv, true), InviteUrl: s.cfg.PublicURL + "/invite#" + token, EmailQueued: emailed}, nil
}

// expiryOf is the chosen expiry ("" when none, which means the default).
func expiryOf(e *gen.InvitationExpiry) string {
	if e == nil {
		return ""
	}
	return string(*e)
}

// organizationInvitationRole refuses owner for an invitation into the organization (the shared role
// enum also holds it for project invitations): an owner is made by changing a member's role.
func organizationInvitationRole(project *uuid.UUID, role gen.InvitationRole) error {
	if project == nil && role == gen.InvitationRole(authz.Owner) {
		return &badRequestError{detail: "role: owner is granted by changing a member's role, not by a link"}
	}
	return nil
}

func (s *server) RevokeInvitation(ctx context.Context, req gen.RevokeInvitationRequestObject) (gen.RevokeInvitationResponseObject, error) {
	a, err := s.memberActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.auth.RevokeInvitation(ctx, a, req.InvitationId); err != nil {
		return nil, err
	}
	return gen.RevokeInvitation204Response{}, nil
}

func (s *server) LookupInvitation(ctx context.Context, req gen.LookupInvitationRequestObject) (gen.LookupInvitationResponseObject, error) {
	r := httpRequest(ctx)
	pv, err := s.auth.LookupInvitation(ctx, req.Body.Token, s.limiterIP(ctx, r))
	if err != nil {
		return nil, err
	}
	return gen.LookupInvitation200JSONResponse{OrganizationName: pv.OrganizationName, ProjectName: pv.ProjectName, Role: gen.InvitationRole(pv.Role), ExpiresAt: pv.ExpiresAt, EmailBound: pv.EmailBound}, nil
}

func (s *server) AcceptInvitation(ctx context.Context, req gen.AcceptInvitationRequestObject) (gen.AcceptInvitationResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	r := httpRequest(ctx)
	res, err := s.auth.AcceptInvitation(ctx, p, req.Body.Token, s.limiterIP(ctx, r), r.UserAgent())
	if err != nil {
		return nil, err
	}
	logging.SetTenantID(ctx, res.Tenant.ID.String())
	cookie := s.sessionCookie(res.Token, res.ExpiresAt).String()
	return gen.AcceptInvitation200JSONResponse{
		Body:    s.toSessionInfo(ctx, res.SessionInfo),
		Headers: gen.AcceptInvitation200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (s *server) ListOrganizations(ctx context.Context, _ gen.ListOrganizationsRequestObject) (gen.ListOrganizationsResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.auth.Organizations(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	out := gen.ListOrganizations200JSONResponse{Items: make([]gen.Organization, len(list))}
	for i, o := range list {
		out.Items[i] = gen.Organization{Id: o.Tenant.ID, Slug: o.Tenant.Slug, Name: o.Tenant.Name, Role: optRole(o.Role),
			Status: gen.OrganizationStatus(o.Tenant.Status), Current: o.Tenant.ID == p.TenantID}
	}
	return out, nil
}

func (s *server) SwitchOrganization(ctx context.Context, req gen.SwitchOrganizationRequestObject) (gen.SwitchOrganizationResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	r := httpRequest(ctx)
	res, err := s.auth.SwitchOrganization(ctx, p, req.Body.OrganizationId, httpx.ClientIP(r, s.cfg.TrustedProxyHops), r.UserAgent())
	if err != nil {
		return nil, err
	}
	logging.SetTenantID(ctx, res.Tenant.ID.String())
	cookie := s.sessionCookie(res.Token, res.ExpiresAt).String()
	return gen.SwitchOrganization200JSONResponse{
		Body:    s.toSessionInfo(ctx, res.SessionInfo),
		Headers: gen.SwitchOrganization200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

// optRole maps an organization role that may be empty (none) to the nullable API value.
func optRole(r string) *gen.MembershipRole {
	if r == "" {
		return nil
	}
	v := gen.MembershipRole(r)
	return &v
}

// roleString maps a nullable API role to the empty string for none.
func roleString(r *gen.MembershipRole) string {
	if r == nil {
		return ""
	}
	return string(*r)
}

// toMember maps a member; showLogin is false for callers below maintainer.
func toMember(m auth.Member, showLogin bool) gen.Member {
	return gen.Member{UserId: m.UserID, Login: loginFor(m.Login, showLogin), DisplayName: m.DisplayName, Role: optRole(m.Role),
		JoinedAt: m.JoinedAt, IsPlatformAdmin: m.IsPlatformAdmin, IsSystemAdmin: m.IsSystemAdmin, IncidentAccess: optIncidentAccess(m.IncidentAccess), SecurityAccess: optIncidentAccess(m.SecurityAccess)}
}

func optIncidentAccess(v string) *gen.MemberIncidentAccess {
	if v == "" {
		return nil
	}
	a := gen.MemberIncidentAccess(v)
	return &a
}

// toInvitation maps an invitation; showLogins is false for callers below organization maintainer,
// who get an empty creator and no acceptor (the logins of organization-level people).
func toInvitation(i auth.Invitation, showLogins bool) gen.Invitation {
	if !showLogins {
		i.CreatedBy, i.AcceptedBy = "", nil
	}
	return gen.Invitation{Id: i.ID, Role: gen.InvitationRole(i.Role), ProjectId: i.ProjectID, ProjectName: i.ProjectName, Label: i.Label, Status: gen.InvitationStatus(i.Status),
		CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt, CreatedBy: i.CreatedBy, AcceptedBy: i.AcceptedBy,
		AcceptedAt: i.AcceptedAt, RevokedAt: i.RevokedAt, EmailBound: i.EmailBound}
}

// loginFor is the login of a member as a caller may see it: nil unless showLogin.
func loginFor(login string, showLogin bool) *string {
	if !showLogin {
		return nil
	}
	return &login
}
