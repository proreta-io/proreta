package migrations_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// TestIntegrationStatusPageMemberAccess checks what the renderer's role learns about a session on a
// members-only page: organization people and project people get in, anybody else with a valid
// session is forbidden, and no session, an expired one or a page that is not members-only is "login".
func TestIntegrationStatusPageMemberAccess(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("statuspagemembers"))
	ctx := context.Background()
	admin := env.AdminConn(t)
	public := env.Conn(t, env.StatuspageURL)

	orgUser, projUser, outsider, suspended := uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()
	pgtest.MustExec(t, admin, `INSERT INTO tenants (id, slug, name) VALUES ('`+tenantA+`', 'a', 'A'), ('`+tenantB+`', 'b', 'B')`)
	for i, u := range []string{orgUser, projUser, outsider, suspended} {
		status := "active"
		if u == suspended {
			status = "disabled"
		}
		pgtest.MustExec(t, admin, `INSERT INTO users (id, email, display_name, password_hash, configured_password_hash, email_verified_at, password_changed_at, status)
			VALUES ('`+u+`', 'u`+string(rune('a'+i))+`@example.com', 'U', 'x', 'x', now(), now(), '`+status+`')`)
	}
	var projA string
	if err := admin.QueryRow(ctx, `SELECT id FROM projects WHERE tenant_id = $1 AND is_default`, tenantA).Scan(&projA); err != nil {
		t.Fatal(err)
	}
	pgtest.MustExec(t, admin,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+tenantA+`', '`+orgUser+`', 'viewer'), ('`+tenantB+`', '`+outsider+`', 'owner'), ('`+tenantA+`', '`+suspended+`', 'owner'), ('`+tenantA+`', '`+projUser+`', NULL)`,
		`INSERT INTO project_members (tenant_id, project_id, user_id, role) VALUES ('`+tenantA+`', '`+projA+`', '`+projUser+`', 'viewer')`,
		`INSERT INTO sessions (id, user_id, tenant_id, token_hash, csrf_token, expires_at) VALUES
			(gen_random_uuid(), '`+orgUser+`', '`+tenantA+`', sha256('org'::bytea), 'x', now() + interval '1 hour'),
			(gen_random_uuid(), '`+projUser+`', '`+tenantA+`', sha256('proj'::bytea), 'x', now() + interval '1 hour'),
			(gen_random_uuid(), '`+outsider+`', '`+tenantB+`', sha256('out'::bytea), 'x', now() + interval '1 hour'),
			(gen_random_uuid(), '`+orgUser+`', '`+tenantA+`', sha256('old'::bytea), 'x', now() - interval '1 hour'),
			(gen_random_uuid(), '`+suspended+`', '`+tenantA+`', sha256('susp'::bytea), 'x', now() + interval '1 hour')`,
		`INSERT INTO status_pages (id, tenant_id, project_id, slug, title, published, members_only) VALUES
			(gen_random_uuid(), '`+tenantA+`', '`+projA+`', 'projpage', 'P', true, true),
			(gen_random_uuid(), '`+tenantA+`', NULL, 'orgpage', 'O', true, true),
			(gen_random_uuid(), '`+tenantA+`', '`+projA+`', 'openpage', 'X', true, false),
			(gen_random_uuid(), '`+tenantA+`', '`+projA+`', 'draftpage', 'D', false, true)`)

	access := func(slug, token string) string {
		t.Helper()
		var res string
		if err := public.QueryRow(ctx, `SELECT status_page_member_access($1, sha256($2::bytea))`, slug, token).Scan(&res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	for _, c := range []struct{ slug, token, want string }{
		{"projpage", "org", "ok"},        // an organization role covers every project
		{"projpage", "proj", "ok"},       // a project role covers its project
		{"orgpage", "org", "ok"},         // organization-level page: organization people
		{"orgpage", "proj", "forbidden"}, // project-only people do not see organization pages
		{"projpage", "out", "forbidden"}, // another organization's person
		{"projpage", "old", "login"},     // expired session
		{"projpage", "nobody", "login"},  // unknown token
		{"projpage", "susp", "login"},    // suspended user
		{"openpage", "org", "login"},     // not a members-only page
		{"draftpage", "org", "login"},    // unpublished
		{"missing", "org", "login"},
	} {
		if got := access(c.slug, c.token); got != c.want {
			t.Errorf("%s with %q: %s, want %s", c.slug, c.token, got, c.want)
		}
	}

	if _, err := admin.Exec(ctx, `UPDATE status_pages SET password_hash = '$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA' WHERE slug = 'projpage'`); err == nil {
		t.Fatal("a members-only page with a password was accepted")
	}
}
