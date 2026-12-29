package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/audit"
	"github.com/proreta-io/proreta/backend/internal/auth/authdb"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/mail"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/projects"
	"github.com/proreta-io/proreta/backend/internal/tenants"
)

// InvitationTTL is how long an invitation link works when the creator does not choose.
const InvitationTTL = 7 * 24 * time.Hour

// invitationExpiries are the lifetimes a creator may choose (InvitationInput.Expiry), with the
// words the invitation mail uses. Nothing longer: the database allows 30 days at most.
var invitationExpiries = map[string]struct {
	ttl  time.Duration
	text string
}{
	"1h":  {time.Hour, "1 hour"},
	"1d":  {24 * time.Hour, "1 day"},
	"7d":  {InvitationTTL, "7 days"},
	"30d": {30 * 24 * time.Hour, "30 days"},
}

const maxInvitationLabel = 80

// Invitation states as the API reports them.
const (
	InvitationOpen     = "open"
	InvitationAccepted = "accepted"
	InvitationRevoked  = "revoked"
	InvitationExpired  = "expired"
)

var (
	// ErrInvitationInvalid is the one answer for an unknown, expired, used or revoked token
	// (and for an organization that is suspended or deleted), so a token reveals nothing.
	ErrInvitationInvalid = errors.New("auth: invitation invalid")
	// ErrInvitationNotFound means no invitation with that id in the organization.
	ErrInvitationNotFound = errors.New("auth: invitation not found")
	// ErrInvitationAccepted means the invitation was already used; remove the member instead.
	ErrInvitationAccepted = errors.New("auth: invitation already accepted")
	// ErrAlreadyMember means the user already belongs to the inviting organization, or is the
	// platform admin, who must stay a member of the default tenant only.
	ErrAlreadyMember = errors.New("auth: already a member")
	// ErrInvitationEmailMismatch means the invitation is bound to an address and the address
	// offered (typed, provider-verified or the account's own) is another one. The error does not
	// say which address was expected.
	ErrInvitationEmailMismatch = errors.New("auth: invitation is bound to another email address")
)

// Invitation is an invitation as maintainers see it; the token is never part of it. For a
// project invitation Role is the role in the project, otherwise the organization role.
type Invitation struct {
	ID          uuid.UUID
	Role        string
	ProjectID   *uuid.UUID
	ProjectName *string
	Label       string
	Status      string
	CreatedAt   time.Time
	ExpiresAt   time.Time
	// EmailBound is true when only one address can use the link. The address is never kept, only its hash.
	EmailBound bool
	CreatedBy  string
	AcceptedBy *string
	AcceptedAt *time.Time
	RevokedAt  *time.Time
}

// InvitationPreview is what the link page shows before accepting.
type InvitationPreview struct {
	OrganizationName string
	// Role is the role in the project for a project invitation, otherwise the organization role.
	Role        string
	ProjectName *string
	ExpiresAt   time.Time
	EmailBound  bool
}

// invitationState is invitationStatus for a listed invitation: one into a project that was deleted
// since cannot be accepted any more and reads as revoked.
func invitationState(now, expires time.Time, accepted, revoked *time.Time, projectDeleted bool) string {
	st := invitationStatus(now, expires, accepted, revoked)
	if st == InvitationOpen && projectDeleted {
		return InvitationRevoked
	}
	return st
}

func invitationStatus(now, expires time.Time, accepted, revoked *time.Time) string {
	switch {
	case accepted != nil:
		return InvitationAccepted
	case revoked != nil:
		return InvitationRevoked
	case !now.Before(expires):
		return InvitationExpired
	}
	return InvitationOpen
}

// InvitationInput is a new invitation.
type InvitationInput struct {
	Role  string
	Label string
	// ProjectID makes it a project invitation: Role is then the role in that project and the
	// person gets no organization role.
	ProjectID *uuid.UUID
	// Email, when set, is the address the link is sent to (see SendEmail) and the address it is
	// bound to (see BindToEmail). It is never stored. Sending needs a tested mail server (a
	// validation error on email otherwise).
	Email string
	// SendEmail says whether to send it. Nil means "yes when Email is set", as before the
	// option existed, except that nothing is sent when BindToEmail is set; false ignores the
	// mailing; true needs an Email.
	SendEmail *bool
	// BindToEmail makes the link usable only by the owner of Email (a validation error on
	// bindToEmail without an Email). Independent of sending it.
	BindToEmail bool
	// Expiry is one of "1h", "1d", "7d" and "30d"; empty means "7d".
	Expiry string
}

