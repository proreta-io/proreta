package worker

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/proreta-io/proreta/backend/internal/checks"
)

const (
	// CanaryTimeout bounds one probe of all canaries. A check waits for at most two probes, so a check
	// (10 s) and the wait (6 s) leave 14 s of the 30 s lease for the write (10 s). A result that also
	// waits for a slow earlier flush (10 s) can miss the lease: it is discarded as stale and the check
	// runs again.
	CanaryTimeout = 3 * time.Second
	// OfflineDelay is how long a job waits before it is due again when its result was dropped because
	// the worker is offline.
	OfflineDelay = 10 * time.Second
)

// Canary tells a target that is down from a worker that has no network: it asks a few hosts that
// are known to be up. All checks that wait at the same time share one probe.
type Canary struct {
	urls   []string
	prober checks.Prober
	log    *slog.Logger

	mu   sync.Mutex
	last *canaryProbe
	// offlineAt is the start of the last probe without an answer.
	offlineAt time.Time
	offline   bool // the last known state, so that a change is logged once
}

// canaryProbe is one probe of all canaries. works is valid once done is closed.
type canaryProbe struct {
	started time.Time
	done    chan struct{}
	works   bool
}

// NewCanary returns a Canary for urls. The prober must use the same guarded client as the checks.
func NewCanary(urls []string, prober checks.Prober, log *slog.Logger) *Canary {
	return &Canary{urls: urls, prober: prober, log: log}
}

// Offline reports whether the result of a check that ran from began to ended must be dropped, because
// the check failed on the network while no canary answered. A nil Canary never drops a result. When
// ctx ends the answer has no meaning.
func (c *Canary) Offline(ctx context.Context, began, ended time.Time, res checks.Result) bool {
	if c == nil {
		return false
	}
	if res.OK || res.StatusCode != 0 {
		c.setOffline(false)
		return false
	}
	// The other kinds are no sign of a dead network: blocked_address and bad_port come from our own
	// guard, redirect and all content kinds need an answer of the target. A firewall on our side that
	// accepts connections and then resets or ignores them gives other or no_response.
	switch res.ErrorKind {
	case checks.KindDNS, checks.KindConnect, checks.KindTLS, checks.KindTimeout, checks.KindNoResponse, checks.KindOther:
		return !c.works(ctx, began, ended)
	}
	return false
}

// works reports whether the network worked for a check that ran from began to ended. A probe without
// an answer that started during the check or later proves an outage. A probe with an answer counts
// only when it started after the check: the network can die during the check. Without such a probe
// the caller waits for the running one or runs one itself, so no goroutine outlives the callers.
func (c *Canary) works(ctx context.Context, began, ended time.Time) bool {
	good := func(p *canaryProbe) bool { return p.works && !p.started.Before(ended) }
	for {
		c.mu.Lock()
		if !c.offlineAt.Before(began) {
			c.mu.Unlock()
			return false
		}
		p := c.last
		mine := p == nil || p.finished()
		if mine {
			if p != nil && good(p) {
				c.mu.Unlock()
				return true
			}
			p = &canaryProbe{started: time.Now(), done: make(chan struct{})}
			c.last = p
		}
		c.mu.Unlock()
		if mine {
			p.works = c.probe(ctx)
			if ctx.Err() == nil {
				if !p.works {
					c.mu.Lock()
					c.offlineAt = p.started
					c.mu.Unlock()
				}
				c.setOffline(!p.works)
			}
			close(p.done)
		}
		select {
		case <-p.done:
		case <-ctx.Done():
		}
		if ctx.Err() != nil {
			return false
		}
		// This probe, not c.last: a newer one can run by now.
		if good(p) {
			return true
		}
	}
}

func (p *canaryProbe) finished() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// probe asks all canaries at the same time. The first HTTP answer, whatever its status, ends it.
func (c *Canary) probe(ctx context.Context) bool {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	answers := make(chan bool, len(c.urls))
	for _, u := range c.urls {
		go func() {
			answered := false
			defer func() {
				if r := recover(); r != nil {
					// Like a check: the panic value can contain the URL, so only its type is logged.
					c.log.Error("canary prober panicked", "panic_type", fmt.Sprintf("%T", r))
				}
				answers <- answered
			}()
			res := c.prober.Probe(ctx, checks.Request{URL: u, Timeout: CanaryTimeout})
			answered = res.StatusCode != 0 || res.ErrorKind == checks.KindRedirect
		}()
	}
	works := false
	for range c.urls {
		if <-answers {
			works = true
			cancel()
		}
	}
	return works
}

func (c *Canary) setOffline(offline bool) {
	c.mu.Lock()
	changed := c.offline != offline
	c.offline = offline
	c.mu.Unlock()
	switch {
	case !changed:
	case offline:
		c.log.Warn("the worker has no network: no canary answers, network failures of checks are dropped")
	default:
		c.log.Info("the worker has its network back")
	}
}
