-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Revokes the open invitation links a user created, in every organization. Used when a changed
-- PRORETA_ADMIN_LOGIN disables the previous admin: their links must not outlive their access,
-- the same rule as disabling a user in the admin panel. Returns the number of links revoked.
-- +goose StatementBegin
CREATE FUNCTION auth_revoke_user_invitations(p_user_id uuid) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
    total  integer := 0;
BEGIN
    FOR t IN SELECT DISTINCT i.tenant_id FROM invitations AS i
             WHERE i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        UPDATE invitations AS i SET revoked_at = now()
        WHERE i.tenant_id = t AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN total;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_revoke_user_invitations(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_revoke_user_invitations(uuid) TO proreta_api;
