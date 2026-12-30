// Package api is the HTTP layer of cmd/api. It implements the strict server interface generated
// from api/openapi.yaml, validates every request against the spec, and maps domain errors to
// RFC 9457 problems in one place (errors.go).
package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	middleware "github.com/oapi-codegen/nethttp-middleware"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/admin"
	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/monitors"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/oauth"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/platform/metrics"
	"github.com/proreta-io/proreta/backend/internal/platformsettings"
	"github.com/proreta-io/proreta/backend/internal/projects"
	"github.com/proreta-io/proreta/backend/internal/queries"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
	"github.com/proreta-io/proreta/backend/internal/telegram"
)

// SessionCookie is the name of the session cookie. The __Host- prefix makes browsers accept it
// only with Secure, Path=/ and no Domain, so a sibling subdomain cannot set or shadow it.
const SessionCookie = "__Host-proreta_session"

// SessionCookieInsecure is the session cookie's name when cookies are not Secure (local
// development over plain HTTP, where browsers refuse __Host- cookies).
const SessionCookieInsecure = "proreta_session"

const (
	csrfHeader   = "X-CSRF-Token"
	maxBodyBytes = 64 << 10
	// xffWarnInterval rate-limits the missing X-Forwarded-For warning.
	xffWarnInterval = time.Minute
	// channelTestInterval is the minimum spacing of POST /channels/{channelId}/test per tenant:
	// each call makes an outbound request to the channel's service and writes an audit row.
	channelTestInterval = 5 * time.Second
	// emailTestInterval is the minimum spacing of POST /admin/email/test.
	emailTestInterval = 10 * time.Second
)

// Config holds the HTTP-layer settings.
type Config struct {
	Version          string
	Commit           string
	CookieSecure     bool
	TrustedProxyHops int
	// RegistrationEnabled is the kill switch of POST /auth/register (PRORETA_REGISTRATION_ENABLED).
	RegistrationEnabled bool
	// PublicURL is PRORETA_PUBLIC_URL (no trailing slash), the base of heartbeat ping URLs.
	PublicURL string
	// PasswordLoginEnabled is PRORETA_PASSWORD_LOGIN_ENABLED; auth enforces it, the api only
	// reports it.
	PasswordLoginEnabled bool
	// MCPEnabled serves /mcp (PRORETA_MCP_ENABLED); off, the path is not routed and answers 404.
	MCPEnabled bool
	// StatusPageCustomDomains is PRORETA_STATUS_PAGE_CUSTOM_DOMAINS: with false every status page
	// domain operation answers 404 custom-domains-disabled.
	StatusPageCustomDomains bool
	// TurnstileSiteKey is PRORETA_TURNSTILE_SITE_KEY, for the web app; auth enforces the challenge.
	TurnstileSiteKey string
}

// Deps are the collaborators of the HTTP layer.
type Deps struct {
	Auth     *auth.Service
	Monitors *monitors.Service
	Queries  *queries.Service
	// Channels manages the notification channels and their test message.
	Channels *notify.Service
	Plans    *plans.Service
	Projects *projects.Service
	// StatusPages configures the public status page.
	StatusPages *statuspages.Service
	// Specula manages the executors that run inside customer networks.
	Specula *specula.Service
	// OnCall manages the on-call schedules.
	OnCall *oncall.Service
	// Telegram links accounts and groups to the Telegram bot of the installation.
	Telegram *telegram.Service
	// Incidents manages manual and security incidents, postmortems and findings.
	Incidents *incidents.Manager
	// Admin serves /api/v1/admin; nil answers those operations with 500.
	Admin *admin.Service
	// Registration is the registration switch the platform admin changes in the panel; nil
	// means Config.RegistrationEnabled alone decides.
	Registration *platformsettings.Registration
	// OAuth runs the OAuth sign-in flows; nil means no provider is configured.
	OAuth *oauth.Flow
	// Entitlements reports the paid features of an organization; nil means none.
	Entitlements EntitlementsProvider
	Logger       *slog.Logger
	Metrics      *metrics.HTTP
	// Pings counts heartbeat pings; nil keeps the counts unregistered.
	Pings *PingMetrics
	// Clock drives the in-process rate limits; nil means the system clock.
	Clock clock.Clock
}

// EntitlementsProvider answers which paid features an organization may use. Declared here, by
// its consumer; internal/entitlements implements it.
type EntitlementsProvider interface {
	Features(ctx context.Context, tenantID uuid.UUID) ([]string, error)
}

