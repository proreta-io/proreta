-- Incident management: manual and security incidents, the timeline and what hangs off an incident.
-- Restricted incidents: every list, count and aggregate here takes the actor (user_id, org_owner,
-- all_projects, project_ids) and admits a restricted row only for its creator, its commander, a
-- user on its access list or an organization owner. A single row is read without the filter and
-- checked in Go (visible), with has_access computed for the actor.

-- name: GetIncident :one
SELECT i.id, i.source, i.status, COALESCE(i.project_id, m.project_id)::uuid AS project_id, (i.project_id IS NULL AND m.project_id IS NULL)::boolean AS no_project,
       i.number, i.number_kind, i.title, i.public_title, i.severity, i.summary, i.commander_user_id, i.created_by,
       i.started_at, i.detected_at, i.acknowledged_at, i.mitigated_at, i.resolved_at, i.resolve_reason, i.aware_at,
       i.visibility, i.reason, i.monitor_id, i.specula_id, i.created_at, i.updated_at, i.version, i.archived_at, i.merged_into_id,
       EXISTS (SELECT 1 FROM incident_access AS a WHERE a.tenant_id = i.tenant_id AND a.incident_id = i.id AND a.user_id = @user_id::uuid)::boolean AS has_access
FROM incidents AS i
LEFT JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
WHERE i.tenant_id = @tenant_id AND i.id = @id;

-- name: LockIncident :one
-- Serialises every change of one incident (status, timeline caps, links) against the others and
-- against the worker's resolve.
SELECT i.version FROM incidents AS i WHERE i.tenant_id = @tenant_id AND i.id = @id FOR UPDATE;

-- name: ListIncidents :many
-- An organization security incident needs organization security access, also when the actor sees all projects.
SELECT i.id, i.source, i.status, COALESCE(i.project_id, m.project_id)::uuid AS project_id, (i.project_id IS NULL AND m.project_id IS NULL)::boolean AS no_project,
       i.number, i.number_kind, i.title, i.public_title, i.severity, i.summary, i.commander_user_id, i.created_by,
       i.started_at, i.detected_at, i.acknowledged_at, i.mitigated_at, i.resolved_at, i.resolve_reason, i.aware_at,
       i.visibility, i.reason, i.monitor_id, i.specula_id, i.created_at, i.updated_at, i.version, i.archived_at, i.merged_into_id
