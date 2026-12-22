package incidents_test

import (
	"maps"
	"testing"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/testsupport/pgtest"
)

// created reads every series of the two metrics: "incident/<kind>/<source>" and "finding/<source>".
func created(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, mf := range mfs {
		key := map[string]string{"proreta_incidents_created_total": "incident", "proreta_security_findings_created_total": "finding"}[mf.GetName()]
		for _, m := range mf.GetMetric() {
			k := key
			for _, l := range m.GetLabel() { // sorted by name: kind, source
				k += "/" + l.GetValue()
			}
			out[k] = m.GetCounter().GetValue()
		}
	}
	return out
}

// Every way a person or a token creates an incident or a finding is counted once, after the commit.
func TestIntegrationCreatedMetrics(t *testing.T) {
	f := newMgr(t, "createdmetrics")
	reg := prometheus.NewRegistry()
	f.m.WithMetrics(incidents.NewMetrics(reg))
	// Every series exists before its first event.
	want := map[string]float64{
		"incident/operational/monitor": 0, "incident/operational/specula": 0, "incident/operational/manual": 0, "incident/operational/api": 0,
		"incident/security/manual": 0, "incident/security/api": 0, "finding/manual": 0, "finding/api": 0,
	}
	check := func(step string) {
		t.Helper()
		if got := created(t, reg); !maps.Equal(got, want) {
			t.Fatalf("%s: %v, want %v", step, got, want)
		}
	}
	check("start")

	person := f.actor(f.owner)
	token := person
	token.APIToken = true
	autoA, _ := f.autoIncident("Shop A")
	autoB, _ := f.autoIncident("Shop B")
	autoC, _ := f.autoIncident("Shop C")
	incident := func(a incidents.Actor, project uuid.UUID, source string) func() (uuid.UUID, error) {
		return func() (uuid.UUID, error) {
			in, err := f.m.Create(f.ctx, a, incidents.CreateInput{ProjectID: project, Source: source, Title: "x", Severity: "sev2"})
			return in.ID, err
		}
	}
	finding := func(a incidents.Actor, project uuid.UUID) func() (uuid.UUID, error) {
		return func() (uuid.UUID, error) {
			x, err := f.m.CreateFinding(f.ctx, a, incidents.FindingInput{ProjectID: project, Title: "x", Severity: "high"})
			return x.ID, err
		}
	}
	var manual uuid.UUID
	for _, tc := range []struct {
		name, series, table string
		create              func() (uuid.UUID, error)
	}{
		{"manual", "incident/operational/manual", "incidents", incident(person, f.project, "")},
		{"manual, token", "incident/operational/api", "incidents", incident(token, f.project, "")},
		{"organization", "incident/operational/manual", "incidents", incident(person, uuid.Nil, "")},
		{"security", "incident/security/manual", "incidents", incident(person, f.project, incidents.SourceSecurity)},
		{"organization security, token", "incident/security/api", "incidents", incident(token, uuid.Nil, incidents.SourceSecurity)},
		{"finding", "finding/manual", "security_findings", finding(person, f.project)},
		{"organization finding, token", "finding/api", "security_findings", finding(token, uuid.Nil)},
		{"merge into an automatic incident", "incident/operational/manual", "incidents", func() (uuid.UUID, error) {
			in, err := f.m.Merge(f.ctx, person, autoA, autoB)
			return in.ID, err
		}},
	} {
		allow := pgtest.RefuseCommit(t, f.admin, tc.table)
		if _, err := tc.create(); err == nil {
			t.Fatalf("%s: the commit was not refused", tc.name)
		}
		check(tc.name + ", rolled back")
		allow()
		id, err := tc.create()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if tc.name == "manual" {
			manual = id
		}
		want[tc.series]++
		check(tc.name)
	}

	// Refused input and a merge into an existing manual incident create nothing.
	if _, err := incident(person, uuid.New(), "")(); err == nil {
		t.Fatal("an unknown project was accepted")
	}
	if _, err := f.m.Merge(f.ctx, person, autoC, manual); err != nil {
		t.Fatal(err)
	}
	check("nothing created")
}
