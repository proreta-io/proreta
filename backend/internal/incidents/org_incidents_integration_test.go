package incidents_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
)

// qa adds a person with no role and no project, with the given incident access.
func (f *mgr) qa(access string) incidents.Actor {
	id := uuid.New()
	f.exec(`INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'QA')`, id, "qa-"+access+id.String()[:6]+"@example.com")
	f.exec(`INSERT INTO memberships (tenant_id, user_id, role, incident_access) VALUES ($1, $2, NULL, nullif($3, ''))`, tenantA, id, access)
	return incidents.Actor{TenantID: uuid.MustParse(tenantA), UserID: id, Access: authz.Actor{UserID: id, IncidentAccess: access}}
}

// An organization incident has no project and its own ORG numbers; who reads, opens, changes and
// publishes it follows the role, and the incident access gives a person without a project the
// same read or work rights, nothing more.
func TestIntegrationOrganizationIncidents(t *testing.T) {
	f := newMgr(t, "incorg")
	org := func(a incidents.Actor, in incidents.CreateInput) (incidents.Incident, error) {
		in.ProjectID = uuid.Nil
		if in.Title == "" {
			in.Title = "Database down"
		}
		if in.Severity == "" {
			in.Severity = "sev1"
		}
		return f.m.Create(f.ctx, a, in)
	}
	qaRead, qaWork, stranger := f.qa("read"), f.qa("work"), f.qa("")

	first, err := org(f.actor(f.maintainer), incidents.CreateInput{})
	if err != nil {
		t.Fatal(err)
	}
	if first.ProjectID != nil || !first.Organization() || first.Number == nil || *first.Number != 1 {
		t.Fatalf("first = %+v", first)
	}
	if proj := f.create(f.member, incidents.CreateInput{}); proj.Number == nil || *proj.Number != 1 {
		t.Fatalf("project numbering is separate: %+v", proj)
	}
	// Who may open one: an organization member and up, and the access "work"; nobody else.
	for name, a := range map[string]incidents.Actor{"member": f.actor(f.member), "work": qaWork} {
		if _, err := org(a, incidents.CreateInput{}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for name, a := range map[string]incidents.Actor{"viewer": f.actor(f.viewer), "project-only": f.actor(f.projectOnly), "read": qaRead, "none": stranger} {
		if _, err := org(a, incidents.CreateInput{}); err == nil {
			t.Fatalf("%s opened an organization incident", name)
		}
	}
	if _, err := org(f.actor(f.owner), incidents.CreateInput{Source: incidents.SourceSecurity}); err == nil {
		t.Fatal("a security incident without a project")
	} else {
		mustField(t, err, "projectId")
	}

	// Who reads it: everyone who reads incidents somewhere, and the access read/work.
	for name, a := range map[string]incidents.Actor{"viewer": f.actor(f.viewer), "project-only": f.actor(f.projectOnly), "read": qaRead, "work": qaWork} {
		got, err := f.m.Get(f.ctx, a, first.ID)
		if err != nil || got.ID != first.ID {
			t.Fatalf("%s get: %v", name, err)
		}
		list, _, err := f.m.List(f.ctx, a, incidents.ListFilter{Organization: true})
		if err != nil || len(list) != 3 {
			t.Fatalf("%s list = %d, %v", name, len(list), err)
		}
	}
	if _, err := f.m.Get(f.ctx, stranger, first.ID); err == nil {
		t.Fatal("a person with no role and no access read it")
	}
	// A project list shows it only once one of its monitors is linked.
	inProject := func(a incidents.Actor) int {
		list, _, err := f.m.List(f.ctx, a, incidents.ListFilter{ProjectID: &f.project, Source: incidents.SourceManual})
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, in := range list {
			if in.Organization() {
				n++
			}
		}
		return n
	}
	if n := inProject(f.actor(f.owner)); n != 0 {
		t.Fatalf("project list shows %d unlinked organization incidents", n)
	}
	if _, err := f.m.LinkMonitor(f.ctx, f.actor(f.member), first.ID, f.monitor); err != nil {
		t.Fatal(err)
	}
	if n := inProject(f.actor(f.projectOnly)); n != 1 {
		t.Fatalf("project list shows %d linked organization incidents", n)
	}

	// Who changes it: the same people who open it.
	body := incidents.StatusInput{Status: incidents.StatusIdentified, Body: "found it"}
	for name, a := range map[string]incidents.Actor{"viewer": f.actor(f.viewer), "project-only": f.actor(f.projectOnly), "read": qaRead} {
		if _, _, err := f.m.SetStatus(f.ctx, a, first.ID, body); err == nil {
			t.Fatalf("%s changed the status", name)
		}
		if _, err := f.m.PostUpdate(f.ctx, a, first.ID, "hello", incidents.AudienceInternal); err == nil {
			t.Fatalf("%s posted an update", name)
		}
	}
	if _, _, err := f.m.SetStatus(f.ctx, qaWork, first.ID, body); err != nil {
		t.Fatalf("work: %v", err)
	}
	// The access never reaches monitors: a person without a project cannot link one, and cannot
	// name a commander who has no organization-level rights.
	if _, err := f.m.LinkMonitor(f.ctx, qaWork, first.ID, f.monitor); err == nil {
		t.Fatal("linked a monitor of a project the person does not see")
	} else {
		mustField(t, err, "monitorId")
	}
	if _, err := f.m.SetCommander(f.ctx, f.actor(f.owner), first.ID, &f.projectOnly); err == nil {
		t.Fatal("a project-only person as commander")
	} else {
		mustField(t, err, "userId")
	}
	if _, err := f.m.SetCommander(f.ctx, f.actor(f.owner), first.ID, &qaWork.UserID); err != nil {
		t.Fatalf("commander with work access: %v", err)
	}

	// Publishing needs an organization maintainer or owner and an organization status page; a
	// person with the access "work" does not publish.
	orgPage := uuid.New()
	f.exec(`INSERT INTO status_pages (id, tenant_id, slug, title, published) VALUES ($1, $2, 'org-status', 'Org', true)`, orgPage, tenantA)
	f.exec(`UPDATE incidents SET public_title = 'Database outage' WHERE id = $1`, first.ID)
	if _, err := f.m.PublishOnPage(f.ctx, qaWork, first.ID, orgPage, ""); err == nil {
		t.Fatal("work access published")
	}
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.member), first.ID, orgPage, ""); err == nil {
		t.Fatal("a member published")
	}
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), first.ID, f.page, ""); err == nil {
		t.Fatal("published on a project page")
	}
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), first.ID, orgPage, ""); err != nil {
		t.Fatalf("maintainer publish: %v", err)
	}

	// A restricted organization incident stays with its creator, commander, access list and owners.
	vis := incidents.CreateInput{Visibility: incidents.VisibilityRestricted, Title: "Quiet"}
	hidden, err := org(f.actor(f.maintainer), vis)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.viewer), hidden.ID); err == nil {
		t.Fatal("a viewer read a restricted organization incident")
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.owner), hidden.ID); err != nil {
		t.Fatalf("owner: %v", err)
	}
}

