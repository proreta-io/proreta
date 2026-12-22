package api_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

const auditPath = "/api/v1/admin/audit-log"

// Only a platform admin session reads the audit log: no organization role, no API token.
func TestIntegrationAdminAuditLogRights(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiauditrights"))
	c := newAdminServer(t, env, &lockedBuffer{})
	owner, csrf, reg := c.register("owner@alpha.example")
	org := reg.body["organization"].(map[string]any)["id"].(string)
	member, _, reg := c.register("member@beta.example")
	memberID := reg.body["user"].(map[string]any)["id"].(string)
	pgtest.MustExec(t, env.AdminConn(t), `INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+org+`', '`+memberID+`', 'member')`,
		`UPDATE sessions SET tenant_id = '`+org+`' WHERE user_id = '`+memberID+`'`)
	if r := c.do(http.MethodGet, "/api/v1/auth/me", "", member); r.body["role"] != "member" {
		t.Fatalf("the member session: %s", r.raw)
	}
	forbidden := func(name string, hdr map[string]string) {
		t.Helper()
		if r := c.do(http.MethodGet, auditPath, "", hdr); r.code != http.StatusForbidden || r.body["type"] != "urn:proreta:problem:forbidden" {
			t.Errorf("%s: %d %s, want 403", name, r.code, r.raw)
		}
	}
	unauthorized := func(name string, hdr map[string]string) {
		t.Helper()
		if r := c.do(http.MethodGet, auditPath, "", hdr); r.code != http.StatusUnauthorized {
			t.Errorf("%s: %d %s, want 401", name, r.code, r.raw)
		}
	}
	token := func(hdr map[string]string) map[string]string {
		t.Helper()
		r := c.do(http.MethodPost, "/api/v1/auth/api-tokens", `{"name":"agent","scope":"read"}`, hdr)
		if r.code != http.StatusCreated {
			t.Fatalf("create token: %d %s", r.code, r.raw)
		}
		return map[string]string{"Authorization": "Bearer " + r.body["token"].(string)}
	}
	forbidden("organization owner", owner)
	forbidden("organization member", member)
	unauthorized("no session", nil)
	unauthorized("API token of an owner", token(withCSRF(owner, csrf)))
	adminCookie, adminCSRF := c.login()
	// Even the token of a platform admin is refused.
	unauthorized("API token of the platform admin", token(withCSRF(adminCookie, adminCSRF)))

	before := countRows(t, env, `SELECT count(*) FROM audit_log`)
	if r := c.do(http.MethodGet, auditPath, "", adminCookie); r.code != http.StatusOK {
		t.Fatalf("platform admin: %d %s", r.code, r.raw)
	}
	if after := countRows(t, env, `SELECT count(*) FROM audit_log`); after != before {
		t.Errorf("reading wrote %d rows", after-before)
	}
}

