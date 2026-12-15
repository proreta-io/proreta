-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Everything 1.1.0 adds to the 1.0 schema, in one migration: incident management (manual and
-- security incidents, timeline, follow-ups, postmortems, findings, deadlines, approvals, settings),
-- incident notifications and their status page publication, members-only status pages, API tokens,
-- and the invitation and admin-panel changes. It replaces the migrations of the 1.1.0 release
-- candidates and keeps the version of the last of them, so a database that ran those (through
-- 1.1.0-rc.4) sees nothing pending; a 1.0.x database or a new one applies it once.
-- Expand only: the previous app version neither writes nor reads anything added here, every new
-- column is nullable or defaulted, and a trigger derives source and status for the inserts and
-- resolves of the previous app version and of the definer functions.


-- =============================================================================================
-- Incidents
-- =============================================================================================

ALTER TABLE incidents
    ADD COLUMN source text DEFAULT 'monitor' NOT NULL,
    ADD COLUMN status text DEFAULT 'open' NOT NULL,
    -- Stored for manual and security incidents only; an automatic incident's project is its
    -- monitor's current one (a stored copy would drift when the monitor moves). NULL on a manual or
    -- security incident: it belongs to the whole organization.
    ADD COLUMN project_id uuid,
    ADD COLUMN number integer,
    -- The counter the number comes from: restricted incidents count apart, so the numbers a
    -- person sees have no gaps that reveal hidden incidents.
    ADD COLUMN number_kind text DEFAULT 'incident' NOT NULL,
    ADD COLUMN title text,
    ADD COLUMN public_title text,
    ADD COLUMN severity text,
    ADD COLUMN summary text,
    ADD COLUMN commander_user_id uuid,
    ADD COLUMN created_by uuid,
    ADD COLUMN detected_at timestamptz,
    ADD COLUMN acknowledged_at timestamptz,
    ADD COLUMN mitigated_at timestamptz,
    ADD COLUMN aware_at timestamptz,
    ADD COLUMN visibility text DEFAULT 'tenant' NOT NULL,
    ADD COLUMN updated_at timestamptz DEFAULT now() NOT NULL,
    ADD COLUMN version integer DEFAULT 1 NOT NULL,
    -- A resolved incident can be archived: it leaves the default list and stays readable in the archive.
    ADD COLUMN archived_at timestamptz,
    -- An incident merged into another one: hidden from the register, the statistics and the
    -- reminders. A manual incident is resolved with the reason merged; an automatic one stays open
    -- until its monitor recovers, because the monitor's state still points at it.
    ADD COLUMN merged_into_id uuid;

UPDATE incidents
SET source = CASE WHEN specula_id IS NOT NULL THEN 'specula' ELSE source END,
    status = CASE WHEN resolved_at IS NOT NULL THEN 'resolved' ELSE status END
WHERE specula_id IS NOT NULL OR resolved_at IS NOT NULL;

ALTER TABLE incidents
    DROP CONSTRAINT incidents_resolve_reason_check,
    ADD CONSTRAINT incidents_resolve_reason_check CHECK (resolve_reason = ANY (ARRAY['recovered', 'paused', 'deleted', 'url_changed', 'location_changed', 'revoked', 'manual', 'merged'])),
    ADD CONSTRAINT incidents_source_check CHECK (source = ANY (ARRAY['monitor', 'specula', 'manual', 'security'])),
    ADD CONSTRAINT incidents_source_owner_check CHECK ((source = 'monitor') = (monitor_id IS NOT NULL) AND (source = 'specula') = (specula_id IS NOT NULL)),
    ADD CONSTRAINT incidents_status_check CHECK (status = ANY (ARRAY['open', 'investigating', 'identified', 'mitigated', 'resolved'])),
    ADD CONSTRAINT incidents_status_resolved_check CHECK ((status = 'resolved') = (resolved_at IS NOT NULL)),
    ADD CONSTRAINT incidents_manual_check CHECK ((source = ANY (ARRAY['manual', 'security'])) = (number IS NOT NULL AND title IS NOT NULL)),
    ADD CONSTRAINT incidents_number_check CHECK (number >= 1),
    ADD CONSTRAINT incidents_number_kind_check CHECK (number_kind = ANY (ARRAY['incident', 'restricted'])),
    ADD CONSTRAINT incidents_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    ADD CONSTRAINT incidents_public_title_check CHECK (char_length(public_title) BETWEEN 1 AND 200),
    ADD CONSTRAINT incidents_summary_check CHECK (char_length(summary) <= 100000),
    ADD CONSTRAINT incidents_severity_check CHECK (severity = ANY (ARRAY['sev1', 'sev2', 'sev3', 'sev4'])),
    ADD CONSTRAINT incidents_visibility_check CHECK (visibility = ANY (ARRAY['tenant', 'restricted'])),
    ADD CONSTRAINT incidents_merged_into_check CHECK (merged_into_id IS NULL OR merged_into_id <> id),
    ADD CONSTRAINT incidents_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id),
    ADD CONSTRAINT incidents_commander_fkey FOREIGN KEY (commander_user_id) REFERENCES users(id),
    ADD CONSTRAINT incidents_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id),
    ADD CONSTRAINT incidents_merged_into_fkey FOREIGN KEY (tenant_id, merged_into_id) REFERENCES incidents (tenant_id, id);

CREATE UNIQUE INDEX incidents_project_number_idx ON incidents USING btree (tenant_id, project_id, number_kind, number) WHERE (number IS NOT NULL);
CREATE INDEX incidents_project_started_idx ON incidents USING btree (tenant_id, project_id, started_at DESC) WHERE (project_id IS NOT NULL);
-- Organization incidents are numbered ORG-n per organization, apart from the project counters.
CREATE UNIQUE INDEX incidents_org_number_idx ON incidents USING btree (tenant_id, number_kind, number) WHERE (project_id IS NULL AND source = ANY (ARRAY['manual', 'security']));
CREATE INDEX incidents_merged_into_idx ON incidents USING btree (tenant_id, merged_into_id) WHERE merged_into_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION incidents_sync() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path TO 'public', 'pg_temp'
    AS $$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.specula_id IS NOT NULL THEN
            NEW.source := 'specula';
        ELSIF NEW.monitor_id IS NOT NULL THEN
            NEW.source := 'monitor';
        END IF;
    ELSE
        NEW.version := OLD.version + 1;
        NEW.updated_at := now();
    END IF;
    IF NEW.resolved_at IS NOT NULL THEN
        NEW.status := 'resolved';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION incidents_sync() FROM PUBLIC;
CREATE TRIGGER incidents_sync BEFORE INSERT OR UPDATE ON incidents FOR EACH ROW EXECUTE FUNCTION incidents_sync();