// invitationPlan is a validated InvitationInput.
type invitationPlan struct {
	label string
	// to is the normalised address to mail the link to, "" when nothing is sent.
	to string
	// addr is the valid normalised address typed for the invitation, "" when none.
	addr string
	// emailHash is the hash of the address the link is bound to, nil when it is not bound.
	emailHash []byte
	ttl       time.Duration
	// ttlText is the lifetime in words, for the mail.
	ttlText string
}

// hashEmail is the stored form of an address an invitation is bound to: the SHA-256 of the
// normalised address (normalizeEmail), so no address is kept.
func hashEmail(normalised string) []byte {
	sum := sha256.Sum256([]byte(normalised))
	return sum[:]
}

// checkInvitationEmail is nil for an invitation that is not bound (bound is nil) and for an
// address that matches the bound one, otherwise ErrInvitationEmailMismatch.
func checkInvitationEmail(bound []byte, addr string) error {
	if bound == nil {
		return nil
	}
	norm, msg := normalizeEmail(addr)
	if msg != "" || subtle.ConstantTimeCompare(bound, hashEmail(norm)) != 1 {
		return ErrInvitationEmailMismatch
	}
	return nil
}

// Limits on invitation emails, per organization and per api replica: a maintainer must not be able
// to turn Proreta into a mailer for strangers. Open invitations are also capped by max_members.
const (
	invitationMailsPerHour      = 30
	invitationMailsPerRecipient = 3
)

// invitationMailDisabledMessage is the validation failure of an invitation email on an
// installation without email.
const invitationMailDisabledMessage = "this installation does not send email"

// CreateInvitation creates an invitation (maintainer or owner, role maintainer, member or viewer; owner only for the platform admin) and
// returns it with its token, which is shown once and never stored (only its SHA-256). Open
// invitations count toward max_members, checked under the tenant row lock. No email is sent.
func (s *Service) CreateInvitation(ctx context.Context, a Actor, role, label string) (Invitation, string, error) {
	inv, token, _, err := s.CreateInvitationFor(ctx, a, InvitationInput{Role: role, Label: label})
	return inv, token, err
}

// CreateInvitationFor is CreateInvitation with an optional address to send the link to. The
// email is queued in the transaction that creates the invitation, so it exists exactly when the
// invitation does; emailed reports whether one was queued. The answer still carries the token,
// so the maintainer can hand the link over as before. When the label is empty and the address is
// short enough, the address becomes the label, so the invitations list says who was invited.
func (s *Service) CreateInvitationFor(ctx context.Context, a Actor, in InvitationInput) (inv Invitation, token string, emailed bool, err error) {
	p, err := s.validateInvitation(ctx, in)
	if err != nil {
		return Invitation{}, "", false, err
	}
	to := p.to
	if to != "" && p.label == "" && utf8.RuneCountInString(to) <= maxInvitationLabel {
		p.label = to
	}
	if token, err = newToken(); err != nil {
		return Invitation{}, "", false, err
	}
	if to != "" {
		if err := s.reserveInvitationMail(ctx, a.TenantID, to); err != nil {
			return Invitation{}, "", false, err
		}
	}
	now := s.clock.Now()
	inv = Invitation{ID: uuidv7.New(), Role: in.Role, ProjectID: in.ProjectID, Label: p.label, Status: InvitationOpen, CreatedAt: now, ExpiresAt: now.Add(p.ttl), EmailBound: p.emailHash != nil}
	err = db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		return s.insertInvitation(ctx, tx, a, in, &inv, token, p)
	})
	if err != nil {
		if to != "" {
			s.refundInvitationMail(a.TenantID, to)
		}
		var limit *plans.LimitError
		if errors.As(err, &limit) || errors.Is(err, authz.ErrForbidden) ||
			errors.Is(err, authz.ErrProjectForbidden) || errors.Is(err, projects.ErrNotFound) || errors.Is(err, ErrUnauthenticated) {
			return Invitation{}, "", false, err
		}
		return Invitation{}, "", false, fmt.Errorf("auth: create invitation: %w", err)
	}
	return inv, token, to != "", nil
}

