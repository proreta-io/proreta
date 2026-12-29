package statuspages

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"
)

// SnapshotVersion is the version of the public snapshot format. Version 2 added the status,
// updates and postmortem of incidents.
const SnapshotVersion = 2

// HistoryDays is the number of daily bars per component.
const HistoryDays = 90

// Status is the public state of a component, a day or the whole page.
type Status string

// Public states. Component and day states are Operational, Degraded, Outage and NoData; the page
// uses Operational, Degraded, PartialOutage, MajorOutage, or NoData when no component has data.
const (
	Operational   Status = "operational"
	Degraded      Status = "degraded"
	Outage        Status = "outage"
	NoData        Status = "no_data"
	PartialOutage Status = "partial_outage"
	MajorOutage   Status = "major_outage"
)

// Day thresholds: a day is operational at 99.9 % uptime or more, degraded at 99 % or more (about
// 14 minutes of failures), an outage below.
const (
	dayOperationalAt = 0.999
	dayDegradedAt    = 0.99
)

// Snapshot is the public projection of a status page: the allow-list of what a status page may publish. It is the only
// shape that is ever stored in status_page_snapshots and served by cmd/statuspage; adding a field
// here publishes it, and TestSnapshotGoldenKeys fails until the golden key list agrees.
type Snapshot struct {
	Version         int         `json:"version"`
	Page            PublicPage  `json:"page"`
	Status          Status      `json:"status"`
	GeneratedAt     time.Time   `json:"generatedAt"`
	Components      []Component `json:"components"`
	ActiveIncidents []Incident  `json:"activeIncidents"`
	PastIncidents   []Incident  `json:"pastIncidents"`
}

// PublicPage is the branding of the page.
type PublicPage struct {
	Slug        string  `json:"slug"`
	Title       string  `json:"title"`
	Description string  `json:"description"`
	LogoURL     *string `json:"logoUrl"`
	AccentColor *string `json:"accentColor"`
}

// Component is one public component: never the monitor's name, URL, project or error kind.
type Component struct {
	Name   string  `json:"name"`
	Group  *string `json:"group"`
	Status Status  `json:"status"`
	// Uptime is the 90-day uptime in percent, nil without data.
	Uptime *float64 `json:"uptime"`
	Days   []Day    `json:"days"`
}

// Day is one daily bar (UTC).
type Day struct {
	Date   string   `json:"date"`
	Status Status   `json:"status"`
	Uptime *float64 `json:"uptime"`
	// Notes are the public titles of the published incidents that marked the day (the bar's
	// tooltip). Absent for a day nobody marked.
	Notes []string `json:"notes,omitempty"`
}

// Incident is an automatic incident with a generated public title, or an incident people
// published on the page with its public title, public updates and published postmortem.
type Incident struct {
	// ID is an opaque reference (a hash), stable per incident, for RSS guids and anchors.
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Components      []string   `json:"components"`
	StartedAt       time.Time  `json:"startedAt"`
	ResolvedAt      *time.Time `json:"resolvedAt"`
	DurationSeconds int64      `json:"durationSeconds"`
	// Status is open or resolved for an automatic incident; investigating, identified, mitigated
	// or resolved for a published one.
	Status string `json:"status"`
	// Updates are the public updates, newest first; empty for automatic incidents.
	Updates []Update `json:"updates"`
	// Postmortem is the public text of a published postmortem (Markdown source, shown as text).
	Postmortem *string `json:"postmortem"`
}

// Update is one public update of a published incident.
type Update struct {
	At time.Time `json:"at"`
	// Status is the status the update moved the incident to, "" for a plain update.
	Status string `json:"status"`
	Body   string `json:"body"`
}

// Encode returns the JSON of s and its ETag: 32 hex characters of the SHA-256 of the JSON without
// generatedAt, so the ETag changes only when the content does, not at every rebuild.
func (s Snapshot) Encode() ([]byte, string, error) {
	b, err := json.Marshal(s)
	if err != nil {
		return nil, "", err
	}
	s.GeneratedAt = time.Time{}
	content, err := json.Marshal(s)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(content)
	return b, hex.EncodeToString(sum[:16]), nil
}

