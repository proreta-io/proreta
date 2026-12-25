package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/proreta-io/proreta/backend/internal/checkresult"
	"github.com/proreta-io/proreta/backend/internal/checks"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/specula/wire"
)

// maxReportsBody bounds one reports call: 100 reports are about 30 KB.
const maxReportsBody = 256 << 10

// defaultLateAlertAfter is how old a slot is, when it is received, for its alerts to say they are late.
const defaultLateAlertAfter = 10 * time.Minute

func (g *Handler) reports(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxReportsBody)
	var in wire.ReportsRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			problem(w, r, http.StatusRequestEntityTooLarge, "payload-too-large", "Request body too large")
			return
		}
		problem(w, r, http.StatusBadRequest, "bad-request", "Invalid JSON body")
		return
	}
	switch n := len(in.Results); {
	case n == 0:
		problem(w, r, http.StatusBadRequest, "bad-request", fmt.Sprintf("send between 1 and %d results", wire.MaxResults))
		return
	case n > wire.MaxResults:
		problem(w, r, http.StatusRequestEntityTooLarge, "payload-too-large", fmt.Sprintf("send at most %d results", wire.MaxResults))
		return
	}
	id := identity(r)
	ctx, cancel := context.WithTimeout(r.Context(), writeTimeout)
	defer cancel()
	now := g.d.Clock.Now().UTC()
	outcomes := make([]wire.ReportOutcome, len(in.Results))
	opened := 0
	err := db.WithTenantTx(ctx, g.d.Pool, id.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '"+lockTimeout+"'"); err != nil {
			return err
		}
		epochs, err := loadEpochs(ctx, tx, id, in.Results)
		if err != nil {
			return err
		}
		for i, x := range in.Results {
			outcomes[i] = wire.ReportOutcome{MonitorID: x.MonitorID, Slot: x.Slot}
			var created bool
			outcomes[i].Outcome, created, err = g.recordReport(ctx, tx, id, x, epochs, now)
			if err != nil {
				return err
			}
			if created {
				opened++
			}
		}
		return nil
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "55P03" { // lock_not_available: nothing was written, resend
			w.Header().Set("Retry-After", retryAfterSec)
			problem(w, r, http.StatusServiceUnavailable, "busy", "Busy, retry")
			return
		}
		g.fail(w, r, "reports", err)
		return
	}
	g.d.Recorder.Incidents.CountOpened(opened)
	for _, o := range outcomes {
		g.metrics.reports.WithLabelValues(o.Outcome).Inc()
		if o.Outcome == wire.OutcomeRecorded {
			age := now.Sub(time.Unix(o.Slot, 0))
			g.metrics.reportAge.Observe(age.Seconds())
			if age > g.d.LateAlertAfter {
				g.metrics.lateReports.Inc()
			}
		}
	}
	out := wire.ReportsResponse{Outcomes: outcomes}
	// The batch is committed, so a failure here must not fail the call (the executor would send it
	// again): the version is only a hint that the schedule changed.
	if out.ScheduleVersion, err = g.scheduleVersion(r.Context(), id); err != nil {
		g.d.Log.ErrorContext(r.Context(), "specula reports: building the schedule version failed", "error", err)
	}
	write(w, http.StatusOK, out)
}