func TestIntegrationAdminAuditLog(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("apiaudit"))
	c := newAdminServer(t, env, &lockedBuffer{})
	cookie, csrf := c.login()
	const (
		orgA  = "01920000-0000-7000-8000-00000000000a"
		orgB  = "01920000-0000-7000-8000-00000000000b"
		alice = "01920000-0000-7000-8000-0000000000a1"
		gone  = "01920000-0000-7000-8000-0000000000a2"
	)
	row := func(n int) string { return fmt.Sprintf("01920000-0000-7000-8000-0000000001%02d", n) }
	pgtest.MustExec(t, env.AdminConn(t),
		// Beta is a deleted organization: its rows stay readable.
		`INSERT INTO tenants (id, slug, name, status, deleted_at) VALUES ('`+orgA+`', 't-a', 'Alpha', 'active', NULL), ('`+orgB+`', 't-b', 'Beta', 'suspended', now())`,
		`INSERT INTO users (id, email, display_name) VALUES ('`+alice+`', 'alice@alpha.example', 'Alice'), ('`+gone+`', 'gone@beta.example', 'Gone')`,
		// Rows 2, 3 and 4 share one timestamp; all are far older than the rows the setup wrote.
		`INSERT INTO audit_log (id, tenant_id, actor_user_id, action, entity_type, entity_id, metadata, ip, created_at) VALUES
			('`+row(1)+`', '`+orgA+`', '`+alice+`', 'monitor.created', 'monitor', 'm-1', '{"type":"http","count":3}', '203.0.113.7', '2020-01-01T10:00:00.000001Z'),
			('`+row(2)+`', '`+orgA+`', '`+alice+`', 'monitor.updated', 'monitor', 'm-2', '{"fields":["url"]}', '2001:db8::1', '2020-01-02T10:00:00.123456Z'),
			('`+row(3)+`', '`+orgB+`', '`+gone+`', 'admin.plan.created', 'plan', 'gold', '{}', NULL, '2020-01-02T10:00:00.123456Z'),
			('`+row(4)+`', '`+orgB+`', NULL, 'auth.login_failed', 'user', NULL, '{"reason":"unknown_user"}', NULL, '2020-01-02T10:00:00.123456Z'),
			('`+row(5)+`', '`+orgB+`', '`+alice+`', 'monitors.created', 'monitor', 'm-1', '{}', NULL, '2020-01-03T10:00:00Z')`)
	if r := c.do(http.MethodDelete, "/api/v1/admin/users/"+gone, "", withCSRF(cookie, csrf)); r.code != http.StatusNoContent {
		t.Fatalf("delete user: %d %s", r.code, r.raw)
	}
	const old = "to=2021-01-01T00:00:00Z"

	get := func(query string) []map[string]any {
		t.Helper()
		r := c.do(http.MethodGet, auditPath+"?"+query, "", cookie)
		if r.code != http.StatusOK {
			t.Fatalf("%s: %d %s", query, r.code, r.raw)
		}
		var out []map[string]any
		for _, it := range r.body["items"].([]any) {
			out = append(out, it.(map[string]any))
		}
		return out
	}

	t.Run("filters", func(t *testing.T) {
		for _, tc := range []struct {
			query string
			want  []int
		}{
			{"", []int{5, 4, 3, 2, 1}},
			{"organizationId=" + orgA, []int{2, 1}},
			{"organizationId=" + orgB, []int{5, 4, 3}},
			{"action=monitor.created", []int{1}},
			{"action=monitor.", []int{2, 1}},
			// Without the dot the value is a whole action, and "_" is no wildcard.
			{"action=monitor", nil},
			{"action=admin.", []int{3}},
			{"action=m_nitor.", nil},
			{"entityType=plan", []int{3}},
			{"entityId=m-1", []int{5, 1}},
			{"entityType=monitor&entityId=m-2", []int{2}},
			{"actorUserId=" + alice, []int{5, 2, 1}},
			{"actorUserId=" + gone, []int{3}},
			// from is inclusive, to is exclusive.
			{"from=2020-01-02T10:00:00.123456Z", []int{5, 4, 3, 2}},
			{"from=" + url.QueryEscape("2020-01-03T11:00:00+01:00"), []int{5}},
			{"from=2020-01-01T00:00:00Z&to=2020-01-02T10:00:00.123456Z", []int{1}},
			{"organizationId=" + orgB + "&actorUserId=" + alice + "&action=monitors.created&entityType=monitor&entityId=m-1", []int{5}},
			{"organizationId=" + orgA + "&action=admin.", nil},
		} {
			query := tc.query
			if !strings.Contains(query, "to=") {
				query += "&" + old
			}
			var got, want []string
			for _, e := range get(query) {
				got = append(got, e["id"].(string))
			}
			for _, n := range tc.want {
				want = append(want, row(n))
			}
			if !slices.Equal(got, want) {
				t.Errorf("%q: %v, want %v", tc.query, got, want)
			}
		}
	})

	t.Run("fields", func(t *testing.T) {
		rows := get(old)
		check := func(i int, want map[string]any) {
			t.Helper()
			for k, v := range want {
				if got, ok := rows[i][k]; !ok || got != v {
					t.Errorf("row %d: %s = %v (present %v), want %v", 5-i, k, got, ok, v)
				}
			}
		}
		check(4, map[string]any{"organizationId": orgA, "organizationSlug": "t-a", "organizationName": "Alpha",
			"actorUserId": alice, "actorLogin": "alice@alpha.example", "actorDisplayName": "Alice", "actorDeleted": false,
			"action": "monitor.created", "entityType": "monitor", "entityId": "m-1", "ip": "203.0.113.7"})
		if at, err := time.Parse(time.RFC3339Nano, rows[4]["createdAt"].(string)); err != nil || !at.Equal(time.Date(2020, 1, 1, 10, 0, 0, 1000, time.UTC)) {
			t.Errorf("createdAt: %v (err %v)", rows[4]["createdAt"], err)
		}
		if m := rows[4]["metadata"].(map[string]any); m["type"] != "http" || m["count"] != float64(3) {
			t.Errorf("metadata: %v", m)
		}
		check(3, map[string]any{"ip": "2001:db8::1"})
		// The actor was deleted after the action: the id stays, the placeholder address is not shown.
		check(2, map[string]any{"actorUserId": gone, "actorLogin": nil, "actorDisplayName": nil, "actorDeleted": true, "ip": nil})
		check(1, map[string]any{"actorUserId": nil, "actorLogin": nil, "actorDisplayName": nil, "actorDeleted": false, "entityId": nil})
	})

	t.Run("paging over equal timestamps", func(t *testing.T) {
		for limit := 1; limit <= 5; limit++ {
			var got []string
			cursor := ""
			for {
				q := fmt.Sprintf("%s&limit=%d", old, limit)
				if cursor != "" {
					q += "&cursor=" + url.QueryEscape(cursor)
				}
				r := c.do(http.MethodGet, auditPath+"?"+q, "", cookie)
				items, _ := r.body["items"].([]any)
				if r.code != http.StatusOK || len(items) == 0 || len(items) > limit {
					t.Fatalf("%s: %d %s", q, r.code, r.raw)
				}
				for _, it := range items {
					got = append(got, it.(map[string]any)["id"].(string))
				}
				next, _ := r.body["nextCursor"].(string)
				if next == "" {
					break
				}
				cursor = next
			}
			if want := []string{row(5), row(4), row(3), row(2), row(1)}; !slices.Equal(got, want) {
				t.Errorf("limit %d: %v, want %v", limit, got, want)
			}
		}
	})

	t.Run("limits of a page", func(t *testing.T) {
		pgtest.MustExec(t, env.AdminConn(t), `INSERT INTO audit_log (id, tenant_id, action, entity_type, created_at)
			SELECT gen_random_uuid(), '`+orgA+`', 'bulk.row', 'bulk', '2019-01-01T00:00:00Z' FROM generate_series(1, 201)`)
		if n := len(get("action=bulk.row")); n != 100 {
			t.Errorf("default page: %d rows, want 100", n)
		}
		r := c.do(http.MethodGet, auditPath+"?action=bulk.row&limit=200", "", cookie)
		if n := len(r.body["items"].([]any)); n != 200 || r.body["nextCursor"] == nil {
			t.Fatalf("largest page: %d rows, nextCursor %v", n, r.body["nextCursor"])
		}
		if n := len(get("action=bulk.row&limit=200&cursor=" + url.QueryEscape(r.body["nextCursor"].(string)))); n != 1 {
			t.Errorf("last page: %d rows, want 1", n)
		}
	})

	t.Run("invalid parameters", func(t *testing.T) {
		for _, q := range []string{"organizationId=x", "actorUserId=x", "action=%25", "action=A", "entityType=a.b", "entityId=%00", "entityId=%FF", "entityId=a%20b",
			"from=yesterday", "to=2020-01-01", "limit=0", "limit=201", "cursor=nope", "cursor="} {
			rejected(t, c, auditPath+"?"+q, cookie)
		}
	})
}
