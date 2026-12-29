-- Status pages. The module owns status_pages, status_page_components and
-- status_page_snapshots; the builder reads monitors, their state, rollups and incidents.

-- name: InsertPage :exec
INSERT INTO status_pages (id, tenant_id, project_id, slug, title, description, logo_url, accent_color)
VALUES (@id, @tenant_id, sqlc.narg(project_id), @slug, @title, @description, sqlc.narg(logo_url), sqlc.narg(accent_color));

-- name: ListPages :many
SELECT p.id, p.project_id, p.slug, p.title, p.description, p.logo_url, p.accent_color, (p.password_hash IS NOT NULL)::boolean AS protected, p.members_only, p.bar_source,
       p.published, p.created_at, p.updated_at,
       (SELECT count(*) FROM status_page_components AS c
        JOIN monitors AS m ON m.tenant_id = c.tenant_id AND m.id = c.monitor_id AND m.deleted_at IS NULL
        WHERE c.tenant_id = p.tenant_id AND c.page_id = p.id)::integer AS component_count
FROM status_pages AS p
WHERE p.tenant_id = @tenant_id AND p.deleted_at IS NULL
ORDER BY p.created_at, p.id;

-- name: LockPage :one
SELECT id, project_id, slug, title, description, logo_url, accent_color, password_hash, members_only, bar_source, published
FROM status_pages
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL
FOR UPDATE;

-- name: GetPageForBuild :one
SELECT id, slug, title, description, logo_url, accent_color, bar_source, published
FROM status_pages
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL;

-- name: UpdatePage :exec
UPDATE status_pages
SET slug = @slug, title = @title, description = @description, logo_url = sqlc.narg(logo_url),
    accent_color = sqlc.narg(accent_color), published = @published, members_only = @members_only, bar_source = @bar_source, updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL;

-- name: SetPagePassword :exec
UPDATE status_pages
SET password_hash = sqlc.narg(password_hash), updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL;

-- name: SoftDeletePage :exec
UPDATE status_pages
SET published = false, deleted_at = now(), updated_at = now()
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL;

-- name: ListComponents :many
-- Components whose monitor is live (a deleted monitor's component is gone), in order.
SELECT c.monitor_id, c.public_name, c.group_name, c.position, m.name AS monitor_name, m.type AS monitor_type,
       m.project_id, m.paused, m.incidents_on_status_page, m.incidents_enabled, m.created_at AS monitor_created_at, coalesce(ms.status, 'unknown')::text AS monitor_status,
       (SELECT count(*) FROM monitor_location_state AS l
        WHERE l.tenant_id = c.tenant_id AND l.monitor_id = c.monitor_id AND l.status <> 'down' AND l.consecutive_failures > 0)::integer AS failing_locations,
       (SELECT count(*) FROM monitor_location_state AS l
        WHERE l.tenant_id = c.tenant_id AND l.monitor_id = c.monitor_id AND l.status = 'down')::integer AS down_locations
FROM status_page_components AS c
JOIN monitors AS m ON m.tenant_id = c.tenant_id AND m.id = c.monitor_id AND m.deleted_at IS NULL
LEFT JOIN monitor_state AS ms ON ms.tenant_id = c.tenant_id AND ms.monitor_id = c.monitor_id
WHERE c.tenant_id = @tenant_id AND c.page_id = @page_id
ORDER BY c.position;

-- name: DeleteComponents :exec
DELETE FROM status_page_components
WHERE tenant_id = @tenant_id AND page_id = @page_id;

-- name: InsertComponent :exec
INSERT INTO status_page_components (id, tenant_id, page_id, monitor_id, public_name, group_name, position)
VALUES (@id, @tenant_id, @page_id, @monitor_id, @public_name, sqlc.narg(group_name), @position);

-- name: LiveMonitorsOf :many
-- The live monitors among the ids with their project, locked against a concurrent delete or move.
SELECT id, project_id
FROM monitors
WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]) AND deleted_at IS NULL
FOR KEY SHARE;

-- name: DeleteComponentsOfDeletedMonitors :execrows
DELETE FROM status_page_components AS c
USING monitors AS m
WHERE c.tenant_id = @tenant_id AND m.tenant_id = c.tenant_id AND m.id = c.monitor_id AND m.deleted_at IS NOT NULL;

-- name: DetachForeignComponents :many
-- A monitor moved to another project leaves the pages of its old project; organization-level
-- pages keep it. Returns the pages that lost a component.
DELETE FROM status_page_components AS c
USING status_pages AS p
WHERE c.tenant_id = @tenant_id AND c.monitor_id = @monitor_id
  AND p.tenant_id = c.tenant_id AND p.id = c.page_id
  AND p.project_id IS NOT NULL AND p.project_id <> @project_id::uuid
RETURNING c.page_id;

