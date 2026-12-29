-- +goose Up
SET LOCAL lock_timeout = '5s';

-- main: this schedule gets the automatic pages of all projects. Without a main one, the schedule of the
-- project gets them. Off by default, so an upgrade pages nobody.
ALTER TABLE on_call_schedules
    ADD COLUMN main boolean NOT NULL DEFAULT false,
    ADD COLUMN auto_page boolean NOT NULL DEFAULT false,
    ADD COLUMN auto_page_delay_minutes integer NOT NULL DEFAULT 5 CHECK (auto_page_delay_minutes BETWEEN 0 AND 1440);
CREATE UNIQUE INDEX on_call_schedules_main_idx ON on_call_schedules (tenant_id) WHERE main;
GRANT UPDATE (main, auto_page, auto_page_delay_minutes) ON on_call_schedules TO proreta_api;

-- page_on_call: whether an incident of the monitor can page somebody by itself.
ALTER TABLE monitors ADD COLUMN page_on_call boolean NOT NULL DEFAULT true;

-- The decision runs in the transaction that opens the incident.
GRANT SELECT ON on_call_schedules, on_call_projects TO proreta_worker;
