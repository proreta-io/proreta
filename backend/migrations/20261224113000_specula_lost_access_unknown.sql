-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A monitor whose project may no longer use its Specula becomes unknown. It kept its last status
-- before, so it could show up while nothing checked it. So does a tcp monitor at an executor that
-- did not announce tcp, or tcp/probe for an expect rule. These are the conditions of claim_due_monitors. The signature of the function stays the same.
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
            WHERE a.last_seen_at IS NOT NULL AND ls.status <> 'unknown'
              AND ((m.type = 'http' AND m.config ? 'content' AND NOT ('http/content' = ANY (a.capabilities)))
                   OR (m.type = 'tcp' AND (NOT ('tcp' = ANY (a.capabilities))
                       OR (m.config ? 'expect' AND NOT ('tcp/probe' = ANY (a.capabilities))))))
            UNION
            -- A project that lost access to the Specula no longer gets checks there: its last status is old.
            SELECT ls.monitor_id, ls.location_id
            FROM specula_agents AS a
            JOIN monitor_location_state AS ls ON ls.location_id = a.location_id
            JOIN monitors AS m ON m.tenant_id = ls.tenant_id AND m.id = ls.monitor_id
            WHERE NOT a.all_projects AND ls.status <> 'unknown'
              AND NOT EXISTS (SELECT 1 FROM specula_projects AS sp WHERE sp.specula_id = a.id AND sp.project_id = m.project_id)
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

-- Whether a Specula may serve a project. The gateway asks before it stores a report: an executor that
-- was offline sends its buffer, also for a project that lost access in the meantime.
-- +goose StatementBegin
CREATE FUNCTION specula_has_project(p_tenant uuid, p_specula uuid, p_project uuid) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT EXISTS (
        SELECT 1 FROM specula_agents AS a
        WHERE a.tenant_id = p_tenant AND a.id = p_specula AND a.revoked_at IS NULL
          AND (a.all_projects OR EXISTS (
                SELECT 1 FROM specula_projects AS sp WHERE sp.specula_id = a.id AND sp.project_id = p_project)))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION specula_has_project(uuid, uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION specula_has_project(uuid, uuid, uuid) TO proreta_worker;
