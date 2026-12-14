package migrations_test

import (
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
	"github.com/proreta-io/proreta/backend/migrations"
)

// The archive used to take an automatic incident off status pages. The migration that stops
// that excludes the archived ones from the pages that list their monitor, so the pages keep
// showing what they showed. The test seeds rows into the migrated schema and runs the
// migration's backfill block again, as the owner role the migration runs as.
func TestIntegrationIncidentPageExclusionsBackfill(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("pageexcl"))
	ctx := context.Background()
	admin := env.AdminConn(t)

	pgtest.MustExec(t, admin, `INSERT INTO tenants (id, slug, name) VALUES ('`+tenantA+`', 'a', 'A')`)
	monitor := seedMonitor(t, admin, tenantA, "now()", false, false)
	listing, other := uuid.New().String(), uuid.New().String()
	archived, live := uuid.New().String(), uuid.New().String()
	pgtest.MustExec(t, admin,
		`INSERT INTO status_pages (id, tenant_id, slug, title, published) VALUES ('`+listing+`', '`+tenantA+`', 'listing', 'Listing', true), ('`+other+`', '`+tenantA+`', 'other', 'Other', true)`,
		`INSERT INTO status_page_components (id, tenant_id, page_id, monitor_id, public_name, position) VALUES (gen_random_uuid(), '`+tenantA+`', '`+listing+`', '`+monitor+`', 'Shop', 0)`,
		`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, resolved_at, resolve_reason, reason, archived_at) VALUES
			('`+archived+`', '`+tenantA+`', '`+monitor+`', now() - interval '2 hour', now() - interval '1 hour', 'recovered', 'timeout', now()),
			('`+live+`', '`+tenantA+`', '`+monitor+`', now() - interval '4 hour', now() - interval '3 hour', 'recovered', 'timeout', NULL)`,
	)

	file, err := fs.ReadFile(migrations.FS, "20261212120000_incident_page_exclusions.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(file)
	from := strings.Index(sql, "-- +goose StatementBegin")
	to := strings.Index(sql, "-- +goose StatementEnd")
	if from < 0 || to < from {
		t.Fatal("backfill block not found in the migration")
	}
	cfg, err := pgx.ParseConfig(env.OwnerURL)
	if err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	if _, err := db.ExecContext(ctx, sql[from+len("-- +goose StatementBegin"):to]); err != nil {
		t.Fatalf("backfill: %v", err)
	}

	rows, err := admin.Query(ctx, `SELECT incident_id::text || ' ' || status_page_id::text FROM incident_status_page_exclusions`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	// Only the archived incident, and only on the page that lists its monitor.
	if want := archived + " " + listing; strings.Join(got, ",") != want {
		t.Fatalf("exclusions = %v, want [%s]", got, want)
	}
}
