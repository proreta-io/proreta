package incidents_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/queries"
	"github.com/proreta-io/proreta/backend/internal/statuspages/statuspagesdb"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// mgr is the fixture of the incident management tests: two tenants, the default project of A,
// people with each role, a monitor and a status page of that project.
type mgr struct {
	t        *testing.T
	ctx      context.Context
	env      *pgtest.Env
	admin    *pgx.Conn
	api      *db.Pool
	m        *incidents.Manager
	project  uuid.UUID
	projectB uuid.UUID
	monitor  uuid.UUID
	page     uuid.UUID
	// People of tenant A: organization roles, and one with a role in the project only.
	owner, maintainer, member, member2, viewer, projectOnly uuid.UUID
	// ownerB is the owner of tenant B.
	ownerB uuid.UUID
}

func newMgr(t *testing.T, name string) *mgr {
	t.Helper()
	env := pgtest.New(t, pgtest.DBName(name))
	f := &mgr{t: t, ctx: context.Background(), env: env, admin: env.AdminConn(t), api: env.Pool(t, env.APIURL, 16)}
	f.m = incidents.NewManager(f.api)
	pgtest.MustExec(t, f.admin, `INSERT INTO tenants (id, slug, name) VALUES ('`+tenantA+`', 'a', 'A'), ('`+tenantB+`', 'b', 'B')`)
	f.project = f.scalarUUID(`SELECT id FROM projects WHERE tenant_id = $1 AND is_default`, tenantA)
	f.projectB = f.scalarUUID(`SELECT id FROM projects WHERE tenant_id = $1 AND is_default`, tenantB)
	people := []struct {
		id     *uuid.UUID
		tenant string
		role   string
	}{{&f.owner, tenantA, "owner"}, {&f.maintainer, tenantA, "maintainer"}, {&f.member, tenantA, "member"}, {&f.member2, tenantA, "member"},
		{&f.viewer, tenantA, "viewer"}, {&f.projectOnly, tenantA, ""}, {&f.ownerB, tenantB, "owner"}}
	for i, p := range people {
		*p.id = uuid.New()
		f.exec(`INSERT INTO users (id, email, display_name) VALUES ($1, $2, $3)`, *p.id, fmt.Sprintf("p%d@example.com", i), fmt.Sprintf("Person %d", i))
		role := any(p.role)
		if p.role == "" {
			role = nil
		}
		f.exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, $3)`, p.tenant, *p.id, role)
	}
	f.exec(`INSERT INTO project_members (tenant_id, project_id, user_id, role) VALUES ($1, $2, $3, 'member')`, tenantA, f.project, f.projectOnly)
	f.monitor = uuid.New()
	f.exec(`INSERT INTO monitors (id, tenant_id, project_id, name, config) VALUES ($1, $2, $3, 'Shop', '{"url":"https://example.com"}')`, f.monitor, tenantA, f.project)
	f.exec(`INSERT INTO monitor_state (tenant_id, monitor_id) VALUES ($1, $2)`, tenantA, f.monitor)
	f.page = uuid.New()
	f.exec(`INSERT INTO status_pages (id, tenant_id, slug, title, project_id, published) VALUES ($1, $2, 'acme-status', 'Acme', $3, true)`, f.page, tenantA, f.project)
	return f
}

func (f *mgr) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.admin.Exec(f.ctx, sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

func (f *mgr) scalarUUID(sql string, args ...any) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	if err := f.admin.QueryRow(f.ctx, sql, args...).Scan(&id); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	return id
}

func (f *mgr) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.admin.QueryRow(f.ctx, sql, args...).Scan(&n); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// actor builds the actor of a person of tenant A with its organization role (or, for projectOnly,
// its project role).
func (f *mgr) actor(user uuid.UUID) incidents.Actor {
	roles := map[uuid.UUID]authz.Role{f.owner: authz.Owner, f.maintainer: authz.Maintainer, f.member: authz.Member, f.member2: authz.Member, f.viewer: authz.Viewer}
	a := incidents.Actor{TenantID: uuid.MustParse(tenantA), UserID: user, Access: authz.Actor{UserID: user, Role: roles[user], Projects: map[uuid.UUID]authz.Role{}}}
	if user == f.projectOnly {
		a.Access.Projects[f.project] = authz.Member
	}
	return a
}

func (f *mgr) actorB() incidents.Actor {
	return incidents.Actor{TenantID: uuid.MustParse(tenantB), UserID: f.ownerB, Access: authz.Actor{UserID: f.ownerB, Role: authz.Owner}}
}

func (f *mgr) create(by uuid.UUID, in incidents.CreateInput) incidents.Incident {
	f.t.Helper()
	if in.ProjectID == uuid.Nil {
		in.ProjectID = f.project
	}
	if in.Title == "" {
		in.Title = "Checkout fails"
	}
	if in.Severity == "" {
		in.Severity = "sev2"
	}
	got, err := f.m.Create(f.ctx, f.actor(by), in)
	if err != nil {
		f.t.Fatalf("create: %v", err)
	}
	return got
}

func mustErr(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func mustField(t *testing.T, err error, field string) {
	t.Helper()
	var verr *validation.Error
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v, want a validation error on %s", err, field)
	}
	for _, fe := range verr.Fields {
		if fe.Field == field {
			return
		}
	}
	t.Fatalf("validation error %v has no %s", verr, field)
}

func TestIntegrationManualIncidentLifecycle(t *testing.T) {
	f := newMgr(t, "incmanual")
	in := f.create(f.member, incidents.CreateInput{PublicTitle: "Checkout is slow", Summary: "orders fail", Tags: []string{"Payments", "db"},
		MonitorIDs: []uuid.UUID{f.monitor}})
	if in.Source != incidents.SourceManual || in.Status != incidents.StatusInvestigating || *in.Number != 1 || in.Visibility != incidents.VisibilityTenant ||
		in.AcknowledgedAt == nil || in.Version != 1 || *in.ProjectID != f.project || strings.Join(in.Tags, ",") != "db,payments" ||
		len(in.MonitorIDs) != 1 || in.MonitorIDs[0] != f.monitor {
		t.Fatalf("created: %+v", in)
	}
	// Validation and permissions of create.
	_, err := f.m.Create(f.ctx, f.actor(f.viewer), incidents.CreateInput{ProjectID: f.project, Title: "x", Severity: "sev1"})
	mustErr(t, err, authz.ErrProjectForbidden)
	_, err = f.m.Create(f.ctx, f.actor(f.member), incidents.CreateInput{ProjectID: f.project, Severity: "sev1"})
	mustField(t, err, "title")
	_, err = f.m.Create(f.ctx, f.actor(f.member), incidents.CreateInput{ProjectID: f.projectB, Title: "x", Severity: "sev1"})
	mustField(t, err, "projectId")
	_, err = f.m.Create(f.ctx, f.actor(f.member), incidents.CreateInput{ProjectID: f.project, Title: "x", Severity: "sev1", Status: incidents.StatusResolved})
	mustField(t, err, "status")

	// Optimistic concurrency on details.
	title := "Checkout fails for card payments"
	sev := "sev1"
	up, err := f.m.Update(f.ctx, f.actor(f.member2), in.ID, incidents.UpdateInput{Version: in.Version, Title: &title, Severity: &sev})
	if err != nil || up.Title != title || up.Severity != "sev1" || up.Version != 2 {
		t.Fatalf("update: %+v %v", up, err)
	}
	_, err = f.m.Update(f.ctx, f.actor(f.member2), in.ID, incidents.UpdateInput{Version: in.Version, Title: &title})
	mustErr(t, err, incidents.ErrConflict)
	vis := incidents.VisibilityRestricted
	_, err = f.m.Update(f.ctx, f.actor(f.member2), in.ID, incidents.UpdateInput{Version: up.Version, Visibility: &vis})
	mustErr(t, err, authz.ErrProjectForbidden)
	_, err = f.m.Update(f.ctx, f.actor(f.viewer), in.ID, incidents.UpdateInput{Version: up.Version, Title: &title})
	mustErr(t, err, authz.ErrProjectForbidden)

	// Status flow: identified, mitigated, back to investigating, then resolved by the creator only
	// (or a commander or incident.manage).
	for _, s := range []string{incidents.StatusIdentified, incidents.StatusMitigated, incidents.StatusInvestigating} {
		if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member2), in.ID, incidents.StatusInput{Status: s, Body: "now " + s, Audience: incidents.AudiencePublic}); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	_, _, err = f.m.SetStatus(f.ctx, f.actor(f.member2), in.ID, incidents.StatusInput{Status: incidents.StatusResolved})
	mustErr(t, err, authz.ErrProjectForbidden)
	res, ev, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved, Body: "fixed"})
	if err != nil || res.Status != incidents.StatusResolved || res.ResolveReason != incidents.ReasonManual || res.ResolvedAt == nil ||
		res.MitigatedAt == nil || ev.Kind != "status_changed" {
		t.Fatalf("resolve: %+v %+v %v", res, ev, err)
	}
	_, _, err = f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusInvestigating})
	mustErr(t, err, incidents.ErrResolved)

	// Updates and notes on the timeline; a resolved incident can still be annotated.
	if _, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "All good again", incidents.AudiencePublic); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "root cause is the db pool", incidents.AudienceInternal); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.PostUpdate(f.ctx, f.actor(f.viewer), in.ID, "x", incidents.AudiencePublic)
	mustErr(t, err, authz.ErrProjectForbidden)
	_, err = f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, " ", incidents.AudiencePublic)
	mustField(t, err, "body")
	_, err = f.m.AddEvidence(f.ctx, f.actor(f.member), in.ID, "access log export", strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.m.AddEvidence(f.ctx, f.actor(f.member), in.ID, "x", "nothex")
	mustField(t, err, "sha256")

	events, next, err := f.m.ListEvents(f.ctx, f.actor(f.viewer), in.ID, false, pagecursor.Page{})
	if err != nil || next != "" {
		t.Fatal(err, next)
	}
	var kinds []string
	for _, e := range events {
		kinds = append(kinds, e.Kind+"/"+e.Audience)
	}
	want := "created/internal,severity_changed/internal,details_changed/internal,status_changed/public,status_changed/public,status_changed/public," +
		"status_changed/internal,update_posted/public,note_added/internal,evidence_added/internal"
	if got := strings.Join(kinds, ","); got != want {
		t.Fatalf("timeline:\n got %s\nwant %s", got, want)
	}
	if events[0].ActorLabel == "" || events[0].ActorUserID == nil || *events[0].ActorUserID != f.member {
		t.Fatalf("created by: %+v", events[0])
	}
	public, _, err := f.m.ListEvents(f.ctx, f.actor(f.viewer), in.ID, true, pagecursor.Page{Limit: 2})
	if err != nil || len(public) != 2 || public[0].Audience != incidents.AudiencePublic {
		t.Fatalf("public page: %+v %v", public, err)
	}
	// Audit rows: one per change.
	if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_type = 'incident' AND entity_id = $1`, in.ID.String()); n < 9 {
		t.Fatalf("audit rows: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.status_changed' AND metadata->>'to' = 'resolved'`); n != 1 {
		t.Fatalf("resolve audit: %d", n)
	}

	// Acknowledge, commander, tags and monitor links.
	second := f.create(f.member, incidents.CreateInput{Status: incidents.StatusOpen})
	if second.AcknowledgedAt != nil || *second.Number != 2 {
		t.Fatalf("open incident: %+v", second)
	}
	ack, err := f.m.Acknowledge(f.ctx, f.actor(f.member2), second.ID)
	if err != nil || ack.AcknowledgedAt == nil {
		t.Fatal(ack, err)
	}
	if again, err := f.m.Acknowledge(f.ctx, f.actor(f.member2), second.ID); err != nil || !again.AcknowledgedAt.Equal(*ack.AcknowledgedAt) {
		t.Fatal(again, err)
	}
	if c, err := f.m.SetCommander(f.ctx, f.actor(f.member), second.ID, &f.projectOnly); err != nil || *c.CommanderUserID != f.projectOnly {
		t.Fatal(c, err)
	}
	_, err = f.m.SetCommander(f.ctx, f.actor(f.member), second.ID, &f.ownerB)
	mustField(t, err, "userId")
	_, err = f.m.SetTags(f.ctx, f.actor(f.member), second.ID, []string{"Bad Tag"})
	mustField(t, err, "tags")
	if tg, err := f.m.SetTags(f.ctx, f.actor(f.member), second.ID, []string{"b", "a", "a"}); err != nil || strings.Join(tg.Tags, ",") != "a,b" {
		t.Fatal(tg, err)
	}
	if l, err := f.m.LinkMonitor(f.ctx, f.actor(f.member), second.ID, f.monitor); err != nil || len(l.MonitorIDs) != 1 {
		t.Fatal(l, err)
	}
	if l, err := f.m.UnlinkMonitor(f.ctx, f.actor(f.member), second.ID, f.monitor); err != nil || len(l.MonitorIDs) != 0 {
		t.Fatal(l, err)
	}
	_, err = f.m.UnlinkMonitor(f.ctx, f.actor(f.member), second.ID, f.monitor)
	mustErr(t, err, incidents.ErrNotFound)
	_, err = f.m.LinkMonitor(f.ctx, f.actor(f.member), second.ID, uuid.New())
	mustField(t, err, "monitorId")

	// Lists: filters, mine and pages.
	all, next, err := f.m.List(f.ctx, f.actor(f.viewer), incidents.ListFilter{Page: pagecursor.Page{Limit: 1}})
	if err != nil || len(all) != 1 || all[0].ID != second.ID || next == "" {
		t.Fatalf("page 1: %v %s %v", all, next, err)
	}
	pos, _ := pagecursor.Decode(next)
	rest, next, err := f.m.List(f.ctx, f.actor(f.viewer), incidents.ListFilter{Page: pagecursor.Page{Limit: 1, After: &pos}})
	if err != nil || len(rest) != 1 || rest[0].ID != in.ID || next != "" {
		t.Fatalf("page 2: %v %s %v", rest, next, err)
	}
	if mine, _, _ := f.m.List(f.ctx, f.actor(f.projectOnly), incidents.ListFilter{Mine: true}); len(mine) != 1 || mine[0].ID != second.ID {
		t.Fatalf("mine of the commander: %v", mine)
	}
	if res, _, _ := f.m.List(f.ctx, f.actor(f.owner), incidents.ListFilter{Status: incidents.StatusResolved}); len(res) != 1 || res[0].ID != in.ID {
		t.Fatalf("resolved filter: %v", res)
	}
}

