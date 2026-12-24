package telegram

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
)

const (
	// PollWait is how long Telegram holds a request for updates open.
	PollWait = 25 * time.Second
	// leaseTime outlasts the longest request (PollWait and its timeout) and one update after it, so
	// a second reader never starts while the first one still reads.
	leaseTime = 90 * time.Second
	// handleTimeout bounds one attempt to handle an update.
	handleTimeout = 30 * time.Second
	// idleWait is the pause without a bot or without the lease.
	idleWait = 10 * time.Second
	// failWait is the pause after a failure.
	failWait = 5 * time.Second
	// maxTries is how often an update is tried before it is skipped.
	maxTries = 3
)

// Reader reads the updates of the bot. Every api replica runs one; the lease lets one of them read.
type Reader struct {
	s  *Service
	id uuid.UUID
	// Wait pauses the loop; tests replace it.
	Wait func(ctx context.Context, d time.Duration)
}

// NewReader returns a Reader.
func (s *Service) NewReader() *Reader {
	return &Reader{s: s, id: uuidv7.New(), Wait: func(ctx context.Context, d time.Duration) {
		select {
		case <-ctx.Done():
		case <-time.After(d):
		}
	}}
}

// Run reads until ctx ends, then finishes the update in hand and gives the lease back.
func (r *Reader) Run(ctx context.Context) error {
	defer func() {
		bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), failWait)
		defer cancel()
		if err := r.s.Channels.ReleaseBot(bg, r.id); err != nil {
			r.s.Log.Warn("telegram lease not released; it expires", "error", err)
		}
	}()
	for ctx.Err() == nil {
		if d := r.Step(ctx); d > 0 {
			r.Wait(ctx, d)
		}
	}
	return nil
}

// Step makes one request for updates and handles them. It returns how long to pause.
//
// An update is handled first and confirmed after it, so a crash in between handles it again and never
// loses it.
func (r *Reader) Step(ctx context.Context) time.Duration {
	s := r.s
	lease, err := s.Channels.LeaseBot(ctx, r.id, leaseTime)
	if errors.Is(err, notify.ErrNoBot) {
		return idleWait
	}
	if err != nil {
		if ctx.Err() == nil {
			s.Log.ErrorContext(ctx, "telegram lease failed", "error", err)
		}
		return idleWait
	}
	raws, err := s.API.Updates(ctx, lease.Token, lease.Offset, PollWait)
	if ctx.Err() != nil {
		return 0
	}
	if err != nil {
		var se *notify.SendError
		kind, wait := notify.KindOther, failWait
		if errors.As(err, &se) {
			kind, wait = se.Kind, max(failWait, se.RetryAfter)
			if se.Permanent || se.Kind == notify.KindConflict {
				wait = max(wait, idleWait)
			}
		}
		s.Log.WarnContext(ctx, "telegram updates not read", "error_kind", kind)
		r.advance(ctx, lease, lease.Offset, kind)
		return min(wait, leaseTime)
	}
	// The bot may have been replaced, or the lease lost, while the request was open.
	if !r.advance(ctx, lease, lease.Offset, "") {
		return failWait
	}
	// The update in hand is finished also when the process stops.
	work := context.WithoutCancel(ctx)
	// shortcut: one update after the other, so a slow Telegram answer delays the next person by its
	// timeout; handle chats in parallel when an installation has that much traffic.
	for _, raw := range raws {
		if ctx.Err() != nil {
			return 0
		}
		id, u, err := parseUpdate(raw)
		if id == 0 {
			s.Log.WarnContext(ctx, "telegram update without an id ignored")
			continue
		}
		if err != nil {
			s.Log.WarnContext(ctx, "telegram update not understood; skipped", "update_id", id)
		} else if !r.try(work, lease, u) {
			return failWait
		}
		if !r.advance(work, lease, id+1, "") {
			return failWait
		}
	}
	return 0
}

// try handles an update up to maxTries times. False: stop, the lease or the database is gone, so
// the update stays unconfirmed.
func (r *Reader) try(ctx context.Context, lease notify.BotLease, u update) bool {
	if !r.s.admit(ctx, lease.Bot, u) {
		return true
	}
	for n := 1; ; n++ {
		err := func() error {
			ctx, cancel := context.WithTimeout(ctx, handleTimeout)
			defer cancel()
			return r.s.handle(ctx, lease.Bot, u)
		}()
		if err == nil {
			return true
		}
		// A database that is down fails here too: then the update is not counted as tried.
		if !r.advance(ctx, lease, u.ID, "") {
			return false
		}
		if n == maxTries {
			r.s.Log.ErrorContext(ctx, "telegram update failed; skipped", "update_id", u.ID, "error", err)
			r.s.apologize(ctx, lease.Bot, u)
			return true
		}
		r.s.Log.WarnContext(ctx, "telegram update failed; trying again", "update_id", u.ID, "error", err)
		r.Wait(ctx, time.Second)
	}
}

func (r *Reader) advance(ctx context.Context, lease notify.BotLease, offset int64, failure string) bool {
	ok, err := r.s.Channels.AdvanceBot(ctx, r.id, lease, offset, failure, leaseTime)
	if err != nil {
		if ctx.Err() == nil {
			r.s.Log.ErrorContext(ctx, "telegram offset not stored", "error", err)
		}
		return false
	}
	return ok
}
