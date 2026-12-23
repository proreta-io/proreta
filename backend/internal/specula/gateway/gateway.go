// Package gateway serves the Specula API: the endpoint executors inside customer networks call to
// say hello, claim due checks and report results. It runs with the worker's database role and
// reaches tenant data only for the organization its token belongs to.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/auth"
	"github.com/proreta-io/proreta/backend/internal/checkresult"
	"github.com/proreta-io/proreta/backend/internal/checks"
	"github.com/proreta-io/proreta/backend/internal/monitorrequest"
	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
	"github.com/proreta-io/proreta/backend/internal/platform/logging"
	"github.com/proreta-io/proreta/backend/internal/scheduler"
	"github.com/proreta-io/proreta/backend/internal/specula"
	"github.com/proreta-io/proreta/backend/internal/specula/wire"
)

const (
	maxBody      = 1 << 20
	writeTimeout = 20 * time.Second
	lockTimeout  = "3s"
	maxClockSkew = time.Minute
	// A lease lasts 30 s, so an older result is stale; checkedAt also sets next_run_at, so it must stay close to now.
	maxResultAge  = time.Minute
	maxLatencyMs  = int(time.Hour / time.Millisecond)
	retryAfterSec = "5"
)

// Deps are what the gateway needs.
type Deps struct {
	Pool      *db.Pool
	Scheduler *scheduler.Service
	Recorder  checkresult.Recorder
	// RequestKeys opens the sealed headers and bodies of monitor requests; nil on an installation
	// without them, where a job that has one fails.
	RequestKeys *crypto.Keyring
	Clock       clock.Clock
	// ScheduleTTL is how long a schedule answer lets the executor keep checking; zero means 24 hours.
	ScheduleTTL time.Duration
	Log         *slog.Logger
	Registerer  prometheus.Registerer
	// TrustedProxyHops is PRORETA_TRUSTED_PROXY_HOPS: how many proxies in front of the gateway
	// append to X-Forwarded-For. 0 uses the TCP peer as the client address.
	TrustedProxyHops int
	// LateAlertAfter is how old a slot is, when it is received, for its alerts to say they are
	// late (PRORETA_SPECULA_LATE_ALERT_AFTER); zero means 10 minutes.
	LateAlertAfter time.Duration
	// Limits are the per-token budgets of hello, schedule, reports, claim and results; zero values use the defaults.
	Limits Limits
}

// Handler serves BasePath.
type Handler struct {
	d       Deps
	metrics *metrics
	cache   *authCache
	failIP  *auth.Limiter
	lookups chan struct{}
	// versions caches the schedule version of a Specula for a few seconds (schedule.go).
	versions *ttlCache[string]
	// Per-token budgets (limits.go).
	reportsLimit, scheduleLimit, helloLimit, claimLimit, resultsLimit *bucketSet
}

type ctxKey struct{}

// New returns the gateway handler, wrapped in request ids, access logs, panic recovery and a body
// limit.
func New(d Deps) http.Handler {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Recorder.Clock == nil {
		d.Recorder.Clock = d.Clock
	}
	if d.Recorder.Jitter == nil {
		d.Recorder.Jitter = func() time.Duration { return 0 }
	}
	if d.LateAlertAfter <= 0 {
		d.LateAlertAfter = defaultLateAlertAfter
	}
	g := &Handler{
		d: d, metrics: newMetrics(d.Registerer), cache: newAuthCache(authCacheTTL, authCacheMax),
		failIP:        auth.NewLimiter(authFailLimit, authFailWindow, authFailKeys, d.Clock),
		lookups:       make(chan struct{}, authLookups),
		versions:      newTTLCache[string](versionCacheTTL, bucketKeys),
		reportsLimit:  d.Limits.Reports.or(reportsRate, reportsBurst),
		scheduleLimit: d.Limits.Schedule.or(scheduleRate, scheduleBurst),
		helloLimit:    d.Limits.Hello.or(helloRate, helloBurst),
		claimLimit:    d.Limits.Claim.or(reportsRate, reportsBurst),
		resultsLimit:  d.Limits.Results.or(reportsRate, reportsBurst),
	}
	mux := http.NewServeMux()
	mux.Handle("POST "+wire.BasePath+"/hello", g.auth(g.limited("hello", g.helloLimit, g.hello)))
	mux.Handle("POST "+wire.BasePath+"/claim", g.auth(g.limited("claim", g.claimLimit, g.claim)))
	mux.Handle("POST "+wire.BasePath+"/results", g.auth(g.limited("results", g.resultsLimit, g.results)))
	mux.Handle("POST "+wire.BasePath+"/reports", g.auth(g.limited("reports", g.reportsLimit, g.reports)))
	mux.Handle("GET "+wire.BasePath+"/schedule", g.auth(g.limited("schedule", g.scheduleLimit, g.schedule)))
	var h http.Handler = mux
	h = httpx.MaxBody(maxBody)(h)
	h = httpx.Recover(d.Log)(h)
	h = httpx.AccessLog(d.Log)(h)
	return httpx.RequestID(h)
}

