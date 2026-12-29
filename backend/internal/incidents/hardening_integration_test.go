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

// Naming a commander on a restricted incident lets that person read it, so it widens the incident
// like the access list does: incident.manage is needed unless the person already sees it.
func TestIntegrationRestrictedCommanderNeedsManage(t *testing.T) {
	f := newMgr(t, "inccommander")
	// A member with an organization role who is neither creator, commander nor on the access list.
	outsider := uuid.New()
	f.exec(`INSERT INTO users (id, email, display_name) VALUES ($1, 'outsider@example.com', 'Outsider')`, outsider)
	f.exec(`INSERT INTO memberships (tenant_id, user_id, role) VALUES ($1, $2, 'member')`, tenantA, outsider)
	outsiderActor := incidents.Actor{TenantID: uuid.MustParse(tenantA), UserID: outsider,
		Access: authz.Actor{UserID: outsider, Role: authz.Member, Projects: map[uuid.UUID]authz.Role{}}}

	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity, Title: "Leaked token", CommanderUserID: &f.member2})
	if err := f.m.GrantAccess(f.ctx, f.actor(f.owner), sec.ID, f.projectOnly); err != nil {
		t.Fatal(err)
	}
	setTo := func(a incidents.Actor, user uuid.UUID) error {
		_, err := f.m.SetCommander(f.ctx, a, sec.ID, &user)
		return err
	}
	// A commander must be able to change incidents: a viewer is refused (field userId).
	errWork := errors.New("work rights")
	for _, c := range []struct {
		name   string
		actor  incidents.Actor
		target uuid.UUID
		want   error
	}{
		{"creator names a viewer", f.actor(f.member), f.viewer, errWork},
		{"commander names a viewer", f.actor(f.member2), f.viewer, errWork},
		{"access-list member names a viewer", f.actor(f.projectOnly), f.viewer, errWork},
		{"member who does not see it", outsiderActor, f.viewer, incidents.ErrNotFound},
		{"maintainer who does not see it", f.actor(f.maintainer), f.viewer, incidents.ErrNotFound},
		// People who already pass the visibility rule may be named with incident.update.
		{"access-list member names the creator", f.actor(f.projectOnly), f.member, nil},
		{"creator names an access-list member", f.actor(f.member), f.projectOnly, nil},
		{"access-list member names the organization owner", f.actor(f.projectOnly), f.owner, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			err := setTo(c.actor, c.target)
			if c.want == nil && err != nil {
				t.Fatalf("err = %v, want success", err)
			}
			if c.want == errWork {
				mustField(t, err, "userId")
			} else if c.want != nil {
				mustErr(t, err, c.want)
			}
		})
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.viewer), sec.ID); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("the viewer reads the restricted incident: %v", err)
	}
	// incident.manage may name anyone of the project: a maintainer on the access list, the owner.
	if err := f.m.GrantAccess(f.ctx, f.actor(f.owner), sec.ID, f.maintainer); err != nil {
		t.Fatal(err)
	}
	if err := setTo(f.actor(f.maintainer), f.viewer); err == nil {
		t.Fatal("maintainer named a viewer")
	}
	if err := setTo(f.actor(f.maintainer), f.member); err != nil {
		t.Fatalf("maintainer: %v", err)
	}
	if err := setTo(f.actor(f.owner), outsider); err != nil {
		t.Fatalf("owner: %v", err)
	}
	// A tenant-wide incident follows the same rule: the commander must be able to change it.
	open := f.create(f.member, incidents.CreateInput{})
	if _, err := f.m.SetCommander(f.ctx, f.actor(f.member2), open.ID, &f.viewer); err == nil {
		t.Fatal("a viewer was named commander")
	}
	if _, err := f.m.SetCommander(f.ctx, f.actor(f.member2), open.ID, &f.member); err != nil {
		t.Fatal(err)
	}
}

