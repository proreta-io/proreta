package incidents

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// PostmortemTemplateVersion is the version of PostmortemTemplate.
const PostmortemTemplateVersion = 1

// PostmortemTemplate is the built-in blameless template: it names roles and systems, not people.
const PostmortemTemplate = `# Postmortem

## Summary
What happened, in two or three sentences.

## Impact
Who and what was affected, for how long, and how badly.

## Timeline
All times in UTC. Detection, escalation, mitigation, resolution.

## Detection
How the problem was noticed, and how it could be noticed sooner.

## Root cause and contributing factors
Describe systems and decisions, not people.

## What went well

## What went badly

## Where we got lucky

## Action items
Each one is a follow-up of the incident with an owner and a due date.
`

// Postmortem is the review of an incident. BodyMD is internal; PublicBodyMD is written on purpose
// for the status page and is never a filtered copy of the internal text.
type Postmortem struct {
	ID              uuid.UUID
	IncidentID      uuid.UUID
	Status          string
	BodyMD          string
	PublicBodyMD    string
	TemplateVersion int
	PublishedAt     *time.Time
	CreatedBy       *uuid.UUID
	UpdatedBy       *uuid.UUID
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Version         int
}

// GetPostmortem returns the postmortem of an incident; ErrNotFound when none was written yet.
func (m *Manager) GetPostmortem(ctx context.Context, a Actor, incidentID uuid.UUID) (Postmortem, error) {
	var out Postmortem
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		cur, err := m.load(ctx, q, a, incidentID, false)
		if err != nil {
			return err
		}
		if !a.can(cur, "postmortem.read") {
			return authz.ErrProjectForbidden
		}
		out, err = getPostmortem(ctx, q, a.TenantID, incidentID, false)
		return err
	})
	return out, err
}

// PostmortemInput writes the bodies. Version is the version read (0 when creating).
type PostmortemInput struct {
	Version      int
	BodyMD       string
	PublicBodyMD string
}

// PutPostmortem creates the postmortem (a draft) or changes its bodies. Bodies change only in
// draft and in_review: an approved or published one is taken back to draft first.
func (m *Manager) PutPostmortem(ctx context.Context, a Actor, incidentID uuid.UUID, in PostmortemInput) (Postmortem, error) {
	verr := &validation.Error{}
	if err := validateMarkdown(in.BodyMD); err != nil {
		verr.Add("bodyMd", err.Error())
	}
	if err := validateMarkdown(in.PublicBodyMD); err != nil {
		verr.Add("publicBodyMd", err.Error())
	}
	if err := verr.Err(); err != nil {
		return Postmortem{}, err
	}
	var out Postmortem
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := m.loadFor(ctx, q, a, incidentID, "postmortem.write"); err != nil {
			return err
		}
		cur, err := getPostmortem(ctx, q, a.TenantID, incidentID, true)
		user := a.UserID
		switch {
		case errors.Is(err, ErrNotFound):
			if in.Version != 0 {
				return conflict(0)
			}
			if err := q.InsertPostmortem(ctx, incidentsdb.InsertPostmortemParams{ID: uuidv7.New(), TenantID: a.TenantID, IncidentID: incidentID,
				BodyMd: in.BodyMD, PublicBodyMd: in.PublicBodyMD, TemplateVersion: PostmortemTemplateVersion, CreatedBy: &user}); err != nil {
				return fmt.Errorf("incidents: postmortem: %w", err)
			}
		case err != nil:
			return err
		default:
			if in.Version != cur.Version {
				return conflict(cur.Version)
			}
			if cur.Status != PostmortemDraft && cur.Status != PostmortemInReview {
				return fmt.Errorf("%w: an %s postmortem is taken back to draft before it is edited", ErrPostmortemRule, cur.Status)
			}
			if err := q.UpdatePostmortemBody(ctx, incidentsdb.UpdatePostmortemBodyParams{BodyMd: in.BodyMD, PublicBodyMd: in.PublicBodyMD,
				UpdatedBy: &user, TenantID: a.TenantID, IncidentID: incidentID}); err != nil {
				return fmt.Errorf("incidents: postmortem: %w", err)
			}
		}
		if err := m.audit(ctx, tx, a, "incident.postmortem_saved", "incident", incidentID, nil); err != nil {
			return err
		}
		out, err = getPostmortem(ctx, q, a.TenantID, incidentID, false)
		return err
	})
	return out, err
}

