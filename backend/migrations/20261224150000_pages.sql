-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A page is a call to one person about one incident. key makes a repeated request find the same page.
-- incident_acknowledged is the state of the incident when the page started: only a later
-- acknowledge answers the page. reported_state is the last state the caller was told.
CREATE TABLE pages (
    tenant_id             uuid NOT NULL REFERENCES tenants (id),
    id                    uuid NOT NULL,
    key                   text NOT NULL CHECK (char_length(key) BETWEEN 1 AND 200),
    origin                text NOT NULL CHECK (origin IN ('manual')),
    method                text NOT NULL CHECK (method IN ('telegram')),
    incident_id           uuid NOT NULL,
    incident_acknowledged boolean NOT NULL,
    person_id             uuid NOT NULL REFERENCES users (id),
    caller_id             uuid NOT NULL REFERENCES users (id),
    reason                text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    state                 text NOT NULL DEFAULT 'waiting'
        CHECK (state IN ('waiting', 'active', 'acknowledged', 'no_answer', 'failed', 'cancelled')),
    detail                text CHECK (detail ~ '^[a-z][a-z_]{0,39}$'),
    attempts              integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    next_at               timestamptz NOT NULL DEFAULT now(),
    reported_state        text NOT NULL DEFAULT 'waiting',
    report_at             timestamptz NOT NULL DEFAULT now(),
    claim_token           uuid,
    lease_until           timestamptz,
    created_at            timestamptz NOT NULL DEFAULT now(),
    ended_at              timestamptz,
    PRIMARY KEY (tenant_id, id),
    CONSTRAINT pages_key UNIQUE (tenant_id, key),
    FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents (tenant_id, id) ON DELETE CASCADE,
    CHECK ((claim_token IS NULL) = (lease_until IS NULL)),
    CHECK ((ended_at IS NULL) = (state IN ('waiting', 'active')))
);
-- At most one running page for an incident.
CREATE UNIQUE INDEX pages_running ON pages (tenant_id, incident_id) WHERE state IN ('waiting', 'active');
CREATE INDEX pages_incident_idx ON pages (tenant_id, incident_id);
CREATE INDEX pages_work_idx ON pages (created_at) WHERE state IN ('waiting', 'active') OR reported_state <> state;

ALTER TABLE pages ENABLE ROW LEVEL SECURITY;
ALTER TABLE pages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pages
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
-- claim_pages and telegram_take_stale_buttons work for every organization.
CREATE POLICY owner_pages_read ON pages FOR SELECT TO proreta_owner USING (true);
CREATE POLICY owner_pages_claim ON pages FOR UPDATE TO proreta_owner USING (true) WITH CHECK (true);
REVOKE ALL ON pages FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON pages TO proreta_api;
GRANT SELECT, UPDATE ON pages TO proreta_worker;

