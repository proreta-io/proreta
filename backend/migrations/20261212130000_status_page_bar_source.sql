-- +goose Up
SET LOCAL lock_timeout = '5s';

-- What colours the daily bars and the state of the components of a page: the raw checks (what
-- every page did until now) or the incidents of the monitors.
-- Expand only: the previous app version ignores the column, and a page keeps the default.
ALTER TABLE status_pages ADD COLUMN bar_source text DEFAULT 'checks' NOT NULL;
ALTER TABLE status_pages ADD CONSTRAINT status_pages_bar_source_check CHECK (bar_source IN ('checks', 'incidents'));
