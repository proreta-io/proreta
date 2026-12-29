package migrations_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const sessionVictim = "01920000-0000-7000-8000-0000000000d1"

// deleteAccount runs auth_delete_account as the api does: with app.tenant_id of the session.
func deleteAccount(ctx context.Context, tx pgx.Tx, tenant, user, session string, confirmed ...string) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `SELECT auth_delete_account($1, $2, $3::text[]::uuid[], '10.0.0.9')`, user, session, confirmed)
	return err
}

// seedVictim adds a person who owns organization A alone (session there), is a maintainer of B, has an
// API token in B and an open invitation in A.
func seedVictim(t *testing.T, admin *pgx.Conn) {
	t.Helper()
	seedPlatform(t, admin)
	pgtest.MustExec(t, admin,
		`DELETE FROM memberships WHERE user_id = '`+userOwnerA+`'`,
		`INSERT INTO users (id, email, display_name) VALUES ('`+userVictim+`', '`+victimEmail+`', 'Vic Tim')`,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+tenantA+`', '`+userVictim+`', 'owner'), ('`+tenantB+`', '`+userVictim+`', 'maintainer')`,
		`INSERT INTO sessions (id, user_id, tenant_id, token_hash, csrf_token, expires_at)
		 VALUES ('`+sessionVictim+`', '`+userVictim+`', '`+tenantA+`', sha256('v1'::bytea), 'x', now() + interval '1 hour')`,
		`INSERT INTO api_tokens (id, tenant_id, user_id, name, scope, token_hash, expires_at)
		 VALUES (gen_random_uuid(), '`+tenantB+`', '`+userVictim+`', 'ci', 'read', sha256('tok'::bytea), now() + interval '1 day')`,
		`INSERT INTO invitations (id, tenant_id, role, token_hash, created_by, created_at, expires_at)
		 VALUES (gen_random_uuid(), '`+tenantA+`', 'viewer', sha256('i1'::bytea), '`+userVictim+`', now(), now() + interval '1 day')`)
}

