package queries

import (
	"testing"
	"time"
)

func TestFindGaps(t *testing.T) {
	day := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	at := func(h, m, s int) time.Time { return day.Add(time.Duration(h*3600+m*60+s) * time.Second) }
	ptr := func(t time.Time) *time.Time { return &t }
	// Slots every minute at second 20, from 09:00:20.
	epoch := func(from time.Time, until *time.Time) gapEpoch {
		return gapEpoch{anchor: at(9, 0, 20).Unix(), interval: 60, from: from, until: until}
	}
	// checks has a result for every slot from the first minute to the last, but not for skip.
	checks := func(from, to time.Time, skip ...time.Time) []time.Time {
		var out []time.Time
	next:
		for x := from; !x.After(to); x = x.Add(time.Minute) {
			for i := 0; i < len(skip); i += 2 {
				if !x.Before(skip[i]) && !x.After(skip[i+1]) {
					continue next
				}
			}
			out = append(out, x)
		}
		return out
	}
	from, to := at(10, 0, 0), at(12, 0, 0)
	first, last := at(9, 59, 20), at(11, 59, 20)
	always := []gapEpoch{epoch(at(9, 0, 0), nil)}
	edited := epoch(at(10, 30, 30), nil)
	edited.anchor = at(10, 30, 45).Unix()

	for name, c := range map[string]struct {
		epochs  []gapEpoch
		checked []time.Time
		want    []Gap
	}{
		"complete": {always, checks(first, last), nil},
		"one slot": {always, checks(first, last, at(10, 5, 20), at(10, 5, 20)), []Gap{{From: at(10, 5, 20), To: at(10, 5, 20), Skipped: 1}}},
		"across an hour": {always, checks(first, last, at(10, 58, 20), at(11, 1, 20)),
			[]Gap{{From: at(10, 58, 20), To: at(11, 1, 20), Skipped: 4}}},
		"nothing at all": {always, nil, []Gap{{From: at(10, 0, 20), To: at(11, 59, 20), Skipped: 120}}},
		"pause without a gap": {[]gapEpoch{epoch(at(9, 0, 0), ptr(at(10, 30, 0))), epoch(at(11, 0, 0), nil)},
			checks(first, last, at(10, 30, 20), at(10, 59, 20)), nil},
		"pause and resume inside a gap": {[]gapEpoch{epoch(at(9, 0, 0), ptr(at(10, 30, 0))), epoch(at(11, 0, 0), nil)},
			checks(first, last, at(10, 28, 20), at(11, 4, 20)),
			[]Gap{{From: at(10, 28, 20), To: at(10, 29, 20), Skipped: 2}, {From: at(11, 0, 20), To: at(11, 4, 20), Skipped: 5}}},
		"edit inside a gap": {[]gapEpoch{epoch(at(9, 0, 0), ptr(at(10, 30, 30))), edited},
			append(checks(first, at(10, 27, 20)), checks(at(10, 33, 45), at(11, 59, 45))...),
			[]Gap{{From: at(10, 28, 20), To: at(10, 32, 45), Skipped: 6}}},
		"the start of a schedule": {[]gapEpoch{epoch(at(11, 0, 0), nil)}, checks(at(11, 3, 20), last), nil},
		"skipped beyond the start of a schedule": {[]gapEpoch{epoch(at(11, 0, 0), nil)}, checks(at(11, 4, 20), last),
			[]Gap{{From: at(11, 0, 20), To: at(11, 3, 20), Skipped: 4}}},
		// An executor without a schedule: a check every 61.5 seconds at its own time.
		"results that are not on a slot": {always, func() (out []time.Time) {
			for x := at(9, 59, 10); x.Before(to); x = x.Add(61500 * time.Millisecond) {
				out = append(out, x)
			}
			return out
		}(), nil},
		// The same executor without its checks at 11:00:10 to 11:04:10.
		"skipped between results that are not on a slot": {always, checks(at(9, 59, 10), at(11, 59, 10), at(11, 0, 10), at(11, 4, 10)),
			[]Gap{{From: at(11, 0, 20), To: at(11, 3, 20), Skipped: 4}}},
		// A result of the period before the edit does not cover a slot after it.
		"old result after an edit": {[]gapEpoch{epoch(at(9, 0, 0), ptr(at(10, 30, 30))), edited}, checks(first, at(10, 30, 20)),
			[]Gap{{From: at(10, 30, 45), To: at(11, 59, 45), Skipped: 90}}},
	} {
		got := findGaps(c.epochs, c.checked, from, to)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: gap %d = %v, want %v", name, i, got[i], c.want[i])
			}
		}
	}
}

func TestGapReason(t *testing.T) {
	h := time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC)
	losses := []lossRow{{h.Add(-time.Hour), "late", 100}, {h, "busy", 3}, {h, "late", 2}, {h.Add(time.Hour), "late", 2}, {h.Add(2 * time.Hour), "tooOld", 100}}
	for name, c := range map[string]struct {
		from, to time.Duration
		want     string
	}{
		"one hour":           {5 * time.Minute, 10 * time.Minute, "busy"},
		"sums over two":      {50 * time.Minute, 70 * time.Minute, "late"},
		"ends at the hour":   {50 * time.Minute, time.Hour, "late"},
		"nothing was told":   {4 * time.Hour, 5 * time.Hour, "unknown"},
		"starts at the hour": {2 * time.Hour, 2 * time.Hour, "tooOld"},
	} {
		if got := gapReason(losses, Gap{From: h.Add(c.from), To: h.Add(c.to)}); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	if got := gapReason([]lossRow{{h, "late", 1}, {h, "busy", 1}}, Gap{From: h, To: h}); got != "busy" {
		t.Errorf("tie: %q", got)
	}
}