// Restricted incidents are seen only by their creator, their commander, the access list and the
// organization owners, in every read: get, list, stats, timeline, follow-ups, postmortem, findings
// and the dashboard and status page queries outside this module.
func TestIntegrationRestrictedVisibility(t *testing.T) {
	f := newMgr(t, "increstricted")
	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity, Title: "Leaked token", CommanderUserID: &f.member2,
		MonitorIDs: []uuid.UUID{f.monitor}})
	if sec.Visibility != incidents.VisibilityRestricted || sec.AwareAt == nil {
		t.Fatalf("security incident: %+v", sec)
	}
	if err := f.m.GrantAccess(f.ctx, f.actor(f.member), sec.ID, f.viewer); !errors.Is(err, authz.ErrProjectForbidden) {
		t.Fatalf("member grants access: %v", err)
	}
	if err := f.m.GrantAccess(f.ctx, f.actor(f.owner), sec.ID, f.viewer); err != nil {
		t.Fatal(err)
	}
	if err := f.m.GrantAccess(f.ctx, f.actor(f.owner), sec.ID, f.ownerB); err == nil {
		t.Fatal("access granted to a person of another organization")
	}
	if _, err := f.m.AddFollowup(f.ctx, f.actor(f.member), sec.ID, incidents.FollowupInput{Title: ptr("Rotate keys")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PutPostmortem(f.ctx, f.actor(f.member), sec.ID, incidents.PostmortemInput{BodyMD: "internal"}); err != nil {
		t.Fatal(err)
	}
	fnd, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: "Token in logs", Severity: "high", IncidentID: &sec.ID})
	if err != nil || fnd.Number != 1 {
		t.Fatal(fnd, err)
	}
	// An automatic incident of the same monitor, visible to all.
	auto := uuid.New()
	f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, reason) VALUES ($1, $2, $3, now() - interval '1 hour', 'timeout')`, auto, tenantA, f.monitor)
	f.exec(`INSERT INTO incident_monitors (tenant_id, incident_id, monitor_id) VALUES ($1, $2, $3)`, tenantA, auto, f.monitor)

	from, to := time.Now().Add(-24*time.Hour), time.Now().Add(time.Hour)
	for _, c := range []struct {
		name string
		who  uuid.UUID
		sees bool
	}{
		{"creator", f.member, true}, {"commander", f.member2, true}, {"access list", f.viewer, true}, {"organization owner", f.owner, true},
		{"organization maintainer", f.maintainer, false}, {"project member", f.projectOnly, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := f.actor(c.who)
			_, err := f.m.Get(f.ctx, a, sec.ID)
			if (err == nil) != c.sees || (err != nil && !errors.Is(err, incidents.ErrNotFound)) {
				t.Fatalf("get: %v", err)
			}
			list, _, err := f.m.List(f.ctx, a, incidents.ListFilter{})
			if err != nil || (len(list) == 2) != c.sees {
				t.Fatalf("list: %d %v", len(list), err)
			}
			src, _, _ := f.m.List(f.ctx, a, incidents.ListFilter{Source: incidents.SourceSecurity})
			if (len(src) == 1) != c.sees {
				t.Fatalf("list by source: %d", len(src))
			}
			st, err := f.m.Stats(f.ctx, a, &f.project, from, to)
			if err != nil {
				t.Fatal(err)
			}
			wantTotal := 1
			if c.sees {
				wantTotal = 2
			}
			if st.Total != wantTotal || st.Open != wantTotal || (st.BySource[incidents.SourceSecurity] == 1) != c.sees ||
				len(st.Recurrence) != 1 || st.Recurrence[0].Incidents != wantTotal {
				t.Fatalf("stats: %+v", st)
			}
			org, _ := f.m.Stats(f.ctx, a, nil, from, to)
			if org.Total != wantTotal {
				t.Fatalf("organization stats: %+v", org)
			}
			if _, _, err := f.m.ListEvents(f.ctx, a, sec.ID, false, pagecursor.Page{}); (err == nil) != c.sees {
				t.Fatalf("events: %v", err)
			}
			if _, err := f.m.ListFollowups(f.ctx, a, sec.ID); (err == nil) != c.sees {
				t.Fatalf("follow-ups: %v", err)
			}
			if _, err := f.m.ListDeadlines(f.ctx, a, sec.ID); (err == nil) != c.sees {
				t.Fatalf("deadlines: %v", err)
			}
			if _, err := f.m.GetPostmortem(f.ctx, a, sec.ID); (err == nil) != c.sees {
				t.Fatalf("postmortem: %v", err)
			}
			if _, err := f.m.PostUpdate(f.ctx, a, sec.ID, "x", incidents.AudienceInternal); (err == nil) != (c.sees && c.who != f.viewer) {
				t.Fatalf("update: %v", err)
			}
			// Findings: security.read (maintainer and up), the creator and those who see the incident.
			_, err = f.m.GetFinding(f.ctx, a, fnd.ID)
			wantFinding := c.sees || c.who == f.maintainer
			if (err == nil) != wantFinding {
				t.Fatalf("finding: %v", err)
			}
			fl, _, _ := f.m.ListFindings(f.ctx, a, incidents.FindingFilter{})
			if (len(fl) == 1) != wantFinding {
				t.Fatalf("findings: %d", len(fl))
			}
		})
	}
	// The maintainer can be let in by the access list.
	if err := f.m.GrantAccess(f.ctx, f.actor(f.owner), sec.ID, f.maintainer); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.maintainer), sec.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.m.RevokeAccess(f.ctx, f.actor(f.owner), sec.ID, f.maintainer); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.maintainer), sec.ID); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("after revoke: %v", err)
	}
	if acc, err := f.m.ListAccess(f.ctx, f.actor(f.owner), sec.ID); err != nil || len(acc) != 1 || acc[0].UserID != f.viewer {
		t.Fatal(acc, err)
	}

	// Outside the module: the monitor's incident list and the status page read automatic
	// incidents only, even though the security incident links the monitor.
	q := queries.New(f.api, clock.System{})
	list, err := q.Incidents(f.ctx, uuid.MustParse(tenantA), authz.Scope{All: true}, f.monitor)
	if err != nil || len(list) != 1 || list[0].ID != auto {
		t.Fatalf("dashboard incidents of the monitor: %+v %v", list, err)
	}
	err = db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantA), func(tx pgx.Tx) error {
		rows, err := statuspagesdb.New(tx).RecentIncidents(f.ctx, statuspagesdb.RecentIncidentsParams{TenantID: uuid.MustParse(tenantA), PageID: f.page,
			MonitorIds: []uuid.UUID{f.monitor}, Since: &from})
		if err != nil {
			return err
		}
		if len(rows) != 1 || rows[0].ID != auto {
			return fmt.Errorf("status page incidents: %+v", rows)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Every new table is isolated by tenant: tenant B sees none of A's rows, and the manager refuses
// A's ids for B's actor.
func TestIntegrationIncidentManagementRLS(t *testing.T) {
	f := newMgr(t, "incrls")
	in := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity, Tags: []string{"x"}, MonitorIDs: []uuid.UUID{f.monitor}})
	if err := f.m.GrantAccess(f.ctx, f.actor(f.owner), in.ID, f.viewer); err != nil {
		t.Fatal(err)
	}
	pub := "Degraded"
	cur, _ := f.m.Get(f.ctx, f.actor(f.owner), in.ID)
	if _, err := f.m.Update(f.ctx, f.actor(f.owner), in.ID, incidents.UpdateInput{Version: cur.Version, PublicTitle: &pub}); err != nil {
		t.Fatal(err)
	}
	// A restricted incident is never published by the service; the row is written directly so the
	// table's isolation is checked too.
	f.exec(`INSERT INTO incident_status_pages (tenant_id, incident_id, status_page_id) VALUES ($1, $2, $3)`, tenantA, in.ID, f.page)
	fu, err := f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: ptr("Fix")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{BodyMD: "x"}); err != nil {
		t.Fatal(err)
	}
	dl, err := f.m.AddDeadline(f.ctx, f.actor(f.member), in.ID, incidents.DeadlineInput{Preset: incidents.PresetGDPR72h})
	if err != nil {
		t.Fatal(err)
	}
	fnd, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: "x", Severity: "low"})
	if err != nil {
		t.Fatal(err)
	}
	tables := []string{"incidents", "incident_events", "incident_access", "incident_status_pages", "incident_tags", "incident_followups",
		"postmortems", "security_findings", "incident_deadlines", "incident_counters", "incident_monitors"}
	for _, table := range tables {
		n := 0
		err := db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantB), func(tx pgx.Tx) error {
			return tx.QueryRow(f.ctx, `SELECT count(*) FROM `+table).Scan(&n)
		})
		if err != nil || n != 0 {
			t.Errorf("tenant B sees %d rows of %s (%v)", n, table, err)
		}
		m := 0
		err = db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantA), func(tx pgx.Tx) error {
			return tx.QueryRow(f.ctx, `SELECT count(*) FROM `+table).Scan(&m)
		})
		if err != nil || m == 0 {
			t.Errorf("tenant A sees %d rows of %s (%v)", m, table, err)
		}
		// Without a tenant nothing is visible either.
		err = db.WithTx(f.ctx, f.api, func(tx pgx.Tx) error { return tx.QueryRow(f.ctx, `SELECT count(*) FROM `+table).Scan(&n) })
		if err != nil || n != 0 {
			t.Errorf("no tenant sees %d rows of %s (%v)", n, table, err)
		}
	}
	// Writing a row of tenant A from tenant B's transaction fails the policy.
	err = db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantB), func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx, `INSERT INTO incident_tags (tenant_id, incident_id, tag) VALUES ($1, $2, 'y')`, tenantA, in.ID)
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "row-level security") {
		t.Fatalf("cross-tenant insert: %v", err)
	}
	b := f.actorB()
	_, err = f.m.Get(f.ctx, b, in.ID)
	mustErr(t, err, incidents.ErrNotFound)
	_, err = f.m.UpdateFollowup(f.ctx, b, in.ID, fu.ID, incidents.FollowupInput{Title: ptr("y")})
	mustErr(t, err, incidents.ErrNotFound)
	_, err = f.m.CompleteDeadline(f.ctx, b, in.ID, dl.ID)
	mustErr(t, err, incidents.ErrNotFound)
	_, err = f.m.GetFinding(f.ctx, b, fnd.ID)
	mustErr(t, err, incidents.ErrNotFound)
	if l, _, _ := f.m.List(f.ctx, b, incidents.ListFilter{}); len(l) != 0 {
		t.Fatalf("tenant B lists %d incidents", len(l))
	}
	// Tenant B cannot use A's monitor or page, nor create in A's project.
	_, err = f.m.Create(f.ctx, b, incidents.CreateInput{ProjectID: f.project, Title: "x", Severity: "sev1"})
	mustField(t, err, "projectId")
	bin, err := f.m.Create(f.ctx, b, incidents.CreateInput{ProjectID: f.projectB, Title: "x", Severity: "sev1", PublicTitle: "x"})
	if err != nil || *bin.Number != 1 {
		t.Fatalf("tenant B numbers start at 1: %+v %v", bin, err)
	}
	_, err = f.m.LinkMonitor(f.ctx, b, bin.ID, f.monitor)
	mustField(t, err, "monitorId")
	_, err = f.m.PublishOnPage(f.ctx, b, bin.ID, f.page, "")
	mustErr(t, err, incidents.ErrNotFound)
}

// The timeline is append-only for every role, the table owner included; only the two definer
// functions change rows, and only their columns.
func TestIntegrationIncidentEventsAppendOnly(t *testing.T) {
	f := newMgr(t, "incappend")
	in := f.create(f.member, incidents.CreateInput{})
	ev, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "secret customer name", incidents.AudiencePublic)
	if err != nil {
		t.Fatal(err)
	}
	inTenant := func(url, stmt string) error {
		conn := f.env.Conn(t, url)
		// proreta_owner has a connection limit of 3, so do not hold one until the test ends.
		defer func() { _ = conn.Close(f.ctx) }()
		tx, err := conn.Begin(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(f.ctx) }()
		if _, err := tx.Exec(f.ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantA); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(f.ctx, stmt)
		return err
	}
	for _, stmt := range []string{
		`UPDATE incident_events SET body = 'x'`,
		`DELETE FROM incident_events`,
		`TRUNCATE incident_events`,
	} {
		for _, url := range []string{f.env.APIURL, f.env.WorkerURL} {
			if err := inTenant(url, stmt); err == nil || !strings.Contains(err.Error(), "permission denied") {
				t.Errorf("%s as runtime role: %v", stmt, err)
			}
		}
		// The owner path (definer functions run as the owner) is stopped by the trigger.
		if err := inTenant(f.env.OwnerURL, stmt); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s as owner: %v", stmt, err)
		}
	}
	// The erase mode allows only the actor columns; the redact mode only text and data.
	for _, stmt := range []string{
		`SELECT set_config('proreta.incident_events_change', 'erase', true); UPDATE incident_events SET body = 'x', actor_user_id = NULL, actor_label = ''`,
		`SELECT set_config('proreta.incident_events_change', 'redact', true); UPDATE incident_events SET actor_label = 'x', redacted_at = now(), body = '', data = '{}'`,
		`SELECT set_config('proreta.incident_events_change', 'erase', true); DELETE FROM incident_events`,
	} {
		if err := inTenant(f.env.OwnerURL, stmt); err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: %v", stmt, err)
		}
	}
	if n := f.count(`SELECT count(*) FROM incident_events WHERE body = 'secret customer name'`); n != 1 {
		t.Fatalf("entry changed: %d", n)
	}

	// Redaction: incident.manage only, text and data gone, a marker entry added, once.
	_, err = f.m.Redact(f.ctx, f.actor(f.member), in.ID, ev.ID, "names a customer")
	mustErr(t, err, authz.ErrProjectForbidden)
	_, err = f.m.Redact(f.ctx, f.actor(f.maintainer), in.ID, ev.ID, "")
	mustField(t, err, "reason")
	marker, err := f.m.Redact(f.ctx, f.actor(f.maintainer), in.ID, ev.ID, "names a customer")
	if err != nil || marker.Kind != "redacted" || marker.Data["eventId"] != ev.ID.String() {
		t.Fatalf("redact: %+v %v", marker, err)
	}
	var body string
	var redacted bool
	if err := f.admin.QueryRow(f.ctx, `SELECT body, redacted_at IS NOT NULL FROM incident_events WHERE id = $1`, ev.ID).Scan(&body, &redacted); err != nil ||
		body != "" || !redacted {
		t.Fatalf("redacted row: %q %v %v", body, redacted, err)
	}
	if n := f.count(`SELECT count(*) FROM incident_events WHERE body LIKE '%secret customer%' OR data::text LIKE '%secret customer%'`); n != 0 {
		t.Fatalf("original kept in %d rows", n)
	}
	_, err = f.m.Redact(f.ctx, f.actor(f.maintainer), in.ID, ev.ID, "again")
	mustErr(t, err, incidents.ErrInvalidTransition)
	created := f.scalarUUID(`SELECT id FROM incident_events WHERE incident_id = $1 AND kind = 'created'`, in.ID)
	_, err = f.m.Redact(f.ctx, f.actor(f.maintainer), in.ID, created, "x")
	mustErr(t, err, incidents.ErrInvalidTransition)
	// Another tenant's definer call does not reach the row.
	err = db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantB), func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(f.ctx, `SELECT incident_event_redact($1, $2)`, marker.ID, f.ownerB).Scan(&ok); err != nil {
			return err
		}
		if ok {
			return errors.New("tenant B redacted an entry of tenant A")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	// Erasure: deleting a user (the status change admin_delete_user makes) anonymises the entries in
	// every organization and keeps them.
	inB, err := f.m.Create(f.ctx, f.actorB(), incidents.CreateInput{ProjectID: f.projectB, Title: "B", Severity: "sev3"})
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'member')`, tenantB, f.member)
	mb := incidents.Actor{TenantID: uuid.MustParse(tenantB), UserID: f.member, Access: authz.Actor{UserID: f.member, Role: authz.Member}}
	if _, err := f.m.PostUpdate(f.ctx, mb, inB.ID, "from B", incidents.AudienceInternal); err != nil {
		t.Fatal(err)
	}
	before := f.count(`SELECT count(*) FROM incident_events`)
	mine := f.count(`SELECT count(*) FROM incident_events WHERE actor_user_id = $1`, f.member)
	if mine < 3 {
		t.Fatalf("entries of the member: %d", mine)
	}
	f.exec(`UPDATE users SET status = 'deleted', deleted_at = now(), display_name = '' WHERE id = $1`, f.member)
	if n := f.count(`SELECT count(*) FROM incident_events WHERE actor_user_id = $1 OR actor_label = 'Person 2'`, f.member); n != 0 {
		t.Fatalf("%d entries still name the deleted user", n)
	}
	if n := f.count(`SELECT count(*) FROM incident_events`); n != before {
		t.Fatalf("erasure removed entries: %d -> %d", before, n)
	}
	if n := f.count(`SELECT count(*) FROM incident_events WHERE actor_user_id IS NULL AND actor_label = '' AND body = 'from B'`); n != 1 {
		t.Fatalf("tenant B entry not anonymised: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM incident_events WHERE actor_user_id = $1`, f.maintainer); n == 0 {
		t.Fatal("other people's entries were anonymised")
	}
}

