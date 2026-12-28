-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The kind acknowledged: a person took an automatic incident. Like the alert it follows, it names
-- the monitor or the Specula. A jobs process of the previous version cannot render the kind: it
-- fails that one delivery and leaves the channel active.
ALTER TABLE notification_deliveries
    DROP CONSTRAINT notification_deliveries_kind_check,
    ADD CONSTRAINT notification_deliveries_kind_check CHECK (kind = ANY (ARRAY['opened', 'resolved', 'tls_expiring', 'reminder', 'acknowledged',
        'agent_offline', 'agent_online', 'incident_opened', 'incident_updated', 'incident_resolved'])),
    DROP CONSTRAINT notification_deliveries_subject_check,
    ADD CONSTRAINT notification_deliveries_subject_check CHECK (CASE
        WHEN kind = ANY (ARRAY['incident_opened', 'incident_updated', 'incident_resolved'])
            THEN monitor_id IS NULL AND specula_id IS NULL AND incident_id IS NOT NULL
        WHEN kind = 'acknowledged' THEN (specula_id IS NOT NULL) <> (monitor_id IS NOT NULL)
        ELSE ((kind = ANY (ARRAY['agent_offline', 'agent_online'])) = (specula_id IS NOT NULL)) AND ((specula_id IS NOT NULL) <> (monitor_id IS NOT NULL))
    END);

-- Reminders skip an acknowledged incident.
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
        WHERE i.resolved_at IS NULL AND i.merged_into_id IS NULL AND i.acknowledged_at IS NULL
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
