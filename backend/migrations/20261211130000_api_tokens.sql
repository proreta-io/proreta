-- +goose Up
SET LOCAL lock_timeout = '5s';

-- API tokens: a credential of a machine client (script, CI, MCP) that acts as one user in one
-- organization. Only the SHA-256 of the token is stored. Removing the membership removes its tokens.
CREATE TABLE api_tokens (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    name text NOT NULL,
    scope text NOT NULL,
    token_hash bytea NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    expires_at timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at timestamptz,
    CONSTRAINT api_tokens_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT api_tokens_token_hash_key UNIQUE (token_hash),
    CONSTRAINT api_tokens_token_hash_check CHECK ((length(token_hash) = 32)),
    CONSTRAINT api_tokens_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT api_tokens_scope_check CHECK ((scope = ANY (ARRAY['read'::text, 'write'::text]))),
    CONSTRAINT api_tokens_tenant_id_user_id_fkey FOREIGN KEY (tenant_id, user_id) REFERENCES memberships(tenant_id, user_id) ON DELETE CASCADE
);

CREATE INDEX api_tokens_tenant_user_idx ON api_tokens USING btree (tenant_id, user_id);
ALTER TABLE api_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY api_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_tokens USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
CREATE POLICY owner_api_token_lookup ON api_tokens FOR SELECT TO proreta_owner USING (true);
REVOKE ALL ON api_tokens FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT ON api_tokens TO proreta_api;
GRANT UPDATE (revoked_at, last_used_at) ON api_tokens TO proreta_api;

-- The bearer carries no tenant, so the lookup runs before app.tenant_id is known, like the session
-- lookup. A revoked, expired or foreign-state token finds nothing.
-- +goose StatementBegin
CREATE FUNCTION auth_lookup_api_token(p_token_hash bytea) RETURNS TABLE(id uuid, user_id uuid, tenant_id uuid, scope text, name text, expires_at timestamp with time zone, last_used_at timestamp with time zone)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT k.id, k.user_id, k.tenant_id, k.scope, k.name, k.expires_at, k.last_used_at
    FROM api_tokens AS k
    JOIN users AS u ON u.id = k.user_id
    JOIN tenants AS t ON t.id = k.tenant_id
    WHERE k.token_hash = p_token_hash
      AND k.revoked_at IS NULL
      AND k.expires_at > now()
      AND u.status = 'active'
      AND t.status = 'active'
      AND t.deleted_at IS NULL
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_lookup_api_token(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_lookup_api_token(bytea) TO proreta_api;
