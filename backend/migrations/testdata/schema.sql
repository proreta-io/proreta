-- Catalog snapshot of the migrated schema, compared by TestIntegrationSchemaSnapshot.
-- Regenerate: TEST_DATABASE_ADMIN_URL=... go test ./migrations -run TestIntegrationSchemaSnapshot -update

-- tables
api_tokens kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner
audit_log kind=r owner=proreta_owner rls=true force=true acl=proreta_api=a/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=a/proreta_owner
auth_identities kind=r owner=proreta_owner rls=false force=false acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner
check_results kind=p owner=proreta_owner rls=true force=true partition by RANGE (checked_at) acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=ar/proreta_owner
email_settings kind=r owner=proreta_owner rls=false force=false acl=proreta_owner=arwdDxt/proreta_owner
email_verifications kind=r owner=proreta_owner rls=false force=false acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner
goose_db_version kind=r owner=proreta_owner rls=false force=false acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
goose_db_version_id_seq kind=S owner=proreta_owner rls=false force=false
heartbeat_tokens kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
incident_access kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner
incident_approvals kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
incident_counters kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
incident_deadlines kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
incident_events kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=a/proreta_owner
incident_followups kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner
incident_monitors kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=ar/proreta_owner
incident_org_counters kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
incident_projects kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
incident_settings kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
incident_status_page_exclusions kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=rd/proreta_owner
incident_status_pages kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner
incident_tags kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner
incidents kind=r owner=proreta_owner rls=true force=true acl=proreta_api=rw/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=arw/proreta_owner
invitations kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
mail_outbox kind=r owner=proreta_owner rls=false force=false acl=proreta_api=a/proreta_owner,proreta_owner=arwdDxt/proreta_owner
memberships kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner
monitor_channels kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
monitor_location_state kind=r owner=proreta_owner rls=true force=true options=fillfactor=70 acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=rw/proreta_owner
monitor_locations kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
monitor_schedule_epochs kind=r owner=proreta_owner rls=true force=true acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
monitor_state kind=r owner=proreta_owner rls=true force=true options=fillfactor=80 acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=rw/proreta_owner
monitors kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
notification_channels kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
notification_deliveries kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=ar/proreta_owner
on_call_overrides kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
on_call_projects kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
on_call_rotations kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
on_call_schedules kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
org_auth_domains kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner
page_incidents kind=r owner=proreta_owner rls=true force=true acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=ard/proreta_owner
page_open_incidents kind=v owner=proreta_owner rls=false force=false options=security_invoker=true acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
page_plans kind=r owner=proreta_owner rls=true force=true acl=proreta_owner=arwdDxt/proreta_owner,proreta_worker=arwd/proreta_owner
pages kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=arw/proreta_owner
password_resets kind=r owner=proreta_owner rls=false force=false acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner
plans kind=r owner=proreta_owner rls=false force=false acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
platform_settings kind=r owner=proreta_owner rls=false force=false acl=proreta_owner=arwdDxt/proreta_owner
postmortems kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
probe_locations kind=r owner=proreta_owner rls=false force=false acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
project_members kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner
projects kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
result_rollups_hourly kind=r owner=proreta_owner rls=true force=true acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
rollup_dirty_hours kind=r owner=proreta_owner rls=true force=false acl=proreta_owner=arwdDxt/proreta_owner
rollup_dirty_seq kind=S owner=proreta_owner rls=false force=false acl=proreta_owner=rwU/proreta_owner
rollup_state kind=r owner=proreta_owner rls=true force=false acl=proreta_owner=arwdDxt/proreta_owner
security_findings kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
sessions kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner
specula_agents kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ar/proreta_owner,proreta_owner=arwdDxt/proreta_owner
specula_projects kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner
specula_slot_losses kind=r owner=proreta_owner rls=true force=true acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner
status_page_components kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=rd/proreta_owner
status_page_domains kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
status_page_released_slugs kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner
status_page_snapshots kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=arwd/proreta_owner
status_pages kind=r owner=proreta_owner rls=true force=true acl=proreta_api=arw/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
telegram_account_codes kind=r owner=proreta_owner rls=false force=false acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner
telegram_accounts kind=r owner=proreta_owner rls=false force=false acl=proreta_api=arwd/proreta_owner,proreta_owner=arwdDxt/proreta_owner
telegram_bot kind=r owner=proreta_owner rls=false force=false acl=proreta_owner=arwdDxt/proreta_owner
telegram_group_codes kind=r owner=proreta_owner rls=true force=true acl=proreta_api=ard/proreta_owner,proreta_owner=arwdDxt/proreta_owner
telegram_messages kind=r owner=proreta_owner rls=true force=true acl=proreta_owner=arwdDxt/proreta_owner,proreta_worker=ar/proreta_owner
tenants kind=r owner=proreta_owner rls=false force=false acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner,proreta_worker=r/proreta_owner
users kind=r owner=proreta_owner rls=false force=false acl=proreta_api=r/proreta_owner,proreta_owner=arwdDxt/proreta_owner

-- columns
api_tokens.1 id uuid not null
api_tokens.2 tenant_id uuid not null
api_tokens.3 user_id uuid not null
api_tokens.4 name text not null
api_tokens.5 scope text not null
api_tokens.6 token_hash bytea not null
api_tokens.7 created_at timestamp with time zone not null default now()
api_tokens.8 expires_at timestamp with time zone not null
api_tokens.9 last_used_at timestamp with time zone acl=proreta_api=w/proreta_owner
api_tokens.10 revoked_at timestamp with time zone acl=proreta_api=w/proreta_owner
audit_log.1 id uuid not null
audit_log.2 tenant_id uuid not null
audit_log.3 actor_user_id uuid
audit_log.4 action text not null
audit_log.5 entity_type text not null
audit_log.6 entity_id text
audit_log.7 metadata jsonb not null default '{}'::jsonb
audit_log.8 ip inet
audit_log.9 created_at timestamp with time zone not null default now()
auth_identities.1 user_id uuid not null
auth_identities.2 provider text not null
auth_identities.3 subject text not null
auth_identities.4 created_at timestamp with time zone not null default now()
auth_identities.5 email citext acl=proreta_api=w/proreta_owner
auth_identities.6 hosted_domain text acl=proreta_api=w/proreta_owner
auth_identities.7 last_login_at timestamp with time zone acl=proreta_api=w/proreta_owner
check_results.1 tenant_id uuid not null
check_results.2 monitor_id uuid not null
check_results.3 location_id uuid not null
check_results.4 checked_at timestamp with time zone not null
check_results.5 ok boolean not null
check_results.6 status_code smallint
check_results.7 latency_ms integer
check_results.8 error_kind text
check_results.9 tls_not_after timestamp with time zone
email_settings.1 id boolean not null default true
email_settings.2 host text not null default ''::text
email_settings.3 port integer not null default 587
email_settings.4 tls text not null default 'starttls'::text
email_settings.5 from_header text not null default ''::text
email_settings.6 username text not null default ''::text
email_settings.7 password_sealed bytea not null default '\x'::bytea
email_settings.8 password_key_id text not null default ''::text
email_settings.9 connection_version uuid not null default gen_random_uuid()
email_settings.10 tested_version uuid
email_settings.11 tested_at timestamp with time zone
email_settings.12 send_invitations boolean not null default false
email_settings.13 send_email_verification boolean not null default false
email_settings.14 allow_password_reset boolean not null default false
email_settings.15 test_requested_at timestamp with time zone
email_settings.16 test_finished_at timestamp with time zone
email_settings.17 test_ok boolean
email_settings.18 test_error text
email_settings.19 test_error_code integer
email_settings.20 updated_at timestamp with time zone not null default now()
email_settings.21 updated_by uuid
email_settings.22 require_verified_email boolean not null default false
email_verifications.1 token_hash bytea not null
email_verifications.2 user_id uuid not null
email_verifications.3 email citext not null
email_verifications.4 created_at timestamp with time zone not null default now()
email_verifications.5 expires_at timestamp with time zone not null
email_verifications.6 used_at timestamp with time zone acl=proreta_api=w/proreta_owner
goose_db_version.1 id integer not null identity d
goose_db_version.2 version_id bigint not null
goose_db_version.3 is_applied boolean not null
goose_db_version.4 tstamp timestamp without time zone not null default now()
heartbeat_tokens.1 tenant_id uuid not null
heartbeat_tokens.2 monitor_id uuid not null
heartbeat_tokens.3 token_hash bytea not null acl=proreta_api=w/proreta_owner
heartbeat_tokens.4 created_at timestamp with time zone not null default now() acl=proreta_api=w/proreta_owner
heartbeat_tokens.5 waiting_since timestamp with time zone not null default now() acl=proreta_api=w/proreta_owner
heartbeat_tokens.6 last_ping_at timestamp with time zone
heartbeat_tokens.7 applied_ping_at timestamp with time zone acl=proreta_api=w/proreta_owner,proreta_worker=w/proreta_owner
heartbeat_tokens.8 missed_deadline timestamp with time zone acl=proreta_worker=w/proreta_owner
incident_access.1 tenant_id uuid not null
incident_access.2 incident_id uuid not null
incident_access.3 user_id uuid not null
incident_access.4 granted_by uuid
incident_access.5 created_at timestamp with time zone not null default now()
incident_approvals.1 id uuid not null
incident_approvals.2 tenant_id uuid not null
incident_approvals.3 incident_id uuid not null
incident_approvals.4 kind text not null
incident_approvals.5 status text not null default 'pending'::text
incident_approvals.6 requested_from text not null default ''::text
incident_approvals.7 note text not null default ''::text
incident_approvals.8 requested_by uuid
incident_approvals.9 requested_at timestamp with time zone not null default now()
incident_approvals.10 decided_by uuid
incident_approvals.11 decided_at timestamp with time zone
incident_approvals.12 decision_note text not null default ''::text
incident_counters.1 tenant_id uuid not null
incident_counters.2 project_id uuid not null
incident_counters.3 kind text not null
incident_counters.4 last_number integer not null
incident_deadlines.1 id uuid not null
incident_deadlines.2 tenant_id uuid not null
incident_deadlines.3 incident_id uuid not null
incident_deadlines.4 label text not null
incident_deadlines.5 preset text not null
incident_deadlines.6 due_at timestamp with time zone not null
incident_deadlines.7 done_at timestamp with time zone
incident_deadlines.8 done_by uuid
incident_deadlines.9 created_by uuid
incident_deadlines.10 created_at timestamp with time zone not null default now()
incident_events.1 id uuid not null
incident_events.2 tenant_id uuid not null
incident_events.3 incident_id uuid not null
incident_events.4 at timestamp with time zone not null default now()
incident_events.5 kind text not null
incident_events.6 audience text not null default 'internal'::text
incident_events.7 actor_user_id uuid
incident_events.8 actor_label text not null default ''::text
incident_events.9 body text not null default ''::text
incident_events.10 data jsonb not null default '{}'::jsonb
incident_events.11 redacted_at timestamp with time zone
incident_events.12 redacted_by uuid
incident_followups.1 id uuid not null
incident_followups.2 tenant_id uuid not null
incident_followups.3 incident_id uuid
incident_followups.4 title text not null
incident_followups.5 owner_user_id uuid
incident_followups.6 status text not null default 'outstanding'::text
incident_followups.7 due_on date
incident_followups.8 external_url text
incident_followups.9 notes text not null default ''::text
incident_followups.10 created_by uuid
incident_followups.11 created_at timestamp with time zone not null default now()
incident_followups.12 updated_at timestamp with time zone not null default now()
incident_followups.13 completed_at timestamp with time zone
incident_followups.14 finding_id uuid
incident_monitors.1 tenant_id uuid not null
incident_monitors.2 incident_id uuid not null
incident_monitors.3 monitor_id uuid not null
incident_org_counters.1 tenant_id uuid not null
incident_org_counters.2 kind text not null
incident_org_counters.3 last_number integer not null
incident_projects.1 tenant_id uuid not null
incident_projects.2 incident_id uuid not null
incident_projects.3 project_id uuid not null
incident_settings.1 tenant_id uuid not null
incident_settings.2 postmortem_template text
incident_settings.3 updated_by uuid
incident_settings.4 updated_at timestamp with time zone not null default now()
incident_settings.5 incident_template text
incident_settings.6 finding_template text
incident_settings.7 reopen_window_minutes smallint not null default 10
incident_status_page_exclusions.1 tenant_id uuid not null
incident_status_page_exclusions.2 incident_id uuid not null
incident_status_page_exclusions.3 status_page_id uuid not null
incident_status_page_exclusions.4 created_at timestamp with time zone not null default now()
incident_status_pages.1 tenant_id uuid not null
incident_status_pages.2 incident_id uuid not null
incident_status_pages.3 status_page_id uuid not null
incident_status_pages.4 created_at timestamp with time zone not null default now()
incident_status_pages.5 impact text not null default 'none'::text acl=proreta_api=w/proreta_owner
incident_tags.1 tenant_id uuid not null
incident_tags.2 incident_id uuid not null
incident_tags.3 tag text not null
incidents.1 id uuid not null acl=proreta_api=a/proreta_owner
incidents.2 tenant_id uuid not null acl=proreta_api=a/proreta_owner
incidents.3 started_at timestamp with time zone not null acl=proreta_api=a/proreta_owner
incidents.4 resolved_at timestamp with time zone
incidents.5 resolve_reason text
incidents.6 reason text
incidents.7 created_at timestamp with time zone not null default now()
incidents.8 monitor_id uuid
incidents.9 specula_id uuid
incidents.10 opened_late boolean not null default false
incidents.11 resolved_late boolean not null default false
incidents.12 source text not null default 'monitor'::text acl=proreta_api=a/proreta_owner
incidents.13 status text not null default 'open'::text acl=proreta_api=a/proreta_owner
incidents.14 project_id uuid acl=proreta_api=a/proreta_owner
incidents.15 number integer acl=proreta_api=a/proreta_owner
incidents.16 number_kind text not null default 'incident'::text acl=proreta_api=a/proreta_owner
incidents.17 title text acl=proreta_api=a/proreta_owner
incidents.18 public_title text acl=proreta_api=a/proreta_owner
incidents.19 severity text acl=proreta_api=a/proreta_owner
incidents.20 summary text acl=proreta_api=a/proreta_owner
incidents.21 commander_user_id uuid acl=proreta_api=a/proreta_owner
incidents.22 created_by uuid acl=proreta_api=a/proreta_owner
incidents.23 detected_at timestamp with time zone acl=proreta_api=a/proreta_owner
incidents.24 acknowledged_at timestamp with time zone acl=proreta_api=a/proreta_owner
incidents.25 mitigated_at timestamp with time zone acl=proreta_api=a/proreta_owner
incidents.26 aware_at timestamp with time zone acl=proreta_api=a/proreta_owner
incidents.27 visibility text not null default 'tenant'::text acl=proreta_api=a/proreta_owner
incidents.28 updated_at timestamp with time zone not null default now()
incidents.29 version integer not null default 1
incidents.30 archived_at timestamp with time zone
incidents.31 merged_into_id uuid
invitations.1 id uuid not null
invitations.2 tenant_id uuid not null
invitations.3 role text not null
invitations.4 label text not null default ''::text
invitations.5 token_hash bytea not null
invitations.6 created_by uuid not null
invitations.7 created_at timestamp with time zone not null default now()
invitations.8 expires_at timestamp with time zone not null
invitations.9 accepted_at timestamp with time zone
invitations.10 accepted_by uuid
invitations.11 revoked_at timestamp with time zone
invitations.12 project_id uuid
invitations.13 email_hash bytea
mail_outbox.1 id uuid not null
mail_outbox.2 kind text not null
mail_outbox.3 payload bytea not null
mail_outbox.4 status text not null default 'pending'::text
mail_outbox.5 attempts integer not null default 0
mail_outbox.6 next_attempt_at timestamp with time zone not null default now()
mail_outbox.7 lease_until timestamp with time zone
mail_outbox.8 claim_token uuid
mail_outbox.9 last_error text
mail_outbox.10 created_at timestamp with time zone not null default now()
mail_outbox.11 expires_at timestamp with time zone not null
mail_outbox.12 finished_at timestamp with time zone
memberships.1 tenant_id uuid not null
memberships.2 user_id uuid not null
memberships.3 role text
memberships.4 created_at timestamp with time zone not null default now()
memberships.5 last_used_at timestamp with time zone
memberships.6 incident_access text
memberships.7 security_access text
monitor_channels.1 tenant_id uuid not null
monitor_channels.2 monitor_id uuid not null
monitor_channels.3 channel_id uuid not null
monitor_channels.4 created_at timestamp with time zone not null default now()
monitor_location_state.1 tenant_id uuid not null
monitor_location_state.2 monitor_id uuid not null
monitor_location_state.3 location_id uuid not null
monitor_location_state.4 status text not null default 'unknown'::text
monitor_location_state.5 consecutive_failures integer not null default 0
monitor_location_state.6 next_run_at timestamp with time zone not null
monitor_location_state.7 lease_token uuid
monitor_location_state.8 lease_until timestamp with time zone
monitor_location_state.9 last_checked_at timestamp with time zone
monitor_locations.1 tenant_id uuid not null
monitor_locations.2 monitor_id uuid not null
monitor_locations.3 location_id uuid not null
monitor_locations.4 created_at timestamp with time zone not null default now()
monitor_schedule_epochs.1 tenant_id uuid not null
monitor_schedule_epochs.2 monitor_id uuid not null
monitor_schedule_epochs.3 location_id uuid not null
monitor_schedule_epochs.4 epoch integer not null
monitor_schedule_epochs.5 anchor bigint not null
monitor_schedule_epochs.6 interval_seconds integer not null
monitor_schedule_epochs.7 active_from timestamp with time zone not null
monitor_schedule_epochs.8 active_until timestamp with time zone
monitor_state.1 tenant_id uuid not null
monitor_state.2 monitor_id uuid not null
monitor_state.3 status text not null default 'unknown'::text acl=proreta_api=w/proreta_owner
monitor_state.4 status_changed_at timestamp with time zone not null default now() acl=proreta_api=w/proreta_owner
monitor_state.5 last_error_kind text acl=proreta_api=w/proreta_owner
monitor_state.6 last_checked_at timestamp with time zone
monitor_state.7 tls_expires_at timestamp with time zone acl=proreta_api=w/proreta_owner
monitor_state.8 tls_warned_not_after timestamp with time zone acl=proreta_api=w/proreta_owner
monitor_state.9 current_incident_id uuid acl=proreta_api=w/proreta_owner
monitors.1 id uuid not null
monitors.2 tenant_id uuid not null
monitors.3 name text not null
monitors.4 type text not null default 'http'::text
monitors.5 config jsonb not null
monitors.6 interval_seconds integer not null default 60
monitors.7 timeout_seconds integer not null default 10
monitors.8 failure_threshold integer not null default 2
monitors.9 notifications_enabled boolean not null default true
monitors.10 paused boolean not null default false
monitors.11 created_at timestamp with time zone not null default now()
monitors.12 updated_at timestamp with time zone not null default now()
monitors.13 deleted_at timestamp with time zone
monitors.14 project_id uuid not null
monitors.15 incidents_on_status_page boolean not null default true
monitors.16 incidents_enabled boolean not null default true
monitors.17 page_on_call boolean not null default true
notification_channels.1 id uuid not null
notification_channels.2 tenant_id uuid not null
notification_channels.3 type text not null
notification_channels.4 config_encrypted bytea
notification_channels.5 status text not null default 'active'::text acl=proreta_worker=w/proreta_owner
notification_channels.6 created_at timestamp with time zone not null default now()
notification_channels.7 updated_at timestamp with time zone not null default now() acl=proreta_worker=w/proreta_owner
notification_channels.8 name text not null default 'Slack'::text
notification_channels.9 events text[] not null default ARRAY['down'::text, 'recovered'::text, 'tls_expiring'::text]
notification_channels.10 mention text[] not null default '{}'::text[]
notification_channels.11 reminder_minutes integer not null default 0
notification_channels.12 deleted_at timestamp with time zone
notification_channels.13 project_id uuid
notification_channels.14 content_type text
notification_channels.15 body_template text
notification_channels.16 allow_restricted boolean not null default false
notification_channels.17 telegram_chat_id text acl=proreta_worker=w/proreta_owner
notification_channels.18 telegram_bot_id bigint
notification_deliveries.1 id uuid not null
notification_deliveries.2 tenant_id uuid not null
notification_deliveries.3 kind text not null
notification_deliveries.4 monitor_id uuid
notification_deliveries.5 incident_id uuid
notification_deliveries.6 channel_id uuid not null
notification_deliveries.7 payload jsonb not null
notification_deliveries.8 status text not null default 'pending'::text
notification_deliveries.9 attempts integer not null default 0
notification_deliveries.10 next_attempt_at timestamp with time zone not null default now()
notification_deliveries.11 lease_until timestamp with time zone
notification_deliveries.12 last_error text
notification_deliveries.13 created_at timestamp with time zone not null default now()
notification_deliveries.14 sent_at timestamp with time zone
notification_deliveries.15 claim_token uuid
notification_deliveries.16 specula_id uuid
on_call_overrides.1 tenant_id uuid not null
on_call_overrides.2 id uuid not null
on_call_overrides.3 schedule_id uuid not null
on_call_overrides.4 user_id uuid not null
on_call_overrides.5 starts_at timestamp with time zone not null
on_call_overrides.6 ends_at timestamp with time zone not null
on_call_overrides.7 created_at timestamp with time zone not null default now()
on_call_projects.1 tenant_id uuid not null
on_call_projects.2 project_id uuid not null
on_call_projects.3 schedule_id uuid not null acl=proreta_api=w/proreta_owner
on_call_rotations.1 tenant_id uuid not null
on_call_rotations.2 schedule_id uuid not null
on_call_rotations.3 starts_at timestamp with time zone not null
on_call_rotations.4 time_zone text not null
on_call_rotations.5 shifts jsonb not null
on_call_schedules.1 tenant_id uuid not null
on_call_schedules.2 id uuid not null
on_call_schedules.3 name text not null acl=proreta_api=w/proreta_owner
on_call_schedules.4 created_at timestamp with time zone not null default now()
on_call_schedules.5 main boolean not null default false acl=proreta_api=w/proreta_owner
on_call_schedules.6 auto_page boolean not null default false acl=proreta_api=w/proreta_owner
on_call_schedules.7 auto_page_delay_minutes integer not null default 5 acl=proreta_api=w/proreta_owner
org_auth_domains.1 id uuid not null
org_auth_domains.2 tenant_id uuid not null
org_auth_domains.3 domain text not null
org_auth_domains.4 default_role text not null default 'viewer'::text
org_auth_domains.5 enabled boolean not null default true
org_auth_domains.6 created_by uuid not null
org_auth_domains.7 created_at timestamp with time zone not null default now()
org_auth_domains.8 updated_at timestamp with time zone not null default now()
page_incidents.1 tenant_id uuid not null
page_incidents.2 page_id uuid not null
page_incidents.3 incident_id uuid not null
page_plans.1 tenant_id uuid not null
page_plans.2 incident_id uuid not null
page_plans.3 schedule_id uuid not null
page_plans.4 due_at timestamp with time zone not null
pages.1 tenant_id uuid not null
pages.2 id uuid not null
pages.3 key text not null
pages.4 origin text not null
pages.5 method text not null
pages.6 incident_id uuid not null
pages.7 incident_acknowledged boolean not null
pages.8 person_id uuid
pages.9 caller_id uuid
pages.10 reason text not null
pages.11 state text not null default 'waiting'::text
pages.12 detail text
pages.13 attempts integer not null default 0
pages.14 next_at timestamp with time zone not null default now()
pages.15 reported_state text not null default 'waiting'::text
pages.16 report_at timestamp with time zone not null default now()
pages.17 claim_token uuid
pages.18 lease_until timestamp with time zone
pages.19 created_at timestamp with time zone not null default now()
pages.20 ended_at timestamp with time zone
pages.21 schedule_id uuid
password_resets.1 token_hash bytea not null
password_resets.2 user_id uuid not null
password_resets.3 email citext not null
password_resets.4 created_at timestamp with time zone not null default now()
password_resets.5 expires_at timestamp with time zone not null
password_resets.6 used_at timestamp with time zone acl=proreta_api=w/proreta_owner
plans.1 key text not null
plans.2 name text not null
plans.3 limits jsonb not null
plans.4 created_at timestamp with time zone not null default now()
plans.5 features text[] not null default ARRAY['incident_management'::text]
plans.6 is_system boolean not null default false
platform_settings.1 id boolean not null default true
platform_settings.2 registration_enabled boolean
platform_settings.3 updated_at timestamp with time zone
platform_settings.4 updated_by uuid
platform_settings.5 delivery_retention_days integer
platform_settings.6 rollup_retention_months integer
platform_settings.7 retention_updated_at timestamp with time zone
postmortems.1 id uuid not null
postmortems.2 tenant_id uuid not null
postmortems.3 incident_id uuid not null
postmortems.4 status text not null default 'draft'::text
postmortems.5 body_md text not null default ''::text
postmortems.6 public_body_md text not null default ''::text
postmortems.7 template_version integer not null default 1
postmortems.8 published_at timestamp with time zone
postmortems.9 created_by uuid
postmortems.10 updated_by uuid
postmortems.11 created_at timestamp with time zone not null default now()
postmortems.12 updated_at timestamp with time zone not null default now()
postmortems.13 version integer not null default 1
probe_locations.1 id uuid not null
probe_locations.2 code text not null
probe_locations.3 name text not null
probe_locations.4 provider text not null
probe_locations.5 region text not null
probe_locations.6 kind text not null
probe_locations.7 status text not null default 'active'::text
probe_locations.8 created_at timestamp with time zone not null default now()
project_members.1 tenant_id uuid not null
project_members.2 project_id uuid not null
project_members.3 user_id uuid not null
project_members.4 role text not null
project_members.5 created_at timestamp with time zone not null default now()
project_members.6 updated_at timestamp with time zone not null default now()
projects.1 id uuid not null
projects.2 tenant_id uuid not null
projects.3 name text not null
projects.4 slug text not null
projects.5 is_default boolean not null default false
projects.6 all_members boolean not null default false
projects.7 created_at timestamp with time zone not null default now()
projects.8 updated_at timestamp with time zone not null default now()
projects.9 deleted_at timestamp with time zone
result_rollups_hourly.1 tenant_id uuid not null
result_rollups_hourly.2 monitor_id uuid not null
result_rollups_hourly.3 location_id uuid not null
result_rollups_hourly.4 hour timestamp with time zone not null
result_rollups_hourly.5 total integer not null
result_rollups_hourly.6 ok_count integer not null
result_rollups_hourly.7 latency_sum_ms bigint not null
result_rollups_hourly.8 latency_histogram integer[] not null
result_rollups_hourly.9 computed_at timestamp with time zone not null default now()
rollup_dirty_hours.1 hour timestamp with time zone not null
rollup_dirty_hours.2 seq bigint not null
rollup_dirty_hours.3 marked_at timestamp with time zone not null default now()
rollup_state.1 singleton boolean not null default true
rollup_state.2 watermark timestamp with time zone not null
rollup_state.3 updated_at timestamp with time zone not null default now()
security_findings.1 id uuid not null
security_findings.2 tenant_id uuid not null
security_findings.3 project_id uuid
security_findings.4 number integer not null
security_findings.5 title text not null
security_findings.6 description text not null default ''::text
security_findings.7 severity text not null
security_findings.8 cvss_vector text
security_findings.9 cvss_score numeric(3,1)
security_findings.10 status text not null default 'open'::text
security_findings.11 component text
security_findings.12 incident_id uuid
security_findings.13 due_on date
security_findings.14 reported_by text not null default ''::text
security_findings.15 created_by uuid
security_findings.16 created_at timestamp with time zone not null default now()
security_findings.17 updated_at timestamp with time zone not null default now()
security_findings.18 version integer not null default 1
security_findings.19 assignee_user_id uuid
sessions.1 id uuid not null
sessions.2 user_id uuid not null
sessions.3 tenant_id uuid not null
sessions.4 token_hash bytea not null
sessions.5 csrf_token text not null
sessions.6 created_at timestamp with time zone not null default now()
sessions.7 expires_at timestamp with time zone not null
sessions.8 last_seen_at timestamp with time zone not null default now()
sessions.9 ip inet
sessions.10 user_agent text
sessions.11 opened_with_password boolean not null default false
specula_agents.1 tenant_id uuid not null
specula_agents.2 id uuid not null
specula_agents.3 name text not null acl=proreta_api=w/proreta_owner
specula_agents.4 token_hash bytea not null
specula_agents.5 all_projects boolean not null default true acl=proreta_api=w/proreta_owner
specula_agents.6 location_id uuid not null
specula_agents.7 version text
specula_agents.8 hostname text
specula_agents.9 last_seen_at timestamp with time zone
specula_agents.10 revoked_at timestamp with time zone
specula_agents.11 created_by uuid
specula_agents.12 created_at timestamp with time zone not null default now()
specula_agents.13 updated_at timestamp with time zone not null default now() acl=proreta_api=w/proreta_owner
specula_agents.14 capabilities text[] not null default '{}'::text[]
specula_agents.15 instance_id text
specula_agents.16 schedule_issued_at timestamp with time zone
specula_agents.17 buffer_depth integer
specula_agents.18 oldest_unsent_at timestamp with time zone
specula_agents.19 buffer_degraded boolean not null default false
specula_agents.20 clock_offset_ms bigint
specula_agents.21 last_hello_at timestamp with time zone
specula_agents.22 duplicate_instance_at timestamp with time zone
specula_agents.23 slot_counters jsonb
specula_projects.1 tenant_id uuid not null
specula_projects.2 specula_id uuid not null
specula_projects.3 project_id uuid not null
specula_projects.4 created_at timestamp with time zone not null default now()
specula_slot_losses.1 tenant_id uuid not null
specula_slot_losses.2 specula_id uuid not null
specula_slot_losses.3 hour timestamp with time zone not null
specula_slot_losses.4 kind text not null
specula_slot_losses.5 reason text not null
specula_slot_losses.6 count bigint not null
specula_slot_losses.7 updated_at timestamp with time zone not null default now()
status_page_components.1 id uuid not null
status_page_components.2 tenant_id uuid not null
status_page_components.3 page_id uuid not null
status_page_components.4 monitor_id uuid not null
status_page_components.5 public_name text not null
status_page_components.6 group_name text
status_page_components.7 position integer not null
status_page_components.8 created_at timestamp with time zone not null default now()
status_page_components.9 updated_at timestamp with time zone not null default now()
status_page_domains.1 id uuid not null
status_page_domains.2 tenant_id uuid not null
status_page_domains.3 page_id uuid not null
status_page_domains.4 host text not null
status_page_domains.5 state text not null default 'pending'::text
status_page_domains.6 is_primary boolean not null default false
status_page_domains.7 token text not null
status_page_domains.8 verified_at timestamp with time zone
status_page_domains.9 last_checked_at timestamp with time zone
status_page_domains.10 last_proof_at timestamp with time zone
status_page_domains.11 check_failures integer not null default 0
status_page_domains.12 last_error text
status_page_domains.13 disabled_at timestamp with time zone
status_page_domains.14 created_at timestamp with time zone not null default now()
status_page_domains.15 updated_at timestamp with time zone not null default now()
status_page_domains.16 released_at timestamp with time zone
status_page_released_slugs.1 tenant_id uuid not null
status_page_released_slugs.2 slug text not null
status_page_released_slugs.3 released_at timestamp with time zone not null default now()
status_page_snapshots.1 page_id uuid not null
status_page_snapshots.2 tenant_id uuid not null
status_page_snapshots.3 slug text not null
status_page_snapshots.4 payload jsonb not null
status_page_snapshots.5 etag text not null
status_page_snapshots.6 generated_at timestamp with time zone not null
status_pages.1 id uuid not null
status_pages.2 tenant_id uuid not null
status_pages.3 slug text not null
status_pages.4 title text not null
status_pages.5 description text not null default ''::text
status_pages.6 logo_url text
status_pages.7 accent_color text
status_pages.8 password_hash text
status_pages.9 published boolean not null default false
status_pages.10 created_at timestamp with time zone not null default now()
status_pages.11 updated_at timestamp with time zone not null default now()
status_pages.12 deleted_at timestamp with time zone
status_pages.13 project_id uuid
status_pages.14 members_only boolean not null default false
status_pages.15 bar_source text not null default 'checks'::text
telegram_account_codes.1 user_id uuid not null
telegram_account_codes.2 code_hash bytea not null
telegram_account_codes.3 expires_at timestamp with time zone not null
telegram_accounts.1 user_id uuid not null
telegram_accounts.2 telegram_user_id bigint not null
telegram_accounts.3 bot_id bigint not null
telegram_accounts.4 name text not null
telegram_accounts.5 linked_at timestamp with time zone not null default now()
telegram_bot.1 id boolean not null default true
telegram_bot.2 token_sealed bytea
telegram_bot.3 bot_id bigint not null
telegram_bot.4 username text not null
telegram_bot.5 version uuid not null default gen_random_uuid()
telegram_bot.6 update_offset bigint not null default 0
telegram_bot.7 reader_id uuid
telegram_bot.8 lease_until timestamp with time zone
telegram_bot.9 last_read_at timestamp with time zone
telegram_bot.10 last_error text
telegram_bot.11 updated_at timestamp with time zone not null default now()
telegram_bot.12 updated_by uuid
telegram_group_codes.1 tenant_id uuid not null
telegram_group_codes.2 code_hash bytea not null
telegram_group_codes.3 user_id uuid not null
telegram_group_codes.4 project_id uuid
telegram_group_codes.5 channel_id uuid
telegram_group_codes.6 expires_at timestamp with time zone not null
telegram_messages.1 tenant_id uuid not null
telegram_messages.2 id uuid not null
telegram_messages.3 bot_id bigint not null
telegram_messages.4 chat_id text not null
telegram_messages.5 message_id bigint not null
telegram_messages.6 channel_id uuid
telegram_messages.7 incident_id uuid not null
telegram_messages.8 has_button boolean not null
telegram_messages.9 created_at timestamp with time zone not null default now()
telegram_messages.10 page_id uuid
tenants.1 id uuid not null
tenants.2 slug text not null
tenants.3 name text not null
tenants.4 status text not null default 'active'::text
tenants.5 limits jsonb not null default '{}'::jsonb
tenants.6 created_at timestamp with time zone not null default now()
tenants.7 updated_at timestamp with time zone not null default now() acl=proreta_api=w/proreta_owner
tenants.8 deleted_at timestamp with time zone
tenants.9 plan_key text not null default 'internal'::text
users.1 id uuid not null acl=proreta_api=a/proreta_owner
users.2 email citext not null acl=proreta_api=aw/proreta_owner
users.3 password_hash text acl=proreta_api=aw/proreta_owner
users.4 display_name text not null default ''::text acl=proreta_api=aw/proreta_owner
users.5 status text not null default 'active'::text acl=proreta_api=w/proreta_owner
users.6 created_at timestamp with time zone not null default now()
users.7 updated_at timestamp with time zone not null default now() acl=proreta_api=w/proreta_owner
users.8 is_platform_admin boolean not null default false
users.9 email_verified_at timestamp with time zone acl=proreta_api=aw/proreta_owner
users.10 password_changed_at timestamp with time zone acl=proreta_api=w/proreta_owner
users.11 configured_password_hash text acl=proreta_api=w/proreta_owner
users.12 password_must_change boolean not null default false acl=proreta_api=aw/proreta_owner
users.13 is_system_admin boolean not null default false
users.14 deleted_at timestamp with time zone