func TestIntegrationDeleteAccount(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("deleteaccount"))
	ctx := context.Background()
	admin := env.AdminConn(t)
	api := env.Conn(t, env.APIURL)
	seedVictim(t, admin)

	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := admin.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	del := func(tenant, session string, confirmed ...string) error {
		t.Helper()
		return pgx.BeginFunc(ctx, api, func(tx pgx.Tx) error {
			if err := deleteAccount(ctx, tx, tenant, userVictim, session, confirmed...); err != nil {
				return err
			}
			var cur string
			if err := tx.QueryRow(ctx, `SELECT current_setting('app.tenant_id')`).Scan(&cur); err != nil || cur != tenant {
				t.Errorf("app.tenant_id after the call = %q (%v), want %s", cur, err, tenant)
			}
			return nil
		})
	}
	refused := func(name, code, detail string, err error) {
		t.Helper()
		if sqlState(err) != code || pgDetail(err) != detail {
			t.Errorf("%s: err = %v (detail %q), want %s naming %q", name, err, pgDetail(err), code, detail)
		}
		if n := count(`SELECT count(*) FROM users WHERE status = 'deleted'`) + count(`SELECT count(*) FROM tenants WHERE deleted_at IS NOT NULL`); n != 0 {
			t.Fatalf("%s: the refused call changed something", name)
		}
	}
	// preview returns "name" for an organization that goes and "name!" for one that needs an owner.
	preview := func() (out string) {
		t.Helper()
		if err := api.QueryRow(ctx, `SELECT coalesce(string_agg(name || CASE WHEN needs_owner THEN '!' ELSE '' END, ','), '') FROM auth_account_deletion($1)`, userVictim).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return
	}

	refused("no tenant", "PRU01", "", del("", sessionVictim, tenantA))
	refused("another organization than the session's", "PRU01", "", del(tenantB, sessionVictim, tenantA))
	refused("unknown session", "PRU01", "", del(tenantA, "01920000-0000-7000-8000-0000000000d2", tenantA))
	if got := preview(); got != "Alpha Corp" {
		t.Errorf("preview = %q", got)
	}
	refused("not confirmed", "PRU05", "Alpha Corp", del(tenantA, sessionVictim))

	pgtest.MustExec(t, admin, `UPDATE users SET is_platform_admin = true WHERE id = '`+userVictim+`'`)
	refused("platform admin", "PRU03", "", del(tenantA, sessionVictim, tenantA))
	// There is one system admin: the flag moves for this check.
	pgtest.MustExec(t, admin, `UPDATE users SET is_system_admin = false WHERE id = '`+userPlatform+`'`,
		`UPDATE users SET is_system_admin = true WHERE id = '`+userVictim+`'`)
	refused("system admin", "PRU02", "", del(tenantA, sessionVictim, tenantA))
	pgtest.MustExec(t, admin, `UPDATE users SET is_system_admin = false, is_platform_admin = false WHERE id = '`+userVictim+`'`,
		`UPDATE users SET is_system_admin = true WHERE id = '`+userPlatform+`'`)

	// Anybody else in the organization stops the deletion, also a person with only a project role and
	// an owner who is disabled.
	for name, setup := range map[string][]string{
		"a viewer": {`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('` + tenantA + `', '` + userOwnerA + `', 'viewer')`},
		"a project-only person": {`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('` + tenantA + `', '` + userOwnerA + `', NULL)`,
			`INSERT INTO project_members (tenant_id, project_id, user_id, role) SELECT tenant_id, id, '` + userOwnerA + `', 'viewer' FROM projects WHERE tenant_id = '` + tenantA + `' LIMIT 1`},
		"a disabled owner": {`UPDATE users SET status = 'disabled' WHERE id = '` + userOwnerA + `'`,
			`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('` + tenantA + `', '` + userOwnerA + `', 'owner')`},
	} {
		pgtest.MustExec(t, admin, setup...)
		if got := preview(); got != "Alpha Corp!" {
			t.Errorf("%s: preview = %q", name, got)
		}
		refused(name, "PRU04", "Alpha Corp", del(tenantA, sessionVictim, tenantA))
		pgtest.MustExec(t, admin, `DELETE FROM memberships WHERE user_id = '`+userOwnerA+`'`, `UPDATE users SET status = 'active' WHERE id = '`+userOwnerA+`'`)
	}
	// The default organization is never deleted.
	pgtest.MustExec(t, admin, `UPDATE memberships SET role = 'viewer' WHERE user_id = '`+userPlatform+`'`,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+tenantDef+`', '`+userVictim+`', 'owner')`)
	refused("owner of the default organization", "PRU04", "Default", del(tenantA, sessionVictim, tenantA, tenantDef))
	pgtest.MustExec(t, admin, `DELETE FROM memberships WHERE tenant_id = '`+tenantDef+`' AND user_id = '`+userVictim+`'`,
		`UPDATE memberships SET role = 'owner' WHERE user_id = '`+userPlatform+`'`)

	// Naming the organization of somebody else does not delete it.
	if err := del(tenantA, sessionVictim, tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM users WHERE id = $1 AND status = 'deleted' AND display_name = '' AND email = 'deleted-' || id || '@deleted.invalid'`, userVictim); n != 1 {
		t.Error("the user is not a tombstone")
	}
	for _, tbl := range []string{"memberships", "sessions", "api_tokens"} {
		if n := count(`SELECT count(*) FROM `+tbl+` WHERE user_id = $1`, userVictim); n != 0 {
			t.Errorf("%s still has %d rows of the user", tbl, n)
		}
	}
	if n := count(`SELECT count(*) FROM invitations WHERE created_by = $1 AND revoked_at IS NULL`, userVictim); n != 0 {
		t.Errorf("%d open invitations of the user", n)
	}
	if n := count(`SELECT count(*) FROM tenants WHERE deleted_at IS NOT NULL AND status = 'suspended' AND id = $1`, tenantA); n != 1 {
		t.Error("the organization of the person alone was not deleted")
	}
	if n := count(`SELECT count(*) FROM tenants WHERE deleted_at IS NOT NULL`); n != 1 {
		t.Errorf("deleted organizations = %d, want 1", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE actor_user_id = $1 AND metadata = '{}' AND host(ip) = '10.0.0.9' AND
		((tenant_id = $2 AND action = 'organization.deleted' AND entity_id = tenant_id::text) OR (tenant_id = $3 AND action = 'user.deleted' AND entity_id = $1::text))`,
		userVictim, tenantA, tenantB); n != 2 || count(`SELECT count(*) FROM audit_log WHERE actor_user_id = $1`, userVictim) != 2 {
		t.Errorf("audit rows = %d, want organization.deleted in A and user.deleted in B only", n)
	}
	if err := del(tenantA, sessionVictim, tenantA); sqlState(err) != "PRU01" {
		t.Errorf("second call: %v, want PRU01", err)
	}
}