// An organization incident lists the projects it affects: each shows it, its channels (and the
// organization-wide ones) get the opening message once, and a project linked later is told then.
func TestIntegrationAffectedProjects(t *testing.T) {
	f := newMgr(t, "incaffected")
	f.exec(`UPDATE tenants SET plan_key = 'internal' WHERE id = $1`, tenantA)
	web := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Web', 'web')`, web, tenantA)
	channel := func(project any) uuid.UUID {
		t.Helper()
		id := uuid.New()
		f.exec(`INSERT INTO notification_channels (id, tenant_id, type, config_encrypted, name, project_id, events) VALUES ($1, $2, 'slack_webhook', '\x01', $3, $4, ARRAY['incident_opened'])`,
			id, tenantA, id.String(), project)
		return id
	}
	inDefault, inWeb, orgWide := channel(f.project), channel(web), channel(nil)
	sent := func(incident uuid.UUID) map[uuid.UUID]int {
		t.Helper()
		rows, err := f.admin.Query(f.ctx, `SELECT channel_id FROM notification_deliveries WHERE incident_id = $1 AND kind = 'incident_opened'`, incident)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got := map[uuid.UUID]int{}
		for rows.Next() {
			var c uuid.UUID
			if err := rows.Scan(&c); err != nil {
				t.Fatal(err)
			}
			got[c]++
		}
		return got
	}
	maint := f.actor(f.maintainer)
	created, err := f.m.Create(f.ctx, maint, incidents.CreateInput{Title: "Cascade", Severity: "sev1", ProjectIDs: []uuid.UUID{f.project}})
	if err != nil {
		t.Fatal(err)
	}
	if len(created.AffectedProjectIDs) != 1 || created.AffectedProjectIDs[0] != f.project {
		t.Fatalf("affected = %v", created.AffectedProjectIDs)
	}
	if got := sent(created.ID); got[orgWide] != 1 || got[inDefault] != 1 || len(got) != 2 {
		t.Fatalf("opening went to %v", got)
	}
	// Linking a second project tells that project only; linking it again changes nothing.
	for i := 0; i < 2; i++ {
		if _, err := f.m.LinkProject(f.ctx, maint, created.ID, web); err != nil {
			t.Fatal(err)
		}
	}
	if got := sent(created.ID); got[inWeb] != 1 || got[orgWide] != 1 || got[inDefault] != 1 {
		t.Fatalf("after linking web: %v", got)
	}
	// The project list shows it, and a page of a linked project may publish it.
	list, _, err := f.m.List(f.ctx, f.actor(f.projectOnly), incidents.ListFilter{ProjectID: &f.project})
	if err != nil || len(list) != 1 || !list[0].Organization() {
		t.Fatalf("project list: %v %v", list, err)
	}
	f.exec(`UPDATE incidents SET public_title = 'Outage' WHERE id = $1`, created.ID)
	if _, err := f.m.PublishOnPage(f.ctx, maint, created.ID, f.page, ""); err != nil {
		t.Fatalf("publish on a linked project's page: %v", err)
	}
	// Rules: a project incident has no affected projects; an unseen project is refused; unlinking works.
	proj := f.create(f.member, incidents.CreateInput{})
	if _, err := f.m.LinkProject(f.ctx, f.actor(f.member), proj.ID, web); err == nil {
		t.Fatal("a project incident took an affected project")
	} else {
		mustField(t, err, "incidentId")
	}
	if _, err := f.m.LinkProject(f.ctx, f.actor(f.projectOnly), created.ID, web); err == nil {
		t.Fatal("a project-only person linked")
	}
	out, err := f.m.UnlinkProject(f.ctx, maint, created.ID, web)
	if err != nil || len(out.AffectedProjectIDs) != 1 {
		t.Fatalf("unlink: %v %v", out.AffectedProjectIDs, err)
	}
	if _, err := f.m.UnlinkProject(f.ctx, maint, created.ID, web); err == nil {
		t.Fatal("unlinked twice")
	}
}
