-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Erases a person and keeps the row as a tombstone. Internal: it checks nothing, so only the
-- functions that check their caller (admin_delete_user, auth_delete_account) may run it.
-- +goose StatementBegin
CREATE FUNCTION auth_erase_user(p_user_id uuid) RETURNS TABLE(sessions_revoked integer, memberships_removed integer, identities_removed integer)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
#variable_conflict use_column
DECLARE
    caller       text := current_setting('app.tenant_id', true);
    t            uuid;
    n            integer;
    v_sessions   integer;
    v_members    integer := 0;
    v_identities integer;
BEGIN
    SELECT count(*)::integer INTO v_sessions FROM sessions AS s WHERE s.user_id = p_user_id AND s.expires_at > now();
    PERFORM auth_revoke_user_sessions(p_user_id);
    -- tenant tables are row-level secured: one tenant at a time, deleted organizations included
    FOR t IN SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id
             UNION SELECT i.tenant_id FROM invitations AS i WHERE i.accepted_by = p_user_id OR i.created_by = p_user_id LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        DELETE FROM project_members AS pm WHERE pm.tenant_id = t AND pm.user_id = p_user_id;
        -- the label and the address hash of an accepted invitation name a person
        UPDATE invitations AS i SET label = '', email_hash = NULL WHERE i.tenant_id = t AND i.accepted_by = p_user_id AND (i.label <> '' OR i.email_hash IS NOT NULL);
        -- links the person handed out must not outlive the person
        UPDATE invitations AS i SET revoked_at = now() WHERE i.tenant_id = t AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        DELETE FROM memberships AS m WHERE m.tenant_id = t AND m.user_id = p_user_id;
        GET DIAGNOSTICS n = ROW_COUNT;
        v_members := v_members + n;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    DELETE FROM auth_identities AS ai WHERE ai.user_id = p_user_id;
    GET DIAGNOSTICS v_identities = ROW_COUNT;
    DELETE FROM email_verifications AS ev WHERE ev.user_id = p_user_id;
    DELETE FROM password_resets AS pr WHERE pr.user_id = p_user_id;
    UPDATE users
    SET email = 'deleted-' || p_user_id::text || '@deleted.invalid', display_name = '', password_hash = NULL,
        configured_password_hash = NULL, email_verified_at = NULL, password_changed_at = NULL, password_must_change = false,
        status = 'deleted', deleted_at = now(), updated_at = now()
    WHERE id = p_user_id;
    RETURN QUERY SELECT v_sessions, v_members, v_identities;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_erase_user(uuid) FROM PUBLIC;

-- The behaviour does not change: the erasure moved to auth_erase_user.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION admin_delete_user(p_actor uuid, p_user_id uuid, p_audit_id uuid, p_ip inet) RETURNS TABLE(changed boolean, sessions_revoked integer, memberships_removed integer, identities_removed integer)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
#variable_conflict use_column
DECLARE
    v_status text;
    v_admin  boolean;
    v_system boolean;
    v_tenant uuid;
    v_sessions   integer;
    v_members    integer;
    v_identities integer;
    v_orgs       text;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT u.status, u.is_platform_admin, u.is_system_admin INTO v_status, v_admin, v_system
    FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_status = 'deleted' THEN
        RETURN QUERY SELECT false, 0, 0, 0;
        RETURN;
    END IF;
    IF v_system THEN
        RAISE EXCEPTION 'admin: the system admin cannot be deleted' USING ERRCODE = 'PRA07';
    END IF;
    -- also covers deleting oneself: the actor is a platform admin
    IF v_admin THEN
        RAISE EXCEPTION 'admin: revoke platform admin before deleting the user' USING ERRCODE = 'PRA36';
    END IF;
    -- serialise the owner check per organization: without it two calls for the two owners both see the other as active
    PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id AND m.role = 'owner') ORDER BY tn.id FOR UPDATE;
    -- an organization must keep an active owner (the predicate of admin_set_user_status)
    SELECT string_agg(tn.name, ', ' ORDER BY tn.name) INTO v_orgs
    FROM memberships AS m JOIN tenants AS tn ON tn.id = m.tenant_id
    WHERE m.user_id = p_user_id AND m.role = 'owner' AND tn.deleted_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                      WHERE o.tenant_id = m.tenant_id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active');
    IF v_orgs IS NOT NULL THEN
        RAISE EXCEPTION 'admin: the user is the only active owner of %', v_orgs USING ERRCODE = 'PRA35', DETAIL = v_orgs;
    END IF;
    -- the audit tenant is read while the memberships still exist
    v_tenant := admin_user_audit_tenant(p_user_id);
    SELECT e.sessions_revoked, e.memberships_removed, e.identities_removed INTO v_sessions, v_members, v_identities FROM auth_erase_user(p_user_id) AS e;
    PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.user.deleted', 'user', p_user_id::text,
                        jsonb_build_object('sessionsRevoked', v_sessions, 'membershipsRemoved', v_members, 'identitiesRemoved', v_identities), p_ip);
    RETURN QUERY SELECT true, v_sessions, v_members, v_identities;
