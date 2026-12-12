package incidents_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents"
)

func TestIntegrationMoveIncident(t *testing.T) {
	f := newMgr(t, "incmove")
	web := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Web', 'web')`, web, tenantA)

	in := f.create(f.member, incidents.CreateInput{PublicTitle: "Slow checkout", MonitorIDs: []uuid.UUID{f.monitor}, CommanderUserID: &f.projectOnly})
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.owner), in.ID, f.page, ""); err != nil {
		t.Fatalf("publish: %v", err)
	}
	in, _ = f.m.Get(f.ctx, f.actor(f.owner), in.ID)

	mustErr(t, func() error {
		_, err := f.m.Move(f.ctx, f.actor(f.member), in.ID, incidents.MoveInput{ProjectID: web, Version: in.Version})
		return err
	}(), authz.ErrProjectForbidden)
	_, err := f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: web, Version: in.Version + 5})
	mustErr(t, err, incidents.ErrConflict)
	_, err = f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: f.project, Version: in.Version})
	mustField(t, err, "projectId")
	_, err = f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: f.projectB, Version: in.Version})
	mustField(t, err, "projectId")
	// The commander works in the old project only: change them first.
	_, err = f.m.Move(f.ctx, f.actor(f.owner), in.ID, incidents.MoveInput{ProjectID: web, Version: in.Version})
	mustField(t, err, "commanderUserId")
	if n := f.count(`SELECT count(*) FROM incidents WHERE id = $1 AND project_id = $2`, in.ID, f.project); n != 1 {
		t.Fatal("a refused move changed the incident")
	}
	cmd, err := f.m.SetCommander(f.ctx, f.actor(f.owner), in.ID, &f.member)
	if err != nil {
		t.Fatal(err)
	}

	moved, err := f.m.Move(f.ctx, f.actor(f.maintainer), in.ID, incidents.MoveInput{ProjectID: web, Version: cmd.Version})
	if err != nil {
		t.Fatalf("move: %v", err)
	}
	if moved.ProjectID == nil || *moved.ProjectID != web || moved.Number == nil || *moved.Number != 1 {
		t.Fatalf("moved: project %v number %v", moved.ProjectID, moved.Number)
	}
	if len(moved.MonitorIDs) != 0 || len(moved.PageIDs) != 0 {
		t.Fatalf("the old project's monitor and page must be unlinked: %v %v", moved.MonitorIDs, moved.PageIDs)
	}
	if n := f.count(`SELECT count(*) FROM audit_log WHERE action = 'incident.moved' AND entity_id = $1`, in.ID.String()); n != 1 {
		t.Fatalf("audit rows: %d", n)
	}

	// The next incident of the old project keeps counting there, and an automatic one stays put.
	next := f.create(f.member, incidents.CreateInput{})
	if *next.Number != 2 {
		t.Fatalf("old project's counter: %d", *next.Number)
	}
	auto := uuid.New()
	f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at, reason) VALUES ($1, $2, $3, now(), 'timeout')`, auto, tenantA, f.monitor)
	_, err = f.m.Move(f.ctx, f.actor(f.owner), auto, incidents.MoveInput{ProjectID: web, Version: 1})
	mustErr(t, err, incidents.ErrAutomatic)
}

// A merge cannot be undone and the other half stays where it is, so neither side of one moves.
func TestIntegrationMoveRefusedAfterMerge(t *testing.T) {
	f := newMgr(t, "incmovemerged")
	web := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Web', 'web')`, web, tenantA)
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
		_, err = f.m.Move(f.ctx, f.actor(f.owner), id, incidents.MoveInput{ProjectID: web, Version: cur.Version})
		mustField(t, err, "projectId")
	}
}
