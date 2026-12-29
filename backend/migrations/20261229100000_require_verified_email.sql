-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The fourth email switch: a person whose address is not verified cannot create a monitor, a
-- notification channel or an invitation. It can be on only while email verification is on.
ALTER TABLE email_settings
    ADD COLUMN require_verified_email boolean DEFAULT false NOT NULL,
    ADD CONSTRAINT email_settings_require_verified_check CHECK (NOT require_verified_email OR send_email_verification);

-- Every update that turns verification off turns the requirement off with it. The functions that do
-- so (a changed connection, a removed server, the switches of the previous version) do not know the
-- new column, and the constraint alone would make them fail.
-- +goose StatementBegin
CREATE FUNCTION email_settings_drop_requirement() RETURNS trigger
    LANGUAGE plpgsql
    SET search_path TO 'public', 'pg_temp'
    AS $$
BEGIN
    NEW.require_verified_email := false;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION email_settings_drop_requirement() FROM PUBLIC;

CREATE TRIGGER email_settings_drop_requirement BEFORE UPDATE ON email_settings FOR EACH ROW
    WHEN (NEW.require_verified_email AND NOT NEW.send_email_verification)
    EXECUTE FUNCTION email_settings_drop_requirement();

-- Separate from email_settings_features and admin_email_settings_get, whose return types the
-- previous version depends on.
-- +goose StatementBegin
CREATE FUNCTION email_settings_require_verified() RETURNS boolean
    LANGUAGE sql STABLE SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT s.require_verified_email FROM email_settings AS s
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION email_settings_require_verified() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION email_settings_require_verified() TO proreta_api;

-- Sets the four switches. A NULL p_require_verified keeps the stored value.
-- +goose StatementBegin
CREATE FUNCTION admin_email_settings_set_switches(p_actor uuid, p_invitations boolean, p_verification boolean, p_reset boolean, p_require_verified boolean, p_audit_id uuid, p_ip inet) RETURNS boolean
    LANGUAGE plpgsql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
DECLARE
    s         email_settings%ROWTYPE;
    v_require boolean;
    v_tenant  uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_invitations IS NULL OR p_verification IS NULL OR p_reset IS NULL THEN
        RAISE EXCEPTION 'admin: invalid switches' USING ERRCODE = 'PRA04';
    END IF;
    SELECT * INTO s FROM email_settings WHERE id FOR UPDATE;
    IF (p_invitations OR p_verification OR p_reset) AND NOT (s.host <> '' AND s.tested_version IS NOT DISTINCT FROM s.connection_version) THEN
        RAISE EXCEPTION 'admin: the settings have not passed a test' USING ERRCODE = 'PRA10';
    END IF;
    v_require := COALESCE(p_require_verified, s.require_verified_email) AND p_verification;
    IF s.send_invitations = p_invitations AND s.send_email_verification = p_verification AND s.allow_password_reset = p_reset
       AND s.require_verified_email = v_require THEN
        RETURN false;
    END IF;
    UPDATE email_settings AS e
    SET send_invitations = p_invitations, send_email_verification = p_verification, allow_password_reset = p_reset,
        require_verified_email = v_require, updated_at = now(), updated_by = p_actor
    WHERE e.id;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.email_settings.updated', 'email_settings', 'email',
                            jsonb_build_object('changed', jsonb_build_array('switches'), 'sendInvitations', p_invitations,
                                               'sendEmailVerification', p_verification, 'allowPasswordReset', p_reset,
                                               'requireVerifiedEmail', v_require), p_ip);
    END IF;
    RETURN true;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION admin_email_settings_set_switches(uuid,boolean,boolean,boolean,boolean,uuid,inet) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION admin_email_settings_set_switches(uuid,boolean,boolean,boolean,boolean,uuid,inet) TO proreta_api;

-- The previous version calls this one during a rollout.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION admin_email_settings_set_features(p_actor uuid, p_invitations boolean, p_verification boolean, p_reset boolean, p_audit_id uuid, p_ip inet) RETURNS boolean
    LANGUAGE sql SECURITY DEFINER
    SET search_path TO 'public', 'pg_temp'
    AS $$
    SELECT admin_email_settings_set_switches(p_actor, p_invitations, p_verification, p_reset, NULL, p_audit_id, p_ip)
$$;
-- +goose StatementEnd