-- name: DailyCounts :many
-- Checks per UTC day of the given monitors (all locations together): the hourly rollups, plus the
-- raw results of the last two hours that no rollup row covers yet (the hour still open, and the
-- one just closed until compute_rollups has run), so a failure of the last minutes shows at once.
SELECT monitor_id, day, sum(total)::bigint AS total, sum(ok)::bigint AS ok
FROM (
    SELECT h.monitor_id, to_char(h.hour AT TIME ZONE 'UTC', 'YYYY-MM-DD')::text AS day, h.total, h.ok_count AS ok
    FROM result_rollups_hourly AS h
    WHERE h.tenant_id = @tenant_id AND h.monitor_id = ANY(@monitor_ids::uuid[]) AND h.hour >= @since
    UNION ALL
    SELECT c.monitor_id, to_char(c.checked_at AT TIME ZONE 'UTC', 'YYYY-MM-DD')::text, 1, c.ok::int
    FROM check_results AS c
    WHERE c.tenant_id = @tenant_id AND c.monitor_id = ANY(@monitor_ids::uuid[]) AND c.checked_at >= date_trunc('hour', now(), 'UTC') - interval '2 hours'
      AND NOT EXISTS (SELECT 1 FROM result_rollups_hourly AS r
                      WHERE r.tenant_id = c.tenant_id AND r.monitor_id = c.monitor_id AND r.location_id = c.location_id
                        AND r.hour = date_trunc('hour', c.checked_at, 'UTC')
                        -- Implied by checked_at above; without it the plan reads the old rollups too.
                        AND r.hour >= date_trunc('hour', now(), 'UTC') - interval '2 hours')
) AS u
GROUP BY monitor_id, day;

-- name: RecentIncidents :many
-- Automatic incidents of the given monitors: every open one (a merged one stays until its monitor
-- recovers, the outage is still running), and per monitor the newest resolved ones that ended after
-- since, merged ones and the ones unpublished from this page left out (at most 2000 each, so one
-- flapping monitor cannot push out the others), newest first. The archive does not matter here. The
-- heartbeat bars use all of them; the page lists fewer.
SELECT id, monitor_id, started_at, resolved_at
FROM (
    SELECT i.id, i.monitor_id, i.started_at, i.resolved_at,
           row_number() OVER (PARTITION BY i.monitor_id ORDER BY i.started_at DESC, i.id) AS n
    FROM incidents AS i
    WHERE i.tenant_id = @tenant_id AND i.monitor_id = ANY(@monitor_ids::uuid[])
      AND i.resolved_at IS NOT NULL AND i.resolved_at >= @since
      AND i.merged_into_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM incident_status_page_exclusions AS x
                      WHERE x.tenant_id = i.tenant_id AND x.incident_id = i.id AND x.status_page_id = @page_id)
) AS r
WHERE r.n <= 2000
UNION ALL
SELECT i.id, i.monitor_id, i.started_at, i.resolved_at
FROM incidents AS i
WHERE i.tenant_id = @tenant_id AND i.monitor_id = ANY(@monitor_ids::uuid[]) AND i.resolved_at IS NULL
ORDER BY started_at DESC, id;

-- name: PublishedPagesWithMonitor :many
-- Published pages that show a monitor, to refresh them in the transaction that pauses, resumes or
-- deletes it.
SELECT DISTINCT p.id
FROM status_page_components AS c
JOIN status_pages AS p ON p.tenant_id = c.tenant_id AND p.id = c.page_id
WHERE c.tenant_id = @tenant_id AND c.monitor_id = @monitor_id AND p.published AND p.deleted_at IS NULL;

-- name: ReleaseSlug :exec
-- Holds a freed address for its organization for 30 days.
INSERT INTO status_page_released_slugs (tenant_id, slug)
VALUES (@tenant_id, @slug)
ON CONFLICT (tenant_id, slug) DO UPDATE SET released_at = now();

-- name: SlugHeld :one
SELECT status_page_slug_held(@slug::text)::boolean AS held;

-- name: UpsertSnapshot :exec
INSERT INTO status_page_snapshots (page_id, tenant_id, slug, payload, etag, generated_at)
VALUES (@page_id, @tenant_id, @slug, @payload, @etag, @generated_at)
ON CONFLICT (page_id) DO UPDATE
SET slug = EXCLUDED.slug, payload = EXCLUDED.payload, etag = EXCLUDED.etag, generated_at = EXCLUDED.generated_at
-- Unchanged content is not rewritten, except to refresh generated_at every 5 minutes.
WHERE status_page_snapshots.etag IS DISTINCT FROM EXCLUDED.etag
   OR status_page_snapshots.slug IS DISTINCT FROM EXCLUDED.slug
   OR status_page_snapshots.generated_at < EXCLUDED.generated_at - interval '5 minutes';

-- name: DeleteSnapshot :exec
DELETE FROM status_page_snapshots
WHERE tenant_id = @tenant_id AND page_id = @page_id;
