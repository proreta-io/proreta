package incidents_test

import (
	"testing"
	"time"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
)

// An incident that really lasted five hours, nine days ago, is recorded with those times while
// the timeline keeps the moment each entry was written.
func TestIntegrationBackdatedStatus(t *testing.T) {
	f := newMgr(t, "incbackdate")
	start := time.Now().UTC().Add(-9 * 24 * time.Hour).Truncate(time.Second)
	end := start.Add(5 * time.Hour)
	in := f.create(f.member, incidents.CreateInput{StartedAt: &start})
	if !in.StartedAt.Equal(start) {
		t.Fatalf("startedAt %v want %v", in.StartedAt, start)
	}

	before, future := start.Add(-time.Minute), time.Now().UTC().Add(time.Hour)
	for _, at := range []time.Time{before, future} {
		_, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved, At: &at})
		mustField(t, err, "at")
	}

	res, ev, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved, At: &end, Body: "fixed"})
	if err != nil || res.ResolvedAt == nil || !res.ResolvedAt.Equal(end) {
		t.Fatalf("resolve at: %+v %v", res, err)
	}
	if res.MitigatedAt == nil || !res.MitigatedAt.Equal(end) || res.AcknowledgedAt == nil || res.AcknowledgedAt.After(end) {
		t.Fatalf("milestones must not trail the resolution: ack %v mit %v", res.AcknowledgedAt, res.MitigatedAt)
	}
	if time.Since(ev.At) > time.Minute || ev.Data["effectiveAt"] != end.Format(time.RFC3339) {
		t.Fatalf("event keeps the real time and carries the effective one: %v %v", ev.At, ev.Data)
	}

	// Correcting a resolved incident needs incident.manage, an owner has it.
	later := end.Add(time.Hour)
	_, err = f.m.Update(f.ctx, f.actor(f.member), in.ID, incidents.UpdateInput{Version: res.Version, ResolvedAt: &later})
	mustErr(t, err, authz.ErrProjectForbidden)
	up, err := f.m.Update(f.ctx, f.actor(f.owner), in.ID, incidents.UpdateInput{Version: res.Version, ResolvedAt: &later})
	if err != nil || !up.ResolvedAt.Equal(later) {
		t.Fatalf("correct resolvedAt: %+v %v", up, err)
	}
	tooLate := start.Add(time.Hour)
	_, err = f.m.Update(f.ctx, f.actor(f.owner), in.ID, incidents.UpdateInput{Version: up.Version, StartedAt: &later, ResolvedAt: &tooLate})
	mustField(t, err, "resolvedAt")
	earlier := start.Add(-time.Hour)
	up, err = f.m.Update(f.ctx, f.actor(f.owner), in.ID, incidents.UpdateInput{Version: up.Version, StartedAt: &earlier})
	if err != nil || !up.StartedAt.Equal(earlier) {
		t.Fatalf("correct startedAt: %+v %v", up, err)
	}

	// The change is on the timeline as a details change naming both fields.
	evs, _, err := f.m.ListEvents(f.ctx, f.actor(f.owner), in.ID, false, pagecursor.Page{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range evs {
		if e.Kind == "details_changed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no details_changed entry in %d events", len(evs))
	}

	// ResolvedAt is refused on an incident that is still open.
	open := f.create(f.member, incidents.CreateInput{})
	_, err = f.m.Update(f.ctx, f.actor(f.owner), open.ID, incidents.UpdateInput{Version: open.Version, ResolvedAt: &end})
	mustField(t, err, "resolvedAt")
}