// validateInvitation checks the input and returns it as an invitationPlan. All field problems are
// reported together, in the order label, expiresIn, email, bindToEmail, role.
func (s *Service) validateInvitation(ctx context.Context, in InvitationInput) (invitationPlan, error) {
	p := invitationPlan{label: strings.TrimSpace(in.Label)}
	label := p.label
	var verr validation.Error
	if utf8.RuneCountInString(label) > maxInvitationLabel {
		verr.Add("label", fmt.Sprintf("must be at most %d characters", maxInvitationLabel))
	}
	expiry := in.Expiry
	if expiry == "" {
		expiry = "7d"
	}
	if c, ok := invitationExpiries[expiry]; ok {
		p.ttl, p.ttlText = c.ttl, c.text
	} else {
		verr.Add("expiresIn", `must be "1h", "1d", "7d" or "30d"`)
	}
	haveEmail := strings.TrimSpace(in.Email) != ""
	// Binding without an explicit sendEmail sends nothing, so an installation without mail can bind.
	sendMail := haveEmail && !in.BindToEmail
	if in.SendEmail != nil {
		sendMail = *in.SendEmail
	}
	addr, addrMsg := "", ""
	if haveEmail {
		addr, addrMsg = normalizeEmail(in.Email)
		if addrMsg == "" {
			p.addr = addr
		}
	}
	if sendMail {
		if !s.mail.Features(ctx).Enabled {
			verr.Add("email", invitationMailDisabledMessage)
		} else if !haveEmail {
			verr.Add("email", "is required to send the invitation by email")
		} else if addrMsg != "" {
			verr.Add("email", addrMsg)
		} else {
			p.to = addr
		}
	}
	if in.BindToEmail {
		switch {
		case !haveEmail:
			verr.Add("bindToEmail", "needs an email: the address the link is for")
		case addrMsg != "":
			if !sendMail {
				verr.Add("email", addrMsg)
			}
		default:
			p.emailHash = hashEmail(addr)
		}
	}
	if in.ProjectID != nil && !authz.Valid(authz.Role(in.Role)) {
		verr.Add("role", `must be "owner", "maintainer", "member" or "viewer"`)
	}
	if err := verr.Err(); err != nil {
		return invitationPlan{}, err
	}
	p.label = label
	return p, nil
}

// insertInvitation runs inside the tenant transaction: permissions, then the member quota, then the
// row, the optional mail and the audit entry. It fills inv.CreatedBy and inv.ProjectName.
func (s *Service) insertInvitation(ctx context.Context, tx pgx.Tx, a Actor, in InvitationInput, inv *Invitation, token string, p invitationPlan) error {
	// Before the roles are read: a demotion at the same time either revokes this link or refuses it.
	if err := plans.Lock(ctx, tx, a.TenantID); err != nil {
		return err
	}
	q := authdb.New(tx)
	projectName, err := checkInvitePermission(ctx, tx, q, a, in, inv)
	if err != nil {
		return err
	}
	// Permissions first: a refused request must not report a full quota. A link for an address
	// of a member takes no new place when used; a stranger using it is still checked at the join.
	member := false
	if p.addr != "" {
		if member, err = q.IsActiveMemberEmail(ctx, authdb.IsActiveMemberEmailParams{TenantID: a.TenantID, Email: p.addr}); err != nil {
			return fmt.Errorf("check invited member: %w", err)
		}
	}
	if !member {
		if err := plans.CheckCreate(ctx, tx, a.TenantID, plans.ResourceMember); err != nil {
			return err
		}
	}
	u, err := q.GetUserByID(ctx, a.UserID)
	if err != nil {
		return fmt.Errorf("get creator: %w", err)
	}
	inv.CreatedBy = u.Email
	if err := q.InsertInvitation(ctx, authdb.InsertInvitationParams{
		ID: inv.ID, TenantID: a.TenantID, Role: inv.Role, Label: inv.Label, TokenHash: hashToken(token),
		CreatedBy: a.UserID, CreatedAt: inv.CreatedAt, ExpiresAt: inv.ExpiresAt, ProjectID: in.ProjectID, EmailHash: p.emailHash,
	}); err != nil {
		return fmt.Errorf("insert invitation: %w", err)
	}
	if p.to != "" {
		if err := s.queueInvitationMail(ctx, tx, a, in, *inv, token, p, projectName, u.DisplayName); err != nil {
			return err
		}
	}
	return audit.Record(ctx, tx, audit.Entry{
		TenantID: a.TenantID, ActorUserID: &a.UserID, Action: a.action(ActionMemberInvited),
		EntityType: "invitation", EntityID: inv.ID.String(), IP: a.IP, Metadata: invitationAuditMeta(a, in, *inv, p.to != ""),
	})
}

