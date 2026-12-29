package migrations_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

func TestIntegrationMigrateFromScratchAndRerun(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("migrations"))
	ctx := context.Background()

	n, err := env.Migrate(ctx)
	if err != nil || n != 0 {
		t.Fatalf("second run applied %d migrations, err=%v; want 0", n, err)
	}
	admin := env.AdminConn(t)
	var tables []string
	// Partitions are named after the current month; they are checked in results_integration_test.go.
	rows, _ := admin.Query(ctx, `SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
		WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition AND c.relname <> 'goose_db_version' ORDER BY 1`)
	tables, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := "api_tokens,audit_log,auth_identities,check_results,email_settings,email_verifications,heartbeat_tokens,incident_access,incident_approvals,incident_counters,incident_deadlines,incident_events,incident_followups,incident_monitors,incident_org_counters,incident_projects,incident_settings,incident_status_page_exclusions,incident_status_pages,incident_tags,incidents,invitations,mail_outbox,memberships,monitor_channels,monitor_location_state," +
		"monitor_locations,monitor_schedule_epochs,monitor_state,monitors,notification_channels,notification_deliveries,on_call_overrides,on_call_projects,on_call_rotations,on_call_schedules,org_auth_domains,page_incidents,page_plans,pages,password_resets,plans,platform_settings,postmortems,probe_locations,project_members,projects,result_rollups_hourly,rollup_dirty_hours,rollup_state,security_findings,sessions," +
		"specula_agents,specula_projects,specula_slot_losses,status_page_components,status_page_domains,status_page_released_slugs,status_page_snapshots,status_pages,telegram_account_codes,telegram_accounts,telegram_bot,telegram_group_codes,telegram_messages,tenants,users"
	if got := strings.Join(tables, ","); got != want {
		t.Fatalf("tables = %s, want %s", got, want)
	}
}