// Notes, updates and evidence stop at MaxEvents; lifecycle entries go on to MaxTimeline, and
// resolving, unpublishing and redacting always work, so a full timeline can still be closed and
// taken off a page.
func TestIntegrationTimelineCapsKeepLifecycle(t *testing.T) {
	f := newMgr(t, "inctimelinecap")
	in := f.create(f.member, incidents.CreateInput{PublicTitle: "Checkout outage"})
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, ""); err != nil {
		t.Fatal(err)
	}
	fill := func(kind string, upTo int) {
		t.Helper()
		have := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind NOT IN ('created', 'reopened', 'paged', 'page_ended')`, in.ID)
		f.exec(`INSERT INTO incident_events (id, tenant_id, incident_id, kind, body)
			SELECT gen_random_uuid(), $1, $2, $3, 'n' FROM generate_series(1, $4)`, tenantA, in.ID, kind, upTo-have)
	}
	fill("note_added", incidents.MaxEvents)
	_, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "over", incidents.AudienceInternal)
	mustErr(t, err, incidents.ErrLimit)
	_, err = f.m.AddEvidence(f.ctx, f.actor(f.member), in.ID, "log", strings.Repeat("ab", 32))
	mustErr(t, err, incidents.ErrLimit)
	if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusIdentified}); err != nil {
		t.Fatalf("status change on a full note timeline: %v", err)
	}
	if _, err := f.m.SetCommander(f.ctx, f.actor(f.member), in.ID, &f.member2); err != nil {
		t.Fatalf("commander on a full note timeline: %v", err)
	}

	// Entries of the monitor and its automatic pages do not use up the limit of the people.
	for _, kind := range []string{"reopened", "paged", "page_ended"} {
		f.exec(`INSERT INTO incident_events (id, tenant_id, incident_id, kind) SELECT gen_random_uuid(), $1, $2, $3 FROM generate_series(1, $4)`, tenantA, in.ID, kind, incidents.MaxTimeline)
	}
	if _, err := f.m.SetCommander(f.ctx, f.actor(f.member), in.ID, nil); err != nil {
		t.Fatalf("commander on a timeline full of monitor entries: %v", err)
	}

	fill("commander_changed", incidents.MaxTimeline)
	_, err = f.m.SetCommander(f.ctx, f.actor(f.member), in.ID, &f.member)
	mustErr(t, err, incidents.ErrLimit)
	_, _, err = f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusMitigated})
	mustErr(t, err, incidents.ErrLimit)
	if got, err := f.m.Acknowledge(f.ctx, f.actor(f.member), in.ID); err != nil || got.AcknowledgedAt == nil {
		t.Fatalf("acknowledge at the ceiling: %v", err)
	}
	if _, err := f.m.UnpublishFromPage(f.ctx, f.actor(f.maintainer), in.ID, f.page); err != nil {
		t.Fatalf("unpublish at the ceiling: %v", err)
	}
	_, err = f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, "")
	mustErr(t, err, incidents.ErrLimit)
	res, ev, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved, Body: "fixed"})
	if err != nil || res.Status != incidents.StatusResolved {
		t.Fatalf("resolve at the ceiling: %v", err)
	}
	if _, err := f.m.Redact(f.ctx, f.actor(f.owner), in.ID, ev.ID, "wrong text"); err != nil {
		t.Fatalf("redact at the ceiling: %v", err)
	}
}

// Restricted incidents (security source or restricted visibility) are numbered apart from the
// tenant-wide ones, so a gap in the visible numbers does not reveal a hidden incident.
func TestIntegrationRestrictedNumbering(t *testing.T) {
	f := newMgr(t, "incnumbering")
	first := f.create(f.member, incidents.CreateInput{})
	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity})
	hidden := f.create(f.member, incidents.CreateInput{Visibility: incidents.VisibilityRestricted})
	second := f.create(f.member, incidents.CreateInput{})
	for _, c := range []struct {
		name string
		in   incidents.Incident
		n    int
		kind string
	}{
		{"first tenant-wide", first, 1, incidents.NumberIncident}, {"security", sec, 1, incidents.NumberRestricted},
		{"restricted manual", hidden, 2, incidents.NumberRestricted}, {"second tenant-wide", second, 2, incidents.NumberIncident},
	} {
		if c.in.Number == nil || *c.in.Number != c.n || c.in.NumberKind != c.kind {
			t.Fatalf("%s: number %v kind %q, want %d %q", c.name, c.in.Number, c.in.NumberKind, c.n, c.kind)
		}
	}
	// The kind stays with the incident when its visibility changes later.
	vis := incidents.VisibilityTenant
	up, err := f.m.Update(f.ctx, f.actor(f.owner), hidden.ID, incidents.UpdateInput{Version: hidden.Version, Visibility: &vis})
	if err != nil || up.NumberKind != incidents.NumberRestricted || *up.Number != 2 {
		t.Fatalf("after visibility change: %+v %v", up, err)
	}
	if list, _, err := f.m.List(f.ctx, f.actor(f.viewer), incidents.ListFilter{}); err != nil || len(list) != 3 || list[0].NumberKind != incidents.NumberIncident {
		t.Fatalf("list: %+v %v", list, err)
	}
}

// The link of a finding to a restricted incident is shown only to people who see the incident; an
// update by someone who does not see it keeps the link, and naming it is refused like a missing one.
func TestIntegrationFindingHidesRestrictedLink(t *testing.T) {
	f := newMgr(t, "incfindinglink")
	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity})
	fnd, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: "Token in logs", Severity: "high", IncidentID: &sec.ID})
	if err != nil || fnd.IncidentID == nil {
		t.Fatal(fnd, err)
	}
	got, err := f.m.GetFinding(f.ctx, f.actor(f.maintainer), fnd.ID)
	if err != nil || got.IncidentID != nil {
		t.Fatalf("maintainer reads the link: %+v %v", got.IncidentID, err)
	}
	list, _, err := f.m.ListFindings(f.ctx, f.actor(f.maintainer), incidents.FindingFilter{})
	if err != nil || len(list) != 1 || list[0].IncidentID != nil {
		t.Fatalf("maintainer lists the link: %+v %v", list, err)
	}
	if own, err := f.m.GetFinding(f.ctx, f.actor(f.member), fnd.ID); err != nil || own.IncidentID == nil || *own.IncidentID != sec.ID {
		t.Fatalf("the incident's creator: %+v %v", own, err)
	}
	// The maintainer changes the status (the handler passes the link as read: nil).
	up, err := f.m.UpdateFinding(f.ctx, f.actor(f.maintainer), fnd.ID, incidents.FindingInput{Version: got.Version, Title: got.Title,
		Severity: got.Severity, Status: "triaged"})
	if err != nil || up.IncidentID != nil || up.Status != "triaged" {
		t.Fatalf("update: %+v %v", up, err)
	}
	if own, _ := f.m.GetFinding(f.ctx, f.actor(f.owner), fnd.ID); own.IncidentID == nil || *own.IncidentID != sec.ID {
		t.Fatalf("link lost by an update that left it out: %+v", own.IncidentID)
	}
	// Naming the hidden incident answers like an incident that does not exist.
	_, err = f.m.UpdateFinding(f.ctx, f.actor(f.maintainer), fnd.ID, incidents.FindingInput{Version: up.Version, Title: got.Title,
		Severity: got.Severity, IncidentID: &sec.ID})
	mustField(t, err, "incidentId")
	missing := uuid.New()
	_, err2 := f.m.UpdateFinding(f.ctx, f.actor(f.maintainer), fnd.ID, incidents.FindingInput{Version: up.Version, Title: got.Title,
		Severity: got.Severity, IncidentID: &missing})
	if err.Error() != err2.Error() {
		t.Fatalf("hidden %q differs from missing %q", err, err2)
	}
	// Someone who sees the incident can still clear the link.
	cur, _ := f.m.GetFinding(f.ctx, f.actor(f.owner), fnd.ID)
	cl, err := f.m.UpdateFinding(f.ctx, f.actor(f.owner), fnd.ID, incidents.FindingInput{Version: cur.Version, Title: cur.Title, Severity: cur.Severity})
	if err != nil || cl.IncidentID != nil {
		t.Fatalf("owner clears the link: %+v %v", cl.IncidentID, err)
	}
}

// The register can be narrowed to one incident's findings, and an incident the actor cannot see
// answers 404 instead of revealing which findings link to it.
func TestIntegrationFindingsFilterByIncident(t *testing.T) {
	f := newMgr(t, "incfindingfilter")
	open := f.create(f.member, incidents.CreateInput{})
	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity})
	mk := func(title string, inc *uuid.UUID) incidents.Finding {
		x, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: title, Severity: "high", IncidentID: inc})
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	a, b := mk("A", &open.ID), mk("B", &sec.ID)
	mk("C", nil)
	only := func(who uuid.UUID, id uuid.UUID, want ...incidents.Finding) {
		t.Helper()
		list, _, err := f.m.ListFindings(f.ctx, f.actor(who), incidents.FindingFilter{IncidentID: &id})
		if err != nil || len(list) != len(want) || (len(want) == 1 && list[0].ID != want[0].ID) {
			t.Fatalf("filter %s: %+v %v", id, list, err)
		}
	}
	only(f.owner, open.ID, a)
	only(f.owner, sec.ID, b)
	only(f.maintainer, open.ID, a)
	if _, _, err := f.m.ListFindings(f.ctx, f.actor(f.maintainer), incidents.FindingFilter{IncidentID: &sec.ID}); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("hidden incident filter: %v", err)
	}
}

// A finding has a responsible person who must see its project; leaving the field out on an update
// keeps the person, and clearing it removes them.
func TestIntegrationFindingAssignee(t *testing.T) {
	f := newMgr(t, "incfindingassignee")
	stranger := uuid.New()
	f.exec(`INSERT INTO users (id, email, display_name) VALUES ($1, 'stranger@example.com', 'Stranger')`, stranger)
	owner := f.actor(f.owner)
	_, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "X", Severity: "low", AssigneeUserID: &stranger})
	if err == nil || !strings.Contains(err.Error(), "assigneeUserId") {
		t.Fatalf("stranger accepted: %v", err)
	}
	if _, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "X", Severity: "low", AssigneeUserID: &f.member}); err == nil || !strings.Contains(err.Error(), "assigneeUserId") {
		t.Fatalf("a member who may not change findings was named: %v", err)
	}
	fnd, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "X", Severity: "low", AssigneeUserID: &f.maintainer})
	if err != nil || fnd.AssigneeUserID == nil || *fnd.AssigneeUserID != f.maintainer {
		t.Fatalf("create: %+v %v", fnd, err)
	}
	in := incidents.FindingInput{Version: fnd.Version, Title: "X2", Severity: "low", AssigneeUserID: fnd.AssigneeUserID}
	upd, err := f.m.UpdateFinding(f.ctx, owner, fnd.ID, in)
	if err != nil || upd.AssigneeUserID == nil || *upd.AssigneeUserID != f.maintainer {
		t.Fatalf("kept: %+v %v", upd, err)
	}
	in.Version, in.AssigneeUserID = upd.Version, &stranger
	if _, err := f.m.UpdateFinding(f.ctx, owner, fnd.ID, in); err == nil {
		t.Fatal("stranger accepted on update")
	}
	in.AssigneeUserID = nil
	cleared, err := f.m.UpdateFinding(f.ctx, owner, fnd.ID, in)
	if err != nil || cleared.AssigneeUserID != nil {
		t.Fatalf("cleared: %+v %v", cleared, err)
	}
	list, _, err := f.m.ListFindings(f.ctx, owner, incidents.FindingFilter{})
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %+v %v", list, err)
	}
}

// The stats count what the register shows: open by severity, overdue, unassigned.
func TestIntegrationFindingStats(t *testing.T) {
	f := newMgr(t, "incfindingstats")
	owner := f.actor(f.owner)
	past := time.Now().AddDate(0, 0, -3)
	mk := func(sev, status string, due *time.Time, who *uuid.UUID) {
		t.Helper()
		if _, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "F", Severity: sev, Status: status, DueOn: due, AssigneeUserID: who}); err != nil {
			t.Fatal(err)
		}
	}
	mk("critical", "open", &past, nil)
	mk("high", "in_progress", nil, &f.maintainer)
	mk("low", "fixed", nil, nil)
	mk("low", "false_positive", nil, nil)
	st, err := f.m.FindingStats(f.ctx, owner, nil)
	if err != nil || st.Total != 4 || st.Open != 2 || st.Overdue != 1 || st.Unassigned != 1 || st.Fixed30d != 1 ||
		st.OpenBySeverity["critical"] != 1 || st.OpenBySeverity["high"] != 1 || st.OpenBySeverity["low"] != 0 || st.OldestOpenSeconds == nil {
		t.Fatalf("stats: %+v %v", st, err)
	}
	if _, err := f.m.FindingStats(f.ctx, owner, &f.project); err != nil {
		t.Fatal(err)
	}
}

// An automatic incident feeds places that ignore visibility, so it cannot be made restricted.
func TestIntegrationAutomaticIncidentStaysVisible(t *testing.T) {
	f := newMgr(t, "incautovis")
	auto := uuid.New()
	f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, reason) VALUES ($1, $2, $3, now() - interval '1 hour', 'timeout')`, auto, tenantA, f.monitor)
	cur, err := f.m.Get(f.ctx, f.actor(f.owner), auto)
	if err != nil {
		t.Fatal(err)
	}
	vis := incidents.VisibilityRestricted
	_, err = f.m.Update(f.ctx, f.actor(f.owner), auto, incidents.UpdateInput{Version: cur.Version, Visibility: &vis})
	if err == nil || !strings.Contains(err.Error(), "visibility") {
		t.Fatalf("restricted an automatic incident: %v", err)
	}
}