// Numbers are unique and gapless per project under concurrent creates; concurrent status changes
// with the same version let exactly one through.
func TestIntegrationIncidentConcurrency(t *testing.T) {
	f := newMgr(t, "incconcurrency")
	const n = 20
	var wg sync.WaitGroup
	nums := make(chan string, n)
	errs := make(chan error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			src := incidents.SourceManual
			if i%2 == 0 {
				src = incidents.SourceSecurity
			}
			in, err := f.m.Create(f.ctx, f.actor(f.member), incidents.CreateInput{ProjectID: f.project, Title: "x", Severity: "sev3", Source: src})
			if err != nil {
				errs <- err
				return
			}
			nums <- fmt.Sprint(in.NumberKind, *in.Number)
		}()
	}
	wg.Wait()
	close(nums)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	// Security incidents count apart from manual ones: 1..n/2 in each counter.
	seen := map[string]bool{}
	for x := range nums {
		if seen[x] {
			t.Fatalf("number %s repeated", x)
		}
		seen[x] = true
	}
	for i := 1; i <= n/2; i++ {
		for _, kind := range []string{incidents.NumberIncident, incidents.NumberRestricted} {
			if !seen[fmt.Sprint(kind, i)] {
				t.Fatalf("number %s%d missing: %v", kind, i, seen)
			}
		}
	}
	if len(seen) != n {
		t.Fatalf("%d numbers", len(seen))
	}
	// Findings count separately.
	fnd, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: "x", Severity: "low"})
	if err != nil || fnd.Number != 1 {
		t.Fatal(fnd, err)
	}

	in := f.create(f.member, incidents.CreateInput{})
	results := make(chan error, 8)
	for _, s := range []string{incidents.StatusIdentified, incidents.StatusMitigated, incidents.StatusIdentified, incidents.StatusMitigated,
		incidents.StatusIdentified, incidents.StatusMitigated, incidents.StatusIdentified, incidents.StatusMitigated} {
		go func() {
			v := in.Version
			_, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: s, Version: &v})
			results <- err
		}()
	}
	ok := 0
	for range 8 {
		err := <-results
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, incidents.ErrConflict):
			t.Fatalf("concurrent status change: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d status changes with the same version went through", ok)
	}
	// Concurrent resolves without a version: one resolves, the others find it resolved.
	for range 4 {
		go func() {
			_, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved})
			results <- err
		}()
	}
	ok = 0
	for range 4 {
		err := <-results
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, incidents.ErrResolved):
			t.Fatalf("concurrent resolve: %v", err)
		}
	}
	if ok != 1 || f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = 'status_changed' AND data->>'to' = 'resolved'`, in.ID) != 1 {
		t.Fatalf("%d resolves", ok)
	}
}

// Manual incidents link monitors through incident_monitors, so the one-open-incident index of the
// automatic ones is untouched; the automatic incident itself cannot be changed by hand.
func TestIntegrationManualAndAutomaticCoexist(t *testing.T) {
	f := newMgr(t, "inccoexist")
	auto := uuid.New()
	f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, reason) VALUES ($1, $2, $3, now(), 'timeout')`, auto, tenantA, f.monitor)
	f.exec(`INSERT INTO incident_monitors (tenant_id, incident_id, monitor_id) VALUES ($1, $2, $3)`, tenantA, auto, f.monitor)
	for range 2 {
		f.create(f.member, incidents.CreateInput{MonitorIDs: []uuid.UUID{f.monitor}})
	}
	if _, err := f.admin.Exec(f.ctx, `INSERT INTO incidents (id, tenant_id, monitor_id, started_at) VALUES ($1, $2, $3, now())`, uuid.New(), tenantA, f.monitor); err == nil ||
		!strings.Contains(err.Error(), "incidents_one_open_per_monitor_idx") {
		t.Fatalf("second automatic incident: %v", err)
	}
	got, err := f.m.Get(f.ctx, f.actor(f.viewer), auto)
	if err != nil || got.Source != incidents.SourceMonitor || got.Status != incidents.StatusOpen || *got.ProjectID != f.project || got.Number != nil {
		t.Fatalf("automatic incident: %+v %v", got, err)
	}
	_, _, err = f.m.SetStatus(f.ctx, f.actor(f.owner), auto, incidents.StatusInput{Status: incidents.StatusResolved})
	mustErr(t, err, incidents.ErrAutomatic)
	_, err = f.m.UnlinkMonitor(f.ctx, f.actor(f.owner), auto, f.monitor)
	mustErr(t, err, incidents.ErrAutomatic)
	// Publishing is for manual incidents; an automatic one is on the pages that list its monitor already.
	_, err = f.m.PublishOnPage(f.ctx, f.actor(f.owner), auto, f.page, "")
	mustField(t, err, "statusPageId")
	// Annotations are allowed.
	sev, title := "sev2", "Shop down"
	if up, err := f.m.Update(f.ctx, f.actor(f.member), auto, incidents.UpdateInput{Version: got.Version, Severity: &sev, Title: &title}); err != nil || up.Severity != "sev2" {
		t.Fatal(up, err)
	}
	if _, err := f.m.Acknowledge(f.ctx, f.actor(f.member), auto); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PostUpdate(f.ctx, f.actor(f.member), auto, "looking", incidents.AudiencePublic); err != nil {
		t.Fatal(err)
	}
	// The worker's resolve still works and derives the status; the manual ones stay open.
	f.exec(`UPDATE incidents SET resolved_at = now(), resolve_reason = 'recovered' WHERE id = $1`, auto)
	if n := f.count(`SELECT count(*) FROM incidents WHERE id = $1 AND status = 'resolved'`, auto); n != 1 {
		t.Fatal("status not derived from resolved_at")
	}
	if n := f.count(`SELECT count(*) FROM incidents WHERE source = 'manual' AND status <> 'resolved'`); n != 2 {
		t.Fatalf("manual incidents: %d", n)
	}
	// The project of a monitor incident follows the monitor.
	other := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Other', 'other')`, other, tenantA)
	f.exec(`UPDATE monitors SET project_id = $1 WHERE id = $2`, other, f.monitor)
	if got, _ := f.m.Get(f.ctx, f.actor(f.owner), auto); *got.ProjectID != other {
		t.Fatalf("project after the move: %v", got.ProjectID)
	}
}

