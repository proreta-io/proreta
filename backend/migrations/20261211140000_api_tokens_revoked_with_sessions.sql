-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A password change or reset, a deactivation and a deletion end the user's sessions; they now end
-- the user's API tokens too, so a leaked token does not outlive the password that was changed.
-- The return value is still the number of sessions removed.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION auth_revoke_user_sessions(p_user_id uuid) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
    total  integer := 0;
BEGIN
    FOR t IN SELECT s.tenant_id FROM sessions AS s WHERE s.user_id = p_user_id
             UNION SELECT k.tenant_id FROM api_tokens AS k WHERE k.user_id = p_user_id AND k.revoked_at IS NULL LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        DELETE FROM sessions AS s WHERE s.tenant_id = t AND s.user_id = p_user_id;
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
        UPDATE api_tokens AS k SET revoked_at = now() WHERE k.tenant_id = t AND k.user_id = p_user_id AND k.revoked_at IS NULL;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN total;
END
$$;
-- +goose StatementEnd