// MonitorState is what the builder knows about a component's monitor right now.
type MonitorState struct {
	Paused bool
	// Status is monitor_state.status: unknown, up or down.
	Status string
	// FailingLocations counts locations with failed checks below the failure threshold, DownLocations
	// locations that are down; Locations all selected locations.
	FailingLocations int
	DownLocations    int
	Locations        int
}

// ComponentStatus applies the component rule: outage when the monitor is down,
// degraded when it is up but some checks fail below the threshold or some locations are down, no
// data when it is paused or has no result yet.
func ComponentStatus(m MonitorState) Status {
	if m.Paused {
		return NoData
	}
	switch m.Status {
	case "down":
		return Outage
	case "up":
		if m.FailingLocations > 0 || m.DownLocations > 0 {
			return Degraded
		}
		return Operational
	}
	return NoData
}

// OverallStatus applies the page rule to the component states; components without data
// do not count. NoData when none has data.
func OverallStatus(components []Status) Status {
	n, outages, degraded := 0, 0, 0
	for _, s := range components {
		switch s {
		case Outage:
			outages++
		case Degraded:
			degraded++
		case Operational:
		default:
			continue
		}
		n++
	}
	switch {
	case n == 0:
		return NoData
	case outages == n:
		return MajorOutage
	case outages > 0:
		return PartialOutage
	case degraded > 0:
		return Degraded
	}
	return Operational
}

// DayStatus maps an uptime ratio (0-1) to a bar colour; nil is no data.
func DayStatus(ratio *float64) Status {
	switch {
	case ratio == nil:
		return NoData
	case *ratio >= dayOperationalAt:
		return Operational
	case *ratio >= dayDegradedAt:
		return Degraded
	}
	return Outage
}

// percent turns a ratio into a percentage rounded to three decimals (99.987).
func percent(ratio float64) *float64 {
	v := math.Round(ratio*100*1000) / 1000
	return &v
}

// Counts are checks of one day: total and successful.
type Counts struct {
	Total int64
	OK    int64
}

// CheckDays builds the bars of an HTTP monitor from its daily rollup counts (keyed by UTC date
// "2006-01-02"), oldest first, and the uptime over all of them.
func CheckDays(days []time.Time, counts map[string]Counts) ([]Day, *float64) {
	out := make([]Day, len(days))
	var total, ok int64
	for i, d := range days {
		key := d.Format(time.DateOnly)
		out[i] = Day{Date: key, Status: NoData}
		c, found := counts[key]
		if !found || c.Total <= 0 {
			continue
		}
		total += c.Total
		ok += c.OK
		r := float64(c.OK) / float64(c.Total)
		out[i].Uptime = percent(r)
		out[i].Status = DayStatus(&r)
	}
	if total == 0 {
		return out, nil
	}
	return out, percent(float64(ok) / float64(total))
}

// Interval is a time span; End nil means it is still going on.
type Interval struct {
	Start time.Time
	End   *time.Time
}

// without cuts the closed gaps, in order, out of an interval.
func without(iv Interval, gaps []Interval) []Interval {
	out := make([]Interval, 0, len(gaps)+1)
	for _, g := range gaps {
		out = append(out, Interval{Start: iv.Start, End: &g.Start})
		iv.Start = *g.End
	}
	return append(out, iv)
}

// HeartbeatDays builds the bars of a heartbeat from its incident durations: the observed
// part of each day is from the monitor's creation to now, and down time is the overlap with
// incidents. Days before the creation have no data.
func HeartbeatDays(days []time.Time, created, now time.Time, incidents []Interval) ([]Day, *float64) {
	out := make([]Day, len(days))
	var observedAll, downAll time.Duration
	for i, d := range days {
		start, end := d, d.Add(24*time.Hour)
		out[i] = Day{Date: d.Format(time.DateOnly), Status: NoData}
		if created.After(start) {
			start = created
		}
		if now.Before(end) {
			end = now
		}
		if !end.After(start) {
			continue
		}
		observed := end.Sub(start)
		var down time.Duration
		for _, inc := range overlapping(incidents, now) {
			s, e := inc.Start, *inc.End
			if s.Before(start) {
				s = start
			}
			if e.After(end) {
				e = end
			}
			if e.After(s) {
				down += e.Sub(s)
			}
		}
		down = min(down, observed)
		observedAll += observed
		downAll += down
		r := 1 - float64(down)/float64(observed)
		out[i].Uptime = percent(r)
		out[i].Status = DayStatus(&r)
	}
	if observedAll == 0 {
		return out, nil
	}
	return out, percent(1 - float64(downAll)/float64(observedAll))
}

