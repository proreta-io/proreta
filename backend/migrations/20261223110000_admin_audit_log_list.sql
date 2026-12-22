-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The platform admin reads the audit log of every organization through admin_audit_log_list only:
-- the runtime roles keep INSERT and nothing else, so the log stays append-only and unreadable to them.
CREATE POLICY owner_audit_read ON audit_log FOR SELECT TO proreta_owner USING (true);

-- One keyset page, newest first, after (p_before_at, p_before_id). A filter that is NULL matches
-- everything; p_action ending with a dot matches every action that starts with it. The login of a
-- deleted account is a placeholder, so it is NULL here and actor_deleted is set.
-- force_custom_plan: a generic plan could not use the indexes for the optional filters.
-- +goose StatementBegin
CREATE FUNCTION admin_audit_log_list(p_actor uuid, p_tenant_id uuid, p_action text, p_entity_type text, p_entity_id text, p_actor_user_id uuid, p_from timestamp with time zone, p_to timestamp with time zone, p_before_at timestamp with time zone, p_before_id uuid, p_limit integer) RETURNS TABLE(id uuid, created_at timestamp with time zone, organization_id uuid, organization_slug text, organization_name text, actor_user_id uuid, actor_login text, actor_display_name text, actor_deleted boolean, action text, entity_type text, entity_id text, ip inet, metadata jsonb)
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    SET plan_cache_mode TO 'force_custom_plan'
    AS $$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY
    SELECT a.id, a.created_at, a.tenant_id, t.slug, t.name, a.actor_user_id,
           CASE WHEN u.status <> 'deleted' THEN u.email::text END,
           CASE WHEN u.status <> 'deleted' THEN u.display_name END,
           COALESCE(u.status = 'deleted', false),
           a.action, a.entity_type, a.entity_id, a.ip, a.metadata
    FROM audit_log AS a
    JOIN tenants AS t ON t.id = a.tenant_id
    LEFT JOIN users AS u ON u.id = a.actor_user_id
    WHERE (p_tenant_id IS NULL OR a.tenant_id = p_tenant_id)
      AND (p_action IS NULL OR a.action = p_action OR (right(p_action, 1) = '.' AND starts_with(a.action, p_action)))
      AND (p_entity_type IS NULL OR a.entity_type = p_entity_type)
      AND (p_entity_id IS NULL OR a.entity_id = p_entity_id)
      AND (p_actor_user_id IS NULL OR a.actor_user_id = p_actor_user_id)
      AND (p_from IS NULL OR a.created_at >= p_from)
      AND (p_to IS NULL OR a.created_at < p_to)
      AND (p_before_at IS NULL OR (a.created_at, a.id) < (p_before_at, p_before_id))
    ORDER BY a.created_at DESC, a.id DESC
    LIMIT least(greatest(COALESCE(p_limit, 101), 1), 201);
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin_audit_log_list(uuid,uuid,text,text,text,uuid,timestamptz,timestamptz,timestamptz,uuid,integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin_audit_log_list(uuid,uuid,text,text,text,uuid,timestamptz,timestamptz,timestamptz,uuid,integer) TO proreta_api;
