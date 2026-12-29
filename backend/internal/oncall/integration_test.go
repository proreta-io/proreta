package oncall_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/oncall"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// TestIntegrationChangeOfTheSettings: a change without a date leaves the running shift alone, a
// dated one starts exactly then, and there is one planned change at a time.
func TestIntegrationChangeOfTheSettings(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("oncallchange"))
	ctx := context.Background()
	tenant, anna, bohdan := uuid.New(), uuid.New(), uuid.New()
	pgtest.MustExec(t, env.AdminConn(t),
		`INSERT INTO tenants (id, slug, name) VALUES ('`+tenant.String()+`', 'a', 'A')`,
		`INSERT INTO users (id, email) VALUES ('`+anna.String()+`', 'anna@example.com'), ('`+bohdan.String()+`', 'bohdan@example.com')`,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+tenant.String()+`', '`+anna.String()+`', 'owner'), ('`+tenant.String()+`', '`+bohdan.String()+`', 'member')`)
	at := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	clk := clock.NewFake(at("2026-01-06T02:00:00Z")) // 04:00 on Tuesday in Kyiv
	svc := oncall.NewService(env.Pool(t, env.APIURL, 2), clk)
	a := oncall.Actor{TenantID: tenant, Access: authz.Actor{UserID: anna, Role: authz.Owner}}
	settings := func(startsAt *time.Time, people ...uuid.UUID) oncall.RotationInput {
		return oncall.RotationInput{TimeZone: "Europe/Kyiv", StartsAt: startsAt, Shifts: []oncall.Shift{
			{Name: "Night", Start: 21 * 60, End: 9 * 60, Days: []int{1, 2, 3, 4, 5, 6, 7}, People: people, TurnDays: 7, FirstDay: at("2026-01-05T00:00:00Z")}}}
	}
	onCall := func(id uuid.UUID, want uuid.UUID, until string) oncall.Schedule {
		t.Helper()
		sc, err := svc.Get(ctx, a, id)
		if err != nil {
			t.Fatal(err)
		}
		var got uuid.UUID
		if sc.Now.Duty != nil {
			got = sc.Now.Duty.UserID
		}
		if got != want || sc.Now.Until == nil || !sc.Now.Until.Equal(at(until)) {
			t.Fatalf("at %s: %s until %v, want %s until %s", clk.Now(), got, sc.Now.Until, want, until)
		}
		return sc
	}
	update := func(id uuid.UUID, in oncall.RotationInput) oncall.Schedule {
		t.Helper()
		sc, err := svc.Update(ctx, a, id, oncall.Changes{Rotation: &in})
		if err != nil {
			t.Fatal(err)
		}
		return sc
	}

	sc, err := svc.Create(ctx, a, "Nights", settings(nil, anna))
	if err != nil {
		t.Fatal(err)
	}
	// The Monday night is running; the days are a gap.
	if sc = onCall(sc.ID, anna, "2026-01-06T07:00:00Z"); len(sc.Current.Gaps) != 14 || !sc.Current.Gaps[0].From.Equal(at("2026-01-06T07:00:00Z")) {
		t.Fatalf("gaps: %v", sc.Current.Gaps)
	}

	// Without a date: when the running shift ends.
	sc = update(sc.ID, settings(nil, bohdan))
	if sc.Planned == nil || !sc.Planned.StartsAt.Equal(at("2026-01-06T07:00:00Z")) || sc.Current.Shifts[0].People[0] != anna {
		t.Fatalf("planned: %+v", sc.Planned)
	}
	onCall(sc.ID, anna, "2026-01-06T07:00:00Z")

	// A new change replaces the planned one. This one starts in the middle of the next night.
	date := at("2026-01-06T22:00:00Z")
	if sc = update(sc.ID, settings(&date, bohdan)); !sc.Planned.StartsAt.Equal(date) {
		t.Fatalf("planned: %+v", sc.Planned)
	}
	clk.Advance(18 * time.Hour) // 20:00Z, the Tuesday night
	onCall(sc.ID, anna, "2026-01-06T22:00:00Z")
	clk.Advance(2 * time.Hour)
	if sc = onCall(sc.ID, bohdan, "2026-01-07T07:00:00Z"); sc.Planned != nil || !sc.Current.StartsAt.Equal(date) {
		t.Fatalf("after the change: %+v", sc)
	}

	// Between shifts a change without a date starts at once.
	clk.Advance(12 * time.Hour)
	if sc = update(sc.ID, settings(nil, anna)); sc.Planned != nil || !sc.Current.StartsAt.Equal(clk.Now()) {
		t.Fatalf("change between shifts: %+v", sc)
	}
	// Twice at the same moment: the second one is in force.
	if sc = update(sc.ID, settings(nil, bohdan)); sc.Planned != nil || sc.Current.Shifts[0].People[0] != bohdan {
		t.Fatalf("second change at the same moment: %+v", sc)
	}

	// An override that has ended is not shown any more, so it does not block a new one.
	from := clk.Now()
	if _, err := svc.AddOverride(ctx, a, sc.ID, oncall.Override{UserID: anna, StartsAt: from, EndsAt: from.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	clk.Advance(time.Hour)
	if _, err := svc.AddOverride(ctx, a, sc.ID, oncall.Override{UserID: bohdan, StartsAt: from.Add(30 * time.Minute), EndsAt: from.Add(2 * time.Hour)}); err != nil {
		t.Fatalf("override over an ended one: %v", err)
	}

	past := clk.Now().Add(-time.Hour)
	in := settings(&past, anna)
	var verr *validation.Error
	if _, err := svc.Update(ctx, a, sc.ID, oncall.Changes{Rotation: &in}); !errors.As(err, &verr) || verr.Fields[0].Field != "rotation.startsAt" {
		t.Fatalf("a change in the past: %v", err)
	}
	// Schedules that disappear while the list is read are left out; the list does not fail.
	done := make(chan error, 1)
	go func() {
		for range 200 {
			tmp, err := svc.Create(ctx, a, "Short lived", settings(nil, anna))
			if err == nil {
				err = svc.Delete(ctx, a, tmp.ID)
			}
			if err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for running := true; running; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			running = false
		default:
			if _, err := svc.List(ctx, a); err != nil {
				t.Fatalf("list during a delete: %v", err)
			}
		}
	}

	var rows int
	if err := env.AdminConn(t).QueryRow(ctx, `SELECT count(*) FROM on_call_rotations`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("rotations kept: %d (%v), want 1", rows, err)
	}
}

// TestIntegrationMainScheduleConcurrently: a new main schedule and other changes of the same schedules
// wait for each other and do not deadlock.
func TestIntegrationMainScheduleConcurrently(t *testing.T) {
	env := pgtest.New(t, pgtest.DBName("oncallmain"))
	ctx := context.Background()
	tenant, anna := uuid.New(), uuid.New()
	pgtest.MustExec(t, env.AdminConn(t),
		`INSERT INTO tenants (id, slug, name) VALUES ('`+tenant.String()+`', 'a', 'A')`,
		`INSERT INTO users (id, email) VALUES ('`+anna.String()+`', 'anna@example.com')`,
		`INSERT INTO memberships (tenant_id, user_id, role) VALUES ('`+tenant.String()+`', '`+anna.String()+`', 'owner')`)
	svc := oncall.NewService(env.Pool(t, env.APIURL, 4), clock.NewFake(time.Date(2026, 1, 6, 2, 0, 0, 0, time.UTC)))
	a := oncall.Actor{TenantID: tenant, Access: authz.Actor{UserID: anna, Role: authz.Owner}}
	var ids []uuid.UUID
	for _, name := range []string{"X", "Y"} {
		sc, err := svc.Create(ctx, a, name, oncall.RotationInput{TimeZone: "UTC", Shifts: []oncall.Shift{
			{Name: "Day", Start: 0, End: 0, Days: []int{1, 2, 3, 4, 5, 6, 7}, People: []uuid.UUID{anna}, TurnDays: 7, FirstDay: time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC)}}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, sc.ID)
	}
	for i := range 20 {
		main := i%2 == 0
		changes := []struct {
			id uuid.UUID
			c  oncall.Changes
		}{
			{ids[0], oncall.Changes{Main: &main}},
			{ids[0], oncall.Changes{AutoPage: &oncall.AutoPage{DelayMinutes: i + 10}}},
			{ids[1], oncall.Changes{Main: &main}},
		}
		errs := make(chan error, len(changes))
		for _, ch := range changes {
			go func() { _, err := svc.Update(ctx, a, ch.id, ch.c); errs <- err }()
		}
		for range changes {
			if err := <-errs; err != nil {
				t.Fatalf("round %d: %v", i, err)
			}
		}
	}
}