-- The organizations take turns: the oldest page of each one first. A merged incident counts with the
-- state of the one it was merged into. An acknowledge from before a page does not end the page if its
-- incident was acknowledged already. A page of a suspended organization is claimed to end it.
-- +goose StatementBegin
CREATE FUNCTION claim_pages(n integer) RETURNS TABLE(tenant_id uuid, id uuid, claim_token uuid)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    WITH due AS (
        SELECT p.tenant_id, p.id, p.created_at,
               row_number() OVER (PARTITION BY p.tenant_id ORDER BY p.created_at, p.id) AS turn
        FROM pages AS p
        JOIN tenants AS t ON t.id = p.tenant_id AND t.deleted_at IS NULL
        JOIN incidents AS i ON i.tenant_id = p.tenant_id AND i.id = p.incident_id
        LEFT JOIN incidents AS m ON m.tenant_id = i.tenant_id AND m.id = i.merged_into_id
        WHERE (p.state IN ('waiting', 'active') OR p.reported_state <> p.state)
          AND (p.lease_until IS NULL OR p.lease_until <= now())
          AND ((p.reported_state <> p.state AND p.report_at <= now())
               OR (p.state IN ('waiting', 'active')
                   AND (p.next_at <= now() OR t.status <> 'active'
                        OR CASE WHEN m.id IS NOT NULL THEN m.resolved_at IS NOT NULL
                                     OR (m.acknowledged_at IS NOT NULL AND (NOT p.incident_acknowledged OR m.acknowledged_at > p.created_at))
                                ELSE i.resolved_at IS NOT NULL OR (i.acknowledged_at IS NOT NULL AND NOT p.incident_acknowledged) END)))
    ), picked AS (
        SELECT d.tenant_id, d.id FROM due AS d
        ORDER BY d.turn, d.created_at, d.id
        LIMIT least(greatest(n, 0), 100)
    ), ready AS (
        SELECT p.tenant_id, p.id
        FROM pages AS p
        JOIN picked ON picked.tenant_id = p.tenant_id AND picked.id = p.id
        WHERE p.lease_until IS NULL OR p.lease_until <= now()
        FOR UPDATE OF p SKIP LOCKED
    )
    UPDATE pages AS p
    SET claim_token = gen_random_uuid(), lease_until = now() + interval '1 minute'
    FROM ready
    WHERE p.tenant_id = ready.tenant_id AND p.id = ready.id
    RETURNING p.tenant_id, p.id, p.claim_token
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION claim_pages(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION claim_pages(integer) TO proreta_worker;

-- How to reach a person of the current organization (app.tenant_id): a member, or somebody in one of its
-- pages. No row for anybody else. chat_id is null when the bot must not write to the person: no link, no
-- active account, or no member any more. name is the display name, which can be empty.
-- +goose StatementBegin
CREATE FUNCTION page_contact(p_user uuid) RETURNS TABLE(name text, member boolean, chat_id bigint, bot_id bigint)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT u.display_name, m.user_id IS NOT NULL, a.telegram_user_id, a.bot_id
    FROM users AS u
    LEFT JOIN memberships AS m ON m.user_id = u.id AND u.status = 'active'
         AND m.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
    LEFT JOIN telegram_accounts AS a ON a.user_id = m.user_id AND NOT u.password_must_change
    WHERE u.id = p_user
      AND (m.user_id IS NOT NULL
           OR EXISTS (SELECT 1 FROM pages AS p WHERE p.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
                      AND (p.person_id = p_user OR p.caller_id = p_user)))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION page_contact(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION page_contact(uuid) TO proreta_api, proreta_worker;

-- A message of a page keeps its button while the person can still answer the page.
ALTER TABLE telegram_messages
    ADD COLUMN page_id uuid,
    ADD CONSTRAINT telegram_messages_page_fkey FOREIGN KEY (tenant_id, page_id) REFERENCES pages (tenant_id, id) ON DELETE CASCADE;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION telegram_take_stale_buttons(n integer) RETURNS TABLE(bot_id bigint, chat_id text, message_id bigint)
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    WITH old AS (
        DELETE FROM telegram_messages AS m
        USING incidents AS i
        WHERE i.tenant_id = m.tenant_id AND i.id = m.incident_id AND NOT m.has_button
          AND i.resolved_at < now() - interval '1 day'
    ), stale AS (
        SELECT m.tenant_id, m.id
        FROM telegram_messages AS m
        JOIN incidents AS i ON i.tenant_id = m.tenant_id AND i.id = m.incident_id
        LEFT JOIN incidents AS into_i ON into_i.tenant_id = i.tenant_id AND into_i.id = i.merged_into_id
        LEFT JOIN pages AS p ON p.tenant_id = m.tenant_id AND p.id = m.page_id
        WHERE m.has_button
          AND ((i.resolved_at IS NOT NULL AND (m.page_id IS NULL OR i.merged_into_id IS NULL))
               OR (m.page_id IS NULL AND i.acknowledged_at IS NOT NULL)
               OR p.state IN ('acknowledged', 'failed', 'cancelled')
               OR (p.state = 'no_answer' AND i.acknowledged_at IS NOT NULL AND NOT p.incident_acknowledged)
               OR (p.state = 'no_answer' AND (into_i.resolved_at IS NOT NULL
                   OR (into_i.acknowledged_at IS NOT NULL AND (NOT p.incident_acknowledged OR into_i.acknowledged_at > p.created_at)))))
        ORDER BY m.created_at
        LIMIT least(greatest(n, 0), 100)
        FOR UPDATE OF m SKIP LOCKED
    )
    UPDATE telegram_messages AS m SET has_button = false
    FROM stale
    WHERE m.tenant_id = stale.tenant_id AND m.id = stale.id
    RETURNING m.bot_id, m.chat_id, m.message_id
$$;
-- +goose StatementEnd

ALTER TABLE incident_events
    DROP CONSTRAINT incident_events_kind_check,
    ADD CONSTRAINT incident_events_kind_check CHECK (kind = ANY (ARRAY['created', 'resolved', 'status_changed', 'severity_changed', 'details_changed',
        'update_posted', 'note_added', 'evidence_added', 'acknowledged', 'commander_changed', 'monitor_linked', 'monitor_unlinked',
        'page_published', 'page_unpublished', 'tags_changed', 'followup_added', 'followup_changed', 'deadline_added', 'deadline_done',
        'postmortem_status_changed', 'postmortem_published', 'redacted', 'access_granted', 'access_revoked', 'project_linked', 'project_unlinked',
        'approval_requested', 'approval_decided', 'reopened', 'merged', 'paged', 'page_ended']));
