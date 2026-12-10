-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The description of a finding is Markdown now and may hold a full write-up; the limit only gets
-- looser, so the previous app version keeps working.
ALTER TABLE security_findings
    DROP CONSTRAINT security_findings_description_check,
    ADD CONSTRAINT security_findings_description_check CHECK (char_length(description) <= 100000);