// checkInvitePermission refuses an actor who may not invite this role (into this project) and
// returns the project's name for a project invitation, also stored in inv.ProjectName.
func checkInvitePermission(ctx context.Context, tx pgx.Tx, q *authdb.Queries, a Actor, in InvitationInput, inv *Invitation) (projectName string, err error) {
	role := authz.Owner
	if !a.platform {
		r, err := q.GetMembershipRole(ctx, authdb.GetMembershipRoleParams{TenantID: a.TenantID, UserID: a.UserID})
		if err != nil {
			return "", ErrUnauthenticated
		}
		role = authz.Role(r)
	}
	who := authz.Actor{UserID: a.UserID, Role: role}
	if in.ProjectID == nil {
		if (!a.platform || authz.Role(inv.Role) != authz.Owner) && !authz.CanInvite(who, authz.Role(inv.Role)) {
			return "", authz.ErrForbidden
		}
		return "", nil
	}
	if !a.platform {
		if who.Projects, err = projects.AccessIn(ctx, tx, a.TenantID, a.UserID); err != nil {
			return "", err
		}
	}
	if projectName, err = projects.CheckInvite(ctx, tx, a.TenantID, *in.ProjectID, who, authz.Role(inv.Role)); err != nil {
		return "", err
	}
	inv.ProjectName = &projectName
	return projectName, nil
}

// queueInvitationMail queues the link mail in the invitation's transaction.
func (s *Service) queueInvitationMail(ctx context.Context, tx pgx.Tx, a Actor, in InvitationInput, inv Invitation, token string, p invitationPlan, projectName, inviter string) error {
	t, err := tenants.Get(ctx, tx, a.TenantID)
	if err != nil {
		return err
	}
	// Only this organization's name and the inviter's display name go into the message:
	// the inviter's login is an address and is not shared with the invitee.
	params := map[string]string{"token": token, "org": t.Name, "role": inv.Role, "inviter": inviter, "expires": p.ttlText}
	if in.ProjectID != nil {
		params["project"] = projectName
	}
	return s.mail.Enqueue(ctx, tx, mail.Request{Kind: mail.KindInvitation, To: p.to, ExpiresAt: inv.ExpiresAt, Params: params})
}

// invitationAuditMeta is the metadata of the audit entry: the platform admin's entry always says
// whether it was emailed and has no expiry, a customer's says so only when it was.
func invitationAuditMeta(a Actor, in InvitationInput, inv Invitation, emailed bool) map[string]any {
	if a.platform {
		meta := map[string]any{"role": inv.Role, "emailed": emailed}
		if in.ProjectID != nil {
			meta["projectId"] = in.ProjectID.String()
		}
		if inv.EmailBound {
			meta["emailBound"] = true
		}
		return meta
	}
	meta := map[string]any{"role": inv.Role, "expiresAt": inv.ExpiresAt.UTC().Format(time.RFC3339)}
	if in.ProjectID != nil {
		meta["projectId"] = in.ProjectID.String()
	}
	if emailed {
		meta["emailed"] = true
	}
	if inv.EmailBound {
		meta["emailBound"] = true
	}
	return meta
}

func invitationMailKeys(tenantID uuid.UUID, to string) (tenantKey, recipientKey string) {
	return "tenant:" + tenantID.String(), "tenant:" + tenantID.String() + ":" + to
}

