-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Deleting a resolved incident with everything that hangs off it, and deleting a follow-up.
-- Expand only: the previous app version never calls the function and never deletes follow-ups.

GRANT DELETE ON incident_followups TO proreta_api;

-- The timeline stays append-only for every role; the one exception besides erasure and redaction is
-- the purge of a whole incident by incident_delete below, which marks its transaction.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION incident_events_append_only() RETURNS trigger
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

-- Deletes a resolved incident of the caller's organization and the incidents merged into it, with
-- their timeline, follow-ups, postmortem, deadlines, approvals, links and queued notifications.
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