// definerAllowList names every SECURITY DEFINER function and the roles allowed to execute it.
// A new definer function fails the lint until it is reviewed and added here.
var definerAllowList = map[string][]string{
	"auth_lookup_session": {"proreta_api"},
	// The API token lookup runs before the tenant is known, like the session lookup.
	"auth_lookup_api_token": {"proreta_api"},
	// The login finds the user's tenant before the tenant is known.
	"auth_login_tenant": {"proreta_api"},
	// Tenant creation with a plan chosen by the database, the admin adoption check and the
	// cross-tenant session revocation of BootstrapAdmin.
	"auth_create_tenant":           {"proreta_api"},
	"auth_count_other_memberships": {"proreta_api"},
	"auth_revoke_user_sessions":    {"proreta_api"},
	// Replacing a session with one in another organization; matches the session and its user.
	"auth_delete_session": {"proreta_api"},
	// The open links of the admin retired by a changed PRORETA_ADMIN_LOGIN, in every tenant.
	"auth_revoke_user_invitations": {"proreta_api"},
	// A person deletes their own account: the preview, and the deletion, which checks the session of
	// the caller. The erasure checks nothing and runs only inside the functions that check their caller.
	"auth_account_deletion": {"proreta_api"},
	"auth_delete_account":   {"proreta_api"},
	"auth_erase_user":       {},
	// The platform admin panel: the flag of the configured admin, and the
	// cross-tenant admin operations, each of which checks the acting user's flag inside.
	"auth_sync_platform_admin":  {"proreta_api"},
	"admin_list_tenants":        {"proreta_api"},
	"admin_get_tenant":          {"proreta_api"},
	"admin_set_tenant_plan":     {"proreta_api"},
	"admin_create_tenant":       {"proreta_api"},
	"admin_set_tenant_status":   {"proreta_api"},
	"admin_delete_tenant":       {"proreta_api"},
	"admin_list_users":          {"proreta_api"},
	"admin_reset_user_password": {"proreta_api"},
	"admin_stats":               {"proreta_api"},
	// Users across organizations: list, detail, memberships, disable or enable, sign out.
	"admin_list_all_users":        {"proreta_api"},
	"admin_get_user":              {"proreta_api"},
	"admin_list_user_memberships": {"proreta_api"},
	"admin_set_user_status":       {"proreta_api"},
	"admin_delete_user":           {"proreta_api"},
	"admin_revoke_user_sessions":  {"proreta_api"},
	"admin_set_platform_admin":    {"proreta_api"},
	"admin_audit_log_list":        {"proreta_api"},
	"ensure_partitions":           {"proreta_worker"},
	"claim_due_monitors":          {"proreta_worker"},
	// Specula, the executor in a customer's network: create and revoke by the api inside the
	// tenant, token authentication and self-report by the gateway, the rename trigger.
	"specula_create":       {"proreta_api"},
	"specula_revoke":       {"proreta_api"},
	"specula_authenticate": {"proreta_worker"},
	"specula_hello":        {"proreta_worker"},
	// The deltas of a schedule/2 hello and their retention.
	"specula_record_slot_losses": {"proreta_worker"},
	"purge_specula_slot_losses":  {"proreta_worker"},
	// Specula schedule mode: the schedule of one Specula, the hour marks of late results, and the
	// epoch functions and triggers that only the monitor and state triggers call.
	"specula_schedule":                  {"proreta_worker"},
	"specula_has_capability":            {"proreta_worker"},
	"specula_has_project":               {"proreta_worker"},
	"rollup_mark_dirty":                 {"proreta_worker"},
	"rollup_drain_dirty":                {"proreta_worker"},
	"specula_epoch_open":                {},
	"specula_epoch_close":               {},
	"monitors_epoch_sync":               {},
	"monitor_location_state_epoch_sync": {},
	// Runs a monitor at the worker or at a Specula of its organization.
	"monitor_set_location": {"proreta_api"},
	// Marks the monitors of a revoked or silent Specula unknown.
	"specula_mark_unreachable": {"proreta_worker"},
	// Opens and resolves the incidents of silent Specula and queues their notifications; the status
	// counts feed the gauge; the delivery context routes a queued Specula notification.
	"specula_sync_offline":     {"proreta_worker"},
	"specula_status_counts":    {"proreta_worker"},
	"specula_delivery_context": {"proreta_worker"},
	"compute_rollups":          {"proreta_worker"},
	// Rollups from the watermark in rollup_state.
	"compute_rollups_catch_up": {"proreta_worker"},
	// Retention in three steps driven by jobs.
	"list_droppable_partitions": {"proreta_worker"},
	"detach_expired_partition":  {"proreta_worker"},
	"drop_detached_partition":   {"proreta_worker"},
	"purge_expired_sessions":    {"proreta_worker"},
	"claim_deliveries":          {"proreta_worker"},
	"finish_delivery":           {"proreta_worker"},
	// The Telegram bot of the installation: the admin sets it, one api replica reads its updates under a
	// lease, and jobs sends its messages from a queue of their own.
	"admin_telegram_bot_get":      {"proreta_api"},
	"admin_telegram_bot_set":      {"proreta_api"},
	"admin_telegram_bot_clear":    {"proreta_api"},
	"telegram_bot_get":            {"proreta_api", "proreta_worker"},
	"telegram_bot_lease":          {"proreta_api"},
	"telegram_bot_progress":       {"proreta_api"},
	"telegram_bot_release":        {"proreta_api"},
	"claim_bot_deliveries":        {"proreta_worker"},
	"telegram_take_stale_buttons": {"proreta_worker"},
	// Pages to the on-call person.
	"claim_pages":    {"proreta_worker"},
	"due_page_plans": {"proreta_worker"},
	"page_contact":   {"proreta_api", "proreta_worker"},
	// Outbox backlog gauge of jobs.
	"outbox_pending": {"proreta_worker"},
	// The outgoing email queue: jobs claims, finishes, counts and purges messages.
	"claim_mail":        {"proreta_worker"},
	"finish_mail":       {"proreta_worker"},
	"mail_pending":      {"proreta_worker"},
	"purge_mail_outbox": {"proreta_worker"},
	// Expired email verification tokens.
	"purge_email_verifications": {"proreta_worker"},
	// Expired password reset tokens.
	"purge_password_resets": {"proreta_worker"},
	// The outgoing email settings: the api reads the switches, jobs reads the connection and
	// records test results, the platform admin reads and changes them.
	"email_settings_features":           {"proreta_api"},
	"email_settings_for_jobs":           {"proreta_worker"},
	"email_settings_record_test":        {"proreta_worker"},
	"admin_email_settings_get":          {"proreta_api"},
	"admin_email_settings_update":       {"proreta_api"},
	"admin_email_settings_clear":        {"proreta_api"},
	"admin_email_settings_set_features": {"proreta_api"},
	"admin_email_settings_set_switches": {"proreta_api"},
	"email_settings_require_verified":   {"proreta_api"},
	"admin_email_test_request":          {"proreta_api"},
	// Self-service registration: the api reads the admin's choice, the platform admin changes it.
	"platform_registration_override": {"proreta_api"},
	"admin_registration_get":         {"proreta_api"},
	"admin_registration_set":         {"proreta_api"},
	// Retention of finished deliveries and hourly rollups: jobs reads the choices and purges, the
	// platform admin changes them.
	"platform_retention_overrides": {"proreta_worker"},
	"admin_retention_get":          {"proreta_api"},
	"admin_retention_set":          {"proreta_api"},
	// Plans: the platform admin lists, creates, edits and deletes them.
	"admin_plans_list":              {"proreta_api"},
	"admin_plan_peak_usage":         {"proreta_api"},
	"admin_plan_create":             {"proreta_api"},
	"admin_plan_update":             {"proreta_api"},
	"admin_plan_delete":             {"proreta_api"},
	"purge_notification_deliveries": {"proreta_worker"},
	"purge_result_rollups":          {"proreta_worker"},
	// Pause, resume and URL change reset the schedule within the caller's tenant.
	"reset_monitor_runtime": {"proreta_api"},
	// The public heartbeat ping finds its heartbeat by token hash before the tenant is known, and
	// jobs lists the heartbeats to evaluate across tenants.
	"heartbeat_ping":      {"proreta_api"},
	"list_due_heartbeats": {"proreta_worker"},
	// Notification channels: deleting a channel fails its pending deliveries in
	// the caller's tenant, and jobs queues reminders of open incidents across tenants.
	"fail_deleted_channel_deliveries": {"proreta_api"},
	"enqueue_incident_reminders":      {"proreta_worker"},
	// jobs reads the monitor type and the names of its project and organization to render a
	// webhook body.
	"webhook_delivery_context": {"proreta_worker"},
	// Members and invitations: an invitation token is looked up before the
	// tenant is known, the organization switcher lists the user's own memberships, and an owner
	// soft-deletes the organization of its own transaction.
	"auth_invitation_lookup":  {"proreta_api"},
	"auth_user_organizations": {"proreta_api"},
	"org_delete_tenant":       {"proreta_api"},
	// Status page: jobs lists the published pages across tenants to rebuild their
	// snapshots, and the public renderer reads one prepared snapshot by slug, its only privilege.
	"status_page_published_pages": {"proreta_worker"},
	"status_page_snapshot":        {"proreta_statuspage"},
	// Members-only pages: what the holder of a session token may do, answered without saying why.
	"status_page_member_access": {"proreta_statuspage"},
	// A freed address stays reserved for its organization for 30 days; the api asks whether it is
	// held for someone else before the tenant could see the row.
	"status_page_slug_held": {"proreta_api"},
	// Status page on a customer's own domain: the renderer maps a verified host to a slug and the
	// certificate hook asks whether a host may get one, jobs list the checks that are due, apply
	// the result of each and count the states, and the api applies a check of its own tenant and
	// settles who holds a host.
	"status_page_domain_lookup":        {"proreta_statuspage"},
	"status_page_domain_allowed":       {"proreta_statuspage"},
	"status_page_domains_due":          {"proreta_worker"},
	"status_page_domain_record_check":  {"proreta_api", "proreta_worker"},
	"status_page_domain_held_by_other": {"proreta_api"},
	"status_page_domain_takeover":      {"proreta_api"},
	"status_page_domain_counts":        {"proreta_worker"},
	// Operator interface: the admin list and abuse switch, and the export of proretactl.
	"admin_status_page_domains_list":        {"proreta_api"},
	"admin_status_page_domain_set_disabled": {"proreta_api"},
	"status_page_domains_export":            {"proreta_api"},
	// OAuth login: a Google sign-in finds the organization that claimed its
	// Workspace domain before the tenant is known.
	"auth_domain_lookup": {"proreta_api"},
	// Incident timeline: the api redacts an entry of its own tenant; the erasure runs only as the
	// trigger of a user's deletion.
	"incident_event_redact":      {"proreta_api"},
	"incident_delete":            {"proreta_api"},
	"incident_events_erase_user": {},
	// Public fields of published manual incidents for the status page snapshot (api and jobs).
	"status_page_incidents":           {"proreta_api", "proreta_worker"},
	"status_page_incident_updates":    {"proreta_api", "proreta_worker"},
	"status_page_incident_impacts":    {"proreta_api", "proreta_worker"},
	"status_page_incident_recoveries": {"proreta_api", "proreta_worker"},
}

