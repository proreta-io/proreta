-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Whether a failing monitor opens incidents. Off: the checks, the status, the component of a status
-- page and its bars still follow the results, but no incident is opened, so nothing is notified
-- about the outage. Expand only: the previous app version does not know the column, and every
-- existing monitor keeps opening incidents.
ALTER TABLE monitors ADD COLUMN incidents_enabled boolean DEFAULT true NOT NULL;