type server struct {
	cfg       Config
	auth      *auth.Service
	monitors  *monitors.Service
	queries   *queries.Service
	channels  *notify.Service
	plans     *plans.Service
	projects  *projects.Service
	pages     *statuspages.Service
	specula   *specula.Service
	oncall    *oncall.Service
	telegram  *telegram.Service
	incidents *incidents.Manager
	admin     *admin.Service
	oauth     *oauth.Flow
	// registration is nil when no switch is wired: Config.RegistrationEnabled decides.
	registration *platformsettings.Registration
	// entitlements is nil when no provider is wired: every organization has no features.
	entitlements EntitlementsProvider
	log          *slog.Logger
	// channelTests limits channel test messages per tenant (per api replica, like the login limit).
	channelTests *auth.Limiter
	// emailTests limit the admin's test emails: one every 10 seconds and 20 an hour (per api
	// replica; there is one platform admin).
	emailTestBurst, emailTestHourly *auth.Limiter
	pingLimits                      *pingLimits
	pings                           *PingMetrics
	// lastXFFWarn is the UnixNano time of the last missing X-Forwarded-For warning.
	lastXFFWarn atomic.Int64
}

var _ gen.StrictServerInterface = (*server)(nil)

// NewHandler builds the public HTTP handler.
func NewHandler(cfg Config, deps Deps) (http.Handler, error) {
	spec, err := gen.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("api: load embedded spec: %w", err)
	}
	clk := deps.Clock
	if clk == nil {
		clk = clock.System{}
	}
	pings := deps.Pings
	if pings == nil {
		pings = NewPingMetrics(prometheus.NewRegistry())
	}
	s := &server{cfg: cfg, auth: deps.Auth, monitors: deps.Monitors, queries: deps.Queries, channels: deps.Channels, plans: deps.Plans, projects: deps.Projects, pages: deps.StatusPages, specula: deps.Specula, oncall: deps.OnCall, telegram: deps.Telegram, incidents: deps.Incidents, admin: deps.Admin, registration: deps.Registration, oauth: deps.OAuth, entitlements: deps.Entitlements, log: deps.Logger,
		channelTests:    auth.NewLimiter(1, channelTestInterval, 10_000, clk),
		emailTestBurst:  auth.NewLimiter(1, emailTestInterval, 100, clk),
		emailTestHourly: auth.NewLimiter(20, time.Hour, 100, clk),
		pingLimits:      newPingLimits(clk),
		pings:           pings}

	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.AccessLog(deps.Logger), httpx.Recover(deps.Logger))
	if deps.Metrics != nil {
		r.Use(deps.Metrics.Middleware)
	}
	r.Use(apiHeaders(cfg.TrustedProxyHops), httpx.MaxBody(maxBodyBytes), withSessionSlot, withAccessSlot)
	r.Use(middleware.OapiRequestValidatorWithOptions(spec, &middleware.Options{
		// Host matching against `servers` is pointless behind the gateway.
		DoNotValidateServers: true,
		Options: openapi3filter.Options{
			AuthenticationFunc: s.authenticate,
		},
		ErrorHandlerWithOpts: func(_ context.Context, err error, w http.ResponseWriter, r *http.Request, _ middleware.ErrorHandlerOpts) {
			writeError(w, r, s.log, err)
		},
	}))
	r.Use(s.requirePlatformAdmin)
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { writeError(w, r, s.log, errNotFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) { writeError(w, r, s.log, errMethodNotAllowed) })

	badRequest := func(w http.ResponseWriter, r *http.Request, err error) {
		writeError(w, r, s.log, &badRequestError{detail: err.Error()})
	}
	strict := gen.NewStrictHandlerWithOptions(s, []gen.StrictMiddlewareFunc{s.authorize, withHTTPRequest}, gen.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  badRequest,
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) { writeError(w, r, s.log, err) },
	})
	h := gen.HandlerWithOptions(strict, gen.ChiServerOptions{
		BaseRouter:       r,
		ErrorHandlerFunc: badRequest,
	})
	if !cfg.MCPEnabled {
		return h, nil
	}
	return s.withMCP(h, spec)
}

// apiHeaders keeps API responses (sessions, CSRF tokens, tenant data) out of shared caches and
// stops browsers from sniffing a JSON or problem+json body into something executable. HSTS only
// when the request came over TLS (directly or from a trusted proxy), so plain-HTTP installs are untouched.
func apiHeaders(trustedHops int) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if httpx.ForwardedHTTPS(r, trustedHops) {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			}
			next.ServeHTTP(w, r)
		})
	}
}

type httpRequestKey struct{}

// withHTTPRequest gives strict handlers access to the request (client IP, user agent, cookies).
func withHTTPRequest(f gen.StrictHandlerFunc, _ string) gen.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		return f(context.WithValue(ctx, httpRequestKey{}, r), w, r, req)
	}
}

