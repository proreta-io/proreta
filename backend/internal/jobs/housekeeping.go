package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/monitors"
	"github.com/proreta-io/proreta/backend/internal/platformsettings"
	"github.com/proreta-io/proreta/backend/internal/statuspages"

	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
)

// Task is a singleton housekeeping task. Run executes inside a transaction that holds the task's
// advisory lock, so at most one jobs replica runs it at a time; every task is idempotent, so a
// replica running it again later is harmless.
type Task struct {
	Name  string
	Every time.Duration
	// LockKey is the advisory lock key (transaction-level, session-level with RunOutsideTx); unique per task.
	LockKey int64
	Run     func(ctx context.Context, tx pgx.Tx, now time.Time) (int, error)
	// RunOutsideTx, when set, replaces Run for tasks whose steps need their own transactions. It
	// runs on other pool connections while the session-level advisory lock is held.
	RunOutsideTx func(ctx context.Context, pool *db.Pool, now time.Time) (int, error)
	// Committed, when set, is called after the transaction of a successful Run has committed.
	Committed func()
}

// Advisory lock keys of the tasks. 64-bit constants ("proret" plus a task number) above the int4
// range, so they cannot collide with the hashtext() keys (int4, widened to bigint) that the
// definer functions take themselves.
const (
	lockEnsurePartitions int64 = 0x7072_6f72_6574_0001
	lockComputeRollups   int64 = 0x7072_6f72_6574_0002
	lockDropPartitions   int64 = 0x7072_6f72_6574_0003
	lockPurgeSessions    int64 = 0x7072_6f72_6574_0004
	lockHeartbeats       int64 = 0x7072_6f72_6574_0005
	lockReminders        int64 = 0x7072_6f72_6574_0006
	lockSpeculaGone      int64 = 0x7072_6f72_6574_000b
	lockStatusPages      int64 = 0x7072_6f72_6574_0007
	lockPurgeMail        int64 = 0x7072_6f72_6574_0008
	lockPurgeVerifs      int64 = 0x7072_6f72_6574_0009
	lockPurgeResets      int64 = 0x7072_6f72_6574_000a
	lockPurgeDeliveries  int64 = 0x7072_6f72_6574_000c
	lockPurgeRollups     int64 = 0x7072_6f72_6574_000d
	lockPurgeSlotLosses  int64 = 0x7072_6f72_6574_000e
)

// StatusPageEvery is how often the snapshots of published status pages are rebuilt;
// the api also rebuilds a page's snapshot right after a configuration change.
const StatusPageEvery = 30 * time.Second

// ReminderEvery is how often reminders of open incidents are queued; a reminder is
// sent at most this long after it is due.
const ReminderEvery = time.Minute

// ReminderBatch caps the reminders one run queues; the rest follow at the next run.
const ReminderBatch = 500

// HeartbeatEvery is how often heartbeats are evaluated: a missed deadline opens its
// incident, and a ping resolves it, at most this long after it happened.
const HeartbeatEvery = 30 * time.Second

// RollupLookback is how many closed hours compute_rollups recomputes on every run besides the
// catch-up from its watermark, so late results are absorbed (the function is an idempotent
// upsert).
const RollupLookback = 3 * time.Hour

// RollupMaxHoursPerRun caps the hours one compute_rollups run catches up after an outage: a
// run every 5 minutes clears two days of backlog per run without one long
// transaction.
const RollupMaxHoursPerRun = 48