-- The api opens manual and security incidents only: it may not write monitor_id or specula_id,
-- so an automatic incident is still opened by the worker alone.
GRANT INSERT (id, tenant_id, started_at, source, status, project_id, number, number_kind, title, public_title, severity, summary,
    commander_user_id, created_by, detected_at, acknowledged_at, mitigated_at, aware_at, visibility) ON incidents TO proreta_api;
GRANT INSERT, DELETE ON incident_monitors TO proreta_api;

-- Per-project numbers of manual incidents and findings.
CREATE TABLE incident_counters (
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
    kind text NOT NULL,
    last_number integer NOT NULL,
    CONSTRAINT incident_counters_kind_check CHECK (kind = ANY (ARRAY['incident', 'restricted', 'finding'])),
    CONSTRAINT incident_counters_last_number_check CHECK (last_number >= 1),
    CONSTRAINT incident_counters_pkey PRIMARY KEY (tenant_id, project_id, kind),
    CONSTRAINT incident_counters_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
);
ALTER TABLE incident_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_counters USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_counters FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON incident_counters TO proreta_api;

-- Organization-wide numbers (incidents and findings without a project).
CREATE TABLE incident_org_counters (
    tenant_id uuid NOT NULL,
    kind text NOT NULL,
    last_number integer NOT NULL,
    CONSTRAINT incident_org_counters_kind_check CHECK (kind = ANY (ARRAY['incident', 'restricted', 'finding'])),
    CONSTRAINT incident_org_counters_last_number_check CHECK (last_number >= 1),
    CONSTRAINT incident_org_counters_pkey PRIMARY KEY (tenant_id, kind),
    CONSTRAINT incident_org_counters_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);
ALTER TABLE incident_org_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_org_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_org_counters USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_org_counters FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON incident_org_counters TO proreta_api;

-- What a person may do with the organization's incidents, and with its security findings and
-- security incidents, without any project role: read them, or read and work on them. NULL is
-- nothing extra.
ALTER TABLE memberships
    ADD COLUMN incident_access text,
    ADD CONSTRAINT memberships_incident_access_check CHECK (incident_access = ANY (ARRAY['read', 'work'])),
    ADD COLUMN security_access text,
    ADD CONSTRAINT memberships_security_access_check CHECK (security_access = ANY (ARRAY['read', 'work']));


-- =============================================================================================
-- Timeline: append-only
-- =============================================================================================

CREATE TABLE incident_events (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    at timestamptz DEFAULT now() NOT NULL,
    kind text NOT NULL,
    audience text DEFAULT 'internal' NOT NULL,
    actor_user_id uuid,
    actor_label text DEFAULT '' NOT NULL,
    body text DEFAULT '' NOT NULL,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    redacted_at timestamptz,
    redacted_by uuid,
    CONSTRAINT incident_events_kind_check CHECK (kind = ANY (ARRAY['created', 'resolved', 'status_changed', 'severity_changed', 'details_changed',
        'update_posted', 'note_added', 'evidence_added', 'acknowledged', 'commander_changed', 'monitor_linked', 'monitor_unlinked',
        'page_published', 'page_unpublished', 'tags_changed', 'followup_added', 'followup_changed', 'deadline_added', 'deadline_done',
        'postmortem_status_changed', 'postmortem_published', 'redacted', 'access_granted', 'access_revoked', 'project_linked', 'project_unlinked',
        'approval_requested', 'approval_decided', 'reopened', 'merged'])),
    CONSTRAINT incident_events_audience_check CHECK (audience = ANY (ARRAY['internal', 'public'])),
    CONSTRAINT incident_events_actor_label_check CHECK (char_length(actor_label) <= 200),
    CONSTRAINT incident_events_body_check CHECK (char_length(body) <= 20000),
    CONSTRAINT incident_events_data_check CHECK (jsonb_typeof(data) = 'object' AND pg_column_size(data) <= 8192),
    CONSTRAINT incident_events_redacted_check CHECK ((redacted_at IS NULL) OR (body = '' AND data = '{}'::jsonb)),
    CONSTRAINT incident_events_pkey PRIMARY KEY (id),
    CONSTRAINT incident_events_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT incident_events_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_events_actor_fkey FOREIGN KEY (actor_user_id) REFERENCES users(id),
    CONSTRAINT incident_events_redacted_by_fkey FOREIGN KEY (redacted_by) REFERENCES users(id)
);
CREATE INDEX incident_events_incident_idx ON incident_events USING btree (tenant_id, incident_id, at, id);
CREATE INDEX incident_events_actor_idx ON incident_events USING btree (tenant_id, actor_user_id) WHERE (actor_user_id IS NOT NULL);
ALTER TABLE incident_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_events USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_events FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT ON incident_events TO proreta_api;
GRANT INSERT ON incident_events TO proreta_worker;

-- Rows never change and are never deleted, by any role, the owner included. The exceptions are the
-- definer functions below (erasure, redaction, and the purge of a whole incident by
-- incident_delete); each marks its transaction and may change only its columns.
-- +goose StatementBegin
CREATE FUNCTION incident_events_append_only() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_mode text := current_setting('proreta.incident_events_change', true);
BEGIN
    IF TG_OP = 'DELETE' AND v_mode = 'purge' THEN
        RETURN OLD;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF v_mode = 'erase' AND NEW.actor_user_id IS NULL AND NEW.actor_label = ''
           AND ROW(NEW.id, NEW.tenant_id, NEW.incident_id, NEW.at, NEW.kind, NEW.audience, NEW.body, NEW.data, NEW.redacted_at, NEW.redacted_by)
               IS NOT DISTINCT FROM ROW(OLD.id, OLD.tenant_id, OLD.incident_id, OLD.at, OLD.kind, OLD.audience, OLD.body, OLD.data, OLD.redacted_at, OLD.redacted_by) THEN
            RETURN NEW;
        END IF;
        IF v_mode = 'redact' AND OLD.redacted_at IS NULL AND NEW.redacted_at IS NOT NULL
           AND ROW(NEW.id, NEW.tenant_id, NEW.incident_id, NEW.at, NEW.kind, NEW.audience, NEW.actor_user_id, NEW.actor_label)
               IS NOT DISTINCT FROM ROW(OLD.id, OLD.tenant_id, OLD.incident_id, OLD.at, OLD.kind, OLD.audience, OLD.actor_user_id, OLD.actor_label) THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION 'incident_events is append-only' USING ERRCODE = 'PRI01';
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION incident_events_append_only() FROM PUBLIC;
CREATE TRIGGER incident_events_append_only BEFORE UPDATE OR DELETE ON incident_events FOR EACH ROW EXECUTE FUNCTION incident_events_append_only();
CREATE TRIGGER incident_events_no_truncate BEFORE TRUNCATE ON incident_events FOR EACH STATEMENT EXECUTE FUNCTION incident_events_append_only();