// Only a resolved incident can be archived; the archive leaves the default list and is listed on
// its own, and the bulk form archives the resolved ones the actor may update.
func TestIntegrationIncidentArchive(t *testing.T) {
	f := newMgr(t, "incarchive")
	owner := f.actor(f.owner)
	live := f.create(f.member, incidents.CreateInput{Title: "Live"})
	done := f.create(f.member, incidents.CreateInput{Title: "Done"})
	later := f.create(f.member, incidents.CreateInput{Title: "Later"})
	resolve := func(id uuid.UUID) {
		t.Helper()
		if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), id, incidents.StatusInput{Status: incidents.StatusResolved, Body: "fixed"}); err != nil {
			t.Fatal(err)
		}
	}
	titles := func(archived bool) []string {
		t.Helper()
		list, _, err := f.m.List(f.ctx, owner, incidents.ListFilter{Archived: archived})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, i := range list {
			out = append(out, i.Title)
		}
		return out
	}
	if _, err := f.m.Archive(f.ctx, owner, live.ID, true); !errors.Is(err, incidents.ErrInvalidTransition) {
		t.Fatalf("archived a live incident: %v", err)
	}
	resolve(done.ID)
	resolve(later.ID)
	got, err := f.m.Archive(f.ctx, owner, done.ID, true)
	if err != nil || got.ArchivedAt == nil {
		t.Fatalf("archive: %+v %v", got, err)
	}
	if l, a := titles(false), titles(true); len(l) != 2 || len(a) != 1 || a[0] != "Done" {
		t.Fatalf("lists: %v / %v", l, a)
	}
	n, err := f.m.ArchiveResolved(f.ctx, owner, nil, nil)
	if err != nil || n != 1 {
		t.Fatalf("bulk: %d %v", n, err)
	}
	if l, a := titles(false), titles(true); len(l) != 1 || l[0] != "Live" || len(a) != 2 {
		t.Fatalf("after bulk: %v / %v", l, a)
	}
	back, err := f.m.Archive(f.ctx, owner, done.ID, false)
	if err != nil || back.ArchivedAt != nil || len(titles(false)) != 2 {
		t.Fatalf("unarchive: %+v %v", back, err)
	}
	if _, err := f.m.Archive(f.ctx, f.actor(f.viewer), done.ID, true); err == nil {
		t.Fatal("a viewer archived an incident")
	}
}

