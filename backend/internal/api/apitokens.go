package api

import (
	"context"

	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
)

func toAPIToken(t auth.APIToken) gen.ApiToken {
	return gen.ApiToken{
		Id: t.ID, Name: t.Name, Scope: gen.ApiTokenScope(t.Scope),
		CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt, LastUsedAt: t.LastUsedAt, RevokedAt: t.RevokedAt,
	}
}

func (s *server) ListAPITokens(ctx context.Context, _ gen.ListAPITokensRequestObject) (gen.ListAPITokensResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.auth.ListAPITokens(ctx, p)
	if err != nil {
		return nil, err
	}
	out := gen.ListAPITokens200JSONResponse{Items: make([]gen.ApiToken, len(list))}
	for i, t := range list {
		out.Items[i] = toAPIToken(t)
	}
	return out, nil
}

func (s *server) CreateAPIToken(ctx context.Context, req gen.CreateAPITokenRequestObject) (gen.CreateAPITokenResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	in := auth.CreateAPITokenInput{Name: req.Body.Name, Scope: string(req.Body.Scope), IP: httpx.ClientIP(httpRequest(ctx), s.cfg.TrustedProxyHops)}
	if req.Body.ExpiresInDays != nil {
		in.ExpiresInDays = *req.Body.ExpiresInDays
	}
	secret, t, err := s.auth.CreateAPIToken(ctx, p, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateAPIToken201JSONResponse{Token: secret, ApiToken: toAPIToken(t)}, nil
}

func (s *server) RevokeAPIToken(ctx context.Context, req gen.RevokeAPITokenRequestObject) (gen.RevokeAPITokenResponseObject, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.auth.RevokeAPIToken(ctx, p, req.TokenId, httpx.ClientIP(httpRequest(ctx), s.cfg.TrustedProxyHops)); err != nil {
		return nil, err
	}
	return gen.RevokeAPIToken204Response{}, nil
}
