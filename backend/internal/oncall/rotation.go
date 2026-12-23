package oncall

import (
	"slices"
	"time"
	_ "time/tzdata" // a stored zone name stays readable when the zone files of the base image drop it

	"github.com/google/uuid"
)

const (
	day        = 24 * time.Hour
	dayMinutes = 24 * 60
	// horizon is how far ahead the next change of the on-call person is searched; it is longer
	// than the longest turn.
	horizon = (maxTurnDays + 1) * day
)

// Shift is one shift of a rotation in local wall-clock time. An End not after Start is on the next
// day, so equal times are a shift of a whole day. The shift belongs to the day on which it starts.
type Shift struct {
	Name string `json:"name"`
	// Start and End are minutes after midnight.
	Start int `json:"start"`
	End   int `json:"end"`
	// Days are the days of the week on which the shift starts, 1 (Monday) to 7 (Sunday).
	Days   []int       `json:"days"`
	People []uuid.UUID `json:"people"`
	// TurnDays is how many calendar days one person keeps the shift.
	TurnDays int `json:"turnDays"`
	// FirstDay is midnight UTC of the date on which the first person starts.
	FirstDay time.Time `json:"firstDay"`
}

// Rotation is one version of the settings of a schedule, in force from StartsAt until the next one.
type Rotation struct {
	StartsAt time.Time
	Location *time.Location
	Shifts   []Shift
}

// Override puts one person on call from StartsAt (included) to EndsAt (excluded).
type Override struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	StartsAt time.Time
	EndsAt   time.Time
}

// Duty is who is on call and why: the name of the shift, or the override.
type Duty struct {
	UserID     uuid.UUID
	Shift      string
	OverrideID *uuid.UUID
}

// Interval is a stretch of time; To is excluded.
type Interval struct{ From, To time.Time }

// OnCall returns who is on call at t (nil for nobody) and when that changes: the next moment with
// another person, or with anybody when nobody is on call. The moment is nil when nothing changes
// within the horizon. rotations are in the order of StartsAt.
func OnCall(rotations []Rotation, overrides []Override, t time.Time) (*Duty, *time.Time) {
	duty, next := dutyAt(rotations, overrides, t)
	for limit := t.Add(horizon); !next.IsZero() && !next.After(limit); {
		then, after := dutyAt(rotations, overrides, next)
		if (then == nil) != (duty == nil) || (duty != nil && then.UserID != duty.UserID) {
			return duty, &next
		}
		next = after
	}
	return duty, nil
}

// dutyAt returns the duty at t and the first moment after t at which it may change (zero: never).
func dutyAt(rotations []Rotation, overrides []Override, t time.Time) (*Duty, time.Time) {
	var duty *Duty
	var next time.Time
	for i, r := range rotations {
		if r.StartsAt.After(t) {
			next = earliest(next, r.StartsAt)
			break
		}
		if i+1 == len(rotations) || rotations[i+1].StartsAt.After(t) {
			duty, next = r.at(t)
		}
	}
	for _, o := range overrides {
		switch {
		case o.StartsAt.After(t):
			next = earliest(next, o.StartsAt)
		case o.EndsAt.After(t):
			duty = &Duty{UserID: o.UserID, OverrideID: &o.ID}
			next = earliest(next, o.EndsAt)
		}
	}
	return duty, next
}

// at is dutyAt for the shifts of one rotation, as if it were always in force.
func (r Rotation) at(t time.Time) (*Duty, time.Time) {
	var duty *Duty
	var next time.Time
	y, m, d := t.In(r.Location).Date()
	yesterday := time.Date(y, m, d-1, 0, 0, 0, 0, time.UTC)
	for _, s := range r.Shifts {
		first := yesterday
		if s.FirstDay.After(first) {
			first = s.FirstDay
		}
		// Yesterday's shift may still run; every weekday starts again within the next 7 days.
		for i := range 10 {
			date := first.AddDate(0, 0, i)
			if !slices.Contains(s.Days, isoWeekday(date)) {
				continue
			}
			from, to := s.span(date, r.Location)
			if from.After(t) {
				next = earliest(next, from)
				break
			}
			if to.After(t) {
				turn := int(date.Sub(s.FirstDay)/day) / s.TurnDays
				duty = &Duty{UserID: s.People[turn%len(s.People)], Shift: s.Name}
				next = earliest(next, to)
				break
			}
		}
	}
	return duty, next
}

// gaps lists the times without a shift in a stretch of time.
func (r Rotation) gaps(in Interval) []Interval {
	out := []Interval{}
	for t := in.From; t.Before(in.To); {
		duty, next := r.at(t)
		if next.IsZero() || next.After(in.To) {
			next = in.To
		}
		if duty == nil {
			if n := len(out); n > 0 && out[n-1].To.Equal(t) {
				out[n-1].To = next
			} else {
				out = append(out, Interval{From: t, To: next})
			}
		}
		t = next
	}
	return out
}

// span returns the moments at which the shift that starts on date begins and ends.
func (s Shift) span(date time.Time, loc *time.Location) (from, to time.Time) {
	endDate := date
	if s.End <= s.Start {
		endDate = date.AddDate(0, 0, 1)
	}
	return moment(date, s.Start, loc), moment(endDate, s.End, loc)
}

// moment turns a local wall-clock time into a moment. A time that the clock skips becomes the
// moment of the change and a time that occurs twice is the first one, so later wall-clock times
// never become earlier moments and adjacent shifts stay adjacent on every date.
func moment(date time.Time, minute int, loc *time.Location) time.Time {
	y, m, d := date.Date()
	t := time.Date(y, m, d, 0, minute, 0, 0, loc)
	wall := time.Date(y, m, d, 0, minute, 0, 0, time.UTC).Unix()
	_, offset := t.Zone()
	zoneStart, zoneEnd := t.ZoneBounds()
	switch got := t.Unix() + int64(offset); {
	case got > wall:
		return zoneStart.UTC()
	case got < wall:
		return zoneEnd.UTC()
	}
	if !zoneStart.IsZero() {
		_, before := zoneStart.Add(-time.Second).Zone()
		if first := time.Unix(wall-int64(before), 0); first.Before(zoneStart) {
			return first.UTC()
		}
	}
	return t.UTC()
}

// overlapping returns the first two shifts that run at the same time in some week.
func overlapping(shifts []Shift) (a, b int, found bool) {
	const week = 7 * dayMinutes
	meets := func(x, y Shift) bool {
		length := (y.End-y.Start+dayMinutes-1)%dayMinutes + 1
		for _, dx := range x.Days {
			for _, dy := range y.Days {
				if ((dx-dy)*dayMinutes+x.Start-y.Start+week)%week < length {
					return true
				}
			}
		}
		return false
	}
	for i := range shifts {
		for j := range i {
			if meets(shifts[i], shifts[j]) || meets(shifts[j], shifts[i]) {
				return j, i, true
			}
		}
	}
	return 0, 0, false
}

func isoWeekday(date time.Time) int { return (int(date.Weekday())+6)%7 + 1 }

func earliest(a, b time.Time) time.Time {
	if a.IsZero() || b.Before(a) {
		return b
	}
	return a
}
