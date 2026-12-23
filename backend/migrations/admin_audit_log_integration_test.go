package migrations_test

import (
	"context"
	"testing"

	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// The api and worker roles read the audit log only through admin_audit_log_list, and only for a platform
// admin; nobody but the server administrator can change or delete a row.
func TestIntegrationAuditLogStaysClosed(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("auditclosed"))
	ctx := context.Background()
	admin := env.AdminConn(t)
	seedPlatform(t, admin)
	pgtest.MustExec(t, admin, `INSERT INTO audit_log (id, tenant_id, action, entity_type) VALUES
		(gen_random_uuid(), '`+tenantA+`', 'monitor.created', 'monitor'), (gen_random_uuid(), '`+tenantB+`', 'monitor.created', 'monitor')`)

	for role, url := range map[string]string{"api": env.APIURL, "worker": env.WorkerURL} {
		conn := env.Conn(t, url)
		// The tenant context does not help: there is no grant.
		if _, err := conn.Exec(ctx, `SELECT set_config('app.tenant_id', '`+tenantA+`', false)`); err != nil {
			t.Fatal(err)
		}
		for _, stmt := range []string{`SELECT 1 FROM audit_log`, `UPDATE audit_log SET action = 'x'`, `DELETE FROM audit_log`} {
			if _, err := conn.Exec(ctx, stmt); sqlState(err) != "42501" {
				t.Errorf("%s as %s: err = %v, want permission denied", stmt, role, err)
			}
		}
	}

	api := env.Conn(t, env.APIURL)
	list := func(actor any) (n int, err error) {
		err = api.QueryRow(ctx, `SELECT count(*) FROM admin_audit_log_list($1, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL, NULL)`, actor).Scan(&n)
		return n, err
	}
	if n, err := list(userPlatform); err != nil || n != 2 {
		t.Fatalf("platform admin: %d rows, err %v; want the rows of both organizations", n, err)
	}
	for _, actor := range []any{userOwnerA, nil} {
		if _, err := list(actor); sqlState(err) != "PRA01" {
			t.Errorf("actor %v: err = %v, want PRA01", actor, err)
		}
	}

	// The owner role gained a read policy only: without a tenant it changes no row.
	owner := env.Conn(t, env.OwnerURL)
	for _, stmt := range []string{`UPDATE audit_log SET action = 'x'`, `DELETE FROM audit_log`} {
		if tag, err := owner.Exec(ctx, stmt); err != nil || tag.RowsAffected() != 0 {
			t.Errorf("%s as proreta_owner: %d rows, err %v; want none", stmt, tag.RowsAffected(), err)
		}
	}
}
