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
		if incidents, err = q.RecentIncidents(ctx, statuspagesdb.RecentIncidentsParams{TenantID: tenantID, MonitorIds: ids, Since: &since}); err != nil {
			return Snapshot{}, fmt.Errorf("statuspages: incidents: %w", err)
		}
	}
	byMonitor := map[uuid.UUID][]Interval{}
	for _, inc := range incidents {
		if inc.MonitorID != nil {
			byMonitor[*inc.MonitorID] = append(byMonitor[*inc.MonitorID], Interval{Start: inc.StartedAt, End: inc.ResolvedAt})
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
	states := make([]Status, 0, len(comps))
	for _, c := range comps {
		names[c.MonitorID] = c.PublicName
		st := ComponentStatus(MonitorState{Paused: c.Paused, Status: c.MonitorStatus,
			FailingLocations: int(c.FailingLocations), DownLocations: int(c.DownLocations)})
		var bars []Day
		var uptime *float64
		if c.MonitorType == "heartbeat" {
			bars, uptime = HeartbeatDays(days, c.MonitorCreatedAt, now, byMonitor[c.MonitorID])
		} else {
			bars, uptime = CheckDays(days, counts[c.MonitorID])
		}
		snap.Components = append(snap.Components, Component{Name: c.PublicName, Group: c.GroupName, Status: st, Uptime: uptime, Days: bars})
		states = append(states, st)
	}
	snap.Status = OverallStatus(states)

	for _, inc := range incidents {
		if inc.MonitorID == nil {
			continue
		}
		name, ok := names[*inc.MonitorID]
		if !ok {
			continue
		}
		status := "open"
		if inc.ResolvedAt != nil {
			status = "resolved"
		}
		snap.add(Incident{ID: IncidentRef(page.ID, inc.ID), Title: IncidentTitle([]string{name}), Components: []string{name},
			StartedAt: inc.StartedAt, ResolvedAt: inc.ResolvedAt, Status: status, Updates: []Update{}}, now)
	}
	if err := addPublished(ctx, tx, &snap, page.ID, names, since, now); err != nil {
		return Snapshot{}, err
	}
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

// addPublished adds the manual and security incidents people published on the page. They are read
// only through the definer functions status_page_incidents and status_page_incident_updates, which
// return public fields alone (public title, status, times, public updates, published postmortem):
// internal titles, summaries, notes and restricted details cannot reach the snapshot. Components
// are the page's names of the monitors linked to the incident.
func addPublished(ctx context.Context, tx pgx.Tx, s *Snapshot, pageID uuid.UUID, names map[uuid.UUID]string, since, now time.Time) error {
	// Not sqlc queries: sqlc cannot resolve the columns of a function returning a table.
	rows, err := tx.Query(ctx, `SELECT incident_id, public_title, status, started_at, resolved_at, monitor_ids, postmortem
		FROM status_page_incidents($1, $2)`, pageID, since)
	if err != nil {
		return fmt.Errorf("statuspages: published incidents: %w", err)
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
		return fmt.Errorf("statuspages: published incidents: %w", err)
	}
	if len(list) == 0 {
		return nil
	}
	rows, err = tx.Query(ctx, `SELECT incident_id, at, status, body FROM status_page_incident_updates($1, $2)`, pageID, since)
	if err != nil {
		return fmt.Errorf("statuspages: incident updates: %w", err)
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
		return fmt.Errorf("statuspages: incident updates: %w", err)
	}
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
		s.add(x.pub, now)
	}
	return nil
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
