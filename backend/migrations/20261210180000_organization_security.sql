-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A security incident and a security finding may belong to the whole organization (no project).
ALTER TABLE incidents DROP CONSTRAINT incidents_security_project_check;
DROP INDEX incidents_org_number_idx;
CREATE UNIQUE INDEX incidents_org_number_idx ON incidents USING btree (tenant_id, number_kind, number) WHERE (project_id IS NULL AND source = ANY (ARRAY['manual', 'security']));

ALTER TABLE security_findings ALTER COLUMN project_id DROP NOT NULL;
CREATE UNIQUE INDEX security_findings_org_number_idx ON security_findings USING btree (tenant_id, number) WHERE (project_id IS NULL);

ALTER TABLE incident_org_counters
    DROP CONSTRAINT incident_org_counters_kind_check,
    ADD CONSTRAINT incident_org_counters_kind_check CHECK (kind = ANY (ARRAY['incident', 'restricted', 'finding']));

-- The organization-wide access to security findings and security incidents given without a role:
-- read, or read and work. NULL is nothing extra.
ALTER TABLE memberships
    ADD COLUMN security_access text,
    ADD CONSTRAINT memberships_security_access_check CHECK (security_access = ANY (ARRAY['read', 'work']));