// overlapping closes open intervals at now and merges overlaps, so down time is never counted twice.
func overlapping(in []Interval, now time.Time) []Interval {
	list := make([]Interval, 0, len(in))
	for _, iv := range in {
		end := now
		if iv.End != nil {
			end = *iv.End
		}
		list = append(list, Interval{Start: iv.Start, End: &end})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Start.Before(list[j].Start) })
	var out []Interval
	for _, iv := range list {
		if n := len(out); n > 0 && !iv.Start.After(*out[n-1].End) {
			if iv.End.After(*out[n-1].End) {
				out[n-1].End = iv.End
			}
			continue
		}
		out = append(out, iv)
	}
	return out
}

// HistoryWindow returns the HistoryDays UTC midnights ending today, oldest first.
func HistoryWindow(now time.Time) []time.Time {
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	out := make([]time.Time, HistoryDays)
	for i := range out {
		out[i] = today.AddDate(0, 0, i-(HistoryDays-1))
	}
	return out
}

// IncidentTitle is the generated public title of an automatic incident.
func IncidentTitle(components []string) string {
	switch len(components) {
	case 0:
		return "A service is unavailable"
	case 1:
		return components[0] + " is unavailable"
	}
	return components[0] + " and " + strconv.Itoa(len(components)-1) + " more are unavailable"
}

// IncidentRef is the opaque public reference of an incident: never its id.
func IncidentRef(pageID, incidentID [16]byte) string {
	h := sha256.New()
	h.Write([]byte("proreta-statuspage-incident-v1"))
	h.Write(pageID[:])
	h.Write(incidentID[:])
	return hex.EncodeToString(h.Sum(nil)[:12])
}

// rank orders the states a mark can raise: a published incident only makes a state worse.
func rank(s Status) int {
	switch s {
	case Degraded:
		return 2
	case Outage:
		return 3
	case Operational:
		return 1
	}
	return 0
}

// Mark applies what a published incident does to a component: every day it covered (from start to
// end, or to now while it is open) is at least `impact` and carries the incident's public title,
// and an open incident raises the component itself. days are the UTC starts of the bars. A day
// without data is marked too, so the incident shows even when the monitor had nothing to say.
func Mark(c *Component, days []time.Time, start time.Time, end *time.Time, impact Status, title string, now time.Time) {
	covered(c, days, start, end, now, func(d *Day) {
		if rank(impact) > rank(d.Status) {
			d.Status = impact
		}
		addNote(d, title)
	})
	if end == nil && rank(impact) > rank(c.Status) {
		c.Status = impact
	}
}

// Note lists an incident in the tip of every day it covered without changing any colour: the
// bars of an automatic incident already follow the checks.
func Note(c *Component, days []time.Time, start time.Time, end *time.Time, title string, now time.Time) {
	covered(c, days, start, end, now, func(d *Day) { addNote(d, title) })
}

func addNote(d *Day, title string) {
	if !slices.Contains(d.Notes, title) {
		d.Notes = append(d.Notes, title)
	}
}

// covered calls fn for each bar the span [start, end) touches; end nil means up to now.
func covered(c *Component, days []time.Time, start time.Time, end *time.Time, now time.Time, fn func(*Day)) {
	last := now
	if end != nil {
		last = *end
	}
	for i, d := range days {
		if i >= len(c.Days) || !start.Before(d.Add(24*time.Hour)) || last.Before(d) {
			continue
		}
		fn(&c.Days[i])
	}
}
