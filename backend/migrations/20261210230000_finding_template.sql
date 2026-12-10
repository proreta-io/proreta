-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The text a new security finding's description starts from (unset: the built-in one).
ALTER TABLE incident_settings
    ADD COLUMN finding_template text,
    ADD CONSTRAINT incident_settings_finding_template_check CHECK (char_length(finding_template) BETWEEN 1 AND 20000);