-- Erasure: when a user is deleted, the timeline keeps every entry but no longer names the person,
-- in every organization. Fired by admin_delete_user's status change.
-- +goose StatementBegin
CREATE FUNCTION incident_events_erase_user() RETURNS trigger
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_prev text := current_setting('app.tenant_id', true);
    t uuid;
BEGIN
    PERFORM set_config('proreta.incident_events_change', 'erase', true);
    FOR t IN SELECT tn.id FROM tenants AS tn LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        UPDATE incident_events AS e SET actor_user_id = NULL, actor_label = ''
        WHERE e.tenant_id = t AND e.actor_user_id = NEW.id;
    END LOOP;
    PERFORM set_config('proreta.incident_events_change', '', true);
    PERFORM set_config('app.tenant_id', COALESCE(v_prev, ''), true);
    RETURN NULL;
END
$$;
-- +goose StatementEnd
ALTER FUNCTION incident_events_erase_user() OWNER TO proreta_owner;
REVOKE ALL ON FUNCTION incident_events_erase_user() FROM PUBLIC;
CREATE TRIGGER users_erase_incident_actor AFTER UPDATE OF status ON users FOR EACH ROW
    WHEN (NEW.status = 'deleted' AND OLD.status IS DISTINCT FROM 'deleted') EXECUTE FUNCTION incident_events_erase_user();

-- Redaction of one entry in the caller's organization: the text and data are replaced, the
-- original is not kept. The service writes the "redacted" marker entry in the same transaction.
-- +goose StatementBegin
CREATE FUNCTION incident_event_redact(p_event_id uuid, p_actor uuid) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    n integer;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'incident_event_redact: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    PERFORM set_config('proreta.incident_events_change', 'redact', true);
    UPDATE incident_events AS e SET body = '', data = '{}'::jsonb, redacted_at = now(), redacted_by = p_actor
    WHERE e.tenant_id = v_tenant AND e.id = p_event_id AND e.redacted_at IS NULL
      AND e.kind = ANY (ARRAY['status_changed', 'update_posted', 'note_added', 'evidence_added']);
    GET DIAGNOSTICS n = ROW_COUNT;
    PERFORM set_config('proreta.incident_events_change', '', true);
    RETURN n = 1;
END
$$;
-- +goose StatementEnd
ALTER FUNCTION incident_event_redact(uuid, uuid) OWNER TO proreta_owner;
REVOKE ALL ON FUNCTION incident_event_redact(uuid, uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION incident_event_redact(uuid, uuid) TO proreta_api;


-- =============================================================================================
-- Access list, status pages, tags, projects
-- =============================================================================================

CREATE TABLE incident_access (
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    user_id uuid NOT NULL,
    granted_by uuid,
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT incident_access_pkey PRIMARY KEY (tenant_id, incident_id, user_id),
    CONSTRAINT incident_access_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_access_user_fkey FOREIGN KEY (user_id) REFERENCES users(id),
    CONSTRAINT incident_access_granted_by_fkey FOREIGN KEY (granted_by) REFERENCES users(id)
);
CREATE INDEX incident_access_user_idx ON incident_access USING btree (tenant_id, user_id);
ALTER TABLE incident_access ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_access FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_access USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_access FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, DELETE ON incident_access TO proreta_api;

-- A manual or security incident published on a page, and what it does to the page's components
-- and daily bars.
CREATE TABLE incident_status_pages (
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    status_page_id uuid NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    impact text DEFAULT 'none' NOT NULL,
    CONSTRAINT incident_status_pages_impact_check CHECK (impact = ANY (ARRAY['none', 'degraded', 'outage'])),
    CONSTRAINT incident_status_pages_pkey PRIMARY KEY (tenant_id, incident_id, status_page_id),
    CONSTRAINT incident_status_pages_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_status_pages_page_fkey FOREIGN KEY (tenant_id, status_page_id) REFERENCES status_pages(tenant_id, id)
);
CREATE INDEX incident_status_pages_page_idx ON incident_status_pages USING btree (tenant_id, status_page_id);
ALTER TABLE incident_status_pages ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_status_pages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_status_pages USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_status_pages FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, DELETE ON incident_status_pages TO proreta_api;
GRANT UPDATE (impact) ON incident_status_pages TO proreta_api;

-- An automatic incident is shown on every status page that lists its monitor, unless the page has
-- a row here for it (a maintainer unpublished it from that page). The worker clears the exclusions
-- of an incident it reopens: a new outage is shown on every page.
CREATE TABLE incident_status_page_exclusions (
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    status_page_id uuid NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT incident_status_page_exclusions_pkey PRIMARY KEY (tenant_id, incident_id, status_page_id),
    CONSTRAINT incident_status_page_exclusions_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_status_page_exclusions_page_fkey FOREIGN KEY (tenant_id, status_page_id) REFERENCES status_pages(tenant_id, id)
);
CREATE INDEX incident_status_page_exclusions_page_idx ON incident_status_page_exclusions USING btree (tenant_id, status_page_id);
ALTER TABLE incident_status_page_exclusions ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_status_page_exclusions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_status_page_exclusions USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_status_page_exclusions FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, DELETE ON incident_status_page_exclusions TO proreta_api;
GRANT SELECT, DELETE ON incident_status_page_exclusions TO proreta_worker;

CREATE TABLE incident_tags (
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    tag text NOT NULL,
    CONSTRAINT incident_tags_tag_check CHECK (tag ~ '^[a-z0-9][a-z0-9-]{0,39}$'),
    CONSTRAINT incident_tags_pkey PRIMARY KEY (tenant_id, incident_id, tag),
    CONSTRAINT incident_tags_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
);
CREATE INDEX incident_tags_tag_idx ON incident_tags USING btree (tenant_id, tag);
ALTER TABLE incident_tags ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_tags FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_tags USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_tags FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, DELETE ON incident_tags TO proreta_api;

-- The projects an organization incident affects, named by hand (apart from the projects of its
-- linked monitors). A linked project lists the incident, and its channels are notified.
CREATE TABLE incident_projects (
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    project_id uuid NOT NULL,
    CONSTRAINT incident_projects_pkey PRIMARY KEY (incident_id, project_id),
    CONSTRAINT incident_projects_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_projects_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
);
CREATE INDEX incident_projects_project_idx ON incident_projects USING btree (tenant_id, project_id);
ALTER TABLE incident_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_projects FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_projects USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_projects FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, DELETE ON incident_projects TO proreta_api;
GRANT SELECT ON incident_projects TO proreta_worker;


-- =============================================================================================
-- Follow-ups, postmortems, findings, deadlines, approvals, settings
-- =============================================================================================

-- A follow-up belongs to an incident or to a security finding (finding_id, constrained below).
CREATE TABLE incident_followups (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    incident_id uuid,
    title text NOT NULL,
    owner_user_id uuid,
    status text DEFAULT 'outstanding' NOT NULL,
    due_on date,
    external_url text,
    notes text DEFAULT '' NOT NULL,
    created_by uuid,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    completed_at timestamptz,
    finding_id uuid,
    CONSTRAINT incident_followups_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT incident_followups_status_check CHECK (status = ANY (ARRAY['outstanding', 'completed', 'not_doing'])),
    CONSTRAINT incident_followups_completed_check CHECK ((status = 'completed') = (completed_at IS NOT NULL)),
    CONSTRAINT incident_followups_url_check CHECK (external_url ~ '^https://' AND char_length(external_url) <= 2000),
    CONSTRAINT incident_followups_notes_check CHECK (char_length(notes) <= 4000),
    CONSTRAINT incident_followups_parent_check CHECK (num_nonnulls(incident_id, finding_id) = 1),
    CONSTRAINT incident_followups_pkey PRIMARY KEY (id),
    CONSTRAINT incident_followups_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT incident_followups_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_followups_owner_fkey FOREIGN KEY (owner_user_id) REFERENCES users(id),
    CONSTRAINT incident_followups_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
);
CREATE INDEX incident_followups_incident_idx ON incident_followups USING btree (tenant_id, incident_id, created_at, id);
CREATE INDEX incident_followups_finding_idx ON incident_followups (tenant_id, finding_id, created_at, id) WHERE finding_id IS NOT NULL;
ALTER TABLE incident_followups ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_followups FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_followups USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_followups FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON incident_followups TO proreta_api;

CREATE TABLE postmortems (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    status text DEFAULT 'draft' NOT NULL,
    body_md text DEFAULT '' NOT NULL,
    public_body_md text DEFAULT '' NOT NULL,
    template_version integer DEFAULT 1 NOT NULL,
    published_at timestamptz,
    created_by uuid,
    updated_by uuid,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    CONSTRAINT postmortems_status_check CHECK (status = ANY (ARRAY['draft', 'in_review', 'approved', 'published'])),
    CONSTRAINT postmortems_published_check CHECK ((status = 'published') = (published_at IS NOT NULL)),
    CONSTRAINT postmortems_body_md_check CHECK (octet_length(body_md) <= 204800),
    CONSTRAINT postmortems_public_body_md_check CHECK (octet_length(public_body_md) <= 204800),
    CONSTRAINT postmortems_template_version_check CHECK (template_version >= 1),
    CONSTRAINT postmortems_pkey PRIMARY KEY (id),
    CONSTRAINT postmortems_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT postmortems_incident_key UNIQUE (tenant_id, incident_id),
    CONSTRAINT postmortems_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT postmortems_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id),
    CONSTRAINT postmortems_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users(id)
);
ALTER TABLE postmortems ENABLE ROW LEVEL SECURITY;
ALTER TABLE postmortems FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON postmortems USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON postmortems FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON postmortems TO proreta_api;

