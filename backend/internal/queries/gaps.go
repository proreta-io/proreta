package queries

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
)

// MaxGaps is how many gaps Gaps returns, the newest ones.
const MaxGaps = 100

// gapSettle is how long a slot may take to get its result, and how long an executor may take to
// learn a new schedule (it asks about once a minute). Newer slots are not judged yet, and a gap
// that lies wholly in the start of a schedule is not reported.
const gapSettle = 3 * time.Minute

// Gap is a run of slots without a result. From and To are its first and last skipped slot.
type Gap struct {
	From, To time.Time
	Skipped  int
	// Reason is what the Specula reported most in the hours of the gap, or "unknown".
	Reason string
}

// gapEpoch is a monitor_schedule_epochs row: the slots are anchor + n * interval in [from, until).
type gapEpoch struct {
	anchor, interval int64
	from             time.Time
	until            *time.Time
}

type lossRow struct {
	hour   time.Time
	reason string
	count  int64
}

// ValidGapsRange reports whether r is a supported range of Gaps: at most 7 days, because every raw
// result of the range is read.
func ValidGapsRange(r string) bool { return r == Range24h || r == Range7d }

// Gaps returns the checks a Specula skipped for a monitor in rng (Range24h or Range7d), newest
// first, at most MaxGaps. A monitor that never ran at a Specula has none.
func (s *Service) Gaps(ctx context.Context, tenantID uuid.UUID, sc authz.Scope, id uuid.UUID, rng string) ([]Gap, error) {
	if !ValidGapsRange(rng) {
		return nil, fmt.Errorf("queries: unknown gaps range %q", rng)
	}
	now := s.clock.Now().UTC()
	from, to := now.Add(-rangeSpec[rng].span), now.Add(-gapSettle)
	out := []Gap{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if err := exists(ctx, tx, tenantID, sc, id); err != nil {
			return err
		}
		epochs, err := gapEpochs(ctx, tx, id, from, to)
		if err != nil || len(epochs) == 0 {
			return err
		}
		for loc, list := range epochs {
			checked, err := checkTimes(ctx, tx, id, loc, from.Add(-time.Duration(list[0].interval)*time.Second), now)
			if err != nil {
				return err
			}
			gaps := findGaps(list, checked, from, to)
			if len(gaps) == 0 {
				continue
			}
			losses, err := slotLosses(ctx, tx, loc, gaps[0].From, to)
			if err != nil {
				return err
			}
			for i := range gaps {
				gaps[i].Reason = gapReason(losses, gaps[i])
			}
			out = append(out, gaps...)
		}
		return nil
	})
	if err != nil {
		return nil, wrap("gaps", err)
	}
	slices.SortFunc(out, func(a, b Gap) int { return cmp.Or(b.From.Compare(a.From), b.To.Compare(a.To)) })
	return out[:min(len(out), MaxGaps)], nil
}

// gapEpochs returns the schedule periods that overlap the range by location, oldest first. Only a
// Specula location has them. Revoking a Specula leaves them open but ends its checks.
func gapEpochs(ctx context.Context, tx pgx.Tx, id uuid.UUID, from, to time.Time) (map[uuid.UUID][]gapEpoch, error) {
	rows, err := tx.Query(ctx, `
		SELECT e.location_id, e.anchor, e.interval_seconds, e.active_from, LEAST(e.active_until, a.revoked_at)
		FROM monitor_schedule_epochs AS e
		JOIN specula_agents AS a ON a.tenant_id = e.tenant_id AND a.location_id = e.location_id
		WHERE e.monitor_id = $1 AND e.active_from <= $3 AND COALESCE(LEAST(e.active_until, a.revoked_at), 'infinity') > $2
		ORDER BY e.location_id, e.epoch`, id, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID][]gapEpoch{}
	for rows.Next() {
		var loc uuid.UUID
		var e gapEpoch
		if err := rows.Scan(&loc, &e.anchor, &e.interval, &e.from, &e.until); err != nil {
			return nil, err
		}
		out[loc] = append(out[loc], e)
	}
	return out, rows.Err()
}

// checkTimesSQL is served by the primary key (monitor_id, checked_at, location_id).
const checkTimesSQL = `
	SELECT checked_at FROM check_results
	WHERE monitor_id = $1 AND checked_at >= $2 AND checked_at <= $3 AND location_id = $4
	ORDER BY checked_at`

