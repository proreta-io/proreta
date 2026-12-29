package pages

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
)

const (
	// MaxAttempts messages go out, RepeatAfter apart. RepeatAfter after the last one the page ends.
	MaxAttempts = 3
	RepeatAfter = 2 * time.Minute
	// firstWithin and allWithin end a page whose messages do not leave.
	firstWithin = 5 * time.Minute
	allWithin   = 10 * time.Minute
	// retryAfter is the pause after a message that did not leave.
	retryAfter = 15 * time.Second
	// reportWithin is how long the caller is tried.
	reportWithin = time.Hour
)

// Why a page failed, or ended without the person.
const (
	DetailNoBot                = "no_bot"
	DetailNotLinked            = "not_linked"
	DetailNotMember            = "not_member"
	DetailInactive             = "organization_inactive"
	DetailNotSent              = "not_sent"
	DetailIncidentAcknowledged = "incident_acknowledged"
	DetailIncidentResolved     = "incident_resolved"
	DetailIncidentRestricted   = "incident_restricted"
)

// Claim is the right of one jobs process to work on a page until its lease ends.
type Claim struct{ TenantID, ID, Token uuid.UUID }

// ClaimDue claims up to n pages that need a message, a new state or a report.
func ClaimDue(ctx context.Context, pool *db.Pool, n int) ([]Claim, error) {
	var out []Claim
	err := db.WithTx(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant_id, id, claim_token FROM claim_pages($1)`, n)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (c Claim, err error) {
			err = r.Scan(&c.TenantID, &c.ID, &c.Token)
			return c, err
		})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("pages: claim: %w", err)
	}
	return out, nil
}

// Contact is how the bot reaches a person; ChatID is 0 when it must not write to them.
type Contact struct {
	Name   string
	Member bool
	ChatID int64
}

func contact(ctx context.Context, tx pgx.Tx, user uuid.UUID, botID int64) (Contact, error) {
	var c Contact
	var chat, bot *int64
	err := tx.QueryRow(ctx, `SELECT name, member, chat_id, bot_id FROM page_contact($1)`, user).Scan(&c.Name, &c.Member, &chat, &bot)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) { // no row: not a person of this organization
		return Contact{}, fmt.Errorf("pages: contact: %w", err)
	}
	c.Name = notify.PersonName(c.Name)
	if chat != nil && bot != nil && *bot == botID {
		c.ChatID = *chat
	}
	return c, nil
}

// Work is what is to do for a claimed page now.
type Work struct {
	Page
	Reason       string
	Organization string
	Attempts     int
	Person       Contact
	// Caller is empty for an automatic page.
	Caller Contact
	// Down is what the next message of an automatic page shows.
	Down []Down
	// Send: the next message to Person is due.
	Send bool
	// Report: Caller does not know State. GiveUp: it is too late to tell them.
	Report, GiveUp bool
}

// ErrClaimLost: the lease ended and another process has the page.
var ErrClaimLost = errors.New("pages: claim lost")

// Next brings a claimed page to its state of this moment and returns what to do. botID is the bot of
// the installation, 0 for none. tx is a tenant transaction.
func Next(ctx context.Context, tx pgx.Tx, c Claim, botID int64) (Work, error) {
	var w Work
	var person uuid.UUID
	var caller *uuid.UUID
	var automatic, acknowledged, resolved, restricted, live, due bool
	var reported string
	var age, untold float64
	err := tx.QueryRow(ctx, `SELECT p.id, p.incident_id, p.state, coalesce(p.detail, ''), p.reason, p.attempts, p.person_id, p.caller_id, p.reported_state, t.name,
			CASE WHEN m.id IS NOT NULL THEN m.acknowledged_at IS NOT NULL AND (NOT p.incident_acknowledged OR m.acknowledged_at > p.created_at) ELSE i.acknowledged_at IS NOT NULL AND NOT p.incident_acknowledged END,
			CASE WHEN m.id IS NOT NULL THEN m.resolved_at IS NOT NULL ELSE i.resolved_at IS NOT NULL END,
			i.visibility <> $4 OR i.source = $5 OR coalesce(m.visibility <> $4 OR m.source = $5, false), t.status = 'active', p.origin = 'automatic', p.next_at <= now(), extract(epoch FROM now() - p.created_at)::float8, extract(epoch FROM now() - coalesce(p.ended_at, p.created_at))::float8
		FROM pages p JOIN incidents i ON i.tenant_id = p.tenant_id AND i.id = p.incident_id
			LEFT JOIN incidents m ON m.tenant_id = i.tenant_id AND m.id = i.merged_into_id JOIN tenants t ON t.id = p.tenant_id
		WHERE p.tenant_id = $1 AND p.id = $2 AND p.claim_token = $3 FOR UPDATE OF p`, c.TenantID, c.ID, c.Token, incidents.VisibilityTenant, incidents.SourceSecurity).
		Scan(&w.ID, &w.IncidentID, &w.State, &w.Detail, &w.Reason, &w.Attempts, &person, &caller, &reported, &w.Organization, &acknowledged, &resolved, &restricted, &live, &automatic, &due, &age, &untold)
	if errors.Is(err, pgx.ErrNoRows) {
		return Work{}, ErrClaimLost
	}
	if err != nil {
		return Work{}, fmt.Errorf("pages: load: %w", err)
	}
	if w.Person, err = contact(ctx, tx, person, botID); err != nil {
		return Work{}, err
	}
	if caller != nil {
		if w.Caller, err = contact(ctx, tx, *caller, botID); err != nil {
			return Work{}, err
		}
	}
	if automatic {
		if err := tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM page_open_incidents WHERE tenant_id = $1 AND page_id = $2),
			EXISTS (SELECT 1 FROM page_incidents l JOIN incidents i ON i.tenant_id = l.tenant_id AND i.id = l.incident_id LEFT JOIN incidents m ON m.tenant_id = i.tenant_id AND m.id = i.merged_into_id
				WHERE l.tenant_id = $1 AND l.page_id = $2 AND (CASE WHEN m.id IS NOT NULL THEN m.acknowledged_at ELSE i.acknowledged_at END) IS NOT NULL)`,
			c.TenantID, c.ID).Scan(&resolved, &acknowledged); err != nil {
			return Work{}, fmt.Errorf("pages: open incidents: %w", err)
		}
		acknowledged = acknowledged && resolved
		// Its messages show only monitors, never the incident that one of theirs was merged into.
		restricted = false
	}
	w.PersonName = w.Person.Name
	old := time.Duration(age * float64(time.Second))
	if automatic {
		// No caller hears that the messages did not leave, so they are tried as long as something is down.
		// shortcut: the person stays the one of the start, also after an outage of hours; calculate it
		// again before the first message when that matters.
		old = 0
	}
	if w.State == StateWaiting || w.State == StateActive {
		state, detail := w.State, ""
		switch {
		case acknowledged:
			state, detail = StateAcknowledged, DetailIncidentAcknowledged
		case resolved:
			state, detail = StateCancelled, DetailIncidentResolved
		case restricted: // the bot does not deal with such an incident, and the person may not see it any more
			state, detail = StateCancelled, DetailIncidentRestricted
		case !live:
			state, detail = StateFailed, DetailInactive
		case !due:
		case w.State == StateActive && (w.Attempts >= MaxAttempts || old > allWithin):
			state = StateNoAnswer
		case botID == 0:
			state, detail = StateFailed, DetailNoBot
		case !w.Person.Member:
			state, detail = StateFailed, DetailNotMember
		case w.Person.ChatID == 0:
			state, detail = StateFailed, DetailNotLinked
		case w.State == StateWaiting && old > firstWithin:
			state, detail = StateFailed, DetailNotSent
		default:
			w.Send = true
		}
		if state != w.State {
			w.State, w.Detail = state, detail
			if err := end(ctx, tx, c.TenantID, w.Page, nil); err != nil {
				return Work{}, err
			}
		}
	}
	if w.Send && automatic {
		if w.Down, err = down(ctx, tx, c.TenantID, c.ID); err != nil {
			return Work{}, err
		}
		if w.Attempts == MaxAttempts-1 {
			// The last message takes nothing new: that would be its only one. It gets a page of its own.
			w.Down = slices.DeleteFunc(w.Down, func(d Down) bool { return d.New })
		}
		w.Send = len(w.Down) > 0 // over since the check above: the next claim ends the page
	}
	w.Report, w.GiveUp = caller != nil && w.State != reported, untold > reportWithin.Seconds()
	return w, nil
}

