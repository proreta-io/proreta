-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Switching the organization and accepting an invitation replace the session. The old session belongs to
-- another tenant than the new one, so RLS hides it from the transaction that creates the new one: this
-- function deletes it there. It matches the session and its user, never the id alone, and returns the
-- number of rows deleted (0: the session has already ended).
-- +goose StatementBegin
CREATE FUNCTION auth_delete_session(p_session_id uuid, p_user_id uuid) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
BEGIN
    SELECT s.tenant_id INTO t FROM sessions AS s WHERE s.id = p_session_id AND s.user_id = p_user_id;
    IF NOT FOUND THEN
        RETURN 0;
    END IF;
    PERFORM set_config('app.tenant_id', t::text, true);
    DELETE FROM sessions AS s WHERE s.tenant_id = t AND s.id = p_session_id AND s.user_id = p_user_id;
    GET DIAGNOSTICS n = ROW_COUNT;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN n;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_delete_session(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_delete_session(uuid, uuid) TO proreta_api;
