// Package oncall owns the on-call schedules of an organization: on_call_schedules,
// on_call_rotations, on_call_overrides and on_call_projects. rotation.go calculates who is on call
// at a moment from loaded data; no job switches shifts.
package oncall

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/audit"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/plans"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
	"github.com/proreta-io/proreta/backend/internal/projects"
)

// Audit actions written by this module.
const (
	ActionScheduleCreated = "on_call.schedule_created"
	ActionScheduleUpdated = "on_call.schedule_updated"
	ActionScheduleDeleted = "on_call.schedule_deleted"
	ActionOverrideCreated = "on_call.override_created"
	ActionOverrideDeleted = "on_call.override_deleted"
	ActionProjectChanged  = "project.on_call_schedule_changed"
)

const (
	maxSchedules = 50
	maxOverrides = 100 // running and planned, per schedule
	maxTurnDays  = 365
	// gapWindow covers a whole week also when a shift starts a few days after the rotation.
	gapWindow = 14 * day
	nameIndex = "on_call_schedules_name_idx"
)

var (
	// ErrNotFound means no schedule or override with that id exists in the organization.
	ErrNotFound = errors.New("oncall: not found")
	// ErrInUse means a live project still selects the schedule, or it is the main one.
	ErrInUse = errors.New("oncall: schedule in use")
)

// Actor is who reads or changes schedules. The caller checks the organization permissions; this
// package checks the ones that depend on a project.
type Actor struct {
	TenantID uuid.UUID
	IP       netip.Addr
	Access   authz.Actor
}

// Person is somebody named by a schedule.
type Person struct {
	ID   uuid.UUID
	Name string
	// Available is false when the person left the organization or the account is not active.
	Available bool
}

// Now is who is on call at the moment of the request. Duty is nil when nobody is; Until is nil
// when no change comes within the horizon.
type Now struct {
	Duty   *Duty
	Person Person
	Until  *time.Time
}

// Settings is a rotation with the times it leaves without a shift.
type Settings struct {
	Rotation
	Gaps []Interval
}

// Schedule is a schedule with everything the settings page shows.
type Schedule struct {
	ID   uuid.UUID
	Name string
	// Main: the automatic pages of all projects go to this schedule.
	Main bool
	AutoPage
	Current Settings
	// Planned is the change that has not started yet.
	Planned *Settings
	// Overrides are the running and the planned ones, in order.
	Overrides []Override
	// ProjectIDs are the live projects that select the schedule.
	ProjectIDs []uuid.UUID
	// People holds everybody the shifts and overrides name.
	People map[uuid.UUID]Person
	Now    Now

	rotations []Rotation
}

// AutoPage says whether a monitor that goes down pages the person on call, and after how many minutes.
type AutoPage struct {
	Enabled      bool
	DelayMinutes int
}

// Changes are the fields to change; nil leaves a field alone.
type Changes struct {
	Name     *string
	Main     *bool
	AutoPage *AutoPage
	Rotation *RotationInput
}

// RotationInput is a new version of the settings. StartsAt nil means when the running shift ends.
type RotationInput struct {
	TimeZone string
	Shifts   []Shift
	StartsAt *time.Time
}

// Service manages the schedules.
type Service struct {
	pool  *db.Pool
	clock clock.Clock
}

// NewService returns a Service using the api's pool; a nil clock is the system clock.
func NewService(pool *db.Pool, c clock.Clock) *Service {
	if c == nil {
		c = clock.System{}
	}
	return &Service{pool: pool, clock: c}
}

// now is the current time in the precision of the database.
func (s *Service) now() time.Time { return s.clock.Now().Truncate(time.Microsecond) }

// List returns the schedules of the organization by name.
func (s *Service) List(ctx context.Context, a Actor) ([]Schedule, error) {
	var out []Schedule
	err := db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) (err error) {
		out, err = load(ctx, tx, a.TenantID, nil, s.now())
		return err
	})
	return out, err
}

// Get returns one schedule.
func (s *Service) Get(ctx context.Context, a Actor, id uuid.UUID) (Schedule, error) {
	var out Schedule
	err := db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) (err error) {
		out, err = get(ctx, tx, a.TenantID, id, s.now())
		return err
	})
	return out, err
}