// extraPolicies are the permissive policies on tenant tables that are not tenant isolation
// policies, keyed by "table.policy", with the only command and roles they may have.
var extraPolicies = map[string]struct {
	cmd   string
	roles []string
}{
	// The SECURITY DEFINER session lookup runs as proreta_owner before the tenant is known.
	"sessions.owner_session_lookup":     {cmd: "r", roles: []string{"proreta_owner"}},
	"api_tokens.owner_api_token_lookup": {cmd: "r", roles: []string{"proreta_owner"}},
	// auth_login_tenant reads the user's memberships before the tenant is known.
	"memberships.owner_membership_lookup": {cmd: "r", roles: []string{"proreta_owner"}},
	// status_page_member_access reads the project members of a page before the tenant is set.
	"project_members.owner_project_member_lookup": {cmd: "r", roles: []string{"proreta_owner"}},
	// The cross-tenant claim, rollup and session purge functions.
	"sessions.owner_session_purge":             {cmd: "d", roles: []string{"proreta_owner"}},
	"monitors.owner_claim_read":                {cmd: "r", roles: []string{"proreta_owner"}},
	"monitor_location_state.owner_claim_read":  {cmd: "r", roles: []string{"proreta_owner"}},
	"monitor_location_state.owner_claim_lease": {cmd: "w", roles: []string{"proreta_owner"}},
	"check_results.owner_rollup_read":          {cmd: "r", roles: []string{"proreta_owner"}},
	"result_rollups_hourly.owner_rollup_write": {cmd: "*", roles: []string{"proreta_owner"}},
	// claim_deliveries and finish_delivery.
	"notification_deliveries.owner_delivery_read":   {cmd: "r", roles: []string{"proreta_owner"}},
	"notification_deliveries.owner_delivery_update": {cmd: "w", roles: []string{"proreta_owner"}},
	"notification_deliveries.owner_delivery_purge":  {cmd: "d", roles: []string{"proreta_owner"}},
	// heartbeat_ping and list_due_heartbeats.
	"heartbeat_tokens.owner_heartbeat_read": {cmd: "r", roles: []string{"proreta_owner"}},
	"heartbeat_tokens.owner_heartbeat_ping": {cmd: "w", roles: []string{"proreta_owner"}},
	// enqueue_incident_reminders.
	"incidents.owner_reminder_read":             {cmd: "r", roles: []string{"proreta_owner"}},
	"notification_channels.owner_reminder_read": {cmd: "r", roles: []string{"proreta_owner"}},
	// admin_telegram_bot_set and admin_telegram_bot_clear.
	"notification_channels.owner_telegram_bot_update": {cmd: "w", roles: []string{"proreta_owner"}},
	// claim_pages and telegram_take_stale_buttons.
	"pages.owner_pages_read":          {cmd: "r", roles: []string{"proreta_owner"}},
	"pages.owner_pages_claim":         {cmd: "w", roles: []string{"proreta_owner"}},
	"page_incidents.owner_pages_read": {cmd: "r", roles: []string{"proreta_owner"}},
	// due_page_plans.
	"page_plans.owner_due_plans_read": {cmd: "r", roles: []string{"proreta_owner"}},
	// auth_revoke_user_sessions.
	"telegram_group_codes.owner_codes_revoke": {cmd: "r", roles: []string{"proreta_owner"}},
	// telegram_take_stale_buttons.
	"telegram_messages.owner_stale_buttons":         {cmd: "*", roles: []string{"proreta_owner"}},
	"monitor_channels.owner_reminder_read":          {cmd: "r", roles: []string{"proreta_owner"}},
	"notification_deliveries.owner_reminder_insert": {cmd: "a", roles: []string{"proreta_owner"}},
	// auth_invitation_lookup.
	"invitations.owner_invitation_lookup":      {cmd: "r", roles: []string{"proreta_owner"}},
	"projects.owner_invitation_project_lookup": {cmd: "r", roles: []string{"proreta_owner"}},
	// status_page_published_pages and status_page_snapshot.
	"status_pages.owner_statuspage_read":          {cmd: "r", roles: []string{"proreta_owner"}},
	"status_page_snapshots.owner_statuspage_read": {cmd: "r", roles: []string{"proreta_owner"}},
	// status_page_slug_held.
	"status_page_released_slugs.owner_slug_hold_read": {cmd: "r", roles: []string{"proreta_owner"}},
	// The status page domain functions read every tenant's domains and change a row to apply a
	// check result or to release a holder.
	"status_page_domains.owner_domain_read":   {cmd: "r", roles: []string{"proreta_owner"}},
	"status_page_domains.owner_domain_update": {cmd: "w", roles: []string{"proreta_owner"}},
	// auth_domain_lookup.
	"org_auth_domains.owner_domain_lookup": {cmd: "r", roles: []string{"proreta_owner"}},
	// specula_authenticate, specula_hello, specula_revoke and the claim's access check.
	"specula_agents.owner_specula":        {cmd: "*", roles: []string{"proreta_owner"}},
	"specula_projects.owner_specula_read": {cmd: "r", roles: []string{"proreta_owner"}},
	// specula_record_slot_losses and purge_specula_slot_losses.
	"specula_slot_losses.owner_slot_losses": {cmd: "*", roles: []string{"proreta_owner"}},
	// specula_epoch_open and specula_epoch_close, specula_schedule.
	"monitor_schedule_epochs.owner_schedule_epochs": {cmd: "*", roles: []string{"proreta_owner"}},
	// specula_mark_unreachable.
	"monitor_state.owner_specula_unreachable_read":  {cmd: "r", roles: []string{"proreta_owner"}},
	"monitor_state.owner_specula_unreachable_write": {cmd: "w", roles: []string{"proreta_owner"}},
	// admin_audit_log_list.
	"audit_log.owner_audit_read": {cmd: "r", roles: []string{"proreta_owner"}},
	// specula_sync_offline.
	"incidents.owner_specula_offline_incident_insert":           {cmd: "a", roles: []string{"proreta_owner"}},
	"incidents.owner_specula_offline_incident_resolve":          {cmd: "w", roles: []string{"proreta_owner"}},
	"incident_monitors.owner_specula_offline_incident_monitors": {cmd: "a", roles: []string{"proreta_owner"}},
	"monitor_locations.owner_specula_offline_locations":         {cmd: "r", roles: []string{"proreta_owner"}},
}

