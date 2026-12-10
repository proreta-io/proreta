package incidents_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
)

// addChannel adds a Slack channel of project A subscribed to events; it returns its id.
func (f *mgr) addChannel(events string, allowRestricted bool) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO notification_channels (id, tenant_id, type, config_encrypted, project_id, events, allow_restricted)
		VALUES ($1, $2, 'slack_webhook', '\x01', $3, string_to_array($4, ','), $5)`, id, tenantA, f.project, events, allowRestricted)
	return id
}

// deliveries returns the payloads queued for the incident, by channel, of one kind.
func (f *mgr) deliveries(incident uuid.UUID, kind string) map[uuid.UUID]map[string]any {
	f.t.Helper()
	rows, err := f.admin.Query(f.ctx, `SELECT channel_id, payload FROM notification_deliveries WHERE incident_id = $1 AND kind = $2`, incident, kind)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	out := map[uuid.UUID]map[string]any{}
	for rows.Next() {
		var ch uuid.UUID
		var raw []byte
		if err := rows.Scan(&ch, &raw); err != nil {
			f.t.Fatal(err)
		}
		var p map[string]any
		if err := json.Unmarshal(raw, &p); err != nil {
			f.t.Fatal(err)
		}
		if _, dup := out[ch]; dup {
			f.t.Fatalf("two %s deliveries to one channel", kind)
		}
		out[ch] = p
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func TestIntegrationIncidentNotifications(t *testing.T) {
	f := newMgr(t, "incnotify")
	all := "incident_opened,incident_updated,incident_resolved"
	plain := f.addChannel(all, false)
	trusted := f.addChannel(all, true)
	f.addChannel("down,recovered", false) // monitor events only: never an incident message
	onlyResolved := f.addChannel("incident_resolved", false)

	in := f.create(f.member, incidents.CreateInput{Title: "Checkout fails"})
	opened := f.deliveries(in.ID, "incident_opened")
	if len(opened) != 2 || opened[plain]["title"] != "Checkout fails" || opened[plain]["incidentNumber"] != float64(1) ||
		opened[plain]["projectName"] == "" || opened[plain]["organizationName"] != "A" || opened[trusted] == nil {
		t.Fatalf("opened: %v", opened)
	}

	// An internal note sends nothing; a public update sends its text.
	if _, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "db failover running", incidents.AudienceInternal); err != nil {
		t.Fatal(err)
	}
	if got := f.deliveries(in.ID, "incident_updated"); len(got) != 0 {
		t.Fatalf("internal note notified: %v", got)
	}
	if _, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "We are on it", incidents.AudiencePublic); err != nil {
		t.Fatal(err)
	}
	if got := f.deliveries(in.ID, "incident_updated"); len(got) != 2 || got[plain]["body"] != "We are on it" {
		t.Fatalf("public update: %v", got)
	}
	if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved, Body: "fixed"}); err != nil {
		t.Fatal(err)
	}
	if got := f.deliveries(in.ID, "incident_resolved"); len(got) != 3 || got[onlyResolved]["status"] != incidents.StatusResolved ||
		got[onlyResolved]["resolvedAt"] == nil || got[onlyResolved]["body"] != nil {
		t.Fatalf("resolved: %v", got) // an internal resolution text stays internal
	}

	// A restricted incident goes only to the channel marked for it.
	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity, Title: "Leaked token"})
	if got := f.deliveries(sec.ID, "incident_opened"); len(got) != 1 || got[trusted]["title"] != "Leaked token" {
		t.Fatalf("restricted: %v", got)
	}
	if _, err := f.m.PostUpdate(f.ctx, f.actor(f.member), sec.ID, "token rotated", incidents.AudiencePublic); err != nil {
		t.Fatal(err)
	}
	if got := f.deliveries(sec.ID, "incident_updated"); len(got) != 1 || got[trusted]["body"] != "token rotated" {
		t.Fatalf("restricted update: %v", got)
	}

	// The jobs routing check: a channel moved to another project no longer gets the incident.
	var routed bool
	check := func() {
		t.Helper()
		if err := db.WithTenantTx(f.ctx, f.api, uuid.MustParse(tenantA), func(tx pgx.Tx) error {
			var err error
			routed, err = incidents.IncidentDeliveryRouted(f.ctx, tx, uuid.MustParse(tenantA), in.ID, plain)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if check(); !routed {
		t.Fatal("not routed")
	}
	other := uuid.New()
	f.exec(`INSERT INTO projects (id, tenant_id, name, slug) VALUES ($1, $2, 'Other', 'other')`, other, tenantA)
	f.exec(`UPDATE notification_channels SET project_id = $1 WHERE id = $2`, other, plain)
	if check(); routed {
		t.Fatal("routed to a channel of another project")
	}
}

// snapshot builds the page's snapshot as the jobs role does and returns its JSON.
func (f *mgr) snapshot() string {
	f.t.Helper()
	worker := f.env.Pool(f.t, f.env.WorkerURL, 2)
	var raw []byte
	if err := db.WithTenantTx(f.ctx, worker, uuid.MustParse(tenantA), func(tx pgx.Tx) error {
		snap, err := statuspages.Build(f.ctx, tx, uuid.MustParse(tenantA), f.page, time.Now())
		if err != nil {
			return err
		}
		raw, _, err = snap.Encode()
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	// The api's refresh in the incident's transaction must have stored the same incidents.
	var stored string
	if err := f.admin.QueryRow(f.ctx, `SELECT payload::text FROM status_page_snapshots WHERE page_id = $1`, f.page).Scan(&stored); err != nil {
		f.t.Fatal(err)
	}
	for _, s := range []string{"Checkout outage", "We are on it", "What happened"} {
		if strings.Contains(string(raw), s) != strings.Contains(stored, s) {
			f.t.Fatalf("stored snapshot differs on %q:\n built %s\nstored %s", s, raw, stored)
		}
	}
	return string(raw)
}

// A published incident marks its components: while it is open the component is degraded or down,
// and the days it covered show it with its public title, whatever the checks said. The impact can
// be chosen, changed, and kept by a repeated publication that names none.
func TestIntegrationPublishedIncidentMarksComponents(t *testing.T) {
	f := newMgr(t, "incimpact")
	f.exec(`INSERT INTO status_page_components (id, tenant_id, page_id, monitor_id, public_name, position) VALUES (gen_random_uuid(), $1, $2, $3, 'Shop', 0)`, tenantA, f.page, f.monitor)
	in := f.create(f.member, incidents.CreateInput{Title: "Internal", PublicTitle: "Checkout slow", Severity: "sev2", MonitorIDs: []uuid.UUID{f.monitor}})
	shop := func() statuspages.Component {
		t.Helper()
		var doc statuspages.Snapshot
		if err := json.Unmarshal([]byte(f.snapshot()), &doc); err != nil || len(doc.Components) != 1 {
			t.Fatal(err, doc)
		}
		return doc.Components[0]
	}
	publish := func(impact string) incidents.Incident {
		t.Helper()
		out, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, impact)
		if err != nil {
			t.Fatal(impact, err)
		}
		return out
	}
	today := func(c statuspages.Component) statuspages.Day { return c.Days[len(c.Days)-1] }

	// The default of sev2 is degraded.
	if out := publish(""); out.PageImpacts[f.page] != "degraded" {
		t.Fatalf("default impact: %v", out.PageImpacts)
	}
	c := shop()
	if c.Status != statuspages.Degraded || today(c).Status != statuspages.Degraded || len(today(c).Notes) != 1 || today(c).Notes[0] != "Checkout slow" {
		t.Fatalf("degraded: %+v today %+v", c.Status, today(c))
	}
	// A repeated publication without an impact keeps it; naming one changes it.
	if out := publish("outage"); out.PageImpacts[f.page] != "outage" {
		t.Fatalf("outage: %v", out.PageImpacts)
	}
	if out := publish(""); out.PageImpacts[f.page] != "outage" {
		t.Fatalf("kept: %v", out.PageImpacts)
	}
	c = shop()
	if c.Status != statuspages.Outage || today(c).Status != statuspages.Outage {
		t.Fatalf("outage: %+v today %+v", c.Status, today(c))
	}
	// Resolved: the component follows its checks again, the day stays marked.
	if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved}); err != nil {
		t.Fatal(err)
	}
	c = shop()
	if c.Status == statuspages.Outage || today(c).Status != statuspages.Outage || len(today(c).Notes) != 1 {
		t.Fatalf("resolved: %+v today %+v", c.Status, today(c))
	}
	// "none" lists the incident without marking anything.
	publish("none")
	c = shop()
	if c.Status == statuspages.Outage || len(today(c).Notes) != 0 || today(c).Status == statuspages.Outage {
		t.Fatalf("none: %+v today %+v", c.Status, today(c))
	}
	_, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, "catastrophe")
	mustField(t, err, "impact")
}

func TestIntegrationIncidentOnStatusPage(t *testing.T) {
	f := newMgr(t, "incstatuspage")
	f.exec(`INSERT INTO status_page_components (id, tenant_id, page_id, monitor_id, public_name, position) VALUES (gen_random_uuid(), $1, $2, $3, 'Shop', 0)`, tenantA, f.page, f.monitor)
	in := f.create(f.member, incidents.CreateInput{Title: "SECRET-title", PublicTitle: "Checkout outage", Summary: "SECRET-summary",
		MonitorIDs: []uuid.UUID{f.monitor}})
	if _, err := f.m.PublishOnPage(f.ctx, f.actor(f.maintainer), in.ID, f.page, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "SECRET-note", incidents.AudienceInternal); err != nil {
		t.Fatal(err)
	}
	upd, err := f.m.PostUpdate(f.ctx, f.actor(f.member), in.ID, "We are on it <script>", incidents.AudiencePublic)
	if err != nil {
		t.Fatal(err)
	}
	snap := f.snapshot()
	var doc statuspages.Snapshot
	if err := json.Unmarshal([]byte(snap), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.ActiveIncidents) != 1 || doc.ActiveIncidents[0].Title != "Checkout outage" || doc.ActiveIncidents[0].Status != incidents.StatusInvestigating ||
		len(doc.ActiveIncidents[0].Updates) != 1 || doc.ActiveIncidents[0].Updates[0].Body != "We are on it <script>" ||
		strings.Join(doc.ActiveIncidents[0].Components, ",") != "Shop" {
		t.Fatalf("active: %s", snap)
	}

	// Resolve with an internal text, publish the postmortem.
	if _, _, err := f.m.SetStatus(f.ctx, f.actor(f.member), in.ID, incidents.StatusInput{Status: incidents.StatusResolved, Body: "SECRET-resolution"}); err != nil {
		t.Fatal(err)
	}
	pm, err := f.m.PutPostmortem(f.ctx, f.actor(f.member), in.ID, incidents.PostmortemInput{BodyMD: "SECRET-postmortem", PublicBodyMD: "What happened"})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{incidents.PostmortemInReview, incidents.PostmortemApproved, incidents.PostmortemPublished} {
		if pm, err = f.m.SetPostmortemStatus(f.ctx, f.actor(f.maintainer), in.ID, s, pm.Version); err != nil {
			t.Fatal(s, err)
		}
	}
	snap = f.snapshot()
	if !strings.Contains(snap, `"postmortem":"What happened"`) || !strings.Contains(snap, `"pastIncidents":[{`) {
		t.Fatalf("resolved: %s", snap)
	}
	if strings.Contains(snap, "SECRET") {
		t.Fatalf("internal text on the status page: %s", snap)
	}

	// A redacted update leaves the page; unpublishing removes the incident.
	if _, err := f.m.Redact(f.ctx, f.actor(f.owner), in.ID, upd.ID, "wrong text"); err != nil {
		t.Fatal(err)
	}
	if snap = f.snapshot(); strings.Contains(snap, "We are on it") {
		t.Fatalf("redacted update on the page: %s", snap)
	}
	if _, err := f.m.UnpublishFromPage(f.ctx, f.actor(f.maintainer), in.ID, f.page); err != nil {
		t.Fatal(err)
	}
	if snap = f.snapshot(); strings.Contains(snap, "Checkout outage") {
		t.Fatalf("unpublished incident on the page: %s", snap)
	}
}