// reserveInvitationMail counts one invitation email against the organization's hourly budget and
// the recipient's daily one; it returns *RateLimitedError when either is spent.
func (s *Service) reserveInvitationMail(ctx context.Context, tenantID uuid.UUID, to string) error {
	tenantKey, recipientKey := invitationMailKeys(tenantID, to)
	if ok, wait := s.inviteMailLimit.Reserve(tenantKey); !ok {
		s.log.WarnContext(ctx, "invitation emails rate limited", "tenant_id", tenantID)
		return &RateLimitedError{RetryAfter: wait}
	}
	if ok, wait := s.inviteMailRecipientLimit.Reserve(recipientKey); !ok {
		s.inviteMailLimit.Refund(tenantKey)
		s.log.WarnContext(ctx, "invitation emails to one recipient rate limited", "tenant_id", tenantID)
		return &RateLimitedError{RetryAfter: wait}
	}
	return nil
}

func (s *Service) refundInvitationMail(tenantID uuid.UUID, to string) {
	tenantKey, recipientKey := invitationMailKeys(tenantID, to)
	s.inviteMailLimit.Refund(tenantKey)
	s.inviteMailRecipientLimit.Refund(recipientKey)
}

// ListInvitations returns the newest 200 invitations of the organization.
func (s *Service) ListInvitations(ctx context.Context, tenantID uuid.UUID) ([]Invitation, error) {
	return s.ListInvitationsIn(ctx, tenantID, authz.Scope{All: true}, nil)
}

// ListInvitationsIn returns the newest 200 invitations the scope covers: an organization-level
// invitation belongs to no project and is listed only for Scope.All. only narrows the list to one
// project.
func (s *Service) ListInvitationsIn(ctx context.Context, tenantID uuid.UUID, scope authz.Scope, only *uuid.UUID) ([]Invitation, error) {
	now := s.clock.Now()
	var out []Invitation
	ids := scope.IDs
	if ids == nil {
		ids = []uuid.UUID{}
	}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := authdb.New(tx).ListInvitations(ctx, authdb.ListInvitationsParams{TenantID: tenantID, AllProjects: scope.All, ProjectIds: ids, OnlyProject: only})
		if err != nil {
			return err
		}
		out = make([]Invitation, len(rows))
		for i, r := range rows {
			out[i] = Invitation{ID: r.ID, Role: r.Role, Label: r.Label, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt,
				EmailBound: r.EmailBound, CreatedBy: r.CreatedByLogin, AcceptedBy: r.AcceptedByLogin, AcceptedAt: r.AcceptedAt, RevokedAt: r.RevokedAt,
				ProjectID: r.ProjectID, ProjectName: r.ProjectName,
				Status: invitationState(now, r.ExpiresAt, r.AcceptedAt, r.RevokedAt, r.ProjectDeleted)}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("auth: list invitations: %w", err)
	}
	return out, nil
}

// RevokeInvitation stops an open invitation. Revoked and expired ones are left as they are; an
// accepted one is ErrInvitationAccepted.
func (s *Service) RevokeInvitation(ctx context.Context, a Actor, id uuid.UUID) error {
	_, err := s.revokeInvitation(ctx, a, id)
	return err
}

// revokeInvitation is RevokeInvitation that also reports whether an open invitation was revoked
// (an audit row was written).
func (s *Service) revokeInvitation(ctx context.Context, a Actor, id uuid.UUID) (revoked bool, err error) {
	now := s.clock.Now()
	err = db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		// Before the invitation row, like a role change that revokes it.
		if err := plans.Lock(ctx, tx, a.TenantID); err != nil {
			return err
		}
		q := authdb.New(tx)
		inv, err := q.LockInvitation(ctx, authdb.LockInvitationParams{TenantID: a.TenantID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvitationNotFound
		}
		if err != nil {
			return fmt.Errorf("lock invitation: %w", err)
		}
		if err := s.canRevoke(ctx, tx, a, inv.ProjectID, inv.Role); err != nil {
			return err
		}
		switch invitationStatus(now, inv.ExpiresAt, inv.AcceptedAt, inv.RevokedAt) {
		case InvitationAccepted:
			return ErrInvitationAccepted
		case InvitationRevoked, InvitationExpired:
			return nil
		}
		if _, err := q.RevokeInvitation(ctx, authdb.RevokeInvitationParams{TenantID: a.TenantID, ID: id, Now: &now}); err != nil {
			return fmt.Errorf("revoke invitation: %w", err)
		}
		revoked = true
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: a.TenantID, ActorUserID: &a.UserID, Action: a.action(ActionInvitationRevoked),
			EntityType: "invitation", EntityID: id.String(), IP: a.IP,
			Metadata: invitationMeta(inv.Role, inv.ProjectID),
		})
	})
	if err != nil && !errors.Is(err, authz.ErrForbidden) && !errors.Is(err, ErrInvitationNotFound) && !errors.Is(err, ErrInvitationAccepted) {
		return false, fmt.Errorf("auth: revoke invitation: %w", err)
	}
	return revoked && err == nil, err
}