END
$$;
-- +goose StatementEnd

-- What the deletion of an account means for the organizations the person owns alone. needs_owner:
-- other people belong to it (with an organization role or only through projects), or it is the
-- default organization, so it stops the deletion. Otherwise the organization goes with the account.
-- Organizations that the deletion does not affect are not listed.
-- +goose StatementBegin
CREATE FUNCTION auth_account_deletion(p_user_id uuid) RETURNS TABLE(tenant_id uuid, name text, needs_owner boolean)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT t.id, t.name,
           t.slug = 'default' OR EXISTS (SELECT 1 FROM memberships AS o WHERE o.tenant_id = t.id AND o.user_id <> p_user_id)
    FROM memberships AS m
    JOIN tenants AS t ON t.id = m.tenant_id
    WHERE m.user_id = p_user_id AND m.role = 'owner' AND t.deleted_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                      WHERE o.tenant_id = t.id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active')
    ORDER BY lower(t.name), t.id
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_account_deletion(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_account_deletion(uuid) TO proreta_api;

-- A signed-in person deletes their own account. p_confirmed names the organizations the person
-- agreed to delete: one that would go and is not in it stops the deletion.
-- +goose StatementBegin
CREATE FUNCTION auth_delete_account(p_user_id uuid, p_session_id uuid, p_confirmed uuid[], p_ip inet) RETURNS void
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    caller   text := current_setting('app.tenant_id', true);
    v_status text;
    v_admin  boolean;
    v_system boolean;
    v_orgs   text;
    v_org    record;
BEGIN
    SELECT u.status, u.is_platform_admin, u.is_system_admin INTO v_status, v_admin, v_system
    FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    -- a join or a removal in any of the organizations finishes first and is seen, or waits
    PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id) ORDER BY tn.id FOR UPDATE;
    IF v_status IS DISTINCT FROM 'active' OR NOT EXISTS (
        SELECT 1 FROM sessions AS s
        WHERE s.id = p_session_id AND s.user_id = p_user_id AND s.tenant_id = NULLIF(caller, '')::uuid AND s.expires_at > now()
    ) THEN
        RAISE EXCEPTION 'auth_delete_account: no live session of an active user' USING ERRCODE = 'PRU01';
    END IF;
    IF v_system THEN
        RAISE EXCEPTION 'auth_delete_account: the system admin cannot be deleted' USING ERRCODE = 'PRU02';
    END IF;
    IF v_admin THEN
        RAISE EXCEPTION 'auth_delete_account: a platform admin cannot be deleted' USING ERRCODE = 'PRU03';
    END IF;
    SELECT string_agg(d.name, ', ') INTO v_orgs FROM auth_account_deletion(p_user_id) AS d WHERE d.needs_owner;
    IF v_orgs IS NOT NULL THEN
        RAISE EXCEPTION 'auth_delete_account: the user is the only active owner of %', v_orgs USING ERRCODE = 'PRU04', DETAIL = v_orgs;
    END IF;
    SELECT string_agg(d.name, ', ') INTO v_orgs FROM auth_account_deletion(p_user_id) AS d
    WHERE d.tenant_id <> ALL (COALESCE(p_confirmed, '{}'));
    IF v_orgs IS NOT NULL THEN
        RAISE EXCEPTION 'auth_delete_account: not confirmed: %', v_orgs USING ERRCODE = 'PRU05', DETAIL = v_orgs;
    END IF;
    FOR v_org IN SELECT m.tenant_id AS id, m.tenant_id IN (SELECT d.tenant_id FROM auth_account_deletion(p_user_id) AS d) AS goes
                 FROM memberships AS m JOIN tenants AS tn ON tn.id = m.tenant_id
                 WHERE m.user_id = p_user_id AND tn.deleted_at IS NULL LOOP
        IF v_org.goes THEN
            PERFORM set_config('app.tenant_id', v_org.id::text, true);
            PERFORM org_delete_tenant(p_user_id, uuidv7_now(), p_ip);
        ELSE
            PERFORM admin_audit(v_org.id, p_user_id, uuidv7_now(), 'user.deleted', 'user', p_user_id::text, '{}'::jsonb, p_ip);
        END IF;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    PERFORM auth_erase_user(p_user_id);
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_delete_account(uuid,uuid,uuid[],inet) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_delete_account(uuid,uuid,uuid[],inet) TO proreta_api;