// A person who owns two organizations alone closes both in one call.
func TestIntegrationDeleteAccountClosesTwoOrganizations(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("deleteaccounttwo"))
	ctx := context.Background()
	admin := env.AdminConn(t)
	seedVictim(t, admin)
	pgtest.MustExec(t, admin, `DELETE FROM memberships WHERE user_id = '`+userOwnerB+`'`,
		`UPDATE memberships SET role = 'owner' WHERE user_id = '`+userVictim+`'`)
	del := func(confirmed ...string) error {
		return pgx.BeginFunc(ctx, env.Conn(t, env.APIURL), func(tx pgx.Tx) error {
			return deleteAccount(ctx, tx, tenantA, userVictim, sessionVictim, confirmed...)
		})
	}
	if err := del(tenantA); sqlState(err) != "PRU05" || pgDetail(err) != "Beta Ltd" {
		t.Fatalf("one of two confirmed: %v (detail %q), want PRU05 naming Beta Ltd", err, pgDetail(err))
	}
	if err := del(tenantA, tenantB); err != nil {
		t.Fatal(err)
	}
	var orgs, audits int
	if err := admin.QueryRow(ctx, `SELECT count(*), (SELECT count(*) FROM audit_log WHERE action = 'organization.deleted' AND actor_user_id = $1)
		FROM tenants WHERE deleted_at IS NOT NULL AND id IN ($2, $3)`, userVictim, tenantA, tenantB).Scan(&orgs, &audits); err != nil || orgs != 2 || audits != 2 {
		t.Fatalf("deleted organizations = %d, audit rows = %d (%v), want 2 and 2", orgs, audits, err)
	}
}

// A change of the members that is in flight when the person confirms finishes first and is seen.
func TestIntegrationDeleteAccountWaitsForMembers(t *testing.T) {
	for _, tc := range []struct {
		name, setup, inFlight, code string
	}{
		{"somebody joins", `SELECT 1`,
			`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('` + tenantA + `', '` + userOwnerA + `', 'viewer')`, "PRU04"},
		// The other owner leaves: the organization would go now, which nobody confirmed.
		{"the other owner leaves", `INSERT INTO memberships (tenant_id, user_id, role) VALUES ('` + tenantA + `', '` + userOwnerA + `', 'owner')`,
			`WITH l AS (SELECT id FROM tenants WHERE id = '` + tenantA + `' FOR UPDATE)
			 DELETE FROM memberships WHERE tenant_id IN (SELECT id FROM l) AND user_id = '` + userOwnerA + `'`, "PRU05"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := pgtest.New(t, pgtest.DBName("deleteaccountrace"))
			ctx := context.Background()
			admin := env.AdminConn(t)
			seedVictim(t, admin)
			pgtest.MustExec(t, admin, tc.setup)
			c1, c2 := env.AdminConn(t), env.Conn(t, env.APIURL)

			tx, err := c1.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, tc.inFlight); err != nil {
				t.Fatal(err)
			}
			confirmed := []string{tenantA}
			if tc.code == "PRU05" {
				confirmed = nil
			}
			res := make(chan error, 1)
			go func() {
				res <- pgx.BeginFunc(ctx, c2, func(tx pgx.Tx) error {
					return deleteAccount(ctx, tx, tenantA, userVictim, sessionVictim, confirmed...)
				})
			}()
			select {
			case err := <-res:
				t.Fatalf("the deletion did not wait (err %v)", err)
			case <-time.After(700 * time.Millisecond):
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			if err := <-res; sqlState(err) != tc.code || pgDetail(err) != "Alpha Corp" {
				t.Fatalf("deletion: err = %v, want %s", err, tc.code)
			}
		})
	}
}
