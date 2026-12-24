-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Everything 1.2.0 adds to the 1.1 schema, in one migration: the Telegram channel, the audit log of the
-- platform admin, the skipped checks of a monitor, HTTP content checks and the deletion of a replaced
-- session. Expand only: the previous app version keeps working on this schema.

-- The channel type telegram: config_encrypted holds the bot token, telegram_chat_id the chat (not a
-- secret). Rows of the existing types keep their shape, so the previous version keeps working.
ALTER TABLE notification_channels
    ADD COLUMN telegram_chat_id text,
    ADD CONSTRAINT notification_channels_telegram_chat_id_check
        CHECK (telegram_chat_id ~ '^(-?[1-9][0-9]{0,15}|@[A-Za-z][A-Za-z0-9_]{3,31})$'),
    DROP CONSTRAINT notification_channels_type_check,
    ADD CONSTRAINT notification_channels_type_check
        CHECK (type IN ('slack_webhook', 'webhook', 'telegram')),
    DROP CONSTRAINT notification_channels_webhook_shape,
    ADD CONSTRAINT notification_channels_webhook_shape CHECK (
        (type = 'webhook' AND content_type IS NOT NULL AND body_template IS NOT NULL AND mention = '{}'::text[] AND telegram_chat_id IS NULL)
        OR (type = 'slack_webhook' AND content_type IS NULL AND body_template IS NULL AND telegram_chat_id IS NULL)
        OR (type = 'telegram' AND content_type IS NULL AND body_template IS NULL AND mention = '{}'::text[] AND telegram_chat_id IS NOT NULL));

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

-- The api lists the skipped checks of a monitor: it needs the slots a Specula was expected to check.
-- Read only; row level security keeps it to the caller's tenant.
GRANT SELECT ON monitor_schedule_epochs TO proreta_api;

