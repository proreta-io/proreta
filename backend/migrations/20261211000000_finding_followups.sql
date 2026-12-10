-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A follow-up belongs to an incident or to a security finding. The previous app version only writes
-- and reads rows with an incident, so it keeps working.
ALTER TABLE incident_followups
    ALTER COLUMN incident_id DROP NOT NULL,
    ADD COLUMN finding_id uuid,
    ADD CONSTRAINT incident_followups_finding_fkey FOREIGN KEY (tenant_id, finding_id) REFERENCES security_findings(tenant_id, id),
    ADD CONSTRAINT incident_followups_parent_check CHECK (num_nonnulls(incident_id, finding_id) = 1);

CREATE INDEX incident_followups_finding_idx ON incident_followups (tenant_id, finding_id, created_at, id) WHERE finding_id IS NOT NULL;
