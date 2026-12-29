package incidents_test

import (
	"errors"
	"strings"
	"testing"
	"time"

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

// secure adds a person with no role and no project, with the given security access.
func (f *mgr) secure(access string) incidents.Actor {
	id := uuid.New()
	f.exec(`INSERT INTO users (id, email, display_name) VALUES ($1, $2, 'SEC')`, id, "sec-"+access+id.String()[:6]+"@example.com")
	f.exec(`INSERT INTO memberships (tenant_id, user_id, role, security_access) VALUES ($1, $2, NULL, nullif($3, ''))`, tenantA, id, access)
	return incidents.Actor{TenantID: uuid.MustParse(tenantA), UserID: id, Access: authz.Actor{UserID: id, SecurityAccess: access}}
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

	// Who reads it: the organization roles and the access read/work; a project role only reads
	// those that list its project.
	for name, a := range map[string]incidents.Actor{"viewer": f.actor(f.viewer), "read": qaRead, "work": qaWork} {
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
	if _, err := f.m.Get(f.ctx, f.actor(f.projectOnly), first.ID); err == nil {
		t.Fatal("a project-only person read an organization incident that does not list its project")
	}
	if list, _, err := f.m.List(f.ctx, f.actor(f.projectOnly), incidents.ListFilter{Organization: true}); err != nil || len(list) != 0 {
		t.Fatalf("project-only list = %d, %v", len(list), err)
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
	if got, err := f.m.Get(f.ctx, f.actor(f.projectOnly), first.ID); err != nil || got.ID != first.ID {
		t.Fatalf("project-only get of a listed incident: %v", err)
	}
	if list, _, err := f.m.List(f.ctx, f.actor(f.projectOnly), incidents.ListFilter{Organization: true}); err != nil || len(list) != 1 {
		t.Fatalf("project-only list = %d, %v", len(list), err)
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
	// Linked after the end, for the record: nobody is told that a finished incident opened.
	if _, _, err := f.m.SetStatus(f.ctx, maint, created.ID, incidents.StatusInput{Status: incidents.StatusResolved}); err != nil {
		t.Fatal(err)
	}
	before := sent(created.ID)[inWeb]
	if _, err := f.m.LinkProject(f.ctx, maint, created.ID, web); err != nil {
		t.Fatal(err)
	}
	if got := sent(created.ID)[inWeb]; got != before {
		t.Fatalf("linking a resolved incident sent %d messages", got-before)
	}
}

// Security findings and security incidents may belong to the whole organization: owners,
// maintainers and the security access read them all (restricted or not), "work" also opens and
// changes them, and the project and incident roles reach none of it.
func TestIntegrationOrganizationSecurity(t *testing.T) {
	f := newMgr(t, "incsec")
	secRead, secWork, stranger, qaWork := f.secure("read"), f.secure("work"), f.secure(""), f.qa("work")
	maint := f.actor(f.maintainer)

	finding := func(a incidents.Actor, in incidents.FindingInput) (incidents.Finding, error) {
		in.ProjectID = uuid.Nil
		if in.Title == "" {
			in.Title = "Leaked key in CI"
		}
		in.Severity = "high"
		return f.m.CreateFinding(f.ctx, a, in)
	}
	// Who may add one: maintainer and up, and the access work.
	first, err := finding(maint, incidents.FindingInput{})
	if err != nil {
		t.Fatal(err)
	}
	if first.ProjectID != nil || first.Number != 1 {
		t.Fatalf("first finding = %+v", first)
	}
	if second, err := finding(secWork, incidents.FindingInput{}); err != nil || second.Number != 2 {
		t.Fatalf("work: %+v %v", second, err)
	}
	for name, a := range map[string]incidents.Actor{"member": f.actor(f.member), "viewer": f.actor(f.viewer), "project-only": f.actor(f.projectOnly),
		"read": secRead, "none": stranger, "incident work": qaWork} {
		if _, err := finding(a, incidents.FindingInput{}); err == nil {
			t.Fatalf("%s added an organization finding", name)
		}
	}
	// Who reads and lists them.
	for name, a := range map[string]incidents.Actor{"owner": f.actor(f.owner), "maintainer": maint, "read": secRead, "work": secWork} {
		if got, err := f.m.GetFinding(f.ctx, a, first.ID); err != nil || got.ID != first.ID {
			t.Fatalf("%s get: %v", name, err)
		}
		if list, _, err := f.m.ListFindings(f.ctx, a, incidents.FindingFilter{}); err != nil || len(list) != 2 {
			t.Fatalf("%s list = %d, %v", name, len(list), err)
		}
		if st, err := f.m.FindingStats(f.ctx, a, nil); err != nil || st.Total != 2 {
			t.Fatalf("%s stats = %+v, %v", name, st, err)
		}
	}
	for name, a := range map[string]incidents.Actor{"member": f.actor(f.member), "viewer": f.actor(f.viewer), "project-only": f.actor(f.projectOnly), "none": stranger, "incident work": qaWork} {
		if _, err := f.m.GetFinding(f.ctx, a, first.ID); err == nil {
			t.Fatalf("%s read an organization finding", name)
		}
		if list, _, err := f.m.ListFindings(f.ctx, a, incidents.FindingFilter{}); err != nil || len(list) != 0 {
			t.Fatalf("%s list = %d, %v", name, len(list), err)
		}
	}
	// Changing: work yes, read no; an assignee must work on organization security.
	upd := incidents.FindingInput{Version: first.Version, Title: "Leaked key", Severity: "high", Status: "triaged"}
	if _, err := f.m.UpdateFinding(f.ctx, secRead, first.ID, upd); err == nil {
		t.Fatal("read changed a finding")
	}
	upd.AssigneeUserID = &f.member
	if _, err := f.m.UpdateFinding(f.ctx, secWork, first.ID, upd); err == nil {
		t.Fatal("assigned a plain member")
	} else {
		mustField(t, err, "assigneeUserId")
	}
	upd.AssigneeUserID = &secWork.UserID
	if got, err := f.m.UpdateFinding(f.ctx, secWork, first.ID, upd); err != nil || got.Status != "triaged" {
		t.Fatalf("update: %+v %v", got, err)
	}

	// A security incident of the organization: restricted, numbered apart, read by the access.
	open := func(a incidents.Actor) (incidents.Incident, error) {
		return f.m.Create(f.ctx, a, incidents.CreateInput{Source: incidents.SourceSecurity, Title: "Breach", Severity: "sev1"})
	}
	inc, err := open(secWork)
	if err != nil {
		t.Fatal(err)
	}
	if inc.ProjectID != nil || !inc.OrgSecurity() || inc.Visibility != incidents.VisibilityRestricted || inc.NumberKind != incidents.NumberRestricted || *inc.Number != 1 {
		t.Fatalf("incident = %+v", inc)
	}
	if _, err := open(maint); err != nil {
		t.Fatal(err)
	}
	for name, a := range map[string]incidents.Actor{"member": f.actor(f.member), "viewer": f.actor(f.viewer), "read": secRead, "none": stranger, "incident work": qaWork} {
		if _, err := open(a); err == nil {
			t.Fatalf("%s opened a security incident", name)
		}
	}
	for name, a := range map[string]incidents.Actor{"owner": f.actor(f.owner), "maintainer": maint, "read": secRead, "work": secWork} {
		if got, err := f.m.Get(f.ctx, a, inc.ID); err != nil || got.ID != inc.ID {
			t.Fatalf("%s get incident: %v", name, err)
		}
		if list, _, err := f.m.List(f.ctx, a, incidents.ListFilter{Source: incidents.SourceSecurity}); err != nil || len(list) != 2 {
			t.Fatalf("%s incident list = %d, %v", name, len(list), err)
		}
	}
	for name, a := range map[string]incidents.Actor{"member": f.actor(f.member), "viewer": f.actor(f.viewer), "project-only": f.actor(f.projectOnly), "none": stranger, "incident work": qaWork} {
		if _, err := f.m.Get(f.ctx, a, inc.ID); err == nil {
			t.Fatalf("%s read an organization security incident", name)
		}
		if list, _, err := f.m.List(f.ctx, a, incidents.ListFilter{Source: incidents.SourceSecurity}); err != nil || len(list) != 0 {
			t.Fatalf("%s incident list = %d, %v", name, len(list), err)
		}
	}
	// The security access does not open the ordinary organization incidents.
	if _, err := f.m.Create(f.ctx, secWork, incidents.CreateInput{Title: "Outage", Severity: "sev2"}); err == nil {
		t.Fatal("security access opened an ordinary organization incident")
	}
	manual, err := f.m.Create(f.ctx, maint, incidents.CreateInput{Title: "Outage", Severity: "sev2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Get(f.ctx, secRead, manual.ID); err == nil {
		t.Fatal("security access read an ordinary organization incident")
	}
	// A finding links to an organization security incident, and the work access changes the incident.
	link := incidents.FindingInput{Version: 3, Title: "Leaked key", Severity: "high", Status: "triaged", AssigneeUserID: &secWork.UserID, IncidentID: &inc.ID}
	if got, err := f.m.GetFinding(f.ctx, secWork, first.ID); err != nil {
		t.Fatal(err)
	} else {
		link.Version = got.Version
	}
	if got, err := f.m.UpdateFinding(f.ctx, secWork, first.ID, link); err != nil || got.IncidentID == nil {
		t.Fatalf("link: %+v %v", got, err)
	}
	if _, err := f.m.Archive(f.ctx, secRead, inc.ID, true); err == nil {
		t.Fatal("read archived an incident")
	}
}

// An organization security incident that everybody may see by its visibility still needs the
// security access: the list, the counts and the bulk archive follow the same rule as Get.
func TestIntegrationOrganizationSecurityUnrestricted(t *testing.T) {
	f := newMgr(t, "incsecopen")
	maint, viewer, member := f.actor(f.maintainer), f.actor(f.viewer), f.actor(f.member)
	inc, err := f.m.Create(f.ctx, maint, incidents.CreateInput{Source: incidents.SourceSecurity, Title: "Breach", Severity: "sev1", Visibility: incidents.VisibilityTenant})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.m.SetStatus(f.ctx, maint, inc.ID, incidents.StatusInput{Status: incidents.StatusResolved}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.LinkMonitor(f.ctx, maint, inc.ID, f.monitor); err != nil {
		t.Fatal(err)
	}
	from, to := time.Now().Add(-24*time.Hour), time.Now().Add(time.Hour)
	for name, c := range map[string]struct {
		a    incidents.Actor
		want int
	}{"viewer": {viewer, 0}, "member": {member, 0}, "maintainer": {maint, 1}, "security read": {f.secure("read"), 1}} {
		if _, err := f.m.Get(f.ctx, c.a, inc.ID); (err == nil) != (c.want == 1) {
			t.Fatalf("%s get: %v", name, err)
		}
		if list, _, err := f.m.List(f.ctx, c.a, incidents.ListFilter{}); err != nil || len(list) != c.want {
			t.Fatalf("%s list = %d, %v", name, len(list), err)
		}
		if st, err := f.m.Stats(f.ctx, c.a, nil, from, to); err != nil || st.Total != c.want || (name != "security read" && len(st.Recurrence) != c.want) {
			t.Fatalf("%s stats = %+v, %v", name, st, err)
		}
	}
	// A restricted one also counts for a maintainer who did not open it.
	f.exec(`UPDATE incidents SET visibility = 'restricted', created_by = $1 WHERE id = $2`, f.owner, inc.ID)
	if st, err := f.m.Stats(f.ctx, maint, nil, from, to); err != nil || st.Total != 1 || len(st.Recurrence) != 1 {
		t.Fatalf("restricted stats = %+v, %v", st, err)
	}
	f.exec(`UPDATE incidents SET visibility = 'tenant' WHERE id = $1`, inc.ID)
	if n, err := f.m.ArchiveResolved(f.ctx, member, nil, nil); err != nil || n != 0 {
		t.Fatalf("member archived %d, %v", n, err)
	}
	if n, err := f.m.ArchiveResolved(f.ctx, maint, nil, nil); err != nil || n != 1 {
		t.Fatalf("maintainer archived %d, %v", n, err)
	}
}

// A finding is readable through its incident only by a person who may read that incident.
func TestIntegrationFindingThroughHiddenIncident(t *testing.T) {
	f := newMgr(t, "incsechidden")
	inc := f.create(f.maintainer, incidents.CreateInput{})
	if inc.ProjectID == nil {
		t.Fatal("want an incident of a project")
	}
	found, err := f.m.CreateFinding(f.ctx, f.actor(f.maintainer), incidents.FindingInput{ProjectID: uuid.Nil, Title: "SQLi", Severity: "high", IncidentID: &inc.ID})
	if err != nil {
		t.Fatal(err)
	}
	other := f.qa("")
	other.Access.Projects = map[uuid.UUID]authz.Role{uuid.New(): authz.Viewer}
	same := f.qa("")
	same.Access.Projects = map[uuid.UUID]authz.Role{*inc.ProjectID: authz.Viewer}
	for name, c := range map[string]struct {
		a    incidents.Actor
		want int
	}{"another project": {other, 0}, "the incident's project": {same, 1}, "viewer": {f.actor(f.viewer), 1}} {
		if _, err := f.m.GetFinding(f.ctx, c.a, found.ID); (err == nil) != (c.want == 1) {
			t.Fatalf("%s get: %v", name, err)
		}
		if list, _, err := f.m.ListFindings(f.ctx, c.a, incidents.FindingFilter{}); err != nil || len(list) != c.want {
			t.Fatalf("%s list = %d, %v", name, len(list), err)
		}
		if st, err := f.m.FindingStats(f.ctx, c.a, nil); err != nil || st.Total != c.want {
			t.Fatalf("%s stats = %+v, %v", name, st, err)
		}
	}
}

// The access "work" writes the postmortem of an organization incident, "read" only reads it.
func TestIntegrationOrganizationPostmortemAccess(t *testing.T) {
	f := newMgr(t, "incpm")
	qaRead, qaWork := f.qa("read"), f.qa("work")
	inc, err := f.m.Create(f.ctx, f.actor(f.maintainer), incidents.CreateInput{Title: "Outage", Severity: "sev2"})
	if err != nil {
		t.Fatal(err)
	}
	in := incidents.PostmortemInput{BodyMD: "What happened"}
	if _, err := f.m.PutPostmortem(f.ctx, qaRead, inc.ID, in); err == nil {
		t.Fatal("read wrote a postmortem")
	}
	if _, err := f.m.PutPostmortem(f.ctx, qaWork, inc.ID, in); err != nil {
		t.Fatalf("work: %v", err)
	}
	if _, err := f.m.GetPostmortem(f.ctx, qaRead, inc.ID); err != nil {
		t.Fatalf("read: %v", err)
	}
}

// A commander or a follow-up owner must be able to change incidents where the incident lives: a
// viewer, who only sees the project, is refused (it would also show a restricted incident to them).
func TestIntegrationCommanderNeedsWorkRights(t *testing.T) {
	f := newMgr(t, "inccmd")
	maint := f.actor(f.maintainer)
	in := incidents.CreateInput{ProjectID: f.project, Title: "Outage", Severity: "sev2", CommanderUserID: &f.viewer}
	if _, err := f.m.Create(f.ctx, maint, in); err == nil {
		t.Fatal("a viewer was made commander")
	} else {
		mustField(t, err, "commanderUserId")
	}
	in.Source, in.CommanderUserID = incidents.SourceSecurity, &f.viewer
	if _, err := f.m.Create(f.ctx, maint, in); err == nil {
		t.Fatal("a viewer was made commander of a security incident")
	}
	// A security incident of the organization needs a commander who works on organization security.
	org := incidents.CreateInput{Source: incidents.SourceSecurity, Title: "Breach", Severity: "sev1", CommanderUserID: &f.member}
	if _, err := f.m.Create(f.ctx, maint, org); err == nil {
		t.Fatal("a plain member was made commander of an organization security incident")
	} else {
		mustField(t, err, "commanderUserId")
	}
	in.Source, in.CommanderUserID = incidents.SourceManual, &f.member
	if _, err := f.m.Create(f.ctx, maint, in); err != nil {
		t.Fatalf("a member as commander: %v", err)
	}
	inc := f.create(f.member, incidents.CreateInput{})
	if _, err := f.m.SetCommander(f.ctx, maint, inc.ID, &f.viewer); err == nil {
		t.Fatal("SetCommander accepted a viewer")
	}
	title := "Fix"
	if _, err := f.m.AddFollowup(f.ctx, maint, inc.ID, incidents.FollowupInput{Title: &title, OwnerUserID: &f.viewer}); err == nil {
		t.Fatal("a viewer owns a follow-up")
	}
}

// A person who reads an organization incident is told what it is about by name, whatever projects
// they are in, and can see who may be named on it.
func TestIntegrationOrganizationReferences(t *testing.T) {
	f := newMgr(t, "increfs")
	maint := f.actor(f.maintainer)
	inc, err := f.m.Create(f.ctx, maint, incidents.CreateInput{Title: "Cascade", Severity: "sev1", ProjectIDs: []uuid.UUID{f.project}, MonitorIDs: []uuid.UUID{f.monitor}})
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE incidents SET public_title = 'Outage' WHERE id = $1`, inc.ID)
	f.exec(`UPDATE status_pages SET published = true WHERE id = $1`, f.page)
	if _, err := f.m.PublishOnPage(f.ctx, maint, inc.ID, f.page, ""); err != nil {
		t.Fatal(err)
	}
	qa := f.qa("read")
	got, err := f.m.Get(f.ctx, qa, inc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Refs.Monitors) != 1 || got.Refs.Monitors[0].Name == "" || got.Refs.Monitors[0].ProjectName == "" ||
		len(got.Refs.Projects) != 1 || got.Refs.Projects[0].Name == "" || len(got.Refs.StatusPages) != 1 || got.Refs.StatusPages[0].Name == "" {
		t.Fatalf("refs = %+v", got.Refs)
	}
	// A members-only or password-protected page is not named to a reader outside its project, and
	// its id is left out too; the people of the project still see it.
	for _, set := range []string{`members_only = true`, `password_hash = '$argon2id$x'`} {
		f.exec(`UPDATE status_pages SET members_only = false, password_hash = NULL WHERE id = $1`, f.page)
		f.exec(`UPDATE status_pages SET `+set+` WHERE id = $1`, f.page)
		hidden, err := f.m.Get(f.ctx, qa, inc.ID)
		if err != nil || len(hidden.Refs.StatusPages) != 0 || len(hidden.PageIDs) != 0 || len(hidden.PageImpacts) != 0 {
			t.Fatalf("%s: a restricted page showed to a reader outside its project: %+v %v", set, hidden.Refs.StatusPages, err)
		}
		seen, err := f.m.Get(f.ctx, maint, inc.ID)
		if err != nil || len(seen.Refs.StatusPages) != 1 || len(seen.PageIDs) != 1 {
			t.Fatalf("%s: the project's own people lost the page: %+v %v", set, seen.Refs.StatusPages, err)
		}
	}
	f.exec(`UPDATE status_pages SET members_only = false, password_hash = NULL WHERE id = $1`, f.page)
	// The people who may be named: members and up, and the access work; a reader of the kind only.
	people, err := f.m.ListOrgPeople(f.ctx, qa, false)
	if err != nil {
		t.Fatal(err)
	}
	has := func(id uuid.UUID) bool {
		for _, p := range people {
			if p.ID == id {
				return true
			}
		}
		return false
	}
	work := f.qa("work")
	people, _ = f.m.ListOrgPeople(f.ctx, qa, false)
	if !has(f.owner) || !has(f.member) || has(f.viewer) || has(qa.UserID) || !has(work.UserID) {
		t.Fatalf("people = %+v", people)
	}
	if none, err := f.m.ListOrgPeople(f.ctx, f.qa(""), false); err != nil || len(none) != 0 {
		t.Fatalf("a person without access listed the people: %v %v", none, err)
	}
	if none, err := f.m.ListOrgPeople(f.ctx, qa, true); err != nil || len(none) != 0 {
		t.Fatalf("incident access listed the security people: %v %v", none, err)
	}
	if _, err := f.m.ListOrgPeople(f.ctx, f.secure("read"), true); err != nil {
		t.Fatalf("security read: %v", err)
	}
}

// An approval is asked for, shown as pending, decided once by someone who manages the incident, and
// the organization's own postmortem template replaces the built-in one.
func TestIntegrationApprovalsAndTemplate(t *testing.T) {
	f := newMgr(t, "incappr")
	maint := f.actor(f.maintainer)
	inc, err := f.m.Create(f.ctx, maint, incidents.CreateInput{Title: "Needs sign-off", Severity: "sev2", ProjectID: f.project})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.RequestApproval(f.ctx, maint, inc.ID, "nope", "", ""); err == nil {
		t.Fatal("unknown kind accepted")
	}
	got, err := f.m.RequestApproval(f.ctx, maint, inc.ID, incidents.ApprovalIncident, "Legal team", "customer data may be involved")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.PendingApprovals) != 1 || len(got.Approvals) != 1 || got.Approvals[0].RequestedFrom != "Legal team" || got.Approvals[0].RequestedByName == "" {
		t.Fatalf("approvals = %+v pending %v", got.Approvals, got.PendingApprovals)
	}
	if _, err := f.m.RequestApproval(f.ctx, maint, inc.ID, incidents.ApprovalIncident, "", ""); !errors.Is(err, incidents.ErrConflict) {
		t.Fatalf("second pending request: %v", err)
	}
	list, _, err := f.m.List(f.ctx, maint, incidents.ListFilter{})
	if err != nil || len(list) == 0 || len(list[0].PendingApprovals) != 1 {
		t.Fatalf("list pending: %v %+v", err, list)
	}
	// A member may ask but not decide.
	if _, err := f.m.DecideApproval(f.ctx, f.actor(f.member), inc.ID, got.Approvals[0].ID, true, ""); err == nil {
		t.Fatal("a member decided")
	}
	done, err := f.m.DecideApproval(f.ctx, maint, inc.ID, got.Approvals[0].ID, true, "ok")
	if err != nil {
		t.Fatal(err)
	}
	if len(done.PendingApprovals) != 0 || done.Approvals[0].Status != incidents.ApprovalApproved || done.Approvals[0].DecidedByName == "" {
		t.Fatalf("decided = %+v", done.Approvals)
	}
	if _, err := f.m.DecideApproval(f.ctx, maint, inc.ID, got.Approvals[0].ID, false, ""); !errors.Is(err, incidents.ErrConflict) {
		t.Fatalf("decided twice: %v", err)
	}
	if _, err := f.m.DecideApproval(f.ctx, maint, inc.ID, uuid.New(), true, ""); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("unknown approval: %v", err)
	}
	// A new request is possible once the earlier one is decided.
	if _, err := f.m.RequestApproval(f.ctx, maint, inc.ID, incidents.ApprovalIncident, "", ""); err != nil {
		t.Fatal(err)
	}

	// A postmortem sent to review is visible on the incident and in the list.
	pm, err := f.m.PutPostmortem(f.ctx, maint, inc.ID, incidents.PostmortemInput{BodyMD: "# Pm"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.SetPostmortemStatus(f.ctx, maint, inc.ID, incidents.PostmortemInReview, pm.Version); err != nil {
		t.Fatal(err)
	}
	if g, _ := f.m.Get(f.ctx, maint, inc.ID); g.PostmortemStatus != incidents.PostmortemInReview {
		t.Fatalf("get postmortem status = %q", g.PostmortemStatus)
	}
	if l, _, _ := f.m.List(f.ctx, maint, incidents.ListFilter{}); len(l) == 0 || l[0].PostmortemStatus != incidents.PostmortemInReview {
		t.Fatalf("list postmortem status: %+v", l)
	}

	body, custom, err := f.m.PostmortemTemplateText(f.ctx, maint)
	if err != nil || custom || body != incidents.PostmortemTemplate {
		t.Fatalf("default template: %v %v", custom, err)
	}
	if err := f.m.SetPostmortemTemplate(f.ctx, maint, "# Ours\n\nWhat happened"); err != nil {
		t.Fatal(err)
	}
	if body, custom, _ = f.m.PostmortemTemplateText(f.ctx, maint); !custom || body != "# Ours\n\nWhat happened" {
		t.Fatalf("custom template: %q %v", body, custom)
	}
	if err := f.m.SetPostmortemTemplate(f.ctx, maint, "[x](javascript:alert(1))"); err == nil {
		t.Fatal("bad link accepted")
	}
	if err := f.m.SetPostmortemTemplate(f.ctx, maint, ""); err != nil {
		t.Fatal(err)
	}
	if _, custom, _ = f.m.PostmortemTemplateText(f.ctx, maint); custom {
		t.Fatal("reset left the custom template")
	}

	// The incident template is separate: setting one does not touch the postmortem template.
	if b, c, err := f.m.IncidentTemplateText(f.ctx, maint); err != nil || c || b != incidents.IncidentTemplate {
		t.Fatalf("default incident template: %q %v %v", b, c, err)
	}
	if err := f.m.SetPostmortemTemplate(f.ctx, maint, "# Pm"); err != nil {
		t.Fatal(err)
	}
	if err := f.m.SetIncidentTemplate(f.ctx, maint, "Severity\n\n* SEV1"); err != nil {
		t.Fatal(err)
	}
	if b, c, _ := f.m.IncidentTemplateText(f.ctx, maint); !c || b != "Severity\n\n* SEV1" {
		t.Fatalf("incident template: %q %v", b, c)
	}
	if b, c, _ := f.m.PostmortemTemplateText(f.ctx, maint); !c || b != "# Pm" {
		t.Fatalf("postmortem template changed: %q %v", b, c)
	}
	if err := f.m.SetIncidentTemplate(f.ctx, maint, ""); err != nil {
		t.Fatal(err)
	}
	if b, c, _ := f.m.IncidentTemplateText(f.ctx, maint); c || b != incidents.IncidentTemplate {
		t.Fatal("reset left the incident template")
	}
	if _, c, _ := f.m.PostmortemTemplateText(f.ctx, maint); !c {
		t.Fatal("resetting the incident template removed the postmortem one")
	}
}

// The summary is Markdown: a long written-up finding is accepted, a script link is not.
func TestIntegrationSummaryMarkdown(t *testing.T) {
	f := newMgr(t, "incsummary")
	maint := f.actor(f.maintainer)
	long := "# Finding\n\n" + strings.Repeat("A line of the write-up.\n", 2000)
	inc, err := f.m.Create(f.ctx, maint, incidents.CreateInput{Title: "Write-up", Severity: "sev2", ProjectID: f.project, Summary: long})
	if err != nil || inc.Summary != long {
		t.Fatalf("long summary: %v", err)
	}
	bad := "[x](javascript:alert(1))"
	if _, err := f.m.Update(f.ctx, maint, inc.ID, incidents.UpdateInput{Version: inc.Version, Summary: &bad}); err == nil || !strings.Contains(err.Error(), "summary") {
		t.Fatalf("script link accepted: %v", err)
	}
	if _, err := f.m.Create(f.ctx, maint, incidents.CreateInput{Title: "Too long", Severity: "sev2", ProjectID: f.project, Summary: strings.Repeat("x", incidents.MaxSummary+1)}); err == nil {
		t.Fatal("over-long summary accepted")
	}
}

// A finding's description is Markdown: a long write-up is accepted, a script link is not.
func TestIntegrationFindingDescriptionMarkdown(t *testing.T) {
	f := newMgr(t, "incfinddesc")
	owner := f.actor(f.owner)
	long := "# Finding\n\n" + strings.Repeat("A line of the write-up.\n", 2000)
	if _, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "RCE", Severity: "critical", Description: long}); err != nil {
		t.Fatalf("long description: %v", err)
	}
	_, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "RCE", Severity: "critical", Description: "[x](javascript:alert(1))"})
	if err == nil || !strings.Contains(err.Error(), "description") {
		t.Fatalf("script link accepted: %v", err)
	}
}

// The finding template starts built-in, is replaced per organization and does not touch the others.
func TestIntegrationFindingTemplate(t *testing.T) {
	f := newMgr(t, "incfindtpl")
	maint := f.actor(f.maintainer)
	if b, c, err := f.m.FindingTemplateText(f.ctx, maint); err != nil || c || b != incidents.FindingTemplate {
		t.Fatalf("default: %v %v", c, err)
	}
	if err := f.m.SetIncidentTemplate(f.ctx, maint, "# Inc"); err != nil {
		t.Fatal(err)
	}
	if err := f.m.SetFindingTemplate(f.ctx, maint, "## Mine"); err != nil {
		t.Fatal(err)
	}
	if b, c, _ := f.m.FindingTemplateText(f.ctx, maint); !c || b != "## Mine" {
		t.Fatalf("custom: %q %v", b, c)
	}
	if err := f.m.SetFindingTemplate(f.ctx, maint, ""); err != nil {
		t.Fatal(err)
	}
	if b, c, _ := f.m.FindingTemplateText(f.ctx, maint); c || b != incidents.FindingTemplate {
		t.Fatal("reset left it")
	}
	if b, c, _ := f.m.IncidentTemplateText(f.ctx, maint); !c || b != "# Inc" {
		t.Fatal("resetting the finding template removed the incident one")
	}
}
