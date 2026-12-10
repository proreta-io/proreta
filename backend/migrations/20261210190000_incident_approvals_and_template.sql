-- +goose Up
SET LOCAL lock_timeout = '5s';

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

-- The organization's own postmortem template (the built-in one is used while it is unset).
CREATE TABLE incident_settings (
    tenant_id uuid NOT NULL,
    postmortem_template text,
    updated_by uuid,
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT incident_settings_pkey PRIMARY KEY (tenant_id),
    CONSTRAINT incident_settings_template_check CHECK (char_length(postmortem_template) BETWEEN 1 AND 20000),
    CONSTRAINT incident_settings_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id),
    CONSTRAINT incident_settings_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users(id)
);
ALTER TABLE incident_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_settings USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_settings FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON incident_settings TO proreta_api;

ALTER TABLE incident_events
    DROP CONSTRAINT incident_events_kind_check,
    ADD CONSTRAINT incident_events_kind_check CHECK (kind = ANY (ARRAY['created', 'resolved', 'status_changed', 'severity_changed', 'details_changed',
        'update_posted', 'note_added', 'evidence_added', 'acknowledged', 'commander_changed', 'monitor_linked', 'monitor_unlinked',
        'page_published', 'page_unpublished', 'tags_changed', 'followup_added', 'followup_changed', 'deadline_added', 'deadline_done',
        'postmortem_status_changed', 'postmortem_published', 'redacted', 'access_granted', 'access_revoked', 'project_linked', 'project_unlinked',
        'approval_requested', 'approval_decided']));
