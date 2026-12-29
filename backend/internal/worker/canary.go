package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/proreta-io/proreta/backend/internal/checks"
)

const (
	// CanaryTimeout bounds one probe of all canaries. A check waits for at most two probes, so a check
	// (10 s), the wait (6 s) and the write (10 s) stay below the 30 s lease.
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

	mu      sync.Mutex
	last    *canaryProbe
	offline bool // the last known state, so that a change is logged once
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

// Offline reports whether the result of a check that began at since must be dropped, because the
// check failed on the network and no canary answers. A nil Canary never drops a result. When ctx
// ends the answer has no meaning.
func (c *Canary) Offline(ctx context.Context, since time.Time, res checks.Result) bool {
	if c == nil {
		return false
	}
	if res.OK || res.StatusCode != 0 {
		c.setOffline(false)
		return false
	}
	// The other kinds are no sign of a dead network: blocked_address and bad_port come from our own
	// guard, redirect and all content kinds need an answer of the target, no_response needs a TCP
	// connection, and other is not known to be a network failure.
	switch res.ErrorKind {
	case checks.KindDNS, checks.KindConnect, checks.KindTLS, checks.KindTimeout:
		return !c.works(ctx, since)
	}
	return false
}

// works returns the answer of a probe that started at or after since, so an answer from before an
// outage never counts. It joins such a probe or, when none is running, runs one itself: no goroutine
// outlives the callers.
func (c *Canary) works(ctx context.Context, since time.Time) bool {
	for {
		c.mu.Lock()
		p := c.last
		usable := p != nil && !p.started.Before(since)
		mine := !usable && (p == nil || p.finished())
		if mine {
			p = &canaryProbe{started: time.Now(), done: make(chan struct{})}
			c.last = p
		}
		c.mu.Unlock()
		if mine {
			p.works = c.probe(ctx)
			if ctx.Err() == nil {
				c.setOffline(!p.works)
			}
			close(p.done)
			return p.works
		}
		select {
		case <-p.done:
		case <-ctx.Done():
			return false
		}
		if usable {
			return p.works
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
			res := c.prober.Probe(ctx, checks.Request{URL: u, Timeout: CanaryTimeout})
			answers <- res.StatusCode != 0 || res.ErrorKind == checks.KindRedirect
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
