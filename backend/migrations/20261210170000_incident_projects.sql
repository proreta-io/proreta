-- +goose Up
SET LOCAL lock_timeout = '5s';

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

ALTER TABLE incident_events
    DROP CONSTRAINT incident_events_kind_check,
    ADD CONSTRAINT incident_events_kind_check CHECK (kind = ANY (ARRAY['created', 'resolved', 'status_changed', 'severity_changed', 'details_changed',
        'update_posted', 'note_added', 'evidence_added', 'acknowledged', 'commander_changed', 'monitor_linked', 'monitor_unlinked',
        'page_published', 'page_unpublished', 'tags_changed', 'followup_added', 'followup_changed', 'deadline_added', 'deadline_done',
        'postmortem_status_changed', 'postmortem_published', 'redacted', 'access_granted', 'access_revoked', 'project_linked', 'project_unlinked']));
