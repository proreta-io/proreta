-- +goose Up
SET LOCAL lock_timeout = '5s';

-- An automatic incident is shown on every status page that lists its monitor, unless the page has
-- a row here for it (a maintainer unpublished it from that page).
-- Expand only: the previous app version never reads or writes the table.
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

-- The archive used to take an automatic incident off the status pages; it no longer does, so the
-- archived ones are excluded from the pages that list their monitor to keep what the pages show.
-- The source tables force row level security, so the tenant is set for each tenant in turn (the
-- migration role is not exempt); done before row level security is forced on the new table.
-- +goose StatementBegin
DO $$
DECLARE
    t uuid;
BEGIN
    FOR t IN SELECT tn.id FROM tenants AS tn LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        INSERT INTO incident_status_page_exclusions (tenant_id, incident_id, status_page_id)
        SELECT i.tenant_id, i.id, c.page_id
        FROM incidents AS i
        JOIN status_page_components AS c ON c.tenant_id = i.tenant_id AND c.monitor_id = i.monitor_id
        WHERE i.tenant_id = t AND i.archived_at IS NOT NULL AND i.monitor_id IS NOT NULL;
    END LOOP;
    PERFORM set_config('app.tenant_id', '', true);
END
$$;
-- +goose StatementEnd

ALTER TABLE incident_status_page_exclusions ENABLE ROW LEVEL SECURITY;
ALTER TABLE incident_status_page_exclusions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON incident_status_page_exclusions USING ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)) WITH CHECK ((tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid));
REVOKE ALL ON incident_status_page_exclusions FROM proreta_api, proreta_worker;
GRANT SELECT, INSERT, DELETE ON incident_status_page_exclusions TO proreta_api;
GRANT SELECT ON incident_status_page_exclusions TO proreta_worker;