FROM incidents AS i
LEFT JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
WHERE i.tenant_id = @tenant_id
  AND (@all_projects::boolean OR COALESCE(i.project_id, m.project_id) = ANY(@project_ids::uuid[]) OR (i.project_id IS NULL AND ((i.source = 'manual' AND (@org_incidents::boolean OR EXISTS (SELECT 1 FROM incident_projects AS lp WHERE lp.tenant_id = i.tenant_id AND lp.incident_id = i.id AND lp.project_id = ANY(@project_ids::uuid[])) OR EXISTS (SELECT 1 FROM incident_monitors AS lm JOIN monitors AS lmm ON lmm.tenant_id = lm.tenant_id AND lmm.id = lm.monitor_id WHERE lm.tenant_id = i.tenant_id AND lm.incident_id = i.id AND lmm.project_id = ANY(@project_ids::uuid[])))) OR (i.source = 'security' AND @org_security::boolean))))
  AND (i.project_id IS NOT NULL OR i.source <> 'security' OR @org_security::boolean)
  AND (i.visibility = 'tenant' OR @org_owner::boolean OR (@org_security::boolean AND i.project_id IS NULL AND i.source = 'security') OR i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid
       OR EXISTS (SELECT 1 FROM incident_access AS a WHERE a.tenant_id = i.tenant_id AND a.incident_id = i.id AND a.user_id = @user_id::uuid))
  AND (sqlc.narg(project_id)::uuid IS NULL OR COALESCE(i.project_id, m.project_id) = sqlc.narg(project_id)::uuid
       OR (i.project_id IS NULL AND i.source IN ('manual', 'security') AND EXISTS (
           SELECT 1 FROM incident_projects AS ip WHERE ip.tenant_id = i.tenant_id AND ip.incident_id = i.id AND ip.project_id = sqlc.narg(project_id)::uuid))
       OR (i.project_id IS NULL AND i.source IN ('manual', 'security') AND EXISTS (
           SELECT 1 FROM incident_monitors AS im JOIN monitors AS mm ON mm.tenant_id = im.tenant_id AND mm.id = im.monitor_id
           WHERE im.tenant_id = i.tenant_id AND im.incident_id = i.id AND mm.project_id = sqlc.narg(project_id)::uuid)))
  AND (NOT @org_only::boolean OR (i.project_id IS NULL AND i.source IN ('manual', 'security')))
  AND (sqlc.narg(status)::text IS NULL OR i.status = sqlc.narg(status)::text)
  AND (NOT @open_only::boolean OR i.resolved_at IS NULL)
  AND (sqlc.narg(severity)::text IS NULL OR i.severity = sqlc.narg(severity)::text)
  AND (sqlc.narg(source)::text IS NULL OR i.source = sqlc.narg(source)::text)
  AND (NOT @mine::boolean OR i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid)
  AND (@archived_only::boolean = (i.archived_at IS NOT NULL OR i.merged_into_id IS NOT NULL))
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (i.started_at, i.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY i.started_at DESC, i.id DESC
LIMIT @max_rows::int;

-- name: SetIncidentArchived :exec
UPDATE incidents SET archived_at = CASE WHEN @archive::boolean THEN now() ELSE NULL END
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ArchiveResolvedIncidents :execrows
-- Archives the resolved, unarchived incidents the actor may see and update, optionally of one
-- project or one monitor.
UPDATE incidents AS u SET archived_at = now()
WHERE u.tenant_id = @tenant_id AND u.status = 'resolved' AND u.archived_at IS NULL
  AND u.id IN (
    SELECT i.id FROM incidents AS i
    LEFT JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
    WHERE i.tenant_id = @tenant_id
      AND (@all_projects::boolean OR COALESCE(i.project_id, m.project_id) = ANY(@project_ids::uuid[]) OR (i.project_id IS NULL AND ((i.source = 'manual' AND @org_incidents::boolean) OR (i.source = 'security' AND @org_security::boolean))))
      AND (i.project_id IS NOT NULL OR i.source <> 'security' OR @org_security::boolean)
      AND (i.visibility = 'tenant' OR @org_owner::boolean OR (@org_security::boolean AND i.project_id IS NULL AND i.source = 'security') OR i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid
           OR EXISTS (SELECT 1 FROM incident_access AS a WHERE a.tenant_id = i.tenant_id AND a.incident_id = i.id AND a.user_id = @user_id::uuid))
      AND (sqlc.narg(project_id)::uuid IS NULL OR COALESCE(i.project_id, m.project_id) = sqlc.narg(project_id)::uuid)
      AND (sqlc.narg(monitor_id)::uuid IS NULL OR i.monitor_id = sqlc.narg(monitor_id)::uuid)
  );

-- name: CountMergedChildren :one
SELECT count(*) FROM incidents WHERE tenant_id = @tenant_id AND merged_into_id = @id;

-- name: NextNumber :one
-- Race-free per-project sequence: the counter row is locked until the transaction ends.
INSERT INTO incident_counters (tenant_id, project_id, kind, last_number)
VALUES (@tenant_id, @project_id, @kind, 1)
ON CONFLICT (tenant_id, project_id, kind) DO UPDATE SET last_number = incident_counters.last_number + 1
RETURNING last_number;

-- name: InsertManualIncident :exec
INSERT INTO incidents (id, tenant_id, source, status, project_id, number, number_kind, title, public_title, severity, summary,
                       commander_user_id, created_by, started_at, detected_at, acknowledged_at, mitigated_at, aware_at, visibility)
VALUES (@id, @tenant_id, @source, @status, @project_id, @number, @number_kind, @title, @public_title, @severity, @summary,
        @commander_user_id, @created_by, @started_at, @detected_at, @acknowledged_at, @mitigated_at, @aware_at, @visibility);

-- name: UpdateIncidentDetails :exec
UPDATE incidents
SET title = @title, public_title = @public_title, severity = @severity, summary = @summary,
    detected_at = @detected_at, aware_at = @aware_at, visibility = @visibility
WHERE tenant_id = @tenant_id AND id = @id;

-- name: MoveIncident :exec
-- project_id NULL: the incident moves to the whole organization.
UPDATE incidents SET project_id = @project_id, number = @number
WHERE tenant_id = @tenant_id AND id = @id AND source IN ('manual', 'security');

-- name: ClearIncidentProjects :exec
DELETE FROM incident_projects WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- name: CountIncidentFindingsOutside :one
-- The linked findings of a project other than the given one.
SELECT count(*)::int FROM security_findings
WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND project_id <> @project_id;

-- name: DeleteIncident :one
-- Deletes a resolved incident with its dependants (see the function); -1 when not resolved, 0 when gone.
SELECT incident_delete(@incident_id::uuid)::int AS deleted;

-- name: UpdateIncidentTimes :exec
-- Corrects the milestones of a manual or security incident; the caller validated their order.
UPDATE incidents
SET started_at = @started_at, acknowledged_at = sqlc.narg(acknowledged_at)::timestamptz,
    mitigated_at = sqlc.narg(mitigated_at)::timestamptz, resolved_at = sqlc.narg(resolved_at)::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: UpdateIncidentStatus :exec
UPDATE incidents
SET status = @status, acknowledged_at = @acknowledged_at, mitigated_at = @mitigated_at,
    resolved_at = sqlc.narg(resolved_at)::timestamptz, resolve_reason = sqlc.narg(resolve_reason)::text
WHERE tenant_id = @tenant_id AND id = @id AND resolved_at IS NULL;

-- name: AcknowledgeIncident :exec
UPDATE incidents SET acknowledged_at = @acknowledged_at
WHERE tenant_id = @tenant_id AND id = @id AND acknowledged_at IS NULL;

-- name: SetCommander :exec
UPDATE incidents SET commander_user_id = sqlc.narg(commander_user_id)::uuid
WHERE tenant_id = @tenant_id AND id = @id;

-- name: UserLabel :one
SELECT COALESCE(NULLIF(display_name, ''), email::text)::text FROM users WHERE id = @id;

-- name: UserDisplayName :one
SELECT display_name FROM users WHERE id = @id;

-- name: UserSeesProject :one
-- Whether a person may see a project: an organization role covers every project, otherwise a
-- direct project role is needed.
SELECT EXISTS (
    SELECT 1 FROM memberships AS ms WHERE ms.tenant_id = @tenant_id AND ms.user_id = @user_id::uuid AND ms.role IS NOT NULL
    UNION ALL
    SELECT 1 FROM project_members AS pm WHERE pm.tenant_id = @tenant_id AND pm.user_id = @user_id::uuid AND pm.project_id = @project_id
)::boolean;

-- name: UserWorksProject :one
-- Whether a person may change incidents in a project: a member or higher, by organization role or
-- by direct project role.
SELECT EXISTS (
    SELECT 1 FROM memberships AS ms WHERE ms.tenant_id = @tenant_id AND ms.user_id = @user_id::uuid AND ms.role IN ('owner', 'maintainer', 'member')
    UNION ALL
    SELECT 1 FROM project_members AS pm WHERE pm.tenant_id = @tenant_id AND pm.user_id = @user_id::uuid AND pm.project_id = @project_id
      AND pm.role IN ('owner', 'maintainer', 'member')
)::boolean;

-- name: UserManagesProjectSecurity :one
-- Whether a person may change the security findings of a project: a maintainer or owner, by
-- organization role or by direct project role.
SELECT EXISTS (
    SELECT 1 FROM memberships AS ms WHERE ms.tenant_id = @tenant_id AND ms.user_id = @user_id::uuid AND ms.role IN ('owner', 'maintainer')
    UNION ALL
    SELECT 1 FROM project_members AS pm WHERE pm.tenant_id = @tenant_id AND pm.user_id = @user_id::uuid AND pm.project_id = @project_id
      AND pm.role IN ('owner', 'maintainer')
)::boolean;

-- name: IncidentListsProjects :one
-- Whether an organization incident lists one of the projects, directly or through a linked monitor.
SELECT (EXISTS (SELECT 1 FROM incident_projects AS ip
                WHERE ip.tenant_id = @tenant_id AND ip.incident_id = @incident_id AND ip.project_id = ANY(@project_ids::uuid[]))
     OR EXISTS (SELECT 1 FROM incident_monitors AS im JOIN monitors AS mm ON mm.tenant_id = im.tenant_id AND mm.id = im.monitor_id
                WHERE im.tenant_id = @tenant_id AND im.incident_id = @incident_id AND mm.project_id = ANY(@project_ids::uuid[])))::boolean;

-- name: UserWorksOrgIncidents :one
-- Whether a person may work on organization incidents: a member or higher at the organization
-- level, or the incident access "work".
SELECT EXISTS (
    SELECT 1 FROM memberships AS ms
    WHERE ms.tenant_id = @tenant_id AND ms.user_id = @user_id::uuid
      AND (ms.role IN ('owner', 'maintainer', 'member') OR ms.incident_access = 'work')
)::boolean;

-- name: NextOrgNumber :one
-- Race-free per-organization sequence of organization incidents.
INSERT INTO incident_org_counters (tenant_id, kind, last_number)
VALUES (@tenant_id, @kind, 1)
ON CONFLICT (tenant_id, kind) DO UPDATE SET last_number = incident_org_counters.last_number + 1
RETURNING last_number;

-- name: UserSeesRestricted :one
-- Whether a person passes the restricted rule of an incident: its creator, its commander, on its
-- access list or an organization owner.
SELECT EXISTS (
    SELECT 1 FROM incidents AS i WHERE i.tenant_id = @tenant_id AND i.id = @incident_id
        AND (i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid)
    UNION ALL
    SELECT 1 FROM incident_access AS a WHERE a.tenant_id = @tenant_id AND a.incident_id = @incident_id AND a.user_id = @user_id::uuid
    UNION ALL
    SELECT 1 FROM memberships AS ms WHERE ms.tenant_id = @tenant_id AND ms.user_id = @user_id::uuid AND ms.role = 'owner'
)::boolean;

-- name: LiveProject :one
SELECT EXISTS (SELECT 1 FROM projects WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL)::boolean;

-- Timeline ---------------------------------------------------------------------------------------

-- name: InsertEvent :exec
INSERT INTO incident_events (id, tenant_id, incident_id, at, kind, audience, actor_user_id, actor_label, body, data)
VALUES (@id, @tenant_id, @incident_id, @at, @kind, @audience, @actor_user_id, @actor_label, @body, @data);

-- name: CountEvents :one
-- The entries people made: created, resolved, reopened and a page without an actor come from the
-- monitor. The end of a page does not count: the page itself does, if a person started it.
SELECT count(*)::int FROM incident_events
WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND kind NOT IN ('created', 'resolved', 'reopened', 'page_ended')
  AND NOT (kind = 'paged' AND actor_user_id IS NULL);

-- name: ListEvents :many
SELECT id, at, kind, audience, actor_user_id, actor_label, body, data, redacted_at, redacted_by
FROM incident_events
WHERE tenant_id = @tenant_id AND incident_id = @incident_id
  AND (NOT @public_only::boolean OR audience = 'public')
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (at, id) > (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY at, id
LIMIT @max_rows::int;

-- name: GetEventIncident :one
SELECT incident_id FROM incident_events WHERE tenant_id = @tenant_id AND id = @id;

-- name: RedactEvent :one
SELECT incident_event_redact(@id, @actor);

-- Links ------------------------------------------------------------------------------------------

-- name: MonitorProject :one
SELECT project_id FROM monitors WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL;

-- name: LinkMonitor :execrows
INSERT INTO incident_monitors (tenant_id, incident_id, monitor_id) VALUES (@tenant_id, @incident_id, @monitor_id)
ON CONFLICT DO NOTHING;

-- name: UnlinkMonitor :execrows
DELETE FROM incident_monitors WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND monitor_id = @monitor_id;

-- name: ListIncidentMonitors :many
SELECT monitor_id FROM incident_monitors WHERE tenant_id = @tenant_id AND incident_id = @incident_id ORDER BY monitor_id;

-- name: LinkProject :execrows
INSERT INTO incident_projects (tenant_id, incident_id, project_id) VALUES (@tenant_id, @incident_id, @project_id)
ON CONFLICT DO NOTHING;

-- name: UnlinkProject :execrows
DELETE FROM incident_projects WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND project_id = @project_id;

-- name: ListIncidentProjects :many
SELECT project_id FROM incident_projects WHERE tenant_id = @tenant_id AND incident_id = @incident_id ORDER BY project_id;

-- name: ListIncidentMonitorRefs :many
-- The linked monitors by name, with their project, whatever the reader may see: a person who reads
-- an organization incident is shown what it is about.
SELECT m.id, m.name, m.project_id, p.name AS project_name
FROM incident_monitors AS im
JOIN monitors AS m ON m.tenant_id = im.tenant_id AND m.id = im.monitor_id
JOIN projects AS p ON p.tenant_id = m.tenant_id AND p.id = m.project_id
WHERE im.tenant_id = @tenant_id AND im.incident_id = @incident_id
ORDER BY m.name, m.id;

-- name: ListIncidentProjectRefs :many
SELECT p.id, p.name
FROM incident_projects AS ip
JOIN projects AS p ON p.tenant_id = ip.tenant_id AND p.id = ip.project_id
WHERE ip.tenant_id = @tenant_id AND ip.incident_id = @incident_id
ORDER BY p.name, p.id;

-- name: ListIncidentPageRefs :many
-- The published status pages the incident is on, by title. restricted: only signed-in members or
-- people with the password may open the page.
SELECT sp.id, sp.title, sp.project_id, (sp.members_only OR sp.password_hash IS NOT NULL)::boolean AS restricted
FROM incident_status_pages AS s
JOIN status_pages AS sp ON sp.tenant_id = s.tenant_id AND sp.id = s.status_page_id AND sp.deleted_at IS NULL AND sp.published
WHERE s.tenant_id = @tenant_id AND s.incident_id = @incident_id
ORDER BY sp.title, sp.id;

-- name: ListOrgWorkers :many
-- The people who may work on organization incidents (or, with security, on organization security):
-- who can be named commander, owner or assignee there.
SELECT u.id, COALESCE(NULLIF(u.display_name, ''), u.email)::text AS name
FROM memberships AS ms
JOIN users AS u ON u.id = ms.user_id
WHERE ms.tenant_id = @tenant_id AND u.status = 'active'
  AND CASE WHEN @security::boolean THEN ms.role IN ('owner', 'maintainer') OR ms.security_access = 'work'
           ELSE ms.role IN ('owner', 'maintainer', 'member') OR ms.incident_access = 'work' END
ORDER BY name, u.id
LIMIT 200;

-- name: StatusPageForIncident :one
SELECT project_id, published FROM status_pages WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL;

-- name: PublishOnPage :execrows
-- Publishing again changes the impact only when the caller named one (explicit).
INSERT INTO incident_status_pages (tenant_id, incident_id, status_page_id, impact) VALUES (@tenant_id, @incident_id, @status_page_id, @impact)
ON CONFLICT (tenant_id, incident_id, status_page_id) DO UPDATE SET impact = EXCLUDED.impact WHERE @explicit::boolean;

-- name: UnpublishFromPage :execrows
DELETE FROM incident_status_pages WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND status_page_id = @status_page_id;

-- name: ListAutomaticIncidentPages :many
-- The status pages that list the monitor of an automatic incident, and whether the incident was
-- unpublished from each (an exclusion).
SELECT sp.id AS status_page_id, sp.project_id, (sp.members_only OR sp.password_hash IS NOT NULL)::boolean AS restricted,
       EXISTS (SELECT 1 FROM incident_status_page_exclusions AS x
               WHERE x.tenant_id = i.tenant_id AND x.incident_id = i.id AND x.status_page_id = sp.id)::boolean AS excluded
FROM incidents AS i
JOIN status_page_components AS c ON c.tenant_id = i.tenant_id AND c.monitor_id = i.monitor_id
JOIN status_pages AS sp ON sp.tenant_id = c.tenant_id AND sp.id = c.page_id AND sp.deleted_at IS NULL
WHERE i.tenant_id = @tenant_id AND i.id = @incident_id
ORDER BY sp.id;

-- name: ExcludeFromPage :exec
INSERT INTO incident_status_page_exclusions (tenant_id, incident_id, status_page_id) VALUES (@tenant_id, @incident_id, @status_page_id)
ON CONFLICT DO NOTHING;

-- name: IncludeOnPage :exec
DELETE FROM incident_status_page_exclusions WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND status_page_id = @status_page_id;

-- name: ListIncidentPages :many
SELECT status_page_id FROM incident_status_pages WHERE tenant_id = @tenant_id AND incident_id = @incident_id ORDER BY status_page_id;

-- name: ListIncidentPageImpacts :many
SELECT s.status_page_id, s.impact, sp.project_id, (sp.members_only OR sp.password_hash IS NOT NULL)::boolean AS restricted
FROM incident_status_pages AS s
JOIN status_pages AS sp ON sp.tenant_id = s.tenant_id AND sp.id = s.status_page_id
WHERE s.tenant_id = @tenant_id AND s.incident_id = @incident_id ORDER BY s.status_page_id;

-- name: CountIncidentPages :one
SELECT count(*)::int FROM incident_status_pages AS s
JOIN status_pages AS p ON p.tenant_id = s.tenant_id AND p.id = s.status_page_id AND p.deleted_at IS NULL
WHERE s.tenant_id = @tenant_id AND s.incident_id = @incident_id;

-- name: ListTags :many
SELECT tag FROM incident_tags WHERE tenant_id = @tenant_id AND incident_id = @incident_id ORDER BY tag;

-- name: DeleteTags :exec
DELETE FROM incident_tags WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- name: InsertTag :exec
INSERT INTO incident_tags (tenant_id, incident_id, tag) VALUES (@tenant_id, @incident_id, @tag);

-- name: GrantAccess :execrows
INSERT INTO incident_access (tenant_id, incident_id, user_id, granted_by) VALUES (@tenant_id, @incident_id, @user_id::uuid, @granted_by)
ON CONFLICT DO NOTHING;

-- name: RevokeAccess :execrows
DELETE FROM incident_access WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND user_id = @user_id::uuid;

-- name: ListAccess :many
SELECT user_id, granted_by, created_at FROM incident_access WHERE tenant_id = @tenant_id AND incident_id = @incident_id ORDER BY created_at, user_id;

-- name: ListAccessWithoutOrgSecurity :many
-- The people on an access list who cannot read organization security findings and incidents
-- (owner, maintainer or a security access), so lose a restricted incident when it leaves the project.
SELECT a.user_id FROM incident_access AS a
LEFT JOIN memberships AS ms ON ms.tenant_id = a.tenant_id AND ms.user_id = a.user_id
WHERE a.tenant_id = @tenant_id AND a.incident_id = @incident_id
  AND NOT COALESCE(ms.role IN ('owner', 'maintainer') OR ms.security_access IS NOT NULL, false)
ORDER BY a.user_id;

-- name: CountAccess :one
SELECT count(*)::int FROM incident_access WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- Follow-ups -------------------------------------------------------------------------------------

-- name: CountFollowups :one
SELECT count(*)::int FROM incident_followups WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- name: InsertFollowup :exec
INSERT INTO incident_followups (id, tenant_id, incident_id, title, owner_user_id, due_on, external_url, notes, created_by)
VALUES (@id, @tenant_id, @incident_id, @title, @owner_user_id, @due_on, @external_url, @notes, @created_by);

-- name: GetFollowup :one
SELECT id, incident_id, title, owner_user_id, status, due_on, external_url, notes, created_by, created_at, updated_at, completed_at, finding_id
FROM incident_followups WHERE tenant_id = @tenant_id AND id = @id;

-- name: DeleteFollowup :exec
DELETE FROM incident_followups WHERE tenant_id = @tenant_id AND id = @id;

-- name: UpdateFollowup :exec
UPDATE incident_followups
SET title = @title, owner_user_id = @owner_user_id, status = @status, due_on = @due_on, external_url = @external_url,
    notes = @notes, completed_at = @completed_at, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListFollowups :many
SELECT id, incident_id, title, owner_user_id, status, due_on, external_url, notes, created_by, created_at, updated_at, completed_at, finding_id
FROM incident_followups WHERE tenant_id = @tenant_id AND incident_id = @incident_id ORDER BY created_at, id;

-- Postmortems ------------------------------------------------------------------------------------

-- name: GetPostmortem :one
SELECT id, status, body_md, public_body_md, template_version, published_at, created_by, updated_by, created_at, updated_at, version
FROM postmortems WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- name: LockPostmortem :one
SELECT id, status, body_md, public_body_md, template_version, published_at, created_by, updated_by, created_at, updated_at, version
FROM postmortems WHERE tenant_id = @tenant_id AND incident_id = @incident_id FOR UPDATE;

-- name: InsertPostmortem :exec
INSERT INTO postmortems (id, tenant_id, incident_id, body_md, public_body_md, template_version, created_by, updated_by)
VALUES (@id, @tenant_id, @incident_id, @body_md, @public_body_md, @template_version, @created_by, @created_by);

-- name: UpdatePostmortemBody :exec
UPDATE postmortems
SET body_md = @body_md, public_body_md = @public_body_md, updated_by = @updated_by, updated_at = now(), version = version + 1
WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- name: UpdatePostmortemStatus :exec
UPDATE postmortems
SET status = @status, published_at = sqlc.narg(published_at)::timestamptz, updated_by = @updated_by, updated_at = now(), version = version + 1
WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- Security ---------------------------------------------------------------------------------------

-- name: InsertFinding :exec
INSERT INTO security_findings (id, tenant_id, project_id, number, title, description, severity, cvss_vector, cvss_score,
                               status, component, incident_id, due_on, reported_by, created_by, assignee_user_id)
VALUES (@id, @tenant_id, @project_id, @number, @title, @description, @severity, sqlc.narg(cvss_vector)::text, sqlc.narg(cvss_score)::float8,
        @status, sqlc.narg(component)::text, sqlc.narg(incident_id)::uuid, @due_on, @reported_by, @created_by, sqlc.narg(assignee_user_id)::uuid);

-- name: GetFinding :one
-- cvss_score -1: none recorded.
SELECT id, project_id, number, title, description, severity, cvss_vector, COALESCE(cvss_score::float8, -1)::float8 AS cvss_score, status, component,
       incident_id, due_on, reported_by, created_by, assignee_user_id, created_at, updated_at, version
FROM security_findings WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockFinding :one
SELECT version FROM security_findings WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: UpdateFinding :exec
UPDATE security_findings
SET title = @title, description = @description, severity = @severity, cvss_vector = sqlc.narg(cvss_vector)::text,
    cvss_score = sqlc.narg(cvss_score)::float8, status = @status, component = sqlc.narg(component)::text,
    incident_id = sqlc.narg(incident_id)::uuid, due_on = @due_on, reported_by = @reported_by, assignee_user_id = sqlc.narg(assignee_user_id)::uuid, updated_at = now(), version = version + 1
WHERE tenant_id = @tenant_id AND id = @id;

-- name: MoveFinding :exec
-- project_id NULL: the finding moves to the whole organization.
UPDATE security_findings SET project_id = sqlc.narg(project_id)::uuid, number = @number, updated_at = now(), version = version + 1
WHERE tenant_id = @tenant_id AND id = @id;

-- name: ListFindings :many
-- Findings the actor may read: in projects where it holds security.read (read_project_ids, or
-- all), its own, and those linked to an incident it may see.
SELECT f.id, f.project_id, f.number, f.title, f.description, f.severity, f.cvss_vector, COALESCE(f.cvss_score::float8, -1)::float8 AS cvss_score, f.status, f.component,
       f.incident_id, f.due_on, f.reported_by, f.created_by, f.assignee_user_id, f.created_at, f.updated_at, f.version
FROM security_findings AS f
LEFT JOIN incidents AS i ON i.tenant_id = f.tenant_id AND i.id = f.incident_id
LEFT JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
WHERE f.tenant_id = @tenant_id
  AND (f.project_id IS NULL OR @all_projects::boolean OR f.project_id = ANY(@project_ids::uuid[]))
  AND (CASE WHEN f.project_id IS NULL THEN @org_security::boolean ELSE (@security_all::boolean OR f.project_id = ANY(@security_project_ids::uuid[])) END OR f.created_by = @user_id::uuid OR f.assignee_user_id = @user_id::uuid
       OR (i.id IS NOT NULL AND (@all_projects::boolean OR COALESCE(i.project_id, m.project_id) = ANY(@project_ids::uuid[]) OR (i.project_id IS NULL AND ((i.source = 'manual' AND (@org_incidents::boolean OR EXISTS (SELECT 1 FROM incident_projects AS lp WHERE lp.tenant_id = i.tenant_id AND lp.incident_id = i.id AND lp.project_id = ANY(@project_ids::uuid[])) OR EXISTS (SELECT 1 FROM incident_monitors AS lm JOIN monitors AS lmm ON lmm.tenant_id = lm.tenant_id AND lmm.id = lm.monitor_id WHERE lm.tenant_id = i.tenant_id AND lm.incident_id = i.id AND lmm.project_id = ANY(@project_ids::uuid[])))) OR (i.source = 'security' AND @org_security::boolean))))
           AND (i.project_id IS NOT NULL OR i.source <> 'security' OR @org_security::boolean)
           AND (i.visibility = 'tenant' OR @org_owner::boolean OR (@org_security::boolean AND i.project_id IS NULL AND i.source = 'security') OR i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid
           OR EXISTS (SELECT 1 FROM incident_access AS a WHERE a.tenant_id = i.tenant_id AND a.incident_id = i.id AND a.user_id = @user_id::uuid))))
  AND (sqlc.narg(project_id)::uuid IS NULL OR f.project_id = sqlc.narg(project_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR f.status = sqlc.narg(status)::text)
  AND (sqlc.narg(incident_id)::uuid IS NULL OR f.incident_id = sqlc.narg(incident_id)::uuid)
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (f.created_at, f.id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY f.created_at DESC, f.id DESC
LIMIT @max_rows::int;

-- name: FindingStats :one
-- The same findings ListFindings returns, counted. Open: open, triaged and in progress.
SELECT count(*)::int AS total,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress'))::int AS open,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress') AND f.due_on < CURRENT_DATE)::int AS overdue,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress') AND f.assignee_user_id IS NULL)::int AS unassigned,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress') AND f.severity = 'critical')::int AS critical,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress') AND f.severity = 'high')::int AS high,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress') AND f.severity = 'medium')::int AS medium,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress') AND f.severity = 'low')::int AS low,
       count(*) FILTER (WHERE f.status IN ('open','triaged','in_progress') AND f.severity = 'info')::int AS info,
       count(*) FILTER (WHERE f.status = 'fixed' AND f.updated_at >= now() - interval '30 days')::int AS fixed_30d,
       COALESCE(max(extract(epoch FROM now() - f.created_at)) FILTER (WHERE f.status IN ('open','triaged','in_progress')), -1)::float8 AS oldest_open_seconds
