package incidents_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/statuspages/statuspagesdb"
)

func (f *mgr) resolved(by uuid.UUID, in incidents.CreateInput) incidents.Incident {
	f.t.Helper()
	created := f.create(by, in)
	out, _, err := f.m.SetStatus(f.ctx, f.actor(f.owner), created.ID, incidents.StatusInput{Status: incidents.StatusResolved})
	if err != nil {
		f.t.Fatalf("resolve: %v", err)
	}
	return out
}

func TestIntegrationDeleteIncident(t *testing.T) {
	f := newMgr(t, "incdelete")
	in := f.resolved(f.member, incidents.CreateInput{Tags: []string{"db"}, MonitorIDs: []uuid.UUID{f.monitor}})
	title := "Add an alert"
	if _, err := f.m.AddFollowup(f.ctx, f.actor(f.member), in.ID, incidents.FollowupInput{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.owner), in.ID, f.page, ""); err != nil {
		t.Logf("publish (not needed for the test): %v", err)
	}

	// Only organization owners and maintainers may delete, and only what is resolved.
	for _, who := range []uuid.UUID{f.member, f.viewer, f.projectOnly} {
		mustErr(t, f.m.Delete(f.ctx, f.actor(who), in.ID), authz.ErrProjectForbidden)
	}
	open := f.create(f.member, incidents.CreateInput{})
	mustErr(t, f.m.Delete(f.ctx, f.actor(f.owner), open.ID), incidents.ErrInvalidTransition)
	if n := f.count(`SELECT count(*) FROM incidents WHERE id = $1`, in.ID); n != 1 {
		t.Fatalf("a refused delete changed something: %d", n)
	}
	// Another organization cannot see it.
	mustErr(t, f.m.Delete(f.ctx, f.actorB(), in.ID), incidents.ErrNotFound)

	if err := f.m.Delete(f.ctx, f.actor(f.maintainer), in.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	for _, table := range []string{"incidents", "incident_events", "incident_followups", "incident_tags", "incident_monitors"} {
		col := "incident_id"
		if table == "incidents" {
			col = "id"
		}
		if n := f.count(fmt.Sprintf(`SELECT count(*) FROM %s WHERE %s = $1`, table, col), in.ID); n != 0 {
			t.Fatalf("%s still has %d rows", table, n)
		}
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.deleted' AND entity_id = $1`, in.ID.String()); n != 1 {
		t.Fatalf("audit rows: %d", n)
	}
	mustErr(t, f.m.Delete(f.ctx, f.actor(f.owner), in.ID), incidents.ErrNotFound)
	// The other incident and its timeline are untouched, and the timeline is still append-only.
	if n := f.count(`SELECT count(*) FROM incident_events WHERE incident_id = $1`, open.ID); n == 0 {
		t.Fatal("events of another incident were deleted")
	}
	err := db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantA), func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx, `DELETE FROM incident_events WHERE incident_id = $1`, open.ID)
		return err
	})
	if err == nil {
		t.Fatal("the api role deleted timeline entries directly")
	}
}

func TestIntegrationDeleteArchived(t *testing.T) {
	f := newMgr(t, "incpurge")
	var gone []uuid.UUID
	for i := 0; i < 3; i++ {
		in := f.resolved(f.member, incidents.CreateInput{})
		if i < 2 {
			if _, err := f.m.Archive(f.ctx, f.actor(f.member), in.ID, true); err != nil {
				t.Fatal(err)
			}
			gone = append(gone, in.ID)
		}
	}
	open := f.create(f.member, incidents.CreateInput{})

	_, err := f.m.DeleteArchived(f.ctx, f.actor(f.member), nil, nil)
	mustErr(t, err, authz.ErrProjectForbidden)
	// A project of another organization matches nothing.
	if n, err := f.m.DeleteArchived(f.ctx, f.actor(f.owner), &f.projectB, nil); err != nil || n != 0 {
		t.Fatalf("foreign project: %d %v", n, err)
	}

	n, err := f.m.DeleteArchived(f.ctx, f.actor(f.owner), &f.project, nil)
	if err != nil || n != 2 {
		t.Fatalf("deleted %d: %v", n, err)
	}
	for _, id := range gone {
		if c := f.count(`SELECT count(*) FROM incidents WHERE id = $1`, id); c != 0 {
			t.Fatalf("%s still exists", id)
		}
	}
	// Resolved but not archived, and open ones stay.
	if c := f.count(`SELECT count(*) FROM incidents WHERE tenant_id = $1`, tenantA); c != 2 {
		t.Fatalf("%d incidents left, want the open one and the unarchived resolved one", c)
	}
	if c := f.count(`SELECT count(*) FROM incidents WHERE id = $1`, open.ID); c != 1 {
		t.Fatal("open incident deleted")
	}
	if c := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.deleted_bulk'`); c != 1 {
		t.Fatalf("bulk audit rows: %d", c)
	}
}