-- The findings register. project_id NULL: a finding of the whole organization.
CREATE TABLE security_findings (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    project_id uuid,
    number integer NOT NULL,
    title text NOT NULL,
    description text DEFAULT '' NOT NULL,
    severity text NOT NULL,
    cvss_vector text,
    cvss_score numeric(3,1),
    status text DEFAULT 'open' NOT NULL,
    component text,
    incident_id uuid,
    due_on date,
    reported_by text DEFAULT '' NOT NULL,
    created_by uuid,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    -- The person responsible for the finding.
    assignee_user_id uuid,
    CONSTRAINT security_findings_number_check CHECK (number >= 1),
    CONSTRAINT security_findings_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT security_findings_description_check CHECK (char_length(description) <= 100000),
    CONSTRAINT security_findings_severity_check CHECK (severity = ANY (ARRAY['critical', 'high', 'medium', 'low', 'info'])),
    CONSTRAINT security_findings_cvss_vector_check CHECK (cvss_vector ~ '^CVSS:[34]\.[0-9]/[A-Za-z:/]{1,200}$'),
    CONSTRAINT security_findings_cvss_score_check CHECK (cvss_score BETWEEN 0 AND 10),
    CONSTRAINT security_findings_status_check CHECK (status = ANY (ARRAY['open', 'triaged', 'in_progress', 'fixed', 'accepted', 'false_positive'])),
    CONSTRAINT security_findings_component_check CHECK (char_length(component) BETWEEN 1 AND 200),
    CONSTRAINT security_findings_reported_by_check CHECK (char_length(reported_by) <= 200),
    CONSTRAINT security_findings_pkey PRIMARY KEY (id),
    CONSTRAINT security_findings_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT security_findings_number_key UNIQUE (tenant_id, project_id, number),
    CONSTRAINT security_findings_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id),
    CONSTRAINT security_findings_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT security_findings_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id),
    CONSTRAINT security_findings_assignee_fkey FOREIGN KEY (assignee_user_id) REFERENCES users(id)
);
CREATE INDEX security_findings_project_idx ON security_findings USING btree (tenant_id, project_id, created_at DESC, id);
CREATE UNIQUE INDEX security_findings_org_number_idx ON security_findings USING btree (tenant_id, number) WHERE (project_id IS NULL);
ALTER TABLE security_findings ENABLE ROW LEVEL SECURITY;
ALTER TABLE security_findings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON security_findings USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON security_findings FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON security_findings TO proreta_api;

ALTER TABLE incident_followups
    ADD CONSTRAINT incident_followups_finding_fkey FOREIGN KEY (tenant_id, finding_id) REFERENCES security_findings(tenant_id, id);

CREATE TABLE incident_deadlines (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    label text NOT NULL,
    preset text NOT NULL,
    due_at timestamptz NOT NULL,
    done_at timestamptz,
    done_by uuid,
    created_by uuid,
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT incident_deadlines_label_check CHECK (char_length(label) BETWEEN 1 AND 120),
    CONSTRAINT incident_deadlines_preset_check CHECK (preset = ANY (ARRAY['gdpr_72h', 'nis2_early_24h', 'nis2_notification_72h', 'nis2_final_1m', 'cra_early_24h', 'cra_final_14d', 'custom'])),
    CONSTRAINT incident_deadlines_done_check CHECK ((done_at IS NULL) = (done_by IS NULL)),
    CONSTRAINT incident_deadlines_pkey PRIMARY KEY (id),
    CONSTRAINT incident_deadlines_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT incident_deadlines_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_deadlines_done_by_fkey FOREIGN KEY (done_by) REFERENCES users(id),
    CONSTRAINT incident_deadlines_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
);
CREATE INDEX incident_deadlines_incident_idx ON incident_deadlines USING btree (tenant_id, incident_id, due_at);
ALTER TABLE incident_deadlines ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_deadlines FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_deadlines USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_deadlines FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON incident_deadlines TO proreta_api;

