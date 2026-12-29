package statuspages

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/statuspages/statuspagesdb"
)

// Build computes the public snapshot of a page inside a tenant transaction. It is the only code
// that decides what becomes public: public names and groups, states, daily bars and
// generated incident titles. Monitor names, URLs, projects, error kinds and ids never enter it.
func Build(ctx context.Context, tx pgx.Tx, tenantID, pageID uuid.UUID, now time.Time) (Snapshot, error) {
	q := statuspagesdb.New(tx)
	page, err := q.GetPageForBuild(ctx, statuspagesdb.GetPageForBuildParams{TenantID: tenantID, ID: pageID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, fmt.Errorf("statuspages: page: %w", err)
	}
	return build(ctx, tx, q, tenantID, page, now.UTC())
}

func build(ctx context.Context, tx pgx.Tx, q *statuspagesdb.Queries, tenantID uuid.UUID, page statuspagesdb.GetPageForBuildRow, now time.Time) (Snapshot, error) {
	comps, err := q.ListComponents(ctx, statuspagesdb.ListComponentsParams{TenantID: tenantID, PageID: page.ID})
	if err != nil {
		return Snapshot{}, fmt.Errorf("statuspages: components: %w", err)
	}
	days := HistoryWindow(now)
	since := days[0]
	ids := make([]uuid.UUID, len(comps))
	for i, c := range comps {
		ids[i] = c.MonitorID
	}

	counts := map[uuid.UUID]map[string]Counts{}
	if len(ids) > 0 {
		rows, err := q.DailyCounts(ctx, statuspagesdb.DailyCountsParams{TenantID: tenantID, MonitorIds: ids, Since: since})
		if err != nil {
			return Snapshot{}, fmt.Errorf("statuspages: daily counts: %w", err)
		}
		for _, r := range rows {
			if counts[r.MonitorID] == nil {
				counts[r.MonitorID] = map[string]Counts{}
			}
			counts[r.MonitorID][r.Day] = Counts{Total: r.Total, OK: r.Ok}
		}
	}
	var incidents []statuspagesdb.RecentIncidentsRow
	if len(ids) > 0 {
		if incidents, err = q.RecentIncidents(ctx, statuspagesdb.RecentIncidentsParams{TenantID: tenantID, PageID: page.ID, MonitorIds: ids, Since: &since}); err != nil {
			return Snapshot{}, fmt.Errorf("statuspages: incidents: %w", err)
		}
	}
	up, err := recoveries(ctx, tx, incidents)
	if err != nil {
		return Snapshot{}, err
	}
	byMonitor := map[uuid.UUID][]Interval{}
	for _, inc := range incidents {
		if inc.MonitorID != nil {
			byMonitor[*inc.MonitorID] = append(byMonitor[*inc.MonitorID], without(Interval{Start: inc.StartedAt, End: inc.ResolvedAt}, up[inc.ID])...)
		}
	}

	snap := Snapshot{
		Version:     SnapshotVersion,
		Page:        PublicPage{Slug: page.Slug, Title: page.Title, Description: page.Description, LogoURL: page.LogoUrl, AccentColor: page.AccentColor},
		GeneratedAt: now.Truncate(time.Second),
		Components:  make([]Component, 0, len(comps)),
		// Empty lists, not null, so the JSON shape never changes.
		ActiveIncidents: []Incident{},
		PastIncidents:   []Incident{},
	}
	names := map[uuid.UUID]string{}
	// Monitors whose incidents the page does not list (their bars and state still follow the checks).
	unlisted := map[uuid.UUID]bool{}
	at := map[uuid.UUID]int{}
	states := make([]Status, 0, len(comps))
	for _, c := range comps {
		names[c.MonitorID] = c.PublicName
		at[c.MonitorID] = len(snap.Components)
		unlisted[c.MonitorID] = !c.IncidentsOnStatusPage
		st := ComponentStatus(MonitorState{Paused: c.Paused, Status: c.MonitorStatus,
			FailingLocations: int(c.FailingLocations), DownLocations: int(c.DownLocations)})
		var bars []Day
		var uptime *float64
		switch {
		case page.BarSource == BarSourceIncidents:
			// A monitor whose incidents are off, or not listed on the page, colours nothing and stays green.
			var own []Interval
			if c.IncidentsEnabled && c.IncidentsOnStatusPage {
				own = byMonitor[c.MonitorID]
			}
			bars, uptime = HeartbeatDays(days, c.MonitorCreatedAt, now, own)
			if st != NoData {
				st = Operational
				if slices.ContainsFunc(own, func(iv Interval) bool { return iv.End == nil }) {
					st = Outage
				}
			}
		case c.MonitorType == "heartbeat":
			bars, uptime = HeartbeatDays(days, c.MonitorCreatedAt, now, byMonitor[c.MonitorID])
		default:
			bars, uptime = CheckDays(days, counts[c.MonitorID])
		}
		snap.Components = append(snap.Components, Component{Name: c.PublicName, Group: c.GroupName, Status: st, Uptime: uptime, Days: bars})
	}

	for _, inc := range incidents {
		if inc.MonitorID == nil {
			continue
		}
		name, ok := names[*inc.MonitorID]
		if !ok || unlisted[*inc.MonitorID] {
			continue
		}
		status := "open"
		if inc.ResolvedAt != nil {
			status = "resolved"
		}
		Note(&snap.Components[at[*inc.MonitorID]], days, inc.StartedAt, inc.ResolvedAt, IncidentTitle([]string{name}), now)
		snap.add(Incident{ID: IncidentRef(page.ID, inc.ID), Title: IncidentTitle([]string{name}), Components: []string{name},
			StartedAt: inc.StartedAt, ResolvedAt: inc.ResolvedAt, Status: status, Updates: []Update{}}, now)
	}
	marks, err := addPublished(ctx, tx, &snap, page.ID, names, since, now)
	if err != nil {
		return Snapshot{}, err
	}
	for _, m := range marks {
		for _, id := range m.monitors {
			if i, ok := at[id]; ok {
				Mark(&snap.Components[i], days, m.start, m.end, m.impact, m.title, now)
			}
		}
	}
	// The page's state follows the components after the marks, so an open incident that degrades
	// one of them shows in the headline too.
	for _, c := range snap.Components {
		states = append(states, c.Status)
	}
	snap.Status = OverallStatus(states)
	byStart := func(a, b Incident) int { return b.StartedAt.Compare(a.StartedAt) }
	slices.SortStableFunc(snap.ActiveIncidents, byStart)
	slices.SortStableFunc(snap.PastIncidents, byStart)
	// Every open incident is listed; past ones only the newest MaxPastIncidents (the bars above
	// used all of them).
	if len(snap.PastIncidents) > MaxPastIncidents {
		snap.PastIncidents = snap.PastIncidents[:MaxPastIncidents]
	}
	return snap, nil
}

// recoveries returns, for each reopened incident, the times its monitor was up between a recovery
// and the failure that reopened it, in order.
func recoveries(ctx context.Context, tx pgx.Tx, incidents []statuspagesdb.RecentIncidentsRow) (map[uuid.UUID][]Interval, error) {
	if len(incidents) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(incidents))
	for i, inc := range incidents {
		ids[i] = inc.ID
	}
	// Not a sqlc query: sqlc cannot resolve the columns of a function returning a table.
	rows, err := tx.Query(ctx, `SELECT incident_id, up_from, up_until FROM status_page_incident_recoveries($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("statuspages: recoveries: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID][]Interval{}
	for rows.Next() {
		var id uuid.UUID
		var from, until time.Time
		if err := rows.Scan(&id, &from, &until); err != nil {
			return nil, fmt.Errorf("statuspages: recoveries: %w", err)
		}
		out[id] = append(out[id], Interval{Start: from, End: &until})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("statuspages: recoveries: %w", err)
	}
	return out, nil
}

// MaxPastIncidents is how many resolved incidents a snapshot lists.
const MaxPastIncidents = 100

// add puts an incident into the active or past list, with its times truncated to the second and
// its duration up to its end or now.
func (s *Snapshot) add(pub Incident, now time.Time) {
	pub.StartedAt = pub.StartedAt.UTC().Truncate(time.Second)
	end := now
	if pub.ResolvedAt != nil {
		r := pub.ResolvedAt.UTC().Truncate(time.Second)
		pub.ResolvedAt = &r
		end = r
	}
	pub.DurationSeconds = max(int64(end.Sub(pub.StartedAt)/time.Second), 0)
	if pub.ResolvedAt == nil {
		s.ActiveIncidents = append(s.ActiveIncidents, pub)
	} else {
		s.PastIncidents = append(s.PastIncidents, pub)
	}
}

// mark is what one published incident does to the components of the page: the days it covered
// and, while it is open, the component itself.
type mark struct {
	monitors []uuid.UUID
	start    time.Time
	end      *time.Time
	impact   Status
	title    string
}

// addPublished adds the manual and security incidents people published on the page. They are read
// only through the definer functions status_page_incidents, status_page_incident_impacts and
// status_page_incident_updates, which return public fields alone (public title, status, times,
// public updates, published postmortem, impact): internal titles, summaries, notes and restricted
// details cannot reach the snapshot. Components are the page's names of the monitors linked to the
// incident. It returns the marks the incidents leave on those components.
func addPublished(ctx context.Context, tx pgx.Tx, s *Snapshot, pageID uuid.UUID, names map[uuid.UUID]string, since, now time.Time) ([]mark, error) {
	// Not sqlc queries: sqlc cannot resolve the columns of a function returning a table.
	rows, err := tx.Query(ctx, `SELECT incident_id, public_title, status, started_at, resolved_at, monitor_ids, postmortem
		FROM status_page_incidents($1, $2)`, pageID, since)
	if err != nil {
		return nil, fmt.Errorf("statuspages: published incidents: %w", err)
	}
	type published struct {
		id       uuid.UUID
		pub      Incident
		monitors []uuid.UUID
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (published, error) {
		var x published
		err := r.Scan(&x.id, &x.pub.Title, &x.pub.Status, &x.pub.StartedAt, &x.pub.ResolvedAt, &x.monitors, &x.pub.Postmortem)
		return x, err
	})
	if err != nil {
		return nil, fmt.Errorf("statuspages: published incidents: %w", err)
	}
	if len(list) == 0 {
		return nil, nil
	}
	rows, err = tx.Query(ctx, `SELECT incident_id, impact FROM status_page_incident_impacts($1)`, pageID)
	if err != nil {
		return nil, fmt.Errorf("statuspages: incident impacts: %w", err)
	}
	impacts := map[uuid.UUID]Status{}
	_, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (struct{}, error) {
		var id uuid.UUID
		var v string
		if err := r.Scan(&id, &v); err != nil {
			return struct{}{}, err
		}
		switch v {
		case "degraded":
			impacts[id] = Degraded
		case "outage":
			impacts[id] = Outage
		}
		return struct{}{}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("statuspages: incident impacts: %w", err)
	}
	rows, err = tx.Query(ctx, `SELECT incident_id, at, status, body FROM status_page_incident_updates($1, $2)`, pageID, since)
	if err != nil {
		return nil, fmt.Errorf("statuspages: incident updates: %w", err)
	}
	updates := map[uuid.UUID][]Update{}
	_, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (struct{}, error) {
		var id uuid.UUID
		var u Update
		if err := r.Scan(&id, &u.At, &u.Status, &u.Body); err != nil {
			return struct{}{}, err
		}
		u.At = u.At.UTC().Truncate(time.Second)
		updates[id] = append(updates[id], u)
		return struct{}{}, nil
	})
	if err != nil {
		return nil, fmt.Errorf("statuspages: incident updates: %w", err)
	}
	var marks []mark
	for _, x := range list {
		x.pub.ID = IncidentRef(pageID, x.id)
		x.pub.Components = []string{}
		for _, m := range x.monitors {
			if n, ok := names[m]; ok && !slices.Contains(x.pub.Components, n) {
				x.pub.Components = append(x.pub.Components, n)
			}
		}
		x.pub.Updates = updates[x.id]
		if x.pub.Updates == nil {
			x.pub.Updates = []Update{}
		}
		if impact, ok := impacts[x.id]; ok {
			marks = append(marks, mark{monitors: x.monitors, start: x.pub.StartedAt.UTC(), end: x.pub.ResolvedAt, impact: impact, title: x.pub.Title})
		}
		s.add(x.pub, now)
	}
	return marks, nil
}

// RefreshForMonitor refreshes, in the caller's tenant transaction, every published page that shows
// the monitor. monitors calls it when it pauses, resumes or deletes one, so the public page
// changes with the next cache miss instead of the next 30 s rebuild.
func RefreshForMonitor(ctx context.Context, tx pgx.Tx, tenantID, monitorID uuid.UUID, now time.Time) error {
	ids, err := statuspagesdb.New(tx).PublishedPagesWithMonitor(ctx, statuspagesdb.PublishedPagesWithMonitorParams{TenantID: tenantID, MonitorID: monitorID})
	if err != nil {
		return fmt.Errorf("statuspages: pages of monitor: %w", err)
	}
	for _, id := range ids {
		if _, err := Refresh(ctx, tx, tenantID, id, now); err != nil {
			return err
		}
	}
	return nil
}

// DetachForeignComponents removes, in the caller's tenant transaction, the monitor from the pages of
// every project other than the one it moves to, and refreshes those pages. Organization-level
// pages keep it. monitors calls it while it holds the monitor's row lock. It returns the number of
// components removed.
func DetachForeignComponents(ctx context.Context, tx pgx.Tx, tenantID, monitorID, projectID uuid.UUID, now time.Time) (int, error) {
	pages, err := statuspagesdb.New(tx).DetachForeignComponents(ctx, statuspagesdb.DetachForeignComponentsParams{TenantID: tenantID, MonitorID: monitorID, ProjectID: projectID})
	if err != nil {
		return 0, fmt.Errorf("statuspages: detach components: %w", err)
	}
	for _, id := range pages {
		if _, err := Refresh(ctx, tx, tenantID, id, now); err != nil {
			return 0, err
		}
	}
	return len(pages), nil
}

// Refresh rebuilds and stores the snapshot of a page in the caller's tenant transaction, or
// removes it when the page is not published (or gone). It returns whether a snapshot is stored.
func Refresh(ctx context.Context, tx pgx.Tx, tenantID, pageID uuid.UUID, now time.Time) (bool, error) {
	q := statuspagesdb.New(tx)
	page, err := q.GetPageForBuild(ctx, statuspagesdb.GetPageForBuildParams{TenantID: tenantID, ID: pageID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !page.Published) {
		if err := q.DeleteSnapshot(ctx, statuspagesdb.DeleteSnapshotParams{TenantID: tenantID, PageID: pageID}); err != nil {
			return false, fmt.Errorf("statuspages: delete snapshot: %w", err)
		}
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("statuspages: page: %w", err)
	}
	snap, err := build(ctx, tx, q, tenantID, page, now.UTC())
	if err != nil {
		return false, err
	}
	payload, etag, err := snap.Encode()
	if err != nil {
		return false, fmt.Errorf("statuspages: encode: %w", err)
	}
	if err := q.UpsertSnapshot(ctx, statuspagesdb.UpsertSnapshotParams{
		PageID: pageID, TenantID: tenantID, Slug: page.Slug, Payload: payload, Etag: etag, GeneratedAt: snap.GeneratedAt,
	}); err != nil {
		return false, fmt.Errorf("statuspages: store snapshot: %w", err)
	}
	return true, nil
}
