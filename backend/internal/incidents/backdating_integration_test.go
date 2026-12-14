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

// An incident entered afterwards does not show the moment it was written: with a past start the
// milestones stay empty, the status moves fill them with the real times, and both can be corrected.
func TestIntegrationRecordedMilestones(t *testing.T) {
	f := newMgr(t, "incmilestones")
	start := time.Now().UTC().Add(-10 * 24 * time.Hour).Truncate(time.Second)
	in := f.create(f.member, incidents.CreateInput{StartedAt: &start, Status: incidents.StatusMitigated})
	if in.AcknowledgedAt != nil || in.MitigatedAt != nil {
		t.Fatalf("a past start must not record now: ack %v mit %v", in.AcknowledgedAt, in.MitigatedAt)
	}
	live := f.create(f.member, incidents.CreateInput{Status: incidents.StatusMitigated})
	if live.AcknowledgedAt == nil || live.MitigatedAt == nil {
		t.Fatalf("an incident of now is acknowledged and mitigated now: %+v", live)
	}

	// The real sequence: taken at 05:10, mitigated at 08:45.
	ack, mit := start.Add(40*time.Minute), start.Add(4*time.Hour+15*time.Minute)
	st, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusInvestigating, At: &ack})
	if err != nil || st.AcknowledgedAt == nil || !st.AcknowledgedAt.Equal(ack) || st.MitigatedAt != nil {
		t.Fatalf("investigating at: %+v %v", st, err)
	}
	st, _, err = f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusMitigated, At: &mit})
	if err != nil || !st.AcknowledgedAt.Equal(ack) || st.MitigatedAt == nil || !st.MitigatedAt.Equal(mit) {
		t.Fatalf("mitigated at: %+v %v", st, err)
	}

	// Explicit times at creation, and the rules around them.
	bad := start.Add(-time.Hour)
	_, err = f.m.Create(f.ctx, f.actor(f.member), incidents.CreateInput{ProjectID: f.project, Title: "t", Severity: "sev3", StartedAt: &start, AcknowledgedAt: &bad})
	mustField(t, err, "acknowledgedAt")
	_, err = f.m.Create(f.ctx, f.actor(f.member), incidents.CreateInput{ProjectID: f.project, Title: "t", Severity: "sev3", StartedAt: &start, MitigatedAt: &mit})
	mustField(t, err, "mitigatedAt") // status is investigating
	both, err := f.m.Create(f.ctx, f.actor(f.member), incidents.CreateInput{ProjectID: f.project, Title: "t", Severity: "sev3", StartedAt: &start,
		Status: incidents.StatusMitigated, AcknowledgedAt: &ack, MitigatedAt: &mit})
	if err != nil || !both.AcknowledgedAt.Equal(ack) || !both.MitigatedAt.Equal(mit) {
		t.Fatalf("create with times: %+v %v", both, err)
	}

	// Correct the times of an incident that already has wrong ones (the first customer's case).
	wrong := f.create(f.member, incidents.CreateInput{Status: incidents.StatusMitigated})
	_, err = f.m.Update(f.ctx, f.actor(f.member), wrong.ID, incidents.UpdateInput{Version: wrong.Version, MitigatedAt: &mit})
	mustErr(t, err, authz.ErrProjectForbidden)
	up, err := f.m.Update(f.ctx, f.actor(f.owner), wrong.ID, incidents.UpdateInput{Version: wrong.Version, StartedAt: &start, AcknowledgedAt: &ack, MitigatedAt: &mit})
	if err != nil || !up.AcknowledgedAt.Equal(ack) || !up.MitigatedAt.Equal(mit) {
		t.Fatalf("correct both: %+v %v", up, err)
	}
	before, after := ack.Add(-time.Minute), time.Now().UTC().Add(time.Hour)
	for field, in := range map[string]incidents.UpdateInput{
		"mitigatedAt":    {Version: up.Version, MitigatedAt: &before}, // before acknowledgedAt
		"acknowledgedAt": {Version: up.Version, AcknowledgedAt: &after},
	} {
		_, err = f.m.Update(f.ctx, f.actor(f.owner), wrong.ID, in)
		mustField(t, err, field)
	}

	// mitigatedAt needs a mitigated or resolved incident.
	inv := f.create(f.member, incidents.CreateInput{})
	_, err = f.m.Update(f.ctx, f.actor(f.owner), inv.ID, incidents.UpdateInput{Version: inv.Version, MitigatedAt: &mit})
	mustField(t, err, "mitigatedAt")
}