// An archived or merged automatic incident no longer counts against the heartbeat bars or the
// list of a status page.
func TestIntegrationArchivedAutomaticIncidentLeavesTheStatusPage(t *testing.T) {
	f := newMgr(t, "incpagearchive")
	auto := uuid.New()
	f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, resolved_at, resolve_reason, reason)
		VALUES ($1, $2, $3, now() - interval '2 hour', now() - interval '1 hour', 'recovered', 'timeout')`, auto, tenantA, f.monitor)
	f.exec(`INSERT INTO incident_monitors (tenant_id, incident_id, monitor_id) VALUES ($1, $2, $3)`, tenantA, auto, f.monitor)
	since := time.Now().Add(-24 * time.Hour)
	recent := func() int {
		var n int
		err := db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantA), func(tx pgx.Tx) error {
			rows, err := statuspagesdb.New(tx).RecentIncidents(f.ctx, statuspagesdb.RecentIncidentsParams{TenantID: uuid.MustParse(tenantA),
				MonitorIds: []uuid.UUID{f.monitor}, Since: &since})
			n = len(rows)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := recent(); n != 1 {
		t.Fatalf("before archiving: %d", n)
	}
	// Archiving an automatic incident changes public figures: a project member may not, a manager may.
	_, err := f.m.Archive(f.ctx, f.actor(f.member), auto, true)
	mustErr(t, err, authz.ErrProjectForbidden)
	if n, err := f.m.ArchiveResolved(f.ctx, f.actor(f.member), nil, nil); err != nil || n != 0 {
		t.Fatalf("a member's bulk archive took %d automatic incidents: %v", n, err)
	}
	if n := recent(); n != 1 {
		t.Fatalf("a refused archive changed the page: %d", n)
	}
	if _, err := f.m.Archive(f.ctx, f.actor(f.owner), auto, true); err != nil {
		t.Fatal(err)
	}
	if n := recent(); n != 0 {
		t.Fatalf("archived incident still on the page: %d", n)
	}
	if _, err := f.m.Archive(f.ctx, f.actor(f.owner), auto, false); err != nil {
		t.Fatal(err)
	}
	if n := recent(); n != 1 {
		t.Fatalf("unarchived incident is back: %d", n)
	}
}

// Archived incidents of other monitors, newer than the ones of the monitor being cleared, must
// not keep the purge from reaching them.
func TestIntegrationDeleteArchivedByMonitor(t *testing.T) {
	f := newMgr(t, "incpurgemon")
	other := uuid.New()
	f.exec(`INSERT INTO monitors (id, tenant_id, project_id, name, config) VALUES ($1, $2, $3, 'Blog', '{"url":"https://blog.example.com"}')`, other, tenantA, f.project)
	f.exec(`INSERT INTO monitor_state (tenant_id, monitor_id) VALUES ($1, $2)`, tenantA, other)
	add := func(monitor uuid.UUID, startedAgo string) uuid.UUID {
		id := uuid.New()
		f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, resolved_at, resolve_reason, reason, archived_at)
			VALUES ($1, $2, $3, now() - interval '`+startedAgo+`', now() - interval '`+startedAgo+`' + interval '1 minute', 'recovered', 'timeout', now())`, id, tenantA, monitor)
		return id
	}
	mine := add(f.monitor, "10 days")
	for i := 0; i < 150; i++ {
		add(other, fmt.Sprintf("%d minutes", i+1))
	}
	n, err := f.m.DeleteArchived(f.ctx, f.actor(f.owner), nil, &f.monitor)
	if err != nil || n != 1 {
		t.Fatalf("deleted %d: %v", n, err)
	}
	if c := f.count(`SELECT count(*) FROM incidents WHERE id = $1`, mine); c != 0 {
		t.Fatal("the incident of the monitor survived")
	}
	if c := f.count(`SELECT count(*) FROM incidents WHERE monitor_id = $1`, other); c != 150 {
		t.Fatalf("incidents of the other monitor: %d", c)
	}
}

// A merged automatic incident that is still open is an outage still running: it stays on the page.
func TestIntegrationMergedOpenIncidentStaysOnTheStatusPage(t *testing.T) {
	f := newMgr(t, "incmergedopen")
	parent := f.create(f.member, incidents.CreateInput{})
	id := uuid.New()
	f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, reason, merged_into_id) VALUES ($1, $2, $3, now() - interval '1 hour', 'timeout', $4)`,
		id, tenantA, f.monitor, parent.ID)
	since := time.Now().Add(-24 * time.Hour)
	var n int
	err := db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantA), func(tx pgx.Tx) error {
		rows, err := statuspagesdb.New(tx).RecentIncidents(f.ctx, statuspagesdb.RecentIncidentsParams{TenantID: uuid.MustParse(tenantA),
			MonitorIds: []uuid.UUID{f.monitor}, Since: &since})
		n = len(rows)
		return err
	})
	if err != nil || n != 1 {
		t.Fatalf("open merged incident on the page: %d %v", n, err)
	}
}