// Create adds a schedule; its first rotation is in force at once.
func (s *Service) Create(ctx context.Context, a Actor, name string, in RotationInput) (Schedule, error) {
	now := s.now()
	var verr validation.Error
	name = checkName(&verr, name)
	loc := checkRotation(&verr, in, now)
	if err := verr.Err(); err != nil {
		return Schedule{}, err
	}
	id := uuidv7.New()
	var out Schedule
	err := db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		// The tenant lock serialises creates, so the count stays true.
		if err := plans.Lock(ctx, tx, a.TenantID); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM on_call_schedules WHERE tenant_id = $1`, a.TenantID).Scan(&n); err != nil {
			return fmt.Errorf("oncall: count: %w", err)
		}
		if n >= maxSchedules {
			return fieldError("name", fmt.Sprintf("an organization can have at most %d schedules", maxSchedules))
		}
		if err := checkPeople(ctx, tx, a.TenantID, in.Shifts); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO on_call_schedules (tenant_id, id, name) VALUES ($1, $2, $3)`, a.TenantID, id, name); err != nil {
			return mapNameErr(err)
		}
		if err := insertRotation(ctx, tx, a.TenantID, id, Rotation{StartsAt: now, Location: loc, Shifts: in.Shifts}); err != nil {
			return err
		}
		if err := record(ctx, tx, a, ActionScheduleCreated, "on_call_schedule", id, nil); err != nil {
			return err
		}
		var err error
		out, err = get(ctx, tx, a.TenantID, id, now)
		return err
	})
	return out, err
}

// Update changes a schedule. The rotation in force is never edited: a change of it is a new rotation,
// which replaces a change that has not started yet. A new main schedule takes the place of the old one.
func (s *Service) Update(ctx context.Context, a Actor, id uuid.UUID, c Changes) (Schedule, error) {
	now := s.now()
	name, in := c.Name, c.Rotation
	var verr validation.Error
	if name != nil {
		*name = checkName(&verr, *name)
	}
	var loc *time.Location
	if in != nil {
		loc = checkRotation(&verr, *in, now)
	}
	if err := verr.Err(); err != nil {
		return Schedule{}, err
	}
	var out Schedule
	err := db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		if c.Main != nil {
			// Serialises two schedules that become the main one. Not by the tenant row: the other writes
			// lock a schedule first and then the tenant (for the audit entry), so that would deadlock.
			if _, err := tx.Exec(ctx, `SELECT 1 FROM on_call_schedules WHERE tenant_id = $1 ORDER BY id FOR UPDATE`, a.TenantID); err != nil {
				return fmt.Errorf("oncall: lock schedules: %w", err)
			}
		}
		if err := lock(ctx, tx, a.TenantID, id); err != nil {
			return err
		}
		cur, err := get(ctx, tx, a.TenantID, id, now)
		if err != nil {
			return err
		}
		var changed []string
		meta := map[string]any{}
		if name != nil && *name != cur.Name {
			changed = append(changed, "name")
			if _, err := tx.Exec(ctx, `UPDATE on_call_schedules SET name = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, *name); err != nil {
				return mapNameErr(err)
			}
		}
		if c.Main != nil && *c.Main != cur.Main {
			changed = append(changed, "main")
			if *c.Main {
				var old uuid.UUID
				err := tx.QueryRow(ctx, `UPDATE on_call_schedules SET main = false WHERE tenant_id = $1 AND main RETURNING id`, a.TenantID).Scan(&old)
				if err == nil {
					meta["previousMainScheduleId"] = old
				} else if !errors.Is(err, pgx.ErrNoRows) {
					return fmt.Errorf("oncall: replace main: %w", err)
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE on_call_schedules SET main = $3 WHERE tenant_id = $1 AND id = $2`, a.TenantID, id, *c.Main); err != nil {
				return fmt.Errorf("oncall: set main: %w", err)
			}
		}
		if c.AutoPage != nil && *c.AutoPage != cur.AutoPage {
			changed = append(changed, "automaticPage")
			meta["automaticPage"] = map[string]any{"enabled": c.AutoPage.Enabled, "delayMinutes": c.AutoPage.DelayMinutes}
			if _, err := tx.Exec(ctx, `UPDATE on_call_schedules SET auto_page = $3, auto_page_delay_minutes = $4 WHERE tenant_id = $1 AND id = $2`,
				a.TenantID, id, c.AutoPage.Enabled, c.AutoPage.DelayMinutes); err != nil {
				return fmt.Errorf("oncall: set automatic page: %w", err)
			}
		}
		if in != nil {
			if err := checkPeople(ctx, tx, a.TenantID, in.Shifts); err != nil {
				return err
			}
			next := Rotation{StartsAt: startOf(cur.Current.Rotation, in.StartsAt, now), Location: loc, Shifts: in.Shifts}
			// Only the settings in force stay: older ones are history, later ones are replaced (with
			// clocks that differ between replicas, "in force" may start a moment after now).
			if _, err := tx.Exec(ctx, `DELETE FROM on_call_rotations WHERE tenant_id = $1 AND schedule_id = $2 AND (starts_at <> $3 OR starts_at >= $4)`,
				a.TenantID, id, cur.Current.StartsAt, next.StartsAt); err != nil {
				return fmt.Errorf("oncall: replace rotation: %w", err)
			}
			if err := insertRotation(ctx, tx, a.TenantID, id, next); err != nil {
				return err
			}
			changed = append(changed, "rotation")
			meta["startsAt"] = next.StartsAt
		}
		if len(changed) > 0 {
			meta["fields"] = changed
			if err := record(ctx, tx, a, ActionScheduleUpdated, "on_call_schedule", id, meta); err != nil {
				return err
			}
		}
		out, err = get(ctx, tx, a.TenantID, id, now)
		return err
	})
	return out, err
}

