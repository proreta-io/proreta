package oncall

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

var (
	anna, bohdan, vira, dana, emil = uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	names                          = map[uuid.UUID]string{anna: "anna", bohdan: "bohdan", vira: "vira", dana: "dana", emil: "emil"}
	everyDay                       = []int{1, 2, 3, 4, 5, 6, 7}
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// utc parses "2006-01-02 15:04" as UTC.
func utc(t *testing.T, s string) time.Time {
	t.Helper()
	at, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func date(t *testing.T, s string) time.Time { t.Helper(); return utc(t, s+" 00:00") }

func shift(name string, start, end int, firstDay time.Time, turnDays int, people ...uuid.UUID) Shift {
	return Shift{Name: name, Start: start * 60, End: end * 60, Days: everyDay, People: people, TurnDays: turnDays, FirstDay: firstDay}
}

// dayNight is the example of the design: 09:00-21:00 and 21:00-09:00, a week each, from Monday
// 2026-01-05, in Kyiv (UTC+2, in summer UTC+3).
func dayNight(t *testing.T) Rotation {
	first := date(t, "2026-01-05")
	return Rotation{Location: zone(t, "Europe/Kyiv"), Shifts: []Shift{
		shift("Day", 9, 21, first, 7, anna, bohdan, vira), shift("Night", 21, 9, first, 7, dana, emil),
	}}
}

type want struct{ at, who, until string }

func check(t *testing.T, rotations []Rotation, overrides []Override, cases []want) {
	t.Helper()
	for _, c := range cases {
		duty, until := OnCall(rotations, overrides, utc(t, c.at))
		who, end := "", ""
		if duty != nil {
			who = names[duty.UserID]
		}
		if until != nil {
			end = until.UTC().Format("2006-01-02 15:04")
		}
		if who != c.who || end != c.until {
			t.Errorf("at %s: %q until %q, want %q until %q", c.at, who, end, c.who, c.until)
		}
	}
}

func TestHandoverAndNightAfterMidnight(t *testing.T) {
	check(t, []Rotation{dayNight(t)}, nil, []want{
		{"2026-01-05 06:59", "", "2026-01-05 07:00"}, // before the first day nobody is on call
		{"2026-01-05 07:00", "anna", "2026-01-05 19:00"},
		{"2026-01-05 18:59", "anna", "2026-01-05 19:00"},
		{"2026-01-05 19:00", "dana", "2026-01-06 07:00"},
		{"2026-01-06 01:00", "dana", "2026-01-06 07:00"}, // 03:00 on Tuesday belongs to Monday
		// The turn ends with the week. Monday 03:00 still belongs to the Sunday night person.
		{"2026-01-11 08:00", "anna", "2026-01-11 19:00"},
		{"2026-01-12 01:00", "dana", "2026-01-12 07:00"},
		{"2026-01-12 07:00", "bohdan", "2026-01-12 19:00"},
		{"2026-01-12 19:00", "emil", "2026-01-13 07:00"},
		{"2026-01-26 07:00", "anna", "2026-01-26 19:00"}, // the list starts again
	})
	// The exact moment, not the minute: the end is excluded.
	at := utc(t, "2026-01-05 19:00")
	if d, _ := OnCall([]Rotation{dayNight(t)}, nil, at.Add(-time.Nanosecond)); d == nil || d.UserID != anna || d.Shift != "Day" {
		t.Errorf("a nanosecond before the handover: %+v", d)
	}
}

// The handover stays at 09:00 and 21:00 local time; the night is an hour shorter or longer.
func TestClockChanges(t *testing.T) {
	r := dayNight(t)
	for i := range r.Shifts {
		r.Shifts[i].TurnDays = 1
	}
	r.Shifts[0].People, r.Shifts[1].People = []uuid.UUID{anna, bohdan}, []uuid.UUID{dana, emil}
	check(t, []Rotation{r}, nil, []want{
		{"2026-03-28 18:59", "anna", "2026-03-28 19:00"},
		{"2026-03-28 19:00", "dana", "2026-03-29 06:00"}, // 11 hours
		{"2026-03-29 06:00", "bohdan", "2026-03-29 18:00"},
		{"2026-10-24 18:00", "dana", "2026-10-25 07:00"}, // 13 hours
		{"2026-10-25 07:00", "bohdan", "2026-10-25 19:00"},
	})
}

// Shifts that meet inside the skipped or repeated hour have no gap and no overlap.
func TestHandoverInsideTheChangedHour(t *testing.T) {
	first := date(t, "2026-01-01")
	r := Rotation{Location: zone(t, "Europe/Kyiv"), Shifts: []Shift{
		{Name: "A", Start: 12 * 60, End: 3*60 + 30, Days: everyDay, People: []uuid.UUID{anna}, TurnDays: 1, FirstDay: first},
		{Name: "B", Start: 3*60 + 30, End: 4 * 60, Days: everyDay, People: []uuid.UUID{bohdan}, TurnDays: 1, FirstDay: first},
		{Name: "C", Start: 4 * 60, End: 12 * 60, Days: everyDay, People: []uuid.UUID{vira}, TurnDays: 1, FirstDay: first},
	}}
	check(t, []Rotation{r}, nil, []want{
		{"2026-03-29 00:59", "anna", "2026-03-29 01:00"}, // 03:00 becomes 04:00: B does not exist this night
		{"2026-03-29 01:00", "vira", "2026-03-29 09:00"},
		{"2026-10-25 00:29", "anna", "2026-10-25 00:30"}, // 03:30 occurs twice: the first one counts
		{"2026-10-25 00:30", "bohdan", "2026-10-25 02:00"},
		{"2026-10-25 02:00", "vira", "2026-10-25 10:00"},
	})
}

// For every wall-clock minute around a clock change, a later minute is never an earlier moment.
func TestMomentIsMonotonic(t *testing.T) {
	for _, c := range []struct{ zone, date string }{
		{"Europe/Kyiv", "2026-03-28"}, {"Europe/Kyiv", "2026-10-24"},
		{"America/Havana", "2026-03-07"}, {"America/Havana", "2026-10-31"}, // the change is at midnight
		{"America/Sao_Paulo", "2018-02-17"}, {"America/Sao_Paulo", "2018-11-03"},
		{"Australia/Lord_Howe", "2026-04-04"}, {"Australia/Lord_Howe", "2026-10-03"}, // half an hour
		{"Pacific/Apia", "2011-12-29"}, // 2011-12-30 did not exist
	} {
		loc := zone(t, c.zone)
		last := time.Time{}
		for d := range 3 {
			for minute := range dayMinutes {
				got := moment(date(t, c.date).AddDate(0, 0, d), minute, loc)
				if got.Before(last) {
					t.Fatalf("%s %s +%d day, minute %d: %s is before %s", c.zone, c.date, d, minute, got, last)
				}
				last = got
			}
		}
	}
}

func TestDaysOfTheWeekAndUntil(t *testing.T) {
	first := date(t, "2026-01-05") // Monday
	week := shift("Week", 9, 9, first, 7, anna, bohdan)
	week.Days = []int{1, 2, 3, 4, 5}
	weekend := shift("Weekend", 9, 9, first, 7, anna, vira)
	weekend.Days = []int{6, 7}
	check(t, []Rotation{{Location: time.UTC, Shifts: []Shift{week, weekend}}}, nil, []want{
		// The same person in one shift after another is one stretch.
		{"2026-01-06 12:00", "anna", "2026-01-12 09:00"},
		{"2026-01-13 12:00", "bohdan", "2026-01-17 09:00"},
		{"2026-01-17 09:00", "vira", "2026-01-19 09:00"},
	})
	// A gap: nobody, until the next person starts.
	check(t, []Rotation{{Location: time.UTC, Shifts: []Shift{week}}}, nil, []want{
		{"2026-01-10 09:00", "", "2026-01-12 09:00"},
	})
	// One person for ever: no change.
	check(t, []Rotation{{Location: time.UTC, Shifts: []Shift{shift("All", 0, 0, first, 1, anna)}}}, nil, []want{
		{"2026-01-06 12:00", "anna", ""},
	})
	// The longest turn is inside the horizon.
	check(t, []Rotation{{Location: time.UTC, Shifts: []Shift{shift("All", 0, 0, first, maxTurnDays, anna, bohdan)}}}, nil, []want{
		{"2026-01-05 00:00", "anna", "2027-01-05 00:00"},
	})
	// A first day far ahead.
	check(t, []Rotation{{Location: time.UTC, Shifts: []Shift{shift("All", 9, 9, date(t, "2026-03-04"), 1, anna)}}}, nil, []want{
		{"2026-01-06 12:00", "", "2026-03-04 09:00"},
	})
	check(t, nil, nil, []want{{"2026-01-06 12:00", "", ""}})
}

func TestOverrideEdges(t *testing.T) {
	id := uuid.New()
	// From the middle of Monday's day shift to the middle of its night.
	o := []Override{{ID: id, UserID: vira, StartsAt: utc(t, "2026-01-05 12:00"), EndsAt: utc(t, "2026-01-05 23:00")}}
	check(t, []Rotation{dayNight(t)}, o, []want{
		{"2026-01-05 11:59", "anna", "2026-01-05 12:00"},
		{"2026-01-05 12:00", "vira", "2026-01-05 23:00"},
		{"2026-01-05 19:00", "vira", "2026-01-05 23:00"}, // it covers the handover
		{"2026-01-05 22:59", "vira", "2026-01-05 23:00"},
		{"2026-01-05 23:00", "dana", "2026-01-06 07:00"},
	})
	if d, _ := OnCall([]Rotation{dayNight(t)}, o, utc(t, "2026-01-05 12:00")); d.OverrideID == nil || *d.OverrideID != id || d.Shift != "" {
		t.Errorf("duty of an override: %+v", d)
	}
	// Two overrides that touch, and one in a time without a shift.
	o = []Override{
		{ID: uuid.New(), UserID: anna, StartsAt: utc(t, "2026-01-01 00:00"), EndsAt: utc(t, "2026-01-02 00:00")},
		{ID: uuid.New(), UserID: bohdan, StartsAt: utc(t, "2026-01-02 00:00"), EndsAt: utc(t, "2026-01-03 00:00")},
	}
	check(t, []Rotation{dayNight(t)}, o, []want{
		{"2025-12-31 00:00", "", "2026-01-01 00:00"},
		{"2026-01-01 23:59", "anna", "2026-01-02 00:00"},
		{"2026-01-02 00:00", "bohdan", "2026-01-03 00:00"},
		{"2026-01-03 00:00", "", "2026-01-05 07:00"},
	})
}

// The new list takes over exactly at its start, also in the middle of a shift.
func TestChangeOfTheList(t *testing.T) {
	old, changed := dayNight(t), dayNight(t)
	changed.StartsAt = utc(t, "2026-01-07 12:00")
	changed.Shifts[0].People = []uuid.UUID{vira, anna}
	check(t, []Rotation{old, changed}, nil, []want{
		{"2026-01-07 07:00", "anna", "2026-01-07 12:00"},
		{"2026-01-07 11:59", "anna", "2026-01-07 12:00"},
		{"2026-01-07 12:00", "vira", "2026-01-07 19:00"},
		{"2026-01-08 07:00", "vira", "2026-01-08 19:00"},
	})
	// In a night that began under the old list, the new list answers for the same night.
	changed.StartsAt = utc(t, "2026-01-08 01:00")
	changed.Shifts[1].People = []uuid.UUID{emil, dana}
	check(t, []Rotation{old, changed}, nil, []want{
		{"2026-01-08 00:59", "dana", "2026-01-08 01:00"},
		{"2026-01-08 01:00", "emil", "2026-01-08 07:00"},
	})
}

func TestGaps(t *testing.T) {
	r := dayNight(t)
	in := Interval{From: utc(t, "2026-01-06 00:00"), To: utc(t, "2026-01-08 00:00")}
	if g := r.gaps(in); len(g) != 0 {
		t.Errorf("a full schedule has gaps: %v", g)
	}
	r.Shifts = r.Shifts[:1] // no nights
	g := r.gaps(in)
	want := []Interval{
		{in.From, utc(t, "2026-01-06 07:00")},
		{utc(t, "2026-01-06 19:00"), utc(t, "2026-01-07 07:00")},
		{utc(t, "2026-01-07 19:00"), in.To},
	}
	if len(g) != len(want) {
		t.Fatalf("gaps = %v, want %v", g, want)
	}
	for i := range want {
		if !g[i].From.Equal(want[i].From) || !g[i].To.Equal(want[i].To) {
			t.Errorf("gap %d = %v, want %v", i, g[i], want[i])
		}
	}
}

func TestOverlapping(t *testing.T) {
	first := date(t, "2026-01-05")
	on := func(s Shift, days ...int) Shift { s.Days = days; return s }
	s := func(start, end int) Shift { return shift("s", start, end, first, 1, anna) }
	for _, c := range []struct {
		name   string
		shifts []Shift
		want   bool
	}{
		{"day and night", []Shift{s(9, 21), s(21, 9)}, false},
		{"one hour in common", []Shift{s(9, 21), s(20, 9)}, true},
		{"night over the morning", []Shift{s(9, 21), s(21, 10)}, true},
		{"one inside the other", []Shift{s(0, 0), s(3, 4)}, true},
		{"the same shift twice", []Shift{s(9, 9), s(9, 9)}, true},
		{"different days", []Shift{on(s(9, 21), 1, 2), on(s(9, 21), 3)}, false},
		{"Sunday night into Monday", []Shift{on(s(21, 9), 7), on(s(8, 12), 1)}, true},
		{"Sunday night up to Monday", []Shift{on(s(21, 9), 7), on(s(9, 12), 1)}, false},
		{"whole days that touch", []Shift{on(s(9, 9), 1, 2, 3, 4, 5), on(s(9, 9), 6, 7)}, false},
	} {
		if _, _, got := overlapping(c.shifts); got != c.want {
			t.Errorf("%s: overlap %v, want %v", c.name, got, c.want)
		}
	}
}
