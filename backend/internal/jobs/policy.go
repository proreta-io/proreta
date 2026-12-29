package jobs

import (
	"errors"
	"math/rand/v2"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/notify"
)

// MaxAttempts is how many sends a delivery gets before it is marked failed.
const MaxAttempts = 5

// retryDelays is the backoff after the n-th failed attempt (index n-1); the last value repeats.
var retryDelays = []time.Duration{time.Second, 5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute}

// Backoff returns the delay before the next attempt after attempts failed attempts (>= 1).
func Backoff(attempts int) time.Duration {
	return retryDelays[min(max(attempts, 1), len(retryDelays))-1]
}

// Delivery statuses passed to finish_delivery.
const (
	statusSent    = "sent"
	statusFailed  = "failed"
	statusPending = "pending"
	// statusThrottled is a 429: retried without using up an attempt (finish_delivery bounds it by age).
	statusThrottled = "throttled"
)

// throttledMax is how long finish_delivery retries a throttled delivery: the next reminder follows a
// failed one, any other message is the only one of its kind.
func throttledMax(kind string) time.Duration {
	if kind == notify.DeliveryReminder {
		return time.Hour
	}
	return 24 * time.Hour
}

// outcome is what to record for one attempt.
type outcome struct {
	status string
	// errKind is stored in last_error; never a raw error text.
	errKind string
	retryAt time.Time
	// failChannel marks the channel failed: the webhook or the bot token was revoked, the stored URL
	// is invalid, or the Telegram chat is closed to the bot,
	// so every later delivery to it would fail the same way.
	failChannel bool
}

// jitter returns a value in [0, 1); tests replace it.
var jitter = rand.Float64

// decide maps a send result to what finish_delivery records. attempts is the number of earlier
// attempts (the claimed row's value); this attempt is attempts+1.
func decide(attempts int, sendErr error, now time.Time) outcome {
	if sendErr == nil {
		return outcome{status: statusSent}
	}
	var se *notify.SendError
	if !errors.As(sendErr, &se) {
		se = &notify.SendError{Kind: notify.KindOther}
	}
	kind := se.Kind
	if se.Status != 0 && se.Kind == notify.KindHTTPStatus {
		kind = se.Kind + " " + strconv.Itoa(se.Status)
	}
	if se.Permanent {
		fail := false
		switch se.Kind {
		case notify.KindNotFound, notify.KindInvalidURL, notify.KindBadToken, notify.KindChatNotFound, notify.KindBotBlocked:
			fail = true
		}
		return outcome{status: statusFailed, errKind: kind, failChannel: fail}
	}
	if se.Kind == notify.KindRateLimited {
		// 30 s (without a Retry-After; the row keeps no throttle count, and one second would mean
		// thousands of calls in the time a throttled row may live) to 10 min, plus up to 25% so
		// replicas that were throttled together do not return together.
		d := se.RetryAfter
		if d <= 0 {
			d = Backoff(3)
		}
		d = min(max(d, Backoff(1)), Backoff(MaxAttempts))
		d += time.Duration(jitter() * float64(d) / 4)
		return outcome{status: statusThrottled, errKind: kind, retryAt: now.Add(d)}
	}
	done := attempts + 1
	if done >= MaxAttempts {
		return outcome{status: statusFailed, errKind: kind}
	}
	return outcome{status: statusPending, errKind: kind, retryAt: now.Add(max(Backoff(done), se.RetryAfter))}
}

// channelLimiter spaces messages to one channel at least interval apart (per jobs process).
// reserve books the next free slot and returns how long the caller must wait for it.
type channelLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     map[uuid.UUID]time.Time
}

func newChannelLimiter(interval time.Duration) *channelLimiter {
	return &channelLimiter{interval: interval, next: map[uuid.UUID]time.Time{}}
}

func (l *channelLimiter) reserve(channel uuid.UUID, now time.Time) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	slot := l.next[channel]
	if slot.Before(now) {
		slot = now
	}
	l.next[channel] = slot.Add(l.interval)
	if len(l.next) > 1024 {
		for ch, t := range l.next {
			if !t.After(now) {
				delete(l.next, ch)
			}
		}
	}
	return slot.Sub(now)
}
