package incidents

import "github.com/prometheus/client_golang/prometheus"

// Values of the kind and source labels.
const (
	kindOperational = "operational"
	kindSecurity    = "security"
	// sourceAPI is a request with an API token; one with a session is SourceManual.
	sourceAPI = "api"
)

// Metrics count created incidents and security findings, served on the admin port. Every process
// that creates them registers its own; a nil Metrics counts nothing. Count only after the
// transaction that inserted the row has committed.
type Metrics struct {
	incidents *prometheus.CounterVec
	findings  *prometheus.CounterVec
}

// NewMetrics registers the metrics. Every series starts at 0, so increase() sees the first event
// after the first scrape.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		incidents: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_incidents_created_total", Help: "Incidents created, by kind (operational, security) and source (monitor, specula, manual, api).",
		}, []string{"kind", "source"}),
		findings: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_security_findings_created_total", Help: "Security findings created, by source (manual, api).",
		}, []string{"source"}),
	}
	m.incidents.WithLabelValues(kindOperational, SourceMonitor)
	m.incidents.WithLabelValues(kindOperational, SourceSpecula)
	for _, s := range []string{SourceManual, sourceAPI} {
		m.incidents.WithLabelValues(kindOperational, s)
		m.incidents.WithLabelValues(kindSecurity, s)
		m.findings.WithLabelValues(s)
	}
	reg.MustRegister(m.incidents, m.findings)
	return m
}

// SpeculaOpened counts n incidents of Specula that went offline.
func (m *Metrics) SpeculaOpened(n int) { m.opened(SourceSpecula, n) }

func (m *Metrics) opened(source string, n int) {
	if m != nil {
		m.incidents.WithLabelValues(kindOperational, source).Add(float64(n))
	}
}

func (m *Metrics) createdBy(a Actor, incidentSource string) {
	if m == nil {
		return
	}
	kind := kindOperational
	if incidentSource == SourceSecurity {
		kind = kindSecurity
	}
	m.incidents.WithLabelValues(kind, a.metricSource()).Inc()
}

func (m *Metrics) findingCreatedBy(a Actor) {
	if m != nil {
		m.findings.WithLabelValues(a.metricSource()).Inc()
	}
}

func (a Actor) metricSource() string {
	if a.APIToken {
		return sourceAPI
	}
	return SourceManual
}
