package jobs_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// deliverIncident queues a notification of a manual incident (no monitor) to a channel, like the
// incident manager does.
func (e *env) deliverIncident(channel uuid.UUID, kind string, payload map[string]any) uuid.UUID {
	e.t.Helper()
	inc, id := uuid.New(), uuid.Must(uuid.NewV7())
	pgtest.MustExec(e.t, e.admin, `INSERT INTO incidents (id, tenant_id, started_at, source, project_id, number, title)
		SELECT '`+inc.String()+`', '`+tenantA+`', now(), 'manual', p.id, (SELECT coalesce(max(number), 0) + 1 FROM incidents WHERE project_id = p.id), 't'
		FROM projects p WHERE p.tenant_id = '`+tenantA+`' AND p.is_default`)
	payload["incidentId"] = inc
	raw, _ := json.Marshal(payload)
	if _, err := e.admin.Exec(e.ctx, `INSERT INTO notification_deliveries (id, tenant_id, kind, incident_id, channel_id, payload)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, tenantA, kind, inc, channel, raw); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestIntegrationIncidentDelivery(t *testing.T) {
	e := newEnv(t, "jobsincident")
	hook := newFakeHook(t)
	d := e.webhookDeliverer(hook, prometheus.NewRegistry())

	id := e.deliverIncident(e.channels[tenantA], notify.DeliveryIncidentOpened, map[string]any{"incidentNumber": 3, "title": "Checkout <fails>",
		"severity": "sev1", "status": "investigating", "projectName": "Default", "organizationName": "A"})
	if n := d.RunOnce(e.ctx); n != 1 {
		t.Fatalf("claimed %d", n)
	}
	if r := e.row(id); r.status != "sent" {
		t.Fatalf("slack row = %+v\n%s", r, e.logs.String())
	}
	sent := e.slack.sent()
	if len(sent) != 1 || !strings.HasPrefix(sent[0].text, ":rotating_light: Incident *#3 Checkout &lt;fails&gt;* opened") ||
		!strings.Contains(sent[0].text, "https://proreta.example.com/incidents/") {
		t.Fatalf("slack = %+v", sent)
	}

	ch := e.webhookChannel(tenantA, notify.ContentJSON, `{"e":"{{event}}","t":"{{incident.title}}","b":"{{update.body}}","p":"{{project.name}}","m":"{{monitor.name}}"}`)
	id = e.deliverIncident(ch, notify.DeliveryIncidentUpdated, map[string]any{"incidentNumber": 4, "title": "Slow", "body": `say "hi"`,
		"projectName": "Default", "organizationName": "A"})
	d.RunOnce(e.ctx)
	if got := hook.got(); e.row(id).status != "sent" || len(got) != 1 || got[0].body != `{"e":"incident_updated","t":"Slow","b":"say \"hi\"","p":"Default","m":""}` {
		t.Fatalf("webhook = %+v\n%s", got, e.logs.String())
	}

	// A channel moved to another project after the row was queued does not get it.
	other := uuid.New()
	pgtest.MustExec(t, e.admin, `INSERT INTO projects (id, tenant_id, name, slug) VALUES ('`+other.String()+`', '`+tenantA+`', 'Other', 'other')`,
		`UPDATE notification_channels SET project_id = '`+other.String()+`' WHERE id = '`+ch.String()+`'`)
	id = e.deliverIncident(ch, notify.DeliveryIncidentResolved, map[string]any{"incidentNumber": 5, "title": "x"})
	d.RunOnce(e.ctx)
	if r := e.row(id); r.status != "failed" || r.lastError == nil || *r.lastError != "route_changed" {
		t.Fatalf("moved channel row = %+v", r)
	}
}

// The message about an acknowledge reaches a Slack and a webhook channel, without a mention, and is
// dropped when the incident is over before it is sent.
func TestIntegrationAcknowledgedDelivery(t *testing.T) {
	e := newEnv(t, "jobsack")
	hook := newFakeHook(t)
	d := e.webhookDeliverer(hook, prometheus.NewRegistry())
	pgtest.MustExec(t, e.admin, `UPDATE notification_channels SET mention = '{@here}' WHERE tenant_id = '`+tenantA+`'`)
	acknowledged := func(name string) (id, monitor uuid.UUID) {
		m := e.monitor(tenantA, name)
		id = e.deliver(tenantA, m, notify.DeliveryAcknowledged, map[string]any{"monitorName": name, "acknowledgedBy": "Ann <a>"})
		// The kind needs its incident in the payload, as the alert it is copied from has it.
		pgtest.MustExec(t, e.admin, `UPDATE incidents SET acknowledged_at = now() WHERE monitor_id = '`+m.String()+`'`,
			`UPDATE notification_deliveries SET payload = payload || jsonb_build_object('incidentId', incident_id) WHERE id = '`+id.String()+`'`)
		return id, m
	}

	id, _ := acknowledged("Web")
	d.RunOnce(e.ctx)
	if sent := e.slack.sent(); e.row(id).status != "sent" || len(sent) != 1 || !strings.HasPrefix(sent[0].text, ":eyes: *Web* is down, acknowledged by Ann &lt;a&gt;\n") {
		t.Fatalf("slack = %+v\n%s", sent, e.logs.String())
	}

	id, over := acknowledged("Over")
	pgtest.MustExec(t, e.admin, `UPDATE incidents SET resolved_at = now(), resolve_reason = 'recovered' WHERE monitor_id = '`+over.String()+`'`)
	d.RunOnce(e.ctx)
	if r := e.row(id); r.status != "failed" || r.lastError == nil || *r.lastError != "incident_resolved" || len(e.slack.sent()) != 1 {
		t.Fatalf("acknowledge of a finished incident: %+v", r)
	}

	e.channels[tenantA] = e.webhookChannel(tenantA, notify.ContentJSON, `{"e":"{{event}}","s":"{{status}}","by":"{{incident.acknowledgedBy}}","m":"{{monitor.name}}"}`)
	id, _ = acknowledged("Hook")
	d.RunOnce(e.ctx)
	if got := hook.got(); e.row(id).status != "sent" || len(got) != 1 || got[0].body != `{"e":"acknowledged","s":"down","by":"Ann <a>","m":"Hook"}` {
		t.Fatalf("webhook = %+v\n%s", got, e.logs.String())
	}
}