var runtimeRoles = []string{"proreta_api", "proreta_statuspage", "proreta_worker"}

// TestIntegrationSchemaLint is the guard rail for new migrations: a tenant table without forced
// RLS and a tenant isolation policy, an extra permissive policy, a runtime role owning objects,
// bypassing RLS or being a member of proreta_owner, or a SECURITY DEFINER function that is not
// allow-listed, has no pinned search_path or is executable by others fails CI here.
func TestIntegrationSchemaLint(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("schemalint"))
	ctx := context.Background()
	admin := env.AdminConn(t)

	if v := schemaViolations(t, ctx, admin); len(v) > 0 {
		t.Fatalf("schema lint failed:\n  %s", strings.Join(v, "\n  "))
	}

	tenantTable := `CREATE TABLE lint_probe (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
		ALTER TABLE lint_probe ENABLE ROW LEVEL SECURITY;
		ALTER TABLE lint_probe FORCE ROW LEVEL SECURITY;`
	isolation := `CREATE POLICY tenant_isolation ON lint_probe
		USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
		WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);`
	definer := `CREATE FUNCTION lint_definer() RETURNS int LANGUAGE sql SECURITY DEFINER
		SET search_path = public, pg_temp AS 'SELECT 1';
		ALTER FUNCTION lint_definer() OWNER TO proreta_owner;
		REVOKE ALL ON FUNCTION lint_definer() FROM PUBLIC;`

	// Each rule must catch its violation. Every probe runs in a transaction that is rolled back.
	cases := []struct {
		name  string
		setup string
		want  []string
	}{
		{"forgotten RLS and policy, runtime owner",
			`CREATE TABLE lint_probe (id uuid PRIMARY KEY, tenant_id uuid NOT NULL);
			 ALTER TABLE lint_probe OWNER TO proreta_api;`,
			[]string{"lint_probe: row level security not enabled", "lint_probe: row level security not forced",
				"lint_probe: no policy", "proreta_api owns table lint_probe"}},
		{"USING (true) as the only policy",
			tenantTable + `CREATE POLICY open ON lint_probe USING (true) WITH CHECK (true);`,
			[]string{"lint_probe: no tenant isolation policy", "lint_probe: policy open is not a tenant isolation policy"}},
		{"isolation policy for SELECT only",
			tenantTable + `CREATE POLICY tenant_isolation ON lint_probe FOR SELECT
				USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);`,
			[]string{"lint_probe: no tenant isolation policy"}},
		{"isolation policy without WITH CHECK",
			tenantTable + `CREATE POLICY tenant_isolation ON lint_probe
				USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);`,
			[]string{"lint_probe: no tenant isolation policy"}},
		{"isolation policy for another role",
			tenantTable + `CREATE POLICY tenant_isolation ON lint_probe TO proreta_owner
				USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
				WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);`,
			[]string{"lint_probe: no tenant isolation policy"}},
		{"extra permissive policy next to a valid one",
			tenantTable + isolation + `CREATE POLICY peek ON lint_probe FOR SELECT TO proreta_api USING (true);`,
			[]string{"lint_probe: policy peek is not a tenant isolation policy"}},
		{"allow-listed policy with another shape",
			`ALTER POLICY owner_session_lookup ON sessions TO proreta_api;`,
			[]string{"sessions: policy owner_session_lookup must be FOR r TO proreta_owner"}},
		{"definer function not allow-listed",
			definer,
			[]string{"lint_definer: SECURITY DEFINER function not in the allow-list"}},
		{"definer function without pinned search_path",
			`ALTER FUNCTION auth_lookup_session(bytea) RESET search_path;`,
			[]string{"auth_lookup_session: SECURITY DEFINER function without pinned search_path"}},
		{"definer function not owned by proreta_owner",
			`ALTER FUNCTION auth_lookup_session(bytea) OWNER TO CURRENT_USER;`,
			[]string{"auth_lookup_session: SECURITY DEFINER function not owned by proreta_owner"}},
		{"definer function granted to another runtime role",
			`GRANT EXECUTE ON FUNCTION auth_lookup_session(bytea) TO proreta_worker;`,
			[]string{"auth_lookup_session: EXECUTE granted to proreta_worker", "auth_lookup_session: proreta_worker may execute it"}},
		{"definer function executable by PUBLIC",
			`GRANT EXECUTE ON FUNCTION auth_lookup_session(bytea) TO PUBLIC;`,
			[]string{"auth_lookup_session: executable by PUBLIC"}},
		{"isolation policy widened with OR",
			tenantTable + `CREATE POLICY tenant_isolation ON lint_probe
				USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid OR true)
				WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);`,
			[]string{"lint_probe: no tenant isolation policy"}},
		{"helper function executable by PUBLIC",
			`GRANT EXECUTE ON FUNCTION uuidv7_now() TO PUBLIC;`,
			[]string{"uuidv7_now: executable by PUBLIC"}},
		{"helper function executable by a runtime role",
			`GRANT EXECUTE ON FUNCTION admin_audit(uuid, uuid, uuid, text, text, text, jsonb, inet) TO proreta_api;`,
			[]string{"admin_audit: EXECUTE granted to proreta_api"}},
		{"partition without RLS",
			`CREATE TABLE lint_part PARTITION OF check_results FOR VALUES FROM ('2001-01-01 00:00:00+00') TO ('2001-02-01 00:00:00+00');`,
			[]string{"lint_part: row level security not enabled", "lint_part: row level security not forced", "lint_part: no policy"}},
		{"runtime role member of proreta_owner",
			`GRANT proreta_owner TO proreta_api;`,
			[]string{"proreta_api: member of proreta_owner"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tx, err := admin.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, c.setup); err != nil {
				t.Fatalf("setup: %v", err)
			}
			v := strings.Join(schemaViolations(t, ctx, tx), "\n")
			for _, want := range c.want {
				if !strings.Contains(v, want) {
					t.Errorf("lint did not report %q; got:\n%s", want, v)
				}
			}
		})
	}
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func schemaViolations(t *testing.T, ctx context.Context, q querier) []string {
	t.Helper()
	var out []string
	collect := func(sql string, args ...any) {
		rows, err := q.Query(ctx, sql, args...)
		if err != nil {
			t.Fatalf("lint query: %v\n%s", err, sql)
		}
		v, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v...)
	}

	// users and auth_identities have no tenant_id and intentionally no RLS: users are global, and
	// the column grants in the baseline are their only guard (see TestIntegrationOAuthLogin).
	// Every table (including partitions) in public with a tenant_id column.
	collect(`
SELECT c.relname || ': ' || problem
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
CROSS JOIN LATERAL (VALUES
    (NOT c.relrowsecurity, 'row level security not enabled'),
    (NOT c.relforcerowsecurity, 'row level security not forced'),
    (NOT EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid), 'no policy')
) AS checks(failed, problem)
WHERE c.relkind IN ('r', 'p') AND checks.failed
ORDER BY 1`)
	out = append(out, policyViolations(t, ctx, q)...)

	// Runtime roles: never superuser, never BYPASSRLS, never members of proreta_owner (they would
	// inherit ownership and FORCE RLS would not stop them), and they own nothing.
	collect(`
SELECT rolname || ': ' || problem
FROM pg_roles
CROSS JOIN LATERAL (VALUES
    (rolsuper, 'is superuser'),
    (rolbypassrls, 'has BYPASSRLS'),
    (pg_has_role(oid, 'proreta_owner', 'MEMBER'), 'member of proreta_owner')
) AS checks(failed, problem)
WHERE rolname = ANY($1) AND checks.failed`, runtimeRoles)
	collect(`
WITH r AS (SELECT oid, rolname FROM pg_roles WHERE rolname = ANY($1))
SELECT r.rolname || ' owns ' || kind || ' ' || name FROM (
    SELECT relowner AS owner, CASE relkind WHEN 'S' THEN 'sequence' WHEN 'v' THEN 'view' WHEN 'i' THEN 'index' ELSE 'table' END AS kind, relname::text AS name FROM pg_class
    UNION ALL SELECT proowner, 'function', proname::text FROM pg_proc
    UNION ALL SELECT nspowner, 'schema', nspname::text FROM pg_namespace
    UNION ALL SELECT typowner, 'type', typname::text FROM pg_type
    UNION ALL SELECT datdba, 'database', datname::text FROM pg_database
) o JOIN r ON r.oid = o.owner
ORDER BY 1`, runtimeRoles)

	out = append(out, definerViolations(t, ctx, q)...)
	return out
}

