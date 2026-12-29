-- +goose Up
SET LOCAL lock_timeout = '5s';

-- An automatic page has no caller. It fails without a person when nobody is on call.
ALTER TABLE pages
    ALTER COLUMN person_id DROP NOT NULL,
    ALTER COLUMN caller_id DROP NOT NULL,
    ADD COLUMN schedule_id uuid,
    DROP CONSTRAINT pages_origin_check,
    ADD CONSTRAINT pages_origin_check CHECK (origin IN ('manual', 'automatic')),
    ADD CONSTRAINT pages_caller_check CHECK ((origin = 'automatic') = (caller_id IS NULL)),
    ADD CONSTRAINT pages_person_check CHECK (person_id IS NOT NULL OR (origin = 'automatic' AND state = 'failed')),
    ADD CONSTRAINT pages_schedule_check CHECK (schedule_id IS NULL OR origin = 'automatic'),
    ADD CONSTRAINT pages_schedule_fkey FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules (tenant_id, id) ON DELETE SET NULL (schedule_id);

-- At most one running manual page for an incident, and one running automatic page for a schedule.
DROP INDEX pages_running;
CREATE UNIQUE INDEX pages_running ON pages (tenant_id, incident_id) WHERE origin = 'manual' AND state IN ('waiting', 'active');
CREATE UNIQUE INDEX pages_running_schedule ON pages (tenant_id, schedule_id) WHERE origin = 'automatic' AND state IN ('waiting', 'active');