FROM security_findings AS f
LEFT JOIN incidents AS i ON i.tenant_id = f.tenant_id AND i.id = f.incident_id
LEFT JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
WHERE f.tenant_id = @tenant_id
  AND (f.project_id IS NULL OR @all_projects::boolean OR f.project_id = ANY(@project_ids::uuid[]))
  AND (CASE WHEN f.project_id IS NULL THEN @org_security::boolean ELSE (@security_all::boolean OR f.project_id = ANY(@security_project_ids::uuid[])) END OR f.created_by = @user_id::uuid OR f.assignee_user_id = @user_id::uuid
       OR (i.id IS NOT NULL AND (@all_projects::boolean OR COALESCE(i.project_id, m.project_id) = ANY(@project_ids::uuid[]) OR (i.project_id IS NULL AND ((i.source = 'manual' AND (@org_incidents::boolean OR EXISTS (SELECT 1 FROM incident_projects AS lp WHERE lp.tenant_id = i.tenant_id AND lp.incident_id = i.id AND lp.project_id = ANY(@project_ids::uuid[])) OR EXISTS (SELECT 1 FROM incident_monitors AS lm JOIN monitors AS lmm ON lmm.tenant_id = lm.tenant_id AND lmm.id = lm.monitor_id WHERE lm.tenant_id = i.tenant_id AND lm.incident_id = i.id AND lmm.project_id = ANY(@project_ids::uuid[])))) OR (i.source = 'security' AND @org_security::boolean))))
           AND (i.project_id IS NOT NULL OR i.source <> 'security' OR @org_security::boolean)
           AND (i.visibility = 'tenant' OR @org_owner::boolean OR (@org_security::boolean AND i.project_id IS NULL AND i.source = 'security') OR i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid
           OR EXISTS (SELECT 1 FROM incident_access AS a WHERE a.tenant_id = i.tenant_id AND a.incident_id = i.id AND a.user_id = @user_id::uuid))))
  AND (sqlc.narg(project_id)::uuid IS NULL OR f.project_id = sqlc.narg(project_id)::uuid);