// startOf is when a change starts: at the chosen time, or when the running shift ends (at once when
// none runs), so that a change nobody dated leaves the person of the running shift alone.
func startOf(current Rotation, chosen *time.Time, now time.Time) time.Time {
	if chosen != nil {
		if chosen.Before(now) {
			return now
		}
		return chosen.Truncate(time.Microsecond).UTC()
	}
	if duty, ends := current.at(now); duty != nil {
		return ends
	}
	return now
}

// Delete removes a schedule with its overrides, unless a live project selects it or it is the main one:
// the pages would go to somebody else, or to nobody, in silence.
func (s *Service) Delete(ctx context.Context, a Actor, id uuid.UUID) error {
	return db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		// The lock waits for a project that is selecting the schedule.
		if err := lock(ctx, tx, a.TenantID, id); err != nil {
			return err
		}
		cur, err := get(ctx, tx, a.TenantID, id, s.now())
		if err != nil {
			return err
		}
		if len(cur.ProjectIDs) > 0 || cur.Main {
			return ErrInUse
		}
		if _, err := tx.Exec(ctx, `DELETE FROM on_call_schedules WHERE tenant_id = $1 AND id = $2`, a.TenantID, id); err != nil {
			return fmt.Errorf("oncall: delete: %w", err)
		}
		return record(ctx, tx, a, ActionScheduleDeleted, "on_call_schedule", id, nil)
	})
}

