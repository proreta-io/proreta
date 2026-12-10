-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A page can be limited to signed-in people who belong to its project (or, for an organization-level
-- page, to the organization). It excludes a password and custom domains: the session cookie exists
-- only on the installation's host.
ALTER TABLE status_pages ADD COLUMN members_only boolean DEFAULT false NOT NULL;
ALTER TABLE status_pages ADD CONSTRAINT status_pages_members_only_no_password CHECK (NOT members_only OR password_hash IS NULL);

-- project_members had no owner read policy; the definer function below runs as the owner.
CREATE POLICY owner_project_member_lookup ON project_members FOR SELECT TO proreta_owner USING (true);

-- The previous renderer selects named columns, so the extra column keeps it working during the rollout.
DROP FUNCTION status_page_snapshot(text);
-- +goose StatementBegin
CREATE FUNCTION status_page_snapshot(p_slug text) RETURNS TABLE(payload jsonb, etag text, generated_at timestamp with time zone, password_hash text, members_only boolean)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT s.payload, s.etag, s.generated_at, p.password_hash, p.members_only
    FROM status_pages AS p
    JOIN status_page_snapshots AS s ON s.tenant_id = p.tenant_id AND s.page_id = p.id AND s.slug = p.slug
    JOIN tenants AS t ON t.id = p.tenant_id
    WHERE p.slug = p_slug
      AND p.published AND p.deleted_at IS NULL
      AND t.status = 'active' AND t.deleted_at IS NULL
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION status_page_snapshot(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_snapshot(text) TO proreta_statuspage;

-- What the visitor with this session token may do on a members-only page: 'ok' for a person of the
-- page's organization (any organization role covers every project) or of its project, 'forbidden'
-- for a valid session of anyone else, 'login' for no valid session or no such members-only page.
-- +goose StatementBegin
CREATE FUNCTION status_page_member_access(p_slug text, p_token_hash bytea) RETURNS text
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT COALESCE((
        SELECT CASE
            WHEN s.user_id IS NULL THEN 'login'
            WHEN EXISTS (SELECT 1 FROM memberships AS m
                         WHERE m.tenant_id = p.tenant_id AND m.user_id = s.user_id AND m.role IS NOT NULL)
              OR (p.project_id IS NOT NULL AND EXISTS (
                         SELECT 1 FROM project_members AS pm
                         WHERE pm.tenant_id = p.tenant_id AND pm.project_id = p.project_id AND pm.user_id = s.user_id))
            THEN 'ok'
            ELSE 'forbidden' END
        FROM status_pages AS p
        JOIN tenants AS t ON t.id = p.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
        LEFT JOIN LATERAL (
            SELECT se.user_id FROM sessions AS se JOIN users AS u ON u.id = se.user_id AND u.status = 'active'
            WHERE se.token_hash = p_token_hash AND se.expires_at > now()) AS s ON true
        WHERE p.slug = p_slug AND p.published AND p.deleted_at IS NULL AND p.members_only), 'login')
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION status_page_member_access(text, bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_member_access(text, bytea) TO proreta_statuspage;

-- Defence in depth: a members-only page is never served on a customer host, whatever the domain rows say.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION status_page_domain_allowed(p_host text) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT EXISTS (
        SELECT 1
        FROM status_page_domains AS d
        JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
        JOIN tenants AS t ON t.id = d.tenant_id
        WHERE d.host = p_host
          AND d.state IN ('verified', 'active') AND d.disabled_at IS NULL AND d.released_at IS NULL
          AND p.deleted_at IS NULL AND NOT p.members_only
          AND t.status = 'active' AND t.deleted_at IS NULL)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION status_page_domain_lookup(p_host text) RETURNS TABLE(slug text)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT p.slug
    FROM status_page_domains AS d
    JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
    JOIN tenants AS t ON t.id = d.tenant_id
    WHERE d.host = p_host
      AND d.state IN ('verified', 'active') AND d.disabled_at IS NULL AND d.released_at IS NULL
      AND p.published AND p.deleted_at IS NULL AND NOT p.members_only
      AND t.status = 'active' AND t.deleted_at IS NULL
$$;
-- +goose StatementEnd
