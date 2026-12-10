-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Whether the automatic incidents of a monitor are listed on the status pages that show it. Off:
-- the incidents are still opened, notified and resolved, and the component and its bars still
-- follow the checks, but the page lists no incident for it. Expand only: the previous app version
-- does not know the column, and every existing monitor keeps showing its incidents.
ALTER TABLE monitors ADD COLUMN incidents_on_status_page boolean DEFAULT true NOT NULL;
