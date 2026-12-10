-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The summary is Markdown now and may hold a written-up finding; the old limit only gets looser, so
-- the previous app version keeps working.
ALTER TABLE incidents
    DROP CONSTRAINT incidents_summary_check,
    ADD CONSTRAINT incidents_summary_check CHECK (char_length(summary) <= 100000);
