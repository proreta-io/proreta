package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"

	"github.com/proreta-io/proreta/backend/internal/admin"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/monitors"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/projects"
	"github.com/proreta-io/proreta/backend/internal/queries"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/statuspages/domains"
)

// Problem types (RFC 9457 "type" members).
const (
	problemBadRequest              = "urn:proreta:problem:bad-request"
	problemUnauthenticated         = "urn:proreta:problem:unauthenticated"
	problemInvalidCredentials      = "urn:proreta:problem:invalid-credentials" //nolint:gosec // G101: problem type URN, not a credential
	problemCSRF                    = "urn:proreta:problem:csrf"
	problemInsufficientScope       = "urn:proreta:problem:insufficient-scope"
	problemRateLimited             = "urn:proreta:problem:rate-limited"
	problemNotFound                = "urn:proreta:problem:not-found"
	problemMethodNotAllowed        = "urn:proreta:problem:method-not-allowed"
	problemValidation              = "urn:proreta:problem:validation"
	problemPlanLimitReached        = "urn:proreta:problem:plan-limit-reached"
	problemNotHeartbeat            = "urn:proreta:problem:not-a-heartbeat"
	problemEmailTaken              = "urn:proreta:problem:email-taken"
	problemRegistrationOff         = "urn:proreta:problem:registration-disabled"
	problemChallengeFailed         = "urn:proreta:problem:challenge-failed"
	problemChallengeUnavailable    = "urn:proreta:problem:challenge-unavailable"
	problemChannelFailed           = "urn:proreta:problem:channel-delivery-failed"
	problemUnavailable             = "urn:proreta:problem:unavailable"
	problemForbidden               = "urn:proreta:problem:forbidden"
	problemAccountSuspended        = "urn:proreta:problem:account-suspended"
	problemProtectedOrg            = "urn:proreta:problem:protected-organization"
	problemSystemAdmin             = "urn:proreta:problem:system-admin"
	problemPlatformAdmin           = "urn:proreta:problem:platform-admin"
	problemLastPlatformAdmin       = "urn:proreta:problem:last-platform-admin"
	problemOrgDeleted              = "urn:proreta:problem:organization-deleted"
	problemInvitationInvalid       = "urn:proreta:problem:invitation-invalid"
	problemInvitationAccepted      = "urn:proreta:problem:invitation-accepted"
	problemAlreadyMember           = "urn:proreta:problem:already-member"
	problemInvitationEmailMismatch = "urn:proreta:problem:invitation-email-mismatch"
	problemLastOwner               = "urn:proreta:problem:last-owner"
	problemOrgsChanged             = "urn:proreta:problem:organizations-changed"
	problemSlugTaken               = "urn:proreta:problem:slug-taken"
	problemProjectNotEmpty         = "urn:proreta:problem:project-not-empty"
	problemDefaultProject          = "urn:proreta:problem:default-project"
	problemPasswordLoginOff        = "urn:proreta:problem:password-login-disabled" //nolint:gosec // G101: problem type URN, not a credential
	problemLastLoginMethod         = "urn:proreta:problem:last-login-method"
	problemNoPassword              = "urn:proreta:problem:no-password" //nolint:gosec // G101: problem type URN, not a credential
	problemDomainNotVerified       = "urn:proreta:problem:domain-not-verified"
	problemDomainTaken             = "urn:proreta:problem:domain-taken"
	problemDomainNotAllowed        = "urn:proreta:problem:domain-not-allowed"
	problemPasswordChange          = "urn:proreta:problem:password-change-required" //nolint:gosec // G101: problem type URN, not a credential
	problemEmailNotVerified        = "urn:proreta:problem:email-not-verified"
	problemInternal                = "urn:proreta:problem:internal"
	problemFeatureUnavailable      = "urn:proreta:problem:feature-unavailable"
	problemEmailConflict           = "urn:proreta:problem:email-settings-conflict"
	problemTelegramBotMissing      = "urn:proreta:problem:telegram-bot-missing"
	problemSystemPlan              = "urn:proreta:problem:system-plan"
	problemPlanInUse               = "urn:proreta:problem:plan-in-use"
	problemDomainForbidden         = "urn:proreta:problem:domain-forbidden"
	problemDomainUnavailable       = "urn:proreta:problem:domain-unavailable"
	problemCustomDomainsOff        = "urn:proreta:problem:custom-domains-disabled"
	problemIncidentConflict        = "urn:proreta:problem:incident-conflict"
	problemIncidentAutomatic       = "urn:proreta:problem:incident-automatic"
	problemIncidentResolved        = "urn:proreta:problem:incident-resolved"
	problemInvalidTransition       = "urn:proreta:problem:invalid-transition"
	problemIncidentLimit           = "urn:proreta:problem:incident-limit"
	problemIncidentRestricted      = "urn:proreta:problem:incident-restricted"
	problemPostmortemRule          = "urn:proreta:problem:postmortem-rule"
	problemOnCallInUse             = "urn:proreta:problem:on-call-schedule-in-use"
)