-- constraints
api_tokens api_tokens_name_check CHECK (((length(name) >= 1) AND (length(name) <= 100)))
api_tokens api_tokens_pkey PRIMARY KEY (tenant_id, id)
api_tokens api_tokens_scope_check CHECK ((scope = ANY (ARRAY['read'::text, 'write'::text])))
api_tokens api_tokens_tenant_id_user_id_fkey FOREIGN KEY (tenant_id, user_id) REFERENCES memberships(tenant_id, user_id) ON DELETE CASCADE
api_tokens api_tokens_token_hash_check CHECK ((length(token_hash) = 32))
api_tokens api_tokens_token_hash_key UNIQUE (token_hash)
audit_log audit_log_action_check CHECK (((length(action) >= 1) AND (length(action) <= 100)))
audit_log audit_log_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES users(id)
audit_log audit_log_entity_type_check CHECK (((length(entity_type) >= 1) AND (length(entity_type) <= 100)))
audit_log audit_log_pkey PRIMARY KEY (id)
audit_log audit_log_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
auth_identities auth_identities_email_check CHECK (((length((email)::text) >= 3) AND (length((email)::text) <= 320)))
auth_identities auth_identities_hosted_domain_check CHECK (((length(hosted_domain) >= 1) AND (length(hosted_domain) <= 253)))
auth_identities auth_identities_known_provider CHECK ((provider = ANY (ARRAY['google'::text, 'github'::text])))
auth_identities auth_identities_pkey PRIMARY KEY (provider, subject)
auth_identities auth_identities_provider_check CHECK (((length(provider) >= 1) AND (length(provider) <= 64)))
auth_identities auth_identities_subject_check CHECK (((length(subject) >= 1) AND (length(subject) <= 255)))
auth_identities auth_identities_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id)
check_results check_results_check CHECK ((ok = (error_kind IS NULL)))
check_results check_results_error_kind_check CHECK (((length(error_kind) >= 1) AND (length(error_kind) <= 64)))
check_results check_results_latency_ms_check CHECK ((latency_ms >= 0))
check_results check_results_pkey PRIMARY KEY (monitor_id, checked_at, location_id)
check_results check_results_status_code_check CHECK (((status_code >= 100) AND (status_code <= 599)))
check_results check_results_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
email_settings email_settings_check CHECK (((username = ''::text) = (octet_length(password_sealed) = 0)))
email_settings email_settings_check1 CHECK (((username = ''::text) OR (tls <> 'none'::text)))
email_settings email_settings_check2 CHECK (((host = ''::text) = (from_header = ''::text)))
email_settings email_settings_check3 CHECK (((tested_version IS NULL) = (tested_at IS NULL)))
email_settings email_settings_check4 CHECK (((host <> ''::text) OR ((tested_version IS NULL) AND (NOT (send_invitations OR send_email_verification OR allow_password_reset)))))
email_settings email_settings_check5 CHECK (((NOT (send_invitations OR send_email_verification OR allow_password_reset)) OR (tested_version = connection_version)))
email_settings email_settings_from_header_check CHECK ((length(from_header) <= 320))
email_settings email_settings_host_check CHECK ((length(host) <= 253))
email_settings email_settings_id_check CHECK (id)
email_settings email_settings_password_key_id_check CHECK ((length(password_key_id) <= 64))
email_settings email_settings_password_sealed_check CHECK ((octet_length(password_sealed) <= 1024))
email_settings email_settings_pkey PRIMARY KEY (id)
email_settings email_settings_port_check CHECK (((port >= 1) AND (port <= 65535)))
email_settings email_settings_require_verified_check CHECK (((NOT require_verified_email) OR send_email_verification))
email_settings email_settings_test_error_check CHECK ((length(test_error) <= 40))
email_settings email_settings_tls_check CHECK ((tls = ANY (ARRAY['starttls'::text, 'tls'::text, 'none'::text])))
email_settings email_settings_username_check CHECK ((length(username) <= 256))
email_verifications email_verifications_check CHECK ((expires_at > created_at))
email_verifications email_verifications_email_check CHECK (((length((email)::text) >= 3) AND (length((email)::text) <= 320)))
email_verifications email_verifications_pkey PRIMARY KEY (token_hash)
email_verifications email_verifications_token_hash_check CHECK ((length(token_hash) = 32))
email_verifications email_verifications_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id)
goose_db_version goose_db_version_pkey PRIMARY KEY (id)
heartbeat_tokens heartbeat_tokens_pkey PRIMARY KEY (monitor_id)
heartbeat_tokens heartbeat_tokens_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
heartbeat_tokens heartbeat_tokens_tenant_id_monitor_id_key UNIQUE (tenant_id, monitor_id)
heartbeat_tokens heartbeat_tokens_token_hash_check CHECK ((length(token_hash) = 32))
heartbeat_tokens heartbeat_tokens_token_hash_key UNIQUE (token_hash)
incident_access incident_access_granted_by_fkey FOREIGN KEY (granted_by) REFERENCES users(id)
incident_access incident_access_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_access incident_access_pkey PRIMARY KEY (tenant_id, incident_id, user_id)
incident_access incident_access_user_fkey FOREIGN KEY (user_id) REFERENCES users(id)
incident_approvals incident_approvals_decided_by_fkey FOREIGN KEY (decided_by) REFERENCES users(id)
incident_approvals incident_approvals_decided_check CHECK (((status = 'pending'::text) = (decided_at IS NULL)))
incident_approvals incident_approvals_decision_note_check CHECK ((char_length(decision_note) <= 2000))
incident_approvals incident_approvals_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_approvals incident_approvals_kind_check CHECK ((kind ~ '^[a-z][a-z_]{1,39}$'::text))
incident_approvals incident_approvals_note_check CHECK ((char_length(note) <= 2000))
incident_approvals incident_approvals_pkey PRIMARY KEY (id)
incident_approvals incident_approvals_requested_by_fkey FOREIGN KEY (requested_by) REFERENCES users(id)
incident_approvals incident_approvals_requested_from_check CHECK ((char_length(requested_from) <= 200))
incident_approvals incident_approvals_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text])))
incident_approvals incident_approvals_tenant_id_id_key UNIQUE (tenant_id, id)
incident_counters incident_counters_kind_check CHECK ((kind = ANY (ARRAY['incident'::text, 'restricted'::text, 'finding'::text])))
incident_counters incident_counters_last_number_check CHECK ((last_number >= 1))
incident_counters incident_counters_pkey PRIMARY KEY (tenant_id, project_id, kind)
incident_counters incident_counters_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
incident_deadlines incident_deadlines_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
incident_deadlines incident_deadlines_done_by_fkey FOREIGN KEY (done_by) REFERENCES users(id)
incident_deadlines incident_deadlines_done_check CHECK (((done_at IS NULL) = (done_by IS NULL)))
incident_deadlines incident_deadlines_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_deadlines incident_deadlines_label_check CHECK (((char_length(label) >= 1) AND (char_length(label) <= 120)))
incident_deadlines incident_deadlines_pkey PRIMARY KEY (id)
incident_deadlines incident_deadlines_preset_check CHECK ((preset = ANY (ARRAY['gdpr_72h'::text, 'nis2_early_24h'::text, 'nis2_notification_72h'::text, 'nis2_final_1m'::text, 'cra_early_24h'::text, 'cra_final_14d'::text, 'custom'::text])))
incident_deadlines incident_deadlines_tenant_id_id_key UNIQUE (tenant_id, id)
incident_events incident_events_actor_fkey FOREIGN KEY (actor_user_id) REFERENCES users(id)
incident_events incident_events_actor_label_check CHECK ((char_length(actor_label) <= 200))
incident_events incident_events_audience_check CHECK ((audience = ANY (ARRAY['internal'::text, 'public'::text])))
incident_events incident_events_body_check CHECK ((char_length(body) <= 20000))
incident_events incident_events_data_check CHECK (((jsonb_typeof(data) = 'object'::text) AND (pg_column_size(data) <= 8192)))
incident_events incident_events_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_events incident_events_kind_check CHECK ((kind = ANY (ARRAY['created'::text, 'resolved'::text, 'status_changed'::text, 'severity_changed'::text, 'details_changed'::text, 'update_posted'::text, 'note_added'::text, 'evidence_added'::text, 'acknowledged'::text, 'commander_changed'::text, 'monitor_linked'::text, 'monitor_unlinked'::text, 'page_published'::text, 'page_unpublished'::text, 'tags_changed'::text, 'followup_added'::text, 'followup_changed'::text, 'deadline_added'::text, 'deadline_done'::text, 'postmortem_status_changed'::text, 'postmortem_published'::text, 'redacted'::text, 'access_granted'::text, 'access_revoked'::text, 'project_linked'::text, 'project_unlinked'::text, 'approval_requested'::text, 'approval_decided'::text, 'reopened'::text, 'merged'::text, 'paged'::text, 'page_ended'::text])))
incident_events incident_events_pkey PRIMARY KEY (id)
incident_events incident_events_redacted_by_fkey FOREIGN KEY (redacted_by) REFERENCES users(id)
incident_events incident_events_redacted_check CHECK (((redacted_at IS NULL) OR ((body = ''::text) AND (data = '{}'::jsonb))))
incident_events incident_events_tenant_id_id_key UNIQUE (tenant_id, id)
incident_followups incident_followups_completed_check CHECK (((status = 'completed'::text) = (completed_at IS NOT NULL)))
incident_followups incident_followups_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
incident_followups incident_followups_finding_fkey FOREIGN KEY (tenant_id, finding_id) REFERENCES security_findings(tenant_id, id)
incident_followups incident_followups_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_followups incident_followups_notes_check CHECK ((char_length(notes) <= 4000))
incident_followups incident_followups_owner_fkey FOREIGN KEY (owner_user_id) REFERENCES users(id)
incident_followups incident_followups_parent_check CHECK ((num_nonnulls(incident_id, finding_id) = 1))
incident_followups incident_followups_pkey PRIMARY KEY (id)
incident_followups incident_followups_status_check CHECK ((status = ANY (ARRAY['outstanding'::text, 'completed'::text, 'not_doing'::text])))
incident_followups incident_followups_tenant_id_id_key UNIQUE (tenant_id, id)
incident_followups incident_followups_title_check CHECK (((char_length(title) >= 1) AND (char_length(title) <= 200)))
incident_followups incident_followups_url_check CHECK (((external_url ~ '^https://'::text) AND (char_length(external_url) <= 2000)))
incident_monitors incident_monitors_pkey PRIMARY KEY (incident_id, monitor_id)
incident_monitors incident_monitors_tenant_id_incident_id_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_monitors incident_monitors_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
incident_org_counters incident_org_counters_kind_check CHECK ((kind = ANY (ARRAY['incident'::text, 'restricted'::text, 'finding'::text])))
incident_org_counters incident_org_counters_last_number_check CHECK ((last_number >= 1))
incident_org_counters incident_org_counters_pkey PRIMARY KEY (tenant_id, kind)
incident_org_counters incident_org_counters_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
incident_projects incident_projects_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_projects incident_projects_pkey PRIMARY KEY (incident_id, project_id)
incident_projects incident_projects_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
incident_settings incident_settings_finding_template_check CHECK (((char_length(finding_template) >= 1) AND (char_length(finding_template) <= 20000)))
incident_settings incident_settings_incident_template_check CHECK (((char_length(incident_template) >= 1) AND (char_length(incident_template) <= 20000)))
incident_settings incident_settings_pkey PRIMARY KEY (tenant_id)
incident_settings incident_settings_reopen_window_check CHECK (((reopen_window_minutes >= 0) AND (reopen_window_minutes <= 1440)))
incident_settings incident_settings_template_check CHECK (((char_length(postmortem_template) >= 1) AND (char_length(postmortem_template) <= 20000)))
incident_settings incident_settings_tenant_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
incident_settings incident_settings_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users(id)
incident_status_page_exclusions incident_status_page_exclusions_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_status_page_exclusions incident_status_page_exclusions_page_fkey FOREIGN KEY (tenant_id, status_page_id) REFERENCES status_pages(tenant_id, id)
incident_status_page_exclusions incident_status_page_exclusions_pkey PRIMARY KEY (tenant_id, incident_id, status_page_id)
incident_status_pages incident_status_pages_impact_check CHECK ((impact = ANY (ARRAY['none'::text, 'degraded'::text, 'outage'::text])))
incident_status_pages incident_status_pages_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_status_pages incident_status_pages_page_fkey FOREIGN KEY (tenant_id, status_page_id) REFERENCES status_pages(tenant_id, id)
incident_status_pages incident_status_pages_pkey PRIMARY KEY (tenant_id, incident_id, status_page_id)
incident_tags incident_tags_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
incident_tags incident_tags_pkey PRIMARY KEY (tenant_id, incident_id, tag)
incident_tags incident_tags_tag_check CHECK ((tag ~ '^[a-z0-9][a-z0-9-]{0,39}$'::text))
incidents incidents_check CHECK (((resolved_at IS NULL) = (resolve_reason IS NULL)))
incidents incidents_commander_fkey FOREIGN KEY (commander_user_id) REFERENCES users(id)
incidents incidents_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
incidents incidents_manual_check CHECK (((source = ANY (ARRAY['manual'::text, 'security'::text])) = ((number IS NOT NULL) AND (title IS NOT NULL))))
incidents incidents_merged_into_check CHECK (((merged_into_id IS NULL) OR (merged_into_id <> id)))
incidents incidents_merged_into_fkey FOREIGN KEY (tenant_id, merged_into_id) REFERENCES incidents(tenant_id, id)
incidents incidents_monitor_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
incidents incidents_number_check CHECK ((number >= 1))
incidents incidents_number_kind_check CHECK ((number_kind = ANY (ARRAY['incident'::text, 'restricted'::text])))
incidents incidents_one_owner_check CHECK (((monitor_id IS NULL) OR (specula_id IS NULL)))
incidents incidents_pkey PRIMARY KEY (id)
incidents incidents_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
incidents incidents_public_title_check CHECK (((char_length(public_title) >= 1) AND (char_length(public_title) <= 200)))
incidents incidents_reason_check CHECK (((length(reason) >= 1) AND (length(reason) <= 64)))
incidents incidents_resolve_reason_check CHECK ((resolve_reason = ANY (ARRAY['recovered'::text, 'paused'::text, 'deleted'::text, 'url_changed'::text, 'location_changed'::text, 'revoked'::text, 'manual'::text, 'merged'::text])))
incidents incidents_severity_check CHECK ((severity = ANY (ARRAY['sev1'::text, 'sev2'::text, 'sev3'::text, 'sev4'::text])))
incidents incidents_source_check CHECK ((source = ANY (ARRAY['monitor'::text, 'specula'::text, 'manual'::text, 'security'::text])))
incidents incidents_source_owner_check CHECK ((((source = 'monitor'::text) = (monitor_id IS NOT NULL)) AND ((source = 'specula'::text) = (specula_id IS NOT NULL))))
incidents incidents_specula_fkey FOREIGN KEY (tenant_id, specula_id) REFERENCES specula_agents(tenant_id, id)
incidents incidents_status_check CHECK ((status = ANY (ARRAY['open'::text, 'investigating'::text, 'identified'::text, 'mitigated'::text, 'resolved'::text])))
incidents incidents_status_resolved_check CHECK (((status = 'resolved'::text) = (resolved_at IS NOT NULL)))
incidents incidents_summary_check CHECK ((char_length(summary) <= 100000))
incidents incidents_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
incidents incidents_tenant_id_id_key UNIQUE (tenant_id, id)
incidents incidents_title_check CHECK (((char_length(title) >= 1) AND (char_length(title) <= 200)))
incidents incidents_visibility_check CHECK ((visibility = ANY (ARRAY['tenant'::text, 'restricted'::text])))
invitations invitations_accepted_by_fkey FOREIGN KEY (accepted_by) REFERENCES users(id)
invitations invitations_accepted_pair CHECK (((accepted_at IS NULL) = (accepted_by IS NULL)))
invitations invitations_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
invitations invitations_email_hash_check CHECK (((email_hash IS NULL) OR (length(email_hash) = 32)))
invitations invitations_expiry CHECK ((expires_at > created_at))
invitations invitations_expiry_max CHECK ((expires_at <= (created_at + '30 days'::interval)))
invitations invitations_label_check CHECK ((length(label) <= 80))
invitations invitations_pkey PRIMARY KEY (id)
invitations invitations_project_fk FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
invitations invitations_role_check CHECK ((role = ANY (ARRAY['owner'::text, 'maintainer'::text, 'member'::text, 'viewer'::text])))
invitations invitations_single_outcome CHECK (((accepted_at IS NULL) OR (revoked_at IS NULL)))
invitations invitations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
invitations invitations_tenant_id_id_key UNIQUE (tenant_id, id)
invitations invitations_token_hash_check CHECK ((length(token_hash) = 32))
invitations invitations_token_hash_key UNIQUE (token_hash)
mail_outbox mail_outbox_attempts_check CHECK ((attempts >= 0))
mail_outbox mail_outbox_check CHECK ((expires_at > created_at))
mail_outbox mail_outbox_check1 CHECK (((status = 'in_progress'::text) = (lease_until IS NOT NULL)))
mail_outbox mail_outbox_check2 CHECK (((status = 'in_progress'::text) = (claim_token IS NOT NULL)))
mail_outbox mail_outbox_check3 CHECK (((status = ANY (ARRAY['sent'::text, 'failed'::text])) = (finished_at IS NOT NULL)))
mail_outbox mail_outbox_check4 CHECK (((status = ANY (ARRAY['pending'::text, 'in_progress'::text])) = (octet_length(payload) > 0)))
mail_outbox mail_outbox_kind_check CHECK ((kind ~ '^[a-z][a-z_]{0,39}$'::text))
mail_outbox mail_outbox_last_error_check CHECK ((length(last_error) <= 500))
mail_outbox mail_outbox_payload_check CHECK ((octet_length(payload) <= 8192))
mail_outbox mail_outbox_pkey PRIMARY KEY (id)
mail_outbox mail_outbox_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'in_progress'::text, 'sent'::text, 'failed'::text])))
memberships memberships_incident_access_check CHECK ((incident_access = ANY (ARRAY['read'::text, 'work'::text])))
memberships memberships_pkey PRIMARY KEY (tenant_id, user_id)
memberships memberships_role_check CHECK ((role = ANY (ARRAY['owner'::text, 'maintainer'::text, 'member'::text, 'viewer'::text])))
memberships memberships_security_access_check CHECK ((security_access = ANY (ARRAY['read'::text, 'work'::text])))
memberships memberships_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
memberships memberships_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id)
monitor_channels monitor_channels_pkey PRIMARY KEY (monitor_id, channel_id)
monitor_channels monitor_channels_tenant_id_channel_id_fkey FOREIGN KEY (tenant_id, channel_id) REFERENCES notification_channels(tenant_id, id)
monitor_channels monitor_channels_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
monitor_location_state monitor_location_state_check CHECK (((lease_token IS NULL) = (lease_until IS NULL)))
monitor_location_state monitor_location_state_consecutive_failures_check CHECK ((consecutive_failures >= 0))
monitor_location_state monitor_location_state_pkey PRIMARY KEY (monitor_id, location_id)
monitor_location_state monitor_location_state_status_check CHECK ((status = ANY (ARRAY['unknown'::text, 'up'::text, 'down'::text])))
monitor_location_state monitor_location_state_tenant_id_monitor_id_location_id_fkey FOREIGN KEY (tenant_id, monitor_id, location_id) REFERENCES monitor_locations(tenant_id, monitor_id, location_id)
monitor_locations monitor_locations_location_id_fkey FOREIGN KEY (location_id) REFERENCES probe_locations(id)
monitor_locations monitor_locations_pkey PRIMARY KEY (monitor_id, location_id)
monitor_locations monitor_locations_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
monitor_locations monitor_locations_tenant_id_monitor_id_location_id_key UNIQUE (tenant_id, monitor_id, location_id)
monitor_schedule_epochs monitor_schedule_epochs_anchor_check CHECK ((anchor > 0))
monitor_schedule_epochs monitor_schedule_epochs_check CHECK (((active_until IS NULL) OR (active_until >= active_from)))
monitor_schedule_epochs monitor_schedule_epochs_epoch_check CHECK ((epoch >= 1))
monitor_schedule_epochs monitor_schedule_epochs_interval_seconds_check CHECK ((interval_seconds > 0))
monitor_schedule_epochs monitor_schedule_epochs_pkey PRIMARY KEY (monitor_id, location_id, epoch)
monitor_schedule_epochs monitor_schedule_epochs_tenant_id_monitor_id_location_id_fkey FOREIGN KEY (tenant_id, monitor_id, location_id) REFERENCES monitor_locations(tenant_id, monitor_id, location_id)
monitor_state monitor_state_current_incident_fkey FOREIGN KEY (tenant_id, current_incident_id) REFERENCES incidents(tenant_id, id)
monitor_state monitor_state_last_error_kind_check CHECK (((length(last_error_kind) >= 1) AND (length(last_error_kind) <= 64)))
monitor_state monitor_state_pkey PRIMARY KEY (monitor_id)
monitor_state monitor_state_status_check CHECK ((status = ANY (ARRAY['unknown'::text, 'up'::text, 'down'::text])))
monitor_state monitor_state_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
monitors monitors_check CHECK (((timeout_seconds > 0) AND (timeout_seconds < interval_seconds)))
monitors monitors_config_check CHECK ((jsonb_typeof(config) = 'object'::text))
monitors monitors_failure_threshold_check CHECK (((failure_threshold >= 1) AND (failure_threshold <= 3)))
monitors monitors_fixed_interval CHECK (((type = 'heartbeat'::text) OR (interval_seconds = 60)))
monitors monitors_fixed_timeout CHECK (((type = 'heartbeat'::text) OR (timeout_seconds = 10)))
monitors monitors_heartbeat_check CHECK (((type <> 'heartbeat'::text) OR (((interval_seconds >= 60) AND (interval_seconds <= 86400)) AND (failure_threshold = 1) AND
CASE
    WHEN ((jsonb_typeof((config -> 'graceSeconds'::text)) = 'number'::text) AND ((config ->> 'graceSeconds'::text) ~ '^[0-9]+$'::text)) THEN ((((config ->> 'graceSeconds'::text))::numeric >= (0)::numeric) AND (((config ->> 'graceSeconds'::text))::numeric <= (3600)::numeric))
    ELSE false
END)))
monitors monitors_interval_seconds_check CHECK ((interval_seconds > 0))
monitors monitors_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 80)))
monitors monitors_pkey PRIMARY KEY (id)
monitors monitors_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
monitors monitors_tcp_check CHECK (((type <> 'tcp'::text) OR ((COALESCE(jsonb_typeof((config -> 'host'::text)), ''::text) = 'string'::text) AND
CASE
    WHEN ((jsonb_typeof((config -> 'port'::text)) = 'number'::text) AND ((config ->> 'port'::text) ~ '^[0-9]+$'::text)) THEN ((((config ->> 'port'::text))::numeric >= (1)::numeric) AND (((config ->> 'port'::text))::numeric <= (65535)::numeric))
    ELSE false
END)))
monitors monitors_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
monitors monitors_tenant_id_id_key UNIQUE (tenant_id, id)
monitors monitors_type_check CHECK ((type = ANY (ARRAY['http'::text, 'tcp'::text, 'heartbeat'::text])))
notification_channels notification_channels_body_template_check CHECK ((char_length(body_template) <= 8192))
notification_channels notification_channels_config_encrypted_check CHECK (((length(config_encrypted) >= 1) AND (length(config_encrypted) <= 4096)))
notification_channels notification_channels_config_present CHECK (((deleted_at IS NOT NULL) OR ((config_encrypted IS NOT NULL) = (type <> 'telegram_bot'::text))))
notification_channels notification_channels_content_type_check CHECK ((content_type = ANY (ARRAY['json'::text, 'text'::text])))
notification_channels notification_channels_events_check CHECK ((((cardinality(events) >= 1) AND (cardinality(events) <= 8)) AND (events <@ ARRAY['down'::text, 'recovered'::text, 'tls_expiring'::text, 'agent_offline'::text, 'agent_online'::text, 'incident_opened'::text, 'incident_updated'::text, 'incident_resolved'::text])))
notification_channels notification_channels_mention_check CHECK (((cardinality(mention) <= 3) AND (array_to_string(mention, ' '::text) ~ '^((@here|@channel|<!subteam\^[A-Z0-9]{2,20}>|<@[UW][A-Z0-9]{2,20}>)( |$))*$'::text)))
notification_channels notification_channels_name_check CHECK (((length(name) >= 1) AND (length(name) <= 60)))
notification_channels notification_channels_pkey PRIMARY KEY (id)
notification_channels notification_channels_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
notification_channels notification_channels_reminder_minutes_check CHECK (((reminder_minutes = 0) OR ((reminder_minutes >= 5) AND (reminder_minutes <= 1440))))
notification_channels notification_channels_status_check CHECK ((status = ANY (ARRAY['active'::text, 'failed'::text])))
notification_channels notification_channels_telegram_chat_id_check CHECK ((telegram_chat_id ~ '^(-?[1-9][0-9]{0,15}|@[A-Za-z][A-Za-z0-9_]{3,31})$'::text))
notification_channels notification_channels_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
notification_channels notification_channels_tenant_id_id_key UNIQUE (tenant_id, id)
notification_channels notification_channels_type_check CHECK ((type = ANY (ARRAY['slack_webhook'::text, 'webhook'::text, 'telegram'::text, 'telegram_bot'::text])))
notification_channels notification_channels_webhook_shape CHECK ((((type = 'webhook'::text) AND (content_type IS NOT NULL) AND (body_template IS NOT NULL) AND (mention = '{}'::text[]) AND (telegram_chat_id IS NULL) AND (telegram_bot_id IS NULL)) OR ((type = 'slack_webhook'::text) AND (content_type IS NULL) AND (body_template IS NULL) AND (telegram_chat_id IS NULL) AND (telegram_bot_id IS NULL)) OR ((type = 'telegram'::text) AND (content_type IS NULL) AND (body_template IS NULL) AND (mention = '{}'::text[]) AND (telegram_chat_id IS NOT NULL) AND (telegram_bot_id IS NULL)) OR ((type = 'telegram_bot'::text) AND (content_type IS NULL) AND (body_template IS NULL) AND (mention = '{}'::text[]) AND (telegram_chat_id IS NOT NULL) AND (telegram_bot_id IS NOT NULL) AND (NOT allow_restricted))))
notification_deliveries notification_deliveries_attempts_check CHECK ((attempts >= 0))
notification_deliveries notification_deliveries_check CHECK (((status = 'in_progress'::text) = (lease_until IS NOT NULL)))
notification_deliveries notification_deliveries_check1 CHECK (((status = 'sent'::text) = (sent_at IS NOT NULL)))
notification_deliveries notification_deliveries_check2 CHECK (((kind = 'tls_expiring'::text) OR (incident_id IS NOT NULL)))
notification_deliveries notification_deliveries_claim_token_check CHECK (((status = 'in_progress'::text) = (claim_token IS NOT NULL)))
notification_deliveries notification_deliveries_kind_check CHECK ((kind = ANY (ARRAY['opened'::text, 'resolved'::text, 'tls_expiring'::text, 'reminder'::text, 'acknowledged'::text, 'agent_offline'::text, 'agent_online'::text, 'incident_opened'::text, 'incident_updated'::text, 'incident_resolved'::text])))
notification_deliveries notification_deliveries_last_error_check CHECK ((length(last_error) <= 500))
notification_deliveries notification_deliveries_payload_check CHECK ((jsonb_typeof(payload) = 'object'::text))
notification_deliveries notification_deliveries_pkey PRIMARY KEY (id)
notification_deliveries notification_deliveries_specula_fkey FOREIGN KEY (tenant_id, specula_id) REFERENCES specula_agents(tenant_id, id)
notification_deliveries notification_deliveries_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'in_progress'::text, 'sent'::text, 'failed'::text])))
notification_deliveries notification_deliveries_subject_check CHECK (
CASE
    WHEN (kind = ANY (ARRAY['incident_opened'::text, 'incident_updated'::text, 'incident_resolved'::text])) THEN ((monitor_id IS NULL) AND (specula_id IS NULL) AND (incident_id IS NOT NULL))
    WHEN (kind = 'acknowledged'::text) THEN ((specula_id IS NOT NULL) <> (monitor_id IS NOT NULL))
    ELSE (((kind = ANY (ARRAY['agent_offline'::text, 'agent_online'::text])) = (specula_id IS NOT NULL)) AND ((specula_id IS NOT NULL) <> (monitor_id IS NOT NULL)))
END)
notification_deliveries notification_deliveries_tenant_id_channel_id_fkey FOREIGN KEY (tenant_id, channel_id) REFERENCES notification_channels(tenant_id, id)
notification_deliveries notification_deliveries_tenant_id_incident_id_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
notification_deliveries notification_deliveries_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
on_call_overrides on_call_overrides_check CHECK ((starts_at < ends_at))
on_call_overrides on_call_overrides_pkey PRIMARY KEY (tenant_id, id)
on_call_overrides on_call_overrides_tenant_id_schedule_id_fkey FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules(tenant_id, id) ON DELETE CASCADE
on_call_overrides on_call_overrides_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id)
on_call_projects on_call_projects_pkey PRIMARY KEY (tenant_id, project_id)
on_call_projects on_call_projects_tenant_id_project_id_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
on_call_projects on_call_projects_tenant_id_schedule_id_fkey FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules(tenant_id, id) ON DELETE CASCADE
on_call_rotations on_call_rotations_pkey PRIMARY KEY (tenant_id, schedule_id, starts_at)
on_call_rotations on_call_rotations_shifts_check CHECK ((jsonb_typeof(shifts) = 'array'::text))
on_call_rotations on_call_rotations_tenant_id_schedule_id_fkey FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules(tenant_id, id) ON DELETE CASCADE
on_call_rotations on_call_rotations_time_zone_check CHECK (((char_length(time_zone) >= 1) AND (char_length(time_zone) <= 64)))
on_call_schedules on_call_schedules_auto_page_delay_minutes_check CHECK (((auto_page_delay_minutes >= 0) AND (auto_page_delay_minutes <= 1440)))
on_call_schedules on_call_schedules_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 80)))
on_call_schedules on_call_schedules_pkey PRIMARY KEY (tenant_id, id)
on_call_schedules on_call_schedules_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
org_auth_domains org_auth_domains_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
org_auth_domains org_auth_domains_default_role_check CHECK ((default_role = ANY (ARRAY['maintainer'::text, 'member'::text, 'viewer'::text])))
org_auth_domains org_auth_domains_domain_check CHECK ((((length(domain) >= 3) AND (length(domain) <= 253)) AND (domain ~ '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$'::text)))
org_auth_domains org_auth_domains_domain_key UNIQUE (domain)
org_auth_domains org_auth_domains_pkey PRIMARY KEY (id)
org_auth_domains org_auth_domains_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
org_auth_domains org_auth_domains_tenant_id_id_key UNIQUE (tenant_id, id)
page_incidents page_incidents_pkey PRIMARY KEY (tenant_id, page_id, incident_id)
page_incidents page_incidents_tenant_id_incident_id_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id) ON DELETE CASCADE
page_incidents page_incidents_tenant_id_page_id_fkey FOREIGN KEY (tenant_id, page_id) REFERENCES pages(tenant_id, id) ON DELETE CASCADE
page_plans page_plans_pkey PRIMARY KEY (tenant_id, incident_id)
page_plans page_plans_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
page_plans page_plans_tenant_id_incident_id_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id) ON DELETE CASCADE
page_plans page_plans_tenant_id_schedule_id_fkey FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules(tenant_id, id) ON DELETE CASCADE
pages pages_attempts_check CHECK ((attempts >= 0))
pages pages_caller_check CHECK (((origin = 'automatic'::text) = (caller_id IS NULL)))
pages pages_caller_id_fkey FOREIGN KEY (caller_id) REFERENCES users(id)
pages pages_check CHECK (((claim_token IS NULL) = (lease_until IS NULL)))
pages pages_check1 CHECK (((ended_at IS NULL) = (state = ANY (ARRAY['waiting'::text, 'active'::text]))))
pages pages_detail_check CHECK ((detail ~ '^[a-z][a-z_]{0,39}$'::text))
pages pages_key UNIQUE (tenant_id, key)
pages pages_key_check CHECK (((char_length(key) >= 1) AND (char_length(key) <= 200)))
pages pages_method_check CHECK ((method = 'telegram'::text))
pages pages_origin_check CHECK ((origin = ANY (ARRAY['manual'::text, 'automatic'::text])))
pages pages_person_check CHECK (((person_id IS NOT NULL) OR ((origin = 'automatic'::text) AND (state = 'failed'::text))))
pages pages_person_id_fkey FOREIGN KEY (person_id) REFERENCES users(id)
pages pages_pkey PRIMARY KEY (tenant_id, id)
pages pages_reason_check CHECK (((char_length(reason) >= 1) AND (char_length(reason) <= 500)))
pages pages_schedule_check CHECK (((schedule_id IS NULL) OR (origin = 'automatic'::text)))
pages pages_schedule_fkey FOREIGN KEY (tenant_id, schedule_id) REFERENCES on_call_schedules(tenant_id, id) ON DELETE SET NULL (schedule_id)
pages pages_state_check CHECK ((state = ANY (ARRAY['waiting'::text, 'active'::text, 'acknowledged'::text, 'no_answer'::text, 'failed'::text, 'cancelled'::text])))
pages pages_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
pages pages_tenant_id_incident_id_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id) ON DELETE CASCADE
password_resets password_resets_check CHECK ((expires_at > created_at))
password_resets password_resets_email_check CHECK (((length((email)::text) >= 3) AND (length((email)::text) <= 320)))
password_resets password_resets_pkey PRIMARY KEY (token_hash)
password_resets password_resets_token_hash_check CHECK ((length(token_hash) = 32))
password_resets password_resets_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id)
plans plans_features_names CHECK (((array_position(features, NULL::text) IS NULL) AND ((cardinality(features) = 0) OR (array_to_string(features, ','::text) ~ '^[a-z0-9_-]{1,64}(,[a-z0-9_-]{1,64})*$'::text))))
plans plans_key_check CHECK ((key ~ '^[a-z0-9][a-z0-9-]{0,62}$'::text))
plans plans_limits_check CHECK ((jsonb_typeof(limits) = 'object'::text))
plans plans_name_check CHECK (((length(name) >= 1) AND (length(name) <= 200)))
plans plans_pkey PRIMARY KEY (key)
platform_settings platform_settings_id_check CHECK (id)
platform_settings platform_settings_pkey PRIMARY KEY (id)
postmortems postmortems_body_md_check CHECK ((octet_length(body_md) <= 204800))
postmortems postmortems_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
postmortems postmortems_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
postmortems postmortems_incident_key UNIQUE (tenant_id, incident_id)
postmortems postmortems_pkey PRIMARY KEY (id)
postmortems postmortems_public_body_md_check CHECK ((octet_length(public_body_md) <= 204800))
postmortems postmortems_published_check CHECK (((status = 'published'::text) = (published_at IS NOT NULL)))
postmortems postmortems_status_check CHECK ((status = ANY (ARRAY['draft'::text, 'in_review'::text, 'approved'::text, 'published'::text])))
postmortems postmortems_template_version_check CHECK ((template_version >= 1))
postmortems postmortems_tenant_id_id_key UNIQUE (tenant_id, id)
postmortems postmortems_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES users(id)
probe_locations probe_locations_code_check CHECK ((code ~ '^[a-z0-9][a-z0-9-]{0,62}$'::text))
probe_locations probe_locations_code_key UNIQUE (code)
probe_locations probe_locations_kind_check CHECK ((kind = ANY (ARRAY['platform'::text, 'agent'::text])))
probe_locations probe_locations_name_check CHECK (((length(name) >= 1) AND (length(name) <= 200)))
probe_locations probe_locations_pkey PRIMARY KEY (id)
probe_locations probe_locations_provider_check CHECK (((length(provider) >= 1) AND (length(provider) <= 100)))
probe_locations probe_locations_region_check CHECK (((length(region) >= 1) AND (length(region) <= 100)))
probe_locations probe_locations_status_check CHECK ((status = ANY (ARRAY['active'::text, 'disabled'::text])))
project_members project_members_pkey PRIMARY KEY (tenant_id, project_id, user_id)
project_members project_members_role_check CHECK ((role = ANY (ARRAY['owner'::text, 'maintainer'::text, 'member'::text, 'viewer'::text])))
project_members project_members_tenant_id_project_id_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
project_members project_members_tenant_id_user_id_fkey FOREIGN KEY (tenant_id, user_id) REFERENCES memberships(tenant_id, user_id) ON DELETE CASCADE
projects projects_default_live CHECK (((NOT is_default) OR (deleted_at IS NULL)))
projects projects_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 60)))
projects projects_pkey PRIMARY KEY (id)
projects projects_slug_check CHECK ((slug ~ '^[a-z0-9][a-z0-9-]{0,62}$'::text))
projects projects_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
projects projects_tenant_id_id_key UNIQUE (tenant_id, id)
result_rollups_hourly result_rollups_hourly_check CHECK (((ok_count >= 0) AND (ok_count <= total)))
result_rollups_hourly result_rollups_hourly_hour_check CHECK ((hour = date_trunc('hour'::text, hour, 'UTC'::text)))
result_rollups_hourly result_rollups_hourly_latency_histogram_check CHECK ((cardinality(latency_histogram) = 11))
result_rollups_hourly result_rollups_hourly_latency_sum_ms_check CHECK ((latency_sum_ms >= 0))
result_rollups_hourly result_rollups_hourly_pkey PRIMARY KEY (monitor_id, location_id, hour)
result_rollups_hourly result_rollups_hourly_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
result_rollups_hourly result_rollups_hourly_total_check CHECK ((total > 0))
rollup_dirty_hours rollup_dirty_hours_hour_check CHECK ((hour = date_trunc('hour'::text, hour, 'UTC'::text)))
rollup_dirty_hours rollup_dirty_hours_pkey PRIMARY KEY (hour)
rollup_state rollup_state_pkey PRIMARY KEY (singleton)
rollup_state rollup_state_singleton_check CHECK (singleton)
rollup_state rollup_state_watermark_check CHECK ((watermark = date_trunc('hour'::text, watermark, 'UTC'::text)))
security_findings security_findings_assignee_fkey FOREIGN KEY (assignee_user_id) REFERENCES users(id)
security_findings security_findings_component_check CHECK (((char_length(component) >= 1) AND (char_length(component) <= 200)))
security_findings security_findings_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
security_findings security_findings_cvss_score_check CHECK (((cvss_score >= (0)::numeric) AND (cvss_score <= (10)::numeric)))
security_findings security_findings_cvss_vector_check CHECK ((cvss_vector ~ '^CVSS:[34]\.[0-9]/[A-Za-z:/]{1,200}$'::text))
security_findings security_findings_description_check CHECK ((char_length(description) <= 100000))
security_findings security_findings_incident_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id)
security_findings security_findings_number_check CHECK ((number >= 1))
security_findings security_findings_number_key UNIQUE (tenant_id, project_id, number)
security_findings security_findings_pkey PRIMARY KEY (id)
security_findings security_findings_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
security_findings security_findings_reported_by_check CHECK ((char_length(reported_by) <= 200))
security_findings security_findings_severity_check CHECK ((severity = ANY (ARRAY['critical'::text, 'high'::text, 'medium'::text, 'low'::text, 'info'::text])))
security_findings security_findings_status_check CHECK ((status = ANY (ARRAY['open'::text, 'triaged'::text, 'in_progress'::text, 'fixed'::text, 'accepted'::text, 'false_positive'::text])))
security_findings security_findings_tenant_id_id_key UNIQUE (tenant_id, id)
security_findings security_findings_title_check CHECK (((char_length(title) >= 1) AND (char_length(title) <= 200)))
sessions sessions_pkey PRIMARY KEY (id)
sessions sessions_tenant_id_user_id_fkey FOREIGN KEY (tenant_id, user_id) REFERENCES memberships(tenant_id, user_id) ON DELETE CASCADE
sessions sessions_token_hash_check CHECK ((length(token_hash) = 32))
sessions sessions_token_hash_key UNIQUE (token_hash)
sessions sessions_user_agent_check CHECK ((length(user_agent) <= 512))
specula_agents specula_agents_buffer_depth_check CHECK ((buffer_depth >= 0))
specula_agents specula_agents_capabilities_check CHECK ((cardinality(capabilities) <= 16))
specula_agents specula_agents_created_by_fkey FOREIGN KEY (created_by) REFERENCES users(id)
specula_agents specula_agents_hostname_check CHECK ((length(hostname) <= 253))
specula_agents specula_agents_id_key UNIQUE (id)
specula_agents specula_agents_instance_id_check CHECK ((length(instance_id) <= 64))
specula_agents specula_agents_location_id_fkey FOREIGN KEY (location_id) REFERENCES probe_locations(id)
specula_agents specula_agents_location_id_key UNIQUE (location_id)
specula_agents specula_agents_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 80)))
specula_agents specula_agents_pkey PRIMARY KEY (tenant_id, id)
specula_agents specula_agents_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
specula_agents specula_agents_token_hash_check CHECK ((length(token_hash) = 32))
specula_agents specula_agents_token_hash_key UNIQUE (token_hash)
specula_agents specula_agents_version_check CHECK ((length(version) <= 64))
specula_projects specula_projects_pkey PRIMARY KEY (specula_id, project_id)
specula_projects specula_projects_tenant_id_project_id_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
specula_projects specula_projects_tenant_id_specula_id_fkey FOREIGN KEY (tenant_id, specula_id) REFERENCES specula_agents(tenant_id, id)
specula_slot_losses specula_slot_losses_count_check CHECK ((count > 0))
specula_slot_losses specula_slot_losses_hour_check CHECK ((hour = date_trunc('hour'::text, hour, 'UTC'::text)))
specula_slot_losses specula_slot_losses_kind_check CHECK ((kind = ANY (ARRAY['missed'::text, 'dropped'::text])))
specula_slot_losses specula_slot_losses_pkey PRIMARY KEY (tenant_id, specula_id, hour, kind, reason)
specula_slot_losses specula_slot_losses_reason_check CHECK ((((kind = 'missed'::text) AND (reason = ANY (ARRAY['busy'::text, 'late'::text, 'scheduleExpired'::text]))) OR ((kind = 'dropped'::text) AND (reason = ANY (ARRAY['bufferSize'::text, 'bufferAge'::text, 'rejected'::text, 'superseded'::text, 'tooOld'::text, 'unreadable'::text])))))
specula_slot_losses specula_slot_losses_specula_fkey FOREIGN KEY (tenant_id, specula_id) REFERENCES specula_agents(tenant_id, id)
status_page_components status_page_components_group_name_check CHECK (((group_name IS NULL) OR ((char_length(group_name) >= 1) AND (char_length(group_name) <= 60))))
status_page_components status_page_components_page_id_monitor_id_key UNIQUE (page_id, monitor_id)
status_page_components status_page_components_page_id_position_key UNIQUE (page_id, "position")
status_page_components status_page_components_pkey PRIMARY KEY (id)
status_page_components status_page_components_position_check CHECK ((("position" >= 0) AND ("position" <= 999)))
status_page_components status_page_components_public_name_check CHECK (((char_length(public_name) >= 1) AND (char_length(public_name) <= 60)))
status_page_components status_page_components_tenant_id_id_key UNIQUE (tenant_id, id)
status_page_components status_page_components_tenant_id_monitor_id_fkey FOREIGN KEY (tenant_id, monitor_id) REFERENCES monitors(tenant_id, id)
status_page_components status_page_components_tenant_id_page_id_fkey FOREIGN KEY (tenant_id, page_id) REFERENCES status_pages(tenant_id, id) ON DELETE CASCADE
status_page_domains status_page_domains_check_failures_check CHECK ((check_failures >= 0))
status_page_domains status_page_domains_host_check CHECK (((host = lower(host)) AND ((char_length(host) >= 4) AND (char_length(host) <= 253)) AND (host ~ '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$'::text)))
status_page_domains status_page_domains_last_error_check CHECK (((last_error IS NULL) OR (last_error = ANY (ARRAY['txt-missing'::text, 'txt-mismatch'::text, 'cname-missing'::text, 'cname-wrong'::text, 'dns-error'::text]))))
status_page_domains status_page_domains_pkey PRIMARY KEY (id)
status_page_domains status_page_domains_released_not_primary CHECK (((released_at IS NULL) OR (NOT is_primary)))
status_page_domains status_page_domains_state_check CHECK ((state = ANY (ARRAY['pending'::text, 'verified'::text, 'active'::text, 'failed'::text])))
status_page_domains status_page_domains_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
status_page_domains status_page_domains_tenant_id_id_key UNIQUE (tenant_id, id)
status_page_domains status_page_domains_tenant_id_page_id_fkey FOREIGN KEY (tenant_id, page_id) REFERENCES status_pages(tenant_id, id) ON DELETE CASCADE
status_page_domains status_page_domains_token_check CHECK ((token ~ '^[0-9a-f]{32}$'::text))
status_page_released_slugs status_page_released_slugs_pkey PRIMARY KEY (tenant_id, slug)
status_page_released_slugs status_page_released_slugs_slug_check CHECK ((slug ~ '^[a-z0-9][a-z0-9-]{2,62}$'::text))
status_page_released_slugs status_page_released_slugs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
status_page_snapshots status_page_snapshots_etag_check CHECK ((etag ~ '^[0-9a-f]{32}$'::text))
status_page_snapshots status_page_snapshots_payload_check CHECK ((jsonb_typeof(payload) = 'object'::text))
status_page_snapshots status_page_snapshots_pkey PRIMARY KEY (page_id)
status_page_snapshots status_page_snapshots_tenant_id_page_id_fkey FOREIGN KEY (tenant_id, page_id) REFERENCES status_pages(tenant_id, id) ON DELETE CASCADE
status_pages status_pages_accent_color_check CHECK (((accent_color IS NULL) OR (accent_color ~ '^#[0-9a-f]{6}$'::text)))
status_pages status_pages_bar_source_check CHECK ((bar_source = ANY (ARRAY['checks'::text, 'incidents'::text])))
status_pages status_pages_deleted_unpublished CHECK (((deleted_at IS NULL) OR (NOT published)))
status_pages status_pages_description_check CHECK ((char_length(description) <= 500))
status_pages status_pages_logo_url_check CHECK (((logo_url IS NULL) OR ((char_length(logo_url) <= 500) AND (logo_url ~ '^https://[^\s/?#@]+'::text))))
status_pages status_pages_members_only_no_password CHECK (((NOT members_only) OR (password_hash IS NULL)))
status_pages status_pages_password_hash_check CHECK (((password_hash IS NULL) OR (password_hash ~~ '$argon2id$%'::text)))
status_pages status_pages_pkey PRIMARY KEY (id)
status_pages status_pages_project_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id)
status_pages status_pages_slug_check CHECK (((slug ~ '^[a-z0-9][a-z0-9-]{2,62}$'::text) AND (slug <> ALL (ARRAY['admin'::text, 'api'::text, 'app'::text, 'assets'::text, 'auth'::text, 'badge'::text, 'dashboard'::text, 'docs'::text, 'embed'::text, 'feed'::text, 'health'::text, 'healthz'::text, 'help'::text, 'login'::text, 'logout'::text, 'metrics'::text, 'proreta'::text, 'public'::text, 'readyz'::text, 'register'::text, 'robots'::text, 'root'::text, 'rss'::text, 'settings'::text, 'signup'::text, 'static'::text, 'status'::text, 'support'::text, 'system'::text, 'www'::text]))))
status_pages status_pages_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
status_pages status_pages_tenant_id_id_key UNIQUE (tenant_id, id)
status_pages status_pages_title_check CHECK (((char_length(title) >= 1) AND (char_length(title) <= 80)))
telegram_account_codes telegram_account_codes_code_hash_check CHECK ((octet_length(code_hash) = 32))
telegram_account_codes telegram_account_codes_code_hash_key UNIQUE (code_hash)
telegram_account_codes telegram_account_codes_pkey PRIMARY KEY (user_id)
telegram_account_codes telegram_account_codes_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
telegram_accounts telegram_accounts_name_check CHECK ((char_length(name) <= 130))
telegram_accounts telegram_accounts_pkey PRIMARY KEY (user_id)
telegram_accounts telegram_accounts_telegram_user_id_check CHECK ((telegram_user_id > 0))
telegram_accounts telegram_accounts_telegram_user_id_key UNIQUE (telegram_user_id)
telegram_accounts telegram_accounts_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
telegram_bot telegram_bot_bot_id_check CHECK ((bot_id > 0))
telegram_bot telegram_bot_check CHECK (((reader_id IS NULL) = (lease_until IS NULL)))
telegram_bot telegram_bot_id_check CHECK (id)
telegram_bot telegram_bot_last_error_check CHECK ((length(last_error) <= 40))
telegram_bot telegram_bot_pkey PRIMARY KEY (id)
telegram_bot telegram_bot_token_sealed_check CHECK (((octet_length(token_sealed) >= 1) AND (octet_length(token_sealed) <= 1024)))
telegram_bot telegram_bot_username_check CHECK ((username ~ '^[A-Za-z0-9_]{1,64}$'::text))
telegram_group_codes telegram_group_codes_code_hash_check CHECK ((octet_length(code_hash) = 32))
telegram_group_codes telegram_group_codes_pkey PRIMARY KEY (tenant_id, code_hash)
telegram_group_codes telegram_group_codes_tenant_id_channel_id_fkey FOREIGN KEY (tenant_id, channel_id) REFERENCES notification_channels(tenant_id, id) ON DELETE CASCADE
telegram_group_codes telegram_group_codes_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
telegram_group_codes telegram_group_codes_tenant_id_project_id_fkey FOREIGN KEY (tenant_id, project_id) REFERENCES projects(tenant_id, id) ON DELETE CASCADE
telegram_group_codes telegram_group_codes_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id)
telegram_messages telegram_messages_chat_id_check CHECK (((length(chat_id) >= 1) AND (length(chat_id) <= 40)))
telegram_messages telegram_messages_page_fkey FOREIGN KEY (tenant_id, page_id) REFERENCES pages(tenant_id, id) ON DELETE CASCADE
telegram_messages telegram_messages_pkey PRIMARY KEY (tenant_id, id)
telegram_messages telegram_messages_tenant_id_channel_id_fkey FOREIGN KEY (tenant_id, channel_id) REFERENCES notification_channels(tenant_id, id) ON DELETE CASCADE
telegram_messages telegram_messages_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES tenants(id)
telegram_messages telegram_messages_tenant_id_incident_id_fkey FOREIGN KEY (tenant_id, incident_id) REFERENCES incidents(tenant_id, id) ON DELETE CASCADE
tenants tenants_limits_is_object CHECK ((jsonb_typeof(limits) = 'object'::text))
tenants tenants_limits_valid CHECK ((NOT jsonb_path_exists(limits, '$.keyvalue()?(@."key" like_regex "^max_(monitors|heartbeats|channels|members|projects|status_pages|agents|status_page_domains)$" && !(((@."value".type() == "number" && @."value" >= 0) && @."value" <= 2147483647) && @."value".floor() == @."value"))'::jsonpath, '{}'::jsonb, true)))
tenants tenants_name_check CHECK (((length(name) >= 1) AND (length(name) <= 200)))
tenants tenants_pkey PRIMARY KEY (id)
tenants tenants_plan_key_fkey FOREIGN KEY (plan_key) REFERENCES plans(key)
tenants tenants_slug_check CHECK ((slug ~ '^[a-z0-9][a-z0-9-]{0,62}$'::text))
tenants tenants_slug_key UNIQUE (slug)
tenants tenants_status_check CHECK ((status = ANY (ARRAY['active'::text, 'suspended'::text])))
users users_deleted_pair CHECK (((status = 'deleted'::text) = (deleted_at IS NOT NULL)))
users users_display_name_check CHECK ((length(display_name) <= 200))
users users_email_check CHECK (((length((email)::text) >= 3) AND (length((email)::text) <= 320)))
users users_email_key UNIQUE (email)
users users_pkey PRIMARY KEY (id)
users users_status_check CHECK ((status = ANY (ARRAY['active'::text, 'disabled'::text, 'deleted'::text])))
users users_system_admin_is_platform_admin CHECK ((is_platform_admin OR (NOT is_system_admin)))