// recordReport decides one report and stores it in its own savepoint. A returned error fails the
// whole batch (nothing is kept); every per-report refusal is an outcome. opened says the
// report created an incident.
func (g *Handler) recordReport(ctx context.Context, tx pgx.Tx, id specula.Identity, x wire.Report, epochs map[uuid.UUID]map[int]epoch, now time.Time) (outcome string, opened bool, err error) {
	if !validReport(x) {
		return wire.OutcomeRejected, false, nil
	}
	byEpoch, known := epochs[x.MonitorID]
	if !known {
		return wire.OutcomeRejected, false, nil // not this Specula's monitor: no hint of whether it exists elsewhere
	}
	e, ok := byEpoch[x.Epoch]
	if !ok || e.Unsupported {
		return wire.OutcomeSuperseded, false, nil
	}
	if o := slotOutcome(e, x.Slot, now); o != wire.OutcomeRecorded {
		return o, false, nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	res := checks.Result{
		OK: x.OK, StatusCode: x.StatusCode, LatencyMs: x.LatencyMs, ErrorKind: x.ErrorKind,
		TLSNotAfter: x.TLSNotAfter, CheckedAt: time.Unix(x.Slot, 0).UTC(),
	}
	opened, permanent, err := g.d.Recorder.WriteSlot(ctx, sp, id.TenantID, x.MonitorID, id.LocationID, res, now.Sub(res.CheckedAt) > g.d.LateAlertAfter)
	switch {
	case errors.Is(err, checkresult.ErrDuplicate):
		return wire.OutcomeDuplicate, false, sp.Rollback(ctx)
	case err != nil:
		_ = sp.Rollback(ctx)
		if !permanentItemError(err) {
			return "", false, err
		}
		g.d.Log.ErrorContext(ctx, "specula report rejected: the database refused it", "monitor_id", x.MonitorID, "error", err)
		return wire.OutcomeRejected, false, nil
	}
	if permanent != "" {
		g.d.Log.ErrorContext(ctx, "applying a Specula report failed permanently; result kept",
			"monitor_id", x.MonitorID, "error_kind", permanent)
	}
	return wire.OutcomeRecorded, opened, sp.Commit(ctx)
}

func validReport(x wire.Report) bool {
	switch {
	case x.MonitorID == uuid.Nil || x.Epoch < 1:
		return false
	case x.OK != (x.ErrorKind == ""):
		return false
	case x.ErrorKind != "" && !knownKinds[x.ErrorKind]:
		return false
	case x.StatusCode != 0 && (x.StatusCode < 100 || x.StatusCode > 599):
		return false
	case x.LatencyMs < 0 || x.LatencyMs > maxLatencyMs:
		return false
	}
	return true
}

// loadEpochs reads every epoch of the batch's monitors at the token's own location and tenant
// (the tenant by row level security, the location by the query). A monitor with no row, deleted or
// not placed here, is absent from the map. A monitor with a content or expect rule is unsupported at an executor
// that did not announce it: after a downgrade it may run a cached schedule and ignore the rule.
// So is a monitor whose project lost access: no later check could correct the status or close the incident.
func loadEpochs(ctx context.Context, tx pgx.Tx, id specula.Identity, reports []wire.Report) (map[uuid.UUID]map[int]epoch, error) {
	ids := make([]uuid.UUID, 0, len(reports))
	for _, x := range reports {
		ids = append(ids, x.MonitorID)
	}
	rows, err := tx.Query(ctx, `
		SELECT e.monitor_id, e.epoch, e.anchor, e.interval_seconds, e.active_from, e.active_until,
		       NOT specula_has_project($1, $4, m.project_id)
		         OR CASE WHEN m.config ? 'content' THEN NOT specula_has_capability($1, $4, $5)
		                 WHEN m.config ? 'expect' THEN NOT specula_has_capability($1, $4, $6) ELSE false END
		FROM monitor_schedule_epochs AS e
		JOIN monitors AS m ON m.tenant_id = e.tenant_id AND m.id = e.monitor_id AND m.deleted_at IS NULL
		WHERE e.tenant_id = $1 AND e.location_id = $2 AND e.monitor_id = ANY($3)`, id.TenantID, id.LocationID, ids, id.SpeculaID, wire.CapHTTPContent, wire.CapTCPProbe)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]map[int]epoch{}
	for rows.Next() {
		var mon uuid.UUID
		var e epoch
		var interval int32
		if err := rows.Scan(&mon, &e.Number, &e.Anchor, &interval, &e.From, &e.Until, &e.Unsupported); err != nil {
			return nil, err
		}
		e.Interval = int64(interval)
		if out[mon] == nil {
			out[mon] = map[int]epoch{}
		}
		out[mon][e.Number] = e
	}
	return out, rows.Err()
}
