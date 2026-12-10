-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The text a new incident's summary starts from (unset: the summary starts empty).
ALTER TABLE incident_settings
    ADD COLUMN incident_template text,
    ADD CONSTRAINT incident_settings_incident_template_check CHECK (char_length(incident_template) BETWEEN 1 AND 20000);