// A restricted incident never reaches a status page: publishing it is refused, one that became
// restricted after it was published leaves the page, and unpublishing it still works.
func TestIntegrationRestrictedNeverOnStatusPage(t *testing.T) {
	f := newMgr(t, "increstrictedpage")
	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity, PublicTitle: "Security notice"})
	_, err := f.m.PublishOnPage(f.ctx, f.actor(f.owner), sec.ID, f.page, "")
	mustErr(t, err, incidents.ErrRestricted)

	in := f.create(f.member, incidents.CreateInput{PublicTitle: "Checkout outage"})
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, ""); err != nil {
		t.Fatal(err)
	}
	if snap := f.snapshot(); !strings.Contains(snap, "Checkout outage") {
		t.Fatalf("published incident missing: %s", snap)
	}
	vis := incidents.VisibilityRestricted
	up, err := f.m.Update(f.ctx, f.actor(f.owner), in.ID, incidents.UpdateInput{Version: in.Version, Visibility: &vis})
	if err != nil {
		t.Fatal(err)
	}
	if snap := f.snapshot(); strings.Contains(snap, "Checkout outage") {
		t.Fatalf("restricted incident on the page: %s", snap)
	}
	if p, err := f.m.UnpublishFromPage(f.ctx, f.actor(f.owner), up.ID, f.page); err != nil || len(p.PageIDs) != 0 {
		t.Fatalf("unpublish of a restricted incident: %+v %v", p, err)
	}
}