-- A request to approve something about an incident: who asked and who decides. The kind is open
-- (new kinds need no schema change); the first is the approval of the incident itself.
CREATE TABLE incident_approvals (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    kind text NOT NULL,
    status text DEFAULT 'pending' NOT NULL,
    requested_from text DEFAULT '' NOT NULL,
    note text DEFAULT '' NOT NULL,
    requested_by uuid,
    requested_at timestamptz DEFAULT now() NOT NULL,
    decided_by uuid,
    decided_at timestamptz,
    decision_note text DEFAULT '' NOT NULL,
    CONSTRAINT incident_approvals_pkey PRIMARY KEY (id),
    CONSTRAINT incident_approvals_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT incident_approvals_kind_check CHECK (kind ~ '^[a-z][a-z_]{1,39}$'),
    CONSTRAINT incident_approvals_status_check CHECK (status = ANY (ARRAY['pending', 'approved', 'rejected'])),
    CONSTRAINT incident_approvals_requested_from_check CHECK (char_length(requested_from) <= 200),
    CONSTRAINT incident_approvals_note_check CHECK (char_length(note) <= 2000),
    CONSTRAINT incident_approvals_decision_note_check CHECK (char_length(decision_note) <= 2000),
    CONSTRAINT incident_approvals_decided_check CHECK ((status = 'pending') = (decided_at IS NULL)),
    CONSTRAINT incident_approvals_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_approvals_requested_by_fkey FOREIGN KEY (requested_by) REFERENCES users(id),
    CONSTRAINT incident_approvals_decided_by_fkey FOREIGN KEY (decided_by) REFERENCES users(id)
);
CREATE UNIQUE INDEX incident_approvals_pending_idx ON incident_approvals USING btree (tenant_id, incident_id, kind) WHERE (status = 'pending');
CREATE INDEX incident_approvals_incident_idx ON incident_approvals USING btree (tenant_id, incident_id, requested_at);
ALTER TABLE incident_approvals ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_approvals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_approvals USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_approvals FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON incident_approvals TO proreta_api;
GRANT SELECT ON incident_approvals TO proreta_worker;

-- The organization's incident settings: its own postmortem template (the built-in one is used
-- while it is unset), the text a new incident's summary starts from (unset: empty), the text a new
-- finding's description starts from (unset: the built-in one), and the window in minutes within
-- which an automatic incident that recovers and fails again is reopened instead of a new one being
-- opened (0 turns it off; a tenant without a row uses 10). The worker reads the window.
CREATE TABLE incident_settings (
    tenant_id uuid NOT NULL,
    postmortem_template text,
    updated_by uuid,
    updated_at timestamptz DEFAULT now() NOT NULL,
    incident_template text,
    finding_template text,
    reopen_window_minutes smallint DEFAULT 10 NOT NULL,
    CONSTRAINT incident_settings_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT incident_settings_template_check CHECK (char_length(postmortem_template) BETWEEN 1 AND 20000),
    CONSTRAINT incident_settings_incident_template_check CHECK (char_length(incident_template) BETWEEN 1 AND 20000),
    CONSTRAINT incident_settings_finding_template_check CHECK (char_length(finding_template) BETWEEN 1 AND 20000),
    CONSTRAINT incident_settings_reopen_window_check CHECK (reopen_window_minutes BETWEEN 0 AND 1440),
    CONSTRAINT incident_settings_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CONSTRAINT incident_settings_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users(id)
);
ALTER TABLE incident_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_settings USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_settings FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON incident_settings TO proreta_api;
GRANT SELECT ON incident_settings TO proreta_worker;

-- Plan feature: every existing plan, and every plan created later, includes incident management.
ALTER TABLE plans ALTER COLUMN features SET DEFAULT ARRAY['incident_management'];
UPDATE plans SET features = array_append(features, 'incident_management') WHERE NOT ('incident_management' = ANY (features));


-- =============================================================================================
-- Monitors
-- =============================================================================================

-- incidents_on_status_page: whether the automatic incidents of a monitor are listed on the status
-- pages that show it (off: they are still opened, notified and resolved, and the component and its
-- bars still follow the checks). incidents_enabled: whether a failing monitor opens incidents (off:
-- the checks, the status, the component and its bars still follow the results, but nothing is
-- opened or notified). Every existing monitor keeps both on.
ALTER TABLE monitors
    ADD COLUMN incidents_on_status_page boolean DEFAULT true NOT NULL,
    ADD COLUMN incidents_enabled boolean DEFAULT true NOT NULL;


-- =============================================================================================
-- Notifications of manual and security incidents
-- =============================================================================================

-- A restricted (security) incident is sent only to channels marked for it; the other subscribed
-- channels of the project never hear of it.
ALTER TABLE notification_channels ADD COLUMN allow_restricted boolean DEFAULT false NOT NULL;

ALTER TABLE notification_channels
    DROP CONSTRAINT notification_channels_events_check,
    ADD CONSTRAINT notification_channels_events_check CHECK ((cardinality(events) BETWEEN 1 AND 8) AND (events <@ ARRAY['down', 'recovered',
        'tls_expiring', 'agent_offline', 'agent_online', 'incident_opened', 'incident_updated', 'incident_resolved']));

-- Incident deliveries have neither a monitor nor a Specula.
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

-- Reminders skip a merged incident.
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


-- =============================================================================================
-- Deleting an incident
-- =============================================================================================

