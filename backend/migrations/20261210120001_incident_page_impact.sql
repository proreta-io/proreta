-- +goose Up
SET LOCAL lock_timeout = '5s';

-- What a published incident does to the components and the daily bars of a status page. Expand
-- only: the previous app version neither writes nor reads anything added here. Incidents already
-- published keep showing as before ('none').
ALTER TABLE incident_status_pages
    ADD COLUMN impact text DEFAULT 'none' NOT NULL,
    ADD CONSTRAINT incident_status_pages_impact_check CHECK (impact = ANY (ARRAY['none', 'degraded', 'outage']));
GRANT UPDATE (impact) ON incident_status_pages TO proreta_api;

-- The snapshot builder reads the impact through its own function, so status_page_incidents keeps
-- the shape the previous version scans. Same filters as that function: only incidents that are
-- allowed on a page are returned.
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
