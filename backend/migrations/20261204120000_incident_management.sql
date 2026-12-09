-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Incident management: manual and security incidents in the same incidents table as the automatic
-- ones, an append-only timeline, follow-ups, postmortems, a findings register and deadlines.
-- Expand only: every new column is nullable or defaulted, and a trigger derives source and status
-- for the inserts and resolves of the previous app version and of the definer functions.

-- ---------------------------------------------------------------------------------------------
-- incidents
-- ---------------------------------------------------------------------------------------------

ALTER TABLE incidents
    ADD COLUMN source text DEFAULT 'monitor' NOT NULL,
    ADD COLUMN status text DEFAULT 'open' NOT NULL,
    -- Stored for manual and security incidents only; an automatic incident's project is its
    -- monitor's current one (a stored copy would drift when the monitor moves).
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
    ADD COLUMN version integer DEFAULT 1 NOT NULL;

UPDATE incidents
SET source = CASE WHEN specula_id IS NOT NULL THEN 'specula' ELSE source END,
    status = CASE WHEN resolved_at IS NOT NULL THEN 'resolved' ELSE status END
WHERE specula_id IS NOT NULL OR resolved_at IS NOT NULL;

ALTER TABLE incidents
    DROP CONSTRAINT incidents_resolve_reason_check,
    ADD CONSTRAINT incidents_resolve_reason_check CHECK (resolve_reason = ANY (ARRAY['recovered', 'paused', 'deleted', 'url_changed', 'location_changed', 'revoked', 'manual'])),
    ADD CONSTRAINT incidents_source_check CHECK (source = ANY (ARRAY['monitor', 'specula', 'manual', 'security'])),
    ADD CONSTRAINT incidents_source_owner_check CHECK ((source = 'monitor') = (monitor_id IS NOT NULL) AND (source = 'specula') = (specula_id IS NOT NULL)),
    ADD CONSTRAINT incidents_status_check CHECK (status = ANY (ARRAY['open', 'investigating', 'identified', 'mitigated', 'resolved'])),
    ADD CONSTRAINT incidents_status_resolved_check CHECK ((status = 'resolved') = (resolved_at IS NOT NULL)),
    ADD CONSTRAINT incidents_manual_check CHECK ((source = ANY (ARRAY['manual', 'security'])) = (project_id IS NOT NULL AND number IS NOT NULL AND title IS NOT NULL)),
    ADD CONSTRAINT incidents_number_check CHECK (number >= 1),
    ADD CONSTRAINT incidents_number_kind_check CHECK (number_kind = ANY (ARRAY['incident', 'restricted'])),
    ADD CONSTRAINT incidents_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    ADD CONSTRAINT incidents_public_title_check CHECK (char_length(public_title) BETWEEN 1 AND 200),
    ADD CONSTRAINT incidents_summary_check CHECK (char_length(summary) <= 10000),
    ADD CONSTRAINT incidents_severity_check CHECK (severity = ANY (ARRAY['sev1', 'sev2', 'sev3', 'sev4'])),
    ADD CONSTRAINT incidents_visibility_check CHECK (visibility = ANY (ARRAY['tenant', 'restricted'])),
    ADD CONSTRAINT incidents_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id),
    ADD CONSTRAINT incidents_commander_fkey FOREIGN KEY (commander_user_id) REFERENCES users(id),
    ADD CONSTRAINT incidents_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id);

CREATE UNIQUE INDEX incidents_project_number_idx ON incidents USING btree (tenant_id, project_id, number_kind, number) WHERE (number IS NOT NULL);
CREATE INDEX incidents_project_started_idx ON incidents USING btree (tenant_id, project_id, started_at DESC) WHERE (project_id IS NOT NULL);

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

-- ---------------------------------------------------------------------------------------------
-- Per-project numbers of manual incidents and findings
-- ---------------------------------------------------------------------------------------------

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

-- ---------------------------------------------------------------------------------------------
-- Timeline: append-only
-- ---------------------------------------------------------------------------------------------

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
        'postmortem_status_changed', 'postmortem_published', 'redacted', 'access_granted', 'access_revoked'])),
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

-- Rows never change and are never deleted, by any role, the owner included. The two exceptions
-- are the definer functions below; each marks its transaction and may change only its columns.
-- +goose StatementBegin
CREATE FUNCTION incident_events_append_only() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    v_mode text := current_setting('proreta.incident_events_change', true);
BEGIN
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

-- ---------------------------------------------------------------------------------------------
-- Access list, status pages, tags
-- ---------------------------------------------------------------------------------------------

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

CREATE TABLE incident_status_pages (
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
    status_page_id uuid NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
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

-- ---------------------------------------------------------------------------------------------
-- Follow-ups and postmortems
-- ---------------------------------------------------------------------------------------------

CREATE TABLE incident_followups (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    incident_id uuid NOT NULL,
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
    CONSTRAINT incident_followups_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT incident_followups_status_check CHECK (status = ANY (ARRAY['outstanding', 'completed', 'not_doing'])),
    CONSTRAINT incident_followups_completed_check CHECK ((status = 'completed') = (completed_at IS NOT NULL)),
    CONSTRAINT incident_followups_url_check CHECK (external_url ~ '^https://' AND char_length(external_url) <= 2000),
    CONSTRAINT incident_followups_notes_check CHECK (char_length(notes) <= 4000),
    CONSTRAINT incident_followups_pkey PRIMARY KEY (id),
    CONSTRAINT incident_followups_tenant_id_id_key UNIQUE (tenant_id, id),
    CONSTRAINT incident_followups_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id),
    CONSTRAINT incident_followups_owner_fkey FOREIGN KEY (owner_user_id) REFERENCES users(id),
    CONSTRAINT incident_followups_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
);
CREATE INDEX incident_followups_incident_idx ON incident_followups USING btree (tenant_id, incident_id, created_at, id);
ALTER TABLE incident_followups ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_followups FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_followups USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_followups FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON incident_followups TO proreta_api;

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

-- ---------------------------------------------------------------------------------------------
-- Security: findings register and deadlines
-- ---------------------------------------------------------------------------------------------

CREATE TABLE security_findings (
    id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    project_id uuid NOT NULL,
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
    CONSTRAINT security_findings_number_check CHECK (number >= 1),
    CONSTRAINT security_findings_title_check CHECK (char_length(title) BETWEEN 1 AND 200),
    CONSTRAINT security_findings_description_check CHECK (char_length(description) <= 20000),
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
    CONSTRAINT security_findings_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
);
CREATE INDEX security_findings_project_idx ON security_findings USING btree (tenant_id, project_id, created_at DESC, id);
ALTER TABLE security_findings ENABLE ROW LEVEL SECURITY;
ALTER TABLE security_findings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON security_findings USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON security_findings FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON security_findings TO proreta_api;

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

-- ---------------------------------------------------------------------------------------------
-- Plan feature: every existing plan, and every plan created later, includes incident management.
-- ---------------------------------------------------------------------------------------------

ALTER TABLE plans ALTER COLUMN features SET DEFAULT ARRAY['incident_management'];
UPDATE plans SET features = array_append(features, 'incident_management') WHERE NOT ('incident_management' = ANY (features));
