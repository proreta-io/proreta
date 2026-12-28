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

-- Only the rows of channels that answered 429, so it stays small.
CREATE INDEX notification_deliveries_rate_limited_idx ON notification_deliveries USING btree (channel_id, next_attempt_at) WHERE (last_error = 'rate_limited'::text);

-- One pass over the open rows. The time of the earlier form grew with the square of the backlog.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION claim_deliveries(n integer) RETURNS TABLE(id uuid, tenant_id uuid, kind text, monitor_id uuid, incident_id uuid, channel_id uuid, payload jsonb, attempts integer, created_at timestamp with time zone, claim_token uuid, specula_id uuid)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    UPDATE notification_deliveries AS d
    SET status = CASE WHEN d.attempts + 1 >= 5 THEN 'failed' ELSE 'pending' END,
        attempts = d.attempts + 1,
        last_error = 'lease_expired',
        lease_until = NULL,
        claim_token = NULL
    WHERE d.id IN (
        SELECT e.id FROM notification_deliveries AS e
        WHERE e.status = 'in_progress' AND e.lease_until <= now()
        FOR UPDATE SKIP LOCKED
    );

    UPDATE notification_deliveries AS d
    SET status = 'failed', last_error = 'tenant_deleted'
    WHERE d.id IN (
        SELECT e.id FROM notification_deliveries AS e
        JOIN tenants AS t ON t.id = e.tenant_id
        WHERE e.status = 'pending' AND t.deleted_at IS NOT NULL
        FOR UPDATE OF e SKIP LOCKED
    );

    WITH heads AS (
        -- The oldest open delivery of each subject and channel: a newer one waits for it.
        SELECT DISTINCT ON (o.monitor_id, o.specula_id, o.channel_id)
               o.id, o.tenant_id, o.channel_id, o.status, o.next_attempt_at, o.created_at
        FROM notification_deliveries AS o
        WHERE o.status IN ('pending', 'in_progress')
        ORDER BY o.monitor_id, o.specula_id, o.channel_id, o.created_at, o.id
    ), eligible AS (
        SELECT d.id, d.created_at,
               row_number() OVER (PARTITION BY d.channel_id ORDER BY d.created_at, d.id) AS rn
        FROM heads AS d
        WHERE d.status = 'pending'
          AND d.next_attempt_at <= now()
          AND EXISTS (
              SELECT 1 FROM tenants AS t
              WHERE t.id = d.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
          )
          AND NOT EXISTS (
              SELECT 1 FROM notification_deliveries AS p
              WHERE p.channel_id = d.channel_id AND p.status = 'in_progress'
          )
          -- A 429 is about the channel, not about one message: the others wait too.
          AND NOT EXISTS (
              SELECT 1 FROM notification_deliveries AS r
              WHERE r.channel_id = d.channel_id AND r.last_error = 'rate_limited' AND r.next_attempt_at > now()
          )
    ), picked AS (
        SELECT e.id FROM eligible AS e
        WHERE e.rn <= 2
        ORDER BY e.created_at, e.id
        LIMIT least(greatest(n, 0), 100)
    ), ready AS (
        -- Locked after picking; a row another claimer took meanwhile is skipped or no longer pending.
        SELECT d.id
        FROM notification_deliveries AS d
        JOIN picked ON picked.id = d.id
        WHERE d.status = 'pending'
        FOR UPDATE OF d SKIP LOCKED
    )
    UPDATE notification_deliveries AS d
    SET status = 'in_progress',
        lease_until = now() + interval '2 minutes',
        claim_token = gen_random_uuid()
    FROM ready
    WHERE d.id = ready.id
    RETURNING d.id, d.tenant_id, d.kind, d.monitor_id, d.incident_id, d.channel_id, d.payload, d.attempts, d.created_at,
              d.claim_token, d.specula_id
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION finish_delivery(p_id uuid, p_token uuid, p_status text, p_error text, p_retry_at timestamp with time zone) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_expired boolean;
BEGIN
    IF p_status IS NULL OR p_status NOT IN ('sent', 'failed', 'pending', 'throttled') THEN
        RAISE EXCEPTION 'finish_delivery: invalid status' USING ERRCODE = '22023';
    END IF;
    IF p_status IN ('pending', 'throttled') AND p_retry_at IS NULL THEN
        RAISE EXCEPTION 'finish_delivery: retry_at is required for pending' USING ERRCODE = '22023';
    END IF;
    -- The next reminder follows a failed one. Any other message is the only one of its kind.
    SELECT d.created_at < now() - CASE WHEN d.kind = 'reminder' THEN interval '1 hour' ELSE interval '24 hours' END
    INTO v_expired FROM notification_deliveries AS d WHERE d.id = p_id;
    UPDATE notification_deliveries AS d
    SET status = CASE
            WHEN p_status = 'throttled' THEN CASE WHEN v_expired THEN 'failed' ELSE 'pending' END
            ELSE p_status
        END,
        attempts = d.attempts + CASE WHEN p_status = 'throttled' AND NOT v_expired THEN 0 ELSE 1 END,
        lease_until = NULL,
        claim_token = NULL,
        last_error = CASE WHEN p_status = 'sent' THEN NULL ELSE left(p_error, 500) END,
        sent_at = CASE WHEN p_status = 'sent' THEN now() END,
        next_attempt_at = CASE WHEN p_status IN ('pending', 'throttled') THEN p_retry_at ELSE d.next_attempt_at END
    WHERE d.id = p_id AND d.status = 'in_progress' AND d.claim_token = p_token;
    RETURN FOUND;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION enqueue_incident_reminders(p_limit integer) RETURNS integer
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT pg_advisory_xact_lock(hashtext('proreta.enqueue_incident_reminders'));

    WITH due AS (
        SELECT i.tenant_id, i.id AS incident_id, i.monitor_id, i.started_at, c.id AS channel_id, m.name AS monitor_name
        FROM incidents AS i
        JOIN tenants AS t ON t.id = i.tenant_id
        JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
        JOIN notification_channels AS c ON c.tenant_id = i.tenant_id
        WHERE i.resolved_at IS NULL AND i.merged_into_id IS NULL
          AND t.status = 'active' AND t.deleted_at IS NULL
          AND m.notifications_enabled AND NOT m.paused AND m.deleted_at IS NULL
          AND c.deleted_at IS NULL AND c.status = 'active' AND c.reminder_minutes > 0
          AND 'down' = ANY (c.events)
          AND (
              (EXISTS (SELECT 1 FROM monitor_channels AS mc
                       WHERE mc.tenant_id = i.tenant_id AND mc.monitor_id = m.id AND mc.channel_id = c.id)
               AND (c.project_id IS NULL OR c.project_id = m.project_id))
              OR (NOT EXISTS (SELECT 1 FROM monitor_channels AS mc
                              JOIN notification_channels AS c2 ON c2.tenant_id = mc.tenant_id AND c2.id = mc.channel_id
                              WHERE mc.tenant_id = i.tenant_id AND mc.monitor_id = m.id
                                AND (c2.project_id IS NULL OR c2.project_id = m.project_id))
                  AND c.project_id = m.project_id)
          )
          AND EXISTS (SELECT 1 FROM notification_deliveries AS d
                      WHERE d.incident_id = i.id AND d.channel_id = c.id AND d.kind = 'opened' AND d.status <> 'failed')
          AND (SELECT max(d.created_at) FROM notification_deliveries AS d
               WHERE d.incident_id = i.id AND d.channel_id = c.id AND d.kind IN ('opened', 'reminder'))
              <= now() - make_interval(mins => c.reminder_minutes)
          -- A message still waits: more reminders would only pile up behind it.
          AND NOT EXISTS (SELECT 1 FROM notification_deliveries AS d
                          WHERE d.incident_id = i.id AND d.channel_id = c.id AND d.status IN ('pending', 'in_progress'))
        ORDER BY i.started_at, i.id, c.id
        LIMIT least(greatest(p_limit, 0), 1000)
    ),
    queued AS (
        INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, incident_id, channel_id, payload)
        SELECT uuidv7_now(),
               due.tenant_id, 'reminder', due.monitor_id, due.incident_id, due.channel_id,
               jsonb_build_object(
                   'monitorId', due.monitor_id,
                   'monitorName', due.monitor_name,
                   'incidentId', due.incident_id,
                   'startedAt', due.started_at,
                   'durationSeconds', greatest(floor(extract(epoch FROM now() - due.started_at)), 0)::bigint
               )
        FROM due
        RETURNING 1
    )
    SELECT count(*)::integer FROM queued