// DefaultTasks are the housekeeping tasks, the heartbeat evaluation (through mon, a
// monitors service on the jobs pool) and the incident reminders. Partitions that retention keeps back are counted in m and logged to log.
func DefaultTasks(m *Metrics, log *slog.Logger, mon *monitors.Service) []Task {
	offline := &speculaOffline{m: m}
	r := retention{metrics: m, log: log}
	return []Task{
		{Name: "evaluate_heartbeats", Every: HeartbeatEvery, LockKey: lockHeartbeats, RunOutsideTx: evaluateHeartbeats(mon, m)},
		{Name: "ensure_partitions", Every: 24 * time.Hour, LockKey: lockEnsurePartitions, Run: scalar(`SELECT ensure_partitions()`)},
		{Name: "compute_rollups", Every: 5 * time.Minute, LockKey: lockComputeRollups, Run: computeRollups(m)},
		{Name: "drop_expired_partitions", Every: 24 * time.Hour, LockKey: lockDropPartitions, RunOutsideTx: r.dropExpiredPartitions},
		{Name: "purge_expired_sessions", Every: time.Hour, LockKey: lockPurgeSessions, Run: purgeSessions},
		{Name: "purge_mail_outbox", Every: time.Hour, LockKey: lockPurgeMail, Run: purgeMail},
		{Name: "purge_notification_deliveries", Every: time.Hour, LockKey: lockPurgeDeliveries, Run: purgeRetained(m, "notification_deliveries", "purge_notification_deliveries", func(d, _ int) int { return d })},
		{Name: "purge_result_rollups", Every: 6 * time.Hour, LockKey: lockPurgeRollups, Run: purgeRetained(m, "result_rollups_hourly", "purge_result_rollups", func(_, mo int) int { return mo })},
		{Name: "purge_specula_slot_losses", Every: 6 * time.Hour, LockKey: lockPurgeSlotLosses, Run: purgeSlotLosses(m)},
		{Name: "purge_email_verifications", Every: 24 * time.Hour, LockKey: lockPurgeVerifs, Run: scalar(`SELECT purge_email_verifications()`)},
		{Name: "purge_password_resets", Every: 24 * time.Hour, LockKey: lockPurgeResets, Run: scalar(`SELECT purge_password_resets()`)},
		{Name: "specula_mark_unreachable", Every: time.Minute, LockKey: lockSpeculaGone, Run: offline.run, Committed: offline.committed},
		{Name: "enqueue_incident_reminders", Every: ReminderEvery, LockKey: lockReminders, Run: enqueueReminders},
	}
}

// StatusPageTask rebuilds the snapshots of every published status page through pages,
// a statuspages service on the jobs pool. Each page has its own tenant transaction while the task's
// advisory lock keeps it a singleton.
func StatusPageTask(pages *statuspages.Service, m *Metrics) Task {
	return Task{Name: "rebuild_status_pages", Every: StatusPageEvery, LockKey: lockStatusPages,
		RunOutsideTx: func(ctx context.Context, _ *db.Pool, _ time.Time) (int, error) {
			n, err := pages.RebuildAll(ctx)
			m.statusSnapshots.Add(float64(n))
			return n, err
		}}
}

// evaluateHeartbeats applies pings and missed deadlines in tenant transactions of their own while
// the task's advisory lock keeps it a singleton; the result is the number of missed deadlines.
func evaluateHeartbeats(mon *monitors.Service, m *Metrics) func(context.Context, *db.Pool, time.Time) (int, error) {
	return func(ctx context.Context, _ *db.Pool, _ time.Time) (int, error) {
		n, err := mon.EvaluateHeartbeats(ctx)
		m.heartbeatsMissed.Add(float64(n))
		return n, err
	}
}

// SpeculaOfflineAfter is how long a Specula may be silent before its monitors show unknown and its
// "agent offline" incident opens; it is also how long a returning Specula must be heard before the
// incident resolves.
const SpeculaOfflineAfter = 3 * time.Minute

// speculaOffline marks the monitors of silent Specula unknown, opens and resolves the Specula
// incidents (queueing agent_offline / agent_online in the same transaction), and refreshes the
// Specula status gauge. The task has one goroutine, so the counts pass from run to committed
// without a lock.
type speculaOffline struct {
	m                *Metrics
	opened, resolved int32
}

// run returns the number of monitors marked unknown.
func (s *speculaOffline) run(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
	secs := SpeculaOfflineAfter.Seconds()
	var marked int32
	if err := tx.QueryRow(ctx, `SELECT specula_mark_unreachable(make_interval(secs => $1))`, secs).Scan(&marked); err != nil {
		return 0, err
	}
	if err := tx.QueryRow(ctx, `SELECT opened, resolved FROM specula_sync_offline(make_interval(secs => $1))`, secs).Scan(&s.opened, &s.resolved); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `SELECT status, n FROM specula_status_counts(make_interval(secs => $1))`, secs)
	if err != nil {
		return 0, err
	}
	counts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct {
		Status string
		N      int64
	}])
	if err != nil {
		return 0, err
	}
	for _, st := range speculaStatuses {
		s.m.speculaAgents.WithLabelValues(st).Set(0)
	}
	for _, c := range counts {
		s.m.speculaAgents.WithLabelValues(c.Status).Set(float64(c.N))
	}
	return int(marked), nil
}