-- name: CountDeadlines :one
SELECT count(*)::int FROM incident_deadlines WHERE tenant_id = @tenant_id AND incident_id = @incident_id;

-- name: InsertDeadline :exec
INSERT INTO incident_deadlines (id, tenant_id, incident_id, label, preset, due_at, created_by)
VALUES (@id, @tenant_id, @incident_id, @label, @preset, @due_at, @created_by);

-- name: GetDeadline :one
SELECT id, incident_id, label, preset, due_at, done_at, done_by, created_by, created_at
FROM incident_deadlines WHERE tenant_id = @tenant_id AND id = @id;

-- name: CompleteDeadline :execrows
UPDATE incident_deadlines SET done_at = now(), done_by = @done_by
WHERE tenant_id = @tenant_id AND id = @id AND done_at IS NULL;

-- name: ListDeadlines :many
SELECT id, incident_id, label, preset, due_at, done_at, done_by, created_by, created_at
FROM incident_deadlines WHERE tenant_id = @tenant_id AND incident_id = @incident_id ORDER BY due_at, id;

-- Metrics ----------------------------------------------------------------------------------------

-- name: IncidentStats :one
-- Incidents started in [from, to) that the actor may see. Durations in seconds, measured from the
-- detection time when one was recorded, otherwise from the start; -1 when no incident has one.
WITH v AS (
    SELECT i.*, COALESCE(i.detected_at, i.started_at) AS t0
    FROM incidents AS i
    LEFT JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
    WHERE i.tenant_id = @tenant_id AND i.merged_into_id IS NULL
      AND (@all_projects::boolean OR COALESCE(i.project_id, m.project_id) = ANY(@project_ids::uuid[]) OR (i.project_id IS NULL AND ((i.source = 'manual' AND (@org_incidents::boolean OR EXISTS (SELECT 1 FROM incident_projects AS lp WHERE lp.tenant_id = i.tenant_id AND lp.incident_id = i.id AND lp.project_id = ANY(@project_ids::uuid[])) OR EXISTS (SELECT 1 FROM incident_monitors AS lm JOIN monitors AS lmm ON lmm.tenant_id = lm.tenant_id AND lmm.id = lm.monitor_id WHERE lm.tenant_id = i.tenant_id AND lm.incident_id = i.id AND lmm.project_id = ANY(@project_ids::uuid[])))) OR (i.source = 'security' AND @org_security::boolean))))
      AND (i.project_id IS NOT NULL OR i.source <> 'security' OR @org_security::boolean)
      AND (i.visibility = 'tenant' OR @org_owner::boolean OR (@org_security::boolean AND i.project_id IS NULL AND i.source = 'security') OR i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid
           OR EXISTS (SELECT 1 FROM incident_access AS a WHERE a.tenant_id = i.tenant_id AND a.incident_id = i.id AND a.user_id = @user_id::uuid))
      AND (sqlc.narg(project_id)::uuid IS NULL OR COALESCE(i.project_id, m.project_id) = sqlc.narg(project_id)::uuid)
      AND i.started_at >= @from_at AND i.started_at < @to_at
)
SELECT count(*)::int AS total,
       count(*) FILTER (WHERE status <> 'resolved')::int AS open,
       count(*) FILTER (WHERE severity = 'sev1')::int AS sev1,
       count(*) FILTER (WHERE severity = 'sev2')::int AS sev2,
       count(*) FILTER (WHERE severity = 'sev3')::int AS sev3,
       count(*) FILTER (WHERE severity = 'sev4')::int AS sev4,
       count(*) FILTER (WHERE severity IS NULL)::int AS no_severity,
       count(*) FILTER (WHERE source = 'monitor')::int AS from_monitor,
       count(*) FILTER (WHERE source = 'specula')::int AS from_specula,
       count(*) FILTER (WHERE source = 'manual')::int AS manual,
       count(*) FILTER (WHERE source = 'security')::int AS security,
       COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM acknowledged_at - t0)) FILTER (WHERE acknowledged_at IS NOT NULL), -1)::float8 AS ack_p50,
       COALESCE(percentile_cont(0.9) WITHIN GROUP (ORDER BY extract(epoch FROM acknowledged_at - t0)) FILTER (WHERE acknowledged_at IS NOT NULL), -1)::float8 AS ack_p90,
       COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM mitigated_at - t0)) FILTER (WHERE mitigated_at IS NOT NULL), -1)::float8 AS mitigate_p50,
       COALESCE(percentile_cont(0.9) WITHIN GROUP (ORDER BY extract(epoch FROM mitigated_at - t0)) FILTER (WHERE mitigated_at IS NOT NULL), -1)::float8 AS mitigate_p90,
       COALESCE(percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM resolved_at - t0)) FILTER (WHERE resolved_at IS NOT NULL), -1)::float8 AS resolve_p50,
       COALESCE(percentile_cont(0.9) WITHIN GROUP (ORDER BY extract(epoch FROM resolved_at - t0)) FILTER (WHERE resolved_at IS NOT NULL), -1)::float8 AS resolve_p90
