package incidents_test

import (
	"testing"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
)

func TestIntegrationDeleteFollowup(t *testing.T) {
	f := newMgr(t, "incfudelete")
	in := f.create(f.member, incidents.CreateInput{})
	other := f.create(f.member, incidents.CreateInput{})
	title := "Add an alert"
	mine, err := f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := f.m.AddFollowup(f.ctx, f.actor(f.member), other.ID, incidents.FollowupInput{Title: &title})
	if err != nil {
		t.Fatal(err)
	}

	// Another member did not add it and has no incident.manage; a viewer cannot change anything.
	mustErr(t, f.m.DeleteFollowup(f.ctx, f.actor(f.member2), in.ID, mine.ID), authz.ErrProjectForbidden)
	mustErr(t, f.m.DeleteFollowup(f.ctx, f.actor(f.viewer), in.ID, mine.ID), authz.ErrProjectForbidden)
	// A follow-up of another incident is not found through this one.
	mustErr(t, f.m.DeleteFollowup(f.ctx, f.actor(f.member), in.ID, foreign.ID), incidents.ErrNotFound)

	if err := f.m.DeleteFollowup(f.ctx, f.actor(f.member), in.ID, mine.ID); err != nil {
		t.Fatalf("author: %v", err)
	}
	mustErr(t, f.m.DeleteFollowup(f.ctx, f.actor(f.member), in.ID, mine.ID), incidents.ErrNotFound)
	// incident.manage (a maintainer) may delete one somebody else added.
	if err := f.m.DeleteFollowup(f.ctx, f.actor(f.maintainer), other.ID, foreign.ID); err != nil {
		t.Fatalf("maintainer: %v", err)
	}
	if n := f.count(`SELECT count(*) FROM incident_followups`); n != 0 {
		t.Fatalf("%d follow-ups left", n)
	}
	evs, _, err := f.m.ListEvents(f.ctx, f.actor(f.owner), in.ID, false, pagecursor.Page{})
	if err != nil {
		t.Fatal(err)
	}
	removed := false
	for _, e := range evs {
		if e.Kind == "followup_changed" && e.Data["removed"] == true && e.Body == title {
			removed = true
		}
	}
	if !removed {
		t.Fatalf("no removal entry in the timeline: %+v", evs)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.followup_removed'`); n != 2 {
		t.Fatalf("audit rows: %d", n)
	}
}
