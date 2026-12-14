-- +goose Up
SET LOCAL lock_timeout = '5s';

-- incident_delete also removes the incident's status page exclusions, whose foreign key otherwise
-- stops the delete. CREATE OR REPLACE keeps the owner and the grants.
-- The worker clears the exclusions of an incident it reopens: a new outage is shown on every page.
-- Expand only: the previous app version calls the function the same way and never deletes there.

GRANT DELETE ON incident_status_page_exclusions TO proreta_worker;

-- Deletes a resolved incident of the caller's organization and the incidents merged into it, with
-- their timeline, follow-ups, postmortem, deadlines, approvals, links, page exclusions and queued
-- notifications.
-- Security findings that pointed at them stay, unlinked. Returns how many incidents were deleted:
-- 0 when there is none, -1 when one of them is not resolved (nothing is changed then). The
-- service checks the caller's right first; this function only does what the role cannot.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION incident_delete(p_incident_id uuid) RETURNS integer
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