// Sent records a message to the person, and puts the new incidents it showed on the list of the page.
func Sent(ctx context.Context, tx pgx.Tx, c Claim, w Work) error {
	if err := update(ctx, tx, c, `attempts = attempts + 1, next_at = now() + make_interval(secs => $4),
		state = CASE state WHEN 'waiting' THEN 'active' ELSE state END`, RepeatAfter.Seconds()); err != nil {
		return err
	}
	var added []uuid.UUID
	for _, d := range w.Down {
		if d.New {
			added = append(added, d.IncidentID)
		}
	}
	if len(added) == 0 {
		return nil
	}
	// An answer that came during the send did not see them: they keep their own plan.
	var person uuid.UUID
	err := tx.QueryRow(ctx, `SELECT person_id FROM pages WHERE tenant_id = $1 AND id = $2 AND state = 'active'`, c.TenantID, c.ID).Scan(&person)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("pages: load: %w", err)
	}
	// /page may have started about one of them during the send. The lock comes first, as /page takes it.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM incidents WHERE tenant_id = $1 AND id = ANY($2) ORDER BY id FOR UPDATE`, c.TenantID, added); err != nil {
		return fmt.Errorf("pages: lock new: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT u.id FROM unnest($2::uuid[]) AS u(id) WHERE NOT EXISTS (SELECT 1 FROM pages r
		WHERE r.tenant_id = $1 AND r.incident_id = u.id AND r.origin = 'manual' AND r.state IN ('waiting', 'active'))`, c.TenantID, added)
	if err != nil {
		return fmt.Errorf("pages: new: %w", err)
	}
	if added, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
		return fmt.Errorf("pages: new: %w", err)
	}
	return join(ctx, tx, c.TenantID, c.ID, &person, added)
}

// NotSent records a message that did not leave. blocked is the reason when no message can reach the
// person: the page fails. Otherwise it is tried again after wait.
func NotSent(ctx context.Context, tx pgx.Tx, c Claim, w Work, blocked string, wait time.Duration) error {
	if blocked == "" {
		return update(ctx, tx, c, `next_at = now() + make_interval(secs => $4)`, min(max(wait, retryAfter), firstWithin).Seconds())
	}
	var running bool
	err := tx.QueryRow(ctx, `SELECT state IN ('waiting', 'active') FROM pages WHERE tenant_id = $1 AND id = $2 AND claim_token = $3 FOR UPDATE`, c.TenantID, c.ID, c.Token).Scan(&running)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrClaimLost
	}
	if err != nil {
		return fmt.Errorf("pages: load: %w", err)
	}
	if !running {
		return nil // answered meanwhile
	}
	w.State, w.Detail = StateFailed, blocked
	return end(ctx, tx, c.TenantID, w.Page, nil)
}

// Release ends the claim. told is the state the caller knows now; empty: nothing new was told, and
// the report is tried again after wait.
func Release(ctx context.Context, tx pgx.Tx, c Claim, told string, wait time.Duration) error {
	return update(ctx, tx, c, `claim_token = NULL, lease_until = NULL, reported_state = COALESCE(NULLIF($5, ''), reported_state),
		report_at = CASE WHEN $5 = '' THEN greatest(report_at, now() + make_interval(secs => $4)) ELSE now() END`, wait.Seconds(), told)
}

func update(ctx context.Context, tx pgx.Tx, c Claim, set string, args ...any) error {
	tag, err := tx.Exec(ctx, `UPDATE pages SET `+set+` WHERE tenant_id = $1 AND id = $2 AND claim_token = $3`, append([]any{c.TenantID, c.ID, c.Token}, args...)...)
	if err != nil {
		return fmt.Errorf("pages: update: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrClaimLost
	}
	return nil
}

// RetryReport is the pause after a report that did not leave.
func RetryReport(wait time.Duration) time.Duration { return min(max(wait, retryAfter), firstWithin) }