// auth resolves the bearer token. Every failure looks the same.
func (g *Handler) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearer(r)
		if !ok {
			g.unauthorized(w, r)
			return
		}
		id, ok := g.resolve(w, r, token)
		if !ok {
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

// resolve turns a token into an identity: from the cache of recently verified tokens, else from the
// database, where every lookup first takes a slot of the client's per-IP budget (refunded when the
// token is valid) and one of the replica's concurrent lookup slots. It answers the request itself
// and reports false when there is no identity.
func (g *Handler) resolve(w http.ResponseWriter, r *http.Request, token string) (specula.Identity, bool) {
	key := string(specula.HashToken(token))
	if id, ok := g.cache.get(key, g.d.Clock.Now()); ok {
		return id, true
	}
	ip := ""
	if a, trusted := httpx.ForwardedClientIP(r, g.d.TrustedProxyHops); trusted {
		ip = a.String()
	} // else the peer is the proxy: all such requests share one bucket instead of one per client
	if ok, wait := g.failIP.Reserve(ip); !ok {
		g.metrics.limited.Inc()
		tooMany(w, r, wait)
		return specula.Identity{}, false
	}
	select {
	case g.lookups <- struct{}{}:
		defer func() { <-g.lookups }()
	default:
		g.failIP.Refund(ip)
		g.metrics.limited.Inc()
		tooMany(w, r, 0)
		return specula.Identity{}, false
	}
	id, err := specula.Authenticate(r.Context(), g.d.Pool, token)
	if errors.Is(err, specula.ErrUnauthorized) {
		g.unauthorized(w, r)
		return specula.Identity{}, false
	}
	g.failIP.Refund(ip)
	if err != nil {
		g.d.Log.ErrorContext(r.Context(), "specula authenticate failed", "error", err)
		problem(w, r, http.StatusServiceUnavailable, "unavailable", "Temporarily unavailable")
		return specula.Identity{}, false
	}
	g.cache.put(key, id, g.d.Clock.Now())
	return id, true
}

func tooMany(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	secs := int(wait.Seconds()) + 1
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	problem(w, r, http.StatusTooManyRequests, "rate-limited", "Too many requests")
}

func identity(r *http.Request) specula.Identity {
	return r.Context().Value(ctxKey{}).(specula.Identity)
}

func bearer(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !strings.EqualFold(h[:len(prefix)], prefix) {
		return "", false
	}
	return strings.TrimSpace(h[len(prefix):]), true
}

func (g *Handler) unauthorized(w http.ResponseWriter, r *http.Request) {
	g.metrics.unauthorized.Inc()
	w.Header().Set("WWW-Authenticate", `Bearer realm="specula"`)
	problem(w, r, http.StatusUnauthorized, "unauthorized", "Unauthorized")
}

func (g *Handler) hello(w http.ResponseWriter, r *http.Request) {
	var in wire.HelloRequest
	if !decode(w, r, &in) {
		return
	}
	id := identity(r)
	caps := cleanCapabilities(in.Capabilities)
	hello := specula.HelloInput{
		Version: clean(in.Version, 64), Hostname: clean(in.Hostname, 253), Capabilities: caps,
		InstanceID: clean(in.InstanceID, 64), ScheduleIssuedAt: in.ScheduleIssuedAt, OldestUnsentAt: in.OldestUnsentAt,
		BufferDepth: in.BufferDepth, BufferDegraded: in.BufferDegraded != nil && *in.BufferDegraded,
		ClockOffsetMs: in.ClockOffsetMs,
	}
	if sc := in.SlotCounters; sc != nil {
		if !slices.Contains(caps, wire.CapSchedule2) {
			problem(w, r, http.StatusBadRequest, "bad-request", "slotCounters needs the schedule/2 capability")
			return
		}
		// A counter outside 0..MaxSlotCounter is left out and counted; the rest of the hello still
		// counts, so one broken value does not make the executor lose its hello for good.
		hello.SlotCounters = sc.Values()
		for reason, v := range hello.SlotCounters {
			if v < 0 || v > wire.MaxSlotCounter {
				delete(hello.SlotCounters, reason)
				g.metrics.slotCountersIgnored.WithLabelValues(reason).Inc()
				g.d.Log.Warn("specula hello: slot counter out of range, ignored", "specula_id", id.SpeculaID, "reason", reason)
			}
		}
	}
	if hello.BufferDepth != nil && *hello.BufferDepth < 0 {
		problem(w, r, http.StatusBadRequest, "bad-request", "bufferDepth must not be negative")
		return
	}
	if o := hello.ClockOffsetMs; o != nil && (*o < -wire.MaxClockOffsetMs || *o > wire.MaxClockOffsetMs) {
		problem(w, r, http.StatusBadRequest, "bad-request", "clockOffsetMs is out of range")
		return
	}
	duplicate, losses, err := specula.Hello(r.Context(), g.d.Pool, id.SpeculaID, hello)
	if err != nil {
		if errors.Is(err, specula.ErrUnauthorized) {
			g.unauthorized(w, r)
			return
		}
		g.fail(w, r, "hello", err)
		return
	}
	if duplicate {
		g.metrics.duplicateInstance.Inc()
	}
	for _, l := range losses {
		g.metrics.slotLosses.WithLabelValues(l.Kind, l.Reason).Add(float64(l.Count))
	}
	// The mode of the location is what this hello announced; an executor that announces nothing
	// stays in pull mode.
	mode := wire.ModePull
	if slices.Contains(caps, wire.CapSchedule) {
		mode = wire.ModeSchedule
	}
	resp := wire.HelloResponse{ServerTime: g.d.Clock.Now().UTC(), Modes: []string{mode}}
	if mode == wire.ModeSchedule && slices.Contains(caps, wire.CapSchedule2) {
		resp.Modes = append(resp.Modes, wire.ModeSchedule2)
	}
	if mode == wire.ModeSchedule {
		// No version when the schedule is over the cap or cannot be built: the executor then
		// finds out at its next schedule fetch.
		var err error
		if resp.ScheduleVersion, err = g.scheduleVersion(r.Context(), id); err != nil {
			g.d.Log.ErrorContext(r.Context(), "specula hello: building the schedule version failed", "error", err)
		}
	}
	write(w, http.StatusOK, resp)
}

func (g *Handler) claim(w http.ResponseWriter, r *http.Request) {
	var in wire.ClaimRequest
	if !decode(w, r, &in) {
		return
	}
	if in.Max < 1 || in.Max > wire.MaxClaim {
		problem(w, r, http.StatusBadRequest, "bad-request", fmt.Sprintf("max must be between 1 and %d", wire.MaxClaim))
		return
	}
	id := identity(r)
	claimed, err := g.d.Scheduler.Claim(r.Context(), g.d.Pool, in.Max, id.LocationCode)
	if err != nil {
		g.fail(w, r, "claim", err)
		return
	}
	out := wire.ClaimResponse{Jobs: make([]wire.Job, 0, len(claimed))}
	for _, j := range claimed {
		// The claim already limits the location to the organization; this keeps a bug there
		// from ever handing out another organization's monitor.
		if j.TenantID != id.TenantID || j.LocationID != id.LocationID {
			g.d.Log.ErrorContext(r.Context(), "claim returned a job outside the Specula's scope", "specula_id", id.SpeculaID)
			continue
		}
		job := wire.Job{
			MonitorID: j.MonitorID, LeaseToken: j.Token, LeaseUntil: j.Until.UTC(), URL: j.URL, Method: j.Method,
			ExpectedStatus: j.ExpectedStatus, TimeoutSeconds: int(j.Timeout / time.Second),
		}
		if j.TCP() {
			job.Type, job.Host, job.Port = wire.TypeTCP, j.Host, j.Port
		}
		if j.Request != "" {
			sec, err := monitorrequest.Open(g.d.RequestKeys, j.TenantID, j.MonitorID, j.Request)
			if err != nil {
				// Misconfiguration (no or wrong request keys): fail the check visibly, as the worker does.
				g.d.Log.ErrorContext(r.Context(), "cannot open the sealed request of a monitor",
					"tenant_id", j.TenantID, "monitor_id", j.MonitorID, "error", err)
				g.recordUnsent(r.Context(), j)
				continue
			}
			for _, h := range sec.Headers {
				job.Headers = append(job.Headers, wire.Header{Name: h.Name, Value: h.Value})
			}
			job.Body = sec.Body
			job.Probe, job.Content = probeOf(sec.Probe, j.TCP()), (*wire.HTTPContent)(sec.Content)
		}
		out.Jobs = append(out.Jobs, job)
	}
	g.metrics.jobs.Add(float64(len(out.Jobs)))
	write(w, http.StatusOK, out)
}

// recordUnsent stores a failed check for a job that cannot be sent.
func (g *Handler) recordUnsent(ctx context.Context, j scheduler.Job) {
	now := g.d.Clock.Now().UTC()
	opened := false
	err := db.WithTenantTx(ctx, g.d.Pool, j.TenantID, func(tx pgx.Tx) error {
		var err error
		_, opened, _, err = g.d.Recorder.Write(ctx, tx, j.Lease, j.Interval, checks.Result{CheckedAt: now, ErrorKind: checks.KindOther})
		return err
	})
	if err != nil {
		g.d.Log.ErrorContext(ctx, "recording an unsent check failed", "monitor_id", j.MonitorID, "error", err)
		return
	}
	if opened {
		g.d.Recorder.Incidents.CountOpened(1)
	}
}

var knownKinds = map[string]bool{
	checks.KindDNS: true, checks.KindConnect: true, checks.KindTLS: true, checks.KindTimeout: true,
	checks.KindBlockedAddress: true, checks.KindBadPort: true, checks.KindRedirect: true,
	checks.KindUnexpectedStatus: true, checks.KindNoResponse: true, checks.KindUnexpectedResponse: true,
	checks.KindUnexpectedContent: true, checks.KindUnreadableContent: true, checks.KindContentTooLarge: true,
	checks.KindOther: true,
}

func (g *Handler) validResult(x wire.Result, now time.Time) bool {
	switch {
	case x.MonitorID == uuid.Nil || x.LeaseToken == uuid.Nil:
		return false
	case x.CheckedAt.After(now.Add(maxClockSkew)) || x.CheckedAt.Before(now.Add(-maxResultAge)):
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

func (g *Handler) results(w http.ResponseWriter, r *http.Request) {
	var in wire.ResultsRequest
	if !decode(w, r, &in) {
		return
	}
	if len(in.Results) == 0 || len(in.Results) > wire.MaxResults {
		problem(w, r, http.StatusBadRequest, "bad-request", fmt.Sprintf("send between 1 and %d results", wire.MaxResults))
		return
	}
	id := identity(r)
	ctx, cancel := context.WithTimeout(r.Context(), writeTimeout)
	defer cancel()
	now := g.d.Clock.Now().UTC()
	outcomes := make([]wire.ResultOutcome, len(in.Results))
	opened := 0
	err := db.WithTenantTx(ctx, g.d.Pool, id.TenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '"+lockTimeout+"'"); err != nil {
			return err
		}
		for i, x := range in.Results {
			outcomes[i] = wire.ResultOutcome{MonitorID: x.MonitorID, Outcome: wire.OutcomeRejected}
			if !g.validResult(x, now) {
				continue
			}
			sp, err := tx.Begin(ctx)
			if err != nil {
				return err
			}
			ok, created, err := g.record(ctx, sp, id, x)
			switch {
			case err != nil:
				_ = sp.Rollback(ctx)
				if !permanentItemError(err) {
					return err
				}
				// A result the database will never take (bad data, a constraint) is rejected on
				// its own, so it cannot block the rest of the batch; its lease stays open.
				g.d.Log.ErrorContext(ctx, "specula result rejected: the database refused it", "monitor_id", x.MonitorID, "error", err)
			case !ok:
				outcomes[i].Outcome = wire.OutcomeStale
				if err := sp.Rollback(ctx); err != nil {
					return err
				}
			default:
				outcomes[i].Outcome = wire.OutcomeRecorded
				if err := sp.Commit(ctx); err != nil {
					return err
				}
				if created {
					opened++
				}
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
		g.fail(w, r, "results", err)
		return
	}
	g.d.Recorder.Incidents.CountOpened(opened)
	for _, o := range outcomes {
		g.metrics.results.WithLabelValues(o.Outcome).Inc()
	}
	write(w, http.StatusOK, wire.ResultsResponse{Outcomes: outcomes})
}

// permanentItemError reports a data exception (SQLSTATE class 22) or integrity violation (class
// 23): retrying the same result fails the same way. Everything else (timeouts, serialization,
// connection errors) is transient and fails the batch so it is retried.
func permanentItemError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23"))
}

// record stores one result of the Specula's own location. The lease is looked up by monitor, tenant
// and location from the token, never from the request, so a Specula can only complete leases it
// was handed. opened says the result created an incident.
func (g *Handler) record(ctx context.Context, tx pgx.Tx, id specula.Identity, x wire.Result) (ok, opened bool, err error) {
	var interval int32
	err = tx.QueryRow(ctx, `SELECT interval_seconds FROM monitors WHERE tenant_id = $1 AND id = $2 AND deleted_at IS NULL`, id.TenantID, x.MonitorID).Scan(&interval)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	lease := scheduler.Lease{TenantID: id.TenantID, MonitorID: x.MonitorID, LocationID: id.LocationID, Token: x.LeaseToken}
	res := checks.Result{
		OK: x.OK, StatusCode: x.StatusCode, LatencyMs: x.LatencyMs, ErrorKind: x.ErrorKind,
		TLSNotAfter: x.TLSNotAfter, CheckedAt: x.CheckedAt.UTC(),
	}
	ok, opened, permanent, err := g.d.Recorder.Write(ctx, tx, lease, time.Duration(interval)*time.Second, res)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		// The same result again (a retry after a lost answer): already stored, nothing to do.
		return false, false, nil
	}
	if permanent != "" {
		g.d.Log.ErrorContext(ctx, "applying a Specula result failed permanently; result kept, lease completed",
			"monitor_id", x.MonitorID, "error_kind", permanent)
	}
	return ok, opened, err
}

func (g *Handler) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	g.d.Log.ErrorContext(r.Context(), "specula gateway error", "op", op, "error", err)
	problem(w, r, http.StatusInternalServerError, "internal", "Internal error")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		problem(w, r, http.StatusBadRequest, "bad-request", "Invalid JSON body")
		return false
	}
	return true
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, r *http.Request, status int, slug, title string) {
	httpx.WriteProblem(w, httpx.Problem{
		Type: "urn:proreta:problem:" + slug, Title: title, Status: status, Instance: r.URL.Path, RequestID: logging.RequestID(r.Context()),
	})
}

// cleanCapabilities drops empty and repeated names; more than 16 or longer than 32 characters are
// cut, the limits of the contract and of the column.
func cleanCapabilities(in []string) []string {
	var out []string
	for _, c := range in {
		c = clean(c, 32)
		if c != "" && !slices.Contains(out, c) && len(out) < 16 {
			out = append(out, c)
		}
	}
	return out
}

func clean(s string, limit int) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if len(s) > limit {
		// Cut on a rune boundary: a split rune is invalid UTF-8, which Postgres rejects.
		s = s[:limit]
		for len(s) > 0 && !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
	}
	return s
}

// probeOf is the wire form of the sealed probe of a tcp monitor, nil for anything else.
func probeOf(p *monitorrequest.TCPProbe, tcp bool) *wire.TCPProbe {
	if p == nil || !tcp {
		return nil
	}
	return &wire.TCPProbe{Send: p.Send, ExpectMode: p.ExpectMode, ExpectValue: p.ExpectValue,
		ReadTimeoutSeconds: p.ReadTimeoutSeconds, MaxResponseBytes: p.MaxResponseBytes}
}
