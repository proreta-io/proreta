-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A manual incident may belong to the whole organization (no project). Security incidents stay in a
-- project. The old check required a project for both kinds; rows written by the previous version
-- all satisfy the relaxed one.
ALTER TABLE incidents
    DROP CONSTRAINT incidents_manual_check,
    ADD CONSTRAINT incidents_manual_check CHECK ((source = ANY (ARRAY['manual', 'security'])) = (number IS NOT NULL AND title IS NOT NULL)),
    ADD CONSTRAINT incidents_security_project_check CHECK (source <> 'security' OR project_id IS NOT NULL);

CREATE UNIQUE INDEX incidents_org_number_idx ON incidents USING btree (tenant_id, number_kind, number) WHERE (project_id IS NULL AND source = 'manual');

-- Organization incidents are numbered ORG-n per organization, apart from the project counters.
CREATE TABLE incident_org_counters (
    tenant_id uuid NOT NULL,
    kind text NOT NULL,
    last_number integer NOT NULL,
    CONSTRAINT incident_org_counters_kind_check CHECK (kind = ANY (ARRAY['incident', 'restricted'])),
    CONSTRAINT incident_org_counters_last_number_check CHECK (last_number >= 1),
    CONSTRAINT incident_org_counters_pkey PRIMARY KEY (tenant_id, kind),
    CONSTRAINT incident_org_counters_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
);
ALTER TABLE incident_org_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_org_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_org_counters USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_org_counters FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, UPDATE ON incident_org_counters TO proreta_api;

-- What a person may do with the organization's incidents without any project role: read them, or
-- read and work on them. NULL is nothing extra.
ALTER TABLE memberships
    ADD COLUMN incident_access text,
    ADD CONSTRAINT memberships_incident_access_check CHECK (incident_access = ANY (ARRAY['read', 'work']));
