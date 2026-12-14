-- +goose Up
SET LOCAL lock_timeout = '5s';

-- An invitation works only while the person who created it is active: deleting the person already
-- revokes their open links (admin_delete_user), leaving or being removed from the organization
-- revokes them in the application, and deactivating the person revokes them here.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION admin_set_user_status(p_actor uuid, p_user_id uuid, p_status text, p_audit_id uuid, p_ip inet) RETURNS TABLE(changed boolean, sessions_revoked integer)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
#variable_conflict use_column
DECLARE
    caller   text := current_setting('app.tenant_id', true);
    v_link_tenant uuid;
    v_status text;
    v_system boolean;
    v_tenant uuid;
    v_n      integer := 0;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_status IS NULL OR p_status NOT IN ('active', 'disabled') THEN
        RAISE EXCEPTION 'admin: invalid status' USING ERRCODE = 'PRA04';
    END IF;
    SELECT u.status, u.is_system_admin INTO v_status, v_system FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    -- a deleted account is gone for the panel, it cannot be enabled again
    IF NOT FOUND OR v_status = 'deleted' THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_status = p_status THEN
        RETURN QUERY SELECT false, 0;
        RETURN;
    END IF;
    IF p_status = 'disabled' AND v_system THEN
        RAISE EXCEPTION 'admin: the system admin cannot be disabled' USING ERRCODE = 'PRA07';
    END IF;
    IF p_status = 'disabled' THEN
        -- serialise the owner check per organization: without it two calls for the two owners both see the other as active
        PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id AND m.role = 'owner') ORDER BY tn.id FOR UPDATE;
    END IF;
    -- an organization must keep an active owner (the same rule as removing or demoting the last one)
    IF p_status = 'disabled' AND EXISTS (
        SELECT 1 FROM memberships AS m JOIN tenants AS t ON t.id = m.tenant_id
        WHERE m.user_id = p_user_id AND m.role = 'owner' AND t.deleted_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                          WHERE o.tenant_id = m.tenant_id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active')) THEN
        RAISE EXCEPTION 'admin: the user is the only active owner of an organization' USING ERRCODE = 'PRA35';
    END IF;
    UPDATE users SET status = p_status, updated_at = now() WHERE id = p_user_id;
    IF p_status = 'disabled' THEN
        SELECT count(*)::integer INTO v_n FROM sessions AS s WHERE s.user_id = p_user_id AND s.expires_at > now();
        PERFORM auth_revoke_user_sessions(p_user_id);
        -- links the person handed out must not outlive their access; enabling again does not bring them back
        FOR v_link_tenant IN SELECT DISTINCT i.tenant_id FROM invitations AS i
                 WHERE i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
            PERFORM set_config('app.tenant_id', v_link_tenant::text, true);
            UPDATE invitations AS i SET revoked_at = now()
            WHERE i.tenant_id = v_link_tenant AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        END LOOP;
        PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    END IF;
    v_tenant := admin_user_audit_tenant(p_user_id);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id,
                            CASE p_status WHEN 'disabled' THEN 'admin.user.disabled' ELSE 'admin.user.enabled' END,
                            'user', p_user_id::text,
                            CASE p_status WHEN 'disabled' THEN jsonb_build_object('sessionsRevoked', v_n) ELSE '{}'::jsonb END, p_ip);
    END IF;
    RETURN QUERY SELECT true, v_n;
END
$$;
-- +goose StatementEnd

-- Open links whose creator is already gone: disabled or deleted, or no longer a member of the
-- organization (the platform admin creates owner links without being one).
-- +goose StatementBegin
DO $$
DECLARE
    t uuid;
BEGIN
    FOR t IN SELECT DISTINCT i.tenant_id FROM invitations AS i WHERE i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        UPDATE invitations AS i SET revoked_at = now()
        FROM users AS u
        WHERE i.tenant_id = t AND u.id = i.created_by AND i.accepted_at IS NULL AND i.revoked_at IS NULL
          AND (u.status <> 'active'
               OR (NOT u.is_platform_admin
                   AND NOT EXISTS (SELECT 1 FROM memberships AS m WHERE m.tenant_id = t AND m.user_id = u.id)));
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true);
END
$$;
-- +goose StatementEnd