func httpRequest(ctx context.Context) *http.Request {
	r, _ := ctx.Value(httpRequestKey{}).(*http.Request)
	if r == nil {
		// Only reachable if a handler is called outside the strict wrapper.
		panic("api: http request missing from context")
	}
	return r
}

// sessionSlot carries the authenticated principal from the validator's AuthenticationFunc
// (which cannot change the request context) to the handlers. It resolves at most once per
// request even when several security schemes are checked.
type sessionSlot struct {
	once      sync.Once
	principal auth.Principal
	err       error
}

type slotKey struct{}

func withSessionSlot(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), slotKey{}, &sessionSlot{})))
	})
}

func (s *server) resolve(r *http.Request) (auth.Principal, error) {
	slot, _ := r.Context().Value(slotKey{}).(*sessionSlot)
	if slot == nil {
		return auth.Principal{}, errors.New("api: session slot missing")
	}
	slot.once.Do(func() {
		// A bearer header selects the API token and ignores the cookie; any other Authorization
		// header (basic auth of a proxy) is not ours and changes nothing.
		if token, ok := bearerToken(r); ok {
			slot.principal, slot.err = s.auth.AuthenticateAPIToken(r.Context(), token)
		} else if c, err := r.Cookie(s.sessionCookieName()); err != nil {
			slot.err = auth.ErrUnauthenticated
			return
		} else {
			slot.principal, slot.err = s.auth.Authenticate(r.Context(), c.Value)
		}
		if slot.err == nil {
			// Every later log line of the request, including the access log, carries the tenant.
			logging.SetTenantID(r.Context(), slot.principal.TenantID.String())
			if slot.principal.APITokenID != uuid.Nil {
				logging.SetAPITokenID(r.Context(), slot.principal.APITokenID.String())
			}
		}
	})
	return slot.principal, slot.err
}

// principal returns the authenticated session of the request handled under ctx.
func (s *server) principal(ctx context.Context) (auth.Principal, error) {
	return s.resolve(httpRequest(ctx))
}

// authenticate is called by the request validator for every security scheme the matched
// operation requires, so which endpoints need a session is decided by the spec.
func (s *server) authenticate(_ context.Context, in *openapi3filter.AuthenticationInput) error {
	r := in.RequestValidationInput.Request
	p, err := s.resolve(r)
	if err != nil {
		return err
	}
	isToken := p.APITokenID != uuid.Nil
	switch in.SecuritySchemeName {
	case "bearerAuth":
		if !isToken {
			return auth.ErrUnauthenticated
		}
		if !auth.ScopeAllowsMethod(p.APITokenScope, r.Method) {
			return auth.ErrInsufficientScope
		}
	case "cookieAuth":
		if isToken {
			// A token reaches only the operations that list bearerAuth, never a session-only one.
			return auth.ErrUnauthenticated
		}
		// Defence in depth: unsafe methods need the CSRF token even if the spec forgets it.
		if isUnsafe(r.Method) && !auth.CSRFValid(p.CSRFToken, r.Header.Get(csrfHeader)) {
			return auth.ErrCSRF
		}
	case "csrfToken":
		if isToken {
			return auth.ErrUnauthenticated
		}
		if !auth.CSRFValid(p.CSRFToken, r.Header.Get(csrfHeader)) {
			return auth.ErrCSRF
		}
	default:
		return fmt.Errorf("api: unsupported security scheme %q", in.SecuritySchemeName)
	}
	return nil
}

// bearerToken returns the credential of an "Authorization: Bearer" header.
func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if len(h) < 8 || !strings.EqualFold(h[:7], "bearer ") {
		return "", false
	}
	return strings.TrimSpace(h[7:]), true
}

func isUnsafe(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	}
	return true
}

func (s *server) GetHealth(_ context.Context, _ gen.GetHealthRequestObject) (gen.GetHealthResponseObject, error) {
	return gen.GetHealth200JSONResponse{Status: gen.Ok, Version: s.cfg.Version, Commit: s.cfg.Commit}, nil
}

func (s *server) GetPublicConfig(ctx context.Context, _ gen.GetPublicConfigRequestObject) (gen.GetPublicConfigResponseObject, error) {
	res := gen.GetPublicConfig200JSONResponse{RegistrationEnabled: s.registrationEnabled(ctx)}
	if s.cfg.TurnstileSiteKey != "" {
		res.TurnstileSiteKey = &s.cfg.TurnstileSiteKey
	}
	return res, nil
}