func invitationMeta(role string, project *uuid.UUID) map[string]any {
	meta := map[string]any{"role": role}
	if project != nil {
		meta["projectId"] = project.String()
	}
	return meta
}

// canRevoke applies the scope of the people lists to one invitation: an organization-level
// invitation is for organization owners and maintainers, a project one for those who manage the
// project's people and hold at least the invited role there. An invitation outside the actor's
// scope is ErrInvitationNotFound, like an unknown id.
func (s *Service) canRevoke(ctx context.Context, tx pgx.Tx, a Actor, project *uuid.UUID, role string) error {
	if a.platform {
		return nil
	}
	who, err := lockActorRoleOnly(ctx, tx, a)
	if err != nil {
		return err
	}
	if project == nil {
		if !who.Role.AtLeast(authz.Maintainer) {
			return ErrInvitationNotFound
		}
		// Nobody revokes a link above their own role: an owner link is the platform admin's.
		if !authz.CanManage(who, authz.Role(role), "") {
			return authz.ErrForbidden
		}
		return nil
	}
	if who.Projects, err = projects.AccessIn(ctx, tx, a.TenantID, a.UserID); err != nil {
		return err
	}
	if !who.CanIn(*project, "project.members.manage") {
		return ErrInvitationNotFound
	}
	if !authz.CanManageIn(who, *project, "", authz.Role(role)) {
		return authz.ErrForbidden
	}
	return nil
}

func lockActorRoleOnly(ctx context.Context, tx pgx.Tx, a Actor) (authz.Actor, error) {
	role, err := authdb.New(tx).GetMembershipRole(ctx, authdb.GetMembershipRoleParams{TenantID: a.TenantID, UserID: a.UserID})
	if errors.Is(err, pgx.ErrNoRows) {
		return authz.Actor{}, ErrUnauthenticated
	}
	if err != nil {
		return authz.Actor{}, fmt.Errorf("get actor role: %w", err)
	}
	return authz.Actor{UserID: a.UserID, Role: authz.Role(role)}, nil
}

// invitationTarget is an open invitation found by its token before the tenant is known.
type invitationTarget struct {
	invitationID uuid.UUID
	tenantID     uuid.UUID
	projectID    *uuid.UUID
	preview      InvitationPreview
}

// lookupInvitation finds an open invitation through auth_invitation_lookup. A malformed or
// unknown token, and every closed invitation, is ErrInvitationInvalid.
func (s *Service) lookupInvitation(ctx context.Context, token string) (invitationTarget, error) {
	if !validTokenFormat(token) {
		return invitationTarget{}, ErrInvitationInvalid
	}
	return s.lookupInvitationHash(ctx, hashToken(token))
}