func TestIntegrationDeadlines(t *testing.T) {
	f := newMgr(t, "incdeadlines")
	aware := time.Date(2026, 11, 30, 8, 0, 0, 0, time.UTC)
	in := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity, AwareAt: &aware})
	d, err := f.m.AddDeadline(f.ctx, f.actor(f.member), in.ID, incidents.DeadlineInput{Preset: incidents.PresetGDPR72h})
	if err != nil || !d.DueAt.Equal(aware.Add(72*time.Hour)) || d.Label == "" {
		t.Fatalf("gdpr: %+v %v", d, err)
	}
	if d, err := f.m.AddDeadline(f.ctx, f.actor(f.member), in.ID, incidents.DeadlineInput{Preset: incidents.PresetNIS2Final1m}); err != nil ||
		!d.DueAt.Equal(time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("nis2 final: %+v %v", d, err)
	}
	_, err = f.m.AddDeadline(f.ctx, f.actor(f.member), in.ID, incidents.DeadlineInput{Preset: incidents.PresetCRAFinal14d})
	mustField(t, err, "preset")
	_, err = f.m.AddDeadline(f.ctx, f.actor(f.member), in.ID, incidents.DeadlineInput{Preset: "dora_4h"})
	mustField(t, err, "preset")
	_, err = f.m.AddDeadline(f.ctx, f.actor(f.viewer), in.ID, incidents.DeadlineInput{Preset: incidents.PresetGDPR72h})
	mustErr(t, err, incidents.ErrNotFound) // the viewer does not even see the restricted incident
	if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusMitigated}); err != nil {
		t.Fatal(err)
	}
	cur, _ := f.m.Get(f.ctx, f.actor(f.member), in.ID)
	if d, err := f.m.AddDeadline(f.ctx, f.actor(f.member), in.ID, incidents.DeadlineInput{Preset: incidents.PresetCRAFinal14d}); err != nil ||
		!d.DueAt.Equal(cur.MitigatedAt.Add(14*24*time.Hour)) {
		t.Fatalf("cra final: %+v %v", d, err)
	}
	done, err := f.m.CompleteDeadline(f.ctx, f.actor(f.member), in.ID, d.ID)
	if err != nil || done.DoneAt == nil || *done.DoneBy != f.member {
		t.Fatal(done, err)
	}
	_, err = f.m.CompleteDeadline(f.ctx, f.actor(f.member), in.ID, d.ID)
	mustErr(t, err, incidents.ErrInvalidTransition)
	other := f.create(f.member, incidents.CreateInput{})
	_, err = f.m.CompleteDeadline(f.ctx, f.actor(f.member), other.ID, d.ID)
	mustErr(t, err, incidents.ErrNotFound)
	// Cap.
	due := time.Now().Add(time.Hour)
	for i := 0; i < incidents.MaxDeadlines; i++ {
		if _, err := f.m.AddDeadline(f.ctx, f.actor(f.member), other.ID, incidents.DeadlineInput{Preset: incidents.PresetCustom, Label: "x", DueAt: &due}); err != nil {
			t.Fatal(i, err)
		}
	}
	_, err = f.m.AddDeadline(f.ctx, f.actor(f.member), other.ID, incidents.DeadlineInput{Preset: incidents.PresetCustom, Label: "x", DueAt: &due})
	mustErr(t, err, incidents.ErrLimit)
	list, err := f.m.ListDeadlines(f.ctx, f.actor(f.member), in.ID)
	if err != nil || len(list) != 3 || !list[0].DueAt.Before(list[1].DueAt) {
		t.Fatal(list, err)
	}
}

