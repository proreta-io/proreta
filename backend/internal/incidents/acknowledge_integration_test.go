package incidents_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/incidents"
)

func (f *mgr) acknowledge(by, id uuid.UUID) {
	f.t.Helper()
	if in, err := f.m.Acknowledge(f.ctx, f.actor(by), id); err != nil || in.AcknowledgedAt == nil {
		f.t.Fatalf("acknowledge: %+v %v", in, err)
	}
}

// alert queues the alert of an automatic incident to a channel, like the worker does.
func (f *mgr) alert(incident, channel uuid.UUID, kind, status, payload string) {
	f.t.Helper()
	f.exec(`INSERT INTO notification_deliveries (id, tenant_id, kind, monitor_id, specula_id, incident_id, channel_id, payload, status, sent_at)
		SELECT gen_random_uuid(), i.tenant_id, $3, i.monitor_id, i.specula_id, i.id, $2, $5::jsonb, $4, CASE WHEN $4 = 'sent' THEN now() END
		FROM incidents AS i WHERE i.id = $1`, incident, channel, kind, status, payload)
}

// An acknowledge of a monitor's incident tells, once, the channels that got its down message.
func TestIntegrationAcknowledgeNotifiesAlertedChannels(t *testing.T) {
	f := newMgr(t, "incack")
	open := func() uuid.UUID {
		id := uuid.New()
		f.exec(`UPDATE incidents SET resolved_at = now(), resolve_reason = 'recovered' WHERE monitor_id = $1 AND resolved_at IS NULL`, f.monitor)
		f.exec(`INSERT INTO incidents (id, tenant_id, monitor_id, started_at) VALUES ($1, $2, $3, now())`, id, tenantA, f.monitor)
		return id
	}
	const payload = `{"monitorName": "Shop", "url": "https://example.com", "late": true, "observedAt": "2026-12-23T10:00:00Z", "reopened": true}`
	sent, pending := f.addChannel("down", false), f.addChannel("down", false)
	failed, unsubscribed := f.addChannel("down", false), f.addChannel("recovered", false)
	f.addChannel("down,incident_updated", false) // never got the alert

	in := open()
	f.alert(in, sent, "opened", "sent", payload)
	f.alert(in, sent, "opened", "sent", payload) // reopened: still one message
	f.alert(in, pending, "opened", "pending", payload)
	f.alert(in, failed, "opened", "failed", payload)
	f.alert(in, unsubscribed, "opened", "sent", payload)
	f.acknowledge(f.member, in)
	f.acknowledge(f.member2, in)
	got := f.deliveries(in, "acknowledged")
	if len(got) != 2 || got[pending] == nil || got[sent]["acknowledgedBy"] != "Person 2" || got[sent]["monitorName"] != "Shop" {
		t.Fatalf("acknowledged: %v", got)
	}
	for _, k := range []string{"late", "observedAt", "reopened"} {
		if _, ok := got[sent][k]; ok {
			t.Errorf("payload keeps %s of the alert", k)
		}
	}
	if n := f.count(`SELECT count(*) FROM notification_deliveries WHERE incident_id = $1 AND kind = 'incident_updated'`, in); n != 0 {
		t.Fatalf("incident_updated of an automatic incident: %d", n)
	}

	// A merged incident and a monitor with notifications off stay quiet.
	quiet := open()
	f.alert(quiet, sent, "opened", "sent", payload)
	into := f.create(f.member, incidents.CreateInput{})
	f.exec(`UPDATE incidents SET merged_into_id = $1 WHERE id = $2`, into.ID, quiet)
	f.acknowledge(f.member, quiet)
	muted := open()
	f.alert(muted, sent, "opened", "sent", payload)
	f.exec(`UPDATE monitors SET notifications_enabled = false WHERE id = $1`, f.monitor)
	f.acknowledge(f.member, muted)
	if a, b := f.deliveries(quiet, "acknowledged"), f.deliveries(muted, "acknowledged"); len(a)+len(b) != 0 {
		t.Fatalf("merged %v, muted %v", a, b)
	}
}

func TestIntegrationAcknowledgeSpeculaIncident(t *testing.T) {
	f := newMgr(t, "incackspecula")
	specula, location, in := uuid.New(), uuid.New(), uuid.New()
	f.exec(`INSERT INTO probe_locations (id, code, name, provider, region, kind) VALUES ($1, 'office', 'Office', 'specula', 'x', 'agent')`, location)
	f.exec(`INSERT INTO specula_agents (tenant_id, id, name, token_hash, location_id) VALUES ($1, $2, 'Office', decode(md5('a') || md5('b'), 'hex'), $3)`, tenantA, specula, location)
	f.exec(`INSERT INTO incidents (id, tenant_id, specula_id, started_at, reason) VALUES ($1, $2, $3, now(), 'agent_offline')`, in, tenantA, specula)
	ch := f.addChannel("agent_offline", false)
	f.alert(in, ch, "agent_offline", "sent", `{"speculaName": "Office"}`)
	f.acknowledge(f.owner, in)
	if got := f.deliveries(in, "acknowledged"); len(got) != 1 || got[ch]["speculaName"] != "Office" || got[ch]["acknowledgedBy"] != "Person 0" {
		t.Fatalf("acknowledged: %v", got)
	}
}

// A manual incident sends the message where its updates go; a restricted one only to the channels
// that accept restricted incidents.
func TestIntegrationAcknowledgeManualIncident(t *testing.T) {
	f := newMgr(t, "incackmanual")
	plain, trusted := f.addChannel("incident_updated", false), f.addChannel("incident_updated", true)
	f.addChannel("down,incident_opened", true)

	in := f.create(f.member, incidents.CreateInput{Status: incidents.StatusOpen})
	f.acknowledge(f.member2, in.ID)
	f.acknowledge(f.member, in.ID)
	if got := f.deliveries(in.ID, "incident_updated"); len(got) != 2 || got[plain]["acknowledgedBy"] != "Person 3" || got[trusted] == nil {
		t.Fatalf("manual: %v", got)
	}
	sec := f.create(f.member, incidents.CreateInput{Source: incidents.SourceSecurity, Status: incidents.StatusOpen})
	f.acknowledge(f.member, sec.ID)
	if got := f.deliveries(sec.ID, "incident_updated"); len(got) != 1 || got[trusted]["acknowledgedBy"] != "Person 2" {
		t.Fatalf("restricted: %v", got)
	}
}