// lookupInvitationHash is lookupInvitation by the token's SHA-256 (an OAuth flow keeps only the
// hash between start and callback).
func (s *Service) lookupInvitationHash(ctx context.Context, tokenHash []byte) (invitationTarget, error) {
	var t invitationTarget
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT invitation_id, tenant_id, tenant_name, role, expires_at, project_id, project_name, email_bound FROM auth_invitation_lookup($1)`,
			tokenHash).Scan(&t.invitationID, &t.tenantID, &t.preview.OrganizationName, &t.preview.Role, &t.preview.ExpiresAt, &t.projectID, &t.preview.ProjectName, &t.preview.EmailBound)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return invitationTarget{}, ErrInvitationInvalid
	}
	if err != nil {
		return invitationTarget{}, fmt.Errorf("auth: look up invitation: %w", err)
	}
	return t, nil
}

// reserveInvite counts an invitation attempt of the client IP; the caller refunds it on success.
func (s *Service) reserveInvite(ctx context.Context, ip netip.Addr) (string, error) {
	key := limiterIPKey(ip)
	if ok, wait := s.inviteLimit.Reserve(key); !ok {
		s.log.WarnContext(ctx, "invitation attempts rate limited")
		return key, &RateLimitedError{RetryAfter: wait}
	}
	return key, nil
}

// LookupInvitation answers what an invitation link offers. Failures count against the per-IP
// invitation limit.
func (s *Service) LookupInvitation(ctx context.Context, token string, ip netip.Addr) (InvitationPreview, error) {
	key, err := s.reserveInvite(ctx, ip)
	if err != nil {
		return InvitationPreview{}, err
	}
	t, err := s.lookupInvitation(ctx, token)
	if err != nil {
		return InvitationPreview{}, err
	}
	s.inviteLimit.Refund(key)
	return t.preview, nil
}

// CheckInvitation is the start of an OAuth sign-in with an invitation: it checks that the token
// opens an invitation (failures count against the per-IP invitation limit, like LookupInvitation)
// and returns the token's hash, which the flow carries to the callback instead of the token.
func (s *Service) CheckInvitation(ctx context.Context, token string, ip netip.Addr) ([]byte, error) {
	if _, err := s.LookupInvitation(ctx, token, ip); err != nil {
		return nil, err
	}
	return hashToken(token), nil
}

// joinInvited adds userID to the invitation's organization inside tx (a transaction bound to
// that tenant): tenant row lock, the invitation locked and re-checked, the member quota, the
// membership, the invitation marked used and the audit row, all at once. It returns the person's
// organization role afterwards, empty for a person who belongs through projects only.
//
// An organization invitation gives the invited organization role and is refused for a person who
// already has an organization role (ErrAlreadyMember); a person who belongs through projects only gets it. A project invitation gives no organization role: a new
// person joins with none, a person who already belongs keeps what they have, and either gets the
// invited role in the project unless they hold an equal or higher one there.
//
// addr is the address the person proves or claims (typed, provider-verified, or the account's
// own); an invitation bound to another address is ErrInvitationEmailMismatch before anything
// changes.
func (s *Service) joinInvited(ctx context.Context, tx pgx.Tx, tenantID, userID uuid.UUID, tokenHash []byte, addr string, ip netip.Addr) (string, error) {
	if err := plans.Lock(ctx, tx, tenantID); err != nil {
		if errors.Is(err, tenants.ErrNotFound) {
			return "", ErrInvitationInvalid
		}
		return "", err
	}
	// The lookup ran before this transaction: the tenant may have been suspended since.
	if t, err := tenants.Get(ctx, tx, tenantID); errors.Is(err, tenants.ErrNotFound) || (err == nil && t.Status != tenants.StatusActive) {
		return "", ErrInvitationInvalid
	} else if err != nil {
		return "", err
	}
	q := authdb.New(tx)
	inv, err := q.LockInvitationByHash(ctx, authdb.LockInvitationByHashParams{TenantID: tenantID, TokenHash: tokenHash})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrInvitationInvalid
	}
	if err != nil {
		return "", fmt.Errorf("lock invitation: %w", err)
	}
	now := s.clock.Now()
	if invitationStatus(now, inv.ExpiresAt, inv.AcceptedAt, inv.RevokedAt) != InvitationOpen {
		return "", ErrInvitationInvalid
	}
	if err := checkInvitationEmail(inv.EmailHash, addr); err != nil {
		return "", err
	}
	current, err := q.GetMembershipRole(ctx, authdb.GetMembershipRoleParams{TenantID: tenantID, UserID: userID})
	member := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("get membership: %w", err)
	}
	if member && inv.ProjectID == nil {
		// A person who belongs through projects only has no organization role yet: the link gives it.
		if current != "" {
			return "", ErrAlreadyMember
		}
		if n, err := q.UpdateMembershipRole(ctx, authdb.UpdateMembershipRoleParams{TenantID: tenantID, UserID: userID, Role: inv.Role}); err != nil || n != 1 {
			return "", fmt.Errorf("set membership role (%d): %w", n, err)
		}
		current = inv.Role
	}
	// A person who already belongs takes no new place, whatever the plan limit says now.
	if !member {
		if err := plans.CheckJoin(ctx, tx, tenantID, plans.ResourceMember); err != nil {
			return "", err
		}
		orgRole := inv.Role
		if inv.ProjectID != nil {
			orgRole = ""
		}
		if err := q.InsertMembership(ctx, authdb.InsertMembershipParams{TenantID: tenantID, UserID: userID, Role: orgRole}); err != nil {
			return "", fmt.Errorf("insert membership: %w", err)
		}
		current = orgRole
	}
	meta := invitationMeta(inv.Role, inv.ProjectID)
	meta["invitationId"] = inv.ID.String()
	if inv.ProjectID != nil {
		granted, err := projects.Join(ctx, tx, tenantID, *inv.ProjectID, userID, authz.Role(inv.Role))
		if errors.Is(err, projects.ErrNotFound) {
			return "", ErrInvitationInvalid
		}
		if err != nil {
			return "", err
		}
		meta["existingMember"] = member
		meta["granted"] = granted
	}
	if n, err := q.MarkInvitationAccepted(ctx, authdb.MarkInvitationAcceptedParams{TenantID: tenantID, ID: inv.ID, Now: &now, UserID: &userID}); err != nil || n != 1 {
		return "", fmt.Errorf("mark invitation accepted (%d): %w", n, err)
	}
	if err := audit.Record(ctx, tx, audit.Entry{
		TenantID: tenantID, ActorUserID: &userID, Action: ActionMemberJoined,
		EntityType: "user", EntityID: userID.String(), IP: ip, Metadata: meta,
	}); err != nil {
		return "", err
	}
	return current, nil
}

// AcceptInvitation makes the logged-in user a member of the inviting organization and switches
// the session there (a new session replaces p).
func (s *Service) AcceptInvitation(ctx context.Context, p Principal, token string, ip netip.Addr, userAgent string) (LoginResult, error) {
	key, err := s.reserveInvite(ctx, ip)
	if err != nil {
		return LoginResult{}, err
	}
	t, err := s.lookupInvitation(ctx, token)
	if err != nil {
		return LoginResult{}, err
	}
	s.beforeJoin()
	var res LoginResult
	err = db.WithTenantTx(ctx, s.pool, t.tenantID, func(tx pgx.Tx) error {
		q := authdb.New(tx)
		// Locked first: a deletion racing this accept must not end with a membership of the tombstone.
		u, err := q.LockUserForJoin(ctx, p.UserID)
		if err != nil || u.Status != userStatusActive {
			return ErrUnauthenticated
		}
		if u.IsSystemAdmin {
			// BootstrapAdmin refuses to start when the admin belongs to another tenant.
			return ErrAlreadyMember
		}
		role, err := s.joinInvited(ctx, tx, t.tenantID, p.UserID, hashToken(token), u.Email, ip)
		if err != nil {
			return err
		}
		tenant, err := tenants.Get(ctx, tx, t.tenantID)
		if err != nil {
			return err
		}
		sess, err := s.replaceSession(ctx, tx, p, t.tenantID, ip, userAgent)
		if err != nil {
			return err
		}
		res = LoginResult{Token: sess.token, SessionInfo: SessionInfo{
			User: User{ID: u.ID, Login: u.Email, DisplayName: u.DisplayName, MustChangePassword: u.PasswordMustChange, EmailVerified: u.EmailVerifiedAt != nil}, Tenant: tenant, Role: role,
			CSRFToken: sess.csrf, ExpiresAt: sess.expiresAt,
		}}
		return nil
	})
	if err != nil {
		var limit *plans.LimitError
		switch {
		case errors.Is(err, ErrInvitationInvalid), errors.Is(err, ErrInvitationEmailMismatch):
			// Counted against the per-IP limit: a wrong address is a guess at the invited one.
			return LoginResult{}, err
		case errors.Is(err, ErrAlreadyMember), errors.Is(err, ErrUnauthenticated), errors.As(err, &limit):
			// A real invitation: the attempt does not count as guessing.
			s.inviteLimit.Refund(key)
			return LoginResult{}, err
		}
		s.inviteLimit.Refund(key)
		return LoginResult{}, fmt.Errorf("auth: accept invitation: %w", err)
	}
	s.inviteLimit.Refund(key)
	s.log.InfoContext(ctx, "invitation accepted", "user_id", p.UserID, "tenant_id", t.tenantID)
	return res, nil
}
