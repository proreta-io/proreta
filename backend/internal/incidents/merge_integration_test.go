package incidents_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// autoIncident opens an automatic incident of a new monitor of the default project.
func (f *mgr) autoIncident(name string) (incident, monitor uuid.UUID) {
	f.t.Helper()
	monitor, incident = uuid.New(), uuid.New()
	f.exec(`INSERT INTO monitors (id, tenant_id, project_id, name, config) VALUES ($1, $2, $3, $4, '{"url":"https://example.com"}')`, monitor, tenantA, f.project, name)
	f.exec(`INSERT INTO monitor_state (tenant_id, monitor_id) VALUES ($1, $2)`, tenantA, monitor)
	f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, reason) VALUES ($1, $2, $3, now() - interval '5 minutes', 'timeout')`, incident, tenantA, monitor)
	f.exec(`INSERT INTO incident_monitors (tenant_id, incident_id, monitor_id) VALUES ($1, $2, $3)`, tenantA, incident, monitor)
	f.exec(`UPDATE monitor_state SET status = 'down', current_incident_id = $3 WHERE tenant_id = $1 AND monitor_id = $2`, tenantA, monitor, incident)
	return incident, monitor
}

func (f *mgr) merged(id uuid.UUID) *uuid.UUID {
	f.t.Helper()
	var into *uuid.UUID
	if err := f.admin.QueryRow(f.ctx, `SELECT merged_into_id FROM incidents WHERE id = $1`, id).Scan(&into); err != nil {
		f.t.Fatal(err)
	}
	return into
}

func (f *mgr) listed(user uuid.UUID, id uuid.UUID) bool {
	f.t.Helper()
	got, _, err := f.m.List(f.ctx, f.actor(user), incidents.ListFilter{})
	if err != nil {
		f.t.Fatal(err)
	}
	for _, in := range got {
		if in.ID == id {
			return true
		}
	}
	return false
}

// A manual incident merged into another one is resolved, hidden and its monitors move over.
func TestIntegrationMergeManualIntoManual(t *testing.T) {
	f := newMgr(t, "mergemanual")
	into := f.create(f.member, incidents.CreateInput{Title: "Checkout down", MonitorIDs: []uuid.UUID{f.monitor}})
	_, otherMonitor := f.autoIncident("Search")
	from := f.create(f.member, incidents.CreateInput{Title: "Search slow", MonitorIDs: []uuid.UUID{otherMonitor}})

	out, err := f.m.Merge(f.ctx, f.actor(f.maintainer), from.ID, into.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out.ID != into.ID || out.Status == incidents.StatusResolved {
		t.Fatalf("result = %s %s", out.ID, out.Status)
	}
	if len(out.MonitorIDs) != 2 {
		t.Fatalf("monitors of the target = %v", out.MonitorIDs)
	}
	got, err := f.m.Get(f.ctx, f.actor(f.maintainer), from.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != incidents.StatusResolved || got.ResolveReason != "merged" || got.MergedIntoID == nil || *got.MergedIntoID != into.ID {
		t.Fatalf("merged incident = %s %q %v", got.Status, got.ResolveReason, got.MergedIntoID)
	}
	if f.listed(f.member, from.ID) || !f.listed(f.member, into.ID) {
		t.Fatal("the merged incident must leave the register and the target stay")
	}
	for id, n := range map[uuid.UUID]int{from.ID: 1, into.ID: 1} {
		if c := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = 'merged'`, id); c != n {
			t.Fatalf("merged events of %s = %d", id, c)
		}
	}
	if c := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1 AND kind = 'merged' AND data->>'title' = 'Search slow' AND data->>'incidentId' = $2`, into.ID, from.ID.String()); c != 1 {
		t.Fatalf("the target's entry does not name the merged incident: %d", c)
	}
	if c := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.merged'`); c != 1 {
		t.Fatalf("audit rows = %d", c)
	}
}

// An automatic incident merged into a manual one stays open for its monitor and is hidden.
func TestIntegrationMergeAutomaticIntoManual(t *testing.T) {
	f := newMgr(t, "mergeauto")
	into := f.create(f.member, incidents.CreateInput{Title: "Outage"})
	auto, monitor := f.autoIncident("Search")

	out, err := f.m.Merge(f.ctx, f.actor(f.member2), auto, into.ID)
	if err == nil {
		t.Fatalf("a member merged: %v", out.ID)
	}
	if !errors.Is(err, authz.ErrProjectForbidden) {
		t.Fatalf("member: %v", err)
	}
	if out, err = f.m.Merge(f.ctx, f.actor(f.maintainer), auto, into.ID); err != nil {
		t.Fatal(err)
	}
	if out.ID != into.ID || len(out.MonitorIDs) != 1 || out.MonitorIDs[0] != monitor {
		t.Fatalf("target = %s %v", out.ID, out.MonitorIDs)
	}
	if f.count(`SELECT count(*) FROM incidents WHERE id = $1 AND resolved_at IS NULL`, auto) != 1 || f.merged(auto) == nil {
		t.Fatal("the automatic incident must stay open and merged")
	}
	if f.listed(f.member, auto) {
		t.Fatal("the merged automatic incident is still listed")
	}
	if s, err := f.m.Stats(f.ctx, f.actor(f.member), nil, time.Now().Add(-24*time.Hour), time.Now().Add(time.Hour)); err != nil || s.BySource[incidents.SourceMonitor] != 0 {
		t.Fatalf("stats count the merged incident: %+v %v", s, err)
	}
	if _, err := f.m.Merge(f.ctx, f.actor(f.maintainer), auto, into.ID); !errors.Is(err, incidents.ErrInvalidTransition) {
		t.Fatalf("merging twice: %v", err)
	}
}

