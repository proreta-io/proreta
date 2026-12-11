-- name: InsertApproval :exec
INSERT INTO incident_approvals (id, tenant_id, incident_id, kind, requested_from, note, requested_by)
VALUES (@id, @tenant_id, @incident_id, @kind, @requested_from, @note, @requested_by);

-- name: ListApprovals :many
SELECT a.id, a.kind, a.status, a.requested_from, a.note, a.requested_by,
       COALESCE(NULLIF(ru.display_name, ''), ru.email, '')::text AS requested_by_name, a.requested_at,
       a.decided_by, COALESCE(NULLIF(du.display_name, ''), du.email, '')::text AS decided_by_name, a.decided_at, a.decision_note
FROM incident_approvals AS a
LEFT JOIN users AS ru ON ru.id = a.requested_by
LEFT JOIN users AS du ON du.id = a.decided_by
WHERE a.tenant_id = @tenant_id AND a.incident_id = @incident_id
ORDER BY a.requested_at DESC, a.id DESC;

-- name: PendingApprovals :many
SELECT incident_id, kind FROM incident_approvals
WHERE tenant_id = @tenant_id AND status = 'pending' AND incident_id = ANY(@incident_ids::uuid[])
ORDER BY requested_at;

-- name: PostmortemStatuses :many
SELECT incident_id, status FROM postmortems WHERE tenant_id = @tenant_id AND incident_id = ANY(@incident_ids::uuid[]);

-- name: DecideApproval :one
UPDATE incident_approvals SET status = @status, decided_by = @decided_by, decided_at = now(), decision_note = @decision_note
WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND id = @id AND status = 'pending'
RETURNING kind;

-- name: ApprovalExists :one
SELECT EXISTS (SELECT 1 FROM incident_approvals WHERE tenant_id = @tenant_id AND incident_id = @incident_id AND id = @id);

-- name: GetPostmortemTemplateText :one
SELECT postmortem_template FROM incident_settings WHERE tenant_id = @tenant_id;

-- name: SetPostmortemTemplateText :exec
INSERT INTO incident_settings (tenant_id, postmortem_template, updated_by) VALUES (@tenant_id, @body, @updated_by)
ON CONFLICT (tenant_id) DO UPDATE SET postmortem_template = EXCLUDED.postmortem_template, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ResetPostmortemTemplateText :exec
UPDATE incident_settings SET postmortem_template = NULL, updated_by = @updated_by, updated_at = now() WHERE tenant_id = @tenant_id;

-- name: GetIncidentTemplateText :one
SELECT incident_template FROM incident_settings WHERE tenant_id = @tenant_id;

-- name: SetIncidentTemplateText :exec
INSERT INTO incident_settings (tenant_id, incident_template, updated_by) VALUES (@tenant_id, @body, @updated_by)
ON CONFLICT (tenant_id) DO UPDATE SET incident_template = EXCLUDED.incident_template, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ResetIncidentTemplateText :exec
UPDATE incident_settings SET incident_template = NULL, updated_by = @updated_by, updated_at = now() WHERE tenant_id = @tenant_id;

-- name: GetFindingTemplateText :one
SELECT finding_template FROM incident_settings WHERE tenant_id = @tenant_id;

-- name: SetFindingTemplateText :exec
INSERT INTO incident_settings (tenant_id, finding_template, updated_by) VALUES (@tenant_id, @body, @updated_by)
ON CONFLICT (tenant_id) DO UPDATE SET finding_template = EXCLUDED.finding_template, updated_by = EXCLUDED.updated_by, updated_at = now();

-- name: ResetFindingTemplateText :exec
UPDATE incident_settings SET finding_template = NULL, updated_by = @updated_by, updated_at = now() WHERE tenant_id = @tenant_id;

-- Follow-ups of a security finding -------------------------------------------------------------

-- name: CountFindingFollowups :one
SELECT count(*)::int FROM incident_followups WHERE tenant_id = @tenant_id AND finding_id = @finding_id;

-- name: InsertFindingFollowup :exec
INSERT INTO incident_followups (id, tenant_id, finding_id, title, owner_user_id, due_on, external_url, notes, created_by)
VALUES (@id, @tenant_id, @finding_id, @title, @owner_user_id, @due_on, @external_url, @notes, @created_by);

-- name: ListFindingFollowups :many
SELECT id, incident_id, title, owner_user_id, status, due_on, external_url, notes, created_by, created_at, updated_at, completed_at, finding_id
FROM incident_followups WHERE tenant_id = @tenant_id AND finding_id = @finding_id ORDER BY created_at, id;

-- name: FindingFollowupCounts :many
-- Outstanding follow-ups of the given findings, and how many are past their due day.
SELECT finding_id::uuid AS finding_id, count(*)::int AS open,
       count(*) FILTER (WHERE due_on < (now() AT TIME ZONE 'UTC')::date)::int AS overdue
FROM incident_followups
WHERE tenant_id = @tenant_id AND finding_id = ANY(@finding_ids::uuid[]) AND status = 'outstanding'
GROUP BY finding_id;

-- name: SetReopenWindow :exec
INSERT INTO incident_settings (tenant_id, reopen_window_minutes, updated_by) VALUES (@tenant_id, @minutes, @updated_by)
ON CONFLICT (tenant_id) DO UPDATE SET reopen_window_minutes = EXCLUDED.reopen_window_minutes, updated_by = EXCLUDED.updated_by, updated_at = now();
