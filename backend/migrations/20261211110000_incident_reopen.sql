-- +goose Up
SET LOCAL lock_timeout = '5s';

-- An automatic incident that recovers and fails again within this many minutes is reopened instead
-- of a new one being opened; 0 turns it off. A tenant without a row uses 10. Expand only: the
-- previous app version does not know the column or the event kind and never writes them.
ALTER TABLE incident_settings
    ADD COLUMN reopen_window_minutes smallint DEFAULT 10 NOT NULL,
    ADD CONSTRAINT incident_settings_reopen_window_check CHECK (reopen_window_minutes BETWEEN 0 AND 1440);

ALTER TABLE incident_events
    DROP CONSTRAINT incident_events_kind_check,
    ADD CONSTRAINT incident_events_kind_check CHECK (kind = ANY (ARRAY['created', 'resolved', 'status_changed', 'severity_changed', 'details_changed',
        'update_posted', 'note_added', 'evidence_added', 'acknowledged', 'commander_changed', 'monitor_linked', 'monitor_unlinked',
        'page_published', 'page_unpublished', 'tags_changed', 'followup_added', 'followup_changed', 'deadline_added', 'deadline_done',
        'postmortem_status_changed', 'postmortem_published', 'redacted', 'access_granted', 'access_revoked', 'project_linked', 'project_unlinked',
        'approval_requested', 'approval_decided', 'reopened']));

-- The worker reads the window when a monitor fails.
GRANT SELECT ON incident_settings TO proreta_worker;
