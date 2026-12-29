package worker

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/proreta-io/proreta/backend/internal/checks"
)

// proberFunc answers a canary by its URL.
type proberFunc func(ctx context.Context, url string) checks.Result

func (f proberFunc) Probe(ctx context.Context, req checks.Request) checks.Result {
	return f(ctx, req.URL)
}

var (
	down     = checks.Result{ErrorKind: checks.KindConnect}
	canaries = []string{"https://a.example.com/", "https://b.example.com/"}
)

func newTestCanary(p proberFunc) (*Canary, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	return NewCanary(canaries, p, slog.New(slog.NewTextHandler(logs, nil))), logs
}

func TestCanaryAsksOnlyForNetworkFailures(t *testing.T) {
	var calls atomic.Int32
	c, _ := newTestCanary(func(context.Context, string) checks.Result { calls.Add(1); return down })
	for name, tc := range map[string]struct {
		res checks.Result
		ask bool
	}{
		"ok":                 {checks.Result{OK: true}, false},
		"dns":                {checks.Result{ErrorKind: checks.KindDNS}, true},
		"connect":            {checks.Result{ErrorKind: checks.KindConnect}, true},
		"tls":                {checks.Result{ErrorKind: checks.KindTLS}, true},
		"timeout":            {checks.Result{ErrorKind: checks.KindTimeout}, true},
		"timeout, body":      {checks.Result{ErrorKind: checks.KindTimeout, StatusCode: 200}, false},
		"unexpected status":  {checks.Result{ErrorKind: checks.KindUnexpectedStatus, StatusCode: 500}, false},
		"redirect":           {checks.Result{ErrorKind: checks.KindRedirect}, false},
		"blocked address":    {checks.Result{ErrorKind: checks.KindBlockedAddress}, false},
		"bad port":           {checks.Result{ErrorKind: checks.KindBadPort}, false},
		"tcp no response":    {checks.Result{ErrorKind: checks.KindNoResponse}, false},
		"tcp other response": {checks.Result{ErrorKind: checks.KindUnexpectedResponse}, false},
		"other":              {checks.Result{ErrorKind: checks.KindOther}, false},
	} {
		calls.Store(0)
		if got := c.Offline(context.Background(), time.Now(), tc.res); got != tc.ask || (calls.Load() > 0) != tc.ask {
			t.Errorf("%s: offline %v after %d calls, want asked %v", name, got, calls.Load(), tc.ask)
		}
	}
	if (*Canary)(nil).Offline(context.Background(), time.Now(), down) {
		t.Error("no canary dropped a result")
	}
}

func TestCanaryOneAnswerIsEnough(t *testing.T) {
	for name, answer := range map[string]checks.Result{
		"200":      {OK: true, StatusCode: 200},
		"503":      {ErrorKind: checks.KindUnexpectedStatus, StatusCode: 503},
		"redirect": {ErrorKind: checks.KindRedirect},
	} {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			c, _ := newTestCanary(func(ctx context.Context, url string) checks.Result {
				if url == canaries[1] {
					return answer
				}
				<-ctx.Done() // hangs until the first answer ends the probe
				return checks.Result{Cancelled: true}
			})
			if c.Offline(t.Context(), start, down) || time.Since(start) != 0 {
				t.Errorf("%s: offline, or waited %v", name, time.Since(start))
			}
		})
	}
}

// Checks that fail together share one probe; a check that began after the start of the running probe
// waits for the next one, which it shares too. An old answer never counts.
func TestCanarySharesProbesAndIgnoresOldAnswers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var probes atomic.Int32
		var online atomic.Bool
		online.Store(true)
		c, logs := newTestCanary(func(_ context.Context, url string) checks.Result {
			if url == canaries[0] {
				probes.Add(1)
			}
			works := online.Load()
			time.Sleep(time.Second)
			if works {
				return checks.Result{OK: true, StatusCode: 200}
			}
			return down
		})
		ask := func(n int, want bool) *sync.WaitGroup {
			var wg sync.WaitGroup
			since := time.Now()
			for range n {
				wg.Go(func() {
					if got := c.Offline(t.Context(), since, down); got != want {
						t.Errorf("offline %v, want %v", got, want)
					}
				})
			}
			synctest.Wait()
			return &wg
		}
		first := ask(100, false)
		time.Sleep(500 * time.Millisecond)
		// The network goes away while a probe with a good answer runs.
		online.Store(false)
		second := ask(100, true)
		first.Wait()
		second.Wait()
		if n := probes.Load(); n != 2 {
			t.Fatalf("%d probes for 200 checks, want 2", n)
		}
		// The bad answer is old too once the network is back.
		time.Sleep(time.Millisecond)
		online.Store(true)
		ask(1, false).Wait()
		// One line per change, not per check.
		if out := logs.String(); strings.Count(out, "level=WARN") != 1 || strings.Count(out, "level=INFO") != 1 {
			t.Fatalf("logs:\n%s", out)
		}
	})
}

// A check that gets an answer ends the offline state, so the next outage is logged again.
func TestCanaryLogsEveryOutage(t *testing.T) {
	c, logs := newTestCanary(func(context.Context, string) checks.Result { return down })
	for range 2 {
		c.Offline(context.Background(), time.Now(), down)
		c.Offline(context.Background(), time.Now(), checks.Result{OK: true})
	}
	if n := strings.Count(logs.String(), "level=WARN"); n != 2 {
		t.Fatalf("%d warnings:\n%s", n, logs)
	}
}

// synctest fails when a goroutine is still blocked at the end.
func TestCanaryStopsWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, logs := newTestCanary(func(ctx context.Context, _ string) checks.Result {
			<-ctx.Done()
			return checks.Result{Cancelled: true}
		})
		ctx, cancel := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		since := time.Now()
		for range 10 {
			wg.Go(func() { c.Offline(ctx, since, down) })
		}
		synctest.Wait()
		cancel()
		wg.Wait()
		if logs.Len() != 0 {
			t.Fatalf("a shutdown was logged as an outage:\n%s", logs)
		}
	})
}
