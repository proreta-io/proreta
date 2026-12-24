-- +goose Up
SET LOCAL lock_timeout = '5s';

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