// AddOverride puts a person on call for a time. Overrides of one schedule never overlap.
func (s *Service) AddOverride(ctx context.Context, a Actor, id uuid.UUID, o Override) (Schedule, error) {
	now := s.now()
	o.ID = uuidv7.New()
	o.StartsAt, o.EndsAt = o.StartsAt.Truncate(time.Microsecond), o.EndsAt.Truncate(time.Microsecond)
	var verr validation.Error
	switch {
	case !o.EndsAt.After(o.StartsAt):
		verr.Add("endsAt", "must be after the start")
	case !o.EndsAt.After(now):
		verr.Add("endsAt", "must be in the future")
	case o.EndsAt.After(now.Add(horizon)):
		verr.Add("endsAt", "must be within a year")
	}
	if err := verr.Err(); err != nil {
		return Schedule{}, err
	}
	var out Schedule
	err := db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		// The lock serialises overrides of the schedule, so the overlap check stays true.
		if err := lock(ctx, tx, a.TenantID, id); err != nil {
			return err
		}
		found, err := people(ctx, tx, a.TenantID, []uuid.UUID{o.UserID})
		if err != nil {
			return err
		}
		if !found[o.UserID].Available {
			return fieldError("userId", "is not an active member of the organization")
		}
		var overlaps bool
		var n int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(bool_or(starts_at < $4 AND ends_at > $3), false), count(*)
			FROM on_call_overrides WHERE tenant_id = $1 AND schedule_id = $2 AND ends_at > $5`, a.TenantID, id, o.StartsAt, o.EndsAt, now).Scan(&overlaps, &n); err != nil {
			return fmt.Errorf("oncall: check overrides: %w", err)
		}
		if overlaps {
			return fieldError("startsAt", "overlaps another override of this schedule")
		}
		if n >= maxOverrides {
			return fieldError("startsAt", fmt.Sprintf("a schedule can have at most %d overrides that have not ended", maxOverrides))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO on_call_overrides (tenant_id, id, schedule_id, user_id, starts_at, ends_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			a.TenantID, o.ID, id, o.UserID, o.StartsAt, o.EndsAt); err != nil {
			return fmt.Errorf("oncall: insert override: %w", err)
		}
		if err := record(ctx, tx, a, ActionOverrideCreated, "on_call_override", o.ID, overrideMeta(id, o)); err != nil {
			return err
		}
		out, err = get(ctx, tx, a.TenantID, id, now)
		return err
	})
	return out, err
}

// DeleteOverride removes an override; the rotation answers again at once.
func (s *Service) DeleteOverride(ctx context.Context, a Actor, id, overrideID uuid.UUID) error {
	return db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		o := Override{ID: overrideID}
		err := tx.QueryRow(ctx, `DELETE FROM on_call_overrides WHERE tenant_id = $1 AND schedule_id = $2 AND id = $3 RETURNING user_id, starts_at, ends_at`,
			a.TenantID, id, overrideID).Scan(&o.UserID, &o.StartsAt, &o.EndsAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("oncall: delete override: %w", err)
		}
		return record(ctx, tx, a, ActionOverrideDeleted, "on_call_override", overrideID, overrideMeta(id, o))
	})
}

// ForProject returns the schedule a project selects, nil when it selects none.
func (s *Service) ForProject(ctx context.Context, a Actor, projectID uuid.UUID) (*Schedule, error) {
	if !a.Access.Sees(projectID) {
		return nil, projects.ErrNotFound
	}
	if !a.Access.CanIn(projectID, "oncall.read") {
		return nil, authz.ErrProjectForbidden
	}
	var out *Schedule
	err := db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		if _, err := projects.ForUse(ctx, tx, a.TenantID, &projectID); err != nil {
			return err
		}
		var err error
		out, err = selected(ctx, tx, a.TenantID, projectID, s.now())
		return err
	})
	return out, err
}

// SelectForProject sets the schedule of a project, or none. The actor manages the project and,
// because the choice is between the schedules of the organization, may read those.
func (s *Service) SelectForProject(ctx context.Context, a Actor, projectID uuid.UUID, scheduleID *uuid.UUID) (*Schedule, error) {
	if !a.Access.Sees(projectID) {
		return nil, projects.ErrNotFound
	}
	if !a.Access.CanIn(projectID, "project.update") || !a.Access.Holds("organization.oncall.read") {
		return nil, authz.ErrProjectForbidden
	}
	var out *Schedule
	err := db.WithTenantTx(ctx, s.pool, a.TenantID, func(tx pgx.Tx) error {
		if _, err := projects.ForUse(ctx, tx, a.TenantID, &projectID); err != nil {
			return err
		}
		var changed int64
		if scheduleID == nil {
			tag, err := tx.Exec(ctx, `DELETE FROM on_call_projects WHERE tenant_id = $1 AND project_id = $2`, a.TenantID, projectID)
			if err != nil {
				return fmt.Errorf("oncall: clear project: %w", err)
			}
			changed = tag.RowsAffected()
		} else {
			var ok bool
			err := tx.QueryRow(ctx, `SELECT true FROM on_call_schedules WHERE tenant_id = $1 AND id = $2 FOR KEY SHARE`, a.TenantID, *scheduleID).Scan(&ok)
			if errors.Is(err, pgx.ErrNoRows) {
				return fieldError("scheduleId", "does not exist")
			}
			if err != nil {
				return fmt.Errorf("oncall: lock schedule: %w", err)
			}
			tag, err := tx.Exec(ctx, `INSERT INTO on_call_projects AS p (tenant_id, project_id, schedule_id) VALUES ($1, $2, $3)
				ON CONFLICT (tenant_id, project_id) DO UPDATE SET schedule_id = EXCLUDED.schedule_id WHERE p.schedule_id <> EXCLUDED.schedule_id`,
				a.TenantID, projectID, *scheduleID)
			if err != nil {
				return fmt.Errorf("oncall: select for project: %w", err)
			}
			changed = tag.RowsAffected()
		}
		if changed > 0 {
			if err := record(ctx, tx, a, ActionProjectChanged, "project", projectID, map[string]any{"scheduleId": scheduleID}); err != nil {
				return err
			}
		}
		var err error
		out, err = selected(ctx, tx, a.TenantID, projectID, s.now())
		return err
	})
	return out, err
}

func selected(ctx context.Context, tx pgx.Tx, tenantID, projectID uuid.UUID, now time.Time) (*Schedule, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT schedule_id FROM on_call_projects WHERE tenant_id = $1 AND project_id = $2`, tenantID, projectID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("oncall: project schedule: %w", err)
	}
	out, err := get(ctx, tx, tenantID, id, now)
	return &out, err
}