-- indexes
CREATE UNIQUE INDEX api_tokens_pkey ON public.api_tokens USING btree (tenant_id, id)
CREATE INDEX api_tokens_tenant_user_idx ON public.api_tokens USING btree (tenant_id, user_id)
CREATE UNIQUE INDEX api_tokens_token_hash_key ON public.api_tokens USING btree (token_hash)
CREATE INDEX audit_log_created_idx ON public.audit_log USING btree (created_at)
CREATE UNIQUE INDEX audit_log_pkey ON public.audit_log USING btree (id)
CREATE INDEX audit_log_tenant_created_idx ON public.audit_log USING btree (tenant_id, created_at DESC)
CREATE UNIQUE INDEX auth_identities_pkey ON public.auth_identities USING btree (provider, subject)
CREATE INDEX auth_identities_user_id_idx ON public.auth_identities USING btree (user_id)
CREATE UNIQUE INDEX auth_identities_user_provider_key ON public.auth_identities USING btree (user_id, provider)
CREATE INDEX check_results_checked_at_brin ON ONLY public.check_results USING brin (checked_at)
CREATE UNIQUE INDEX check_results_pkey ON ONLY public.check_results USING btree (monitor_id, checked_at, location_id)
CREATE UNIQUE INDEX email_settings_pkey ON public.email_settings USING btree (id)
CREATE INDEX email_verifications_expires_idx ON public.email_verifications USING btree (expires_at)
CREATE UNIQUE INDEX email_verifications_pkey ON public.email_verifications USING btree (token_hash)
CREATE INDEX email_verifications_user_idx ON public.email_verifications USING btree (user_id, created_at DESC)
CREATE UNIQUE INDEX goose_db_version_pkey ON public.goose_db_version USING btree (id)
CREATE UNIQUE INDEX heartbeat_tokens_pkey ON public.heartbeat_tokens USING btree (monitor_id)
CREATE UNIQUE INDEX heartbeat_tokens_tenant_id_monitor_id_key ON public.heartbeat_tokens USING btree (tenant_id, monitor_id)
CREATE UNIQUE INDEX heartbeat_tokens_token_hash_key ON public.heartbeat_tokens USING btree (token_hash)
CREATE UNIQUE INDEX incident_access_pkey ON public.incident_access USING btree (tenant_id, incident_id, user_id)
CREATE INDEX incident_access_user_idx ON public.incident_access USING btree (tenant_id, user_id)
CREATE INDEX incident_approvals_incident_idx ON public.incident_approvals USING btree (tenant_id, incident_id, requested_at)
CREATE UNIQUE INDEX incident_approvals_pending_idx ON public.incident_approvals USING btree (tenant_id, incident_id, kind) WHERE (status = 'pending'::text)
CREATE UNIQUE INDEX incident_approvals_pkey ON public.incident_approvals USING btree (id)
CREATE UNIQUE INDEX incident_approvals_tenant_id_id_key ON public.incident_approvals USING btree (tenant_id, id)
CREATE UNIQUE INDEX incident_counters_pkey ON public.incident_counters USING btree (tenant_id, project_id, kind)
CREATE INDEX incident_deadlines_incident_idx ON public.incident_deadlines USING btree (tenant_id, incident_id, due_at)
CREATE UNIQUE INDEX incident_deadlines_pkey ON public.incident_deadlines USING btree (id)
CREATE UNIQUE INDEX incident_deadlines_tenant_id_id_key ON public.incident_deadlines USING btree (tenant_id, id)
CREATE INDEX incident_events_actor_idx ON public.incident_events USING btree (tenant_id, actor_user_id) WHERE (actor_user_id IS NOT NULL)
CREATE INDEX incident_events_incident_idx ON public.incident_events USING btree (tenant_id, incident_id, at, id)
CREATE UNIQUE INDEX incident_events_pkey ON public.incident_events USING btree (id)
CREATE UNIQUE INDEX incident_events_tenant_id_id_key ON public.incident_events USING btree (tenant_id, id)
CREATE INDEX incident_followups_finding_idx ON public.incident_followups USING btree (tenant_id, finding_id, created_at, id) WHERE (finding_id IS NOT NULL)
CREATE INDEX incident_followups_incident_idx ON public.incident_followups USING btree (tenant_id, incident_id, created_at, id)
CREATE UNIQUE INDEX incident_followups_pkey ON public.incident_followups USING btree (id)
CREATE UNIQUE INDEX incident_followups_tenant_id_id_key ON public.incident_followups USING btree (tenant_id, id)
CREATE INDEX incident_monitors_monitor_idx ON public.incident_monitors USING btree (tenant_id, monitor_id)
CREATE UNIQUE INDEX incident_monitors_pkey ON public.incident_monitors USING btree (incident_id, monitor_id)
CREATE UNIQUE INDEX incident_org_counters_pkey ON public.incident_org_counters USING btree (tenant_id, kind)
CREATE UNIQUE INDEX incident_projects_pkey ON public.incident_projects USING btree (incident_id, project_id)
CREATE INDEX incident_projects_project_idx ON public.incident_projects USING btree (tenant_id, project_id)
CREATE UNIQUE INDEX incident_settings_pkey ON public.incident_settings USING btree (tenant_id)
CREATE INDEX incident_status_page_exclusions_page_idx ON public.incident_status_page_exclusions USING btree (tenant_id, status_page_id)
CREATE UNIQUE INDEX incident_status_page_exclusions_pkey ON public.incident_status_page_exclusions USING btree (tenant_id, incident_id, status_page_id)
CREATE INDEX incident_status_pages_page_idx ON public.incident_status_pages USING btree (tenant_id, status_page_id)
CREATE UNIQUE INDEX incident_status_pages_pkey ON public.incident_status_pages USING btree (tenant_id, incident_id, status_page_id)
CREATE UNIQUE INDEX incident_tags_pkey ON public.incident_tags USING btree (tenant_id, incident_id, tag)
CREATE INDEX incident_tags_tag_idx ON public.incident_tags USING btree (tenant_id, tag)
CREATE INDEX incidents_merged_into_idx ON public.incidents USING btree (tenant_id, merged_into_id) WHERE (merged_into_id IS NOT NULL)
CREATE INDEX incidents_monitor_started_idx ON public.incidents USING btree (tenant_id, monitor_id, started_at DESC)
CREATE UNIQUE INDEX incidents_one_open_per_monitor_idx ON public.incidents USING btree (monitor_id) WHERE ((resolved_at IS NULL) AND (monitor_id IS NOT NULL))
CREATE UNIQUE INDEX incidents_one_open_per_specula_idx ON public.incidents USING btree (specula_id) WHERE ((resolved_at IS NULL) AND (specula_id IS NOT NULL))
CREATE UNIQUE INDEX incidents_org_number_idx ON public.incidents USING btree (tenant_id, number_kind, number) WHERE ((project_id IS NULL) AND (source = ANY (ARRAY['manual'::text, 'security'::text])))
CREATE UNIQUE INDEX incidents_pkey ON public.incidents USING btree (id)
CREATE UNIQUE INDEX incidents_project_number_idx ON public.incidents USING btree (tenant_id, project_id, number_kind, number) WHERE (number IS NOT NULL)
CREATE INDEX incidents_project_started_idx ON public.incidents USING btree (tenant_id, project_id, started_at DESC) WHERE (project_id IS NOT NULL)
CREATE UNIQUE INDEX incidents_tenant_id_id_key ON public.incidents USING btree (tenant_id, id)
CREATE INDEX incidents_tenant_started_idx ON public.incidents USING btree (tenant_id, started_at DESC)
CREATE UNIQUE INDEX invitations_pkey ON public.invitations USING btree (id)
CREATE INDEX invitations_project_idx ON public.invitations USING btree (tenant_id, project_id, created_at DESC) WHERE (project_id IS NOT NULL)
CREATE INDEX invitations_tenant_created_idx ON public.invitations USING btree (tenant_id, created_at DESC)
CREATE UNIQUE INDEX invitations_tenant_id_id_key ON public.invitations USING btree (tenant_id, id)
CREATE UNIQUE INDEX invitations_token_hash_key ON public.invitations USING btree (token_hash)
CREATE INDEX mail_outbox_finished_idx ON public.mail_outbox USING btree (finished_at) WHERE (finished_at IS NOT NULL)
CREATE INDEX mail_outbox_lease_idx ON public.mail_outbox USING btree (lease_until) WHERE (status = 'in_progress'::text)
CREATE UNIQUE INDEX mail_outbox_pkey ON public.mail_outbox USING btree (id)
CREATE INDEX mail_outbox_ready_idx ON public.mail_outbox USING btree (next_attempt_at) WHERE (status = 'pending'::text)
CREATE UNIQUE INDEX memberships_pkey ON public.memberships USING btree (tenant_id, user_id)
CREATE INDEX memberships_user_id_idx ON public.memberships USING btree (user_id)
CREATE INDEX monitor_channels_channel_idx ON public.monitor_channels USING btree (tenant_id, channel_id)
CREATE UNIQUE INDEX monitor_channels_pkey ON public.monitor_channels USING btree (monitor_id, channel_id)
CREATE INDEX monitor_location_state_due_idx ON public.monitor_location_state USING btree (next_run_at)
CREATE INDEX monitor_location_state_lease_idx ON public.monitor_location_state USING btree (lease_until) WHERE (lease_token IS NOT NULL)
CREATE UNIQUE INDEX monitor_location_state_pkey ON public.monitor_location_state USING btree (monitor_id, location_id)
CREATE INDEX monitor_locations_location_idx ON public.monitor_locations USING btree (location_id)
CREATE UNIQUE INDEX monitor_locations_pkey ON public.monitor_locations USING btree (monitor_id, location_id)
CREATE UNIQUE INDEX monitor_locations_tenant_id_monitor_id_location_id_key ON public.monitor_locations USING btree (tenant_id, monitor_id, location_id)
CREATE INDEX monitor_schedule_epochs_location_idx ON public.monitor_schedule_epochs USING btree (location_id) WHERE (active_until IS NULL)
CREATE UNIQUE INDEX monitor_schedule_epochs_open_idx ON public.monitor_schedule_epochs USING btree (monitor_id, location_id) WHERE (active_until IS NULL)
CREATE UNIQUE INDEX monitor_schedule_epochs_pkey ON public.monitor_schedule_epochs USING btree (monitor_id, location_id, epoch)
CREATE UNIQUE INDEX monitor_state_pkey ON public.monitor_state USING btree (monitor_id)
CREATE UNIQUE INDEX monitors_pkey ON public.monitors USING btree (id)
CREATE INDEX monitors_project_idx ON public.monitors USING btree (tenant_id, project_id) WHERE (deleted_at IS NULL)
CREATE UNIQUE INDEX monitors_tenant_id_id_key ON public.monitors USING btree (tenant_id, id)
CREATE INDEX monitors_tenant_live_idx ON public.monitors USING btree (tenant_id, created_at) WHERE (deleted_at IS NULL)
CREATE UNIQUE INDEX notification_channels_pkey ON public.notification_channels USING btree (id)
CREATE INDEX notification_channels_project_idx ON public.notification_channels USING btree (tenant_id, project_id) WHERE (deleted_at IS NULL)
CREATE UNIQUE INDEX notification_channels_tenant_id_id_key ON public.notification_channels USING btree (tenant_id, id)
CREATE INDEX notification_deliveries_channel_open_idx ON public.notification_deliveries USING btree (channel_id) WHERE (status = 'in_progress'::text)
CREATE INDEX notification_deliveries_finished_idx ON public.notification_deliveries USING btree (created_at) WHERE (status = ANY (ARRAY['sent'::text, 'failed'::text]))
CREATE INDEX notification_deliveries_incident_channel_idx ON public.notification_deliveries USING btree (incident_id, channel_id, created_at) WHERE (incident_id IS NOT NULL)
CREATE INDEX notification_deliveries_lease_idx ON public.notification_deliveries USING btree (lease_until) WHERE (status = 'in_progress'::text)
CREATE INDEX notification_deliveries_monitor_open_idx ON public.notification_deliveries USING btree (monitor_id, created_at, id) WHERE (status = ANY (ARRAY['pending'::text, 'in_progress'::text]))
CREATE UNIQUE INDEX notification_deliveries_pkey ON public.notification_deliveries USING btree (id)
CREATE INDEX notification_deliveries_rate_limited_idx ON public.notification_deliveries USING btree (channel_id, next_attempt_at) WHERE (last_error = 'rate_limited'::text)
CREATE INDEX notification_deliveries_ready_idx ON public.notification_deliveries USING btree (next_attempt_at) WHERE (status = 'pending'::text)
CREATE INDEX notification_deliveries_sent_idx ON public.notification_deliveries USING btree (sent_at) WHERE (sent_at IS NOT NULL)
CREATE INDEX notification_deliveries_specula_open_idx ON public.notification_deliveries USING btree (specula_id, created_at, id) WHERE ((specula_id IS NOT NULL) AND (status = ANY (ARRAY['pending'::text, 'in_progress'::text])))
CREATE INDEX notification_deliveries_tenant_created_idx ON public.notification_deliveries USING btree (tenant_id, created_at DESC)
CREATE UNIQUE INDEX on_call_overrides_pkey ON public.on_call_overrides USING btree (tenant_id, id)
CREATE INDEX on_call_overrides_schedule_idx ON public.on_call_overrides USING btree (tenant_id, schedule_id, ends_at)
CREATE UNIQUE INDEX on_call_projects_pkey ON public.on_call_projects USING btree (tenant_id, project_id)
CREATE INDEX on_call_projects_schedule_idx ON public.on_call_projects USING btree (tenant_id, schedule_id)
CREATE UNIQUE INDEX on_call_rotations_pkey ON public.on_call_rotations USING btree (tenant_id, schedule_id, starts_at)
CREATE UNIQUE INDEX on_call_schedules_main_idx ON public.on_call_schedules USING btree (tenant_id) WHERE main
CREATE UNIQUE INDEX on_call_schedules_name_idx ON public.on_call_schedules USING btree (tenant_id, lower(name))
CREATE UNIQUE INDEX on_call_schedules_pkey ON public.on_call_schedules USING btree (tenant_id, id)
CREATE UNIQUE INDEX org_auth_domains_domain_key ON public.org_auth_domains USING btree (domain)
CREATE UNIQUE INDEX org_auth_domains_pkey ON public.org_auth_domains USING btree (id)
CREATE UNIQUE INDEX org_auth_domains_tenant_id_id_key ON public.org_auth_domains USING btree (tenant_id, id)
CREATE INDEX org_auth_domains_tenant_idx ON public.org_auth_domains USING btree (tenant_id, domain)
CREATE INDEX page_incidents_incident_idx ON public.page_incidents USING btree (tenant_id, incident_id)
CREATE UNIQUE INDEX page_incidents_pkey ON public.page_incidents USING btree (tenant_id, page_id, incident_id)
CREATE INDEX page_plans_due_idx ON public.page_plans USING btree (due_at)
CREATE UNIQUE INDEX page_plans_pkey ON public.page_plans USING btree (tenant_id, incident_id)
CREATE INDEX page_plans_schedule_idx ON public.page_plans USING btree (tenant_id, schedule_id)
CREATE INDEX pages_incident_idx ON public.pages USING btree (tenant_id, incident_id)
CREATE UNIQUE INDEX pages_key ON public.pages USING btree (tenant_id, key)
CREATE UNIQUE INDEX pages_pkey ON public.pages USING btree (tenant_id, id)
CREATE UNIQUE INDEX pages_running ON public.pages USING btree (tenant_id, incident_id) WHERE ((origin = 'manual'::text) AND (state = ANY (ARRAY['waiting'::text, 'active'::text])))
CREATE UNIQUE INDEX pages_running_schedule ON public.pages USING btree (tenant_id, schedule_id) WHERE ((origin = 'automatic'::text) AND (state = ANY (ARRAY['waiting'::text, 'active'::text])))
CREATE INDEX pages_work_idx ON public.pages USING btree (created_at) WHERE ((state = ANY (ARRAY['waiting'::text, 'active'::text])) OR (reported_state <> state))
CREATE INDEX password_resets_expires_idx ON public.password_resets USING btree (expires_at)
CREATE UNIQUE INDEX password_resets_pkey ON public.password_resets USING btree (token_hash)
CREATE INDEX password_resets_user_idx ON public.password_resets USING btree (user_id, created_at DESC)
CREATE UNIQUE INDEX plans_pkey ON public.plans USING btree (key)
CREATE UNIQUE INDEX platform_settings_pkey ON public.platform_settings USING btree (id)
CREATE UNIQUE INDEX postmortems_incident_key ON public.postmortems USING btree (tenant_id, incident_id)
CREATE UNIQUE INDEX postmortems_pkey ON public.postmortems USING btree (id)
CREATE UNIQUE INDEX postmortems_tenant_id_id_key ON public.postmortems USING btree (tenant_id, id)
CREATE UNIQUE INDEX probe_locations_code_key ON public.probe_locations USING btree (code)
CREATE UNIQUE INDEX probe_locations_pkey ON public.probe_locations USING btree (id)
CREATE UNIQUE INDEX project_members_pkey ON public.project_members USING btree (tenant_id, project_id, user_id)
CREATE INDEX project_members_user_idx ON public.project_members USING btree (tenant_id, user_id)
CREATE UNIQUE INDEX projects_one_default_idx ON public.projects USING btree (tenant_id) WHERE is_default
CREATE UNIQUE INDEX projects_pkey ON public.projects USING btree (id)
CREATE UNIQUE INDEX projects_slug_idx ON public.projects USING btree (tenant_id, slug) WHERE (deleted_at IS NULL)
CREATE UNIQUE INDEX projects_tenant_id_id_key ON public.projects USING btree (tenant_id, id)
CREATE INDEX result_rollups_hourly_hour_idx ON public.result_rollups_hourly USING btree (hour)
CREATE UNIQUE INDEX result_rollups_hourly_pkey ON public.result_rollups_hourly USING btree (monitor_id, location_id, hour)
CREATE UNIQUE INDEX rollup_dirty_hours_pkey ON public.rollup_dirty_hours USING btree (hour)
CREATE UNIQUE INDEX rollup_state_pkey ON public.rollup_state USING btree (singleton)
CREATE UNIQUE INDEX security_findings_number_key ON public.security_findings USING btree (tenant_id, project_id, number)
CREATE UNIQUE INDEX security_findings_org_number_idx ON public.security_findings USING btree (tenant_id, number) WHERE (project_id IS NULL)
CREATE UNIQUE INDEX security_findings_pkey ON public.security_findings USING btree (id)
CREATE INDEX security_findings_project_idx ON public.security_findings USING btree (tenant_id, project_id, created_at DESC, id)
CREATE UNIQUE INDEX security_findings_tenant_id_id_key ON public.security_findings USING btree (tenant_id, id)
CREATE INDEX sessions_expires_at_idx ON public.sessions USING btree (expires_at)
CREATE UNIQUE INDEX sessions_pkey ON public.sessions USING btree (id)
CREATE INDEX sessions_tenant_user_idx ON public.sessions USING btree (tenant_id, user_id)
CREATE UNIQUE INDEX sessions_token_hash_key ON public.sessions USING btree (token_hash)
CREATE UNIQUE INDEX specula_agents_id_key ON public.specula_agents USING btree (id)
CREATE UNIQUE INDEX specula_agents_location_id_key ON public.specula_agents USING btree (location_id)
CREATE UNIQUE INDEX specula_agents_name_idx ON public.specula_agents USING btree (tenant_id, lower(name)) WHERE (revoked_at IS NULL)
CREATE UNIQUE INDEX specula_agents_pkey ON public.specula_agents USING btree (tenant_id, id)
CREATE UNIQUE INDEX specula_agents_token_hash_key ON public.specula_agents USING btree (token_hash)
CREATE UNIQUE INDEX specula_projects_pkey ON public.specula_projects USING btree (specula_id, project_id)
CREATE INDEX specula_slot_losses_hour_idx ON public.specula_slot_losses USING btree (hour)
CREATE UNIQUE INDEX specula_slot_losses_pkey ON public.specula_slot_losses USING btree (tenant_id, specula_id, hour, kind, reason)
CREATE INDEX status_page_components_monitor_idx ON public.status_page_components USING btree (tenant_id, monitor_id)
CREATE UNIQUE INDEX status_page_components_page_id_monitor_id_key ON public.status_page_components USING btree (page_id, monitor_id)
CREATE UNIQUE INDEX status_page_components_page_id_position_key ON public.status_page_components USING btree (page_id, "position")
CREATE UNIQUE INDEX status_page_components_pkey ON public.status_page_components USING btree (id)
CREATE UNIQUE INDEX status_page_components_tenant_id_id_key ON public.status_page_components USING btree (tenant_id, id)
CREATE INDEX status_page_domains_due_idx ON public.status_page_domains USING btree (last_checked_at NULLS FIRST) WHERE (released_at IS NULL)
CREATE UNIQUE INDEX status_page_domains_host_idx ON public.status_page_domains USING btree (host) WHERE ((state = ANY (ARRAY['verified'::text, 'active'::text])) AND (released_at IS NULL))
CREATE UNIQUE INDEX status_page_domains_pkey ON public.status_page_domains USING btree (id)
CREATE UNIQUE INDEX status_page_domains_primary_idx ON public.status_page_domains USING btree (page_id) WHERE (is_primary AND (released_at IS NULL))
CREATE UNIQUE INDEX status_page_domains_tenant_host_idx ON public.status_page_domains USING btree (tenant_id, host) WHERE (released_at IS NULL)
CREATE UNIQUE INDEX status_page_domains_tenant_id_id_key ON public.status_page_domains USING btree (tenant_id, id)
CREATE INDEX status_page_domains_tenant_idx ON public.status_page_domains USING btree (tenant_id, page_id) WHERE (released_at IS NULL)
CREATE UNIQUE INDEX status_page_released_slugs_pkey ON public.status_page_released_slugs USING btree (tenant_id, slug)
CREATE INDEX status_page_released_slugs_slug_idx ON public.status_page_released_slugs USING btree (slug, released_at)
CREATE UNIQUE INDEX status_page_snapshots_pkey ON public.status_page_snapshots USING btree (page_id)
CREATE UNIQUE INDEX status_pages_pkey ON public.status_pages USING btree (id)
CREATE INDEX status_pages_project_idx ON public.status_pages USING btree (tenant_id, project_id) WHERE ((deleted_at IS NULL) AND (project_id IS NOT NULL))
CREATE UNIQUE INDEX status_pages_slug_idx ON public.status_pages USING btree (slug) WHERE (deleted_at IS NULL)
CREATE UNIQUE INDEX status_pages_tenant_id_id_key ON public.status_pages USING btree (tenant_id, id)
CREATE INDEX status_pages_tenant_idx ON public.status_pages USING btree (tenant_id) WHERE (deleted_at IS NULL)
CREATE UNIQUE INDEX telegram_account_codes_code_hash_key ON public.telegram_account_codes USING btree (code_hash)
CREATE UNIQUE INDEX telegram_account_codes_pkey ON public.telegram_account_codes USING btree (user_id)
CREATE UNIQUE INDEX telegram_accounts_pkey ON public.telegram_accounts USING btree (user_id)
CREATE UNIQUE INDEX telegram_accounts_telegram_user_id_key ON public.telegram_accounts USING btree (telegram_user_id)
CREATE UNIQUE INDEX telegram_bot_pkey ON public.telegram_bot USING btree (id)
CREATE INDEX telegram_group_codes_expires_idx ON public.telegram_group_codes USING btree (tenant_id, expires_at)
CREATE UNIQUE INDEX telegram_group_codes_pkey ON public.telegram_group_codes USING btree (tenant_id, code_hash)
CREATE INDEX telegram_messages_button_idx ON public.telegram_messages USING btree (created_at) WHERE has_button
CREATE INDEX telegram_messages_incident_idx ON public.telegram_messages USING btree (tenant_id, incident_id, channel_id)
CREATE UNIQUE INDEX telegram_messages_pkey ON public.telegram_messages USING btree (tenant_id, id)
CREATE UNIQUE INDEX tenants_pkey ON public.tenants USING btree (id)
CREATE UNIQUE INDEX tenants_slug_key ON public.tenants USING btree (slug)
CREATE UNIQUE INDEX users_email_key ON public.users USING btree (email)
CREATE UNIQUE INDEX users_pkey ON public.users USING btree (id)

