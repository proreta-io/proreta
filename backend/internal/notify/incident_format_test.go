package notify

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func incidentPayload(t *testing.T, restricted bool) []byte {
	t.Helper()
	id := uuid.MustParse("01920000-0000-7000-8000-0000000000cc")
	start := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)
	end := start.Add(90 * time.Minute)
	p := Payload{IncidentID: &id, StartedAt: &start, ResolvedAt: &end, IncidentNumber: 7, Title: "Checkout <!channel>", Severity: "sev1",
		Status: "resolved", Body: "Fixed <https://evil|here>", ProjectName: "Shop", OrganizationName: "Acme", Restricted: restricted}
	if restricted {
		p.Title, p.Body = "", ""
	}
	return mustJSON(t, p)
}

func TestFormatIncidentMessages(t *testing.T) {
	raw := incidentPayload(t, false)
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
	got, _ = Message(DeliveryIncidentOpened, incidentPayload(t, true), publicURL, nil)
	if !strings.Contains(got, "*A restricted incident (#7)* opened") || strings.Contains(got, "Checkout") || strings.Contains(got, "Fixed") {
		t.Fatalf("restricted: %q", got)
	}
	if _, err := Message(DeliveryIncidentOpened, []byte(`{"incidentNumber":1}`), publicURL, nil); !errors.Is(err, ErrBadPayload) {
		t.Fatalf("payload without incident: %v", err)
	}
}

func TestIncidentWebhookValues(t *testing.T) {
	v, err := WebhookValues(DeliveryIncidentResolved, incidentPayload(t, false), publicURL, WebhookContext{})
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
	v, _ = WebhookValues(DeliveryIncidentOpened, incidentPayload(t, true), publicURL, WebhookContext{})
	if v["incident.title"] != "A restricted incident (#7)" || v["update.body"] != "" {
		t.Fatalf("restricted values: %v", v)
	}
	// The incident placeholders render, escaped for JSON.
	v["update.body"] = `a "quoted" text`
	body, err := RenderTemplate(ContentJSON, `{"t":"{{incident.title}}","b":"{{update.body}}","u":"{{incident.url}}","s":"{{incident.severity}}/{{incident.status}}"}`, v)
	if err != nil || body != `{"t":"A restricted incident (#7)","b":"a \"quoted\" text","u":"`+publicURL+`/incidents/01920000-0000-7000-8000-0000000000cc","s":"sev1/resolved"}` {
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