func lock(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT true FROM on_call_schedules WHERE tenant_id = $1 AND id = $2 FOR UPDATE`, tenantID, id).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("oncall: lock: %w", err)
	}
	return nil
}

func get(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, now time.Time) (Schedule, error) {
	list, err := load(ctx, tx, tenantID, &id, now)
	if err != nil {
		return Schedule{}, err
	}
	if len(list) == 0 {
		return Schedule{}, ErrNotFound
	}
	return list[0], nil
}

// load reads the schedules of the organization, or one, and calculates who is on call now.
func load(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, id *uuid.UUID, now time.Time) ([]Schedule, error) {
	rows, err := tx.Query(ctx, `SELECT id, name, main, auto_page, auto_page_delay_minutes FROM on_call_schedules WHERE tenant_id = $1 AND ($2::uuid IS NULL OR id = $2) ORDER BY lower(name)`, tenantID, id)
	if err != nil {
		return nil, fmt.Errorf("oncall: list: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (s Schedule, err error) {
		return s, r.Scan(&s.ID, &s.Name, &s.Main, &s.Enabled, &s.DelayMinutes)
	})
	if err != nil {
		return nil, fmt.Errorf("oncall: list: %w", err)
	}
	byID := map[uuid.UUID]*Schedule{}
	for i := range out {
		byID[out[i].ID] = &out[i]
	}

	if err := loadTurns(ctx, tx, tenantID, id, byID, now); err != nil {
		return nil, err
	}

	var sid, projectID uuid.UUID
	rows, err = tx.Query(ctx, `SELECT c.schedule_id, c.project_id FROM on_call_projects AS c
		JOIN projects AS p ON p.tenant_id = c.tenant_id AND p.id = c.project_id AND p.deleted_at IS NULL
		WHERE c.tenant_id = $1 AND ($2::uuid IS NULL OR c.schedule_id = $2) ORDER BY lower(p.name), p.id`, tenantID, id)
	if err != nil {
		return nil, fmt.Errorf("oncall: projects: %w", err)
	}
	if _, err = pgx.ForEachRow(rows, []any{&sid, &projectID}, func() error {
		if s := byID[sid]; s != nil {
			s.ProjectIDs = append(s.ProjectIDs, projectID)
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("oncall: projects: %w", err)
	}

	// A schedule deleted after the first query has no rotation any more: it is left out too.
	out = slices.DeleteFunc(out, func(s Schedule) bool { return len(s.rotations) == 0 })
	for i := range out {
		s := &out[i]
		s.settle(now)
		var ids []uuid.UUID
		for _, r := range s.rotations {
			for _, shift := range r.Shifts {
				ids = append(ids, shift.People...)
			}
		}
		for _, o := range s.Overrides {
			ids = append(ids, o.UserID)
		}
		if s.People, err = people(ctx, tx, tenantID, ids); err != nil {
			return nil, err
		}
		if s.Now.Duty != nil {
			s.Now.Person = s.People[s.Now.Duty.UserID]
		}
	}
	return out, nil
}

// OnDuty returns who is on call in a schedule at now, nil for nobody. tx is a tenant transaction (jobs,
// which may read only the turns).
func OnDuty(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, now time.Time) (*uuid.UUID, error) {
	s := Schedule{ID: id}
	if err := loadTurns(ctx, tx, tenantID, &id, map[uuid.UUID]*Schedule{id: &s}, now); err != nil {
		return nil, err
	}
	duty, _ := OnCall(s.rotations, s.Overrides, now)
	if duty == nil {
		return nil, nil
	}
	return &duty.UserID, nil
}

// loadTurns adds the rotations and the overrides that end after now to the schedules in byID.
func loadTurns(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, id *uuid.UUID, byID map[uuid.UUID]*Schedule, now time.Time) error {
	// A schedule created after the first query is not in byID: it is left out.
	var sid uuid.UUID
	var r Rotation
	var zone string
	rows, err := tx.Query(ctx, `SELECT schedule_id, starts_at, time_zone, shifts FROM on_call_rotations
		WHERE tenant_id = $1 AND ($2::uuid IS NULL OR schedule_id = $2) ORDER BY starts_at`, tenantID, id)
	if err != nil {
		return fmt.Errorf("oncall: rotations: %w", err)
	}
	if _, err = pgx.ForEachRow(rows, []any{&sid, &r.StartsAt, &zone, &r.Shifts}, func() (err error) {
		if r.Location, err = time.LoadLocation(zone); err != nil {
			return err
		}
		if s := byID[sid]; s != nil {
			s.rotations = append(s.rotations, r)
		}
		r = Rotation{}
		return nil
	}); err != nil {
		return fmt.Errorf("oncall: rotations: %w", err)
	}

	var o Override
	rows, err = tx.Query(ctx, `SELECT schedule_id, id, user_id, starts_at, ends_at FROM on_call_overrides
		WHERE tenant_id = $1 AND ($2::uuid IS NULL OR schedule_id = $2) AND ends_at > $3 ORDER BY starts_at`, tenantID, id, now)
	if err != nil {
		return fmt.Errorf("oncall: overrides: %w", err)
	}
	if _, err = pgx.ForEachRow(rows, []any{&sid, &o.ID, &o.UserID, &o.StartsAt, &o.EndsAt}, func() error {
		if s := byID[sid]; s != nil {
			s.Overrides = append(s.Overrides, o)
		}
		return nil
	}); err != nil {
		return fmt.Errorf("oncall: overrides: %w", err)
	}
	return nil
}

// settle fills what follows from the loaded rows at now. There are at most two rotations that
// matter: the one in force and the planned one.
func (s *Schedule) settle(now time.Time) {
	cur := 0
	for i, r := range s.rotations {
		if !r.StartsAt.After(now) {
			cur = i
		}
	}
	s.rotations = s.rotations[cur:]
	s.Now.Duty, s.Now.Until = OnCall(s.rotations, s.Overrides, now)
	end := now.Add(gapWindow)
	if len(s.rotations) > 1 {
		next := s.rotations[1]
		s.Planned = &Settings{Rotation: next, Gaps: next.gaps(Interval{next.StartsAt, next.StartsAt.Add(gapWindow)})}
		if next.StartsAt.Before(end) {
			end = next.StartsAt
		}
	}
	s.Current = Settings{Rotation: s.rotations[0], Gaps: s.rotations[0].gaps(Interval{now, end})}
}

// people reads the names of users and whether each is an active member of the organization now.
// memberships and users are owned by auth; this only reads them.
func people(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Person, error) {
	rows, err := tx.Query(ctx, `SELECT u.id, u.display_name, m.user_id IS NOT NULL AND u.status = 'active'
		FROM users AS u LEFT JOIN memberships AS m ON m.tenant_id = $1 AND m.user_id = u.id WHERE u.id = ANY($2)`, tenantID, ids)
	if err != nil {
		return nil, fmt.Errorf("oncall: people: %w", err)
	}
	out := map[uuid.UUID]Person{}
	var p Person
	if _, err := pgx.ForEachRow(rows, []any{&p.ID, &p.Name, &p.Available}, func() error {
		out[p.ID] = p
		return nil
	}); err != nil {
		return nil, fmt.Errorf("oncall: people: %w", err)
	}
	return out, nil
}

func insertRotation(ctx context.Context, tx pgx.Tx, tenantID, id uuid.UUID, r Rotation) error {
	if _, err := tx.Exec(ctx, `INSERT INTO on_call_rotations (tenant_id, schedule_id, starts_at, time_zone, shifts) VALUES ($1, $2, $3, $4, $5)`,
		tenantID, id, r.StartsAt, r.Location.String(), r.Shifts); err != nil {
		return fmt.Errorf("oncall: insert rotation: %w", err)
	}
	return nil
}

func checkName(verr *validation.Error, raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" {
		verr.Add("name", "is required")
	} else if hasControl(name) {
		verr.Add("name", "must not contain control or invisible formatting characters")
	}
	return name
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) })
}

// checkRotation checks what the contract cannot express (ranges and list sizes are in the
// contract) and trims the names of the shifts. It returns the time zone.
func checkRotation(verr *validation.Error, in RotationInput, now time.Time) *time.Location {
	loc, err := time.LoadLocation(in.TimeZone)
	// posix/ and right/ are directories of some zone file sets, not IANA names; "" and Local are the host's.
	if err != nil || in.TimeZone == "" || in.TimeZone == "Local" || strings.HasPrefix(in.TimeZone, "posix/") || strings.HasPrefix(in.TimeZone, "right/") {
		verr.Add("rotation.timeZone", "is not a known IANA time zone")
	}
	if in.StartsAt != nil {
		// A minute of tolerance: "now" in a browser is already the past here.
		if in.StartsAt.Before(now.Add(-time.Minute)) {
			verr.Add("rotation.startsAt", "must not be in the past")
		} else if in.StartsAt.After(now.Add(horizon)) {
			verr.Add("rotation.startsAt", "must be within a year")
		}
	}
	oldest := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range in.Shifts {
		s := &in.Shifts[i]
		field := fmt.Sprintf("rotation.shifts.%d.", i)
		if s.Name = strings.TrimSpace(s.Name); s.Name == "" {
			verr.Add(field+"name", "is required")
		} else if hasControl(s.Name) {
			verr.Add(field+"name", "must not contain control or invisible formatting characters")
		}
		if s.FirstDay.Before(oldest) || s.FirstDay.After(now.Add(horizon)) {
			verr.Add(field+"firstDay", "must be between 2000-01-01 and a year from now")
		}
	}
	if a, b, found := overlapping(in.Shifts); found {
		verr.Add("rotation.shifts", fmt.Sprintf("shifts %d and %d overlap", a+1, b+1))
	}
	return loc
}

// checkPeople refuses a person who is not an active member of the organization.
func checkPeople(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, shifts []Shift) error {
	var ids []uuid.UUID
	for _, s := range shifts {
		ids = append(ids, s.People...)
	}
	found, err := people(ctx, tx, tenantID, ids)
	if err != nil {
		return err
	}
	var verr validation.Error
	for i, s := range shifts {
		for j, id := range s.People {
			if !found[id].Available {
				verr.Add(fmt.Sprintf("rotation.shifts.%d.userIds.%d", i, j), "is not an active member of the organization")
			}
		}
	}
	return verr.Err()
}

func fieldError(field, message string) error {
	var verr validation.Error
	verr.Add(field, message)
	return &verr
}

func mapNameErr(err error) error {
	if db.IsUniqueViolation(err, nameIndex) {
		return fieldError("name", "is already used by another schedule")
	}
	return fmt.Errorf("oncall: write schedule: %w", err)
}

func overrideMeta(scheduleID uuid.UUID, o Override) map[string]any {
	return map[string]any{"scheduleId": scheduleID, "userId": o.UserID, "startsAt": o.StartsAt.UTC(), "endsAt": o.EndsAt.UTC()}
}

func record(ctx context.Context, tx pgx.Tx, a Actor, action, entity string, id uuid.UUID, meta map[string]any) error {
	actor := a.Access.UserID
	return audit.Record(ctx, tx, audit.Entry{
		TenantID: a.TenantID, ActorUserID: &actor, Action: action,
		EntityType: entity, EntityID: id.String(), Metadata: meta, IP: a.IP,
	})
}

// SortedPeople lists the people of the schedule by name.
func (s Schedule) SortedPeople() []Person {
	return slices.SortedFunc(maps.Values(s.People), func(a, b Person) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID.String(), b.ID.String())
	})
}