-- Deletes a resolved incident of the caller's organization and the incidents merged into it, with
-- their timeline, follow-ups, postmortem, deadlines, approvals, links, page exclusions and queued
-- notifications.
-- Security findings that pointed at them stay, unlinked. Returns how many incidents were deleted:
-- 0 when there is none, -1 when one of them is not resolved (nothing is changed then). The
-- service checks the caller's right first; this function only does what the role cannot.
-- +goose StatementBegin
CREATE FUNCTION incident_delete(p_incident_id uuid) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    v_ids uuid[];
    n integer;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'incident_delete: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    SELECT array_agg(i.id) INTO v_ids FROM incidents AS i
    WHERE i.tenant_id = v_tenant AND (i.id = p_incident_id OR i.merged_into_id = p_incident_id);
    IF v_ids IS NULL OR NOT (p_incident_id = ANY (v_ids)) THEN
        RETURN 0;
    END IF;
    IF EXISTS (SELECT 1 FROM incidents AS i WHERE i.tenant_id = v_tenant AND i.id = ANY (v_ids) AND i.resolved_at IS NULL) THEN
        RETURN -1;
    END IF;
    DELETE FROM notification_deliveries WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    UPDATE monitor_state SET current_incident_id = NULL WHERE tenant_id = v_tenant AND current_incident_id = ANY (v_ids);
    UPDATE security_findings SET incident_id = NULL WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_followups WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_access WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_approvals WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_deadlines WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_monitors WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_projects WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_status_pages WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_status_page_exclusions WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_tags WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM postmortems WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    PERFORM set_config('proreta.incident_events_change', 'purge', true);
    DELETE FROM incident_events WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    PERFORM set_config('proreta.incident_events_change', '', true);
    DELETE FROM incidents WHERE tenant_id = v_tenant AND id = ANY (v_ids);
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END
$$;
-- +goose StatementEnd
ALTER FUNCTION incident_delete(uuid) OWNER TO proreta_owner;
REVOKE ALL ON FUNCTION incident_delete(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION incident_delete(uuid) TO proreta_api;


-- =============================================================================================
-- Status pages
-- =============================================================================================

-- members_only: a page limited to signed-in people who belong to its project (or, for an
-- organization-level page, to the organization). It excludes a password and custom domains: the
-- session cookie exists only on the installation's host.
-- bar_source: what colours the daily bars and the state of the components of a page, the raw
-- checks (the default) or the incidents of the monitors.
ALTER TABLE status_pages
    ADD COLUMN members_only boolean DEFAULT false NOT NULL,
    ADD CONSTRAINT status_pages_members_only_no_password CHECK (NOT members_only OR password_hash IS NULL),
    ADD COLUMN bar_source text DEFAULT 'checks' NOT NULL,
    ADD CONSTRAINT status_pages_bar_source_check CHECK (bar_source IN ('checks', 'incidents'));

-- project_members had no owner read policy; status_page_member_access runs as the owner.
CREATE POLICY owner_project_member_lookup ON project_members FOR SELECT TO proreta_owner USING (true);

-- The previous renderer selects named columns, so the extra column keeps it working during the rollout.
DROP FUNCTION status_page_snapshot(text);
-- +goose StatementBegin
CREATE FUNCTION status_page_snapshot(p_slug text) RETURNS TABLE(payload jsonb, etag text, generated_at timestamp with time zone, password_hash text, members_only boolean)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT s.payload, s.etag, s.generated_at, p.password_hash, p.members_only
    FROM status_pages AS p
    JOIN status_page_snapshots AS s ON s.tenant_id = p.tenant_id AND s.page_id = p.id AND s.slug = p.slug
    JOIN tenants AS t ON t.id = p.tenant_id
    WHERE p.slug = p_slug
      AND p.published AND p.deleted_at IS NULL
      AND t.status = 'active' AND t.deleted_at IS NULL
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION status_page_snapshot(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_snapshot(text) TO proreta_statuspage;

-- What the visitor with this session token may do on a members-only page: 'ok' for a person of the
-- page's organization (any organization role covers every project) or of its project, 'forbidden'
-- for a valid session of anyone else, 'login' for no valid session or no such members-only page.
-- +goose StatementBegin
CREATE FUNCTION status_page_member_access(p_slug text, p_token_hash bytea) RETURNS text
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT COALESCE((
        SELECT CASE
            WHEN s.user_id IS NULL THEN 'login'
            WHEN EXISTS (SELECT 1 FROM memberships AS m
                         WHERE m.tenant_id = p.tenant_id AND m.user_id = s.user_id AND m.role IS NOT NULL)
              OR (p.project_id IS NOT NULL AND EXISTS (
                         SELECT 1 FROM project_members AS pm
                         WHERE pm.tenant_id = p.tenant_id AND pm.project_id = p.project_id AND pm.user_id = s.user_id))
            THEN 'ok'
            ELSE 'forbidden' END
        FROM status_pages AS p
        JOIN tenants AS t ON t.id = p.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
        LEFT JOIN LATERAL (
            SELECT se.user_id FROM sessions AS se JOIN users AS u ON u.id = se.user_id AND u.status = 'active'
            WHERE se.token_hash = p_token_hash AND se.expires_at > now()) AS s ON true
        WHERE p.slug = p_slug AND p.published AND p.deleted_at IS NULL AND p.members_only), 'login')
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION status_page_member_access(text, bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_member_access(text, bytea) TO proreta_statuspage;

-- Defence in depth: a members-only page is never served on a customer host, whatever the domain rows say.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION status_page_domain_allowed(p_host text) RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT EXISTS (
        SELECT 1
        FROM status_page_domains AS d
        JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
        JOIN tenants AS t ON t.id = d.tenant_id
        WHERE d.host = p_host
          AND d.state IN ('verified', 'active') AND d.disabled_at IS NULL AND d.released_at IS NULL
          AND p.deleted_at IS NULL AND NOT p.members_only
          AND t.status = 'active' AND t.deleted_at IS NULL)
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION status_page_domain_lookup(p_host text) RETURNS TABLE(slug text)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT p.slug
    FROM status_page_domains AS d
    JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
    JOIN tenants AS t ON t.id = d.tenant_id
    WHERE d.host = p_host
      AND d.state IN ('verified', 'active') AND d.disabled_at IS NULL AND d.released_at IS NULL
      AND p.published AND p.deleted_at IS NULL AND NOT p.members_only
      AND t.status = 'active' AND t.deleted_at IS NULL
$$;
-- +goose StatementEnd

-- The snapshot builder (api and jobs) reads published incidents only through the next three
-- functions, which return public fields alone: the public title, status and times, the linked
-- monitors (to name components of the page), the published postmortem's public text, the public
-- updates and the impact on the page. Internal titles, summaries, notes and restricted details
-- never leave the incidents tables.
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

-- The impact of each incident on the page, through its own function so status_page_incidents keeps
-- the shape the previous version scans. Same filters: only incidents allowed on a page are returned.
-- +goose StatementBegin
CREATE FUNCTION status_page_incident_impacts(p_page_id uuid)
    RETURNS TABLE(incident_id uuid, impact text)
    LANGUAGE plpgsql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incident_impacts: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT sp.incident_id, sp.impact
    FROM incident_status_pages AS sp
    JOIN incidents AS i ON i.tenant_id = sp.tenant_id AND i.id = sp.incident_id
    WHERE sp.tenant_id = v_tenant AND sp.status_page_id = p_page_id
      AND i.source = ANY (ARRAY['manual', 'security']) AND i.public_title IS NOT NULL AND i.visibility = 'tenant';
END
$$;
-- +goose StatementEnd
ALTER FUNCTION status_page_incident_impacts(uuid) OWNER TO proreta_owner;
REVOKE ALL ON FUNCTION status_page_incident_impacts(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION status_page_incident_impacts(uuid) TO proreta_api, proreta_worker;


-- =============================================================================================
-- API tokens
-- =============================================================================================

-- A credential of a machine client (script, CI, MCP) that acts as one user in one organization.
-- Only the SHA-256 of the token is stored. Removing the membership removes its tokens.
CREATE TABLE api_tokens (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    name text NOT NULL,
    scope text NOT NULL,
    token_hash bytea NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    expires_at timestamptz NOT NULL,
    last_used_at timestamptz,
    revoked_at timestamptz,
    CONSTRAINT api_tokens_pkey PRIMARY KEY (tenant_id, id),
    CONSTRAINT api_tokens_token_hash_key UNIQUE (token_hash),
    CONSTRAINT api_tokens_token_hash_check CHECK ((length(token_hash) = 32)),
    CONSTRAINT api_tokens_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100))),
    CONSTRAINT api_tokens_scope_check CHECK ((scope = ANY (ARRAY['read'::text, 'write'::text]))),
    CONSTRAINT api_tokens_tenant_id_user_id_fkey FOREIGN KEY (tenant_id, user_id) REFERENCES memberships(tenant_id, user_id) ON DELETE CASCADE
);
CREATE INDEX api_tokens_tenant_user_idx ON api_tokens USING btree (tenant_id, user_id);
ALTER TABLE api_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE ONLY api_tokens FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON api_tokens USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
CREATE POLICY owner_api_token_lookup ON api_tokens FOR SELECT TO proreta_owner USING (true);
REVOKE ALL ON api_tokens FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT ON api_tokens TO proreta_api;
GRANT UPDATE (revoked_at, last_used_at) ON api_tokens TO proreta_api;

-- The bearer carries no tenant, so the lookup runs before app.tenant_id is known, like the session
-- lookup. A revoked, expired or foreign-state token finds nothing.
-- +goose StatementBegin
CREATE FUNCTION auth_lookup_api_token(p_token_hash bytea) RETURNS TABLE(id uuid, user_id uuid, tenant_id uuid, scope text, name text, expires_at timestamp with time zone, last_used_at timestamp with time zone)
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT k.id, k.user_id, k.tenant_id, k.scope, k.name, k.expires_at, k.last_used_at
    FROM api_tokens AS k
    JOIN users AS u ON u.id = k.user_id
    JOIN tenants AS t ON t.id = k.tenant_id
    WHERE k.token_hash = p_token_hash
      AND k.revoked_at IS NULL
      AND k.expires_at > now()
      AND u.status = 'active'
      AND t.status = 'active'
      AND t.deleted_at IS NULL
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_lookup_api_token(bytea) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_lookup_api_token(bytea) TO proreta_api;

-- A password change or reset, a deactivation and a deletion end the user's sessions and API
-- tokens, so a leaked token does not outlive the password that was changed. The return value is
-- the number of sessions removed.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION auth_revoke_user_sessions(p_user_id uuid) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
    total  integer := 0;
BEGIN
    FOR t IN SELECT s.tenant_id FROM sessions AS s WHERE s.user_id = p_user_id
             UNION SELECT k.tenant_id FROM api_tokens AS k WHERE k.user_id = p_user_id AND k.revoked_at IS NULL LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        DELETE FROM sessions AS s WHERE s.tenant_id = t AND s.user_id = p_user_id;
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
        UPDATE api_tokens AS k SET revoked_at = now() WHERE k.tenant_id = t AND k.user_id = p_user_id AND k.revoked_at IS NULL;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN total;
END
$$;
-- +goose StatementEnd


-- =============================================================================================
-- Invitations and the admin panel
-- =============================================================================================

-- An invitation works only while the person who created it is active: deleting the person already
-- revokes their open links (admin_delete_user), leaving or being removed from the organization
-- revokes them in the application, and deactivating the person revokes them here.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION admin_set_user_status(p_actor uuid, p_user_id uuid, p_status text, p_audit_id uuid, p_ip inet) RETURNS TABLE(changed boolean, sessions_revoked integer)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
#variable_conflict use_column
DECLARE
    caller   text := current_setting('app.tenant_id', true);
    v_link_tenant uuid;
    v_status text;
    v_system boolean;
    v_tenant uuid;
    v_n      integer := 0;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_status IS NULL OR p_status NOT IN ('active', 'disabled') THEN
        RAISE EXCEPTION 'admin: invalid status' USING ERRCODE = 'PRA04';
    END IF;
    SELECT u.status, u.is_system_admin INTO v_status, v_system FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    -- a deleted account is gone for the panel, it cannot be enabled again
    IF NOT FOUND OR v_status = 'deleted' THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_status = p_status THEN
        RETURN QUERY SELECT false, 0;
        RETURN;
    END IF;
    IF p_status = 'disabled' AND v_system THEN
        RAISE EXCEPTION 'admin: the system admin cannot be disabled' USING ERRCODE = 'PRA07';
    END IF;
    IF p_status = 'disabled' THEN
        -- serialise the owner check per organization: without it two calls for the two owners both see the other as active
        PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id AND m.role = 'owner') ORDER BY tn.id FOR UPDATE;
    END IF;
    -- an organization must keep an active owner (the same rule as removing or demoting the last one)
    IF p_status = 'disabled' AND EXISTS (
        SELECT 1 FROM memberships AS m JOIN tenants AS t ON t.id = m.tenant_id
        WHERE m.user_id = p_user_id AND m.role = 'owner' AND t.deleted_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                          WHERE o.tenant_id = m.tenant_id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active')) THEN
        RAISE EXCEPTION 'admin: the user is the only active owner of an organization' USING ERRCODE = 'PRA35';
    END IF;
    UPDATE users SET status = p_status, updated_at = now() WHERE id = p_user_id;
    IF p_status = 'disabled' THEN
        SELECT count(*)::integer INTO v_n FROM sessions AS s WHERE s.user_id = p_user_id AND s.expires_at > now();
        PERFORM auth_revoke_user_sessions(p_user_id);
        -- links the person handed out must not outlive their access; enabling again does not bring them back
        FOR v_link_tenant IN SELECT DISTINCT i.tenant_id FROM invitations AS i
                 WHERE i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
            PERFORM set_config('app.tenant_id', v_link_tenant::text, true);
            UPDATE invitations AS i SET revoked_at = now()
            WHERE i.tenant_id = v_link_tenant AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        END LOOP;
        PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    END IF;
    v_tenant := admin_user_audit_tenant(p_user_id);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id,
                            CASE p_status WHEN 'disabled' THEN 'admin.user.disabled' ELSE 'admin.user.enabled' END,
                            'user', p_user_id::text,
                            CASE p_status WHEN 'disabled' THEN jsonb_build_object('sessionsRevoked', v_n) ELSE '{}'::jsonb END, p_ip);
    END IF;
    RETURN QUERY SELECT true, v_n;