func TestIntegrationPostmortemFlow(t *testing.T) {
	f := newMgr(t, "incpostmortem")
	in := f.create(f.member, incidents.CreateInput{})
	_, err := f.m.GetPostmortem(f.ctx, f.actor(f.viewer), in.ID)
	mustErr(t, err, incidents.ErrNotFound)
	_, err = f.m.PutPostmortem(f.ctx, f.actor(f.viewer), in.ID, incidents.PostmortemInput{BodyMD: incidents.PostmortemTemplate})
	mustErr(t, err, authz.ErrProjectForbidden)
	_, err = f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{BodyMD: "[x](javascript:alert(1))"})
	mustField(t, err, "bodyMd")
	// Creating with a version: the postmortem does not exist yet, so the current version is 0.
	_, err = f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{Version: 3, BodyMD: "x"})
	if cerr := (*incidents.ConflictError)(nil); !errors.As(err, &cerr) || cerr.Current != 0 {
		t.Fatalf("create with a version: %v", err)
	}
	pm, err := f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{BodyMD: incidents.PostmortemTemplate})
	if err != nil || pm.Status != incidents.PostmortemDraft || pm.Version != 1 || pm.TemplateVersion != incidents.PostmortemTemplateVersion {
		t.Fatal(pm, err)
	}
	_, err = f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{BodyMD: "x"})
	mustErr(t, err, incidents.ErrConflict)
	if pm, err = f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{Version: 1, BodyMD: "internal"}); err != nil {
		t.Fatal(err)
	}
	if pm, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInReview, pm.Version); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemApproved, pm.Version)
	mustErr(t, err, incidents.ErrPostmortemRule) // not resolved
	if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved}); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemApproved, pm.Version)
	mustErr(t, err, authz.ErrProjectForbidden)
	_, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemPublished, pm.Version)
	mustErr(t, err, incidents.ErrPostmortemRule) // in_review cannot jump to published
	if pm, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemApproved, pm.Version); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{Version: pm.Version, BodyMD: "edit"})
	mustErr(t, err, incidents.ErrPostmortemRule)
	_, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemPublished, pm.Version)
	mustErr(t, err, incidents.ErrPostmortemRule) // no public text
	if pm, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemDraft, pm.Version); err != nil {
		t.Fatal(err)
	}
	if pm, err = f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{Version: pm.Version, BodyMD: "internal", PublicBodyMD: "What happened"}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{incidents.PostmortemInReview, incidents.PostmortemApproved} {
		if pm, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, s, pm.Version); err != nil {
			t.Fatal(s, err)
		}
	}
	_, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemPublished, pm.Version)
	mustErr(t, err, incidents.ErrPostmortemRule) // on no status page
	// Publishing on a page needs a public title, incident.manage and statuspage.manage.
	_, err = f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, "")
	mustField(t, err, "publicTitle")
	cur, _ := f.m.Get(f.ctx, f.actor(f.maintainer), in.ID)
	pub := "Checkout outage"
	if _, err := f.m.Update(f.ctx, f.actor(f.maintainer), in.ID, incidents.UpdateInput{Version: cur.Version, PublicTitle: &pub}); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.PublishOnPage(f.ctx, f.actor(f.member), in.ID, f.page, "")
	mustErr(t, err, authz.ErrProjectForbidden)
	if p, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, ""); err != nil || len(p.PageIDs) != 1 {
		t.Fatal(p, err)
	}
	_, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemPublished, pm.Version-1)
	mustErr(t, err, incidents.ErrConflict)
	if pm, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemPublished, pm.Version); err != nil || pm.PublishedAt == nil {
		t.Fatal(pm, err)
	}
	if got, err := f.m.GetPostmortem(f.ctx, f.actor(f.viewer), in.ID); err != nil || got.Status != incidents.PostmortemPublished || got.PublicBodyMD != "What happened" {
		t.Fatal(got, err)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.postmortem_published'`); n != 1 {
		t.Fatalf("publish audit: %d", n)
	}
	// Taking it back unpublishes it.
	if pm, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, incidents.PostmortemDraft, pm.Version); err != nil || pm.PublishedAt != nil {
		t.Fatal(pm, err)
	}
	if p, err := f.m.UnpublishFromPage(f.ctx, f.actor(f.maintainer), in.ID, f.page); err != nil || len(p.PageIDs) != 0 {
		t.Fatal(p, err)
	}
}

