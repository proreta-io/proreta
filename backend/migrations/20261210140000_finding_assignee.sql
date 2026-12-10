-- +goose Up
SET LOCAL lock_timeout = '5s';

-- The person responsible for a finding. Expand only: the previous app version does not know the column.
ALTER TABLE security_findings
    ADD COLUMN assignee_user_id uuid,
    ADD CONSTRAINT security_findings_assignee_fkey FOREIGN KEY (assignee_user_id) REFERENCES users(id);
