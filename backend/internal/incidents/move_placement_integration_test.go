package incidents_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
)

var toOrg = uuid.Nil

// An incident moves from a project to the organization and back; the columns, counters and
// indexes of both places accept it.
func TestIntegrationMoveIncidentOrganization(t *testing.T) {
	f := newMgr(t, "incmoveorg")
	web := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Web', 'web')`, web, tenantA)

	in := f.create(f.member, incidents.CreateInput{PublicTitle: "Slow checkout", MonitorIDs: []uuid.UUID{f.monitor}, CommanderUserID: &f.projectOnly})
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.owner), in.ID, f.page, ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	in, _ = f.m.Get(f.ctx, f.actor(f.owner), in.ID)

	// A maintainer of the project alone may not open organization incidents, so may not move one there.
	projMaint := f.actor(f.projectOnly)
	projMaint.Access.Projects[f.project] = authz.Maintainer
	_, err := f.m.Move(f.ctx, projMaint, in.ID, incidents.MoveInput{ProjectID: toOrg, Version: in.Version})
	mustErr(t, err, authz.ErrProjectForbidden)
	// The commander works in the project only: change them first.
	_, err = f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: toOrg, Version: in.Version})
	mustField(t, err, "commanderUserId")
	cmd, err := f.m.SetCommander(f.ctx, f.actor(f.owner), in.ID, &f.member)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: toOrg, Version: cmd.Version - 1})
	var cerr *incidents.ConflictError
	if !errors.As(err, &cerr) || cerr.Current != cmd.Version || !errors.Is(err, incidents.ErrConflict) {
		t.Fatalf("stale version: %v", err)
	}

	org, err := f.m.Move(f.ctx, f.actor(f.maintainer), in.ID, incidents.MoveInput{ProjectID: toOrg, Version: cmd.Version})
	if err != nil {
		t.Fatalf("to organization: %v", err)
	}
	if org.ProjectID != nil || org.Number == nil || *org.Number != 1 {
		t.Fatalf("to organization: project %v number %v", org.ProjectID, org.Number)
	}
	if !slices.Equal(org.AffectedProjectIDs, []uuid.UUID{f.project}) || len(org.MonitorIDs) != 1 || len(org.PageIDs) != 1 {
		t.Fatalf("the old project must be the affected one, monitor and page stay: %v %v %v", org.AffectedProjectIDs, org.MonitorIDs, org.PageIDs)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.moved' AND entity_id = $1 AND metadata->'toProjectId' = 'null'::jsonb AND (metadata->>'fromNumber')::int = $2`, in.ID.String(), *in.Number); n != 1 {
		t.Fatalf("audit row with toProjectId null and fromNumber: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = 'details_changed' AND (data->>'fromNumber')::int = $2`, in.ID, *in.Number); n != 1 {
		t.Fatalf("timeline entry with fromNumber: %d", n)
	}
	_, err = f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: toOrg, Version: org.Version})
	mustField(t, err, "organization")

	// Back into another project: what belongs elsewhere is left, the affected projects are dropped.
	back, err := f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: web, Version: org.Version})
	if err != nil {
		t.Fatalf("to project: %v", err)
	}
	if back.ProjectID == nil || *back.ProjectID != web || *back.Number != 1 {
		t.Fatalf("to project: %v %v", back.ProjectID, back.Number)
	}
	if len(back.AffectedProjectIDs) != 0 || len(back.MonitorIDs) != 0 || len(back.PageIDs) != 0 {
		t.Fatalf("left behind: %v %v %v", back.AffectedProjectIDs, back.MonitorIDs, back.PageIDs)
	}
	if n := f.count(`SELECT count(*) FROM incident_projects WHERE incident_id = $1`, in.ID); n != 0 {
		t.Fatalf("affected projects: %d", n)
	}
	// Numbers are not reused: the next organization incident takes 2.
	next, err := f.m.Create(f.ctx, f.actor(f.owner), incidents.CreateInput{Title: "Next", Severity: "sev2"})
	if err != nil || *next.Number != 2 {
		t.Fatalf("organization counter: %v %v", next.Number, err)
	}
}

