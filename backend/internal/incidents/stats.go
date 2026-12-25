package incidents

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Stats summarises the incidents started in a period that the actor may see.
type Stats struct {
	Total, Open int
	BySeverity  map[string]int // sev1..sev4 and "none"
	BySource    map[string]int
	// Durations from detection (or start), nil when no incident in the period has the milestone.
	AcknowledgeP50, AcknowledgeP90 *time.Duration
	MitigateP50, MitigateP90       *time.Duration
	ResolveP50, ResolveP90         *time.Duration
	// Recurrence is the number of incidents per linked monitor, most first (at most 10).
	Recurrence []MonitorCount
}

// MonitorCount is one monitor with its number of incidents.
type MonitorCount struct {
	MonitorID uuid.UUID
	Incidents int
}

// Stats computes the metrics of the incidents started in [from, to), of one project or (nil) of
// every project the actor sees. Restricted incidents count only for those who may see them.
func (m *Manager) Stats(ctx context.Context, a Actor, project *uuid.UUID, from, to time.Time) (Stats, error) {
	if !to.After(from) || to.Sub(from) > 366*24*time.Hour {
		verr := &validation.Error{}
		verr.Add("to", "must be after from, at most 366 days later")
		return Stats{}, verr
	}
	if project != nil && !a.Access.CanIn(*project, "incident.read") {
		return Stats{}, ErrNotFound
	}
	sc := a.Access.ScopeFor("incident.read")
	owner := a.Access.Role == authz.Owner
	var out Stats
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		r, err := q.IncidentStats(ctx, incidentsdb.IncidentStatsParams{TenantID: a.TenantID, AllProjects: sc.All, ProjectIds: orEmpty(sc.IDs),
			OrgOwner: owner, UserID: a.UserID, ProjectID: project, FromAt: from, ToAt: to, OrgIncidents: a.orgIncidents(), OrgSecurity: a.orgSecurity()})
		if err != nil {
			return fmt.Errorf("incidents: stats: %w", err)
		}
		out = Stats{Total: int(r.Total), Open: int(r.Open),
			BySeverity: map[string]int{"sev1": int(r.Sev1), "sev2": int(r.Sev2), "sev3": int(r.Sev3), "sev4": int(r.Sev4), "none": int(r.NoSeverity)},
			BySource: map[string]int{SourceMonitor: int(r.FromMonitor), SourceSpecula: int(r.FromSpecula), SourceManual: int(r.Manual),
				SourceSecurity: int(r.Security)},
			AcknowledgeP50: seconds(r.AckP50), AcknowledgeP90: seconds(r.AckP90), MitigateP50: seconds(r.MitigateP50),
			MitigateP90: seconds(r.MitigateP90), ResolveP50: seconds(r.ResolveP50), ResolveP90: seconds(r.ResolveP90),
			Recurrence: []MonitorCount{}}
		rec, err := q.IncidentRecurrence(ctx, incidentsdb.IncidentRecurrenceParams{TenantID: a.TenantID, AllProjects: sc.All,
			ProjectIds: orEmpty(sc.IDs), OrgOwner: owner, UserID: a.UserID, ProjectID: project, FromAt: from, ToAt: to, OrgSecurity: a.orgSecurity()})
		if err != nil {
			return fmt.Errorf("incidents: recurrence: %w", err)
		}
		for _, x := range rec {
			out.Recurrence = append(out.Recurrence, MonitorCount{MonitorID: x.MonitorID, Incidents: int(x.Incidents)})
		}
		return nil
	})
	return out, err
}

// seconds converts a duration in seconds from SQL, -1 meaning none.
func seconds(s float64) *time.Duration {
	if s < 0 {
		return nil
	}
	d := time.Duration(s * float64(time.Second))
	return &d
}