$$;
-- +goose StatementEnd

-- When the monitor of an automatic incident was up between a recovery and the failure that reopened
-- the incident: the status page does not count that time as down. The rows are paired in the order
-- they were written (the ids are UUIDv7), because results of several locations can arrive out of order.
-- +goose StatementBegin
CREATE FUNCTION status_page_incident_recoveries(p_incident_ids uuid[]) RETURNS TABLE(incident_id uuid, up_from timestamptz, up_until timestamptz)
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incident_recoveries: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT p.incident_id, p.previous, p.at
    FROM (
        SELECT e.incident_id, e.kind, e.at, e.id,
               lag(e.at) OVER (PARTITION BY e.incident_id ORDER BY e.id) AS previous
        FROM incident_events AS e
        WHERE e.tenant_id = v_tenant AND e.incident_id = ANY (p_incident_ids) AND e.kind IN ('resolved', 'reopened')
    ) AS p
    WHERE p.kind = 'reopened' AND p.previous < p.at
    ORDER BY p.incident_id, p.at, p.id;
END
$$;
-- +goose StatementEnd
ALTER FUNCTION status_page_incident_recoveries(uuid[]) OWNER TO proreta_owner;
REVOKE ALL ON FUNCTION status_page_incident_recoveries(uuid[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_incident_recoveries(uuid[]) TO proreta_api, proreta_worker;