// A security incident moves with its own counter; a linked finding of the project keeps its link
// to the organization incident and blocks a move into another project.
func TestIntegrationMoveSecurityIncidentOrganization(t *testing.T) {
	f := newMgr(t, "incmoveorgsec")
	web := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Web', 'web')`, web, tenantA)
	sec := f.create(f.owner, incidents.CreateInput{Source: incidents.SourceSecurity})
	fnd, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: "Token in logs", Severity: "high", IncidentID: &sec.ID})
	if err != nil {
		t.Fatal(err)
	}

	// A restricted incident of a project is visible to its creator (here the owner), not to every maintainer.
	org, err := f.m.Move(f.ctx, f.actor(f.owner), sec.ID, incidents.MoveInput{ProjectID: toOrg, Version: sec.Version})
	if err != nil {
		t.Fatalf("to organization: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM incidents WHERE id = $1 AND project_id IS NULL AND number_kind = 'restricted' AND number = 1`, sec.ID); n != 1 {
		t.Fatal("the security incident must take the organization's restricted counter")
	}
	if got, _ := f.m.GetFinding(f.ctx, f.actor(f.owner), fnd.ID); got.IncidentID == nil || *got.IncidentID != sec.ID {
		t.Fatal("the finding lost its link")
	}
	_, err = f.m.Move(f.ctx, f.actor(f.owner), sec.ID, incidents.MoveInput{ProjectID: web, Version: org.Version})
	mustField(t, err, "projectId")
	if _, err := f.m.Move(f.ctx, f.actor(f.owner), sec.ID, incidents.MoveInput{ProjectID: f.project, Version: org.Version}); err != nil {
		t.Fatalf("back to the finding's project: %v", err)
	}
}

// Neither side of a merge moves to the organization.
func TestIntegrationMoveOrganizationRefusedAfterMerge(t *testing.T) {
	f := newMgr(t, "incmoveorgmerged")
	src := f.create(f.owner, incidents.CreateInput{PublicTitle: "One"})
	dst := f.create(f.owner, incidents.CreateInput{PublicTitle: "Two"})
	if _, err := f.m.Merge(f.ctx, f.actor(f.owner), src.ID, dst.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{src.ID, dst.ID} {
		cur, err := f.m.Get(f.ctx, f.actor(f.owner), id)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.m.Move(f.ctx, f.actor(f.owner), id, incidents.MoveInput{ProjectID: toOrg, Version: cur.Version})
		mustField(t, err, "organization")
	}
}

// A finding moves between projects and the organization with the numbers, rights and people of
// the target.
func TestIntegrationMoveFinding(t *testing.T) {
	f := newMgr(t, "findingmove")
	web := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Web', 'web')`, web, tenantA)
	owner := f.actor(f.owner)
	inc := f.create(f.owner, incidents.CreateInput{})
	fnd, err := f.m.CreateFinding(f.ctx, owner, incidents.FindingInput{ProjectID: f.project, Title: "XSS", Severity: "high", IncidentID: &inc.ID})
	if err != nil {
		t.Fatal(err)
	}

	_, err = f.m.MoveFinding(f.ctx, f.actor(f.member), fnd.ID, incidents.MoveInput{ProjectID: web, Version: fnd.Version})
	mustErr(t, err, authz.ErrProjectForbidden)
	_, err = f.m.MoveFinding(f.ctx, owner, fnd.ID, incidents.MoveInput{ProjectID: web, Version: fnd.Version + 1})
	mustErr(t, err, incidents.ErrConflict)
	_, err = f.m.MoveFinding(f.ctx, owner, fnd.ID, incidents.MoveInput{ProjectID: f.project, Version: fnd.Version})
	mustField(t, err, "projectId")
	// The linked incident is in the old project: a finding of web may not link it.
	_, err = f.m.MoveFinding(f.ctx, owner, fnd.ID, incidents.MoveInput{ProjectID: web, Version: fnd.Version})
	mustField(t, err, "incidentId")

	// The organization may link it; the finding takes the organization's first number.
	org, err := f.m.MoveFinding(f.ctx, f.actor(f.maintainer), fnd.ID, incidents.MoveInput{ProjectID: toOrg, Version: fnd.Version})
	if err != nil {
		t.Fatalf("to organization: %v", err)
	}
	if org.ProjectID != nil || org.Number != 1 || org.IncidentID == nil || *org.IncidentID != inc.ID || org.Version != fnd.Version+1 {
		t.Fatalf("to organization: %v %d %v v%d", org.ProjectID, org.Number, org.IncidentID, org.Version)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'security.finding_moved' AND entity_id = $1 AND metadata->'toProjectId' = 'null'::jsonb AND (metadata->>'fromNumber')::int = $2`, fnd.ID.String(), fnd.Number); n != 1 {
		t.Fatalf("audit row: %d", n)
	}

	// Unlinked, with an assignee and a follow-up owner who may not change findings in web.
	upd, err := f.m.UpdateFinding(f.ctx, owner, fnd.ID, incidents.FindingInput{Version: org.Version, Title: org.Title, Severity: org.Severity, Status: org.Status, AssigneeUserID: &f.maintainer})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.AddFindingFollowup(f.ctx, owner, fnd.ID, incidents.FollowupInput{Title: ptr("Patch"), OwnerUserID: &f.maintainer}); err != nil {
		t.Fatal(err)
	}
	upd, _ = f.m.GetFinding(f.ctx, owner, fnd.ID)
	moved, err := f.m.MoveFinding(f.ctx, owner, fnd.ID, incidents.MoveInput{ProjectID: web, Version: upd.Version})
	if err != nil {
		t.Fatalf("to web: %v", err)
	}
	if moved.ProjectID == nil || *moved.ProjectID != web || moved.Number != 1 {
		t.Fatalf("to web: %v %d", moved.ProjectID, moved.Number)
	}
	// projectOnly sees the default project only: as a follow-up owner they block the move there.
	f.exec(`UPDATE incident_followups SET owner_user_id = $1 WHERE finding_id = $2`, f.projectOnly, fnd.ID)
	_, err = f.m.MoveFinding(f.ctx, owner, fnd.ID, incidents.MoveInput{ProjectID: toOrg, Version: moved.Version})
	mustField(t, err, "followupOwnerUserId")
}

// The linking rule: an organization finding may link a project incident the actor may change; a
// project finding never links an incident of another project.
func TestIntegrationFindingLinkingRule(t *testing.T) {
	f := newMgr(t, "findinglink")
	web := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Web', 'web')`, web, tenantA)
	inc := f.create(f.owner, incidents.CreateInput{})
	other := f.create(f.owner, incidents.CreateInput{ProjectID: web})

	if _, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{Title: "Org", Severity: "low", IncidentID: &inc.ID}); err != nil {
		t.Fatalf("organization finding to a project incident: %v", err)
	}
	_, err := f.m.CreateFinding(f.ctx, f.actor(f.owner), incidents.FindingInput{ProjectID: f.project, Title: "Cross", Severity: "low", IncidentID: &other.ID})
	mustField(t, err, "incidentId")

	// Security access lets a member manage organization findings, not change a project's incidents.
	f.exec(`UPDATE memberships SET security_access = 'work' WHERE user_id = $1`, f.member)
	member := f.actor(f.member)
	member.Access.SecurityAccess = "work"
	_, err = f.m.CreateFinding(f.ctx, member, incidents.FindingInput{Title: "Org", Severity: "low", IncidentID: &inc.ID})
	mustField(t, err, "incidentId")
	// A restricted incident may be linked with organization security.
	sec := f.create(f.owner, incidents.CreateInput{Source: incidents.SourceSecurity, CommanderUserID: &f.member})
	if _, err := f.m.CreateFinding(f.ctx, member, incidents.FindingInput{Title: "Org", Severity: "low", IncidentID: &sec.ID}); err != nil {
		t.Fatalf("organization security to a restricted incident: %v", err)
	}
}