// registrationEnabled is whether self-service registration is open: the platform admin's choice
// in the database when there is one, else the environment value.
func (s *server) registrationEnabled(ctx context.Context) bool {
	if s.registration == nil {
		return s.cfg.RegistrationEnabled
	}
	return s.registration.Enabled(ctx)
}

// limiterIP is the client address the login and registration limits are keyed by.
func (s *server) limiterIP(ctx context.Context, r *http.Request) netip.Addr {
	ip, trusted := httpx.ForwardedClientIP(r, s.cfg.TrustedProxyHops)
	if !trusted {
		// The peer is the proxy: limiting by it would let one client lock everybody out.
		// An invalid address makes auth use one shared bucket for such requests.
		s.warnMissingXFF(ctx)
		return netip.Addr{}
	}
	return ip
}

func (s *server) Login(ctx context.Context, req gen.LoginRequestObject) (gen.LoginResponseObject, error) {
	r := httpRequest(ctx)
	res, err := s.auth.Login(ctx, auth.LoginInput{
		Login:     req.Body.Login,
		Password:  req.Body.Password,
		IP:        s.limiterIP(ctx, r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		return nil, err
	}
	logging.SetTenantID(ctx, res.Tenant.ID.String())
	cookie := s.sessionCookie(res.Token, res.ExpiresAt).String()
	return gen.Login200JSONResponse{
		Body:    s.toSessionInfo(ctx, res.SessionInfo),
		Headers: gen.Login200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (s *server) Register(ctx context.Context, req gen.RegisterRequestObject) (gen.RegisterResponseObject, error) {
	var invite string
	if req.Body.InviteToken != nil {
		invite = *req.Body.InviteToken
	}
	// An invitation is its own authorization: it works with registration turned off.
	if !s.registrationEnabled(ctx) && invite == "" {
		return nil, errRegistrationDisabled
	}
	r := httpRequest(ctx)
	res, err := s.auth.Register(ctx, auth.RegisterInput{
		Email:       req.Body.Email,
		Password:    req.Body.Password,
		IP:          s.limiterIP(ctx, r),
		UserAgent:   r.UserAgent(),
		InviteToken: invite,
		DisplayName: deref(req.Body.DisplayName),

		ChallengeToken: deref(req.Body.TurnstileToken),
	})
	if err != nil {
		return nil, err
	}
	logging.SetTenantID(ctx, res.Tenant.ID.String())
	cookie := s.sessionCookie(res.Token, res.ExpiresAt).String()
	return gen.Register201JSONResponse{
		Body:    s.toSessionInfo(ctx, res.SessionInfo),
		Headers: gen.Register201ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (s *server) ChangePassword(ctx context.Context, req gen.ChangePasswordRequestObject) (gen.ChangePasswordResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	r := httpRequest(ctx)
	var current string
	if req.Body.CurrentPassword != nil {
		current = *req.Body.CurrentPassword
	}
	res, err := s.auth.ChangePassword(ctx, p, auth.ChangePasswordInput{
		Current:   current,
		New:       req.Body.NewPassword,
		IP:        s.limiterIP(ctx, r),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		return nil, err
	}
	cookie := s.sessionCookie(res.Token, res.ExpiresAt).String()
	return gen.ChangePassword200JSONResponse{
		Body:    s.toSessionInfo(ctx, res.SessionInfo),
		Headers: gen.ChangePassword200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (s *server) GetAccountDeletion(ctx context.Context, _ gen.GetAccountDeletionRequestObject) (gen.GetAccountDeletionResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.auth.AccountDeletion(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	out := gen.GetAccountDeletion200JSONResponse{Organizations: make([]gen.AccountDeletionOrganization, len(list))}
	for i, o := range list {
		out.Organizations[i] = gen.AccountDeletionOrganization{Id: o.ID, Name: o.Name, NeedsOwner: o.NeedsOwner}
	}
	return out, nil
}

func (s *server) DeleteAccount(ctx context.Context, req gen.DeleteAccountRequestObject) (gen.DeleteAccountResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	var current string
	if req.Body.CurrentPassword != nil {
		current = *req.Body.CurrentPassword
	}
	if err := s.auth.DeleteAccount(ctx, p, auth.DeleteAccountInput{
		Current: current, Confirmed: req.Body.OrganizationIds, IP: s.limiterIP(ctx, httpRequest(ctx)),
	}); err != nil {
		return nil, err
	}
	cleared := s.sessionCookie("", time.Time{}).String()
	return gen.DeleteAccount204Response{Headers: gen.DeleteAccount204ResponseHeaders{SetCookie: &cleared}}, nil
}

func (s *server) warnMissingXFF(ctx context.Context) {
	now := time.Now().UnixNano()
	last := s.lastXFFWarn.Load()
	if now-last < int64(xffWarnInterval) || !s.lastXFFWarn.CompareAndSwap(last, now) {
		return
	}
	s.log.WarnContext(ctx, "login or registration without a valid X-Forwarded-For although PRORETA_TRUSTED_PROXY_HOPS > 0; rate limiting it under a shared key",
		"trusted_proxy_hops", s.cfg.TrustedProxyHops)
}

func (s *server) Logout(ctx context.Context, _ gen.LogoutRequestObject) (gen.LogoutResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.auth.Logout(ctx, p, httpx.ClientIP(httpRequest(ctx), s.cfg.TrustedProxyHops)); err != nil {
		return nil, err
	}
	cleared := s.sessionCookie("", time.Time{}).String()
	return gen.Logout204Response{Headers: gen.Logout204ResponseHeaders{SetCookie: &cleared}}, nil
}

func (s *server) GetMe(ctx context.Context, _ gen.GetMeRequestObject) (gen.GetMeResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	info, err := s.auth.Me(ctx, p)
	if err != nil {
		return nil, err
	}
	return gen.GetMe200JSONResponse(s.toSessionInfo(ctx, info)), nil
}

// sessionCookieName is the __Host- name with secure cookies, otherwise the unprefixed one.
func (s *server) sessionCookieName() string {
	if s.cfg.CookieSecure {
		return SessionCookie
	}
	return SessionCookieInsecure
}

// sessionCookie builds the session cookie (Path=/, no Domain); an empty token expires it.
func (s *server) sessionCookie(token string, expires time.Time) *http.Cookie {
	// Secure comes from PRORETA_COOKIE_SECURE (default true); gosec G124 only accepts a literal true.
	c := &http.Cookie{ //nolint:gosec // G124: HttpOnly and SameSite=Lax are literal, Secure is configurable (default true)
		Name:     s.sessionCookieName(),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	}
	if token == "" {
		c.MaxAge = -1
	} else {
		c.Expires = expires
		c.MaxAge = int(time.Until(expires).Seconds())
	}
	return c
}

// toSessionInfo answers a session with the features of its organization. A failed lookup is
// logged and reported as no features: the session itself is valid, and every paid operation
// checks its entitlement again.
func (s *server) toSessionInfo(ctx context.Context, i auth.SessionInfo) gen.SessionInfo {
	features := []string{}
	if s.entitlements != nil {
		f, err := s.entitlements.Features(ctx, i.Tenant.ID)
		if err != nil {
			s.log.ErrorContext(ctx, "entitlements lookup failed", "error", err)
		} else {
			features = f
		}
	}
	err := s.auth.RequireVerifiedEmail(ctx, i.User.ID)
	if err != nil && !errors.Is(err, auth.ErrEmailNotVerified) {
		s.log.ErrorContext(ctx, "verified email lookup failed", "error", err)
	}
	return gen.SessionInfo{
		EmailVerificationRequired: errors.Is(err, auth.ErrEmailNotVerified),
		Features:                  features,
		EmailInvitations:          s.auth.MailFeatures(ctx).Invitations && s.canInvite(ctx, i),
		MustChangePassword:        i.User.MustChangePassword,
		LinkedBySignIn:            i.LinkedBySignIn,
		CurrentPasswordRequired:   !i.CurrentPasswordOptional,
		User:                      gen.User{Id: i.User.ID, Login: i.User.Login, DisplayName: i.User.DisplayName, IsPlatformAdmin: i.User.IsPlatformAdmin, IsSystemAdmin: &i.User.IsSystemAdmin, EmailVerified: i.User.EmailVerified},
		Organization:              gen.OrganizationRef{Id: i.Tenant.ID, Slug: i.Tenant.Slug, Name: i.Tenant.Name},
		Role:                      optRole(i.Role),
		CsrfToken:                 i.CSRFToken,
		ExpiresAt:                 i.ExpiresAt,
	}
}

// canInvite reports whether the session's user may invite anyone: through the organization role
// or as owner or maintainer of a project.
func (s *server) canInvite(ctx context.Context, i auth.SessionInfo) bool {
	a := authz.Actor{UserID: i.User.ID, Role: authz.Role(i.Role)}
	if authz.Can(a, "createInvitation") {
		return true
	}
	var err error
	if a.Projects, err = s.projects.Access(ctx, i.Tenant.ID, i.User.ID); err != nil {
		s.log.ErrorContext(ctx, "project access lookup failed", "error", err)
		return false
	}
	return authz.Can(a, "createInvitation")
}