func checkTimes(ctx context.Context, tx pgx.Tx, id, location uuid.UUID, from, to time.Time) ([]time.Time, error) {
	rows, err := tx.Query(ctx, checkTimesSQL, id, from, to, location)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[time.Time])
}

func slotLosses(ctx context.Context, tx pgx.Tx, location uuid.UUID, from, to time.Time) ([]lossRow, error) {
	rows, err := tx.Query(ctx, `
		SELECT l.hour, l.reason, l.count
		FROM specula_slot_losses AS l
		JOIN specula_agents AS a ON a.tenant_id = l.tenant_id AND a.id = l.specula_id
		WHERE a.location_id = $1 AND l.hour >= date_trunc('hour', $2::timestamptz, 'UTC') AND l.hour <= $3
		ORDER BY l.hour, l.reason`, location, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (lossRow, error) {
		var l lossRow
		return l, r.Scan(&l.hour, &l.reason, &l.count)
	})
}

// findGaps returns the runs of slots of epochs (one location, oldest first) in [from, to] that have
// no result in checked (ascending). An edit replaces the epoch at the same instant and does not
// split a run; a pause does.
func findGaps(epochs []gapEpoch, checked []time.Time, from, to time.Time) []Gap {
	var out []Gap
	var run Gap
	settled := false // some slot of the run is past the start of its schedule
	flush := func() {
		if run.Skipped > 0 && settled {
			out = append(out, run)
		}
		run, settled = Gap{}, false
	}
	for i, e := range epochs {
		if i > 0 && (epochs[i-1].until == nil || !epochs[i-1].until.Equal(e.from)) {
			flush()
		}
		end := len(checked)
		if e.until != nil {
			end = firstAt(checked, *e.until)
		}
		own := checked[min(firstAt(checked, e.from), end):end]
		for slot := e.firstSlot(from); ; slot += e.interval {
			at := time.Unix(slot, 0).UTC()
			if at.After(to) || (e.until != nil && !at.Before(*e.until)) {
				break
			}
			if e.covered(own, at) {
				flush()
				continue
			}
			if run.Skipped == 0 {
				run.From = at
			}
			run.To = at
			run.Skipped++
			settled = settled || !at.Before(e.from.Add(gapSettle))
		}
	}
	flush()
	return out
}

// firstAt is the index of the first time at or after t.
func firstAt(times []time.Time, t time.Time) int {
	return sort.Search(len(times), func(i int) bool { return !times[i].Before(t) })
}

// firstSlot is the first slot of the epoch at or after from.
func (e gapEpoch) firstSlot(from time.Time) int64 {
	if e.from.After(from) {
		from = e.from
	}
	start := from.Unix()
	if from.Nanosecond() > 0 {
		start++
	}
	if start <= e.anchor {
		return e.anchor
	}
	return e.anchor + (start-e.anchor+e.interval-1)/e.interval*e.interval
}

// covered reports whether the slot has a result. An executor without a schedule (an older version)
// stores the time of the check, not the slot: such a result covers the slots less than one
// interval away, so its gaps come out one slot short and a single skipped check is not seen.
func (e gapEpoch) covered(checked []time.Time, slot time.Time) bool {
	i := firstAt(checked, slot)
	if i < len(checked) && checked[i].Equal(slot) {
		return true
	}
	near := func(i int) bool {
		if i < 0 || i >= len(checked) {
			return false
		}
		t := checked[i]
		onSlot := t.Nanosecond() == 0 && (t.Unix()-e.anchor)%e.interval == 0
		return !onSlot && t.Sub(slot).Abs() < time.Duration(e.interval)*time.Second
	}
	return near(i) || near(i-1)
}

// gapReason is the reason with the highest count in the hours the gap touches. losses are ordered
// by hour. They describe the Specula, not the monitor, under the hour Proreta received them.
func gapReason(losses []lossRow, g Gap) string {
	sums := map[string]int64{}
	best := unknownReason
	for _, l := range losses {
		if l.hour.After(g.To) || !l.hour.Add(time.Hour).After(g.From) {
			continue
		}
		sums[l.reason] += l.count
	}
	for r, n := range sums {
		if n > sums[best] || (n == sums[best] && r < best) {
			best = r
		}
	}
	return best
}
