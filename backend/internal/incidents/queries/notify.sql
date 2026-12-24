-- Notifications of manual and security incidents: the outbox rows are written in the transaction
-- that changes the incident; jobs delivers them.

-- name: IncidentChannels :many
-- The live, active channels of the incident's project that subscribe to the event. Organization-wide
-- channels are not used: like a monitor without a selection, an incident notifies its project.
SELECT c.id, c.type, c.allow_restricted
FROM notification_channels AS c
WHERE c.tenant_id = @tenant_id AND c.deleted_at IS NULL AND c.status = 'active'
  AND (c.project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::uuid
       OR EXISTS (SELECT 1 FROM incident_projects AS ip WHERE ip.tenant_id = c.tenant_id AND ip.incident_id = @incident_id::uuid AND ip.project_id = c.project_id))
  AND (sqlc.narg(only_project)::uuid IS NULL OR c.project_id = sqlc.narg(only_project)::uuid)
  AND @event::text = ANY(c.events)
ORDER BY c.created_at, c.id;

-- name: InsertIncidentDelivery :exec
INSERT INTO notification_deliveries (id, tenant_id, kind, incident_id, channel_id, payload)
VALUES (@id, @tenant_id, @kind, @incident_id, @channel_id, @payload);

-- name: NotificationNames :one
-- The names a message shows: the incident's project (empty for an organization incident) and the
-- organization.
SELECT coalesce(p.name, '')::text AS project_name, t.name AS organization_name
FROM tenants AS t
LEFT JOIN projects AS p ON p.tenant_id = t.id AND p.id = sqlc.narg(project_id)::uuid
WHERE t.id = @tenant_id;

-- name: IncidentDeliveryRouted :one
-- A queued incident delivery is sent only while its channel still belongs to the incident's project
-- and, for a restricted incident, still accepts restricted ones.
SELECT EXISTS (
    SELECT 1
    FROM incidents AS i
    JOIN notification_channels AS c ON c.tenant_id = i.tenant_id AND c.id = @channel_id
    WHERE i.tenant_id = @tenant_id AND i.id = @incident_id AND (c.project_id IS NOT DISTINCT FROM i.project_id
           OR EXISTS (SELECT 1 FROM incident_projects AS ip WHERE ip.tenant_id = i.tenant_id AND ip.incident_id = i.id AND ip.project_id = c.project_id))
      AND (i.visibility = 'tenant' OR c.allow_restricted)
)::boolean;
