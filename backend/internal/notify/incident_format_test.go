package notify

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func incidentPayload(t *testing.T) []byte {
	t.Helper()
	id := uuid.MustParse("01920000-0000-7000-8000-0000000000cc")
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Minute)
	p := Payload{IncidentID: &id, StartedAt: &start, ResolvedAt: &end, IncidentNumber: 7, Title: "Checkout <!channel>", Severity: "sev1",
		Status: "resolved", Body: "Fixed <https://evil|here>", ProjectName: "Shop", OrganizationName: "Acme"}
	return mustJSON(t, p)
}

func TestFormatIncidentMessages(t *testing.T) {
	raw := incidentPayload(t)
	got, err := Message(DeliveryIncidentOpened, raw, publicURL+"/", []string{"@here"})
	want := "<!here> :rotating_light: Incident *#7 Checkout &lt;!channel&gt;* opened\nSeverity: sev1 · Status: resolved\nFixed &lt;https://evil|here&gt;\n" +
		"<https://proreta.example.com/incidents/01920000-0000-7000-8000-0000000000cc|Open in Proreta>"
	if err != nil || got != want {
		t.Fatalf("opened:\n got %q\nwant %q (%v)", got, want, err)
	}
	if got, _ := Message(DeliveryIncidentUpdated, raw, publicURL, []string{"@here"}); !strings.HasPrefix(got, ":memo: Incident *#7") {
		t.Fatalf("updated mentions or wrong headline: %q", got)
	}
	if got, _ := Message(DeliveryIncidentResolved, raw, publicURL, nil); !strings.HasPrefix(got, ":large_green_circle: Incident *#7") {
		t.Fatalf("resolved: %q", got)
	}
	sec := []byte(`{"incidentId":"01920000-0000-7000-8000-0000000000cc","incidentNumber":3,"incidentNumberKind":"restricted","title":"Leak"}`)
	if got, _ := Message(DeliveryIncidentOpened, sec, publicURL, nil); !strings.HasPrefix(got, ":rotating_light: Incident *SEC-3 Leak*") {
		t.Fatalf("restricted number: %q", got)
	}
	if _, err := Message(DeliveryIncidentOpened, []byte(`{"incidentNumber":1}`), publicURL, nil); !errors.Is(err, ErrBadPayload) {
		t.Fatalf("payload without incident: %v", err)
	}
}

func TestIncidentWebhookValues(t *testing.T) {
	v, err := WebhookValues(DeliveryIncidentResolved, incidentPayload(t), publicURL, WebhookContext{})
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"event": "incident_resolved", "incident.title": "Checkout <!channel>", "incident.severity": "sev1",
		"incident.status": "resolved", "update.body": "Fixed <https://evil|here>", "project.name": "Shop", "organization.name": "Acme",
		"incident.url": publicURL + "/incidents/01920000-0000-7000-8000-0000000000cc", "incident.duration": "1h 30m", "monitor.name": ""} {
		if v[k] != want {
			t.Errorf("%s = %q, want %q", k, v[k], want)
		}
	}
	// The incident placeholders render, escaped for JSON.
	v["update.body"] = `a "quoted" text`
	body, err := RenderTemplate(ContentJSON, `{"t":"{{incident.title}}","b":"{{update.body}}","u":"{{incident.url}}","s":"{{incident.severity}}/{{incident.status}}"}`, v)
	if err != nil || body != `{"t":"Checkout <!channel>","b":"a \"quoted\" text","u":"`+publicURL+`/incidents/01920000-0000-7000-8000-0000000000cc","s":"sev1/resolved"}` {
		t.Fatalf("template: %s %v", body, err)
	}
}

func TestValidateEventsIncident(t *testing.T) {
	if _, msg := ValidateEvents([]string{EventIncidentOpened, EventIncidentUpdated, EventIncidentResolved, "down"}); msg != "" {
		t.Fatal(msg)
	}
	if _, msg := ValidateEvents([]string{"incident_closed"}); msg == "" {
		t.Fatal("unknown event accepted")
	}
	for _, e := range DefaultEvents {
		if strings.HasPrefix(e, "incident_") {
			t.Fatalf("default events changed: %v", DefaultEvents)
		}
	}
}

func TestAcknowledgedMessages(t *testing.T) {
	const id = "01920000-0000-7000-8000-0000000000cc"
	link, tgLink := "<"+publicURL+"/incidents/"+id+"|Open in Proreta>", `<a href="`+publicURL+"/incidents/"+id+`">Open in Proreta</a>`
	for _, c := range []struct {
		name, kind, raw, slack, telegram, event, status string
	}{
		{"monitor", DeliveryAcknowledged, `{"monitorName":"API","incidentId":"` + id + `","acknowledgedBy":"Ann <!here>"}`,
			":eyes: *API* is down, acknowledged by Ann &lt;!here&gt;\n" + link, "👀 <b>API</b> is down, acknowledged by Ann &lt;!here&gt;\n" + tgLink, "acknowledged", "down"},
		{"specula", DeliveryAcknowledged, `{"speculaId":"` + id + `","speculaName":"Office","incidentId":"` + id + `","acknowledgedBy":"Ann <!here>"}`,
			":eyes: Specula *Office* is offline, acknowledged by Ann &lt;!here&gt;\n" + link, "👀 Specula <b>Office</b> is offline, acknowledged by Ann &lt;!here&gt;\n" + tgLink, "acknowledged", "offline"},
		{"manual", DeliveryIncidentUpdated, `{"incidentNumber":7,"title":"Slow","status":"open","incidentId":"` + id + `","acknowledgedBy":"Ann <!here>"}`,
			":eyes: Incident *#7 Slow* acknowledged by Ann &lt;!here&gt;\nStatus: open\n" + link, "👀 Incident <b>#7 Slow</b> acknowledged by Ann &lt;!here&gt;\nStatus: open\n" + tgLink, "incident_updated", "open"},
	} {
		if got, err := Message(c.kind, []byte(c.raw), publicURL, []string{"@here"}); err != nil || got != c.slack {
			t.Errorf("%s slack:\n got %q\nwant %q (%v)", c.name, got, c.slack, err)
		}
		if got, err := TelegramMessage(c.kind, []byte(c.raw), publicURL); err != nil || got != c.telegram {
			t.Errorf("%s telegram:\n got %q\nwant %q (%v)", c.name, got, c.telegram, err)
		}
		v, err := WebhookValues(c.kind, []byte(c.raw), publicURL, WebhookContext{})
		if err != nil || v["event"] != c.event || v["status"] != c.status || v["incident.acknowledgedBy"] != "Ann <!here>" {
			t.Errorf("%s webhook: %v (%v)", c.name, v, err)
		}
	}
	if _, err := Message(DeliveryAcknowledged, []byte(`{"monitorName":"API"}`), publicURL, nil); !errors.Is(err, ErrBadPayload) {
		t.Errorf("payload without incident: %v", err)
	}
}