// policyViolations requires on every tenant table a permissive policy for all commands, to
// PUBLIC or runtime roles only, whose USING and WITH CHECK both read app.tenant_id, and rejects
// every other permissive policy unless it is in extraPolicies with exactly that shape.
// Permissive policies are OR-ed, so one stray USING (true) would expose all tenants.
func policyViolations(t *testing.T, ctx context.Context, q querier) []string {
	t.Helper()
	rows, err := q.Query(ctx, `
SELECT c.relname::text, p.polname::text, p.polcmd::text, p.polpermissive,
       ARRAY(SELECT CASE WHEN r = 0 THEN 'public' ELSE pg_get_userbyid(r)::text END FROM unnest(p.polroles) AS r ORDER BY 1),
       COALESCE(pg_get_expr(p.polqual, p.polrelid), ''), COALESCE(pg_get_expr(p.polwithcheck, p.polrelid), '')
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
JOIN pg_policy p ON p.polrelid = c.oid
WHERE c.relkind IN ('r', 'p')
ORDER BY 1, 2`)
	if err != nil {
		t.Fatalf("lint policies: %v", err)
	}
	type policy struct {
		table, name, cmd string
		permissive       bool
		roles            []string
		qual, check      string
	}
	pols, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (policy, error) {
		var p policy
		err := r.Scan(&p.table, &p.name, &p.cmd, &p.permissive, &p.roles, &p.qual, &p.check)
		return p, err
	})
	if err != nil {
		t.Fatal(err)
	}
	allowedRoles := append([]string{"public"}, runtimeRoles...)
	isolated := map[string]bool{}
	var out []string
	for _, p := range pols {
		if !p.permissive {
			continue // restrictive policies only narrow access
		}
		rolesOK := len(p.roles) > 0
		for _, r := range p.roles {
			rolesOK = rolesOK && slices.Contains(allowedRoles, r)
		}
		if p.cmd == "*" && rolesOK && !hasOr(p.qual) && !hasOr(p.check) && strings.Contains(p.qual, "app.tenant_id") && strings.Contains(p.check, "app.tenant_id") {
			isolated[p.table] = true
			continue
		}
		extra, ok := extraPolicies[p.table+"."+p.name]
		switch {
		case !ok:
			out = append(out, fmt.Sprintf("%s: policy %s is not a tenant isolation policy and not allow-listed", p.table, p.name))
		case p.cmd != extra.cmd || !slices.Equal(p.roles, extra.roles):
			out = append(out, fmt.Sprintf("%s: policy %s must be FOR %s TO %s (is FOR %s TO %s)",
				p.table, p.name, extra.cmd, strings.Join(extra.roles, ","), p.cmd, strings.Join(p.roles, ",")))
		}
	}
	tables := map[string]bool{}
	for _, p := range pols {
		tables[p.table] = true
	}
	for tbl := range tables {
		if !isolated[tbl] {
			out = append(out, tbl+": no tenant isolation policy (permissive, all commands, PUBLIC or runtime roles, USING and WITH CHECK on app.tenant_id)")
		}
	}
	slices.Sort(out)
	return out
}