func TestIntegrationFollowupsAndCaps(t *testing.T) {
	f := newMgr(t, "incfollowups")
	in := f.create(f.member, incidents.CreateInput{})
	_, err := f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: ptr("Add alert"), ExternalURL: ptr("http://tracker.example.com/1")})
	mustField(t, err, "externalUrl")
	_, err = f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: ptr("x"), OwnerUserID: &f.ownerB})
	mustField(t, err, "ownerUserId")
	due := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	fu, err := f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: ptr("Add alert"), OwnerUserID: &f.member2,
		ExternalURL: ptr("https://tracker.example.com/1"), DueOn: &due})
	if err != nil || fu.Status != incidents.FollowupOutstanding || !fu.DueOn.Equal(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)) {
		t.Fatal(fu, err)
	}
	done, err := f.m.UpdateFollowup(f.ctx, f.actor(f.member2), in.ID, fu.ID, incidents.FollowupInput{Status: ptr(incidents.FollowupCompleted)})
	if err != nil || done.CompletedAt == nil {
		t.Fatal(done, err)
	}
	nd, err := f.m.UpdateFollowup(f.ctx, f.actor(f.member2), in.ID, fu.ID, incidents.FollowupInput{Status: ptr(incidents.FollowupNotDoing), ClearOwner: true, ClearDueOn: true})
	if err != nil || nd.CompletedAt != nil || nd.OwnerUserID != nil || nd.DueOn != nil {
		t.Fatal(nd, err)
	}
	_, err = f.m.UpdateFollowup(f.ctx, f.actor(f.member2), in.ID, fu.ID, incidents.FollowupInput{Status: ptr("deleted")})
	mustField(t, err, "status")
	_, err = f.m.UpdateFollowup(f.ctx, f.actor(f.viewer), in.ID, fu.ID, incidents.FollowupInput{Title: ptr("y")})
	mustErr(t, err, authz.ErrProjectForbidden)
	for i := 1; i < incidents.MaxFollowups; i++ {
		if _, err := f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: ptr(fmt.Sprint("item ", i))}); err != nil {
			t.Fatal(i, err)
		}
	}
	_, err = f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: ptr("one too many")})
	mustErr(t, err, incidents.ErrLimit)
	if list, err := f.m.ListFollowups(f.ctx, f.actor(f.viewer), in.ID); err != nil || len(list) != incidents.MaxFollowups || list[0].ID != fu.ID {
		t.Fatal(len(list), err)
	}

	// Timeline cap: fill up to the limit, then a further update is refused but a redaction still works.
	ev := f.create(f.member, incidents.CreateInput{})
	have := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind <> 'created'`, ev.ID)
	f.exec(`INSERT INTO incident_events (id, tenant_id, incident_id, kind, body)
		SELECT gen_random_uuid(), $1, $2, 'note_added', 'n' FROM generate_series(1, $3)`, tenantA, ev.ID, incidents.MaxEvents-have-1)
	last, err := f.m.PostUpdate(f.ctx, f.actor(f.member), ev.ID, "the last one", incidents.AudienceInternal)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.m.PostUpdate(f.ctx, f.actor(f.member), ev.ID, "over", incidents.AudienceInternal)
	mustErr(t, err, incidents.ErrLimit)
	if _, err := f.m.Redact(f.ctx, f.actor(f.owner), ev.ID, last.ID, "typo with a name"); err != nil {
		t.Fatal(err)
	}
	_, err = f.m.PostUpdate(f.ctx, f.actor(f.member), ev.ID, strings.Repeat("a", incidents.MaxEventBody+1), incidents.AudienceInternal)
	mustField(t, err, "body")
	// Tags.
	many := make([]string, incidents.MaxTags+1)
	for i := range many {
		many[i] = fmt.Sprint("t", i)
	}
	_, err = f.m.SetTags(f.ctx, f.actor(f.member), ev.ID, many)
	mustField(t, err, "tags")
}

func TestIntegrationIncidentStats(t *testing.T) {
	f := newMgr(t, "incstats")
	base := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	// Three resolved manual incidents with acknowledge after 1, 2, 3 minutes and resolve after 10,
	// 20, 30 minutes, one open sev1, one outside the period.
	for i := 1; i <= 3; i++ {
		start := base.Add(time.Duration(i) * time.Hour)
		in := f.create(f.member, incidents.CreateInput{StartedAt: &start, Severity: "sev3", Status: incidents.StatusOpen})
		f.exec(`UPDATE incidents SET acknowledged_at = started_at + $2 * interval '1 minute', mitigated_at = started_at + $2 * interval '5 minutes',
			resolved_at = started_at + $2 * interval '10 minutes', resolve_reason = 'manual' WHERE id = $1`, in.ID, i)
	}
	start := base.Add(5 * time.Hour)
	f.create(f.member, incidents.CreateInput{StartedAt: &start, Severity: "sev1", Status: incidents.StatusOpen})
	old := base.Add(-48 * time.Hour)
	f.create(f.member, incidents.CreateInput{StartedAt: &old})
	st, err := f.m.Stats(f.ctx, f.actor(f.viewer), &f.project, base, base.Add(24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st.Total != 4 || st.Open != 1 || st.BySeverity["sev3"] != 3 || st.BySeverity["sev1"] != 1 || st.BySource[incidents.SourceManual] != 4 {
		t.Fatalf("counts: %+v", st)
	}
	if *st.ResolveP50 != 20*time.Minute || *st.AcknowledgeP50 != 2*time.Minute || *st.MitigateP50 != 10*time.Minute {
		t.Fatalf("medians: %v %v %v", *st.ResolveP50, *st.AcknowledgeP50, *st.MitigateP50)
	}
	if p90 := *st.ResolveP90; p90 <= 20*time.Minute || p90 > 30*time.Minute {
		t.Fatalf("p90: %v", p90)
	}
	empty, err := f.m.Stats(f.ctx, f.actor(f.viewer), nil, base.Add(-24*365*time.Hour), base.Add(-24*364*time.Hour))
	if err != nil || empty.Total != 0 || empty.ResolveP50 != nil {
		t.Fatalf("empty period: %+v %v", empty, err)
	}
	_, err = f.m.Stats(f.ctx, f.actor(f.viewer), nil, base, base)
	mustField(t, err, "to")
	// A project of another organization reads as an empty one.
	if other, err := f.m.Stats(f.ctx, f.actor(f.viewer), &f.projectB, base, base.Add(24*time.Hour)); err != nil || other.Total != 0 {
		t.Fatalf("other organization's project: %+v %v", other, err)
	}
}