-- An open incident that pages the schedule at due_at. The row goes when the incident joins a page, or
-- when the delay ends and there is nothing to page about.
CREATE TABLE page_plans (
    tenant_id   uuid NOT NULL REFERENCES tenants (id),
    incident_id uuid NOT NULL,
    schedule_id uuid NOT NULL,
    due_at      timestamptz NOT NULL,
    PRIMARY KEY (tenant_id, incident_id),
    FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX page_plans_due_idx ON page_plans (due_at);
CREATE INDEX page_plans_schedule_idx ON page_plans (tenant_id, schedule_id);

-- The incidents of an automatic page. pages.incident_id is the first of them.
CREATE TABLE page_incidents (
    tenant_id   uuid NOT NULL,
    page_id     uuid NOT NULL,
    incident_id uuid NOT NULL,
    PRIMARY KEY (tenant_id, page_id, incident_id),
    FOREIGN KEY (tenant_id, page_id) REFERENCES pages (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX page_incidents_incident_idx ON page_incidents (tenant_id, incident_id);

ALTER TABLE page_plans ENABLE ROW LEVEL SECURITY;
ALTER TABLE page_plans FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON page_plans
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE page_incidents ENABLE ROW LEVEL SECURITY;
ALTER TABLE page_incidents FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON page_incidents
    USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
-- due_page_plans, claim_pages and telegram_take_stale_buttons work for every organization.
CREATE POLICY owner_due_plans_read ON page_plans FOR SELECT TO proreta_owner USING (true);
CREATE POLICY owner_pages_read ON page_incidents FOR SELECT TO proreta_owner USING (true);
REVOKE ALL ON page_plans, page_incidents FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON page_plans TO proreta_worker;
GRANT SELECT, INSERT, DELETE ON page_incidents TO proreta_worker;
GRANT SELECT ON page_incidents TO proreta_api;
GRANT INSERT ON pages TO proreta_worker;
-- jobs calculates who is on call when a planned page starts.
GRANT SELECT ON on_call_rotations, on_call_overrides TO proreta_worker;

-- pages.incident_id and telegram_messages.incident_id delete their rows with the incident. An automatic
-- page is about more than its first incident, so another one takes the place.
-- +goose StatementBegin
CREATE FUNCTION pages_keep_without_incident() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path TO 'public', 'pg_temp'
    AS $$
BEGIN
    UPDATE pages AS p SET incident_id = o.incident_id
    FROM (SELECT DISTINCT ON (l.page_id) l.page_id, l.incident_id
          FROM page_incidents AS l
          JOIN incidents AS i ON i.tenant_id = l.tenant_id AND i.id = l.incident_id
          WHERE l.tenant_id = OLD.tenant_id AND l.incident_id <> OLD.id
            AND l.page_id IN (SELECT x.id FROM pages AS x WHERE x.tenant_id = OLD.tenant_id AND x.incident_id = OLD.id AND x.origin = 'automatic')
          ORDER BY l.page_id, i.resolved_at IS NOT NULL, l.incident_id) AS o
    WHERE p.tenant_id = OLD.tenant_id AND p.id = o.page_id;
    UPDATE telegram_messages AS m SET incident_id = p.incident_id
    FROM pages AS p
    WHERE m.tenant_id = OLD.tenant_id AND m.incident_id = OLD.id AND p.tenant_id = m.tenant_id AND p.id = m.page_id AND p.incident_id <> OLD.id;
    RETURN OLD;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION pages_keep_without_incident() FROM PUBLIC;
CREATE TRIGGER incidents_keep_pages BEFORE DELETE ON incidents
    FOR EACH ROW EXECUTE FUNCTION pages_keep_without_incident();

-- The incidents of an automatic page that still need somebody. A merged one counts with the state of
-- the one it was merged into: incident_id is that one, listed_id the one on the list of the page.
CREATE VIEW page_open_incidents WITH (security_invoker = true) AS
    SELECT l.tenant_id, l.page_id, l.incident_id AS listed_id, coalesce(m.id, i.id) AS incident_id
    FROM page_incidents AS l
    JOIN incidents AS i ON i.tenant_id = l.tenant_id AND i.id = l.incident_id
    LEFT JOIN incidents AS m ON m.tenant_id = i.tenant_id AND m.id = i.merged_into_id
    WHERE CASE WHEN m.id IS NOT NULL THEN m.resolved_at IS NULL AND m.acknowledged_at IS NULL
               ELSE i.resolved_at IS NULL AND i.acknowledged_at IS NULL END;
REVOKE ALL ON page_open_incidents FROM PUBLIC, proreta_api, proreta_worker;
GRANT SELECT ON page_open_incidents TO proreta_api, proreta_worker;

-- The schedules with a plan whose delay ended. A running page of the schedule takes new incidents
-- itself, so its plans wait. So does the plan of an incident with a running manual page.
-- +goose StatementBegin
CREATE FUNCTION due_page_plans(n integer) RETURNS TABLE(tenant_id uuid, schedule_id uuid)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT l.tenant_id, l.schedule_id
    FROM page_plans AS l
    WHERE l.due_at <= now()
      AND NOT EXISTS (SELECT 1 FROM pages AS p WHERE p.tenant_id = l.tenant_id AND p.schedule_id = l.schedule_id
                      AND p.origin = 'automatic' AND p.state IN ('waiting', 'active'))
      AND NOT EXISTS (SELECT 1 FROM pages AS p WHERE p.tenant_id = l.tenant_id AND p.incident_id = l.incident_id
                      AND p.origin = 'manual' AND p.state IN ('waiting', 'active'))
    GROUP BY l.tenant_id, l.schedule_id
    ORDER BY min(l.due_at)
    LIMIT least(greatest(n, 0), 100)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION due_page_plans(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION due_page_plans(integer) TO proreta_worker;

-- As before, and: an automatic page has nobody to report to, and ends when none of its incidents needs
-- somebody any more.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION claim_pages(n integer) RETURNS TABLE(tenant_id uuid, id uuid, claim_token uuid)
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
          AND ((p.caller_id IS NOT NULL AND p.reported_state <> p.state AND p.report_at <= now())
               OR (p.state IN ('waiting', 'active')
                   AND (p.next_at <= now() OR t.status <> 'active'
                        OR CASE WHEN p.origin = 'automatic' THEN NOT EXISTS (SELECT 1 FROM page_open_incidents AS o WHERE o.tenant_id = p.tenant_id AND o.page_id = p.id)
                                WHEN m.id IS NOT NULL THEN m.resolved_at IS NOT NULL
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

-- As before, and: a message of an automatic page keeps its button while one of its incidents needs
-- somebody.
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
          AND (p.state IN ('acknowledged', 'failed', 'cancelled')
               OR CASE WHEN p.origin = 'automatic' THEN p.state = 'no_answer' AND NOT EXISTS (SELECT 1 FROM page_open_incidents AS o WHERE o.tenant_id = p.tenant_id AND o.page_id = p.id)
                  ELSE (i.resolved_at IS NOT NULL AND (m.page_id IS NULL OR i.merged_into_id IS NULL))
                       OR (m.page_id IS NULL AND i.acknowledged_at IS NOT NULL)
                       OR (p.state = 'no_answer' AND i.acknowledged_at IS NOT NULL AND NOT p.incident_acknowledged)
                       OR (p.state = 'no_answer' AND (into_i.resolved_at IS NOT NULL
                           OR (into_i.acknowledged_at IS NOT NULL AND (NOT p.incident_acknowledged OR into_i.acknowledged_at > p.created_at)))) END)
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
