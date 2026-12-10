-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Incident management, part two: notifications of manual and security incidents through the
-- outbox, and their publication on status pages. Expand only: the previous app version neither
-- writes nor reads anything added here.

-- ---------------------------------------------------------------------------------------------
-- Channels: incident events and the restricted flag
-- ---------------------------------------------------------------------------------------------

-- A restricted (security) incident is sent only to channels marked for it; the other subscribed
-- channels of the project never hear of it.
ALTER TABLE notification_channels ADD COLUMN allow_restricted boolean DEFAULT false NOT NULL;

ALTER TABLE notification_channels
    DROP CONSTRAINT notification_channels_events_check,
    ADD CONSTRAINT notification_channels_events_check CHECK ((cardinality(events) BETWEEN 1 AND 8) AND (events <@ ARRAY['down', 'recovered',
        'tls_expiring', 'agent_offline', 'agent_online', 'incident_opened', 'incident_updated', 'incident_resolved']));

-- ---------------------------------------------------------------------------------------------
-- Outbox: incident deliveries have neither a monitor nor a Specula
-- ---------------------------------------------------------------------------------------------

ALTER TABLE notification_deliveries
    DROP CONSTRAINT notification_deliveries_kind_check,
    ADD CONSTRAINT notification_deliveries_kind_check CHECK (kind = ANY (ARRAY['opened', 'resolved', 'tls_expiring', 'reminder', 'agent_offline',
        'agent_online', 'incident_opened', 'incident_updated', 'incident_resolved'])),
    DROP CONSTRAINT notification_deliveries_subject_check,
    ADD CONSTRAINT notification_deliveries_subject_check CHECK (CASE
        WHEN kind = ANY (ARRAY['incident_opened', 'incident_updated', 'incident_resolved'])
            THEN monitor_id IS NULL AND specula_id IS NULL AND incident_id IS NOT NULL
        ELSE ((kind = ANY (ARRAY['agent_offline', 'agent_online'])) = (specula_id IS NOT NULL)) AND ((specula_id IS NOT NULL) <> (monitor_id IS NOT NULL))
    END);

-- The api writes the deliveries of a manual incident in the transaction that changes it.
GRANT INSERT ON notification_deliveries TO proreta_api;

-- ---------------------------------------------------------------------------------------------
-- Status pages: what a published manual or security incident shows
-- ---------------------------------------------------------------------------------------------

-- The snapshot builder (api and jobs) reads published incidents only through these two functions,
-- which return public fields alone: the public title, status and times, the linked monitors (to
-- name components of the page), the published postmortem's public text and the public updates.
-- Internal titles, summaries, notes and restricted details never leave the incidents tables.
-- +goose StatementBegin
CREATE FUNCTION status_page_incidents(p_page_id uuid, p_since timestamptz)
    RETURNS TABLE(incident_id uuid, public_title text, status text, started_at timestamptz, resolved_at timestamptz, monitor_ids uuid[], postmortem text)
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incidents: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT i.id, i.public_title, i.status, i.started_at, i.resolved_at,
           COALESCE((SELECT array_agg(im.monitor_id ORDER BY im.monitor_id) FROM incident_monitors AS im
                     WHERE im.tenant_id = i.tenant_id AND im.incident_id = i.id), '{}'::uuid[]),
           (SELECT pm.public_body_md FROM postmortems AS pm
            WHERE pm.tenant_id = i.tenant_id AND pm.incident_id = i.id AND pm.status = 'published' AND pm.public_body_md <> '')
    FROM incident_status_pages AS sp
    JOIN incidents AS i ON i.tenant_id = sp.tenant_id AND i.id = sp.incident_id
    WHERE sp.tenant_id = v_tenant AND sp.status_page_id = p_page_id
      AND i.source = ANY (ARRAY['manual', 'security']) AND i.public_title IS NOT NULL
      -- a restricted incident never reaches a page, even one published before it became restricted
      AND i.visibility = 'tenant'
      AND (i.resolved_at IS NULL OR i.resolved_at >= p_since)
    ORDER BY i.started_at DESC, i.id
    LIMIT 200;
END
$$;
-- +goose StatementEnd
ALTER FUNCTION status_page_incidents(uuid, timestamptz) OWNER TO proreta_owner;
REVOKE ALL ON FUNCTION status_page_incidents(uuid, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_incidents(uuid, timestamptz) TO proreta_api, proreta_worker;

-- Public updates of the incidents above: entries written for the public with text, not redacted,
-- newest first, at most 50 per incident.
-- +goose StatementBegin
CREATE FUNCTION status_page_incident_updates(p_page_id uuid, p_since timestamptz)
    RETURNS TABLE(incident_id uuid, at timestamptz, status text, body text)
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incident_updates: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT u.incident_id, u.at, u.status, u.body
    FROM (
        SELECT e.incident_id, e.at, e.id, COALESCE(e.data ->> 'to', '') AS status, e.body,
               row_number() OVER (PARTITION BY e.incident_id ORDER BY e.at DESC, e.id DESC) AS n
        FROM incident_status_pages AS sp
        JOIN incidents AS i ON i.tenant_id = sp.tenant_id AND i.id = sp.incident_id
        JOIN incident_events AS e ON e.tenant_id = i.tenant_id AND e.incident_id = i.id
        WHERE sp.tenant_id = v_tenant AND sp.status_page_id = p_page_id
          AND i.source = ANY (ARRAY['manual', 'security']) AND i.public_title IS NOT NULL AND i.visibility = 'tenant'
          AND (i.resolved_at IS NULL OR i.resolved_at >= p_since)
          AND e.audience = 'public' AND e.redacted_at IS NULL AND e.body <> ''
          AND e.kind = ANY (ARRAY['update_posted', 'status_changed'])
    ) AS u
    WHERE u.n <= 50
    ORDER BY u.incident_id, u.at DESC, u.id DESC;
END
$$;
-- +goose StatementEnd
ALTER FUNCTION status_page_incident_updates(uuid, timestamptz) OWNER TO proreta_owner;
REVOKE ALL ON FUNCTION status_page_incident_updates(uuid, timestamptz) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_incident_updates(uuid, timestamptz) TO proreta_api, proreta_worker;

-- ---------------------------------------------------------------------------------------------
-- Retention: deliveries of manual and security incidents age out while the incident is open
-- ---------------------------------------------------------------------------------------------

-- Only an automatic incident needs its opened delivery while it runs (it routes the reminders and
-- the recovered message); a long-open manual incident would otherwise keep every message.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION purge_notification_deliveries(p_days integer) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_n integer;
BEGIN
    IF p_days IS NULL OR p_days < 7 THEN
        RAISE EXCEPTION 'purge: delivery retention below the minimum' USING ERRCODE = '22023';
    END IF;
    WITH gone AS (
        DELETE FROM notification_deliveries AS d
        WHERE d.id IN (
            SELECT e.id FROM notification_deliveries AS e
            WHERE e.status IN ('sent', 'failed') AND e.created_at < now() - make_interval(days => p_days)
              -- the opened row of a running automatic incident routes its reminders and its recovered message
              AND NOT EXISTS (SELECT 1 FROM incidents AS i WHERE i.tenant_id = e.tenant_id AND i.id = e.incident_id AND i.resolved_at IS NULL
                              AND i.source = ANY (ARRAY['monitor', 'specula']))
            ORDER BY e.created_at
            LIMIT 1000
            FOR UPDATE SKIP LOCKED
        )
        RETURNING 1
    )
    SELECT count(*)::integer INTO v_n FROM gone;
    RETURN v_n;
END
$$;
-- +goose StatementEnd