// badRequestError is a request the handler itself rejected (the validator catches most).
type badRequestError struct{ detail string }

func (e *badRequestError) Error() string { return "bad request: " + e.detail }

var (
	errNotFound         = errors.New("not found")
	errMethodNotAllowed = errors.New("method not allowed")
	// errRegistrationDisabled is the kill switch PRORETA_REGISTRATION_ENABLED=false.
	errRegistrationDisabled = errors.New("registration disabled")
	// errOAuthUnavailable means the provider's discovery could not be loaded at the start of a flow.
	errOAuthUnavailable = errors.New("oauth provider unavailable")
)

// writeError is the single place where errors become HTTP responses. Unknown errors are
// logged and returned as a generic 500 without detail.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	p := httpx.Problem{RequestID: logging.RequestID(r.Context()), Instance: r.URL.Path}
	err = securityFailure(err)
	if strings.HasPrefix(r.URL.Path, monitors.HeartbeatPath) {
		// The path of a ping carries its secret token; it is never echoed.
		p.Instance = monitors.HeartbeatPath + "{token}"
	}

	var badReq *badRequestError
	var reqErr *openapi3filter.RequestError
	var rateErr *auth.RateLimitedError
	var valErr *validation.Error
	var limitErr *plans.LimitError
	var sendErr *notify.SendError
	var roleErr *roleError
	var featureErr *featureError
	var hostErr *domains.HostError
	var deletionErr *auth.AccountDeletionError
	switch {
	case errors.As(err, &badReq):
		p.Type, p.Title, p.Status, p.Detail = problemBadRequest, "Bad request", http.StatusBadRequest, badReq.detail
	case errors.As(err, &reqErr):
		p.Type, p.Title, p.Status, p.Detail = problemBadRequest, "Bad request", http.StatusBadRequest, requestErrorDetail(reqErr)
		p.FieldErrors = requestFieldErrors(reqErr)
	case errors.As(err, &valErr):
		p.Type, p.Title, p.Status = problemValidation, "Validation failed", http.StatusUnprocessableEntity
		for _, f := range valErr.Fields {
			p.FieldErrors = append(p.FieldErrors, httpx.FieldError{Field: f.Field, Message: f.Message})
		}
	case errors.Is(err, auth.ErrInsufficientScope):
		p.Type, p.Title, p.Status = problemInsufficientScope, "API token scope too narrow", http.StatusForbidden
		p.Detail = "This API token has the read scope; create a token with the write scope for this operation."
	case errors.Is(err, auth.ErrCSRF):
		p.Type, p.Title, p.Status = problemCSRF, "Missing or invalid CSRF token", http.StatusForbidden
	case errors.Is(err, auth.ErrUnauthenticated):
		p.Type, p.Title, p.Status = problemUnauthenticated, "Not authenticated", http.StatusUnauthorized
	case errors.Is(err, auth.ErrInvalidCredentials):
		p.Type, p.Title, p.Status = problemInvalidCredentials, "Wrong login or password", http.StatusUnauthorized
	case errors.Is(err, auth.ErrAccountSuspended):
		// Only after a correct password (auth.Login), so it reveals nothing to a guess.
		p.Type, p.Title, p.Status = problemAccountSuspended, "Account suspended", http.StatusForbidden
		p.Detail = "This organization was suspended by the platform administrator. Contact them to restore access."
	case errors.Is(err, errPasswordChangeRequired):
		p.Type, p.Title, p.Status = problemPasswordChange, "Password change required", http.StatusForbidden
		p.Detail = "Choose a new password first (POST /api/v1/auth/password); nothing else works until then."
	case errors.Is(err, auth.ErrEmailNotVerified):
		p.Type, p.Title, p.Status = problemEmailNotVerified, "Email address not verified", http.StatusForbidden
		p.Detail = "Verify your email address first: open the link in the verification email, or ask for a new link."
	case errors.As(err, &featureErr):
		p.Type, p.Title, p.Status = problemFeatureUnavailable, "Feature not available", http.StatusForbidden
		p.Detail = fmt.Sprintf("The plan of this organization does not include the %q feature.", featureErr.feature)
	case errors.As(err, &roleErr):
		p.Type, p.Title, p.Status = problemForbidden, "Not allowed", http.StatusForbidden
		p.Detail = fmt.Sprintf("Your role does not allow this: it needs the %s role or higher.", roleErr.required)
	case errors.Is(err, authz.ErrProjectForbidden):
		p.Type, p.Title, p.Status = problemForbidden, "Not allowed", http.StatusForbidden
		p.Detail = "Your role in this project does not allow this change."
	case errors.Is(err, projects.ErrSlugTaken):
		p.Type, p.Title, p.Status = problemSlugTaken, "This slug is already used by another project", http.StatusConflict
	case errors.Is(err, admin.ErrSlugTaken):
		p.Type, p.Title, p.Status = problemSlugTaken, "This slug is already used by another organization", http.StatusConflict
	case errors.Is(err, statuspages.ErrSlugTaken):
		// One answer for every reason (a live page anywhere, or an address another organization freed
		// recently), so it reveals nothing about other organizations' pages.
		p.Type, p.Title, p.Status = problemSlugTaken, "This address is not available", http.StatusConflict
		p.Detail = "Status page addresses are shared by every organization on this Proreta; choose another."
	case errors.Is(err, statuspages.ErrPageDomainLimit):
		p.Type, p.Title, p.Status = problemPlanLimitReached, "Domain limit of the page reached", http.StatusConflict
		p.Detail = fmt.Sprintf("A status page can have at most %d domains.", statuspages.MaxDomainsPerPage)
		p.Limit = string(plans.ResourceStatusPageDomain)
		perPage := statuspages.MaxDomainsPerPage
		p.Max = &perPage
	case errors.Is(err, errCustomDomainsDisabled):
		p.Type, p.Title, p.Status = problemCustomDomainsOff, "Custom domains are not turned on", http.StatusNotFound
		p.Detail = "This installation does not offer status pages on a customer's own domain."
	case errors.As(err, &hostErr):
		p.Type, p.Title, p.Status = problemDomainForbidden, "This host cannot be used", http.StatusUnprocessableEntity
		p.Detail = hostErr.Message()
		p.FieldErrors = []httpx.FieldError{{Field: "host", Message: hostErr.Message()}}
	case errors.Is(err, domains.ErrUnavailable):
		// One answer for every refusal, so it never says who holds a host.
		p.Type, p.Title, p.Status = problemDomainUnavailable, "This host is not available", http.StatusConflict
	case errors.Is(err, projects.ErrNotEmpty):
		p.Type, p.Title, p.Status = problemProjectNotEmpty, "The project is not empty", http.StatusConflict
		p.Detail = "Move or delete its monitors, channels and status pages first."
	case errors.Is(err, oncall.ErrInUse):
		p.Type, p.Title, p.Status = problemOnCallInUse, "The schedule is in use", http.StatusConflict
		p.Detail = "Select another schedule, or none, in its projects first. If it is the main schedule, turn that off first."
	case errors.Is(err, projects.ErrDefault):
		p.Type, p.Title, p.Status = problemDefaultProject, "The Default project cannot be deleted", http.StatusConflict
	case errors.Is(err, authz.ErrForbidden):
		p.Type, p.Title, p.Status = problemForbidden, "Not allowed", http.StatusForbidden
		p.Detail = "Your role does not allow this: maintainers cannot change owners, and nobody can grant a role above their own."
	case errors.Is(err, auth.ErrInvitationInvalid):
		p.Type, p.Title, p.Status = problemInvitationInvalid, "This invitation link is not valid", http.StatusNotFound
		p.Detail = "It may have expired, been used or been revoked. Ask for a new link."
	case errors.Is(err, auth.ErrInvitationAccepted):
		p.Type, p.Title, p.Status = problemInvitationAccepted, "The invitation was already used", http.StatusConflict
		p.Detail = "Remove the member instead."
	case errors.Is(err, auth.ErrInvitationEmailMismatch):
		// Never says which address was expected.
		p.Type, p.Title, p.Status = problemInvitationEmailMismatch, "This invitation is for another email address", http.StatusConflict
		p.Detail = "Use the email address the invitation was sent to, or ask for a new link."
	case errors.Is(err, auth.ErrAlreadyMember):
		p.Type, p.Title, p.Status = problemAlreadyMember, "Already a member", http.StatusConflict
		p.Detail = "You are already a member of this organization, or your account cannot join other organizations."
	case errors.Is(err, auth.ErrLastOwner):
		p.Type, p.Title, p.Status = problemLastOwner, "The organization needs an owner", http.StatusConflict
		p.Detail = "Make another member an owner first."
		var only *admin.OnlyOwnerError
		if errors.As(err, &only) {
			p.Detail = "The user is the only active owner of " + only.Organizations + ". Make another member an owner first."
		}
		if errors.As(err, &deletionErr) {
			p.Detail = "You are the only active owner of " + deletionErr.Organizations + ". Make another member an owner, or remove the other people first. The default organization always needs another owner."
		}
	case errors.Is(err, auth.ErrOrganizationsChanged) && errors.As(err, &deletionErr):
		p.Type, p.Title, p.Status = problemOrgsChanged, "Your organizations changed", http.StatusConflict
		p.Detail = "Deleting the account would also delete " + deletionErr.Organizations + ". Confirm this first."
	case errors.Is(err, auth.ErrSystemAdminMember):
		p.Type, p.Title, p.Status = problemSystemAdmin, "The platform administrator's membership cannot be changed", http.StatusConflict
		p.Detail = "It comes from the deployment's configuration (PRORETA_ADMIN_LOGIN)."
	case errors.Is(err, auth.ErrProtectedOrganization):
		p.Type, p.Title, p.Status = problemProtectedOrg, "This organization cannot be deleted", http.StatusConflict
		p.Detail = "The default organization belongs to the platform."
	case errors.Is(err, errForbidden), errors.Is(err, admin.ErrForbidden):
		p.Type, p.Title, p.Status = problemForbidden, "Not allowed", http.StatusForbidden
		p.Detail = "Only the platform administrator may do this."
	case errors.Is(err, admin.ErrProtectedTenant), errors.Is(err, admin.ErrOwnTenant):
		p.Type, p.Title, p.Status = problemProtectedOrg, "This organization cannot be suspended or deleted", http.StatusConflict
		p.Detail = "The default organization and the organization you belong to cannot be suspended or deleted."
		if errors.Is(err, admin.ErrOwnTenant) {
			p.Detail = "You belong to this organization: suspending or deleting it would lock you out."
		}
	case errors.Is(err, admin.ErrSystemAdmin):
		p.Type, p.Title, p.Status = problemSystemAdmin, "The system administrator's password cannot be reset here", http.StatusConflict
		p.Detail = "The platform administrator changes its own password under Profile; see docs/runbooks/admin-panel.md for a reset."
	case errors.Is(err, admin.ErrSystemAdminDelete), errors.Is(err, auth.ErrDeleteSystemAdmin):
		p.Type, p.Title, p.Status = problemSystemAdmin, "The system administrator cannot be deleted", http.StatusConflict
		p.Detail = "The system administrator is configured by PRORETA_ADMIN_LOGIN."
	case errors.Is(err, admin.ErrSystemAdminRevoke):
		p.Type, p.Title, p.Status = problemSystemAdmin, "The system administrator cannot be revoked", http.StatusConflict
		p.Detail = "The system administrator is configured by PRORETA_ADMIN_LOGIN and always keeps platform admin access."
	case errors.Is(err, admin.ErrPlatformAdmin), errors.Is(err, auth.ErrDeletePlatformAdmin):
		p.Type, p.Title, p.Status = problemPlatformAdmin, "A platform administrator cannot be deleted", http.StatusConflict
		p.Detail = "Revoke platform admin access first, then delete the account."
	case errors.Is(err, admin.ErrLastPlatformAdmin):
		p.Type, p.Title, p.Status = problemLastPlatformAdmin, "The last platform administrator cannot be revoked", http.StatusConflict
		p.Detail = "Grant platform admin access to another active user first."
	case errors.Is(err, admin.ErrEmailNotTested):
		p.Type, p.Title, p.Status = problemEmailConflict, "The email settings have not passed a test", http.StatusConflict
		p.Detail = "Send a test email with the current settings first; changing any connection setting makes it necessary again."
	case errors.Is(err, admin.ErrEmailNotConfigured):
		p.Type, p.Title, p.Status = problemEmailConflict, "No email server is configured", http.StatusConflict
		p.Detail = "Save the SMTP connection settings first."
	case errors.Is(err, notify.ErrNoBot):
		p.Type, p.Title, p.Status = problemTelegramBotMissing, "No Telegram bot is set", http.StatusConflict
		p.Detail = "The platform admin sets the bot in the admin panel."
	case errors.Is(err, admin.ErrEmailTestPending):
		p.Type, p.Title, p.Status = problemEmailConflict, "A test email is already on its way", http.StatusConflict
		p.Detail = "Wait for its result, up to three minutes."
	case errors.Is(err, admin.ErrSystemPlan):
		p.Type, p.Title, p.Status = problemSystemPlan, "A system plan cannot be deleted", http.StatusConflict
		p.Detail = "The Internal plan is part of the platform. Edit them instead."
	case errors.Is(err, admin.ErrPlanInUse):
		p.Type, p.Title, p.Status = problemPlanInUse, "The plan is in use", http.StatusConflict
		p.Detail = "Move every organization (deleted ones included) to another plan first."
	case errors.Is(err, admin.ErrTenantDeleted):
		p.Type, p.Title, p.Status = problemOrgDeleted, "The organization is deleted", http.StatusConflict
		p.Detail = "A deleted organization cannot be changed."
	case errors.Is(err, auth.ErrEmailTaken):
		// Neutral wording; registration without verification cannot hide that the account exists.
		p.Type, p.Title, p.Status = problemEmailTaken, "This email is already registered", http.StatusConflict
		p.Detail = "Sign in instead. Lost passwords are reset by the platform administrator."
	case errors.Is(err, auth.ErrPasswordLoginDisabled):
		p.Type, p.Title, p.Status = problemPasswordLoginOff, "Password sign-in is turned off", http.StatusForbidden
		p.Detail = "Sign in with one of the offered providers."
	case errors.Is(err, auth.ErrNoPassword):
		p.Type, p.Title, p.Status = problemNoPassword, "This account has no password", http.StatusConflict
		p.Detail = "You sign in with a provider, so there is no password to use here."
	case errors.Is(err, auth.ErrLastLoginMethod):
		p.Type, p.Title, p.Status = problemLastLoginMethod, "This is your last way to sign in", http.StatusConflict
		p.Detail = "Link another provider first."
	case errors.Is(err, auth.ErrDomainNotVerified):
		p.Type, p.Title, p.Status = problemDomainNotVerified, "Domain not verified", http.StatusForbidden
		p.Detail = "Link a Google Workspace account of this domain to your profile, sign in with it, then claim the domain."
	case errors.Is(err, auth.ErrDomainNotAllowed):
		p.Type, p.Title, p.Status = problemDomainNotAllowed, "This domain cannot be claimed on this installation", http.StatusForbidden
		p.Detail = "The operator allows only the domains in PRORETA_OAUTH_ALLOWED_DOMAINS; ask them to add it."
	case errors.Is(err, auth.ErrDomainTaken):
		p.Type, p.Title, p.Status = problemDomainTaken, "This domain is claimed by another organization", http.StatusConflict
	case errors.Is(err, errOAuthUnavailable):
		p.Type, p.Title, p.Status = problemUnavailable, "The sign-in provider is unavailable, try again later", http.StatusServiceUnavailable
	case errors.Is(err, errRegistrationDisabled):
		p.Type, p.Title, p.Status = problemRegistrationOff, "Registration is turned off", http.StatusForbidden
	case errors.Is(err, auth.ErrChallengeFailed):
		p.Type, p.Title, p.Status = problemChallengeFailed, "The human check failed", http.StatusForbidden
		p.Detail = "Complete the check again, then send the registration with the new token."
	case errors.Is(err, auth.ErrChallengeUnavailable):
		p.Type, p.Title, p.Status = problemChallengeUnavailable, "The human check is unavailable, try again later", http.StatusServiceUnavailable
	case errors.As(err, &rateErr):
		secs := int(math.Ceil(rateErr.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		p.Type, p.Title, p.Status = problemRateLimited, "Too many attempts, try again later", http.StatusTooManyRequests
	case errors.As(err, &limitErr):
		p.Type, p.Title, p.Status = problemPlanLimitReached, "Plan limit reached", http.StatusConflict
		p.Detail = fmt.Sprintf("The %s plan allows at most %d %s.", limitErr.PlanName, limitErr.Max, limitErr.Resource)
		switch limitErr.Scope {
		case "project":
			p.Detail += " Each project has its own allowance."
		case "organization":
			p.Detail += " This is the allowance for pages that belong to no project."
		}
		p.Limit, p.Max = string(limitErr.Resource), &limitErr.Max
	case errors.Is(err, incidents.ErrConflict):
		p.Type, p.Title, p.Status = problemIncidentConflict, "Changed since it was read", http.StatusConflict
		p.Detail = "Somebody changed it in the meantime; read it again and repeat the change."
		var cerr *incidents.ConflictError
		if errors.As(err, &cerr) {
			p.CurrentVersion = &cerr.Current
		}
	case errors.Is(err, incidents.ErrAutomatic):
		p.Type, p.Title, p.Status = problemIncidentAutomatic, "Not possible on an automatic incident", http.StatusConflict
		p.Detail = "An automatic incident opens and resolves with its checks."
	case errors.Is(err, incidents.ErrResolved):
		p.Type, p.Title, p.Status = problemIncidentResolved, "The incident is resolved", http.StatusConflict
	case errors.Is(err, incidents.ErrInvalidTransition):
		p.Type, p.Title, p.Status, p.Detail = problemInvalidTransition, "Not allowed in the current state", http.StatusConflict, ruleDetail(err)
	case errors.Is(err, incidents.ErrLimit):
		p.Type, p.Title, p.Status, p.Detail = problemIncidentLimit, "Limit reached", http.StatusConflict, ruleDetail(err)
	case errors.Is(err, incidents.ErrRestricted):
		p.Type, p.Title, p.Status = problemIncidentRestricted, "Restricted incidents are never public", http.StatusConflict
		p.Detail = "Open a separate incident visible to the project for a public statement."
	case errors.Is(err, incidents.ErrPostmortemRule):
		p.Type, p.Title, p.Status, p.Detail = problemPostmortemRule, "Postmortem rule", http.StatusConflict, ruleDetail(err)
	case errors.Is(err, monitors.ErrNotHeartbeat):
		p.Type, p.Title, p.Status = problemNotHeartbeat, "Not a heartbeat monitor", http.StatusConflict
	case errors.As(err, &sendErr) && sendErr.Kind == notify.KindRateLimited:
		secs := int(math.Ceil(sendErr.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(max(secs, 1)))
		p.Type, p.Title, p.Status = problemRateLimited, "Slack is rate-limiting this webhook, try again later", http.StatusTooManyRequests
		if sendErr.Generic {
			p.Title = "The webhook endpoint is rate-limiting requests, try again later"
		} else if sendErr.Telegram {
			p.Title = "Telegram is rate-limiting this bot, try again later"
		}
	case errors.As(err, &sendErr):
		// Only the kind is shown: the service's answer and transport errors are never echoed.
		p.Type, p.Title, p.Status, p.Detail = problemChannelFailed, "Slack did not accept the message", http.StatusBadGateway, slackFailureDetail(sendErr)
		if sendErr.Generic {
			p.Title, p.Detail = "The webhook endpoint did not accept the message", webhookFailureDetail(sendErr)
		} else if sendErr.Telegram {
			p.Title, p.Detail = "Telegram did not accept the message", telegramFailureDetail(sendErr)
		}
	case errors.Is(err, scheduler.ErrNoLocation):
		// Operational, not the caller's fault: the location that runs new monitors is missing or
		// disabled.
		log.ErrorContext(r.Context(), "request failed", "error", err)
		p.Type, p.Title, p.Status = problemUnavailable, "Monitoring location unavailable, try again later", http.StatusServiceUnavailable
	case errors.Is(err, auth.ErrUserNotFound):
		p.Type, p.Title, p.Status = problemNotFound, "No account found", http.StatusNotFound
		p.Detail = "No account matches. Invite the person instead if they do not have one yet."
	case errors.Is(err, errNotFound), errors.Is(err, routers.ErrPathNotFound), errors.Is(err, monitors.ErrNotFound), errors.Is(err, queries.ErrNotFound), errors.Is(err, admin.ErrNotFound),
		errors.Is(err, notify.ErrChannelNotFound), errors.Is(err, auth.ErrMemberNotFound), errors.Is(err, auth.ErrAPITokenNotFound), errors.Is(err, auth.ErrInvitationNotFound),
		errors.Is(err, auth.ErrOrganizationNotFound), errors.Is(err, projects.ErrNotFound), errors.Is(err, projects.ErrMemberNotFound),
		errors.Is(err, statuspages.ErrNotFound), errors.Is(err, specula.ErrNotFound), errors.Is(err, oncall.ErrNotFound), errors.Is(err, incidents.ErrNotFound), errors.Is(err, auth.ErrIdentityNotFound), errors.Is(err, auth.ErrAuthDomainNotFound),
		errors.Is(err, auth.ErrVerificationInvalid), errors.Is(err, auth.ErrResetInvalid), errors.Is(err, auth.ErrEmailDisabled):
		p.Type, p.Title, p.Status = problemNotFound, "Not found", http.StatusNotFound
	case errors.Is(err, errMethodNotAllowed), errors.Is(err, routers.ErrMethodNotAllowed):
		p.Type, p.Title, p.Status = problemMethodNotAllowed, "Method not allowed", http.StatusMethodNotAllowed
	case errors.Is(err, context.Canceled):
		// The client went away; nobody reads the response.
		log.InfoContext(r.Context(), "request cancelled", "error", err)
		p.Type, p.Title, p.Status = problemInternal, "Request cancelled", 499
	default:
		log.ErrorContext(r.Context(), "request failed", "error", err)
		p.Type, p.Title, p.Status = problemInternal, "Internal server error", http.StatusInternalServerError
	}
	httpx.WriteProblem(w, p)
}

// ruleDetail is the explanation an incident rule error carries after its sentinel ("incidents:
// limit reached: at most 100 follow-ups" gives "at most 100 follow-ups"); these texts never hold
// user data.
func ruleDetail(err error) string {
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 {
		return msg[i+2:]
	}
	return ""
}

// requestErrorDetail describes a validation failure without echoing the submitted value
// (it may be a password).
func requestErrorDetail(e *openapi3filter.RequestError) string {
	var where string
	switch {
	case e.Parameter != nil:
		where = fmt.Sprintf("%s parameter %q", e.Parameter.In, e.Parameter.Name)
	case e.RequestBody != nil:
		where = "request body"
	default:
		where = "request"
	}
	var se *openapi3.SchemaError
	if errors.As(e.Err, &se) {
		if ptr := se.JSONPointer(); len(ptr) > 0 {
			return fmt.Sprintf("%s: field %q: %s", where, strings.Join(ptr, "."), se.Reason)
		}
		return fmt.Sprintf("%s: %s", where, se.Reason)
	}
	if e.Reason != "" {
		return fmt.Sprintf("%s: %s", where, e.Reason)
	}
	return where + " is invalid"
}

// requestFieldErrors attributes a request body schema violation to its field, so clients can
// show it next to the input. Parameters and unparsable bodies have no field.
func requestFieldErrors(e *openapi3filter.RequestError) []httpx.FieldError {
	var se *openapi3.SchemaError
	if e.RequestBody == nil || !errors.As(e.Err, &se) {
		return nil
	}
	ptr := se.JSONPointer()
	if len(ptr) == 0 {
		return nil
	}
	return []httpx.FieldError{{Field: strings.Join(ptr, "."), Message: se.Reason}}
}

func webhookFailureDetail(e *notify.SendError) string {
	switch e.Kind {
	case notify.KindNotFound:
		return "The endpoint answered HTTP " + fmt.Sprint(e.Status) + " (not found or gone); check the URL."
	case notify.KindHTTPStatus:
		return fmt.Sprintf("The endpoint answered HTTP %d.", e.Status)
	case notify.KindTimeout:
		return "The endpoint did not answer in time."
	case notify.KindBlockedAddress:
		return "The endpoint resolves to an address Proreta does not connect to."
	}
	return "The endpoint could not be reached (" + e.Kind + ")."
}

func telegramFailureDetail(e *notify.SendError) string {
	switch e.Kind {
	case notify.KindBadToken:
		return "Telegram does not know this bot token any more; store a new token from @BotFather."
	case notify.KindChatNotFound:
		return "Telegram does not find this chat; check the chat id and that the bot is in the chat."
	case notify.KindBotBlocked:
		return "The bot may not write to this chat; add or unblock it in Telegram, then save the chat id again."
	case notify.KindHTTPStatus:
		if e.Status == http.StatusBadRequest {
			return "Telegram refused the message (error 400); check that the bot may post in this chat."
		}
		return fmt.Sprintf("Telegram answered with error %d.", e.Status)
	case notify.KindTimeout:
		return "Telegram did not answer in time."
	}
	return "Telegram could not be reached (" + e.Kind + ")."
}

func slackFailureDetail(e *notify.SendError) string {
	switch e.Kind {
	case notify.KindNotFound:
		return "Slack does not know this webhook any more (it was removed or revoked); store a new webhook URL."
	case notify.KindHTTPStatus:
		return fmt.Sprintf("Slack answered HTTP %d.", e.Status)
	case notify.KindTimeout:
		return "Slack did not answer in time."
	}
	return "Slack could not be reached (" + e.Kind + ")."
}

// pageOf reads the limit and cursor parameters of a cursor-paged list; a cursor this API did not
// issue is 400. The request validator checks the limit's range too; this stays as a backstop.
func pageOf(limit *int, cursor *string) (pagecursor.Page, error) {
	var page pagecursor.Page
	if limit != nil {
		if *limit < 1 {
			return page, &badRequestError{detail: "limit: must be at least 1"}
		}
		page.Limit = *limit
	}
	if cursor != nil {
		pos, err := pagecursor.Decode(*cursor)
		if err != nil {
			return page, &badRequestError{detail: "cursor: not a cursor of this list"}
		}
		page.After = &pos
	}
	return page, nil
}

// nextCursor is the nextCursor property: null on the last page.
func nextCursor(c string) *string {
	if c == "" {
		return nil
	}
	return &c
}

// securityFailure picks the error to report when an operation accepts several credentials (session
// or API token) and none passed: a token with too narrow a scope, then a missing CSRF token, then
// the first failure, so the one credential the caller did send decides the answer.
func securityFailure(err error) error {
	var sre *openapi3filter.SecurityRequirementsError
	if !errors.As(err, &sre) {
		return err
	}
	for _, target := range []error{auth.ErrInsufficientScope, auth.ErrCSRF} {
		for _, e := range sre.Errors {
			if errors.Is(e, target) {
				return e
			}
		}
	}
	if len(sre.Errors) > 0 {
		return sre.Errors[0]
	}
	return err
}