-- policies
api_tokens owner_api_token_lookup cmd=r permissive=true to=proreta_owner using true
api_tokens tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
audit_log owner_audit_read cmd=r permissive=true to=proreta_owner using true
audit_log tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
check_results owner_rollup_read cmd=r permissive=true to=proreta_owner using true
check_results tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
heartbeat_tokens owner_heartbeat_ping cmd=w permissive=true to=proreta_owner using true check true
heartbeat_tokens owner_heartbeat_read cmd=r permissive=true to=proreta_owner using true
heartbeat_tokens tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_access tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_approvals tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_counters tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_deadlines tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_events tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_followups tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_monitors owner_specula_offline_incident_monitors cmd=a permissive=true to=proreta_owner check true
incident_monitors tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_org_counters tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_projects tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_settings tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_status_page_exclusions tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_status_pages tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incident_tags tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
incidents owner_reminder_read cmd=r permissive=true to=proreta_owner using true
incidents owner_specula_offline_incident_insert cmd=a permissive=true to=proreta_owner check true
incidents owner_specula_offline_incident_resolve cmd=w permissive=true to=proreta_owner using true check true
incidents tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
invitations owner_invitation_lookup cmd=r permissive=true to=proreta_owner using true
invitations tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
memberships owner_membership_lookup cmd=r permissive=true to=proreta_owner using true
memberships tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
monitor_channels owner_reminder_read cmd=r permissive=true to=proreta_owner using true
monitor_channels tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
monitor_location_state owner_claim_lease cmd=w permissive=true to=proreta_owner using true check true
monitor_location_state owner_claim_read cmd=r permissive=true to=proreta_owner using true
monitor_location_state tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
monitor_locations owner_specula_offline_locations cmd=r permissive=true to=proreta_owner using true
monitor_locations tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
monitor_schedule_epochs owner_schedule_epochs cmd=* permissive=true to=proreta_owner using true check true
monitor_schedule_epochs tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
monitor_state owner_specula_unreachable_read cmd=r permissive=true to=proreta_owner using true
monitor_state owner_specula_unreachable_write cmd=w permissive=true to=proreta_owner using true check true
monitor_state tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
monitors owner_claim_read cmd=r permissive=true to=proreta_owner using true
monitors tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
notification_channels owner_reminder_read cmd=r permissive=true to=proreta_owner using true
notification_channels owner_telegram_bot_update cmd=w permissive=true to=proreta_owner using (type = 'telegram_bot'::text) check (type = 'telegram_bot'::text)
notification_channels tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
notification_deliveries owner_delivery_purge cmd=d permissive=true to=proreta_owner using true
notification_deliveries owner_delivery_read cmd=r permissive=true to=proreta_owner using true
notification_deliveries owner_delivery_update cmd=w permissive=true to=proreta_owner using true check true
notification_deliveries owner_reminder_insert cmd=a permissive=true to=proreta_owner check true
notification_deliveries tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
on_call_overrides tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
on_call_projects tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
on_call_rotations tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
on_call_schedules tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
org_auth_domains owner_domain_lookup cmd=r permissive=true to=proreta_owner using true
org_auth_domains tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
page_incidents owner_pages_read cmd=r permissive=true to=proreta_owner using true
page_incidents tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
page_plans owner_due_plans_read cmd=r permissive=true to=proreta_owner using true
page_plans tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
pages owner_pages_claim cmd=w permissive=true to=proreta_owner using true check true
pages owner_pages_read cmd=r permissive=true to=proreta_owner using true
pages tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
postmortems tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
project_members owner_project_member_lookup cmd=r permissive=true to=proreta_owner using true
project_members tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
projects owner_invitation_project_lookup cmd=r permissive=true to=proreta_owner using true
projects tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
result_rollups_hourly owner_rollup_write cmd=* permissive=true to=proreta_owner using true check true
result_rollups_hourly tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
security_findings tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
sessions owner_session_lookup cmd=r permissive=true to=proreta_owner using true
sessions owner_session_purge cmd=d permissive=true to=proreta_owner using (expires_at < now())
sessions tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
specula_agents owner_specula cmd=* permissive=true to=proreta_owner using true check true
specula_agents tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
specula_projects owner_specula_read cmd=r permissive=true to=proreta_owner using true
specula_projects tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
specula_slot_losses owner_slot_losses cmd=* permissive=true to=proreta_owner using true check true
specula_slot_losses tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
status_page_components tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
status_page_domains owner_domain_read cmd=r permissive=true to=proreta_owner using true
status_page_domains owner_domain_update cmd=w permissive=true to=proreta_owner using true check true
status_page_domains tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
status_page_released_slugs owner_slug_hold_read cmd=r permissive=true to=proreta_owner using true
status_page_released_slugs tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
status_page_snapshots owner_statuspage_read cmd=r permissive=true to=proreta_owner using true
status_page_snapshots tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
status_pages owner_statuspage_read cmd=r permissive=true to=proreta_owner using true
status_pages tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
telegram_group_codes owner_codes_revoke cmd=r permissive=true to=proreta_owner using true
telegram_group_codes tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)
telegram_messages owner_stale_buttons cmd=* permissive=true to=proreta_owner using true check true
telegram_messages tenant_isolation cmd=* permissive=true to=public using (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid) check (tenant_id = (NULLIF(current_setting('app.tenant_id'::text, true), ''::text))::uuid)

-- triggers
CREATE TRIGGER email_settings_drop_requirement BEFORE UPDATE ON public.email_settings FOR EACH ROW WHEN ((new.require_verified_email AND (NOT new.send_email_verification))) EXECUTE FUNCTION email_settings_drop_requirement()
CREATE TRIGGER incident_events_append_only BEFORE DELETE OR UPDATE ON public.incident_events FOR EACH ROW EXECUTE FUNCTION incident_events_append_only()
CREATE TRIGGER incident_events_no_truncate BEFORE TRUNCATE ON public.incident_events FOR EACH STATEMENT EXECUTE FUNCTION incident_events_append_only()
CREATE TRIGGER incidents_keep_pages BEFORE DELETE ON public.incidents FOR EACH ROW EXECUTE FUNCTION pages_keep_without_incident()
CREATE TRIGGER incidents_sync BEFORE INSERT OR UPDATE ON public.incidents FOR EACH ROW EXECUTE FUNCTION incidents_sync()
CREATE TRIGGER monitor_location_state_epoch_sync AFTER INSERT OR DELETE ON public.monitor_location_state FOR EACH ROW EXECUTE FUNCTION monitor_location_state_epoch_sync()
CREATE TRIGGER monitors_epoch_sync AFTER UPDATE OF paused, deleted_at, config, type, interval_seconds, timeout_seconds ON public.monitors FOR EACH ROW WHEN (((old.paused IS DISTINCT FROM new.paused) OR (old.deleted_at IS DISTINCT FROM new.deleted_at) OR (old.config IS DISTINCT FROM new.config) OR (old.type IS DISTINCT FROM new.type) OR (old.interval_seconds IS DISTINCT FROM new.interval_seconds) OR (old.timeout_seconds IS DISTINCT FROM new.timeout_seconds))) EXECUTE FUNCTION monitors_epoch_sync()
CREATE TRIGGER status_pages_release_domains AFTER UPDATE OF deleted_at ON public.status_pages FOR EACH ROW WHEN (((old.deleted_at IS NULL) AND (new.deleted_at IS NOT NULL))) EXECUTE FUNCTION status_pages_release_domains()
CREATE TRIGGER tenants_create_default_project AFTER INSERT ON public.tenants FOR EACH ROW EXECUTE FUNCTION tenants_create_default_project()
CREATE TRIGGER users_erase_incident_actor AFTER UPDATE OF status ON public.users FOR EACH ROW WHEN (((new.status = 'deleted'::text) AND (old.status IS DISTINCT FROM 'deleted'::text))) EXECUTE FUNCTION incident_events_erase_user()
CREATE TRIGGER users_telegram_forget_deleted AFTER UPDATE OF status ON public.users FOR EACH ROW WHEN ((new.status = 'deleted'::text)) EXECUTE FUNCTION telegram_forget_deleted_user()

