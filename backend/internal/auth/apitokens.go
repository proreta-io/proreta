package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/audit"
	"github.com/proreta-io/proreta/backend/internal/auth/authdb"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// API token scopes. A token never holds more than its user's role: the api checks the role first
// and the scope only narrows it.
const (
	ScopeRead  = "read"
	ScopeWrite = "write"
)

// Audit actions of API tokens.
const (
	ActionAPITokenCreated = "api_token.created"
	ActionAPITokenRevoked = "api_token.revoked"
)

const (
	apiTokenPrefix = "prt_"
	// APITokenRequestsPerMinute is the request limit of one token.
	APITokenRequestsPerMinute = 120
	// DefaultAPITokenDays is the lifetime of a token created without an explicit one.
	DefaultAPITokenDays = 90
	// MaxAPITokenDays caps the lifetime: a token is a bearer secret and should be replaced.
	MaxAPITokenDays = 365
	maxAPITokenName = 100
)

// ErrAPITokenNotFound means the token does not exist, is not the caller's, or is already revoked.
var ErrAPITokenNotFound = errors.New("auth: api token not found")

// APIToken is a token without its secret.
type APIToken struct {
	ID         uuid.UUID
	Name       string
	Scope      string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
}

// CreateAPITokenInput is the request to create a token for the calling user.
type CreateAPITokenInput struct {
	Name string
	// Scope is ScopeRead or ScopeWrite.
	Scope string
	// ExpiresInDays is 1..MaxAPITokenDays; zero means DefaultAPITokenDays.
	ExpiresInDays int
	IP            netip.Addr
}

// newAPIToken returns "prt_" and 32 random bytes, URL-safe base64 without padding.
func newAPIToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("auth: random api token: %w", err)
	}
	return apiTokenPrefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// validAPITokenFormat rejects other credentials and malformed values before the database.
func validAPITokenFormat(token string) bool {
	rest, ok := strings.CutPrefix(token, apiTokenPrefix)
	return ok && validTokenFormat(rest)
}

// ScopeAllowsMethod reports whether a token of the scope may call an operation with the HTTP
// method: read only the safe ones, write all that the spec lets a token reach. An unknown scope
// allows nothing.
func ScopeAllowsMethod(scope, method string) bool {
	switch scope {
	case ScopeWrite:
		return true
	case ScopeRead:
		return method == http.MethodGet || method == http.MethodHead
	}
	return false
}

func cleanAPITokenName(name string) (string, error) {
	name = strings.TrimSpace(name)
	var v validation.Error
	if name == "" || utf8.RuneCountInString(name) > maxAPITokenName {
		v.Add("name", fmt.Sprintf("must be 1 to %d characters", maxAPITokenName))
	}
	return name, v.Err()
}

// CreateAPIToken creates a token for the user of p in the organization of p and returns the secret,
// which is shown once and never stored.
func (s *Service) CreateAPIToken(ctx context.Context, p Principal, in CreateAPITokenInput) (string, APIToken, error) {
	name, err := cleanAPITokenName(in.Name)
	var v validation.Error
	if err != nil {
		v.Fields = append(v.Fields, err.(*validation.Error).Fields...)
	}
	if in.Scope != ScopeRead && in.Scope != ScopeWrite {
		v.Add("scope", "must be read or write")
	}
	days := in.ExpiresInDays
	if days == 0 {
		days = DefaultAPITokenDays
	}
	if days < 1 || days > MaxAPITokenDays {
		v.Add("expiresInDays", fmt.Sprintf("must be 1 to %d", MaxAPITokenDays))
	}
	if err := v.Err(); err != nil {
		return "", APIToken{}, err
	}
	secret, err := newAPIToken()
	if err != nil {
		return "", APIToken{}, err
	}
	now := s.clock.Now()
	t := APIToken{ID: uuidv7.New(), Name: name, Scope: in.Scope, CreatedAt: now, ExpiresAt: now.AddDate(0, 0, days)}
	err = db.WithTenantTx(ctx, s.pool, p.TenantID, func(tx pgx.Tx) error {
		if err := authdb.New(tx).InsertAPIToken(ctx, authdb.InsertAPITokenParams{
			ID: t.ID, TenantID: p.TenantID, UserID: p.UserID, Name: t.Name, Scope: t.Scope,
			TokenHash: hashToken(secret), CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt,
		}); err != nil {
			return fmt.Errorf("insert: %w", err)
		}
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: p.TenantID, ActorUserID: &p.UserID, Action: ActionAPITokenCreated,
			EntityType: "api_token", EntityID: t.ID.String(), IP: in.IP,
			Metadata: map[string]any{"name": t.Name, "scope": t.Scope},
		})
	})
	if err != nil {
		return "", APIToken{}, fmt.Errorf("auth: create api token: %w", err)
	}
	return secret, t, nil
}