// Merging into an automatic incident opens a manual one that both are merged into.
func TestIntegrationMergeIntoAutomaticOpensManual(t *testing.T) {
	f := newMgr(t, "mergeopen")
	a, monA := f.autoIncident("Shop")
	b, monB := f.autoIncident("Search")

	out, err := f.m.Merge(f.ctx, f.actor(f.maintainer), a, b)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != incidents.SourceManual || out.ID == a || out.ID == b || out.Title != "Merged incidents" || out.Status == incidents.StatusResolved {
		t.Fatalf("result = %+v", out)
	}
	if len(out.MonitorIDs) != 2 {
		t.Fatalf("monitors = %v (%s, %s)", out.MonitorIDs, monA, monB)
	}
	for _, id := range []uuid.UUID{a, b} {
		if m := f.merged(id); m == nil || *m != out.ID {
			t.Fatalf("%s merged into %v", id, m)
		}
		if f.listed(f.member, id) {
			t.Fatalf("%s is still listed", id)
		}
	}
	if !f.listed(f.member, out.ID) {
		t.Fatal("the new incident is not listed")
	}
}

func TestIntegrationMergeRules(t *testing.T) {
	f := newMgr(t, "mergerules")
	maintainer := f.actor(f.maintainer)
	one := f.create(f.member, incidents.CreateInput{Title: "One"})
	two := f.create(f.member, incidents.CreateInput{Title: "Two", PublicTitle: "Checkout is slow"})

	var verr *validation.Error
	if _, err := f.m.Merge(f.ctx, maintainer, one.ID, one.ID); !errors.As(err, &verr) {
		t.Fatalf("into itself: %v", err)
	}
	if _, err := f.m.Merge(f.ctx, maintainer, one.ID, uuid.New()); !errors.Is(err, incidents.ErrNotFound) {
		t.Fatalf("missing target: %v", err)
	}

	// Another project of the same organization.
	other := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Other', 'other')`, other, tenantA)
	elsewhere := f.create(f.member, incidents.CreateInput{Title: "Elsewhere", ProjectID: other})
	if _, err := f.m.Merge(f.ctx, maintainer, one.ID, elsewhere.ID); !errors.As(err, &verr) {
		t.Fatalf("another project: %v", err)
	}

	// Restricted, security and published incidents are refused.
	restricted := f.create(f.member, incidents.CreateInput{Title: "Private", Visibility: incidents.VisibilityRestricted})
	if _, err := f.m.Merge(f.ctx, f.actor(f.owner), restricted.ID, one.ID); !errors.Is(err, incidents.ErrInvalidTransition) {
		t.Fatalf("restricted: %v", err)
	}
	if _, err := f.m.PublishOnPage(f.ctx, maintainer, two.ID, f.page, "none"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Merge(f.ctx, maintainer, two.ID, one.ID); !errors.Is(err, incidents.ErrInvalidTransition) {
		t.Fatalf("published: %v", err)
	}

	// A resolved incident is not merged, and a viewer cannot merge.
	f.exec(`UPDATE incidents SET resolved_at = now(), resolve_reason = 'manual' WHERE id = $1`, one.ID)
	if _, err := f.m.Merge(f.ctx, maintainer, one.ID, two.ID); !errors.Is(err, incidents.ErrResolved) {
		t.Fatalf("resolved: %v", err)
	}
	if _, err := f.m.Merge(f.ctx, f.actor(f.viewer), two.ID, elsewhere.ID); err == nil {
		t.Fatal("a viewer merged")
	}
}

// A merged incident is found in the archive view and not in the live list, and what was merged
// into it follows it when it is merged on.
func TestIntegrationMergedIncidentsAreInTheArchive(t *testing.T) {
	f := newMgr(t, "mergearchive")
	maintainer := f.actor(f.maintainer)
	a := f.create(f.member, incidents.CreateInput{Title: "A"})
	b := f.create(f.member, incidents.CreateInput{Title: "B"})
	c := f.create(f.member, incidents.CreateInput{Title: "C"})
	if _, err := f.m.Merge(f.ctx, maintainer, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.Merge(f.ctx, maintainer, b.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if m := f.merged(a.ID); m == nil || *m != c.ID {
		t.Fatalf("a was merged into %v, want the end of the chain", m)
	}
	live, _, err := f.m.List(f.ctx, maintainer, incidents.ListFilter{})
	if err != nil || len(live) != 1 || live[0].ID != c.ID {
		t.Fatalf("live list = %d, %v", len(live), err)
	}
	archive, _, err := f.m.List(f.ctx, maintainer, incidents.ListFilter{Archived: true})
	if err != nil || len(archive) != 2 {
		t.Fatalf("archive = %d, %v", len(archive), err)
	}
	for _, in := range archive {
		if in.MergedIntoID == nil || *in.MergedIntoID != c.ID {
			t.Fatalf("the list does not say where %s went: %v", in.ID, in.MergedIntoID)
		}
	}
}