// The assignee reads the finding assigned to them although they hold no security.read; nobody
// else without it does, and the assignee cannot change it.
func TestIntegrationFindingAssigneeReads(t *testing.T) {
	f := newMgr(t, "incfindingassigneeread")
	fnd, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: "X", Severity: "low"})
	if err != nil {
		t.Fatal(err)
	}
	// Findings assigned to a member before naming needed the right to change them still read.
	f.exec(`UPDATE security_findings SET assignee_user_id = $1 WHERE id = $2`, f.member, fnd.ID)
	if got, err := f.m.GetFinding(f.ctx, f.actor(f.member), fnd.ID); err != nil || got.ID != fnd.ID {
		t.Fatalf("assignee get: %v", err)
	}
	if list, _, err := f.m.ListFindings(f.ctx, f.actor(f.member), incidents.FindingFilter{}); err != nil || len(list) != 1 {
		t.Fatalf("assignee list: %d %v", len(list), err)
	}
	if _, err := f.m.GetFinding(f.ctx, f.actor(f.member2), fnd.ID); err == nil {
		t.Fatal("another member read it")
	}
	in := incidents.FindingInput{Version: fnd.Version, Title: "Y", Severity: "low", AssigneeUserID: &f.member}
	if _, err := f.m.UpdateFinding(f.ctx, f.actor(f.member), fnd.ID, in); err == nil {
		t.Fatal("assignee changed it")
	}
}