// ListAPITokens returns the caller's tokens in this organization, newest first, revoked ones
// included.
func (s *Service) ListAPITokens(ctx context.Context, p Principal) ([]APIToken, error) {
	var out []APIToken
	err := db.WithTenantTx(ctx, s.pool, p.TenantID, func(tx pgx.Tx) error {
		rows, err := authdb.New(tx).ListAPITokens(ctx, authdb.ListAPITokensParams{TenantID: p.TenantID, UserID: p.UserID})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, APIToken{ID: r.ID, Name: r.Name, Scope: r.Scope, CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, LastUsedAt: r.LastUsedAt, RevokedAt: r.RevokedAt})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("auth: list api tokens: %w", err)
	}
	return out, nil
}

// RevokeAPIToken revokes one of the caller's tokens. It stops working at once.
func (s *Service) RevokeAPIToken(ctx context.Context, p Principal, id uuid.UUID, ip netip.Addr) error {
	err := db.WithTenantTx(ctx, s.pool, p.TenantID, func(tx pgx.Tx) error {
		n, err := authdb.New(tx).RevokeAPIToken(ctx, authdb.RevokeAPITokenParams{TenantID: p.TenantID, ID: id, UserID: p.UserID, Now: ptr(s.clock.Now())})
		if err != nil {
			return fmt.Errorf("revoke: %w", err)
		}
		if n == 0 {
			return ErrAPITokenNotFound
		}
		return audit.Record(ctx, tx, audit.Entry{
			TenantID: p.TenantID, ActorUserID: &p.UserID, Action: ActionAPITokenRevoked,
			EntityType: "api_token", EntityID: id.String(), IP: ip,
		})
	})
	if errors.Is(err, ErrAPITokenNotFound) {
		return err
	}
	if err != nil {
		return fmt.Errorf("auth: revoke api token: %w", err)
	}
	return nil
}

// AuthenticateAPIToken resolves a bearer token to a principal. The role is read on every request,
// so a demoted or removed user narrows or loses its tokens at once. The principal has no session
// and no CSRF token: a bearer secret is not sent by the browser on its own.
func (s *Service) AuthenticateAPIToken(ctx context.Context, token string) (Principal, error) {
	if !validAPITokenFormat(token) {
		return Principal{}, ErrUnauthenticated
	}
	var p Principal
	var lastUsed *time.Time
	var name string
	var expires time.Time
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		// Hand-written: sqlc cannot infer the columns of a RETURNS TABLE function.
		return tx.QueryRow(ctx,
			`SELECT id, user_id, tenant_id, scope, name, expires_at, last_used_at FROM auth_lookup_api_token($1)`,
			hashToken(token),
		).Scan(&p.APITokenID, &p.UserID, &p.TenantID, &p.APITokenScope, &name, &expires, &lastUsed)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("auth: lookup api token: %w", err)
	}
	if !uncounted(ctx) {
		if ok, wait := s.tokenLimit.Reserve(p.APITokenID.String()); !ok {
			return Principal{}, &RateLimitedError{RetryAfter: wait}
		}
	}
	p.ExpiresAt = expires
	now := s.clock.Now()
	err = db.WithTenantTx(ctx, s.pool, p.TenantID, func(tx pgx.Tx) error {
		m, err := authdb.New(tx).GetMembershipAccess(ctx, authdb.GetMembershipAccessParams{TenantID: p.TenantID, UserID: p.UserID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrUnauthenticated
		}
		if err != nil {
			return fmt.Errorf("get membership: %w", err)
		}
		p.Role, p.IncidentAccess, p.SecurityAccess = m.Role, m.IncidentAccess, m.SecurityAccess
		if lastUsed == nil || now.Sub(*lastUsed) >= touchInterval {
			if err := authdb.New(tx).TouchAPIToken(ctx, authdb.TouchAPITokenParams{TenantID: p.TenantID, ID: p.APITokenID, Now: &now, StaleBefore: ptr(now.Add(-touchInterval))}); err != nil {
				// Not fatal: the token is valid, only the activity timestamp is stale.
				s.log.WarnContext(ctx, "touch api token failed", "error", err)
			}
		}
		return nil
	})
	if errors.Is(err, ErrUnauthenticated) {
		return Principal{}, err
	}
	if err != nil {
		return Principal{}, fmt.Errorf("auth: resolve role: %w", err)
	}
	return p, nil
}

func ptr[T any](v T) *T { return &v }

type uncountedKey struct{}

// WithoutTokenCount marks ctx so AuthenticateAPIToken does not count the request against the
// token's limit: for the in-process request of an MCP tool call, which the /mcp request already
// counted. Only server code can set it; a client cannot put a value in a context.
func WithoutTokenCount(ctx context.Context) context.Context {
	return context.WithValue(ctx, uncountedKey{}, true)
}

func uncounted(ctx context.Context) bool { v, _ := ctx.Value(uncountedKey{}).(bool); return v }