FROM v;

-- name: IncidentRecurrence :many
-- Incidents per linked monitor in [from, to), most first, among the incidents the actor may see.
-- Organization incidents count only for an actor who sees all projects: the answer names monitors.
SELECT im.monitor_id, count(*)::int AS incidents
FROM incident_monitors AS im
JOIN incidents AS i ON i.tenant_id = im.tenant_id AND i.id = im.incident_id
LEFT JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
WHERE im.tenant_id = @tenant_id AND i.merged_into_id IS NULL
  AND (@all_projects::boolean OR COALESCE(i.project_id, m.project_id) = ANY(@project_ids::uuid[]))
  AND (i.project_id IS NOT NULL OR i.source <> 'security' OR @org_security::boolean)
  AND (i.visibility = 'tenant' OR @org_owner::boolean OR (@org_security::boolean AND i.project_id IS NULL AND i.source = 'security') OR i.created_by = @user_id::uuid OR i.commander_user_id = @user_id::uuid
       OR EXISTS (SELECT 1 FROM incident_access AS a WHERE a.tenant_id = i.tenant_id AND a.incident_id = i.id AND a.user_id = @user_id::uuid))
  AND (sqlc.narg(project_id)::uuid IS NULL OR COALESCE(i.project_id, m.project_id) = sqlc.narg(project_id)::uuid)
  AND i.started_at >= @from_at AND i.started_at < @to_at