// SetPostmortemStatus moves a postmortem (see postmortemMove). Approving and publishing need a
// resolved incident; publishing needs a public text and the incident on at least one status page,
// because published means public.
func (m *Manager) SetPostmortemStatus(ctx context.Context, a Actor, incidentID uuid.UUID, status string, version int) (Postmortem, error) {
	var out Postmortem
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		inc, err := m.loadFor(ctx, q, a, incidentID, "postmortem.write")
		if err != nil {
			return err
		}
		cur, err := getPostmortem(ctx, q, a.TenantID, incidentID, true)
		if err != nil {
			return err
		}
		if version != cur.Version {
			return conflict(cur.Version)
		}
		needsPublish, err := postmortemMove(cur.Status, status)
		if err != nil {
			return err
		}
		if needsPublish && !a.can(inc, "postmortem.publish") {
			return authz.ErrProjectForbidden
		}
		if (status == PostmortemApproved || status == PostmortemPublished) && inc.Status != StatusResolved {
			return fmt.Errorf("%w: the incident is not resolved", ErrPostmortemRule)
		}
		var published *time.Time
		if status == PostmortemPublished {
			if cur.PublicBodyMD == "" {
				return fmt.Errorf("%w: the public text is empty", ErrPostmortemRule)
			}
			n, err := q.CountIncidentPages(ctx, incidentsdb.CountIncidentPagesParams{TenantID: a.TenantID, IncidentID: incidentID})
			if err != nil {
				return fmt.Errorf("incidents: pages: %w", err)
			}
			if n == 0 {
				return fmt.Errorf("%w: the incident is on no status page", ErrPostmortemRule)
			}
			now := m.now()
			published = &now
		}
		user := a.UserID
		if err := q.UpdatePostmortemStatus(ctx, incidentsdb.UpdatePostmortemStatusParams{Status: status, PublishedAt: published, UpdatedBy: &user,
			TenantID: a.TenantID, IncidentID: incidentID}); err != nil {
			return fmt.Errorf("incidents: postmortem status: %w", err)
		}
		kind, action := "postmortem_status_changed", "incident.postmortem_status_changed"
		if status == PostmortemPublished {
			kind, action = "postmortem_published", "incident.postmortem_published"
		}
		data := map[string]any{"from": cur.Status, "to": status}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: kind, Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, action, "incident", incidentID, data); err != nil {
			return err
		}
		if err := m.refreshPages(ctx, q, tx, a, incidentID); err != nil {
			return err
		}
		out, err = getPostmortem(ctx, q, a.TenantID, incidentID, false)
		return err
	})
	return out, err
}

func getPostmortem(ctx context.Context, q *incidentsdb.Queries, tenantID, incidentID uuid.UUID, lock bool) (Postmortem, error) {
	var r incidentsdb.GetPostmortemRow
	var err error
	if lock {
		var l incidentsdb.LockPostmortemRow
		l, err = q.LockPostmortem(ctx, incidentsdb.LockPostmortemParams{TenantID: tenantID, IncidentID: incidentID})
		r = incidentsdb.GetPostmortemRow(l)
	} else {
		r, err = q.GetPostmortem(ctx, incidentsdb.GetPostmortemParams{TenantID: tenantID, IncidentID: incidentID})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return Postmortem{}, ErrNotFound
	}
	if err != nil {
		return Postmortem{}, fmt.Errorf("incidents: postmortem: %w", err)
	}
	return Postmortem{ID: r.ID, IncidentID: incidentID, Status: r.Status, BodyMD: r.BodyMd, PublicBodyMD: r.PublicBodyMd,
		TemplateVersion: int(r.TemplateVersion), PublishedAt: r.PublishedAt, CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: int(r.Version)}, nil
}

// IncidentTemplate is the built-in text a new incident's summary starts from, unless the
// organization set its own.
const IncidentTemplate = `## What happened

Two or three sentences: what broke and what people noticed.

## Impact

* Services and users affected:
* Figures (error rate, latency, failed bookings or payments):
* Links to dashboards or screenshots:

## Detection

* How it was found (alert, status check, a user, the team):
* Who noticed it, and when:

## Timeline (UTC)

Add a line as things happen.

* HH:MM Detected
* HH:MM Investigation started
* HH:MM Mitigation applied
* HH:MM Service restored

## Mitigation

What was done to stop the impact.

## Root cause

Fill in once things are stable. Write "under investigation" if it is not known yet.

## Action items

Concrete follow-ups with an owner. Add them as follow-ups of this incident.

## Before closing

* Severity is set
* Timeline is filled in
* Root cause is described, or explicitly unknown
* Action items are created
* A postmortem is written, or it is decided that none is needed
`

// FindingTemplate is the built-in text a new security finding's description starts from, unless the
// organization set its own.
const FindingTemplate = `## Summary

What the weakness is and where it is, in two or three sentences.

## Root cause

The code, configuration or design that causes it.

## Impact

What an attacker gains, who is affected, and what is needed to exploit it (access, privileges).

## Reproduction

Steps or a request that shows it, and what to expect.

## Severity

Why this severity (what is exposed, how easy it is, what is already in place).

## Recommended fix

1. The fix for the root cause.
2. Related places to check with the same fix.

## Status and next steps

* [ ] What is confirmed and what is not yet
* [ ] What is needed before the next step
`
