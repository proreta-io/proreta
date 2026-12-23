-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The api lists the skipped checks of a monitor: it needs the slots a Specula was expected to check.
-- Read only; row level security keeps it to the caller's tenant.
GRANT SELECT ON monitor_schedule_epochs TO proreta_api;
