-- +goose Up
SET LOCAL lock_timeout = '5s';

-- A resolved incident can be archived: it leaves the default list and stays readable in the
-- archive. Expand only: the previous app version does not know the column.
ALTER TABLE incidents ADD COLUMN archived_at timestamptz;