// A restricted incident of the organization is read by everyone with organization security access,
// in a project only by its creator, commander, access list and the owner: an organization
// maintainer who moves it into a project is added to the access list and keeps sight of it.
func TestIntegrationMoveRestrictedIntoProjectGrantsMover(t *testing.T) {
	f := newMgr(t, "incmovegrant")
	sec, err := f.m.Create(f.ctx, f.actor(f.owner), incidents.CreateInput{Title: "Org-wide phishing", Severity: "sev1", Source: incidents.SourceSecurity})
	if err != nil {
		t.Fatal(err)
	}
	moved, err := f.m.Move(f.ctx, f.actor(f.maintainer), sec.ID, incidents.MoveInput{ProjectID: f.project, Version: sec.Version})
	if err != nil {
		t.Fatalf("maintainer moves into the project: %v", err)
	}
	if moved.ProjectID == nil || *moved.ProjectID != f.project {
		t.Fatalf("project: %v", moved.ProjectID)
	}
	if n := f.count(`SELECT count(*) FROM incident_access WHERE incident_id = $1 AND user_id = $2 AND granted_by = $2`, sec.ID, f.maintainer); n != 1 {
		t.Fatalf("the mover must be on the access list: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = 'details_changed' AND data->>'accessGrantedUserId' = $2`, sec.ID, f.maintainer.String()); n != 1 {
		t.Fatalf("the timeline entry must name the mover: %d", n)
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.maintainer), sec.ID); err != nil {
		t.Fatalf("the mover must still read it: %v", err)
	}

	// The owner reads every restricted incident, so is not added.
	org, err := f.m.Create(f.ctx, f.actor(f.owner), incidents.CreateInput{Title: "Leaked key", Severity: "sev2", Source: incidents.SourceSecurity})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Move(f.ctx, f.actor(f.owner), org.ID, incidents.MoveInput{ProjectID: f.project, Version: org.Version}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM incident_access WHERE incident_id = $1`, org.ID); n != 0 {
		t.Fatalf("owner added to the access list: %d", n)
	}
	if n := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND data ? 'accessGrantedUserId'`, org.ID); n != 0 {
		t.Fatalf("timeline names a grant that did not happen: %d", n)
	}
}

