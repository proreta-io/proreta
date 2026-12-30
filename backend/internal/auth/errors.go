package auth

import (
	"errors"
	"time"
)

// Domain errors. They are mapped to HTTP problems in one place (internal/api).
var (
	// ErrInvalidCredentials is returned for every login failure, whatever the cause, so the
	// response does not reveal whether the login exists.
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	// ErrAccountSuspended means the login and password are right but the user's tenant is
	// suspended or deleted by the platform admin. It is only returned after a correct password.
	ErrAccountSuspended = errors.New("auth: account suspended")
	// ErrUnauthenticated means no valid session.
	ErrUnauthenticated = errors.New("auth: not authenticated")
	// ErrInsufficientScope means an API token's scope does not allow the operation.
	ErrInsufficientScope = errors.New("auth: api token scope does not allow this operation")
	// ErrCSRF means the CSRF token is missing or wrong.
	ErrCSRF = errors.New("auth: invalid csrf token")
	// ErrRateLimited means too many failed attempts; see RateLimitedError for the delay.
	ErrRateLimited = errors.New("auth: too many attempts")
	// ErrChallengeFailed means the Turnstile token of a registration is missing or was refused.
	ErrChallengeFailed = errors.New("auth: registration challenge failed")
	// ErrChallengeUnavailable means the token could not be checked; the registration is refused.
	ErrChallengeUnavailable = errors.New("auth: registration challenge unavailable")
	// ErrPasswordLoginDisabled means password login (and registration with a password) is turned
	// off (PRORETA_PASSWORD_LOGIN_ENABLED=false); only the configured admin login keeps it.
	ErrPasswordLoginDisabled = errors.New("auth: password login is disabled")
	// ErrNoPassword means the user has no password (it signs in with a provider only).
	ErrNoPassword = errors.New("auth: the user has no password")
	// ErrAdminLoginInUse stops BootstrapAdmin when the configured login belongs to a user with a
	// membership outside the default tenant, for example someone who registered that email.
	ErrAdminLoginInUse = errors.New("auth: PRORETA_ADMIN_LOGIN belongs to a user of another tenant; " +
		"refusing to make it the admin (choose another login or remove that user's other memberships)")
)

// RateLimitedError carries the time until the next attempt may be accepted.
type RateLimitedError struct {
	RetryAfter time.Duration
}

func (e *RateLimitedError) Error() string { return ErrRateLimited.Error() }

// Is makes errors.Is(err, ErrRateLimited) true.
func (e *RateLimitedError) Is(target error) bool { return target == ErrRateLimited }