// committed counts the incidents of the last run.
func (s *speculaOffline) committed() {
	s.m.speculaIncidents.WithLabelValues("offline").Add(float64(s.opened))
	s.m.speculaIncidents.WithLabelValues("online").Add(float64(s.resolved))
	s.m.Incidents.SpeculaOpened(int(s.opened))
}

func scalar(sql string) func(context.Context, pgx.Tx, time.Time) (int, error) {
	return func(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
		var n int32
		err := tx.QueryRow(ctx, sql).Scan(&n)
		return int(n), err
	}
}

// purgeMail deletes finished mail rows older than MailRetention.
func purgeMail(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
	var n int32
	err := tx.QueryRow(ctx, `SELECT purge_mail_outbox(make_interval(secs => $1))`, MailRetention.Seconds()).Scan(&n)
	return int(n), err
}

// purgeSessions deletes expired sessions in batches of PurgeBatch, at most PurgeMaxBatches per run.
func purgeSessions(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
	total := 0
	for range PurgeMaxBatches {
		var n int32
		if err := tx.QueryRow(ctx, `SELECT purge_expired_sessions()`).Scan(&n); err != nil {
			return total, err
		}
		total += int(n)
		if n < PurgeBatch {
			break
		}
	}
	return total, nil
}

// PurgeBatch is the size of one purge_* batch (fixed in the SQL functions); a run repeats batches
// until one comes back short or PurgeMaxBatches is reached, the rest follows at the next run.
const (
	PurgeBatch      = 1000
	PurgeMaxBatches = 200
)

// purgeRetained deletes, in batches of PurgeBatch, the rows of table older than the retention the
// platform admin chose (or the default), read on every run. fn picks the value the SQL function
// takes (days or months) from the two retentions. The result, and
// proreta_jobs_purged_rows_total{table}, is the number of rows deleted.
func purgeRetained(m *Metrics, table, fn string, pick func(days, months int) int) func(context.Context, pgx.Tx, time.Time) (int, error) {
	return func(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
		days, months, err := platformsettings.ReadRetention(ctx, tx)
		if err != nil {
			return 0, err
		}
		keep := pick(days, months)
		total := 0
		for range PurgeMaxBatches {
			var n int32
			if err := tx.QueryRow(ctx, `SELECT `+fn+`($1)`, keep).Scan(&n); err != nil {
				m.purgedRows.WithLabelValues(table).Add(float64(total))
				return total, err
			}
			total += int(n)
			if n < PurgeBatch {
				break
			}
		}
		m.purgedRows.WithLabelValues(table).Add(float64(total))
		return total, nil
	}
}

// SlotLossRetentionDays is how long the hourly counts of missed and dropped Specula slots are kept.
const SlotLossRetentionDays = 90

// purgeSlotLosses deletes, in batches of PurgeBatch, the hourly slot loss rows older than
// SlotLossRetentionDays. The retention is fixed: the table has at most a few rows per Specula and hour.
func purgeSlotLosses(m *Metrics) func(context.Context, pgx.Tx, time.Time) (int, error) {
	return func(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
		total := 0
		defer func() { m.purgedRows.WithLabelValues("specula_slot_losses").Add(float64(total)) }()
		for range PurgeMaxBatches {
			var n int32
			if err := tx.QueryRow(ctx, `SELECT purge_specula_slot_losses($1)`, SlotLossRetentionDays).Scan(&n); err != nil {
				return total, err
			}
			total += int(n)
			if n < PurgeBatch {
				break
			}
		}
		return total, nil
	}
}

// enqueueReminders queues the reminder deliveries that are due (enqueue_incident_reminders).
func enqueueReminders(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
	var n int32
	err := tx.QueryRow(ctx, `SELECT enqueue_incident_reminders($1)`, ReminderBatch).Scan(&n)
	return int(n), err
}

// RollupDirtyPerRun is how many hours that late results marked are recomputed per run.
const RollupDirtyPerRun = 6