// Into the organization the access list of a restricted incident stops granting anything; the
// timeline entry names the people who lose access through it.
func TestIntegrationMoveRestrictedToOrganizationNamesLostAccess(t *testing.T) {
	f := newMgr(t, "incmovelost")
	sec := f.create(f.owner, incidents.CreateInput{Source: incidents.SourceSecurity})
	for _, u := range []uuid.UUID{f.member2, f.projectOnly, f.maintainer} {
		if err := f.m.GrantAccess(f.ctx, f.actor(f.owner), sec.ID, u); err != nil {
			t.Fatalf("grant: %v", err)
		}
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.member2), sec.ID); err != nil {
		t.Fatalf("granted member reads it in the project: %v", err)
	}
	sec, _ = f.m.Get(f.ctx, f.actor(f.owner), sec.ID)
	if _, err := f.m.Move(f.ctx, f.actor(f.owner), sec.ID, incidents.MoveInput{ProjectID: toOrg, Version: sec.Version}); err != nil {
		t.Fatalf("to organization: %v", err)
	}
	// The maintainer keeps it through organization security, so is not named.
	lost := fmt.Sprintf(`["%s", "%s"]`, f.member2, f.projectOnly)
	if n := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = 'details_changed'
		AND jsonb_array_length(data->'accessLostUserIds') = 2 AND data->'accessLostUserIds' @> $2::jsonb`, sec.ID, lost); n != 1 {
		t.Fatalf("the timeline entry must name who loses access: %d", n)
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.member2), sec.ID); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("the access list must no longer grant: %v", err)
	}
	if _, err := f.m.Get(f.ctx, f.actor(f.maintainer), sec.ID); err != nil {
		t.Fatalf("organization security reads it: %v", err)
	}
}

// A person who takes a restricted incident out of their own sight, as the commander who hands over or
// the maintainer who restricts it, is added to the access list. Nobody else is.
func TestIntegrationChangeKeepsSightOfRestricted(t *testing.T) {
	f := newMgr(t, "inckeepsight")
	granted := func(id, user uuid.UUID, kind, action string) {
		t.Helper()
		if n := f.count(`SELECT count(*) FROM incident_access WHERE incident_id = $1`, id); n != 1 {
			t.Fatalf("access list has %d people, want 1", n)
		}
		if n := f.count(`SELECT count(*) FROM incident_access WHERE incident_id = $1 AND user_id = $2 AND granted_by = $2`, id, user); n != 1 {
			t.Fatal("the person who made the change must be on the access list")
		}
		if n := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = $2 AND data->>'accessGrantedUserId' = $3`, id, kind, user.String()); n != 1 {
			t.Fatalf("the timeline entry must name the person: %d", n)
		}
		if n := f.count(`SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = $2 AND metadata->>'accessGrantedUserId' = $3`, id.String(), action, user.String()); n != 1 {
			t.Fatalf("the audit row must name the person: %d", n)
		}
		if _, err := f.m.Get(f.ctx, f.actor(user), id); err != nil {
			t.Fatalf("the person must still read it: %v", err)
		}
	}

	for name, to := range map[string]*uuid.UUID{"hand over": &f.owner, "clear": nil} {
		sec := f.create(f.owner, incidents.CreateInput{Source: incidents.SourceSecurity, CommanderUserID: &f.member})
		got, err := f.m.SetCommander(f.ctx, f.actor(f.member), sec.ID, to)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if (to == nil) != (got.CommanderUserID == nil) || (to != nil && *got.CommanderUserID != *to) {
			t.Fatalf("%s: commander %v", name, got.CommanderUserID)
		}
		granted(sec.ID, f.member, "commander_changed", "incident.commander_changed")
	}

	restricted := incidents.VisibilityRestricted
	in := f.create(f.owner, incidents.CreateInput{})
	got, err := f.m.Update(f.ctx, f.actor(f.maintainer), in.ID, incidents.UpdateInput{Version: in.Version, Visibility: &restricted})
	if err != nil || got.Visibility != restricted {
		t.Fatalf("restrict: %v %s", err, got.Visibility)
	}
	granted(in.ID, f.maintainer, "details_changed", "incident.updated")
	if _, err := f.m.Get(f.ctx, f.actor(f.member), in.ID); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("a member reads the restricted incident: %v", err)
	}

	// The creator still reads it, so is not added. The old commander gets no access from a change by another person.
	own := f.create(f.maintainer, incidents.CreateInput{CommanderUserID: &f.member})
	if _, err := f.m.Update(f.ctx, f.actor(f.maintainer), own.ID, incidents.UpdateInput{Version: own.Version, Visibility: &restricted}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.SetCommander(f.ctx, f.actor(f.maintainer), own.ID, nil); err != nil {
		t.Fatal(err)
	}
	if n := f.count(`SELECT count(*) FROM incident_access WHERE incident_id = $1`, own.ID); n != 0 {
		t.Fatalf("access list has %d people, want none", n)
	}
}