// hasOr reports whether a policy expression combines conditions with OR, which would widen a
// tenant isolation policy beyond comparing tenant_id with app.tenant_id.
func hasOr(expr string) bool {
	return strings.Contains(strings.ToUpper(expr), " OR ")
}

// definerViolations checks every SECURITY DEFINER function in public against definerAllowList
// (owner, exact search_path pin, grants) and requires every other function that is not an
// extension member to be executable by neither PUBLIC nor a runtime role.
func definerViolations(t *testing.T, ctx context.Context, q querier) []string {
	t.Helper()
	rows, err := q.Query(ctx, `
SELECT p.proname::text,
       pg_get_userbyid(p.proowner)::text,
       'search_path=public, pg_temp' = ANY(COALESCE(p.proconfig, '{}')),
       p.prosecdef,
       has_function_privilege('public', p.oid, 'EXECUTE'),
       ARRAY(SELECT DISTINCT pg_get_userbyid(a.grantee)::text
             FROM aclexplode(COALESCE(p.proacl, acldefault('f', p.proowner))) AS a
             WHERE a.privilege_type = 'EXECUTE' AND a.grantee <> 0 AND a.grantee <> p.proowner
             ORDER BY 1),
       ARRAY(SELECT r FROM unnest($1::text[]) AS r WHERE has_function_privilege(r, p.oid, 'EXECUTE') ORDER BY 1)
FROM pg_proc p
JOIN pg_namespace n ON n.oid = p.pronamespace AND n.nspname = 'public'
WHERE NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')
ORDER BY 1`, runtimeRoles)
	if err != nil {
		t.Fatalf("lint definer functions: %v", err)
	}
	var out []string
	for rows.Next() {
		var name, owner string
		var pinned, definer, public bool
		var grantees, executors []string
		if err := rows.Scan(&name, &owner, &pinned, &definer, &public, &grantees, &executors); err != nil {
			t.Fatal(err)
		}
		// A function that is not SECURITY DEFINER (helpers, triggers) is never allow-listed: it
		// stays executable by its owner only.
		allowed, listed := definerAllowList[name]
		if definer {
			if !listed {
				out = append(out, name+": SECURITY DEFINER function not in the allow-list (definerAllowList)")
			}
			if owner != "proreta_owner" {
				out = append(out, name+": SECURITY DEFINER function not owned by proreta_owner")
			}
			if !pinned {
				out = append(out, name+": SECURITY DEFINER function without pinned search_path")
			}
		} else if listed {
			allowed = nil
		}
		if public {
			out = append(out, name+": executable by PUBLIC")
		}
		for _, g := range grantees {
			if !slices.Contains(allowed, g) {
				out = append(out, name+": EXECUTE granted to "+g)
			}
		}
		// Effective privilege also catches a grant through a group role.
		for _, r := range executors {
			if !slices.Contains(allowed, r) {
				out = append(out, name+": "+r+" may execute it")
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