-- function privileges
admin_audit(uuid,uuid,uuid,text,text,text,jsonb,inet) owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
admin_audit_log_list(uuid,uuid,text,text,text,uuid,timestamp with time zone,timestamp with time zone,timestamp with time zone,uuid,integer) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_create_tenant(uuid,uuid,text,text,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_delete_tenant(uuid,uuid,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_delete_user(uuid,uuid,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_email_settings_clear(uuid,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_email_settings_get(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_email_settings_set_features(uuid,boolean,boolean,boolean,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_email_settings_set_switches(uuid,boolean,boolean,boolean,boolean,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_email_settings_update(uuid,text,integer,text,text,text,bytea,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_email_test_request(uuid,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_get_tenant(uuid,uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_get_user(uuid,uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_list_all_users(uuid,text,text,integer,integer) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_list_tenants(uuid,text,boolean,integer,integer) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_list_user_memberships(uuid,uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_list_users(uuid,uuid,text,integer,integer) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_plan_create(uuid,text,text,jsonb,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_plan_delete(uuid,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_plan_peak_usage(uuid,text) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_plan_update(uuid,text,text,jsonb,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_plans_list(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_registration_get(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_registration_set(uuid,boolean,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_require_platform_admin(uuid) owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
admin_reset_user_password(uuid,uuid,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_retention_get(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_retention_set(uuid,integer,integer,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_revoke_user_sessions(uuid,uuid,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_set_platform_admin(uuid,uuid,boolean,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_set_tenant_plan(uuid,uuid,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_set_tenant_status(uuid,uuid,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_set_user_status(uuid,uuid,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_stats(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_status_page_domain_set_disabled(uuid,uuid,boolean,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_status_page_domains_list(uuid,uuid,text,text[],integer,integer) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_telegram_bot_clear(uuid,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_telegram_bot_get(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_telegram_bot_set(uuid,bytea,bigint,text,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
admin_user_audit_tenant(uuid) owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
auth_account_deletion(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_count_other_memberships(uuid,uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_create_tenant(uuid,text,text) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_delete_account(uuid,uuid,uuid[],inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_delete_session(uuid,uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_domain_lookup(text) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_erase_user(uuid) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner
auth_invitation_lookup(bytea) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_login_tenant(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_lookup_api_token(bytea) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_lookup_session(bytea) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_revoke_user_invitations(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_revoke_user_sessions(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_sync_platform_admin(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
auth_user_organizations(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
claim_bot_deliveries(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
claim_deliveries(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
claim_due_monitors(integer,text) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
claim_mail(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
claim_pages(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
compute_rollups(timestamp with time zone,timestamp with time zone) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
compute_rollups_catch_up(integer,integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
detach_expired_partition(text) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
drop_detached_partition(text) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
due_page_plans(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
email_settings_drop_requirement() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
email_settings_features() owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
email_settings_for_jobs() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
email_settings_record_test(uuid,boolean,text,integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
email_settings_require_verified() owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
email_settings_test_state(email_settings) owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
enqueue_incident_reminders(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
ensure_partitions() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
fail_deleted_channel_deliveries(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
finish_delivery(uuid,uuid,text,text,timestamp with time zone) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
finish_mail(uuid,uuid,text,text,timestamp with time zone) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
heartbeat_ping(bytea) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
incident_delete(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
incident_event_redact(uuid,uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
incident_events_append_only() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
incident_events_erase_user() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner
incidents_sync() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
list_droppable_partitions() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
list_due_heartbeats(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
mail_pending() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
monitor_location_state_epoch_sync() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner
monitor_set_location(uuid,uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
monitors_epoch_sync() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner
org_delete_tenant(uuid,uuid,inet) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
outbox_pending() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
page_contact(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
pages_keep_without_incident() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
plan_limits_valid(jsonb) owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
platform_registration_override() owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
platform_retention_overrides() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
purge_email_verifications() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
purge_expired_sessions() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
purge_mail_outbox(interval) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
purge_notification_deliveries(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
purge_password_resets() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
purge_result_rollups(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
purge_specula_slot_losses(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
reset_monitor_runtime(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
rollup_drain_dirty(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
rollup_mark_dirty(timestamp with time zone) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_authenticate(bytea) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_create(uuid,text,bytea,boolean,uuid[],uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
specula_delivery_context(uuid,uuid) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_epoch_close(uuid,uuid,uuid) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner
specula_epoch_open(uuid,uuid,uuid) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner
specula_has_capability(uuid,uuid,text) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_has_project(uuid,uuid,uuid) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_hello(uuid,text,text,text[],text,timestamp with time zone,integer,timestamp with time zone,boolean,bigint) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_mark_unreachable(interval) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_record_slot_losses(uuid,jsonb) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_revoke(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
specula_schedule(uuid,uuid) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_status_counts(interval) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
specula_sync_offline(interval) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_domain_allowed(text) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_statuspage=X/proreta_owner
status_page_domain_counts() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_domain_held_by_other(text) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
status_page_domain_lookup(text) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_statuspage=X/proreta_owner
status_page_domain_record_check(uuid,uuid,text,text,text) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_domain_takeover(text,uuid,text[]) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
status_page_domains_due(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_domains_export(boolean) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
status_page_incident_impacts(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_incident_recoveries(uuid[]) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_incident_updates(uuid,timestamp with time zone) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_incidents(uuid,timestamp with time zone) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_member_access(text,bytea) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_statuspage=X/proreta_owner
status_page_published_pages() owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
status_page_slug_held(text) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
status_page_snapshot(text) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_statuspage=X/proreta_owner
status_pages_release_domains() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
telegram_bot_get() owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
telegram_bot_lease(uuid,integer) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
telegram_bot_progress(uuid,uuid,bigint,text,integer) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
telegram_bot_release(uuid) owner=proreta_owner definer=true acl=proreta_api=X/proreta_owner,proreta_owner=X/proreta_owner
telegram_forget_deleted_user() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
telegram_take_stale_buttons(integer) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner
tenants_create_default_project() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
uuidv7_now() owner=proreta_owner definer=false acl=proreta_owner=X/proreta_owner
webhook_delivery_context(uuid) owner=proreta_owner definer=true acl=proreta_owner=X/proreta_owner,proreta_worker=X/proreta_owner

-- default privileges
proreta_owner * f proreta_owner=X/proreta_owner

-- functions
CREATE OR REPLACE FUNCTION public.admin_audit(p_tenant_id uuid, p_actor uuid, p_audit_id uuid, p_action text, p_entity_type text, p_entity_id text, p_metadata jsonb, p_ip inet)
 RETURNS void
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller text := current_setting('app.tenant_id', true);
BEGIN
    PERFORM set_config('app.tenant_id', p_tenant_id::text, true);
    INSERT INTO audit_log (id, tenant_id, actor_user_id, action, entity_type, entity_id, metadata, ip)
    VALUES (p_audit_id, p_tenant_id, p_actor, p_action, p_entity_type, p_entity_id, p_metadata, p_ip);
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
END
$function$
CREATE OR REPLACE FUNCTION public.admin_audit_log_list(p_actor uuid, p_tenant_id uuid, p_action text, p_entity_type text, p_entity_id text, p_actor_user_id uuid, p_from timestamp with time zone, p_to timestamp with time zone, p_before_at timestamp with time zone, p_before_id uuid, p_limit integer)
 RETURNS TABLE(id uuid, created_at timestamp with time zone, organization_id uuid, organization_slug text, organization_name text, actor_user_id uuid, actor_login text, actor_display_name text, actor_deleted boolean, action text, entity_type text, entity_id text, ip inet, metadata jsonb)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET plan_cache_mode TO 'force_custom_plan'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY
    SELECT a.id, a.created_at, a.tenant_id, t.slug, t.name, a.actor_user_id,
           CASE WHEN u.status <> 'deleted' THEN u.email::text END,
           CASE WHEN u.status <> 'deleted' THEN u.display_name END,
           COALESCE(u.status = 'deleted', false),
           a.action, a.entity_type, a.entity_id, a.ip, a.metadata
    FROM audit_log AS a
    JOIN tenants AS t ON t.id = a.tenant_id
    LEFT JOIN users AS u ON u.id = a.actor_user_id
    WHERE (p_tenant_id IS NULL OR a.tenant_id = p_tenant_id)
      AND (p_action IS NULL OR a.action = p_action OR (right(p_action, 1) = '.' AND starts_with(a.action, p_action)))
      AND (p_entity_type IS NULL OR a.entity_type = p_entity_type)
      AND (p_entity_id IS NULL OR a.entity_id = p_entity_id)
      AND (p_actor_user_id IS NULL OR a.actor_user_id = p_actor_user_id)
      AND (p_from IS NULL OR a.created_at >= p_from)
      AND (p_to IS NULL OR a.created_at < p_to)
      AND (p_before_at IS NULL OR (a.created_at, a.id) < (p_before_at, p_before_id))
    ORDER BY a.created_at DESC, a.id DESC
    LIMIT least(greatest(COALESCE(p_limit, 101), 1), 201);
END
$function$
CREATE OR REPLACE FUNCTION public.admin_create_tenant(p_actor uuid, p_id uuid, p_slug text, p_name text, p_plan_key text, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_id uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_slug = 'default' THEN
        RAISE EXCEPTION 'admin: the default slug is reserved' USING ERRCODE = 'PRA05';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM plans AS p WHERE p.key = p_plan_key) THEN
        RAISE EXCEPTION 'admin: unknown plan' USING ERRCODE = 'PRA03';
    END IF;
    INSERT INTO tenants (id, slug, name, plan_key)
    VALUES (p_id, p_slug, p_name, p_plan_key)
    ON CONFLICT (slug) DO NOTHING
    RETURNING id INTO v_id;
    IF v_id IS NULL THEN
        RETURN false;
    END IF;
    PERFORM admin_audit(p_id, p_actor, p_audit_id, 'admin.organization.created', 'organization', p_id::text,
                        jsonb_build_object('slug', p_slug, 'planKey', p_plan_key), p_ip);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_delete_tenant(p_actor uuid, p_tenant_id uuid, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_status  text;
    v_slug    text;
    v_plan    text;
    v_deleted timestamptz;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT t.status, t.slug, t.plan_key, t.deleted_at INTO v_status, v_slug, v_plan, v_deleted
    FROM tenants AS t WHERE t.id = p_tenant_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: tenant not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_deleted IS NOT NULL THEN
        RETURN false;
    END IF;
    IF v_slug = 'default' THEN
        RAISE EXCEPTION 'admin: the default tenant cannot be deleted' USING ERRCODE = 'PRA05';
    END IF;
    IF EXISTS (SELECT 1 FROM memberships AS m WHERE m.tenant_id = p_tenant_id AND m.user_id = p_actor) THEN
        RAISE EXCEPTION 'admin: cannot delete a tenant the admin belongs to' USING ERRCODE = 'PRA06';
    END IF;
    UPDATE tenants SET deleted_at = now(), status = 'suspended', updated_at = now() WHERE id = p_tenant_id;
    PERFORM admin_audit(p_tenant_id, p_actor, p_audit_id, 'admin.organization.deleted', 'organization', p_tenant_id::text,
                        jsonb_build_object('status', v_status, 'plan', v_plan), p_ip);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_delete_user(p_actor uuid, p_user_id uuid, p_audit_id uuid, p_ip inet)
 RETURNS TABLE(changed boolean, sessions_revoked integer, memberships_removed integer, identities_removed integer)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    v_status text;
    v_admin  boolean;
    v_system boolean;
    v_tenant uuid;
    v_sessions   integer;
    v_members    integer;
    v_identities integer;
    v_orgs       text;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT u.status, u.is_platform_admin, u.is_system_admin INTO v_status, v_admin, v_system
    FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_status = 'deleted' THEN
        RETURN QUERY SELECT false, 0, 0, 0;
        RETURN;
    END IF;
    IF v_system THEN
        RAISE EXCEPTION 'admin: the system admin cannot be deleted' USING ERRCODE = 'PRA07';
    END IF;
    -- also covers deleting oneself: the actor is a platform admin
    IF v_admin THEN
        RAISE EXCEPTION 'admin: revoke platform admin before deleting the user' USING ERRCODE = 'PRA36';
    END IF;
    -- serialise the owner check per organization: without it two calls for the two owners both see the other as active
    PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id AND m.role = 'owner') ORDER BY tn.id FOR UPDATE;
    -- an organization must keep an active owner (the predicate of admin_set_user_status)
    SELECT string_agg(tn.name, ', ' ORDER BY tn.name) INTO v_orgs
    FROM memberships AS m JOIN tenants AS tn ON tn.id = m.tenant_id
    WHERE m.user_id = p_user_id AND m.role = 'owner' AND tn.deleted_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                      WHERE o.tenant_id = m.tenant_id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active');
    IF v_orgs IS NOT NULL THEN
        RAISE EXCEPTION 'admin: the user is the only active owner of %', v_orgs USING ERRCODE = 'PRA35', DETAIL = v_orgs;
    END IF;
    -- the audit tenant is read while the memberships still exist
    v_tenant := admin_user_audit_tenant(p_user_id);
    SELECT e.sessions_revoked, e.memberships_removed, e.identities_removed INTO v_sessions, v_members, v_identities FROM auth_erase_user(p_user_id) AS e;
    PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.user.deleted', 'user', p_user_id::text,
                        jsonb_build_object('sessionsRevoked', v_sessions, 'membershipsRemoved', v_members, 'identitiesRemoved', v_identities), p_ip);
    RETURN QUERY SELECT true, v_sessions, v_members, v_identities;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_email_settings_clear(p_actor uuid, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    s        email_settings%ROWTYPE;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT * INTO s FROM email_settings WHERE id FOR UPDATE;
    IF s.host = '' THEN
        RETURN false;
    END IF;
    UPDATE email_settings AS e
    SET host = '', port = 587, tls = 'starttls', from_header = '', username = '',
        password_sealed = ''::bytea, password_key_id = '',
        connection_version = gen_random_uuid(), tested_version = NULL, tested_at = NULL,
        send_invitations = false, send_email_verification = false, allow_password_reset = false,
        test_requested_at = NULL, test_finished_at = NULL, test_ok = NULL, test_error = NULL, test_error_code = NULL,
        updated_at = now(), updated_by = p_actor
    WHERE e.id;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.email_settings.updated', 'email_settings', 'email',
                            jsonb_build_object('changed', jsonb_build_array('removed'),
                                               'switchesDisabled', s.send_invitations OR s.send_email_verification OR s.allow_password_reset), p_ip);
    END IF;
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_email_settings_get(p_actor uuid)
 RETURNS TABLE(host text, port integer, tls text, from_header text, username text, password_set boolean, send_invitations boolean, send_email_verification boolean, allow_password_reset boolean, tested boolean, tested_at timestamp with time zone, test_state text, test_requested_at timestamp with time zone, test_finished_at timestamp with time zone, test_error text, test_error_code integer, updated_at timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY
    SELECT s.host, s.port, s.tls, s.from_header, s.username, octet_length(s.password_sealed) > 0,
           s.send_invitations, s.send_email_verification, s.allow_password_reset,
           s.host <> '' AND s.tested_version IS NOT DISTINCT FROM s.connection_version, s.tested_at,
           CASE WHEN s.host = '' THEN 'none' ELSE email_settings_test_state(s) END,
           s.test_requested_at, s.test_finished_at,
           CASE WHEN email_settings_test_state(s) = 'failed' AND s.test_finished_at IS NULL THEN 'not_delivered' ELSE s.test_error END,
           s.test_error_code, s.updated_at
    FROM email_settings AS s;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_email_settings_set_features(p_actor uuid, p_invitations boolean, p_verification boolean, p_reset boolean, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT admin_email_settings_set_switches(p_actor, p_invitations, p_verification, p_reset, NULL, p_audit_id, p_ip)
$function$
CREATE OR REPLACE FUNCTION public.admin_email_settings_set_switches(p_actor uuid, p_invitations boolean, p_verification boolean, p_reset boolean, p_require_verified boolean, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    s         email_settings%ROWTYPE;
    v_require boolean;
    v_tenant  uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_invitations IS NULL OR p_verification IS NULL OR p_reset IS NULL THEN
        RAISE EXCEPTION 'admin: invalid switches' USING ERRCODE = 'PRA04';
    END IF;
    SELECT * INTO s FROM email_settings WHERE id FOR UPDATE;
    IF (p_invitations OR p_verification OR p_reset) AND NOT (s.host <> '' AND s.tested_version IS NOT DISTINCT FROM s.connection_version) THEN
        RAISE EXCEPTION 'admin: the settings have not passed a test' USING ERRCODE = 'PRA10';
    END IF;
    v_require := COALESCE(p_require_verified, s.require_verified_email) AND p_verification;
    IF s.send_invitations = p_invitations AND s.send_email_verification = p_verification AND s.allow_password_reset = p_reset
       AND s.require_verified_email = v_require THEN
        RETURN false;
    END IF;
    UPDATE email_settings AS e
    SET send_invitations = p_invitations, send_email_verification = p_verification, allow_password_reset = p_reset,
        require_verified_email = v_require, updated_at = now(), updated_by = p_actor
    WHERE e.id;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.email_settings.updated', 'email_settings', 'email',
                            jsonb_build_object('changed', jsonb_build_array('switches'), 'sendInvitations', p_invitations,
                                               'sendEmailVerification', p_verification, 'allowPasswordReset', p_reset,
                                               'requireVerifiedEmail', v_require), p_ip);
    END IF;
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_email_settings_update(p_actor uuid, p_host text, p_port integer, p_tls text, p_from text, p_username text, p_password_sealed bytea, p_key_id text, p_audit_id uuid, p_ip inet)
 RETURNS TABLE(changed text[], switches_disabled boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    s        email_settings%ROWTYPE;
    v_keep   boolean := p_password_sealed IS NULL;
    v_pw     bytea;
    v_key    text;
    v_changed text[] := ARRAY[]::text[];
    v_off    boolean;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF COALESCE(p_host, '') = '' OR COALESCE(p_from, '') = '' OR p_port IS NULL OR p_tls IS NULL
       OR p_tls NOT IN ('starttls', 'tls', 'none') OR p_port NOT BETWEEN 1 AND 65535 OR p_username IS NULL
       OR (p_tls = 'none' AND p_username <> '') THEN
        RAISE EXCEPTION 'admin: invalid email settings' USING ERRCODE = 'PRA04';
    END IF;
    SELECT * INTO s FROM email_settings WHERE id FOR UPDATE;
    IF p_username = '' THEN
        v_pw := ''::bytea;
        v_key := '';
    ELSIF v_keep THEN
        IF octet_length(s.password_sealed) = 0 THEN
            RAISE EXCEPTION 'admin: a password is required with a username' USING ERRCODE = 'PRA13';
        END IF;
        IF p_host IS DISTINCT FROM s.host OR p_port IS DISTINCT FROM s.port OR p_username IS DISTINCT FROM s.username THEN
            RAISE EXCEPTION 'admin: enter the password again' USING ERRCODE = 'PRA09';
        END IF;
        v_pw := s.password_sealed;
        v_key := s.password_key_id;
    ELSE
        IF octet_length(p_password_sealed) = 0 THEN
            RAISE EXCEPTION 'admin: empty password' USING ERRCODE = 'PRA04';
        END IF;
        v_pw := p_password_sealed;
        v_key := COALESCE(p_key_id, '');
    END IF;

    IF p_host IS DISTINCT FROM s.host THEN v_changed := array_append(v_changed, 'host'::text); END IF;
    IF p_port IS DISTINCT FROM s.port THEN v_changed := array_append(v_changed, 'port'::text); END IF;
    IF p_tls IS DISTINCT FROM s.tls THEN v_changed := array_append(v_changed, 'tls'::text); END IF;
    IF p_from IS DISTINCT FROM s.from_header THEN v_changed := array_append(v_changed, 'from'::text); END IF;
    IF p_username IS DISTINCT FROM s.username THEN v_changed := array_append(v_changed, 'username'::text); END IF;
    IF (p_username <> '' AND NOT v_keep) OR (p_username = '' AND octet_length(s.password_sealed) > 0) THEN v_changed := array_append(v_changed, 'password'::text); END IF;
    IF cardinality(v_changed) = 0 THEN
        RETURN QUERY SELECT v_changed, false;
        RETURN;
    END IF;

    v_off := s.send_invitations OR s.send_email_verification OR s.allow_password_reset;
    UPDATE email_settings AS e
    SET host = p_host, port = p_port, tls = p_tls, from_header = p_from, username = p_username,
        password_sealed = v_pw, password_key_id = v_key,
        connection_version = gen_random_uuid(), tested_version = NULL, tested_at = NULL,
        send_invitations = false, send_email_verification = false, allow_password_reset = false,
        test_requested_at = NULL, test_finished_at = NULL, test_ok = NULL, test_error = NULL, test_error_code = NULL,
        updated_at = now(), updated_by = p_actor
    WHERE e.id;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.email_settings.updated', 'email_settings', 'email',
                            jsonb_build_object('changed', to_jsonb(v_changed), 'switchesDisabled', v_off), p_ip);
    END IF;
    RETURN QUERY SELECT v_changed, v_off;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_email_test_request(p_actor uuid, p_to_domain text, p_audit_id uuid, p_ip inet)
 RETURNS uuid
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    s        email_settings%ROWTYPE;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT * INTO s FROM email_settings WHERE id FOR UPDATE;
    IF s.host = '' THEN
        RAISE EXCEPTION 'admin: no email server is configured' USING ERRCODE = 'PRA11';
    END IF;
    IF email_settings_test_state(s) = 'pending' THEN
        RAISE EXCEPTION 'admin: a test message is already on its way' USING ERRCODE = 'PRA12';
    END IF;
    UPDATE email_settings AS e
    SET test_requested_at = now(), test_finished_at = NULL, test_ok = NULL, test_error = NULL, test_error_code = NULL
    WHERE e.id;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.email_test.sent', 'email_settings', 'email',
                            jsonb_build_object('toDomain', left(COALESCE(p_to_domain, ''), 253)), p_ip);
    END IF;
    RETURN s.connection_version;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_get_tenant(p_actor uuid, p_tenant_id uuid)
 RETURNS TABLE(id uuid, slug text, name text, plan_key text, plan_name text, status text, created_at timestamp with time zone, deleted_at timestamp with time zone, user_count integer, monitor_count integer, heartbeat_count integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY
    SELECT t.id, t.slug, t.name, t.plan_key, pl.name, t.status, t.created_at, t.deleted_at,
           (SELECT count(*)::integer FROM memberships AS m WHERE m.tenant_id = t.id),
           (SELECT count(*)::integer FROM monitors AS mo WHERE mo.tenant_id = t.id AND mo.type <> 'heartbeat' AND mo.deleted_at IS NULL),
           (SELECT count(*)::integer FROM monitors AS mo WHERE mo.tenant_id = t.id AND mo.type = 'heartbeat' AND mo.deleted_at IS NULL)
    FROM tenants AS t
    JOIN plans AS pl ON pl.key = t.plan_key
    WHERE t.id = p_tenant_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: tenant not found' USING ERRCODE = 'PRA02';
    END IF;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_get_user(p_actor uuid, p_user_id uuid)
 RETURNS TABLE(id uuid, login text, display_name text, status text, is_platform_admin boolean, is_system_admin boolean, email_verified boolean, must_change_password boolean, created_at timestamp with time zone, organization_count integer, open_sessions integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY
    SELECT u.id, u.email::text, u.display_name, u.status, u.is_platform_admin, u.is_system_admin, u.email_verified_at IS NOT NULL,
           u.password_must_change, u.created_at,
           (SELECT count(*)::integer FROM memberships AS m WHERE m.user_id = u.id),
           (SELECT count(*)::integer FROM sessions AS s WHERE s.user_id = u.id AND s.expires_at > now())
    FROM users AS u
    WHERE u.id = p_user_id;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_list_all_users(p_actor uuid, p_query text, p_status text, p_limit integer, p_offset integer)
 RETURNS TABLE(id uuid, login text, display_name text, status text, is_platform_admin boolean, is_system_admin boolean, email_verified boolean, must_change_password boolean, created_at timestamp with time zone, organization_count integer, total_count integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    q  text := lower(btrim(COALESCE(p_query, '')));
    st text := COALESCE(p_status, '');
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF st NOT IN ('', 'active', 'disabled', 'deleted') THEN
        RAISE EXCEPTION 'admin: invalid status' USING ERRCODE = 'PRA04';
    END IF;
    RETURN QUERY
    SELECT u.id, u.email::text, u.display_name, u.status, u.is_platform_admin, u.is_system_admin, u.email_verified_at IS NOT NULL,
           u.password_must_change, u.created_at,
           (SELECT count(*)::integer FROM memberships AS m WHERE m.user_id = u.id),
           (count(*) OVER ())::integer
    FROM users AS u
    WHERE (u.status = st OR (st = '' AND u.status <> 'deleted'))
      AND (q = '' OR strpos(lower(u.email::text), q) > 0 OR strpos(lower(u.display_name), q) > 0)
    ORDER BY u.created_at DESC, u.id
    LIMIT least(greatest(COALESCE(p_limit, 25), 1), 100)
    OFFSET greatest(COALESCE(p_offset, 0), 0);
END
$function$
CREATE OR REPLACE FUNCTION public.admin_list_tenants(p_actor uuid, p_query text, p_include_deleted boolean, p_limit integer, p_offset integer)
 RETURNS TABLE(id uuid, slug text, name text, plan_key text, plan_name text, status text, created_at timestamp with time zone, deleted_at timestamp with time zone, user_count integer, monitor_count integer, heartbeat_count integer, total_count integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    q text := lower(btrim(COALESCE(p_query, '')));
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY
    WITH matched AS (
        SELECT t.id, t.slug, t.name, t.plan_key, t.status, t.created_at, t.deleted_at
        FROM tenants AS t
        WHERE (p_include_deleted OR t.deleted_at IS NULL)
          AND (q = ''
               OR strpos(lower(t.slug), q) > 0
               OR strpos(lower(t.name), q) > 0
               OR t.id::text = q
               OR EXISTS (SELECT 1 FROM memberships AS m JOIN users AS u ON u.id = m.user_id
                          WHERE m.tenant_id = t.id AND strpos(lower(u.email::text), q) > 0))
    ), page AS (
        SELECT mt.*, count(*) OVER () AS total
        FROM matched AS mt
        ORDER BY mt.created_at DESC, mt.id DESC
        LIMIT least(greatest(COALESCE(p_limit, 25), 1), 100)
        OFFSET greatest(COALESCE(p_offset, 0), 0)
    )
    SELECT p.id, p.slug, p.name, p.plan_key, pl.name, p.status, p.created_at, p.deleted_at,
           (SELECT count(*)::integer FROM memberships AS m WHERE m.tenant_id = p.id),
           (SELECT count(*)::integer FROM monitors AS mo WHERE mo.tenant_id = p.id AND mo.type <> 'heartbeat' AND mo.deleted_at IS NULL),
           (SELECT count(*)::integer FROM monitors AS mo WHERE mo.tenant_id = p.id AND mo.type = 'heartbeat' AND mo.deleted_at IS NULL),
           p.total::integer
    FROM page AS p
    JOIN plans AS pl ON pl.key = p.plan_key
    ORDER BY p.created_at DESC, p.id DESC;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_list_user_memberships(p_actor uuid, p_user_id uuid)
 RETURNS TABLE(organization_id uuid, organization_name text, organization_slug text, organization_status text, role text, joined_at timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF NOT EXISTS (SELECT 1 FROM users AS u WHERE u.id = p_user_id) THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    RETURN QUERY
    SELECT t.id, t.name, t.slug, CASE WHEN t.deleted_at IS NOT NULL THEN 'deleted' ELSE t.status END, m.role, m.created_at
    FROM memberships AS m
    JOIN tenants AS t ON t.id = m.tenant_id
    WHERE m.user_id = p_user_id
    ORDER BY m.created_at, t.id;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_list_users(p_actor uuid, p_tenant_id uuid, p_query text, p_limit integer, p_offset integer)
 RETURNS TABLE(id uuid, login text, status text, created_at timestamp with time zone, is_platform_admin boolean, role text, total_count integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    q text := lower(btrim(COALESCE(p_query, '')));
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF NOT EXISTS (SELECT 1 FROM tenants AS t WHERE t.id = p_tenant_id) THEN
        RAISE EXCEPTION 'admin: tenant not found' USING ERRCODE = 'PRA02';
    END IF;
    RETURN QUERY
    SELECT u.id, u.email::text, u.status, u.created_at, u.is_platform_admin, m.role,
           (count(*) OVER ())::integer
    FROM memberships AS m
    JOIN users AS u ON u.id = m.user_id
    WHERE m.tenant_id = p_tenant_id
      AND (q = '' OR strpos(lower(u.email::text), q) > 0)
    ORDER BY m.created_at, u.id
    LIMIT least(greatest(COALESCE(p_limit, 25), 1), 100)
    OFFSET greatest(COALESCE(p_offset, 0), 0);
END
$function$
CREATE OR REPLACE FUNCTION public.admin_plan_create(p_actor uuid, p_key text, p_name text, p_limits jsonb, p_audit_id uuid, p_ip inet)
 RETURNS void
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_key IS NULL OR p_key !~ '^[a-z0-9][a-z0-9-]{0,62}$' OR p_name IS NULL OR length(p_name) NOT BETWEEN 1 AND 200 OR btrim(p_name) = '' THEN
        RAISE EXCEPTION 'admin: invalid plan key or name' USING ERRCODE = 'PRA31';
    END IF;
    IF NOT COALESCE(plan_limits_valid(p_limits), false) THEN
        RAISE EXCEPTION 'admin: invalid plan limits' USING ERRCODE = 'PRA32';
    END IF;
    -- Serialises two creates of one key, so the loser gets PRA30 and not a unique violation.
    PERFORM pg_advisory_xact_lock(hashtext('plan:' || p_key));
    IF EXISTS (SELECT 1 FROM plans AS p WHERE p.key = p_key) THEN
        RAISE EXCEPTION 'admin: plan key exists' USING ERRCODE = 'PRA30';
    END IF;
    INSERT INTO plans (key, name, limits) VALUES (p_key, p_name, p_limits);
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.plan.created', 'plan', p_key,
                            jsonb_build_object('key', p_key, 'name', p_name, 'limits', p_limits), p_ip);
    END IF;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_plan_delete(p_actor uuid, p_key text, p_audit_id uuid, p_ip inet)
 RETURNS void
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_name   text;
    v_limits jsonb;
    v_system boolean;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT p.name, p.limits, p.is_system INTO v_name, v_limits, v_system FROM plans AS p WHERE p.key = p_key FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: plan not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_system THEN
        RAISE EXCEPTION 'admin: system plan' USING ERRCODE = 'PRA33';
    END IF;
    -- A tenant changing to this plan needs the plan row lock (the foreign key takes a share lock
    -- on it), which this transaction holds, so the check below cannot race with an assignment.
    IF EXISTS (SELECT 1 FROM tenants AS t WHERE t.plan_key = p_key) THEN
        RAISE EXCEPTION 'admin: plan in use' USING ERRCODE = 'PRA34';
    END IF;
    DELETE FROM plans WHERE key = p_key;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.plan.deleted', 'plan', p_key,
                            jsonb_build_object('key', p_key, 'name', v_name, 'limits', v_limits), p_ip);
    END IF;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_plan_peak_usage(p_actor uuid, p_key text)
 RETURNS jsonb
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_ids uuid[];
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF NOT EXISTS (SELECT 1 FROM plans AS p WHERE p.key = p_key) THEN
        RAISE EXCEPTION 'admin: plan not found' USING ERRCODE = 'PRA02';
    END IF;
    SELECT COALESCE(array_agg(t.id), '{}') INTO v_ids FROM tenants AS t WHERE t.plan_key = p_key AND t.deleted_at IS NULL;
    RETURN jsonb_build_object(
        'monitors', COALESCE((SELECT max(c) FROM (SELECT count(*) AS c FROM monitors AS m
            WHERE m.tenant_id = ANY (v_ids) AND m.deleted_at IS NULL AND m.type <> 'heartbeat' GROUP BY m.tenant_id) AS x), 0),
        'heartbeats', COALESCE((SELECT max(c) FROM (SELECT count(*) AS c FROM monitors AS m
            WHERE m.tenant_id = ANY (v_ids) AND m.deleted_at IS NULL AND m.type = 'heartbeat' GROUP BY m.tenant_id) AS x), 0),
        'channels', COALESCE((SELECT max(c) FROM (SELECT count(*) AS c FROM notification_channels AS n
            WHERE n.tenant_id = ANY (v_ids) AND n.deleted_at IS NULL GROUP BY n.tenant_id) AS x), 0),
        'members', COALESCE((SELECT max(c) FROM (
            SELECT tid, sum(c) AS c FROM (
                SELECT m.tenant_id AS tid, count(*) AS c FROM memberships AS m WHERE m.tenant_id = ANY (v_ids) GROUP BY m.tenant_id
                UNION ALL
                SELECT i.tenant_id, count(*) FROM invitations AS i
                WHERE i.tenant_id = ANY (v_ids) AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
                  AND (i.project_id IS NULL OR EXISTS (SELECT 1 FROM projects AS p
                       WHERE p.tenant_id = i.tenant_id AND p.id = i.project_id AND p.deleted_at IS NULL))
                GROUP BY i.tenant_id) AS u GROUP BY tid) AS x), 0),
        'projects', COALESCE((SELECT max(c) FROM (SELECT count(*) AS c FROM projects AS p
            WHERE p.tenant_id = ANY (v_ids) AND p.deleted_at IS NULL GROUP BY p.tenant_id) AS x), 0),
        'statusPages', COALESCE((SELECT max(c) FROM (SELECT count(*) AS c FROM status_pages AS s
            WHERE s.tenant_id = ANY (v_ids) AND s.deleted_at IS NULL GROUP BY s.tenant_id) AS x), 0),
        'specula', COALESCE((SELECT max(c) FROM (SELECT count(*) AS c FROM specula_agents AS a
            WHERE a.tenant_id = ANY (v_ids) AND a.revoked_at IS NULL GROUP BY a.tenant_id) AS x), 0),
        'statusPageDomains', COALESCE((SELECT max(c) FROM (SELECT count(*) AS c FROM status_page_domains AS d
            WHERE d.tenant_id = ANY (v_ids) AND d.released_at IS NULL GROUP BY d.tenant_id) AS x), 0)
    );
END
$function$
CREATE OR REPLACE FUNCTION public.admin_plan_update(p_actor uuid, p_key text, p_name text, p_limits jsonb, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_old_name   text;
    v_old_limits jsonb;
    v_tenant     uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_name IS NULL OR length(p_name) NOT BETWEEN 1 AND 200 OR btrim(p_name) = '' THEN
        RAISE EXCEPTION 'admin: invalid plan key or name' USING ERRCODE = 'PRA31';
    END IF;
    IF NOT COALESCE(plan_limits_valid(p_limits), false) THEN
        RAISE EXCEPTION 'admin: invalid plan limits' USING ERRCODE = 'PRA32';
    END IF;
    SELECT p.name, p.limits INTO v_old_name, v_old_limits FROM plans AS p WHERE p.key = p_key FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: plan not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_old_name = p_name AND v_old_limits = p_limits THEN
        RETURN false;
    END IF;
    UPDATE plans SET name = p_name, limits = p_limits WHERE key = p_key;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.plan.updated', 'plan', p_key,
                            jsonb_build_object('key', p_key, 'name', p_name, 'previousName', v_old_name,
                                               'limits', p_limits, 'previousLimits', v_old_limits,
                                               'organizations', (SELECT count(*) FROM tenants AS t WHERE t.plan_key = p_key AND t.deleted_at IS NULL)), p_ip);
    END IF;
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_plans_list(p_actor uuid)
 RETURNS TABLE(key text, name text, limits jsonb, is_system boolean, organizations integer, deletable boolean)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY
    SELECT p.key, p.name, p.limits, p.is_system,
           (SELECT count(*) FROM tenants AS t WHERE t.plan_key = p.key AND t.deleted_at IS NULL)::integer,
           NOT p.is_system AND NOT EXISTS (SELECT 1 FROM tenants AS t WHERE t.plan_key = p.key)
    FROM plans AS p
    ORDER BY p.is_system DESC, p.created_at, p.key;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_registration_get(p_actor uuid)
 RETURNS TABLE(registration_enabled boolean, updated_at timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY SELECT s.registration_enabled, s.updated_at FROM platform_settings AS s;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_registration_set(p_actor uuid, p_enabled boolean, p_audit_id uuid, p_ip inet)
 RETURNS TABLE(from_value text, to_value text)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_old    boolean;
    v_from   text;
    v_to     text;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT s.registration_enabled INTO v_old FROM platform_settings AS s WHERE s.id FOR UPDATE;
    IF v_old IS NOT DISTINCT FROM p_enabled THEN
        RETURN;
    END IF;
    UPDATE platform_settings AS s SET registration_enabled = p_enabled, updated_at = now(), updated_by = p_actor WHERE s.id;
    v_from := CASE v_old WHEN true THEN 'enabled' WHEN false THEN 'disabled' ELSE 'environment' END;
    v_to := CASE p_enabled WHEN true THEN 'enabled' WHEN false THEN 'disabled' ELSE 'environment' END;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.registration_settings.updated', 'registration_settings', 'registration',
                            jsonb_build_object('from', v_from, 'to', v_to), p_ip);
    END IF;
    RETURN QUERY SELECT v_from, v_to;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_require_platform_admin(p_actor uuid)
 RETURNS void
 LANGUAGE plpgsql
 STABLE
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    IF p_actor IS NULL OR NOT EXISTS (
        SELECT 1 FROM users AS u WHERE u.id = p_actor AND u.status = 'active' AND u.is_platform_admin
    ) THEN
        RAISE EXCEPTION 'admin: actor is not a platform admin' USING ERRCODE = 'PRA01';
    END IF;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_reset_user_password(p_actor uuid, p_user_id uuid, p_password_hash text, p_audit_id uuid, p_ip inet)
 RETURNS TABLE(tenant_id uuid, sessions_revoked integer)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    v_admin  boolean;
    v_tenant uuid;
    v_n      integer;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_password_hash IS NULL OR p_password_hash NOT LIKE '$argon2id$%' THEN
        RAISE EXCEPTION 'admin: invalid password hash' USING ERRCODE = 'PRA04';
    END IF;
    SELECT u.is_platform_admin INTO v_admin FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_admin THEN
        RAISE EXCEPTION 'admin: a platform admin password is managed by its Secret' USING ERRCODE = 'PRA07';
    END IF;
    v_tenant := auth_login_tenant(p_user_id);
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'admin: user has no membership' USING ERRCODE = 'PRA02';
    END IF;
    -- updated_at changes with the hash: a login verified against the old hash is refused when
    -- it creates its session. The user must replace the temporary password at the next sign-in.
    UPDATE users SET password_hash = p_password_hash, password_must_change = true, updated_at = now() WHERE id = p_user_id;
    v_n := auth_revoke_user_sessions(p_user_id);
    UPDATE password_resets SET used_at = now() WHERE user_id = p_user_id AND used_at IS NULL;
    PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.user.password_reset', 'user', p_user_id::text,
                        jsonb_build_object('sessionsRevoked', v_n), p_ip);
    RETURN QUERY SELECT v_tenant, v_n;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_retention_get(p_actor uuid)
 RETURNS TABLE(delivery_days integer, rollup_months integer, updated_at timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY SELECT s.delivery_retention_days, s.rollup_retention_months, s.retention_updated_at FROM platform_settings AS s;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_retention_set(p_actor uuid, p_delivery_days integer, p_rollup_months integer, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_old_days   integer;
    v_old_months integer;
    v_tenant     uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_delivery_days IS NOT NULL AND p_delivery_days NOT BETWEEN 7 AND 365 THEN
        RAISE EXCEPTION 'admin: delivery retention out of range' USING ERRCODE = 'PRA16';
    END IF;
    IF p_rollup_months IS NOT NULL AND p_rollup_months NOT BETWEEN 4 AND 60 THEN
        RAISE EXCEPTION 'admin: rollup retention out of range' USING ERRCODE = 'PRA17';
    END IF;
    SELECT s.delivery_retention_days, s.rollup_retention_months INTO v_old_days, v_old_months
    FROM platform_settings AS s WHERE s.id FOR UPDATE;
    IF v_old_days IS NOT DISTINCT FROM p_delivery_days AND v_old_months IS NOT DISTINCT FROM p_rollup_months THEN
        RETURN false;
    END IF;
    UPDATE platform_settings AS s
    SET delivery_retention_days = p_delivery_days, rollup_retention_months = p_rollup_months,
        retention_updated_at = now(), updated_by = p_actor
    WHERE s.id;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.retention_settings.updated', 'retention_settings', 'retention',
                            jsonb_build_object('deliveryDays', p_delivery_days, 'rollupMonths', p_rollup_months,
                                               'previousDeliveryDays', v_old_days, 'previousRollupMonths', v_old_months), p_ip);
    END IF;
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_revoke_user_sessions(p_actor uuid, p_user_id uuid, p_audit_id uuid, p_ip inet)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid;
    v_n      integer;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    PERFORM 1 FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    SELECT count(*)::integer INTO v_n FROM sessions AS s WHERE s.user_id = p_user_id AND s.expires_at > now();
    PERFORM auth_revoke_user_sessions(p_user_id);
    IF v_n > 0 THEN
        v_tenant := admin_user_audit_tenant(p_user_id);
        IF v_tenant IS NOT NULL THEN
            PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.user.sessions_revoked', 'user', p_user_id::text,
                                jsonb_build_object('sessionsRevoked', v_n), p_ip);
        END IF;
    END IF;
    RETURN v_n;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_set_platform_admin(p_actor uuid, p_user_id uuid, p_grant boolean, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    v_status text;
    v_admin  boolean;
    v_system boolean;
    v_tenant uuid;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('proreta.platform_admin'));
    PERFORM admin_require_platform_admin(p_actor);
    IF p_grant IS NULL THEN
        RAISE EXCEPTION 'admin: grant must be set' USING ERRCODE = 'PRA04';
    END IF;
    SELECT u.status, u.is_platform_admin, u.is_system_admin INTO v_status, v_admin, v_system
    FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_admin = p_grant THEN
        RETURN false;
    END IF;
    IF p_grant THEN
        IF v_status <> 'active' THEN
            RAISE EXCEPTION 'admin: only an active user can be a platform admin' USING ERRCODE = 'PRA15';
        END IF;
    ELSE
        IF v_system THEN
            RAISE EXCEPTION 'admin: the system admin cannot be revoked' USING ERRCODE = 'PRA07';
        END IF;
        IF NOT EXISTS (SELECT 1 FROM users AS u WHERE u.is_platform_admin AND u.status = 'active' AND u.id <> p_user_id) THEN
            RAISE EXCEPTION 'admin: the last platform admin cannot be revoked' USING ERRCODE = 'PRA14';
        END IF;
    END IF;
    UPDATE users SET is_platform_admin = p_grant, updated_at = now() WHERE id = p_user_id;
    v_tenant := admin_user_audit_tenant(p_user_id);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id,
                            CASE WHEN p_grant THEN 'admin.user.platform_admin_granted' ELSE 'admin.user.platform_admin_revoked' END,
                            'user', p_user_id::text, '{}'::jsonb, p_ip);
    END IF;
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_set_tenant_plan(p_actor uuid, p_tenant_id uuid, p_plan_key text, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_old     text;
    v_deleted timestamptz;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT t.plan_key, t.deleted_at INTO v_old, v_deleted FROM tenants AS t WHERE t.id = p_tenant_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: tenant not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_deleted IS NOT NULL THEN
        RAISE EXCEPTION 'admin: tenant is deleted' USING ERRCODE = 'PRA08';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM plans AS p WHERE p.key = p_plan_key) THEN
        RAISE EXCEPTION 'admin: unknown plan' USING ERRCODE = 'PRA03';
    END IF;
    IF v_old = p_plan_key THEN
        RETURN false;
    END IF;
    UPDATE tenants SET plan_key = p_plan_key, updated_at = now() WHERE id = p_tenant_id;
    PERFORM admin_audit(p_tenant_id, p_actor, p_audit_id, 'admin.organization.plan_changed', 'organization', p_tenant_id::text,
                        jsonb_build_object('from', v_old, 'to', p_plan_key), p_ip);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_set_tenant_status(p_actor uuid, p_tenant_id uuid, p_status text, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_old     text;
    v_slug    text;
    v_deleted timestamptz;
    v_expired integer;
    v_meta    jsonb;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_status IS NULL OR p_status NOT IN ('active', 'suspended') THEN
        RAISE EXCEPTION 'admin: invalid status' USING ERRCODE = 'PRA04';
    END IF;
    SELECT t.status, t.slug, t.deleted_at INTO v_old, v_slug, v_deleted FROM tenants AS t WHERE t.id = p_tenant_id FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: tenant not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_deleted IS NOT NULL THEN
        RAISE EXCEPTION 'admin: tenant is deleted' USING ERRCODE = 'PRA08';
    END IF;
    IF p_status = 'suspended' THEN
        IF v_slug = 'default' THEN
            RAISE EXCEPTION 'admin: the default tenant cannot be suspended' USING ERRCODE = 'PRA05';
        END IF;
        IF EXISTS (SELECT 1 FROM memberships AS m WHERE m.tenant_id = p_tenant_id AND m.user_id = p_actor) THEN
            RAISE EXCEPTION 'admin: cannot suspend a tenant the admin belongs to' USING ERRCODE = 'PRA06';
        END IF;
    END IF;
    IF v_old = p_status THEN
        RETURN false;
    END IF;
    UPDATE tenants SET status = p_status, updated_at = now() WHERE id = p_tenant_id;
    v_meta := jsonb_build_object('from', v_old, 'to', p_status);
    IF p_status = 'active' THEN
        -- owner_delivery_update lets the owner update rows of any tenant; claim_deliveries skips
        -- the tenant until this transaction commits, so no row is in progress.
        UPDATE notification_deliveries AS d
        SET status = 'failed', last_error = 'tenant_suspended'
        WHERE d.tenant_id = p_tenant_id AND d.status = 'pending' AND d.created_at < now() - interval '15 minutes';
        GET DIAGNOSTICS v_expired = ROW_COUNT;
        v_meta := v_meta || jsonb_build_object('deliveriesExpired', v_expired);
        -- Pings of a suspended tenant were not recorded, so every heartbeat deadline has passed:
        -- restart the wait instead of opening incidents the moment the tenant is back.
        UPDATE heartbeat_tokens SET waiting_since = now() WHERE tenant_id = p_tenant_id;
    END IF;
    PERFORM admin_audit(p_tenant_id, p_actor, p_audit_id,
                        CASE WHEN p_status = 'suspended' THEN 'admin.organization.suspended' ELSE 'admin.organization.unsuspended' END,
                        'organization', p_tenant_id::text, v_meta, p_ip);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_set_user_status(p_actor uuid, p_user_id uuid, p_status text, p_audit_id uuid, p_ip inet)
 RETURNS TABLE(changed boolean, sessions_revoked integer)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    caller   text := current_setting('app.tenant_id', true);
    v_link_tenant uuid;
    v_status text;
    v_system boolean;
    v_tenant uuid;
    v_n      integer := 0;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_status IS NULL OR p_status NOT IN ('active', 'disabled') THEN
        RAISE EXCEPTION 'admin: invalid status' USING ERRCODE = 'PRA04';
    END IF;
    SELECT u.status, u.is_system_admin INTO v_status, v_system FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    -- a deleted account is gone for the panel, it cannot be enabled again
    IF NOT FOUND OR v_status = 'deleted' THEN
        RAISE EXCEPTION 'admin: user not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_status = p_status THEN
        RETURN QUERY SELECT false, 0;
        RETURN;
    END IF;
    IF p_status = 'disabled' AND v_system THEN
        RAISE EXCEPTION 'admin: the system admin cannot be disabled' USING ERRCODE = 'PRA07';
    END IF;
    IF p_status = 'disabled' THEN
        -- serialise the owner check per organization: without it two calls for the two owners both see the other as active
        PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id AND m.role = 'owner') ORDER BY tn.id FOR UPDATE;
    END IF;
    -- an organization must keep an active owner (the same rule as removing or demoting the last one)
    IF p_status = 'disabled' AND EXISTS (
        SELECT 1 FROM memberships AS m JOIN tenants AS t ON t.id = m.tenant_id
        WHERE m.user_id = p_user_id AND m.role = 'owner' AND t.deleted_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                          WHERE o.tenant_id = m.tenant_id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active')) THEN
        RAISE EXCEPTION 'admin: the user is the only active owner of an organization' USING ERRCODE = 'PRA35';
    END IF;
    UPDATE users SET status = p_status, updated_at = now() WHERE id = p_user_id;
    IF p_status = 'disabled' THEN
        SELECT count(*)::integer INTO v_n FROM sessions AS s WHERE s.user_id = p_user_id AND s.expires_at > now();
        PERFORM auth_revoke_user_sessions(p_user_id);
        -- links the person handed out must not outlive their access; enabling again does not bring them back
        FOR v_link_tenant IN SELECT DISTINCT i.tenant_id FROM invitations AS i
                 WHERE i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
            PERFORM set_config('app.tenant_id', v_link_tenant::text, true);
            UPDATE invitations AS i SET revoked_at = now()
            WHERE i.tenant_id = v_link_tenant AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        END LOOP;
        PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    END IF;
    v_tenant := admin_user_audit_tenant(p_user_id);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id,
                            CASE p_status WHEN 'disabled' THEN 'admin.user.disabled' ELSE 'admin.user.enabled' END,
                            'user', p_user_id::text,
                            CASE p_status WHEN 'disabled' THEN jsonb_build_object('sessionsRevoked', v_n) ELSE '{}'::jsonb END, p_ip);
    END IF;
    RETURN QUERY SELECT true, v_n;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_stats(p_actor uuid)
 RETURNS jsonb
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN jsonb_build_object(
        'tenants', (SELECT jsonb_build_object(
                        'total', count(*) FILTER (WHERE t.deleted_at IS NULL),
                        'active', count(*) FILTER (WHERE t.deleted_at IS NULL AND t.status = 'active'),
                        'suspended', count(*) FILTER (WHERE t.deleted_at IS NULL AND t.status = 'suspended'),
                        'deleted', count(*) FILTER (WHERE t.deleted_at IS NOT NULL))
                    FROM tenants AS t),
        'users', (SELECT count(*) FROM users AS u WHERE u.status = 'active'),
        'monitors', (SELECT count(*) FROM monitors AS m JOIN tenants AS t ON t.id = m.tenant_id
                     WHERE m.type <> 'heartbeat' AND m.deleted_at IS NULL AND t.deleted_at IS NULL),
        'heartbeats', (SELECT count(*) FROM monitors AS m JOIN tenants AS t ON t.id = m.tenant_id
                       WHERE m.type = 'heartbeat' AND m.deleted_at IS NULL AND t.deleted_at IS NULL),
        'plans', (SELECT COALESCE(jsonb_agg(jsonb_build_object(
                         'key', p.key, 'name', p.name,
                         'tenants', (SELECT count(*) FROM tenants AS t WHERE t.plan_key = p.key AND t.deleted_at IS NULL))
                      ORDER BY p.key), '[]'::jsonb)
                  FROM plans AS p)
    );
END
$function$
CREATE OR REPLACE FUNCTION public.admin_status_page_domain_set_disabled(p_actor uuid, p_id uuid, p_disabled boolean, p_reason text, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant  uuid;
    v_page    uuid;
    v_host    text;
    v_disabled timestamptz;
    v_deleted timestamptz;
    v_reason  text := btrim(COALESCE(p_reason, ''));
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF p_disabled IS NULL OR v_reason = '' OR char_length(v_reason) > 500 THEN
        RAISE EXCEPTION 'admin: invalid reason' USING ERRCODE = 'PRA18';
    END IF;
    SELECT d.tenant_id, d.page_id, d.host, d.disabled_at, t.deleted_at INTO v_tenant, v_page, v_host, v_disabled, v_deleted
    FROM status_page_domains AS d
    JOIN tenants AS t ON t.id = d.tenant_id
    WHERE d.id = p_id AND d.released_at IS NULL
    FOR UPDATE OF d;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'admin: domain not found' USING ERRCODE = 'PRA02';
    END IF;
    IF v_deleted IS NOT NULL THEN
        RAISE EXCEPTION 'admin: tenant is deleted' USING ERRCODE = 'PRA08';
    END IF;
    IF (v_disabled IS NOT NULL) = p_disabled THEN
        RETURN false;
    END IF;
    UPDATE status_page_domains SET disabled_at = CASE WHEN p_disabled THEN now() END, updated_at = now() WHERE id = p_id;
    PERFORM admin_audit(v_tenant, p_actor, p_audit_id,
                        CASE WHEN p_disabled THEN 'admin.status_page_domain.disabled' ELSE 'admin.status_page_domain.enabled' END,
                        'status_page_domain', p_id::text,
                        jsonb_build_object('host', v_host, 'pageId', v_page, 'reason', v_reason), p_ip);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_status_page_domains_list(p_actor uuid, p_id uuid, p_query text, p_states text[], p_limit integer, p_offset integer)
 RETURNS TABLE(id uuid, host text, state text, is_primary boolean, disabled_at timestamp with time zone, tenant_id uuid, tenant_slug text, page_id uuid, page_slug text, verified_at timestamp with time zone, last_checked_at timestamp with time zone, last_error text, created_at timestamp with time zone, total_count integer)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    q text := lower(btrim(COALESCE(p_query, '')));
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    IF EXISTS (SELECT 1 FROM unnest(COALESCE(p_states, ARRAY[]::text[])) AS s WHERE s NOT IN ('pending', 'verified', 'active', 'failed')) THEN
        RAISE EXCEPTION 'admin: invalid state' USING ERRCODE = 'PRA04';
    END IF;
    RETURN QUERY
    SELECT d.id, d.host, d.state, d.is_primary, d.disabled_at, d.tenant_id, t.slug, d.page_id, p.slug,
           d.verified_at, d.last_checked_at, d.last_error, d.created_at,
           (count(*) OVER ())::integer
    FROM status_page_domains AS d
    JOIN tenants AS t ON t.id = d.tenant_id
    JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
    WHERE d.released_at IS NULL
      AND (p_id IS NULL OR d.id = p_id)
      AND (COALESCE(cardinality(p_states), 0) = 0 OR d.state = ANY (p_states))
      AND (q = '' OR strpos(d.host, q) > 0 OR strpos(lower(t.slug), q) > 0 OR strpos(lower(t.name), q) > 0)
    ORDER BY d.created_at DESC, d.id
    LIMIT least(greatest(COALESCE(p_limit, 25), 1), 100)
    OFFSET greatest(COALESCE(p_offset, 0), 0);
END
$function$
CREATE OR REPLACE FUNCTION public.admin_telegram_bot_clear(p_actor uuid, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_old    telegram_bot%ROWTYPE;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    UPDATE telegram_bot SET token_sealed = NULL, version = gen_random_uuid(), last_error = NULL, updated_at = now(), updated_by = p_actor
    WHERE token_sealed IS NOT NULL RETURNING * INTO v_old;
    IF v_old.bot_id IS NULL THEN
        RETURN false;
    END IF;
    UPDATE notification_channels AS c SET status = 'failed', updated_at = now()
    WHERE c.type = 'telegram_bot' AND c.deleted_at IS NULL AND c.status = 'active';
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.telegram_bot.removed', 'telegram_bot', v_old.bot_id::text,
                            jsonb_build_object('username', v_old.username), p_ip);
    END IF;
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_telegram_bot_get(p_actor uuid)
 RETURNS TABLE(bot_id bigint, username text, last_read_at timestamp with time zone, last_error text, updated_at timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    RETURN QUERY SELECT b.bot_id, b.username, b.last_read_at, b.last_error, b.updated_at FROM telegram_bot AS b WHERE b.token_sealed IS NOT NULL;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_telegram_bot_set(p_actor uuid, p_token_sealed bytea, p_bot_id bigint, p_username text, p_audit_id uuid, p_ip inet)
 RETURNS void
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_old    bigint;
    v_tenant uuid;
BEGIN
    PERFORM admin_require_platform_admin(p_actor);
    SELECT b.bot_id INTO v_old FROM telegram_bot AS b WHERE b.token_sealed IS NOT NULL FOR UPDATE;
    INSERT INTO telegram_bot AS b (token_sealed, bot_id, username, updated_by)
    VALUES (p_token_sealed, p_bot_id, p_username, p_actor)
    ON CONFLICT (id) DO UPDATE
    SET token_sealed = excluded.token_sealed, bot_id = excluded.bot_id, username = excluded.username,
        version = gen_random_uuid(), last_error = NULL, updated_at = now(), updated_by = excluded.updated_by,
        last_read_at = CASE WHEN b.bot_id = excluded.bot_id THEN b.last_read_at END,
        update_offset = CASE WHEN b.bot_id = excluded.bot_id THEN b.update_offset ELSE 0 END;
    UPDATE notification_channels AS c
    SET status = CASE WHEN c.telegram_bot_id = p_bot_id THEN 'active' ELSE 'failed' END, updated_at = now()
    WHERE c.type = 'telegram_bot' AND c.deleted_at IS NULL
      AND c.status <> CASE WHEN c.telegram_bot_id = p_bot_id THEN 'active' ELSE 'failed' END;
    v_tenant := auth_login_tenant(p_actor);
    IF v_tenant IS NOT NULL THEN
        PERFORM admin_audit(v_tenant, p_actor, p_audit_id, 'admin.telegram_bot.updated', 'telegram_bot', p_bot_id::text,
                            jsonb_build_object('username', p_username, 'replaced', v_old IS NOT NULL AND v_old <> p_bot_id), p_ip);
    END IF;
END
$function$
CREATE OR REPLACE FUNCTION public.admin_user_audit_tenant(p_user_id uuid)
 RETURNS uuid
 LANGUAGE sql
 STABLE
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT COALESCE(auth_login_tenant(p_user_id), (SELECT t.id FROM tenants AS t WHERE t.slug = 'default'))
$function$
CREATE OR REPLACE FUNCTION public.auth_account_deletion(p_user_id uuid)
 RETURNS TABLE(tenant_id uuid, name text, needs_owner boolean)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT t.id, t.name,
           t.slug = 'default' OR EXISTS (SELECT 1 FROM memberships AS o WHERE o.tenant_id = t.id AND o.user_id <> p_user_id)
    FROM memberships AS m
    JOIN tenants AS t ON t.id = m.tenant_id
    WHERE m.user_id = p_user_id AND m.role = 'owner' AND t.deleted_at IS NULL
      AND NOT EXISTS (SELECT 1 FROM memberships AS o JOIN users AS ou ON ou.id = o.user_id
                      WHERE o.tenant_id = t.id AND o.role = 'owner' AND o.user_id <> p_user_id AND ou.status = 'active')
    ORDER BY lower(t.name), t.id
$function$
CREATE OR REPLACE FUNCTION public.auth_count_other_memberships(p_user_id uuid, p_tenant_id uuid)
 RETURNS integer
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT count(*)::integer
    FROM memberships AS m
    WHERE m.user_id = p_user_id AND m.tenant_id <> p_tenant_id
$function$
CREATE OR REPLACE FUNCTION public.auth_create_tenant(p_id uuid, p_slug text, p_name text)
 RETURNS uuid
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    INSERT INTO tenants (id, slug, name, plan_key)
    VALUES (p_id, p_slug, p_name, 'internal')
    ON CONFLICT (slug) DO NOTHING
    RETURNING id
$function$
CREATE OR REPLACE FUNCTION public.auth_delete_account(p_user_id uuid, p_session_id uuid, p_confirmed uuid[], p_ip inet)
 RETURNS void
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller   text := current_setting('app.tenant_id', true);
    v_status text;
    v_admin  boolean;
    v_system boolean;
    v_orgs   text;
    v_org    record;
BEGIN
    SELECT u.status, u.is_platform_admin, u.is_system_admin INTO v_status, v_admin, v_system
    FROM users AS u WHERE u.id = p_user_id FOR UPDATE;
    -- a join or a removal in any of the organizations finishes first and is seen, or waits
    PERFORM 1 FROM tenants AS tn WHERE tn.id IN (SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id) ORDER BY tn.id FOR UPDATE;
    IF v_status IS DISTINCT FROM 'active' OR NOT EXISTS (
        SELECT 1 FROM sessions AS s
        WHERE s.id = p_session_id AND s.user_id = p_user_id AND s.tenant_id = NULLIF(caller, '')::uuid AND s.expires_at > now()
    ) THEN
        RAISE EXCEPTION 'auth_delete_account: no live session of an active user' USING ERRCODE = 'PRU01';
    END IF;
    IF v_system THEN
        RAISE EXCEPTION 'auth_delete_account: the system admin cannot be deleted' USING ERRCODE = 'PRU02';
    END IF;
    IF v_admin THEN
        RAISE EXCEPTION 'auth_delete_account: a platform admin cannot be deleted' USING ERRCODE = 'PRU03';
    END IF;
    SELECT string_agg(d.name, ', ') INTO v_orgs FROM auth_account_deletion(p_user_id) AS d WHERE d.needs_owner;
    IF v_orgs IS NOT NULL THEN
        RAISE EXCEPTION 'auth_delete_account: the user is the only active owner of %', v_orgs USING ERRCODE = 'PRU04', DETAIL = v_orgs;
    END IF;
    SELECT string_agg(d.name, ', ') INTO v_orgs FROM auth_account_deletion(p_user_id) AS d
    WHERE d.tenant_id <> ALL (COALESCE(p_confirmed, '{}'));
    IF v_orgs IS NOT NULL THEN
        RAISE EXCEPTION 'auth_delete_account: not confirmed: %', v_orgs USING ERRCODE = 'PRU05', DETAIL = v_orgs;
    END IF;
    FOR v_org IN SELECT m.tenant_id AS id, m.tenant_id IN (SELECT d.tenant_id FROM auth_account_deletion(p_user_id) AS d) AS goes
                 FROM memberships AS m JOIN tenants AS tn ON tn.id = m.tenant_id
                 WHERE m.user_id = p_user_id AND tn.deleted_at IS NULL LOOP
        IF v_org.goes THEN
            PERFORM set_config('app.tenant_id', v_org.id::text, true);
            PERFORM org_delete_tenant(p_user_id, uuidv7_now(), p_ip);
        ELSE
            PERFORM admin_audit(v_org.id, p_user_id, uuidv7_now(), 'user.deleted', 'user', p_user_id::text, '{}'::jsonb, p_ip);
        END IF;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    PERFORM auth_erase_user(p_user_id);
END
$function$
CREATE OR REPLACE FUNCTION public.auth_delete_session(p_session_id uuid, p_user_id uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
BEGIN
    SELECT s.tenant_id INTO t FROM sessions AS s WHERE s.id = p_session_id AND s.user_id = p_user_id;
    IF NOT FOUND THEN
        RETURN 0;
    END IF;
    PERFORM set_config('app.tenant_id', t::text, true);
    DELETE FROM sessions AS s WHERE s.tenant_id = t AND s.id = p_session_id AND s.user_id = p_user_id;
    GET DIAGNOSTICS n = ROW_COUNT;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN n;
END
$function$
CREATE OR REPLACE FUNCTION public.auth_domain_lookup(p_domain text)
 RETURNS TABLE(tenant_id uuid, default_role text)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT d.tenant_id, d.default_role
    FROM org_auth_domains AS d
    JOIN tenants AS t ON t.id = d.tenant_id
    WHERE d.domain = p_domain
      AND d.enabled
      AND t.status = 'active'
      AND t.deleted_at IS NULL
$function$
CREATE OR REPLACE FUNCTION public.auth_erase_user(p_user_id uuid)
 RETURNS TABLE(sessions_revoked integer, memberships_removed integer, identities_removed integer)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    caller       text := current_setting('app.tenant_id', true);
    t            uuid;
    n            integer;
    v_sessions   integer;
    v_members    integer := 0;
    v_identities integer;
BEGIN
    SELECT count(*)::integer INTO v_sessions FROM sessions AS s WHERE s.user_id = p_user_id AND s.expires_at > now();
    PERFORM auth_revoke_user_sessions(p_user_id);
    -- tenant tables are row-level secured: one tenant at a time, deleted organizations included
    FOR t IN SELECT m.tenant_id FROM memberships AS m WHERE m.user_id = p_user_id
             UNION SELECT i.tenant_id FROM invitations AS i WHERE i.accepted_by = p_user_id OR i.created_by = p_user_id LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        DELETE FROM project_members AS pm WHERE pm.tenant_id = t AND pm.user_id = p_user_id;
        -- the label and the address hash of an accepted invitation name a person
        UPDATE invitations AS i SET label = '', email_hash = NULL WHERE i.tenant_id = t AND i.accepted_by = p_user_id AND (i.label <> '' OR i.email_hash IS NOT NULL);
        -- links the person handed out must not outlive the person
        UPDATE invitations AS i SET revoked_at = now() WHERE i.tenant_id = t AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        DELETE FROM memberships AS m WHERE m.tenant_id = t AND m.user_id = p_user_id;
        GET DIAGNOSTICS n = ROW_COUNT;
        v_members := v_members + n;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    DELETE FROM auth_identities AS ai WHERE ai.user_id = p_user_id;
    GET DIAGNOSTICS v_identities = ROW_COUNT;
    DELETE FROM email_verifications AS ev WHERE ev.user_id = p_user_id;
    DELETE FROM password_resets AS pr WHERE pr.user_id = p_user_id;
    UPDATE users
    SET email = 'deleted-' || p_user_id::text || '@deleted.invalid', display_name = '', password_hash = NULL,
        configured_password_hash = NULL, email_verified_at = NULL, password_changed_at = NULL, password_must_change = false,
        status = 'deleted', deleted_at = now(), updated_at = now()
    WHERE id = p_user_id;
    RETURN QUERY SELECT v_sessions, v_members, v_identities;
END
$function$
CREATE OR REPLACE FUNCTION public.auth_invitation_lookup(p_token_hash bytea)
 RETURNS TABLE(invitation_id uuid, tenant_id uuid, tenant_name text, role text, expires_at timestamp with time zone, project_id uuid, project_name text, email_bound boolean)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT i.id, i.tenant_id, t.name, i.role, i.expires_at, i.project_id, p.name, (i.email_hash IS NOT NULL)
    FROM invitations AS i
    JOIN tenants AS t ON t.id = i.tenant_id
    LEFT JOIN projects AS p ON p.tenant_id = i.tenant_id AND p.id = i.project_id
    WHERE i.token_hash = p_token_hash
      AND length(p_token_hash) = 32
      AND i.accepted_at IS NULL
      AND i.revoked_at IS NULL
      AND i.expires_at > now()
      AND t.status = 'active'
      AND t.deleted_at IS NULL
      AND (i.project_id IS NULL OR p.deleted_at IS NULL)
$function$
CREATE OR REPLACE FUNCTION public.auth_login_tenant(p_user_id uuid)
 RETURNS uuid
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT m.tenant_id
    FROM memberships AS m
    JOIN tenants AS t ON t.id = m.tenant_id
    WHERE m.user_id = p_user_id
    ORDER BY (t.deleted_at IS NULL) DESC, (t.status = 'active') DESC, m.last_used_at DESC NULLS LAST,
             (t.slug = 'default') DESC, m.created_at, m.tenant_id
    LIMIT 1
$function$
CREATE OR REPLACE FUNCTION public.auth_lookup_api_token(p_token_hash bytea)
 RETURNS TABLE(id uuid, user_id uuid, tenant_id uuid, scope text, name text, expires_at timestamp with time zone, last_used_at timestamp with time zone)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT k.id, k.user_id, k.tenant_id, k.scope, k.name, k.expires_at, k.last_used_at
    FROM api_tokens AS k
    JOIN users AS u ON u.id = k.user_id
    JOIN tenants AS t ON t.id = k.tenant_id
    WHERE k.token_hash = p_token_hash
      AND k.revoked_at IS NULL
      AND k.expires_at > now()
      AND u.status = 'active'
      AND t.status = 'active'
      AND t.deleted_at IS NULL
$function$
CREATE OR REPLACE FUNCTION public.auth_lookup_session(p_token_hash bytea)
 RETURNS TABLE(id uuid, user_id uuid, tenant_id uuid, csrf_token text, created_at timestamp with time zone, expires_at timestamp with time zone, last_seen_at timestamp with time zone)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.id, s.user_id, s.tenant_id, s.csrf_token, s.created_at, s.expires_at, s.last_seen_at
    FROM sessions AS s
    JOIN users AS u ON u.id = s.user_id
    JOIN tenants AS t ON t.id = s.tenant_id
    WHERE s.token_hash = p_token_hash
      AND s.expires_at > now()
      AND u.status = 'active'
      AND t.status = 'active'
      AND t.deleted_at IS NULL
$function$
CREATE OR REPLACE FUNCTION public.auth_revoke_user_invitations(p_user_id uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
    total  integer := 0;
BEGIN
    FOR t IN SELECT DISTINCT i.tenant_id FROM invitations AS i
             WHERE i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        UPDATE invitations AS i SET revoked_at = now()
        WHERE i.tenant_id = t AND i.created_by = p_user_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL;
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
    END LOOP;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN total;
END
$function$
CREATE OR REPLACE FUNCTION public.auth_revoke_user_sessions(p_user_id uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller text := current_setting('app.tenant_id', true);
    t      uuid;
    n      integer;
    total  integer := 0;
BEGIN
    FOR t IN SELECT s.tenant_id FROM sessions AS s WHERE s.user_id = p_user_id
             UNION SELECT k.tenant_id FROM api_tokens AS k WHERE k.user_id = p_user_id AND k.revoked_at IS NULL
             UNION SELECT g.tenant_id FROM telegram_group_codes AS g WHERE g.user_id = p_user_id LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        DELETE FROM sessions AS s WHERE s.tenant_id = t AND s.user_id = p_user_id;
        GET DIAGNOSTICS n = ROW_COUNT;
        total := total + n;
        UPDATE api_tokens AS k SET revoked_at = now() WHERE k.tenant_id = t AND k.user_id = p_user_id AND k.revoked_at IS NULL;
        DELETE FROM telegram_group_codes AS g WHERE g.tenant_id = t AND g.user_id = p_user_id;
    END LOOP;
    DELETE FROM telegram_account_codes AS c WHERE c.user_id = p_user_id;
    DELETE FROM telegram_accounts AS a WHERE a.user_id = p_user_id;
    PERFORM set_config('app.tenant_id', COALESCE(caller, ''), true);
    RETURN total;
END
$function$
CREATE OR REPLACE FUNCTION public.auth_sync_platform_admin(p_user_id uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    n integer;
    m integer;
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM users AS u
        JOIN memberships AS m ON m.user_id = u.id
        JOIN tenants AS t ON t.id = m.tenant_id
        WHERE u.id = p_user_id AND u.status = 'active' AND m.role = 'owner'
          AND t.slug = 'default' AND t.deleted_at IS NULL
    ) OR EXISTS (
        SELECT 1
        FROM memberships AS m
        JOIN tenants AS t ON t.id = m.tenant_id
        WHERE m.user_id = p_user_id AND t.slug <> 'default'
    ) THEN
        RAISE EXCEPTION 'auth_sync_platform_admin: user is not the owner of the default tenant only'
            USING ERRCODE = 'PRA01';
    END IF;
    UPDATE users AS u
    SET is_platform_admin = false, is_system_admin = false, updated_at = now()
    WHERE u.is_system_admin AND u.id <> p_user_id;
    GET DIAGNOSTICS n = ROW_COUNT;
    UPDATE users AS u
    SET is_platform_admin = true, is_system_admin = true, updated_at = now()
    WHERE u.id = p_user_id AND NOT (u.is_platform_admin AND u.is_system_admin);
    GET DIAGNOSTICS m = ROW_COUNT;
    RETURN n + m;
END
$function$
CREATE OR REPLACE FUNCTION public.auth_user_organizations(p_user_id uuid)
 RETURNS TABLE(tenant_id uuid, slug text, name text, status text, role text, joined_at timestamp with time zone)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT t.id, t.slug, t.name, t.status, m.role, m.created_at
    FROM memberships AS m
    JOIN tenants AS t ON t.id = m.tenant_id
    WHERE m.user_id = p_user_id
      AND t.deleted_at IS NULL
    ORDER BY lower(t.name), t.id
$function$
CREATE OR REPLACE FUNCTION public.claim_bot_deliveries(n integer)
 RETURNS TABLE(id uuid, tenant_id uuid, kind text, monitor_id uuid, incident_id uuid, channel_id uuid, payload jsonb, attempts integer, created_at timestamp with time zone, claim_token uuid, specula_id uuid)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH heads AS (
        -- The oldest open delivery of each subject and channel: a newer one waits for it.
        SELECT DISTINCT ON (o.monitor_id, o.specula_id, o.channel_id)
               o.id, o.tenant_id, o.channel_id, o.status, o.next_attempt_at, o.created_at
        FROM notification_deliveries AS o
        JOIN notification_channels AS c ON c.id = o.channel_id AND c.type = 'telegram_bot'
        WHERE o.status IN ('pending', 'in_progress')
        ORDER BY o.monitor_id, o.specula_id, o.channel_id, o.created_at, o.id
    ), first_of_channel AS (
        SELECT DISTINCT ON (d.channel_id) d.id, d.tenant_id, d.channel_id, d.created_at
        FROM heads AS d
        JOIN tenants AS t ON t.id = d.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
        WHERE d.status = 'pending'
          AND d.next_attempt_at <= now()
        ORDER BY d.channel_id, d.created_at, d.id
    ), eligible AS (
        SELECT f.id, f.created_at, row_number() OVER (PARTITION BY f.tenant_id ORDER BY f.created_at, f.id) AS turn
        FROM first_of_channel AS f
        WHERE NOT EXISTS (
            SELECT 1 FROM notification_deliveries AS p WHERE p.channel_id = f.channel_id AND p.status = 'in_progress'
        ) AND NOT EXISTS (
            SELECT 1 FROM notification_deliveries AS p
            WHERE p.channel_id = f.channel_id AND p.sent_at > now() - interval '3 seconds'
        ) AND NOT EXISTS (
            -- A 429 is about the channel, not about one message: the others wait too.
            SELECT 1 FROM notification_deliveries AS r
            WHERE r.channel_id = f.channel_id AND r.last_error = 'rate_limited' AND r.next_attempt_at > now()
        )
    ), picked AS (
        SELECT e.id FROM eligible AS e
        ORDER BY e.turn, e.created_at, e.id
        LIMIT least(greatest(n, 0), 100)
    ), ready AS (
        SELECT d.id
        FROM notification_deliveries AS d
        JOIN picked ON picked.id = d.id
        WHERE d.status = 'pending'
        FOR UPDATE OF d SKIP LOCKED
    )
    UPDATE notification_deliveries AS d
    SET status = 'in_progress',
        lease_until = now() + interval '2 minutes',
        claim_token = gen_random_uuid()
    FROM ready
    WHERE d.id = ready.id
    RETURNING d.id, d.tenant_id, d.kind, d.monitor_id, d.incident_id, d.channel_id, d.payload, d.attempts, d.created_at,
              d.claim_token, d.specula_id
$function$
CREATE OR REPLACE FUNCTION public.claim_deliveries(n integer)
 RETURNS TABLE(id uuid, tenant_id uuid, kind text, monitor_id uuid, incident_id uuid, channel_id uuid, payload jsonb, attempts integer, created_at timestamp with time zone, claim_token uuid, specula_id uuid)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    UPDATE notification_deliveries AS d
    SET status = CASE WHEN d.attempts + 1 >= 5 THEN 'failed' ELSE 'pending' END,
        attempts = d.attempts + 1,
        last_error = 'lease_expired',
        lease_until = NULL,
        claim_token = NULL
    WHERE d.id IN (
        SELECT e.id FROM notification_deliveries AS e
        WHERE e.status = 'in_progress' AND e.lease_until <= now()
        FOR UPDATE SKIP LOCKED
    );

    UPDATE notification_deliveries AS d
    SET status = 'failed', last_error = 'tenant_deleted'
    WHERE d.id IN (
        SELECT e.id FROM notification_deliveries AS e
        JOIN tenants AS t ON t.id = e.tenant_id
        WHERE e.status = 'pending' AND t.deleted_at IS NOT NULL
        FOR UPDATE OF e SKIP LOCKED
    );

    WITH heads AS (
        -- The oldest open delivery of each subject and channel: a newer one waits for it.
        SELECT DISTINCT ON (o.monitor_id, o.specula_id, o.channel_id)
               o.id, o.tenant_id, o.channel_id, o.status, o.next_attempt_at, o.created_at
        FROM notification_deliveries AS o
        WHERE o.status IN ('pending', 'in_progress')
          AND NOT EXISTS (SELECT 1 FROM notification_channels AS c WHERE c.id = o.channel_id AND c.type = 'telegram_bot')
        ORDER BY o.monitor_id, o.specula_id, o.channel_id, o.created_at, o.id
    ), eligible AS (
        SELECT d.id, d.created_at,
               row_number() OVER (PARTITION BY d.channel_id ORDER BY d.created_at, d.id) AS rn
        FROM heads AS d
        WHERE d.status = 'pending'
          AND d.next_attempt_at <= now()
          AND EXISTS (
              SELECT 1 FROM tenants AS t
              WHERE t.id = d.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
          )
          AND NOT EXISTS (
              SELECT 1 FROM notification_deliveries AS p
              WHERE p.channel_id = d.channel_id AND p.status = 'in_progress'
          )
          -- A 429 is about the channel, not about one message: the others wait too.
          AND NOT EXISTS (
              SELECT 1 FROM notification_deliveries AS r
              WHERE r.channel_id = d.channel_id AND r.last_error = 'rate_limited' AND r.next_attempt_at > now()
          )
    ), picked AS (
        SELECT e.id FROM eligible AS e
        WHERE e.rn <= 2
        ORDER BY e.created_at, e.id
        LIMIT least(greatest(n, 0), 100)
    ), ready AS (
        -- Locked after picking; a row another claimer took meanwhile is skipped or no longer pending.
        SELECT d.id
        FROM notification_deliveries AS d
        JOIN picked ON picked.id = d.id
        WHERE d.status = 'pending'
        FOR UPDATE OF d SKIP LOCKED
    )
    UPDATE notification_deliveries AS d
    SET status = 'in_progress',
        lease_until = now() + interval '2 minutes',
        claim_token = gen_random_uuid()
    FROM ready
    WHERE d.id = ready.id
    RETURNING d.id, d.tenant_id, d.kind, d.monitor_id, d.incident_id, d.channel_id, d.payload, d.attempts, d.created_at,
              d.claim_token, d.specula_id
$function$
CREATE OR REPLACE FUNCTION public.claim_due_monitors(n integer, p_location text)
 RETURNS TABLE(tenant_id uuid, monitor_id uuid, location_id uuid, lease_token uuid, lease_until timestamp with time zone, url text, expected_status text, failure_threshold integer, interval_seconds integer, timeout_seconds integer, next_run_at timestamp with time zone, method text, request text, monitor_type text, host text, port integer)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH due AS (
        SELECT s.monitor_id, s.location_id
        FROM monitor_location_state AS s
        JOIN monitors AS m ON m.tenant_id = s.tenant_id AND m.id = s.monitor_id
        JOIN tenants AS t ON t.id = s.tenant_id
        JOIN probe_locations AS l ON l.id = s.location_id
        WHERE l.code = p_location
          AND l.status = 'active'
          AND t.status = 'active'
          AND t.deleted_at IS NULL
          AND s.next_run_at <= now()
          AND (s.lease_token IS NULL OR s.lease_until <= now())
          AND m.type IN ('http', 'tcp')
          AND NOT m.paused
          AND m.deleted_at IS NULL
          AND (l.kind = 'platform' OR EXISTS (
                SELECT 1 FROM specula_agents AS a
                WHERE a.location_id = l.id AND a.tenant_id = s.tenant_id AND a.revoked_at IS NULL
                  AND NOT ('schedule/1' = ANY (a.capabilities))
                  AND ((m.type = 'http' AND (NOT (m.config ? 'content') OR 'http/content' = ANY (a.capabilities)))
                       OR (m.type = 'tcp' AND 'tcp' = ANY (a.capabilities)
                       AND (NOT (m.config ? 'expect') OR 'tcp/probe' = ANY (a.capabilities))))
                  AND (a.all_projects OR EXISTS (
                        SELECT 1 FROM specula_projects AS sp
                        WHERE sp.specula_id = a.id AND sp.project_id = m.project_id))))
        ORDER BY s.next_run_at
        LIMIT least(greatest(n, 0), 1000)
        FOR UPDATE OF s SKIP LOCKED
    )
    UPDATE monitor_location_state AS s
    SET lease_token = gen_random_uuid(),
        lease_until = now() + interval '30 seconds'
    FROM due, monitors AS m
    WHERE s.monitor_id = due.monitor_id AND s.location_id = due.location_id
      AND m.tenant_id = s.tenant_id AND m.id = s.monitor_id
    RETURNING s.tenant_id, s.monitor_id, s.location_id, s.lease_token, s.lease_until,
              COALESCE(m.config ->> 'url', ''), COALESCE(m.config ->> 'expectedStatus', '2xx'),
              m.failure_threshold, m.interval_seconds, m.timeout_seconds, s.next_run_at,
              COALESCE(m.config ->> 'method', 'GET'), COALESCE(m.config ->> 'request', ''),
              m.type, COALESCE(m.config ->> 'host', ''), COALESCE((m.config ->> 'port')::integer, 0)
$function$
CREATE OR REPLACE FUNCTION public.claim_mail(n integer)
 RETURNS TABLE(id uuid, kind text, payload bytea, attempts integer, claim_token uuid)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    UPDATE mail_outbox AS m
    SET status = CASE WHEN m.attempts + 1 >= 5 THEN 'failed' ELSE 'pending' END,
        attempts = m.attempts + 1,
        last_error = 'lease_expired',
        lease_until = NULL,
        claim_token = NULL,
        finished_at = CASE WHEN m.attempts + 1 >= 5 THEN now() END,
        payload = CASE WHEN m.attempts + 1 >= 5 THEN ''::bytea ELSE m.payload END
    WHERE m.id IN (
        SELECT e.id FROM mail_outbox AS e
        WHERE e.status = 'in_progress' AND e.lease_until <= now()
        FOR UPDATE SKIP LOCKED
    );

    UPDATE mail_outbox AS m
    SET status = 'failed', last_error = 'expired', finished_at = now(), payload = ''::bytea
    WHERE m.id IN (
        SELECT e.id FROM mail_outbox AS e
        WHERE e.status = 'pending' AND e.expires_at <= now()
        FOR UPDATE SKIP LOCKED
    );

    WITH ready AS (
        SELECT e.id
        FROM mail_outbox AS e
        WHERE e.status = 'pending' AND e.next_attempt_at <= now()
        ORDER BY e.created_at, e.id
        LIMIT least(greatest(n, 0), 100)
        FOR UPDATE SKIP LOCKED
    )
    UPDATE mail_outbox AS m
    SET status = 'in_progress', lease_until = now() + interval '2 minutes', claim_token = gen_random_uuid()
    FROM ready
    WHERE m.id = ready.id
    RETURNING m.id, m.kind, m.payload, m.attempts, m.claim_token
$function$
CREATE OR REPLACE FUNCTION public.claim_pages(n integer)
 RETURNS TABLE(tenant_id uuid, id uuid, claim_token uuid)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH due AS (
        SELECT p.tenant_id, p.id, p.created_at,
               row_number() OVER (PARTITION BY p.tenant_id ORDER BY p.created_at, p.id) AS turn
        FROM pages AS p
        JOIN tenants AS t ON t.id = p.tenant_id AND t.deleted_at IS NULL
        JOIN incidents AS i ON i.tenant_id = p.tenant_id AND i.id = p.incident_id
        LEFT JOIN incidents AS m ON m.tenant_id = i.tenant_id AND m.id = i.merged_into_id
        WHERE (p.state IN ('waiting', 'active') OR p.reported_state <> p.state)
          AND (p.lease_until IS NULL OR p.lease_until <= now())
          AND ((p.caller_id IS NOT NULL AND p.reported_state <> p.state AND p.report_at <= now())
               OR (p.state IN ('waiting', 'active')
                   AND (p.next_at <= now() OR t.status <> 'active'
                        OR CASE WHEN p.origin = 'automatic' THEN NOT EXISTS (SELECT 1 FROM page_open_incidents AS o WHERE o.tenant_id = p.tenant_id AND o.page_id = p.id)
                                WHEN m.id IS NOT NULL THEN m.resolved_at IS NOT NULL
                                     OR (m.acknowledged_at IS NOT NULL AND (NOT p.incident_acknowledged OR m.acknowledged_at > p.created_at))
                                ELSE i.resolved_at IS NOT NULL OR (i.acknowledged_at IS NOT NULL AND NOT p.incident_acknowledged) END)))
    ), picked AS (
        SELECT d.tenant_id, d.id FROM due AS d
        ORDER BY d.turn, d.created_at, d.id
        LIMIT least(greatest(n, 0), 100)
    ), ready AS (
        SELECT p.tenant_id, p.id
        FROM pages AS p
        JOIN picked ON picked.tenant_id = p.tenant_id AND picked.id = p.id
        WHERE p.lease_until IS NULL OR p.lease_until <= now()
        FOR UPDATE OF p SKIP LOCKED
    )
    UPDATE pages AS p
    SET claim_token = gen_random_uuid(), lease_until = now() + interval '1 minute'
    FROM ready
    WHERE p.tenant_id = ready.tenant_id AND p.id = ready.id
    RETURNING p.tenant_id, p.id, p.claim_token
$function$
CREATE OR REPLACE FUNCTION public.compute_rollups(from_hour timestamp with time zone, to_hour timestamp with time zone)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET "TimeZone" TO 'UTC'
AS $function$
DECLARE
    lo      timestamptz := date_trunc('hour', from_hour);
    hi      timestamptz := least(date_trunc('hour', to_hour), date_trunc('hour', now()));
    written integer;
BEGIN
    IF lo IS NULL OR hi IS NULL OR lo >= hi THEN
        RETURN 0;
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('proreta.compute_rollups'));
    INSERT INTO result_rollups_hourly AS r
        (tenant_id, monitor_id, location_id, hour, total, ok_count, latency_sum_ms, latency_histogram, computed_at)
    SELECT c.tenant_id, c.monitor_id, c.location_id, date_trunc('hour', c.checked_at),
           count(*), count(*) FILTER (WHERE c.ok), COALESCE(sum(c.latency_ms), 0),
           ARRAY[
               count(*) FILTER (WHERE c.latency_ms <= 10),
               count(*) FILTER (WHERE c.latency_ms > 10 AND c.latency_ms <= 25),
               count(*) FILTER (WHERE c.latency_ms > 25 AND c.latency_ms <= 50),
               count(*) FILTER (WHERE c.latency_ms > 50 AND c.latency_ms <= 100),
               count(*) FILTER (WHERE c.latency_ms > 100 AND c.latency_ms <= 250),
               count(*) FILTER (WHERE c.latency_ms > 250 AND c.latency_ms <= 500),
               count(*) FILTER (WHERE c.latency_ms > 500 AND c.latency_ms <= 1000),
               count(*) FILTER (WHERE c.latency_ms > 1000 AND c.latency_ms <= 2500),
               count(*) FILTER (WHERE c.latency_ms > 2500 AND c.latency_ms <= 5000),
               count(*) FILTER (WHERE c.latency_ms > 5000 AND c.latency_ms <= 10000),
               count(*) FILTER (WHERE c.latency_ms > 10000)
           ]::integer[],
           now()
    FROM check_results AS c
    WHERE c.checked_at >= lo AND c.checked_at < hi
    GROUP BY c.tenant_id, c.monitor_id, c.location_id, date_trunc('hour', c.checked_at)
    ON CONFLICT (monitor_id, location_id, hour) DO UPDATE
    SET total = EXCLUDED.total,
        ok_count = EXCLUDED.ok_count,
        latency_sum_ms = EXCLUDED.latency_sum_ms,
        latency_histogram = EXCLUDED.latency_histogram,
        computed_at = EXCLUDED.computed_at;
    GET DIAGNOSTICS written = ROW_COUNT;
    RETURN written;
END
$function$
CREATE OR REPLACE FUNCTION public.compute_rollups_catch_up(p_max_hours integer, p_lookback_hours integer)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET "TimeZone" TO 'UTC'
AS $function$
DECLARE
    closed_end timestamptz := date_trunc('hour', now());
    floor_hour timestamptz := date_trunc('hour', now()) - interval '7 days';
    w          timestamptz;
    lo         timestamptz;
    hi         timestamptz;
    written    integer;
BEGIN
    IF p_max_hours IS NULL OR p_max_hours NOT BETWEEN 1 AND 168
       OR p_lookback_hours IS NULL OR p_lookback_hours NOT BETWEEN 0 AND 24 THEN
        RAISE EXCEPTION 'compute_rollups_catch_up: p_max_hours must be 1..168 and p_lookback_hours 0..24'
            USING ERRCODE = '22023';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('proreta.compute_rollups'));
    SELECT s.watermark INTO w FROM rollup_state AS s WHERE s.singleton;
    IF w IS NULL THEN
        SELECT date_trunc('hour', min(c.checked_at)) INTO w
        FROM check_results AS c
        WHERE c.checked_at >= floor_hour AND c.checked_at < closed_end;
        w := COALESCE(w, closed_end);
    END IF;
    w  := least(greatest(w, floor_hour), closed_end);
    hi := least(w + make_interval(hours => p_max_hours), closed_end);
    lo := least(w, closed_end - make_interval(hours => p_lookback_hours));
    written := compute_rollups(lo, hi);
    INSERT INTO rollup_state AS s (singleton, watermark, updated_at) VALUES (true, hi, now())
    ON CONFLICT (singleton) DO UPDATE SET watermark = EXCLUDED.watermark, updated_at = EXCLUDED.updated_at;
    RETURN written;
END
$function$
CREATE OR REPLACE FUNCTION public.detach_expired_partition(p_name text)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET "TimeZone" TO 'UTC'
 SET lock_timeout TO '1s'
AS $function$
DECLARE
    lo         timestamptz;
    hi         timestamptz;
    incomplete boolean;
BEGIN
    IF p_name IS NULL OR p_name !~ '^check_results_p[0-9]{4}(0[1-9]|1[0-2])$' THEN
        RAISE EXCEPTION 'detach_expired_partition: invalid partition name' USING ERRCODE = '22023';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('proreta.ensure_partitions'));
    IF NOT EXISTS (
        SELECT 1
        FROM pg_inherits AS i
        JOIN pg_class AS c ON c.oid = i.inhrelid
        JOIN pg_namespace AS ns ON ns.oid = c.relnamespace AND ns.nspname = 'public'
        WHERE i.inhparent = 'public.check_results'::regclass
          AND c.relname = p_name
          AND c.relowner = (SELECT oid FROM pg_roles WHERE rolname = current_user)
    ) THEN
        RETURN false;
    END IF;
    lo := make_timestamptz(substr(p_name, 16, 4)::integer, substr(p_name, 20, 2)::integer, 1, 0, 0, 0, 'UTC');
    hi := lo + interval '1 month';
    IF hi >= now() - interval '30 days' OR lo = date_trunc('month', now()) THEN
        RETURN false;
    END IF;
    IF EXISTS (SELECT 1 FROM rollup_dirty_hours WHERE hour >= lo AND hour < hi) THEN
        RETURN false;
    END IF;
    -- Every raw row of the partition must be in a rollup. A rollup hour counts the raw rows it
    -- saw and never more than exist (raw rows are not deleted before the partition), so equal
    -- totals mean every hour matches. Two scalar aggregates instead of a group by over the whole
    -- partition (one row per monitor, location and hour).
    SELECT (SELECT count(*) FROM check_results WHERE checked_at >= lo AND checked_at < hi)
        IS DISTINCT FROM
           (SELECT COALESCE(sum(total), 0) FROM result_rollups_hourly WHERE hour >= lo AND hour < hi)
    INTO incomplete;
    IF incomplete THEN
        RETURN false;
    END IF;
    EXECUTE format('ALTER TABLE check_results DETACH PARTITION %I', p_name);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.drop_detached_partition(p_name text)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET "TimeZone" TO 'UTC'
 SET lock_timeout TO '5s'
AS $function$
DECLARE
    lo timestamptz;
BEGIN
    IF p_name IS NULL OR p_name !~ '^check_results_p[0-9]{4}(0[1-9]|1[0-2])$' THEN
        RAISE EXCEPTION 'drop_detached_partition: invalid partition name' USING ERRCODE = '22023';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('proreta.ensure_partitions'));
    lo := make_timestamptz(substr(p_name, 16, 4)::integer, substr(p_name, 20, 2)::integer, 1, 0, 0, 0, 'UTC');
    IF lo + interval '1 month' >= now() - interval '30 days' OR lo = date_trunc('month', now()) THEN
        RETURN false;
    END IF;
    IF NOT EXISTS (
        SELECT 1
        FROM pg_class AS c
        JOIN pg_namespace AS ns ON ns.oid = c.relnamespace AND ns.nspname = 'public'
        WHERE c.relname = p_name
          AND c.relkind = 'r'
          AND NOT c.relispartition
          AND c.relowner = (SELECT oid FROM pg_roles WHERE rolname = current_user)
    ) THEN
        RETURN false;
    END IF;
    EXECUTE format('DROP TABLE %I', p_name);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.due_page_plans(n integer)
 RETURNS TABLE(tenant_id uuid, schedule_id uuid)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT l.tenant_id, l.schedule_id
    FROM page_plans AS l
    WHERE l.due_at <= now()
      AND NOT EXISTS (SELECT 1 FROM pages AS p WHERE p.tenant_id = l.tenant_id AND p.schedule_id = l.schedule_id
                      AND p.origin = 'automatic' AND p.state IN ('waiting', 'active'))
      AND NOT EXISTS (SELECT 1 FROM pages AS p WHERE p.tenant_id = l.tenant_id AND p.incident_id = l.incident_id
                      AND p.origin = 'manual' AND p.state IN ('waiting', 'active'))
    GROUP BY l.tenant_id, l.schedule_id
    ORDER BY min(l.due_at)
    LIMIT least(greatest(n, 0), 100)
$function$
CREATE OR REPLACE FUNCTION public.email_settings_drop_requirement()
 RETURNS trigger
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    NEW.require_verified_email := false;
    RETURN NEW;
END
$function$
CREATE OR REPLACE FUNCTION public.email_settings_features()
 RETURNS TABLE(enabled boolean, send_invitations boolean, send_email_verification boolean, allow_password_reset boolean)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.host <> '' AND s.tested_version IS NOT DISTINCT FROM s.connection_version,
           s.send_invitations, s.send_email_verification, s.allow_password_reset
    FROM email_settings AS s
$function$
CREATE OR REPLACE FUNCTION public.email_settings_for_jobs()
 RETURNS TABLE(host text, port integer, tls text, from_header text, username text, password_sealed bytea, connection_version uuid)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.host, s.port, s.tls, s.from_header, s.username, s.password_sealed, s.connection_version
    FROM email_settings AS s
    WHERE s.host <> ''
$function$
CREATE OR REPLACE FUNCTION public.email_settings_record_test(p_version uuid, p_ok boolean, p_error text, p_code integer)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    UPDATE email_settings AS s
    SET test_finished_at = now(),
        test_ok = p_ok,
        test_error = CASE WHEN p_ok THEN NULL ELSE left(COALESCE(p_error, 'other'), 40) END,
        test_error_code = CASE WHEN p_ok OR COALESCE(p_code, 0) = 0 THEN NULL ELSE p_code END,
        tested_version = CASE WHEN p_ok THEN p_version ELSE s.tested_version END,
        tested_at = CASE WHEN p_ok THEN now() ELSE s.tested_at END
    WHERE s.connection_version = p_version AND s.host <> '' AND s.test_requested_at IS NOT NULL;
    RETURN FOUND;
END
$function$
CREATE OR REPLACE FUNCTION public.email_settings_require_verified()
 RETURNS boolean
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.require_verified_email FROM email_settings AS s
$function$
CREATE OR REPLACE FUNCTION public.email_settings_test_state(s email_settings)
 RETURNS text
 LANGUAGE sql
 STABLE
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT CASE
        WHEN s.test_requested_at IS NULL THEN 'none'
        WHEN s.test_finished_at IS NOT NULL AND s.test_ok THEN 'succeeded'
        WHEN s.test_finished_at IS NOT NULL THEN 'failed'
        WHEN s.test_requested_at > now() - interval '3 minutes' THEN 'pending'
        ELSE 'failed'
    END
$function$
CREATE OR REPLACE FUNCTION public.enqueue_incident_reminders(p_limit integer)
 RETURNS integer
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT pg_advisory_xact_lock(hashtext('proreta.enqueue_incident_reminders'));

    WITH due AS (
        SELECT i.tenant_id, i.id AS incident_id, i.monitor_id, i.started_at, c.id AS channel_id, m.name AS monitor_name
        FROM incidents AS i
        JOIN tenants AS t ON t.id = i.tenant_id
        JOIN monitors AS m ON m.tenant_id = i.tenant_id AND m.id = i.monitor_id
        JOIN notification_channels AS c ON c.tenant_id = i.tenant_id
        WHERE i.resolved_at IS NULL AND i.merged_into_id IS NULL AND i.acknowledged_at IS NULL
          AND t.status = 'active' AND t.deleted_at IS NULL
          AND m.notifications_enabled AND NOT m.paused AND m.deleted_at IS NULL
          AND c.deleted_at IS NULL AND c.status = 'active' AND c.reminder_minutes > 0
          AND 'down' = ANY (c.events)
          AND (
              (EXISTS (SELECT 1 FROM monitor_channels AS mc
                       WHERE mc.tenant_id = i.tenant_id AND mc.monitor_id = m.id AND mc.channel_id = c.id)
               AND (c.project_id IS NULL OR c.project_id = m.project_id))
              OR (NOT EXISTS (SELECT 1 FROM monitor_channels AS mc
                              JOIN notification_channels AS c2 ON c2.tenant_id = mc.tenant_id AND c2.id = mc.channel_id
                              WHERE mc.tenant_id = i.tenant_id AND mc.monitor_id = m.id
                                AND (c2.project_id IS NULL OR c2.project_id = m.project_id))
                  AND c.project_id = m.project_id)
          )
          AND EXISTS (SELECT 1 FROM notification_deliveries AS d
                      WHERE d.incident_id = i.id AND d.channel_id = c.id AND d.kind = 'opened' AND d.status <> 'failed')
          AND (SELECT max(d.created_at) FROM notification_deliveries AS d
               WHERE d.incident_id = i.id AND d.channel_id = c.id AND d.kind IN ('opened', 'reminder'))
              <= now() - make_interval(mins => c.reminder_minutes)
          -- A message still waits: more reminders would only pile up behind it.
          AND NOT EXISTS (SELECT 1 FROM notification_deliveries AS d
                          WHERE d.incident_id = i.id AND d.channel_id = c.id AND d.status IN ('pending', 'in_progress'))
        ORDER BY i.started_at, i.id, c.id
        LIMIT least(greatest(p_limit, 0), 1000)
    ),
    queued AS (
        INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, incident_id, channel_id, payload)
        SELECT uuidv7_now(),
               due.tenant_id, 'reminder', due.monitor_id, due.incident_id, due.channel_id,
               jsonb_build_object(
                   'monitorId', due.monitor_id,
                   'monitorName', due.monitor_name,
                   'incidentId', due.incident_id,
                   'startedAt', due.started_at,
                   'durationSeconds', greatest(floor(extract(epoch FROM now() - due.started_at)), 0)::bigint
               )
        FROM due
        RETURNING 1
    )
    SELECT count(*)::integer FROM queued
$function$
CREATE OR REPLACE FUNCTION public.ensure_partitions()
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET "TimeZone" TO 'UTC'
 SET lock_timeout TO '5s'
AS $function$
DECLARE
    first_month timestamptz := date_trunc('month', now());
    lo          timestamptz;
    hi          timestamptz;
    part        text;
    created     integer := 0;
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('proreta.ensure_partitions'));
    FOR i IN 0..2 LOOP
        lo := first_month + make_interval(months => i);
        hi := first_month + make_interval(months => i + 1);
        part := 'check_results_p' || to_char(lo, 'YYYYMM');
        CONTINUE WHEN to_regclass('public.' || quote_ident(part)) IS NOT NULL;
        EXECUTE format('CREATE TABLE %I PARTITION OF check_results FOR VALUES FROM (%L) TO (%L)', part, lo, hi);
        EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', part);
        EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY', part);
        EXECUTE format($p$CREATE POLICY tenant_isolation ON %I
            USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
            WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)$p$, part);
        EXECUTE format('REVOKE ALL ON %I FROM proreta_api, proreta_worker', part);
        EXECUTE format('GRANT SELECT ON %I TO proreta_api', part);
        EXECUTE format('GRANT SELECT, INSERT ON %I TO proreta_worker', part);
        created := created + 1;
    END LOOP;
    RETURN created;
END
$function$
CREATE OR REPLACE FUNCTION public.fail_deleted_channel_deliveries(p_channel_id uuid)
 RETURNS integer
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH failed AS (
        UPDATE notification_deliveries AS d
        SET status = 'failed', last_error = 'channel_deleted'
        WHERE d.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
          AND d.channel_id = p_channel_id
          AND d.status = 'pending'
          AND EXISTS (
              SELECT 1 FROM notification_channels AS c
              WHERE c.tenant_id = d.tenant_id AND c.id = p_channel_id AND c.deleted_at IS NOT NULL
          )
        RETURNING 1
    )
    SELECT count(*)::integer FROM failed
$function$
CREATE OR REPLACE FUNCTION public.finish_delivery(p_id uuid, p_token uuid, p_status text, p_error text, p_retry_at timestamp with time zone)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_expired boolean;
BEGIN
    IF p_status IS NULL OR p_status NOT IN ('sent', 'failed', 'pending', 'throttled') THEN
        RAISE EXCEPTION 'finish_delivery: invalid status' USING ERRCODE = '22023';
    END IF;
    IF p_status IN ('pending', 'throttled') AND p_retry_at IS NULL THEN
        RAISE EXCEPTION 'finish_delivery: retry_at is required for pending' USING ERRCODE = '22023';
    END IF;
    -- The next reminder follows a failed one. Any other message is the only one of its kind.
    SELECT d.created_at < now() - CASE WHEN d.kind = 'reminder' THEN interval '1 hour' ELSE interval '24 hours' END
    INTO v_expired FROM notification_deliveries AS d WHERE d.id = p_id;
    UPDATE notification_deliveries AS d
    SET status = CASE
            WHEN p_status = 'throttled' THEN CASE WHEN v_expired THEN 'failed' ELSE 'pending' END
            ELSE p_status
        END,
        attempts = d.attempts + CASE WHEN p_status = 'throttled' AND NOT v_expired THEN 0 ELSE 1 END,
        lease_until = NULL,
        claim_token = NULL,
        last_error = CASE WHEN p_status = 'sent' THEN NULL ELSE left(p_error, 500) END,
        sent_at = CASE WHEN p_status = 'sent' THEN now() END,
        next_attempt_at = CASE WHEN p_status IN ('pending', 'throttled') THEN p_retry_at ELSE d.next_attempt_at END
    WHERE d.id = p_id AND d.status = 'in_progress' AND d.claim_token = p_token;
    RETURN FOUND;
END
$function$
CREATE OR REPLACE FUNCTION public.finish_mail(p_id uuid, p_token uuid, p_status text, p_error text, p_retry_at timestamp with time zone)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    IF p_status IS NULL OR p_status NOT IN ('sent', 'failed', 'pending') THEN
        RAISE EXCEPTION 'finish_mail: invalid status' USING ERRCODE = '22023';
    END IF;
    IF p_status = 'pending' AND p_retry_at IS NULL THEN
        RAISE EXCEPTION 'finish_mail: retry_at is required for pending' USING ERRCODE = '22023';
    END IF;
    UPDATE mail_outbox AS m
    SET status = p_status,
        attempts = m.attempts + 1,
        lease_until = NULL,
        claim_token = NULL,
        last_error = CASE WHEN p_status = 'sent' THEN NULL ELSE left(p_error, 500) END,
        finished_at = CASE WHEN p_status = 'pending' THEN NULL ELSE now() END,
        payload = CASE WHEN p_status = 'pending' THEN m.payload ELSE ''::bytea END,
        next_attempt_at = CASE WHEN p_status = 'pending' THEN p_retry_at ELSE m.next_attempt_at END
    WHERE m.id = p_id AND m.status = 'in_progress' AND m.claim_token = p_token;
    RETURN FOUND;
END
$function$
CREATE OR REPLACE FUNCTION public.heartbeat_ping(p_token_hash bytea)
 RETURNS TABLE(tenant_id uuid, monitor_id uuid, recorded boolean)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    v_tenant  uuid;
    v_monitor uuid;
BEGIN
    IF p_token_hash IS NULL OR length(p_token_hash) <> 32 THEN
        RETURN;
    END IF;
    PERFORM 1 FROM heartbeat_tokens AS h WHERE h.token_hash = p_token_hash FOR UPDATE;
    UPDATE heartbeat_tokens AS h
    SET last_ping_at = greatest(h.last_ping_at, clock_timestamp())
    FROM monitors AS m, tenants AS t
    WHERE h.token_hash = p_token_hash
      AND m.tenant_id = h.tenant_id AND m.id = h.monitor_id
      AND NOT m.paused AND m.deleted_at IS NULL
      AND t.id = h.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
    RETURNING h.tenant_id, h.monitor_id INTO v_tenant, v_monitor;
    IF FOUND THEN
        RETURN QUERY SELECT v_tenant, v_monitor, true;
        RETURN;
    END IF;
    RETURN QUERY
        SELECT h.tenant_id, h.monitor_id, false
        FROM heartbeat_tokens AS h
        WHERE h.token_hash = p_token_hash;
END
$function$
CREATE OR REPLACE FUNCTION public.incident_delete(p_incident_id uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    v_ids uuid[];
    n integer;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'incident_delete: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    SELECT array_agg(i.id) INTO v_ids FROM incidents AS i
    WHERE i.tenant_id = v_tenant AND (i.id = p_incident_id OR i.merged_into_id = p_incident_id);
    IF v_ids IS NULL OR NOT (p_incident_id = ANY (v_ids)) THEN
        RETURN 0;
    END IF;
    IF EXISTS (SELECT 1 FROM incidents AS i WHERE i.tenant_id = v_tenant AND i.id = ANY (v_ids) AND i.resolved_at IS NULL) THEN
        RETURN -1;
    END IF;
    DELETE FROM notification_deliveries WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    UPDATE monitor_state SET current_incident_id = NULL WHERE tenant_id = v_tenant AND current_incident_id = ANY (v_ids);
    UPDATE security_findings SET incident_id = NULL WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_followups WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_access WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_approvals WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_deadlines WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_monitors WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_projects WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_status_pages WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_status_page_exclusions WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM incident_tags WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    DELETE FROM postmortems WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    PERFORM set_config('proreta.incident_events_change', 'purge', true);
    DELETE FROM incident_events WHERE tenant_id = v_tenant AND incident_id = ANY (v_ids);
    PERFORM set_config('proreta.incident_events_change', '', true);
    DELETE FROM incidents WHERE tenant_id = v_tenant AND id = ANY (v_ids);
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END
$function$
CREATE OR REPLACE FUNCTION public.incident_event_redact(p_event_id uuid, p_actor uuid)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    n integer;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'incident_event_redact: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    PERFORM set_config('proreta.incident_events_change', 'redact', true);
    UPDATE incident_events AS e SET body = '', data = '{}'::jsonb, redacted_at = now(), redacted_by = p_actor
    WHERE e.tenant_id = v_tenant AND e.id = p_event_id AND e.redacted_at IS NULL
      AND e.kind = ANY (ARRAY['status_changed', 'update_posted', 'note_added', 'evidence_added']);
    GET DIAGNOSTICS n = ROW_COUNT;
    PERFORM set_config('proreta.incident_events_change', '', true);
    RETURN n = 1;
END
$function$
CREATE OR REPLACE FUNCTION public.incident_events_append_only()
 RETURNS trigger
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_mode text := current_setting('proreta.incident_events_change', true);
BEGIN
    IF TG_OP = 'DELETE' AND v_mode = 'purge' THEN
        RETURN OLD;
    END IF;
    IF TG_OP = 'UPDATE' THEN
        IF v_mode = 'erase' AND NEW.actor_user_id IS NULL AND NEW.actor_label = ''
           AND ROW(NEW.id, NEW.tenant_id, NEW.incident_id, NEW.at, NEW.kind, NEW.audience, NEW.body, NEW.data, NEW.redacted_at, NEW.redacted_by)
               IS NOT DISTINCT FROM ROW(OLD.id, OLD.tenant_id, OLD.incident_id, OLD.at, OLD.kind, OLD.audience, OLD.body, OLD.data, OLD.redacted_at, OLD.redacted_by) THEN
            RETURN NEW;
        END IF;
        IF v_mode = 'redact' AND OLD.redacted_at IS NULL AND NEW.redacted_at IS NOT NULL
           AND ROW(NEW.id, NEW.tenant_id, NEW.incident_id, NEW.at, NEW.kind, NEW.audience, NEW.actor_user_id, NEW.actor_label)
               IS NOT DISTINCT FROM ROW(OLD.id, OLD.tenant_id, OLD.incident_id, OLD.at, OLD.kind, OLD.audience, OLD.actor_user_id, OLD.actor_label) THEN
            RETURN NEW;
        END IF;
    END IF;
    RAISE EXCEPTION 'incident_events is append-only' USING ERRCODE = 'PRI01';
END
$function$
CREATE OR REPLACE FUNCTION public.incident_events_erase_user()
 RETURNS trigger
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_prev text := current_setting('app.tenant_id', true);
    t uuid;
BEGIN
    PERFORM set_config('proreta.incident_events_change', 'erase', true);
    FOR t IN SELECT tn.id FROM tenants AS tn LOOP
        PERFORM set_config('app.tenant_id', t::text, true);
        UPDATE incident_events AS e SET actor_user_id = NULL, actor_label = ''
        WHERE e.tenant_id = t AND e.actor_user_id = NEW.id;
    END LOOP;
    PERFORM set_config('proreta.incident_events_change', '', true);
    PERFORM set_config('app.tenant_id', COALESCE(v_prev, ''), true);
    RETURN NULL;
END
$function$
CREATE OR REPLACE FUNCTION public.incidents_sync()
 RETURNS trigger
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.specula_id IS NOT NULL THEN
            NEW.source := 'specula';
        ELSIF NEW.monitor_id IS NOT NULL THEN
            NEW.source := 'monitor';
        END IF;
    ELSE
        NEW.version := OLD.version + 1;
        NEW.updated_at := now();
    END IF;
    IF NEW.resolved_at IS NOT NULL THEN
        NEW.status := 'resolved';
    END IF;
    RETURN NEW;
END
$function$
CREATE OR REPLACE FUNCTION public.list_droppable_partitions()
 RETURNS TABLE(name text, detached boolean)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET "TimeZone" TO 'UTC'
AS $function$
    SELECT c.relname::text, NOT c.relispartition
    FROM pg_class AS c
    JOIN pg_namespace AS ns ON ns.oid = c.relnamespace AND ns.nspname = 'public'
    WHERE c.relkind = 'r'
      AND c.relname ~ '^check_results_p[0-9]{4}(0[1-9]|1[0-2])$'
      AND c.relowner = (SELECT oid FROM pg_roles WHERE rolname = current_user)
      AND (NOT c.relispartition
           OR EXISTS (SELECT 1 FROM pg_inherits AS i WHERE i.inhrelid = c.oid AND i.inhparent = 'public.check_results'::regclass))
      AND make_timestamptz(substr(c.relname, 16, 4)::integer, substr(c.relname, 20, 2)::integer, 1, 0, 0, 0, 'UTC')
          + interval '1 month' < now() - interval '30 days'
      AND make_timestamptz(substr(c.relname, 16, 4)::integer, substr(c.relname, 20, 2)::integer, 1, 0, 0, 0, 'UTC')
          <> date_trunc('month', now())
    ORDER BY 1
$function$
CREATE OR REPLACE FUNCTION public.list_due_heartbeats(n integer)
 RETURNS TABLE(tenant_id uuid, monitor_id uuid)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT h.tenant_id, h.monitor_id
    FROM heartbeat_tokens AS h
    JOIN monitors AS m ON m.tenant_id = h.tenant_id AND m.id = h.monitor_id
    JOIN tenants AS t ON t.id = h.tenant_id
    CROSS JOIN LATERAL (
        SELECT greatest(h.waiting_since, coalesce(h.last_ping_at, h.waiting_since))
               + make_interval(secs => m.interval_seconds
                   + CASE WHEN m.type = 'heartbeat' THEN (m.config ->> 'graceSeconds')::numeric::integer ELSE 0 END) AS deadline
    ) AS d
    WHERE m.type = 'heartbeat'
      AND NOT m.paused
      AND m.deleted_at IS NULL
      AND t.status = 'active'
      AND t.deleted_at IS NULL
      AND ((h.last_ping_at IS NOT NULL AND (h.applied_ping_at IS NULL OR h.last_ping_at > h.applied_ping_at))
           OR (d.deadline < now() AND (h.missed_deadline IS NULL OR h.missed_deadline < d.deadline)))
    ORDER BY d.deadline, h.monitor_id
    LIMIT least(greatest(n, 0), 1000)
$function$
CREATE OR REPLACE FUNCTION public.mail_pending()
 RETURNS bigint
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT count(*) FROM mail_outbox WHERE status = 'pending'
$function$
CREATE OR REPLACE FUNCTION public.monitor_location_state_epoch_sync()
 RETURNS trigger
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    IF TG_OP = 'INSERT' THEN
        PERFORM specula_epoch_open(NEW.tenant_id, NEW.monitor_id, NEW.location_id);
    ELSE
        PERFORM specula_epoch_close(OLD.tenant_id, OLD.monitor_id, OLD.location_id);
    END IF;
    RETURN NULL;
END
$function$
CREATE OR REPLACE FUNCTION public.monitor_set_location(p_monitor_id uuid, p_location_id uuid)
 RETURNS text
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    mon_project   uuid;
    mon_paused    boolean;
    loc_kind      text;
BEGIN
    IF caller_tenant IS NULL THEN
        RAISE EXCEPTION 'monitor_set_location: app.tenant_id is not set' USING ERRCODE = 'insufficient_privilege';
    END IF;
    SELECT project_id, paused INTO mon_project, mon_paused FROM monitors
    WHERE tenant_id = caller_tenant AND id = p_monitor_id AND deleted_at IS NULL AND type IN ('http', 'tcp');
    IF mon_project IS NULL THEN
        RETURN 'no_monitor';
    END IF;
    SELECT kind INTO loc_kind FROM probe_locations WHERE id = p_location_id AND status = 'active';
    IF loc_kind IS NULL THEN
        RETURN 'bad_location';
    END IF;
    IF loc_kind = 'agent' AND NOT EXISTS (
        SELECT 1 FROM specula_agents AS a
        WHERE a.tenant_id = caller_tenant AND a.location_id = p_location_id AND a.revoked_at IS NULL
          AND (a.all_projects OR EXISTS (
                SELECT 1 FROM specula_projects AS sp WHERE sp.specula_id = a.id AND sp.project_id = mon_project)))
    THEN
        RETURN 'bad_location';
    END IF;
    DELETE FROM monitor_location_state
    WHERE tenant_id = caller_tenant AND monitor_id = p_monitor_id AND location_id <> p_location_id;
    INSERT INTO monitor_locations (tenant_id, monitor_id, location_id)
    VALUES (caller_tenant, p_monitor_id, p_location_id) ON CONFLICT DO NOTHING;
    INSERT INTO monitor_location_state (tenant_id, monitor_id, location_id, next_run_at)
    VALUES (caller_tenant, p_monitor_id, p_location_id,
            CASE WHEN mon_paused THEN 'infinity'::timestamptz ELSE now() + random() * interval '30 seconds' END)
    ON CONFLICT DO NOTHING;
    RETURN 'ok';
END
$function$
CREATE OR REPLACE FUNCTION public.monitors_epoch_sync()
 RETURNS trigger
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    loc uuid;
BEGIN
    FOR loc IN SELECT s.location_id FROM monitor_location_state AS s
               WHERE s.tenant_id = NEW.tenant_id AND s.monitor_id = NEW.id
    LOOP
        IF NEW.paused OR NEW.deleted_at IS NOT NULL THEN
            PERFORM specula_epoch_close(NEW.tenant_id, NEW.id, loc);
        ELSE
            IF NEW.config IS DISTINCT FROM OLD.config OR NEW.type IS DISTINCT FROM OLD.type
               OR NEW.interval_seconds IS DISTINCT FROM OLD.interval_seconds
               OR NEW.timeout_seconds IS DISTINCT FROM OLD.timeout_seconds THEN
                PERFORM specula_epoch_close(NEW.tenant_id, NEW.id, loc);
            END IF;
            PERFORM specula_epoch_open(NEW.tenant_id, NEW.id, loc);
        END IF;
    END LOOP;
    RETURN NULL;
END
$function$
CREATE OR REPLACE FUNCTION public.org_delete_tenant(p_actor uuid, p_audit_id uuid, p_ip inet)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant  uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    v_slug    text;
    v_deleted timestamptz;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'org_delete_tenant: no tenant in the transaction' USING ERRCODE = 'PRO02';
    END IF;
    SELECT t.slug, t.deleted_at INTO v_slug, v_deleted FROM tenants AS t WHERE t.id = v_tenant FOR UPDATE;
    IF NOT FOUND OR v_deleted IS NOT NULL THEN
        RETURN false;
    END IF;
    IF NOT EXISTS (
        SELECT 1 FROM memberships AS m JOIN users AS u ON u.id = m.user_id
        WHERE m.tenant_id = v_tenant AND m.user_id = p_actor AND m.role = 'owner' AND u.status = 'active'
    ) THEN
        RAISE EXCEPTION 'org_delete_tenant: actor is not an owner' USING ERRCODE = 'PRO02';
    END IF;
    IF v_slug = 'default' THEN
        RAISE EXCEPTION 'org_delete_tenant: the default tenant cannot be deleted' USING ERRCODE = 'PRO01';
    END IF;
    UPDATE tenants SET deleted_at = now(), status = 'suspended', updated_at = now() WHERE id = v_tenant;
    INSERT INTO audit_log (id, tenant_id, actor_user_id, action, entity_type, entity_id, metadata, ip)
    VALUES (p_audit_id, v_tenant, p_actor, 'organization.deleted', 'organization', v_tenant::text, '{}'::jsonb, p_ip);
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.outbox_pending()
 RETURNS bigint
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT count(*) FROM notification_deliveries WHERE status = 'pending'
$function$
CREATE OR REPLACE FUNCTION public.page_contact(p_user uuid)
 RETURNS TABLE(name text, member boolean, chat_id bigint, bot_id bigint)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT u.display_name, m.user_id IS NOT NULL, a.telegram_user_id, a.bot_id
    FROM users AS u
    LEFT JOIN memberships AS m ON m.user_id = u.id AND u.status = 'active'
         AND m.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
    LEFT JOIN telegram_accounts AS a ON a.user_id = m.user_id AND NOT u.password_must_change
    WHERE u.id = p_user
      AND (m.user_id IS NOT NULL
           OR EXISTS (SELECT 1 FROM pages AS p WHERE p.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
                      AND (p.person_id = p_user OR p.caller_id = p_user)))
$function$
CREATE OR REPLACE FUNCTION public.pages_keep_without_incident()
 RETURNS trigger
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    UPDATE pages AS p SET incident_id = o.incident_id
    FROM (SELECT DISTINCT ON (l.page_id) l.page_id, l.incident_id
          FROM page_incidents AS l
          JOIN incidents AS i ON i.tenant_id = l.tenant_id AND i.id = l.incident_id
          WHERE l.tenant_id = OLD.tenant_id AND l.incident_id <> OLD.id
            AND l.page_id IN (SELECT x.id FROM pages AS x WHERE x.tenant_id = OLD.tenant_id AND x.incident_id = OLD.id AND x.origin = 'automatic')
          ORDER BY l.page_id, i.resolved_at IS NOT NULL, l.incident_id) AS o
    WHERE p.tenant_id = OLD.tenant_id AND p.id = o.page_id;
    UPDATE telegram_messages AS m SET incident_id = p.incident_id
    FROM pages AS p
    WHERE m.tenant_id = OLD.tenant_id AND m.incident_id = OLD.id AND p.tenant_id = m.tenant_id AND p.id = m.page_id AND p.incident_id <> OLD.id;
    RETURN OLD;
END
$function$
CREATE OR REPLACE FUNCTION public.plan_limits_valid(l jsonb)
 RETURNS boolean
 LANGUAGE sql
 IMMUTABLE
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT jsonb_typeof(l) = 'object'
        AND (SELECT count(*) FROM jsonb_object_keys(l)) = 8
        AND NOT EXISTS (
            SELECT 1
            FROM unnest(ARRAY['max_monitors', 'max_heartbeats', 'max_channels', 'max_members', 'max_projects', 'max_status_pages', 'max_agents', 'max_status_page_domains']) AS k
            WHERE jsonb_typeof(l -> k) IS DISTINCT FROM 'number'
               OR CASE WHEN (l ->> k) ~ '^(0|[1-9][0-9]{0,9})$' THEN (l ->> k)::bigint > 2147483647 ELSE true END
        )
$function$
CREATE OR REPLACE FUNCTION public.platform_registration_override()
 RETURNS boolean
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.registration_enabled FROM platform_settings AS s
$function$
CREATE OR REPLACE FUNCTION public.platform_retention_overrides()
 RETURNS TABLE(delivery_days integer, rollup_months integer)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.delivery_retention_days, s.rollup_retention_months FROM platform_settings AS s
$function$
CREATE OR REPLACE FUNCTION public.purge_email_verifications()
 RETURNS integer
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH gone AS (
        DELETE FROM email_verifications AS v
        WHERE v.token_hash IN (
            SELECT e.token_hash FROM email_verifications AS e
            WHERE e.expires_at < now() - interval '1 day'
            ORDER BY e.expires_at
            LIMIT 1000
            FOR UPDATE SKIP LOCKED
        )
        RETURNING 1
    )
    SELECT count(*)::integer FROM gone
$function$
CREATE OR REPLACE FUNCTION public.purge_expired_sessions()
 RETURNS integer
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH gone AS (
        DELETE FROM sessions AS s
        WHERE s.id IN (
            SELECT e.id FROM sessions AS e
            WHERE e.expires_at < now()
            ORDER BY e.expires_at
            LIMIT 1000
        )
        RETURNING 1
    )
    SELECT count(*)::integer FROM gone
$function$
CREATE OR REPLACE FUNCTION public.purge_mail_outbox(p_keep interval)
 RETURNS integer
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH gone AS (
        DELETE FROM mail_outbox AS m
        WHERE m.id IN (
            SELECT e.id FROM mail_outbox AS e
            WHERE e.finished_at IS NOT NULL AND e.finished_at < now() - p_keep
            ORDER BY e.finished_at
            LIMIT 1000
            FOR UPDATE SKIP LOCKED
        )
        RETURNING 1
    )
    SELECT count(*)::integer FROM gone
$function$
CREATE OR REPLACE FUNCTION public.purge_notification_deliveries(p_days integer)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_n integer;
BEGIN
    IF p_days IS NULL OR p_days < 7 THEN
        RAISE EXCEPTION 'purge: delivery retention below the minimum' USING ERRCODE = '22023';
    END IF;
    WITH gone AS (
        DELETE FROM notification_deliveries AS d
        WHERE d.id IN (
            SELECT e.id FROM notification_deliveries AS e
            WHERE e.status IN ('sent', 'failed') AND e.created_at < now() - make_interval(days => p_days)
              -- the opened row of a running automatic incident routes its reminders and its recovered message
              AND NOT EXISTS (SELECT 1 FROM incidents AS i WHERE i.tenant_id = e.tenant_id AND i.id = e.incident_id AND i.resolved_at IS NULL
                              AND i.source = ANY (ARRAY['monitor', 'specula']))
            ORDER BY e.created_at
            LIMIT 1000
            FOR UPDATE SKIP LOCKED
        )
        RETURNING 1
    )
    SELECT count(*)::integer INTO v_n FROM gone;
    RETURN v_n;
END
$function$
CREATE OR REPLACE FUNCTION public.purge_password_resets()
 RETURNS integer
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH gone AS (
        DELETE FROM password_resets AS r
        WHERE r.token_hash IN (
            SELECT e.token_hash FROM password_resets AS e
            WHERE e.expires_at < now() - interval '1 day'
            ORDER BY e.expires_at
            LIMIT 1000
            FOR UPDATE SKIP LOCKED
        )
        RETURNING 1
    )
    SELECT count(*)::integer FROM gone
$function$
CREATE OR REPLACE FUNCTION public.purge_result_rollups(p_months integer)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_n integer;
BEGIN
    IF p_months IS NULL OR p_months < 4 THEN
        RAISE EXCEPTION 'purge: rollup retention below the minimum' USING ERRCODE = '22023';
    END IF;
    WITH gone AS (
        DELETE FROM result_rollups_hourly AS r
        WHERE r.ctid IN (
            SELECT e.ctid FROM result_rollups_hourly AS e
            WHERE e.hour < now() - make_interval(months => p_months)
            ORDER BY e.hour
            LIMIT 1000
            FOR UPDATE SKIP LOCKED
        )
        RETURNING 1
    )
    SELECT count(*)::integer INTO v_n FROM gone;
    RETURN v_n;
END
$function$
CREATE OR REPLACE FUNCTION public.purge_specula_slot_losses(p_days integer)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_n integer;
BEGIN
    IF p_days IS NULL OR p_days < 1 THEN
        RAISE EXCEPTION 'purge: slot loss retention below the minimum' USING ERRCODE = '22023';
    END IF;
    WITH gone AS (
        DELETE FROM specula_slot_losses AS l
        WHERE l.ctid IN (
            SELECT e.ctid FROM specula_slot_losses AS e
            WHERE e.hour < now() - make_interval(days => p_days)
            ORDER BY e.hour
            LIMIT 1000
            FOR UPDATE SKIP LOCKED
        )
        RETURNING 1
    )
    SELECT count(*)::integer INTO v_n FROM gone;
    RETURN v_n;
END
$function$
CREATE OR REPLACE FUNCTION public.reset_monitor_runtime(p_monitor_id uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    n             integer;
BEGIN
    IF caller_tenant IS NULL THEN
        RAISE EXCEPTION 'reset_monitor_runtime: app.tenant_id is not set' USING ERRCODE = 'insufficient_privilege';
    END IF;
    UPDATE monitor_location_state AS s
    SET status = 'unknown',
        consecutive_failures = 0,
        lease_token = NULL,
        lease_until = NULL,
        next_run_at = CASE WHEN m.type IN ('http', 'tcp') AND NOT m.paused AND m.deleted_at IS NULL
                           THEN now() + random() * interval '30 seconds'
                           ELSE 'infinity'::timestamptz END
    FROM monitors AS m
    WHERE m.tenant_id = caller_tenant AND m.id = p_monitor_id
      AND s.tenant_id = m.tenant_id AND s.monitor_id = m.id;
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END
$function$
CREATE OR REPLACE FUNCTION public.rollup_drain_dirty(p_max integer)
 RETURNS TABLE(processed integer, remaining bigint)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
 SET "TimeZone" TO 'UTC'
AS $function$
DECLARE
    r    record;
    done integer := 0;
BEGIN
    IF p_max IS NULL OR p_max NOT BETWEEN 1 AND 48 THEN
        RAISE EXCEPTION 'rollup_drain_dirty: p_max must be 1..48' USING ERRCODE = '22023';
    END IF;
    PERFORM pg_advisory_xact_lock(hashtext('proreta.compute_rollups'));
    FOR r IN SELECT d.hour, d.seq FROM rollup_dirty_hours AS d ORDER BY d.hour LIMIT p_max LOOP
        PERFORM compute_rollups(r.hour, r.hour + interval '1 hour');
        DELETE FROM rollup_dirty_hours AS d WHERE d.hour = r.hour AND d.seq = r.seq;
        done := done + 1;
    END LOOP;
    RETURN QUERY SELECT done, (SELECT count(*) FROM rollup_dirty_hours);
END
$function$
CREATE OR REPLACE FUNCTION public.rollup_mark_dirty(p_hour timestamp with time zone)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    h      timestamptz;
    closed timestamptz := date_trunc('hour', now(), 'UTC');
BEGIN
    IF p_hour IS NULL THEN
        RETURN false;
    END IF;
    h := date_trunc('hour', p_hour, 'UTC');
    IF h >= closed OR h < closed - interval '7 days' THEN
        RETURN false;
    END IF;
    INSERT INTO rollup_dirty_hours AS d (hour, seq) VALUES (h, nextval('rollup_dirty_seq'))
    ON CONFLICT (hour) DO UPDATE SET seq = nextval('rollup_dirty_seq'), marked_at = now();
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.specula_authenticate(p_token_hash bytea)
 RETURNS TABLE(specula_id uuid, tenant_id uuid, location_id uuid, location_code text)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    RETURN QUERY
    WITH hit AS (
        SELECT a.id, a.tenant_id, a.location_id, l.code
        FROM specula_agents AS a
        JOIN tenants AS t ON t.id = a.tenant_id
        JOIN probe_locations AS l ON l.id = a.location_id
        WHERE a.token_hash = p_token_hash
          AND a.revoked_at IS NULL
          AND t.status = 'active' AND t.deleted_at IS NULL
          AND l.status = 'active'
    ), seen AS (
        UPDATE specula_agents AS a SET last_seen_at = now()
        FROM hit
        WHERE a.tenant_id = hit.tenant_id AND a.id = hit.id
          AND (a.last_seen_at IS NULL OR a.last_seen_at < now() - interval '10 seconds')
    )
    SELECT hit.id, hit.tenant_id, hit.location_id, hit.code FROM hit;
END
$function$
CREATE OR REPLACE FUNCTION public.specula_create(p_id uuid, p_name text, p_token_hash bytea, p_all_projects boolean, p_project_ids uuid[], p_actor uuid)
 RETURNS void
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    loc           uuid := p_id;
    project       uuid;
BEGIN
    IF caller_tenant IS NULL THEN
        RAISE EXCEPTION 'specula_create: app.tenant_id is not set' USING ERRCODE = 'insufficient_privilege';
    END IF;
    -- probe_locations is shared by all organizations: the customer's name stays in specula_agents (RLS)
    INSERT INTO probe_locations (id, code, name, provider, region, kind)
    VALUES (loc, 'specula-' || replace(p_id::text, '-', ''), 'specula-' || replace(p_id::text, '-', ''), 'customer', 'private-network', 'agent');
    INSERT INTO specula_agents (tenant_id, id, name, token_hash, all_projects, location_id, created_by)
    VALUES (caller_tenant, p_id, p_name, p_token_hash, p_all_projects, loc, p_actor);
    IF NOT p_all_projects THEN
        FOREACH project IN ARRAY COALESCE(p_project_ids, '{}') LOOP
            INSERT INTO specula_projects (tenant_id, specula_id, project_id) VALUES (caller_tenant, p_id, project)
            ON CONFLICT DO NOTHING;
        END LOOP;
    END IF;
END
$function$
CREATE OR REPLACE FUNCTION public.specula_delivery_context(p_specula_id uuid, p_channel_id uuid)
 RETURNS TABLE(routed boolean, organization_name text)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT (c.project_id IS NULL OR s.all_projects
            OR EXISTS (SELECT 1 FROM specula_projects AS sp
                       WHERE sp.specula_id = s.id AND sp.project_id = c.project_id)),
           t.name
    FROM specula_agents AS s
    JOIN tenants AS t ON t.id = s.tenant_id
    JOIN notification_channels AS c ON c.tenant_id = s.tenant_id AND c.id = p_channel_id
    WHERE s.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid AND s.id = p_specula_id
$function$
CREATE OR REPLACE FUNCTION public.specula_epoch_close(p_tenant uuid, p_monitor uuid, p_location uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    n integer;
BEGIN
    UPDATE monitor_schedule_epochs SET active_until = now()
    WHERE tenant_id = p_tenant AND monitor_id = p_monitor AND location_id = p_location AND active_until IS NULL;
    GET DIAGNOSTICS n = ROW_COUNT;
    RETURN n;
END
$function$
CREATE OR REPLACE FUNCTION public.specula_epoch_open(p_tenant uuid, p_monitor uuid, p_location uuid)
 RETURNS integer
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    ival   integer;
    cur    integer;
    nxt    integer;
    start  bigint := ceil(extract(epoch FROM now()))::bigint;
    phase  bigint;
BEGIN
    SELECT m.interval_seconds INTO ival
    FROM monitors AS m
    JOIN probe_locations AS l ON l.id = p_location AND l.kind = 'agent'
    WHERE m.tenant_id = p_tenant AND m.id = p_monitor
      AND m.type IN ('http', 'tcp') AND NOT m.paused AND m.deleted_at IS NULL;
    IF ival IS NULL THEN
        RETURN NULL;
    END IF;
    SELECT e.epoch INTO cur FROM monitor_schedule_epochs AS e
    WHERE e.monitor_id = p_monitor AND e.location_id = p_location AND e.active_until IS NULL;
    IF cur IS NOT NULL THEN
        RETURN cur;
    END IF;
    SELECT COALESCE(max(e.epoch), 0) + 1 INTO nxt FROM monitor_schedule_epochs AS e
    WHERE e.monitor_id = p_monitor AND e.location_id = p_location;
    phase := ((('x' || encode(substring(sha256(convert_to(p_monitor::text || p_location::text, 'UTF8')) FROM 1 FOR 8), 'hex'))::bit(64)::bigint)
              % ival + ival) % ival;
    INSERT INTO monitor_schedule_epochs (tenant_id, monitor_id, location_id, epoch, anchor, interval_seconds, active_from)
    VALUES (p_tenant, p_monitor, p_location, nxt, start + phase, ival, now());
    RETURN nxt;
END
$function$
CREATE OR REPLACE FUNCTION public.specula_has_capability(p_tenant uuid, p_specula uuid, p_capability text)
 RETURNS boolean
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT EXISTS (
        SELECT 1 FROM specula_agents AS a
        WHERE a.tenant_id = p_tenant AND a.id = p_specula AND a.revoked_at IS NULL
          AND p_capability = ANY (a.capabilities))
$function$
CREATE OR REPLACE FUNCTION public.specula_has_project(p_tenant uuid, p_specula uuid, p_project uuid)
 RETURNS boolean
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT EXISTS (
        SELECT 1 FROM specula_agents AS a
        WHERE a.tenant_id = p_tenant AND a.id = p_specula AND a.revoked_at IS NULL
          AND (a.all_projects OR EXISTS (
                SELECT 1 FROM specula_projects AS sp WHERE sp.specula_id = a.id AND sp.project_id = p_project)))
$function$
CREATE OR REPLACE FUNCTION public.specula_hello(p_specula_id uuid, p_version text, p_hostname text, p_capabilities text[], p_instance_id text, p_schedule_issued_at timestamp with time zone, p_buffer_depth integer, p_oldest_unsent_at timestamp with time zone, p_buffer_degraded boolean, p_clock_offset_ms bigint)
 RETURNS TABLE(found boolean, duplicate boolean)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH old AS (
        SELECT id,
               (instance_id IS NOT NULL AND left(p_instance_id, 64) IS NOT NULL
                AND instance_id <> left(p_instance_id, 64)
                AND last_hello_at > now() - interval '3 minutes') AS dup
        FROM specula_agents
        WHERE id = p_specula_id AND revoked_at IS NULL
        FOR UPDATE
    ), u AS (
        UPDATE specula_agents AS a SET
            version = left(p_version, 64),
            hostname = left(p_hostname, 253),
            capabilities = coalesce(p_capabilities, '{}'),
            instance_id = left(p_instance_id, 64),
            slot_counters = CASE WHEN a.instance_id IS NOT DISTINCT FROM left(p_instance_id, 64) THEN a.slot_counters END,
            schedule_issued_at = p_schedule_issued_at,
            buffer_depth = p_buffer_depth,
            oldest_unsent_at = p_oldest_unsent_at,
            buffer_degraded = coalesce(p_buffer_degraded, false),
            clock_offset_ms = p_clock_offset_ms,
            last_hello_at = now(),
            duplicate_instance_at = CASE WHEN old.dup THEN now() ELSE a.duplicate_instance_at END,
            last_seen_at = now()
        FROM old
        WHERE a.id = old.id
        RETURNING old.dup
    )
    SELECT EXISTS (SELECT 1 FROM u), coalesce((SELECT bool_or(dup) FROM u), false)
$function$
CREATE OR REPLACE FUNCTION public.specula_mark_unreachable(p_after interval DEFAULT '00:03:00'::interval)
 RETURNS integer
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH gone AS (
        SELECT a.location_id
        FROM specula_agents AS a
        WHERE a.revoked_at IS NOT NULL OR a.last_seen_at < now() - p_after
    ), flagged AS (
        UPDATE monitor_location_state AS s
        SET status = 'unknown', consecutive_failures = 0
        FROM (
            SELECT ls.monitor_id, ls.location_id
            FROM monitor_location_state AS ls
            JOIN gone ON gone.location_id = ls.location_id
            UNION
            -- An executor that was downgraded no longer gets the monitor: its last status is old.
            SELECT ls.monitor_id, ls.location_id
            FROM specula_agents AS a
            JOIN monitor_location_state AS ls ON ls.location_id = a.location_id
            JOIN monitors AS m ON m.tenant_id = ls.tenant_id AND m.id = ls.monitor_id
            WHERE a.last_seen_at IS NOT NULL AND ls.status <> 'unknown'
              AND ((m.type = 'http' AND m.config ? 'content' AND NOT ('http/content' = ANY (a.capabilities)))
                   OR (m.type = 'tcp' AND (NOT ('tcp' = ANY (a.capabilities))
                       OR (m.config ? 'expect' AND NOT ('tcp/probe' = ANY (a.capabilities))))))
            UNION
            -- A project that lost access to the Specula no longer gets checks there: its last status is old.
            SELECT ls.monitor_id, ls.location_id
            FROM specula_agents AS a
            JOIN monitor_location_state AS ls ON ls.location_id = a.location_id
            JOIN monitors AS m ON m.tenant_id = ls.tenant_id AND m.id = ls.monitor_id
            WHERE NOT a.all_projects AND ls.status <> 'unknown'
              AND NOT EXISTS (SELECT 1 FROM specula_projects AS sp WHERE sp.specula_id = a.id AND sp.project_id = m.project_id)
        ) AS stale
        WHERE s.monitor_id = stale.monitor_id AND s.location_id = stale.location_id AND s.status <> 'unknown'
        RETURNING s.tenant_id, s.monitor_id
    ), changed AS (
        UPDATE monitor_state AS m
        SET status = 'unknown', status_changed_at = now()
        FROM flagged
        WHERE m.tenant_id = flagged.tenant_id AND m.monitor_id = flagged.monitor_id AND m.status <> 'unknown'
        RETURNING 1
    )
    SELECT count(*)::integer FROM changed
$function$
CREATE OR REPLACE FUNCTION public.specula_record_slot_losses(p_specula_id uuid, p_counters jsonb)
 RETURNS TABLE(kind text, reason text, delta bigint)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    a specula_agents%ROWTYPE;
BEGIN
    -- Called right after specula_hello in the same transaction, which has the row locked and has
    -- already cleared slot_counters when the instance id changed: what is stored belongs to this process.
    SELECT * INTO a FROM specula_agents AS s WHERE s.id = p_specula_id AND s.revoked_at IS NULL FOR UPDATE;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    -- Defence in depth behind the gateway: only whole numbers in 0..1e15 count; anything else is ignored
    -- (and not stored), so a bad value never fails the hello. One hello adds at most 1e7 per reason and a
    -- stored sum saturates at 1e15, so neither a restart loop nor a huge counter can overflow bigint.
    RETURN QUERY
    WITH m AS (
        SELECT * FROM (VALUES ('missed', 'busy'), ('missed', 'late'), ('missed', 'scheduleExpired'),
                     ('dropped', 'bufferSize'), ('dropped', 'bufferAge'), ('dropped', 'rejected'),
                     ('dropped', 'superseded'), ('dropped', 'tooOld'), ('dropped', 'unreadable')) AS x(kind, reason)
    ), good AS (
        SELECT m.kind, m.reason, (p_counters -> m.reason)::numeric::bigint AS v
        FROM m
        WHERE jsonb_typeof(p_counters -> m.reason) = 'number'
          AND CASE WHEN jsonb_typeof(p_counters -> m.reason) = 'number'
                   THEN (p_counters -> m.reason)::numeric = trunc((p_counters -> m.reason)::numeric)
                        AND (p_counters -> m.reason)::numeric BETWEEN 0 AND 1000000000000000
                   ELSE false END
    ), d AS (
        SELECT m.kind, m.reason,
               LEAST(CASE WHEN o.v IS NOT NULL AND c.v >= o.v THEN c.v - o.v ELSE c.v END, 10000000) AS delta
        FROM m
        CROSS JOIN LATERAL (SELECT coalesce((SELECT g.v FROM good AS g WHERE g.reason = m.reason), 0) AS v) AS c
        CROSS JOIN LATERAL (SELECT (a.slot_counters ->> m.reason)::bigint AS v) AS o
    ), ins AS (
        INSERT INTO specula_slot_losses AS l (tenant_id, specula_id, hour, kind, reason, count)
        SELECT a.tenant_id, a.id, date_trunc('hour', now(), 'UTC'), d.kind, d.reason, d.delta FROM d WHERE d.delta > 0
        ON CONFLICT (tenant_id, specula_id, hour, kind, reason)
        DO UPDATE SET count = LEAST(l.count + excluded.count, 1000000000000000), updated_at = now()
        RETURNING 1
    ), upd AS (
        UPDATE specula_agents AS s SET slot_counters = (SELECT coalesce(jsonb_object_agg(g.reason, g.v), '{}'::jsonb) FROM good AS g)
        WHERE s.id = a.id RETURNING 1
    )
    SELECT d.kind, d.reason, d.delta FROM d WHERE d.delta > 0;
END
$function$
CREATE OR REPLACE FUNCTION public.specula_revoke(p_id uuid)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    caller_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    loc           uuid;
BEGIN
    IF caller_tenant IS NULL THEN
        RAISE EXCEPTION 'specula_revoke: app.tenant_id is not set' USING ERRCODE = 'insufficient_privilege';
    END IF;
    UPDATE specula_agents SET revoked_at = now(), updated_at = now()
    WHERE tenant_id = caller_tenant AND id = p_id AND revoked_at IS NULL
    RETURNING location_id INTO loc;
    IF loc IS NULL THEN
        RETURN false;
    END IF;
    UPDATE probe_locations SET status = 'disabled' WHERE id = loc;
    RETURN true;
END
$function$
CREATE OR REPLACE FUNCTION public.specula_schedule(p_tenant uuid, p_specula uuid)
 RETURNS TABLE(monitor_id uuid, epoch integer, anchor bigint, interval_seconds integer, timeout_seconds integer, monitor_type text, url text, expected_status text, method text, request text, host text, port integer)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT e.monitor_id, e.epoch, e.anchor, e.interval_seconds, m.timeout_seconds, m.type,
           COALESCE(m.config ->> 'url', ''), COALESCE(m.config ->> 'expectedStatus', '2xx'),
           COALESCE(m.config ->> 'method', 'GET'), COALESCE(m.config ->> 'request', ''),
           COALESCE(m.config ->> 'host', ''), COALESCE((m.config ->> 'port')::integer, 0)
    FROM specula_agents AS a
    JOIN tenants AS t ON t.id = a.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
    JOIN probe_locations AS l ON l.id = a.location_id AND l.status = 'active'
    JOIN monitor_schedule_epochs AS e ON e.tenant_id = a.tenant_id AND e.location_id = a.location_id AND e.active_until IS NULL
    JOIN monitors AS m ON m.tenant_id = e.tenant_id AND m.id = e.monitor_id
    WHERE a.tenant_id = p_tenant AND a.id = p_specula AND a.revoked_at IS NULL
      AND m.type IN ('http', 'tcp') AND NOT m.paused AND m.deleted_at IS NULL
      -- A monitor with a rule about the answer goes only to an executor that can check it: an older
      -- one would report a plain connect, or a matching status, as a pass.
      AND (m.type = 'http' OR NOT (m.config ? 'expect') OR 'tcp/probe' = ANY (a.capabilities))
      AND (m.type = 'tcp' OR NOT (m.config ? 'content') OR 'http/content' = ANY (a.capabilities))
      AND (a.all_projects OR EXISTS (
            SELECT 1 FROM specula_projects AS sp WHERE sp.specula_id = a.id AND sp.project_id = m.project_id))
    ORDER BY e.monitor_id
    LIMIT 5001
$function$
CREATE OR REPLACE FUNCTION public.specula_status_counts(p_after interval DEFAULT '00:03:00'::interval)
 RETURNS TABLE(status text, n bigint)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT CASE WHEN revoked_at IS NOT NULL THEN 'revoked'
                WHEN last_seen_at IS NULL THEN 'pending'
                WHEN last_seen_at < now() - p_after THEN 'offline'
                ELSE 'online' END AS status,
           count(*) AS n
    FROM specula_agents
    GROUP BY 1
$function$
CREATE OR REPLACE FUNCTION public.specula_sync_offline(p_after interval DEFAULT '00:03:00'::interval)
 RETURNS TABLE(opened integer, resolved integer)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    a record;
    v_id uuid;
    v_started timestamptz;
    v_count integer;
    v_now timestamptz := now();
BEGIN
    opened := 0;
    resolved := 0;
    PERFORM pg_advisory_xact_lock(hashtext('proreta.specula_sync_offline'));

    FOR a IN
        SELECT s.tenant_id, s.id, s.name, s.all_projects, s.location_id
        FROM specula_agents AS s
        JOIN tenants AS t ON t.id = s.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
        WHERE s.revoked_at IS NULL AND s.last_seen_at < v_now - p_after
          AND NOT EXISTS (SELECT 1 FROM incidents AS i WHERE i.specula_id = s.id AND i.resolved_at IS NULL)
        ORDER BY s.id
    LOOP
        v_id := uuidv7_now();
        INSERT INTO incidents (id, tenant_id, specula_id, started_at, reason)
        VALUES (v_id, a.tenant_id, a.id, v_now, 'agent_offline');
        INSERT INTO incident_monitors (tenant_id, incident_id, monitor_id)
        SELECT a.tenant_id, v_id, m.id
        FROM monitor_locations AS ml
        JOIN monitors AS m ON m.tenant_id = ml.tenant_id AND m.id = ml.monitor_id AND m.deleted_at IS NULL
        WHERE ml.tenant_id = a.tenant_id AND ml.location_id = a.location_id;
        GET DIAGNOSTICS v_count = ROW_COUNT;
        INSERT INTO notification_deliveries (id, tenant_id, kind, specula_id, incident_id, channel_id, payload)
        SELECT uuidv7_now(), a.tenant_id, 'agent_offline', a.id, v_id, c.id,
               jsonb_build_object('speculaId', a.id, 'speculaName', a.name, 'incidentId', v_id,
                                  'reason', 'agent_offline', 'startedAt', v_now, 'monitorCount', v_count)
        FROM notification_channels AS c
        WHERE c.tenant_id = a.tenant_id AND c.deleted_at IS NULL AND c.status = 'active'
          AND 'agent_offline' = ANY (c.events)
          AND (c.project_id IS NULL OR a.all_projects
               OR EXISTS (SELECT 1 FROM specula_projects AS sp
                          WHERE sp.specula_id = a.id AND sp.project_id = c.project_id));
        opened := opened + 1;
    END LOOP;

    FOR a IN
        SELECT s.tenant_id, s.id, s.name, s.all_projects, i.id AS incident_id, i.started_at,
               s.revoked_at IS NOT NULL AS revoked
        FROM incidents AS i
        JOIN specula_agents AS s ON s.tenant_id = i.tenant_id AND s.id = i.specula_id
        WHERE i.resolved_at IS NULL
          AND (s.revoked_at IS NOT NULL OR s.last_seen_at >= v_now - p_after)
        ORDER BY i.id
    LOOP
        v_started := a.started_at;
        UPDATE incidents SET resolved_at = greatest(v_now, v_started),
                             resolve_reason = CASE WHEN a.revoked THEN 'revoked' ELSE 'recovered' END
        WHERE tenant_id = a.tenant_id AND id = a.incident_id;
        IF NOT a.revoked THEN
            INSERT INTO notification_deliveries (id, tenant_id, kind, specula_id, incident_id, channel_id, payload)
            SELECT uuidv7_now(), a.tenant_id, 'agent_online', a.id, a.incident_id, c.id,
                   jsonb_build_object('speculaId', a.id, 'speculaName', a.name, 'incidentId', a.incident_id,
                                      'reason', 'agent_offline', 'startedAt', v_started, 'resolvedAt', v_now,
                                      'durationSeconds', greatest(floor(extract(epoch FROM v_now - v_started)), 0)::bigint)
            FROM notification_channels AS c
            WHERE c.tenant_id = a.tenant_id AND c.deleted_at IS NULL AND c.status = 'active'
              AND 'agent_online' = ANY (c.events)
              AND (c.project_id IS NULL OR a.all_projects
                   OR EXISTS (SELECT 1 FROM specula_projects AS sp
                              WHERE sp.specula_id = a.id AND sp.project_id = c.project_id));
        END IF;
        resolved := resolved + 1;
    END LOOP;
    RETURN NEXT;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_domain_allowed(p_host text)
 RETURNS boolean
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT EXISTS (
        SELECT 1
        FROM status_page_domains AS d
        JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
        JOIN tenants AS t ON t.id = d.tenant_id
        WHERE d.host = p_host
          AND d.state IN ('verified', 'active') AND d.disabled_at IS NULL AND d.released_at IS NULL
          AND p.deleted_at IS NULL AND NOT p.members_only
          AND t.status = 'active' AND t.deleted_at IS NULL)
$function$
CREATE OR REPLACE FUNCTION public.status_page_domain_counts()
 RETURNS TABLE(state text, n bigint)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.state, count(d.id)
    FROM unnest(ARRAY['pending', 'verified', 'active', 'failed']) AS s(state)
    LEFT JOIN status_page_domains AS d ON d.state = s.state AND d.released_at IS NULL
    GROUP BY s.state
    ORDER BY s.state
$function$
CREATE OR REPLACE FUNCTION public.status_page_domain_held_by_other(p_host text)
 RETURNS boolean
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT EXISTS (
        SELECT 1 FROM status_page_domains AS d
        WHERE d.host = p_host AND d.state IN ('verified', 'active') AND d.released_at IS NULL
          AND d.tenant_id IS DISTINCT FROM NULLIF(current_setting('app.tenant_id', true), '')::uuid)
$function$
CREATE OR REPLACE FUNCTION public.status_page_domain_lookup(p_host text)
 RETURNS TABLE(slug text)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT p.slug
    FROM status_page_domains AS d
    JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
    JOIN tenants AS t ON t.id = d.tenant_id
    WHERE d.host = p_host
      AND d.state IN ('verified', 'active') AND d.disabled_at IS NULL AND d.released_at IS NULL
      AND p.published AND p.deleted_at IS NULL AND NOT p.members_only
      AND t.status = 'active' AND t.deleted_at IS NULL
$function$
CREATE OR REPLACE FUNCTION public.status_page_domain_record_check(p_tenant uuid, p_id uuid, p_txt text, p_cname text, p_error text)
 RETURNS TABLE(state text, events text[])
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    v_ctx      text := NULLIF(current_setting('app.tenant_id', true), '');
    d          status_page_domains%ROWTYPE;
    v_state    text;
    v_proof    timestamptz;
    v_failures integer;
    v_verified timestamptz;
    v_released timestamptz;
    v_events   text[] := '{}';
    v_any      boolean := p_txt = 'present' OR p_cname = 'present';
BEGIN
    IF p_txt IS NULL OR p_cname IS NULL OR p_txt NOT IN ('present', 'missing', 'unknown') OR p_cname NOT IN ('present', 'missing', 'unknown')
       OR (p_error IS NOT NULL AND p_error NOT IN ('txt-missing', 'txt-mismatch', 'cname-missing', 'cname-wrong', 'dns-error')) THEN
        RAISE EXCEPTION 'status page domain: invalid check result' USING ERRCODE = 'PRD01';
    END IF;
    -- the worker works across tenants; the api only inside its own tenant transaction
    IF (v_ctx IS NULL AND session_user = 'proreta_api') OR (v_ctx IS NOT NULL AND v_ctx <> p_tenant::text) THEN
        RAISE EXCEPTION 'status page domain: wrong tenant' USING ERRCODE = 'PRD02';
    END IF;
    SELECT * INTO d FROM status_page_domains AS x WHERE x.tenant_id = p_tenant AND x.id = p_id AND x.released_at IS NULL FOR UPDATE;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'status page domain: not found' USING ERRCODE = 'PRD03';
    END IF;
    v_state := d.state;
    v_proof := d.last_proof_at;
    v_failures := d.check_failures;
    v_verified := d.verified_at;

    IF d.state = 'pending' THEN
        IF p_txt = 'present' THEN
            v_state := 'verified';
            v_proof := now();
            v_failures := 0;
            v_verified := coalesce(d.verified_at, now());
            v_events := ARRAY['verified'];
            IF p_cname = 'present' THEN
                v_state := 'active';
                v_events := array_append(v_events, 'activated');
            END IF;
        ELSIF p_txt = 'missing' AND now() - d.created_at >= interval '7 days' THEN
            v_released := now();
            v_events := ARRAY['expired'];
        END IF;
    ELSIF d.state IN ('verified', 'active') THEN
        IF v_any THEN
            v_proof := now();
            v_failures := 0;
            IF d.state = 'verified' AND p_cname = 'present' THEN
                v_state := 'active';
                v_events := ARRAY['activated'];
            END IF;
        ELSIF p_txt = 'missing' AND p_cname = 'missing' THEN
            v_failures := d.check_failures + 1;
            IF v_failures >= 3 AND now() - coalesce(d.last_proof_at, d.created_at) >= interval '7 days' THEN
                v_state := 'failed';
                v_events := ARRAY['failed'];
            END IF;
        END IF;
    ELSIF d.state = 'failed' AND p_txt = 'present' THEN
        v_state := 'verified';
        v_proof := now();
        v_failures := 0;
        v_events := ARRAY['recovered'];
    END IF;

    UPDATE status_page_domains AS x
    SET state = v_state, last_proof_at = v_proof, check_failures = v_failures, verified_at = v_verified,
        last_checked_at = now(), last_error = p_error, updated_at = now(),
        released_at = v_released, is_primary = x.is_primary AND v_released IS NULL
    WHERE x.tenant_id = p_tenant AND x.id = p_id;
    RETURN QUERY SELECT v_state, v_events;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_domain_takeover(p_host text, p_claimant uuid, p_dns_tokens text[])
 RETURNS TABLE(granted boolean, previous_tenant_id uuid, previous_page_id uuid)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
DECLARE
    v_ctx    uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
    v_tokens text[] := coalesce(p_dns_tokens, '{}');
    c        status_page_domains%ROWTYPE;
    h        status_page_domains%ROWTYPE;
BEGIN
    IF v_ctx IS NULL THEN
        RAISE EXCEPTION 'status page domain: no tenant' USING ERRCODE = 'PRD02';
    END IF;
    SELECT * INTO c FROM status_page_domains AS x
    WHERE x.tenant_id = v_ctx AND x.id = p_claimant AND x.host = p_host AND x.released_at IS NULL AND x.state IN ('pending', 'failed');
    IF NOT FOUND THEN
        RAISE EXCEPTION 'status page domain: not found' USING ERRCODE = 'PRD03';
    END IF;
    IF NOT (c.token = ANY (v_tokens)) THEN
        RETURN QUERY SELECT false, NULL::uuid, NULL::uuid;
        RETURN;
    END IF;
    SELECT * INTO h FROM status_page_domains AS x
    WHERE x.host = p_host AND x.state IN ('verified', 'active') AND x.released_at IS NULL AND x.tenant_id <> v_ctx
    FOR UPDATE;
    IF NOT FOUND THEN
        RETURN QUERY SELECT true, NULL::uuid, NULL::uuid;
        RETURN;
    END IF;
    IF h.token = ANY (v_tokens) THEN
        RETURN QUERY SELECT false, NULL::uuid, NULL::uuid;
        RETURN;
    END IF;
    UPDATE status_page_domains AS x SET released_at = now(), is_primary = false, updated_at = now()
    WHERE x.tenant_id = h.tenant_id AND x.id = h.id;
    RETURN QUERY SELECT true, h.tenant_id, h.page_id;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_domains_due(p_limit integer)
 RETURNS TABLE(tenant_id uuid, id uuid, page_id uuid, host text, token text, state text, created_at timestamp with time zone, last_proof_at timestamp with time zone, check_failures integer)
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    RETURN QUERY
    SELECT d.tenant_id, d.id, d.page_id, d.host, d.token, d.state, d.created_at, d.last_proof_at, d.check_failures
    FROM status_page_domains AS d
    JOIN tenants AS t ON t.id = d.tenant_id
    WHERE d.released_at IS NULL
      AND t.status = 'active' AND t.deleted_at IS NULL
      AND (d.last_checked_at IS NULL OR d.last_checked_at <= now() - CASE
              WHEN d.state = 'pending' AND d.created_at > now() - interval '24 hours' THEN interval '10 minutes'
              WHEN d.state = 'pending' THEN interval '1 hour'
              ELSE interval '6 hours' END)
    ORDER BY d.last_checked_at NULLS FIRST, d.id
    LIMIT greatest(1, least(coalesce(p_limit, 1), 1000))
    FOR UPDATE OF d SKIP LOCKED;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_domains_export(p_all boolean)
 RETURNS TABLE(host text, state text, is_primary boolean, disabled boolean, tenant_slug text, page_slug text, verified_at timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
#variable_conflict use_column
BEGIN
    -- Only the operator path (proretactl on a plain api-role connection, no tenant) may read every
    -- tenant's domains; a request inside a tenant transaction or any other role is refused.
    IF session_user <> 'proreta_api' OR NULLIF(current_setting('app.tenant_id', true), '') IS NOT NULL THEN
        RAISE EXCEPTION 'status page domain: export outside the operator path' USING ERRCODE = 'PRD04';
    END IF;
    RETURN QUERY
    SELECT d.host, d.state, d.is_primary, d.disabled_at IS NOT NULL, t.slug, p.slug, d.verified_at
    FROM status_page_domains AS d
    JOIN status_pages AS p ON p.tenant_id = d.tenant_id AND p.id = d.page_id
    JOIN tenants AS t ON t.id = d.tenant_id
    WHERE d.released_at IS NULL
      AND (COALESCE(p_all, false)
           OR (d.state IN ('verified', 'active') AND d.disabled_at IS NULL
               AND p.deleted_at IS NULL AND t.status = 'active' AND t.deleted_at IS NULL))
    ORDER BY d.host, d.id;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_incident_impacts(p_page_id uuid)
 RETURNS TABLE(incident_id uuid, impact text)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incident_impacts: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT sp.incident_id, sp.impact
    FROM incident_status_pages AS sp
    JOIN incidents AS i ON i.tenant_id = sp.tenant_id AND i.id = sp.incident_id
    WHERE sp.tenant_id = v_tenant AND sp.status_page_id = p_page_id
      AND i.source = ANY (ARRAY['manual', 'security']) AND i.public_title IS NOT NULL AND i.visibility = 'tenant';
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_incident_recoveries(p_incident_ids uuid[])
 RETURNS TABLE(incident_id uuid, up_from timestamp with time zone, up_until timestamp with time zone)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incident_recoveries: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT p.incident_id, p.previous, p.at
    FROM (
        SELECT e.incident_id, e.kind, e.at, e.id,
               lag(e.at) OVER (PARTITION BY e.incident_id ORDER BY e.id) AS previous
        FROM incident_events AS e
        WHERE e.tenant_id = v_tenant AND e.incident_id = ANY (p_incident_ids) AND e.kind IN ('resolved', 'reopened')
    ) AS p
    WHERE p.kind = 'reopened' AND p.previous < p.at
    ORDER BY p.incident_id, p.at, p.id;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_incident_updates(p_page_id uuid, p_since timestamp with time zone)
 RETURNS TABLE(incident_id uuid, at timestamp with time zone, status text, body text)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incident_updates: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT u.incident_id, u.at, u.status, u.body
    FROM (
        SELECT e.incident_id, e.at, e.id, COALESCE(e.data ->> 'to', '') AS status, e.body,
               row_number() OVER (PARTITION BY e.incident_id ORDER BY e.at DESC, e.id DESC) AS n
        FROM incident_status_pages AS sp
        JOIN incidents AS i ON i.tenant_id = sp.tenant_id AND i.id = sp.incident_id
        JOIN incident_events AS e ON e.tenant_id = i.tenant_id AND e.incident_id = i.id
        WHERE sp.tenant_id = v_tenant AND sp.status_page_id = p_page_id
          AND i.source = ANY (ARRAY['manual', 'security']) AND i.public_title IS NOT NULL AND i.visibility = 'tenant'
          AND (i.resolved_at IS NULL OR i.resolved_at >= p_since)
          AND e.audience = 'public' AND e.redacted_at IS NULL AND e.body <> ''
          AND e.kind = ANY (ARRAY['update_posted', 'status_changed'])
    ) AS u
    WHERE u.n <= 50
    ORDER BY u.incident_id, u.at DESC, u.id DESC;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_incidents(p_page_id uuid, p_since timestamp with time zone)
 RETURNS TABLE(incident_id uuid, public_title text, status text, started_at timestamp with time zone, resolved_at timestamp with time zone, monitor_ids uuid[], postmortem text)
 LANGUAGE plpgsql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_tenant uuid := NULLIF(current_setting('app.tenant_id', true), '')::uuid;
BEGIN
    IF v_tenant IS NULL THEN
        RAISE EXCEPTION 'status_page_incidents: app.tenant_id is not set' USING ERRCODE = 'PRI02';
    END IF;
    RETURN QUERY
    SELECT i.id, i.public_title, i.status, i.started_at, i.resolved_at,
           COALESCE((SELECT array_agg(im.monitor_id ORDER BY im.monitor_id) FROM incident_monitors AS im
                     WHERE im.tenant_id = i.tenant_id AND im.incident_id = i.id), '{}'::uuid[]),
           (SELECT pm.public_body_md FROM postmortems AS pm
            WHERE pm.tenant_id = i.tenant_id AND pm.incident_id = i.id AND pm.status = 'published' AND pm.public_body_md <> '')
    FROM incident_status_pages AS sp
    JOIN incidents AS i ON i.tenant_id = sp.tenant_id AND i.id = sp.incident_id
    WHERE sp.tenant_id = v_tenant AND sp.status_page_id = p_page_id
      AND i.source = ANY (ARRAY['manual', 'security']) AND i.public_title IS NOT NULL
      -- a restricted incident never reaches a page, even one published before it became restricted
      AND i.visibility = 'tenant'
      AND (i.resolved_at IS NULL OR i.resolved_at >= p_since)
    ORDER BY i.started_at DESC, i.id
    LIMIT 200;
END
$function$
CREATE OR REPLACE FUNCTION public.status_page_member_access(p_slug text, p_token_hash bytea)
 RETURNS text
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT COALESCE((
        SELECT CASE
            WHEN s.user_id IS NULL THEN 'login'
            WHEN EXISTS (SELECT 1 FROM memberships AS m
                         WHERE m.tenant_id = p.tenant_id AND m.user_id = s.user_id AND m.role IS NOT NULL)
              OR (p.project_id IS NOT NULL AND EXISTS (
                         SELECT 1 FROM project_members AS pm
                         WHERE pm.tenant_id = p.tenant_id AND pm.project_id = p.project_id AND pm.user_id = s.user_id))
            THEN 'ok'
            ELSE 'forbidden' END
        FROM status_pages AS p
        JOIN tenants AS t ON t.id = p.tenant_id AND t.status = 'active' AND t.deleted_at IS NULL
        LEFT JOIN LATERAL (
            SELECT se.user_id FROM sessions AS se JOIN users AS u ON u.id = se.user_id AND u.status = 'active'
            WHERE se.token_hash = p_token_hash AND se.expires_at > now()) AS s ON true
        WHERE p.slug = p_slug AND p.published AND p.deleted_at IS NULL AND p.members_only), 'login')
$function$
CREATE OR REPLACE FUNCTION public.status_page_published_pages()
 RETURNS TABLE(tenant_id uuid, page_id uuid)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT p.tenant_id, p.id
    FROM status_pages AS p
    JOIN tenants AS t ON t.id = p.tenant_id
    WHERE p.published AND p.deleted_at IS NULL
      AND t.status = 'active' AND t.deleted_at IS NULL
    ORDER BY p.tenant_id, p.id
$function$
CREATE OR REPLACE FUNCTION public.status_page_slug_held(p_slug text)
 RETURNS boolean
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT EXISTS (
        SELECT 1 FROM status_page_released_slugs AS r
        WHERE r.slug = p_slug
          AND r.tenant_id IS DISTINCT FROM NULLIF(current_setting('app.tenant_id', true), '')::uuid
          AND r.released_at > now() - interval '30 days')
$function$
CREATE OR REPLACE FUNCTION public.status_page_snapshot(p_slug text)
 RETURNS TABLE(payload jsonb, etag text, generated_at timestamp with time zone, password_hash text, members_only boolean)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT s.payload, s.etag, s.generated_at, p.password_hash, p.members_only
    FROM status_pages AS p
    JOIN status_page_snapshots AS s ON s.tenant_id = p.tenant_id AND s.page_id = p.id AND s.slug = p.slug
    JOIN tenants AS t ON t.id = p.tenant_id
    WHERE p.slug = p_slug
      AND p.published AND p.deleted_at IS NULL
      AND t.status = 'active' AND t.deleted_at IS NULL
$function$
CREATE OR REPLACE FUNCTION public.status_pages_release_domains()
 RETURNS trigger
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    UPDATE status_page_domains
    SET released_at = now(), is_primary = false, updated_at = now()
    WHERE tenant_id = NEW.tenant_id AND page_id = NEW.id AND released_at IS NULL;
    RETURN NULL;
END
$function$
CREATE OR REPLACE FUNCTION public.telegram_bot_get()
 RETURNS TABLE(token_sealed bytea, bot_id bigint, username text)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT b.token_sealed, b.bot_id, b.username FROM telegram_bot AS b WHERE b.token_sealed IS NOT NULL
$function$
CREATE OR REPLACE FUNCTION public.telegram_bot_lease(p_reader uuid, p_seconds integer)
 RETURNS TABLE(token_sealed bytea, bot_id bigint, username text, version uuid, update_offset bigint)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    UPDATE telegram_bot AS b
    SET reader_id = p_reader, lease_until = clock_timestamp() + make_interval(secs => least(greatest(p_seconds, 1), 300))
    WHERE b.token_sealed IS NOT NULL
      AND (b.reader_id IS NULL OR b.reader_id = p_reader OR b.lease_until <= clock_timestamp())
    RETURNING b.token_sealed, b.bot_id, b.username, b.version, b.update_offset
$function$
CREATE OR REPLACE FUNCTION public.telegram_bot_progress(p_reader uuid, p_version uuid, p_offset bigint, p_error text, p_seconds integer)
 RETURNS boolean
 LANGUAGE plpgsql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    UPDATE telegram_bot AS b
    SET update_offset = p_offset, last_error = left(p_error, 40),
        last_read_at = CASE WHEN p_error IS NULL THEN now() ELSE b.last_read_at END,
        lease_until = clock_timestamp() + make_interval(secs => least(greatest(p_seconds, 1), 300))
    WHERE b.reader_id = p_reader AND b.version = p_version AND b.lease_until > clock_timestamp();
    RETURN FOUND;
END
$function$
CREATE OR REPLACE FUNCTION public.telegram_bot_release(p_reader uuid)
 RETURNS void
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    UPDATE telegram_bot SET reader_id = NULL, lease_until = NULL WHERE reader_id = p_reader
$function$
CREATE OR REPLACE FUNCTION public.telegram_forget_deleted_user()
 RETURNS trigger
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
BEGIN
    DELETE FROM telegram_accounts WHERE user_id = NEW.id;
    DELETE FROM telegram_account_codes WHERE user_id = NEW.id;
    RETURN NULL;
END
$function$
CREATE OR REPLACE FUNCTION public.telegram_take_stale_buttons(n integer)
 RETURNS TABLE(bot_id bigint, chat_id text, message_id bigint)
 LANGUAGE sql
 SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    WITH old AS (
        DELETE FROM telegram_messages AS m
        USING incidents AS i
        WHERE i.tenant_id = m.tenant_id AND i.id = m.incident_id AND NOT m.has_button
          AND i.resolved_at < now() - interval '1 day'
    ), stale AS (
        SELECT m.tenant_id, m.id
        FROM telegram_messages AS m
        JOIN incidents AS i ON i.tenant_id = m.tenant_id AND i.id = m.incident_id
        LEFT JOIN incidents AS into_i ON into_i.tenant_id = i.tenant_id AND into_i.id = i.merged_into_id
        LEFT JOIN pages AS p ON p.tenant_id = m.tenant_id AND p.id = m.page_id
        WHERE m.has_button
          AND (p.state IN ('acknowledged', 'failed', 'cancelled')
               OR CASE WHEN p.origin = 'automatic' THEN p.state = 'no_answer' AND NOT EXISTS (SELECT 1 FROM page_open_incidents AS o WHERE o.tenant_id = p.tenant_id AND o.page_id = p.id)
                  ELSE (i.resolved_at IS NOT NULL AND (m.page_id IS NULL OR i.merged_into_id IS NULL))
                       OR (m.page_id IS NULL AND i.acknowledged_at IS NOT NULL)
                       OR (p.state = 'no_answer' AND i.acknowledged_at IS NOT NULL AND NOT p.incident_acknowledged)
                       OR (p.state = 'no_answer' AND (into_i.resolved_at IS NOT NULL
                           OR (into_i.acknowledged_at IS NOT NULL AND (NOT p.incident_acknowledged OR into_i.acknowledged_at > p.created_at)))) END)
        ORDER BY m.created_at
        LIMIT least(greatest(n, 0), 100)
        FOR UPDATE OF m SKIP LOCKED
    )
    UPDATE telegram_messages AS m SET has_button = false
    FROM stale
    WHERE m.tenant_id = stale.tenant_id AND m.id = stale.id
    RETURNING m.bot_id, m.chat_id, m.message_id
$function$
CREATE OR REPLACE FUNCTION public.tenants_create_default_project()
 RETURNS trigger
 LANGUAGE plpgsql
 SET search_path TO 'public', 'pg_temp'
AS $function$
DECLARE
    v_prev text := current_setting('app.tenant_id', true);
BEGIN
    PERFORM set_config('app.tenant_id', NEW.id::text, true);
    INSERT INTO projects (id, tenant_id, name, slug, is_default, all_members)
    VALUES (uuidv7_now(), NEW.id, 'Default', 'default', true, true);
    PERFORM set_config('app.tenant_id', coalesce(v_prev, ''), true);
    RETURN NULL;
END
$function$
CREATE OR REPLACE FUNCTION public.uuidv7_now()
 RETURNS uuid
 LANGUAGE sql
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT encode(set_bit(set_bit(overlay(uuid_send(gen_random_uuid())
               PLACING substring(int8send(floor(extract(epoch FROM clock_timestamp()) * 1000)::bigint) FROM 3)
               FROM 1 FOR 6), 52, 1), 53, 1), 'hex')::uuid
$function$
CREATE OR REPLACE FUNCTION public.webhook_delivery_context(p_monitor_id uuid)
 RETURNS TABLE(monitor_type text, project_name text, organization_name text)
 LANGUAGE sql
 STABLE SECURITY DEFINER
 SET search_path TO 'public', 'pg_temp'
AS $function$
    SELECT m.type, p.name, t.name
    FROM monitors AS m
    JOIN projects AS p ON p.tenant_id = m.tenant_id AND p.id = m.project_id
    JOIN tenants AS t ON t.id = m.tenant_id
    WHERE m.tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid
      AND m.id = p_monitor_id
$function$
