package wire

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// schedule1Fields is the recorded JSON field set of everything schedule/1 sends or receives.
var schedule1Fields = map[string][]string{
	"HelloRequest":     {"version", "hostname", "capabilities", "instanceId", "scheduleIssuedAt", "bufferDepth", "oldestUnsentAt", "bufferDegraded", "clockOffsetMs"},
	"HelloResponse":    {"serverTime", "modes", "scheduleVersion"},
	"Header":           {"name", "value"},
	"ScheduledMonitor": {"monitorId", "epoch", "active", "anchor", "intervalSeconds", "timeoutSeconds", "type", "url", "host", "port", "method", "headers", "body", "expectedStatus"},
	"Schedule":         {"version", "serverTime", "issuedAt", "validUntil", "refreshAfterSeconds", "monitors"},
	"Report":           {"monitorId", "epoch", "slot", "ok", "statusCode", "latencyMs", "errorKind", "tlsNotAfter"},
	"ReportsRequest":   {"results"},
	"ReportOutcome":    {"monitorId", "slot", "outcome"},
	"ReportsResponse":  {"scheduleVersion", "outcomes"},
}

// schedule2Added is what schedule/2 adds on top of schedule/1: a new field of an existing shape, or
// a new shape. Its fields are frozen from now on in the same way (a schedule/3 is the next step).
var schedule2Added = map[string][]string{
	"HelloRequest":    {"slotCounters"},
	"SlotCounters":    {"missed", "dropped"},
	"MissedCounters":  {"busy", "late", "scheduleExpired"},
	"DroppedCounters": {"bufferSize", "bufferAge", "rejected", "superseded", "tooOld", "unreadable"},
}

// tcpProbeAdded is what the capability tcp/probe adds: the probe of a tcp job and its shape. It
// is sent only to an executor that announced the capability.
var tcpProbeAdded = map[string][]string{
	"ScheduledMonitor": {"probe"},
	"TCPProbe":         {"send", "expectMode", "expectValue", "readTimeoutSeconds", "maxResponseBytes"},
}

// httpContentAdded is what the capability http/content adds, in the same way: the content rule of an
// http job and its shape.
var httpContentAdded = map[string][]string{
	"ScheduledMonitor": {"content"},
	"HTTPContent":      {"mode", "value", "field"},
}

// A schedule/1 request or response never gains a field: both sides reject unknown fields (an older
// gateway answers 400, and a 400 on /reports is retried for ever), so the new field needs a new
// capability (schedule/2) and the gateway is upgraded first.
func TestSchedule1FieldsAreFrozen(t *testing.T) {
	types := map[string]reflect.Type{
		"HelloRequest": reflect.TypeFor[HelloRequest](), "HelloResponse": reflect.TypeFor[HelloResponse](),
		"Header": reflect.TypeFor[Header](), "ScheduledMonitor": reflect.TypeFor[ScheduledMonitor](),
		"Schedule": reflect.TypeFor[Schedule](), "Report": reflect.TypeFor[Report](),
		"ReportsRequest": reflect.TypeFor[ReportsRequest](), "ReportOutcome": reflect.TypeFor[ReportOutcome](),
		"ReportsResponse": reflect.TypeFor[ReportsResponse](),
		"SlotCounters":    reflect.TypeFor[SlotCounters](), "MissedCounters": reflect.TypeFor[MissedCounters](),
		"DroppedCounters": reflect.TypeFor[DroppedCounters](),
		"TCPProbe":        reflect.TypeFor[TCPProbe](), "HTTPContent": reflect.TypeFor[HTTPContent](),
	}
	for name, typ := range types {
		var got []string
		for f := range typ.Fields() {
			got = append(got, strings.Split(f.Tag.Get("json"), ",")[0])
		}
		want := append(append(slices.Clone(schedule1Fields[name]), schedule2Added[name]...), tcpProbeAdded[name]...)
		want = append(want, httpContentAdded[name]...)
		if !slices.Equal(got, want) {
			t.Errorf("%s fields are %v, recorded %v.\nA schedule/1 request or response never gains, loses or renames a field: an older peer rejects it "+
				"(a 400 on /reports is retried for ever). A change needs a new capability (schedule/2), the gateway upgraded first; "+
				"then record the new set here and in docs/runbooks/specula.md.", name, got, want)
		}
	}
}

// The capability and mode names are part of the same contract.
func TestScheduleNames(t *testing.T) {
	if CapTCPProbe != "tcp/probe" || CapHTTPContent != "http/content" || CapSchedule != "schedule/1" || CapSchedule2 != "schedule/2" || ModeSchedule != "schedule/1" || ModeSchedule2 != "schedule/2" {
		t.Error("capability and mode names are frozen; a new capability is a new name")
	}
}