-- An http monitor with a content rule (config key content) is handed only to a Specula that announced
-- the capability http/content, and is unknown at one that did not. The bodies of the three functions
-- change; their arguments, results, owner and grants do not, so the previous version keeps working
-- during the rollout.

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION claim_due_monitors(n integer, p_location text) RETURNS TABLE(tenant_id uuid, monitor_id uuid, location_id uuid, lease_token uuid, lease_until timestamp with time zone, url text, expected_status text, failure_threshold integer, interval_seconds integer, timeout_seconds integer, next_run_at timestamp with time zone, method text, request text, monitor_type text, host text, port integer)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    WITH due AS (
        SELECT s.monitor_id, s.location_id
        FROM monitor_location_state AS s
        JOIN monitors AS m ON m.tenant_id = s.tenant_id AND m.id = s.monitor_id
        JOIN tenants AS t ON t.id = s.tenant_id
        JOIN probe_locations AS l ON l.id = s.location_id
        WHERE l.code = p_location
          AND l.status = 'active'
          AND t.status = 'active'
          AND t.deleted_at IS NULL
          AND s.next_run_at <= now()
          AND (s.lease_token IS NULL OR s.lease_until <= now())
          AND m.type IN ('http', 'tcp')
          AND NOT m.paused
          AND m.deleted_at IS NULL
          AND (l.kind = 'platform' OR EXISTS (
                SELECT 1 FROM specula_agents AS a
                WHERE a.location_id = l.id AND a.tenant_id = s.tenant_id AND a.revoked_at IS NULL
                  AND NOT ('schedule/1' = ANY (a.capabilities))
                  AND ((m.type = 'http' AND (NOT (m.config ? 'content') OR 'http/content' = ANY (a.capabilities)))
                       OR (m.type = 'tcp' AND 'tcp' = ANY (a.capabilities)
                       AND (NOT (m.config ? 'expect') OR 'tcp/probe' = ANY (a.capabilities))))
                  AND (a.all_projects OR EXISTS (
                        SELECT 1 FROM specula_projects AS sp
                        WHERE sp.specula_id = a.id AND sp.project_id = m.project_id))))
        ORDER BY s.next_run_at
        LIMIT least(greatest(n, 0), 1000)
        FOR UPDATE OF s SKIP LOCKED
    )
    UPDATE monitor_location_state AS s
    SET lease_token = gen_random_uuid(),
        lease_until = now() + interval '30 seconds'
    FROM due, monitors AS m
    WHERE s.monitor_id = due.monitor_id AND s.location_id = due.location_id
      AND m.tenant_id = s.tenant_id AND m.id = s.monitor_id
    RETURNING s.tenant_id, s.monitor_id, s.location_id, s.lease_token, s.lease_until,
              COALESCE(m.config ->> 'url', ''), COALESCE(m.config ->> 'expectedStatus', '2xx'),
              m.failure_threshold, m.interval_seconds, m.timeout_seconds, s.next_run_at,
              COALESCE(m.config ->> 'method', 'GET'), COALESCE(m.config ->> 'request', ''),
              m.type, COALESCE(m.config ->> 'host', ''), COALESCE((m.config ->> 'port')::integer, 0)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION specula_schedule(p_tenant uuid, p_specula uuid) RETURNS TABLE(monitor_id uuid, epoch integer, anchor bigint, interval_seconds integer, timeout_seconds integer, monitor_type text, url text, expected_status text, method text, request text, host text, port integer)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT e.monitor_id, e.epoch, e.anchor, e.interval_seconds, m.timeout_seconds, m.type,
           COALESCE(m.config ->> 'url', ''), COALESCE(m.config ->> 'expectedStatus', '2xx'),
           COALESCE(m.config ->> 'method', 'GET'), COALESCE(m.config ->> 'request', ''),
           COALESCE(m.config ->> 'host', ''), COALESCE((m.config ->> 'port')::integer, 0)
    FROM specula_agents AS a
    JOIN tenants AS t ON t.id = a.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
    JOIN probe_locations AS l ON l.id = a.location_id AND l.status = 'active'
    JOIN monitor_schedule_epochs AS e ON e.tenant_id = a.tenant_id AND e.location_id = a.location_id AND e.active_until IS NULL
    JOIN monitors AS m ON m.tenant_id = e.tenant_id AND m.id = e.monitor_id
    WHERE a.tenant_id = p_tenant AND a.id = p_specula AND a.revoked_at IS NULL
      AND m.type IN ('http', 'tcp') AND NOT m.paused AND m.deleted_at IS NULL
      -- A monitor with a rule about the answer goes only to an executor that can check it: an older
      -- one would report a plain connect, or a matching status, as a pass.
      AND (m.type = 'http' OR NOT (m.config ? 'expect') OR 'tcp/probe' = ANY (a.capabilities))
      AND (m.type = 'tcp' OR NOT (m.config ? 'content') OR 'http/content' = ANY (a.capabilities))
      AND (a.all_projects OR EXISTS (
            SELECT 1 FROM specula_projects AS sp WHERE sp.specula_id = a.id AND sp.project_id = m.project_id))
    ORDER BY e.monitor_id
    LIMIT 5001
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION specula_mark_unreachable(p_after interval DEFAULT '00:03:00'::interval) RETURNS integer
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    WITH gone AS (
        SELECT a.location_id
        FROM specula_agents AS a
        WHERE a.revoked_at IS NOT NULL OR a.last_seen_at < now() - p_after
    ), flagged AS (
        UPDATE monitor_location_state AS s
        SET status = 'unknown', consecutive_failures = 0
        FROM (
            SELECT ls.monitor_id, ls.location_id
            FROM monitor_location_state AS ls
            JOIN gone ON gone.location_id = ls.location_id
            UNION
            -- An executor that was downgraded no longer gets the monitor: its last status is old.
            SELECT ls.monitor_id, ls.location_id
            FROM specula_agents AS a
            JOIN monitor_location_state AS ls ON ls.location_id = a.location_id
            JOIN monitors AS m ON m.tenant_id = ls.tenant_id AND m.id = ls.monitor_id
            WHERE a.last_seen_at IS NOT NULL AND NOT ('http/content' = ANY (a.capabilities))
              AND ls.status <> 'unknown' AND m.type = 'http' AND m.config ? 'content'
        ) AS stale
        WHERE s.monitor_id = stale.monitor_id AND s.location_id = stale.location_id AND s.status <> 'unknown'
        RETURNING s.tenant_id, s.monitor_id
    ), changed AS (
        UPDATE monitor_state AS m
        SET status = 'unknown', status_changed_at = now()
        FROM flagged
        WHERE m.tenant_id = flagged.tenant_id AND m.monitor_id = flagged.monitor_id AND m.status <> 'unknown'
        RETURNING 1
    )
    SELECT count(*)::integer FROM changed
$$;
-- +goose StatementEnd

-- Whether a Specula announced a capability in its latest hello. The gateway asks before it stores a
-- report for a monitor that needs one: a downgraded executor may still run a cached schedule.
-- +goose StatementBegin
CREATE FUNCTION specula_has_capability(p_tenant uuid, p_specula uuid, p_capability text) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT EXISTS (
        SELECT 1 FROM specula_agents AS a
        WHERE a.tenant_id = p_tenant AND a.id = p_specula AND a.revoked_at IS NULL
          AND p_capability = ANY (a.capabilities))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION specula_has_capability(uuid,uuid,text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION specula_has_capability(uuid,uuid,text) TO proreta_worker;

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