// A finding has follow-ups: only people who may change it add them, the owner must be one of them,
// and the register counts the outstanding and overdue ones.
func TestIntegrationFindingFollowups(t *testing.T) {
	f := newMgr(t, "incfindingfollow")
	owner := f.actor(f.owner)
	fnd, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "RCE", Severity: "critical"})
	if err != nil {
		t.Fatal(err)
	}
	title, past := "Patch the parser", time.Now().UTC().AddDate(0, 0, -2)
	if _, err := f.m.AddFindingFollowup(f.ctx, f.actor(f.member), fnd.ID, incidents.FollowupInput{Title: &title}); err == nil {
		t.Fatal("a member added a follow-up")
	}
	if _, err := f.m.AddFindingFollowup(f.ctx, owner, fnd.ID, incidents.FollowupInput{Title: &title, OwnerUserID: &f.member}); err == nil || !strings.Contains(err.Error(), "ownerUserId") {
		t.Fatalf("a member was named owner: %v", err)
	}
	fu, err := f.m.AddFindingFollowup(f.ctx, owner, fnd.ID, incidents.FollowupInput{Title: &title, OwnerUserID: &f.maintainer, DueOn: &past})
	if err != nil || fu.FindingID == nil || fu.IncidentID != nil {
		t.Fatalf("add: %+v %v", fu, err)
	}
	got, err := f.m.GetFinding(f.ctx, owner, fnd.ID)
	if err != nil || got.OpenFollowups != 1 || got.OverdueFollowups != 1 {
		t.Fatalf("counts: %+v %v", got, err)
	}
	done := incidents.FollowupCompleted
	if _, err := f.m.UpdateFindingFollowup(f.ctx, owner, fnd.ID, fu.ID, incidents.FollowupInput{Status: &done}); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.m.GetFinding(f.ctx, owner, fnd.ID); got.OpenFollowups != 0 || got.OverdueFollowups != 0 {
		t.Fatalf("counts after completing: %+v", got)
	}
	// A follow-up of another finding or of an incident cannot be reached through this one.
	other, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "Other", Severity: "low"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.UpdateFindingFollowup(f.ctx, owner, other.ID, fu.ID, incidents.FollowupInput{Status: &done}); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("foreign follow-up: %v", err)
	}
	list, err := f.m.ListFindingFollowups(f.ctx, owner, fnd.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %v", list, err)
	}
}