// computeRollups rolls up the closed hours from the database watermark (at most
// RollupMaxHoursPerRun of them) and the lookback window, then recomputes the hours marked by
// late results (RollupDirtyPerRun of them); the functions never roll up the open hour.
func computeRollups(m *Metrics) func(context.Context, pgx.Tx, time.Time) (int, error) {
	return func(ctx context.Context, tx pgx.Tx, _ time.Time) (int, error) {
		if err := allowLongStatement(ctx, tx); err != nil {
			return 0, err
		}
		var n int32
		if err := tx.QueryRow(ctx, `SELECT compute_rollups_catch_up($1, $2)`, RollupMaxHoursPerRun, int(RollupLookback/time.Hour)).Scan(&n); err != nil {
			return 0, err
		}
		var done int32
		var left int64
		if err := tx.QueryRow(ctx, `SELECT processed, remaining FROM rollup_drain_dirty($1)`, RollupDirtyPerRun).Scan(&done, &left); err != nil {
			return int(n), err
		}
		m.dirtyHours.Set(float64(left))
		m.dirtyHoursProcessed.Add(float64(done))
		return int(n), nil
	}
}

// allowLongStatement lifts the runtime role's statement_timeout (30 s) for the rest of tx: the
// rollup catch-up and the retention completeness check scan whole partitions and must not be
// cancelled half way, which would keep them failing on every run. A statement_timeout set on the
// SQL function does not help, because the timer of the calling statement is already armed. The
// run's own context (Housekeeper.Timeout, 5 min) still bounds the work.
func allowLongStatement(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT set_config('statement_timeout', '5min', true)`)
	return err
}

// Reasons retention keeps an expired partition (proreta_jobs_partitions_kept_total{reason}).
const (
	keptRollupsIncomplete = "rollups_incomplete"
	keptError             = "error"
)

type retention struct {
	metrics *Metrics
	log     *slog.Logger
}

// kept records an expired partition that retention could not drop. The partition name is not
// tenant data; it says which month to look at.
func (r retention) kept(ctx context.Context, name, reason string, err error) {
	r.metrics.partitionsKept.WithLabelValues(reason).Inc()
	if err != nil {
		r.log.WarnContext(ctx, "retention kept an expired partition", "partition", name, "reason", reason, "error", err)
		return
	}
	r.log.WarnContext(ctx, "retention kept an expired partition", "partition", name, "reason", reason)
}

// dropExpiredPartitions is the retention task: list the expired partitions, then detach
// and drop each in its own short transaction, so the ACCESS EXCLUSIVE lock the detach needs on
// check_results is held only for that one catalog change. A partition whose rollups are not
// complete is kept, counted and logged; one detached by an interrupted run is listed again and
// dropped. Errors of one partition do not stop the others.
func (r retention) dropExpiredPartitions(ctx context.Context, pool *db.Pool, _ time.Time) (int, error) {
	type candidate struct {
		name     string
		detached bool
	}
	var cands []candidate
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT name, detached FROM list_droppable_partitions()`)
		if err != nil {
			return err
		}
		cands, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (candidate, error) {
			var c candidate
			return c, r.Scan(&c.name, &c.detached)
		})
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("list droppable partitions: %w", err)
	}
	call := func(sql, name string) (bool, error) {
		var ok bool
		err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
			if err := allowLongStatement(ctx, tx); err != nil {
				return err
			}
			return tx.QueryRow(ctx, sql, name).Scan(&ok)
		})
		return ok, err
	}
	dropped := 0
	var errs []error
	for _, c := range cands {
		if !c.detached {
			ok, err := call(`SELECT detach_expired_partition($1)`, c.name)
			if err != nil {
				r.kept(ctx, c.name, keptError, err)
				errs = append(errs, fmt.Errorf("detach %s: %w", c.name, err))
				continue
			}
			if !ok {
				// The candidate was just listed as expired and attached, so false means its
				// rollups are incomplete: kept until compute_rollups covers it.
				r.kept(ctx, c.name, keptRollupsIncomplete, nil)
				continue
			}
		}
		ok, err := call(`SELECT drop_detached_partition($1)`, c.name)
		if err != nil {
			r.kept(ctx, c.name, keptError, err)
			errs = append(errs, fmt.Errorf("drop %s: %w", c.name, err))
			continue
		}
		if ok {
			dropped++
		}
	}
	return dropped, errors.Join(errs...)
}

