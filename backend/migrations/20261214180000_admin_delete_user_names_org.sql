-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The refusal to delete the only active owner names the organizations (DETAIL, read by the API),
-- so the admin knows where to make another member an owner. The rest of the body is unchanged.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION admin_delete_user(p_actor uuid, p_user_id uuid, p_audit_id uuid, p_ip inet) RETURNS TABLE(changed boolean, sessions_revoked integer, memberships_removed integer, identities_removed integer)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
#variable_conflict use_column
DECLARE
    caller   text := current_setting('app.tenant_id', true);
    v_status text;
    v_admin  boolean;
    v_system boolean;
    v_tenant uuid;
    t        uuid;
    n        integer;
    v_sessions   integer;
    v_members    integer := 0;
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
    PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.user.deleted', 'user', p_user_id::text,
                        jsonb_build_object('sessionsRevoked', v_sessions, 'membershipsRemoved', v_members, 'identitiesRemoved', v_identities), p_ip);
    RETURN QUERY SELECT true, v_sessions, v_members, v_identities;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin_delete_user(uuid,uuid,uuid,inet) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin_delete_user(uuid,uuid,uuid,inet) TO proreta_api;
