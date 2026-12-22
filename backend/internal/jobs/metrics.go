package jobs

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/mail"
	"github.com/proreta-io/proreta/backend/internal/notify"
)

// channelTypeUnknown labels a delivery whose channel could not be read (missing or
// undecryptable); every other value is a channel type (notification_channels.type).
const channelTypeUnknown = "unknown"

// Outcomes of a late alert (proreta_specula_late_alerts_total).
const (
	lateSent            = "sent"
	lateSkippedResolved = "skipped_resolved"
	lateFailed          = "failed"
)

var speculaStatuses = []string{"pending", "online", "offline", "revoked"}

// Metrics are the jobs metrics, served on the admin port.
type Metrics struct {
	deliveries *prometheus.CounterVec
	duration   *prometheus.HistogramVec
	pending    prometheus.Gauge
	// lateAlerts counts the final outcome of deliveries written for replayed results.
	lateAlerts   *prometheus.CounterVec
	claimErrors  prometheus.Counter
	housekeeping *prometheus.CounterVec
	lastSuccess  *prometheus.GaugeVec
	// partitionsKept counts expired partitions retention could not drop, by reason.
	partitionsKept *prometheus.CounterVec
	// purgedRows counts rows deleted by the retention purge tasks, by table.
	purgedRows *prometheus.CounterVec
	// heartbeatsMissed counts missed heartbeat deadlines applied to the incident machine.
	heartbeatsMissed prometheus.Counter
	// dirtyHours is the hours late results marked and the drain has not recomputed yet,
	// dirtyHoursProcessed the hours it recomputed.
	dirtyHours          prometheus.Gauge
	dirtyHoursProcessed prometheus.Counter
	// statusSnapshots counts status page snapshots stored by the rebuild task.
	statusSnapshots prometheus.Counter
	// speculaAgents is the number of Specula by status; speculaIncidents counts the incidents
	// opened (event offline) and resolved (online) by the offline task.
	speculaAgents    *prometheus.GaugeVec
	speculaIncidents *prometheus.CounterVec
	// domains is the status page domains by state, domainChecks the DNS checks by result.
	domains      *prometheus.GaugeVec
	domainChecks *prometheus.CounterVec
	// mail* are the outgoing email metrics (the mail outbox).
	mail            *prometheus.CounterVec
	mailDuration    prometheus.Histogram
	mailPending     prometheus.Gauge
	mailClaimErrors prometheus.Counter
	// Incidents counts the incidents the tasks create (missed heartbeats, offline Specula).
	Incidents *incidents.Metrics
}

// NewMetrics registers the jobs metrics.
func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		Incidents: incidents.NewMetrics(reg),
		deliveries: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_jobs_deliveries_total", Help: "Delivery attempts recorded, by channel type and result (sent, retry, failed).",
		}, []string{"channel_type", "result"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "proreta_jobs_delivery_duration_seconds", Help: "Duration of one send to a notification channel, by channel type.",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
		}, []string{"channel_type"}),
		lateAlerts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_specula_late_alerts_total", Help: "Deliveries written for replayed (late) results, by final outcome (sent, skipped_resolved, failed).",
		}, []string{"outcome"}),
		pending: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "proreta_jobs_outbox_pending", Help: "Outbox rows waiting to be delivered (including retries), all tenants.",
		}),
		claimErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "proreta_jobs_claim_errors_total", Help: "Failed claim_deliveries calls.",
		}),
		housekeeping: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_jobs_housekeeping_runs_total", Help: "Housekeeping task runs by task and result (ok, skipped, error).",
		}, []string{"task", "result"}),
		lastSuccess: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "proreta_jobs_housekeeping_last_success_timestamp_seconds", Help: "Unix time of the last successful run of each housekeeping task.",
		}, []string{"task"}),
		partitionsKept: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_jobs_partitions_kept_total", Help: "Expired check_results partitions retention kept back, by reason (rollups_incomplete, error).",
		}, []string{"reason"}),
		purgedRows: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_jobs_purged_rows_total", Help: "Rows deleted by the retention purge tasks, by table (notification_deliveries, result_rollups_hourly).",
		}, []string{"table"}),
		heartbeatsMissed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "proreta_jobs_heartbeats_missed_total", Help: "Missed heartbeat deadlines applied as failures.",
		}),
		dirtyHours: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "proreta_jobs_rollup_dirty_hours", Help: "Hours marked by late results and not yet recomputed.",
		}),
		dirtyHoursProcessed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "proreta_jobs_rollup_dirty_hours_processed_total", Help: "Marked hours recomputed by the rollup drain.",
		}),
		statusSnapshots: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "proreta_jobs_status_page_snapshots_total", Help: "Status page snapshots rebuilt and stored.",
		}),
		speculaAgents: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "proreta_jobs_specula_agents", Help: "Specula by status (pending, online, offline, revoked), all tenants.",
		}, []string{"status"}),
		speculaIncidents: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_jobs_specula_incidents_total", Help: "Specula incidents opened (offline) and resolved (online).",
		}, []string{"event"}),
		mail: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_jobs_mail_total", Help: "Mail attempts recorded, by message kind and result (sent, retry, failed).",
		}, []string{"kind", "result"}),
		mailDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "proreta_jobs_mail_duration_seconds", Help: "Duration of one SMTP delivery.",
			Buckets: []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
		}),
		mailPending: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "proreta_jobs_mail_pending", Help: "Mail outbox rows waiting to be delivered (including retries).",
		}),
		mailClaimErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "proreta_jobs_mail_claim_errors_total", Help: "Failed claim_mail calls.",
		}),
	}
	m.domains, m.domainChecks = newDomainMetrics()
	for _, k := range mail.Kinds() {
		for _, s := range []string{statusSent, "retry", statusFailed} {
			m.mail.WithLabelValues(string(k), s)
		}
	}
	for _, t := range notify.ChannelTypes {
		for _, s := range []string{statusSent, "retry", statusFailed} {
			m.deliveries.WithLabelValues(t, s)
		}
	}
	for _, o := range []string{lateSent, lateSkippedResolved, lateFailed} {
		m.lateAlerts.WithLabelValues(o)
	}
	for _, s := range speculaStatuses {
		m.speculaAgents.WithLabelValues(s)
	}
	for _, e := range []string{"offline", "online"} {
		m.speculaIncidents.WithLabelValues(e)
	}
	for _, t := range []string{"notification_deliveries", "result_rollups_hourly"} {
		m.purgedRows.WithLabelValues(t)
	}
	for _, r := range []string{keptRollupsIncomplete, keptError} {
		m.partitionsKept.WithLabelValues(r)
	}
	reg.MustRegister(m.deliveries, m.duration, m.lateAlerts, m.pending, m.claimErrors, m.housekeeping, m.lastSuccess, m.partitionsKept, m.purgedRows, m.heartbeatsMissed, m.dirtyHours, m.dirtyHoursProcessed, m.statusSnapshots,
		m.speculaAgents, m.speculaIncidents, m.domains, m.domainChecks, m.mail, m.mailDuration, m.mailPending, m.mailClaimErrors)
	return m
}