// Housekeeper runs the tasks: each once at start, then every Task.Every.
type Housekeeper struct {
	pool    *db.Pool
	tasks   []Task
	metrics *Metrics
	log     *slog.Logger
	clock   clock.Clock
	// Poll is how often due tasks are checked (default 1 s).
	Poll time.Duration
	// Timeout bounds one task run (default 5 min).
	Timeout time.Duration
}

// NewHousekeeper returns a Housekeeper for tasks.
func NewHousekeeper(pool *db.Pool, tasks []Task, m *Metrics, log *slog.Logger, clk clock.Clock) *Housekeeper {
	if clk == nil {
		clk = clock.System{}
	}
	for _, t := range tasks {
		m.housekeeping.WithLabelValues(t.Name, resultOK)
		m.housekeeping.WithLabelValues(t.Name, resultSkipped)
		m.housekeeping.WithLabelValues(t.Name, resultError)
	}
	return &Housekeeper{pool: pool, tasks: tasks, metrics: m, log: log, clock: clk, Poll: time.Second, Timeout: 5 * time.Minute}
}

// Results of one task run (metric label).
const (
	resultOK      = "ok"
	resultSkipped = "skipped"
	resultError   = "error"
)

// Run executes every task on its own schedule, one goroutine per task, until ctx ends: a slow
// task delays only its own next run, never another task's (heartbeat evaluation in particular).
// A task running at shutdown is cancelled and rolls back.
func (h *Housekeeper) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	for _, t := range h.tasks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.loop(ctx, t)
		}()
	}
	wg.Wait()
	return nil
}

func (h *Housekeeper) loop(ctx context.Context, t Task) {
	var next time.Time
	tick := time.NewTicker(h.Poll)
	defer tick.Stop()
	for {
		if now := h.clock.Now(); ctx.Err() == nil && !now.Before(next) {
			// A skipped or failed run is retried at the next interval, except that a failure
			// retries sooner (1 minute) so a transient error does not cost a whole day.
			switch h.RunTask(ctx, t) {
			case resultError:
				next = now.Add(min(time.Minute, t.Every))
			default:
				next = now.Add(t.Every)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// RunTask runs t once under its advisory lock and returns resultOK, resultSkipped (another
// replica holds the lock) or resultError.
func (h *Housekeeper) RunTask(parent context.Context, t Task) string {
	ctx, cancel := context.WithTimeout(parent, h.Timeout)
	defer cancel()
	start := h.clock.Now()
	var (
		locked bool
		n      int
	)
	var err error
	if t.RunOutsideTx != nil {
		// A run may outlast idle_in_transaction_session_timeout, so its lock must not be a transaction's.
		locked, err = db.WithAdvisoryLock(ctx, h.pool, t.LockKey, func() error {
			var err error
			n, err = t.RunOutsideTx(ctx, h.pool, start)
			return err
		})
	} else {
		err = db.WithTx(ctx, h.pool, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, t.LockKey).Scan(&locked); err != nil || !locked {
				return err
			}
			var err error
			n, err = t.Run(ctx, tx, start)
			return err
		})
	}
	if err == nil && locked && t.Committed != nil {
		t.Committed()
	}
	result := resultOK
	switch {
	case err != nil:
		result = resultError
		if parent.Err() == nil { // a run cut short by shutdown is not worth an error line
			h.log.ErrorContext(ctx, "housekeeping task failed", "task", t.Name, "error", err)
		}
	case !locked:
		result = resultSkipped
		h.log.InfoContext(ctx, "housekeeping task skipped: another jobs replica holds its lock", "task", t.Name)
	default:
		h.metrics.lastSuccess.WithLabelValues(t.Name).Set(float64(h.clock.Now().Unix()))
		h.log.InfoContext(ctx, "housekeeping task done", "task", t.Name, "affected", n, "duration_ms", h.clock.Now().Sub(start).Milliseconds())
	}
	h.metrics.housekeeping.WithLabelValues(t.Name, result).Inc()
	return result
}