END
$$;
-- +goose StatementEnd

-- Open links whose creator is already gone: disabled or deleted, or no longer a member of the
-- organization (the platform admin creates owner links without being one).
-- +goose StatementBegin
DO $$
DECLARE
    t uuid;
BEGIN
    FOR t IN SELECT DISTINCT i.tenant_id FROM invitations AS i WHERE i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        UPDATE invitations AS i SET revoked_at = now()
        FROM users AS u
        WHERE i.tenant_id = t AND u.id = i.created_by AND i.accepted_at IS NULL AND i.revoked_at IS NULL
          AND (u.status <> 'active'
               OR (NOT u.is_platform_admin
                   AND NOT EXISTS (SELECT 1 FROM memberships AS m WHERE m.tenant_id = t AND m.user_id = u.id)));
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true);
END
$$;
-- +goose StatementEnd

-- Revokes the open invitation links a user created, in every organization. Used when a changed
-- PRORETA_ADMIN_LOGIN disables the previous admin: their links must not outlive their access,
-- the same rule as disabling a user in the admin panel. Returns the number of links revoked.
-- +goose StatementBegin
CREATE FUNCTION auth_revoke_user_invitations(p_user_id uuid) RETURNS integer
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
    total  integer := 0;
BEGIN
    FOR t IN SELECT DISTINCT i.tenant_id FROM invitations AS i
             WHERE i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        UPDATE invitations AS i SET revoked_at = now()
        WHERE i.tenant_id = t AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN total;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth_revoke_user_invitations(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION auth_revoke_user_invitations(uuid) TO proreta_api;

-- The refusal to delete the only active owner names the organizations (DETAIL, read by the API),
-- so the admin knows where to make another member an owner.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION admin_delete_user(p_actor uuid, p_user_id uuid, p_audit_id uuid, p_ip inet) RETURNS TABLE(changed boolean, sessions_revoked integer, memberships_removed integer, identities_removed integer)
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
#variable_conflict use_column
DECLARE
    caller   text := current_setting('app.tenant_id', true);
    v_status text;
    v_admin  boolean;
    v_system boolean;
    v_tenant uuid;
    t        uuid;
    n        integer;
    v_sessions   integer;
    v_members    integer := 0;
    v_identities integer;
    v_orgs       text;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT u.status, u.is_platform_admin, u.is_system_admin INTO v_status, v_admin, v_system
    FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_status = 'deleted' THEN
        RETURN QUERY SELECT false, 0, 0, 0;
        RETURN;
    END IF;
    IF v_system THEN
        RAISE EXCEPTION 'admin: the system admin cannot be deleted' USING ERRCODE = 'PRA07';
    END IF;
    -- also covers deleting oneself: the actor is a platform admin
    IF v_admin THEN
        RAISE EXCEPTION 'admin: revoke platform admin before deleting the user' USING ERRCODE = 'PRA36';
    END IF;
    -- serialise the owner check per organization: without it two calls for the two owners both see the other as active
    PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id AND m.role = 'owner') ORDER BY tn.id FOR UPDATE;
    -- an organization must keep an active owner (the predicate of admin_set_user_status)
    SELECT string_agg(tn.name, ', ' ORDER BY tn.name) INTO v_orgs
    FROM memberships AS m JOIN tenants AS tn ON tn.id = m.tenant_id
    WHERE m.user_id = p_user_id AND m.role = 'owner' AND tn.deleted_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                      WHERE o.tenant_id = m.tenant_id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active');
    IF v_orgs IS NOT NULL THEN
        RAISE EXCEPTION 'admin: the user is the only active owner of %', v_orgs USING ERRCODE = 'PRA35', DETAIL = v_orgs;
    END IF;
    -- the audit tenant is read while the memberships still exist
    v_tenant := admin_user_audit_tenant(p_user_id);
    SELECT count(*)::integer INTO v_sessions FROM sessions AS s WHERE s.user_id = p_user_id AND s.expires_at > now();
    PERFORM auth_revoke_user_sessions(p_user_id);
    -- tenant tables are row-level secured: one tenant at a time, deleted organizations included
    FOR t IN SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id
             UNION SELECT i.tenant_id FROM invitations AS i WHERE i.accepted_by = p_user_id OR i.created_by = p_user_id LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        DELETE FROM project_members AS pm WHERE pm.tenant_id = t AND pm.user_id = p_user_id;
        -- the label and the address hash of an accepted invitation name a person
        UPDATE invitations AS i SET label = '', email_hash = NULL WHERE i.tenant_id = t AND i.accepted_by = p_user_id AND (i.label <> '' OR i.email_hash IS NOT NULL);
        -- links the person handed out must not outlive the person
        UPDATE invitations AS i SET revoked_at = now() WHERE i.tenant_id = t AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        DELETE FROM memberships AS m WHERE m.tenant_id = t AND m.user_id = p_user_id;
        GET DIAGNOSTICS n = ROW_COUNT;
        v_members := v_members + n;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    DELETE FROM auth_identities AS ai WHERE ai.user_id = p_user_id;
    GET DIAGNOSTICS v_identities = ROW_COUNT;
    DELETE FROM email_verifications AS ev WHERE ev.user_id = p_user_id;
    DELETE FROM password_resets AS pr WHERE pr.user_id = p_user_id;
    UPDATE users
    SET email = 'deleted-' || p_user_id::text || '@deleted.invalid', display_name = '', password_hash = NULL,
        configured_password_hash = NULL, email_verified_at = NULL, password_changed_at = NULL, password_must_change = false,
        status = 'deleted', deleted_at = now(), updated_at = now()
    WHERE id = p_user_id;
    PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.user.deleted', 'user', p_user_id::text,
                        jsonb_build_object('sessionsRevoked', v_sessions, 'membershipsRemoved', v_members, 'identitiesRemoved', v_identities), p_ip);
    RETURN QUERY SELECT true, v_sessions, v_members, v_identities;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin_delete_user(uuid,uuid,uuid,inet) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin_delete_user(uuid,uuid,uuid,inet) TO proreta_api;