GROUP BY im.monitor_id
ORDER BY incidents DESC, im.monitor_id
LIMIT 10;

-- name: UserWorksOrgSecurity :one
-- Whether a person may work on organization security findings and incidents: a maintainer or
-- owner at the organization level, or the security access "work".
SELECT EXISTS (
    SELECT 1 FROM memberships AS ms
    WHERE ms.tenant_id = @tenant_id AND ms.user_id = @user_id::uuid
      AND (ms.role IN ('owner', 'maintainer') OR ms.security_access = 'work')
)::boolean;

-- Merging ----------------------------------------------------------------------------------------

-- name: MergeIncident :exec
-- Hides the incident behind another one. A manual incident is resolved with the reason merged
-- (incidents_sync sets its status); an automatic one stays open until its monitor recovers.
UPDATE incidents
SET merged_into_id = @into_id,
    resolved_at = CASE WHEN @resolve::boolean THEN now() ELSE resolved_at END,
    resolve_reason = CASE WHEN @resolve::boolean THEN 'merged' ELSE resolve_reason END
WHERE tenant_id = @tenant_id AND id = @id AND merged_into_id IS NULL;

-- name: CopyIncidentMonitors :exec
-- Links every monitor of one incident to another.
INSERT INTO incident_monitors (tenant_id, incident_id, monitor_id)
SELECT im.tenant_id, @to_id, im.monitor_id FROM incident_monitors AS im
WHERE im.tenant_id = @tenant_id AND im.incident_id = @from_id
ON CONFLICT DO NOTHING;

-- name: IncidentPublished :one
SELECT EXISTS (SELECT 1 FROM incident_status_pages WHERE tenant_id = @tenant_id AND incident_id = @id)::boolean;

-- name: RepointMerged :exec
-- What was merged into an incident that is now merged itself follows it to the end of the chain.
UPDATE incidents SET merged_into_id = @into_id
WHERE tenant_id = @tenant_id AND merged_into_id = @from_id;
