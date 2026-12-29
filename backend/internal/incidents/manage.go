package incidents

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/audit"
	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Sources of an incident (incidents.source).
const (
	SourceMonitor  = "monitor"
	SourceSpecula  = "specula"
	SourceManual   = "manual"
	SourceSecurity = "security"
)

// Statuses of an incident. Automatic incidents are open, then resolved.
const (
	StatusOpen          = "open"
	StatusInvestigating = "investigating"
	StatusIdentified    = "identified"
	StatusMitigated     = "mitigated"
	StatusResolved      = "resolved"
)

// Visibility of an incident: everyone who sees its project, or (restricted) only its creator, its
// commander, the users on its access list and the organization owners.
const (
	VisibilityTenant     = "tenant"
	VisibilityRestricted = "restricted"
)

// Counters of incident numbers: restricted incidents (security source or restricted visibility
// when opened) count apart from the tenant-wide ones, so the visible numbers have no gaps.
const (
	NumberIncident   = "incident"
	NumberRestricted = "restricted"
)

// ReasonManual ends a manual or security incident resolved by a person.
const ReasonManual = "manual"

// Caps of one incident and of a list page.
const (
	MaxTitle   = 200
	MaxSummary = 100000
	// MaxFindingDescription is the Markdown write-up of a security finding.
	MaxFindingDescription = 100000
	MaxEventBody          = 20000
	// MaxEvents caps the notes, updates and evidence of an incident; lifecycle entries go on
	// to MaxTimeline, and acknowledging, resolving, unpublishing and redacting are never
	// refused. Entries of the monitor and its automatic pages do not count.
	MaxEvents        = 1000
	MaxTimeline      = 2000
	MaxFollowups     = 100
	MaxDeadlines     = 50
	MaxTags          = 20
	MaxAccess        = 100
	MaxPage          = 100
	MaxPostmortemLen = 200 * 1024
)

var (
	// ErrNotFound means no incident (or child) with that id exists that the actor may see.
	ErrNotFound = errors.New("incidents: not found")
	// ErrConflict means the incident changed since the caller read it (stale version).
	ErrConflict = errors.New("incidents: changed since it was read")
	// ErrAutomatic means the operation is not allowed on an incident opened by checks: its status
	// follows the checks, a person can only annotate it.
	ErrAutomatic = errors.New("incidents: an automatic incident follows its checks")
	// ErrResolved means the incident is resolved and its status no longer changes.
	ErrResolved = errors.New("incidents: incident is resolved")
	// ErrInvalidTransition means the requested status change is not allowed.
	ErrInvalidTransition = errors.New("incidents: status change not allowed")
	// ErrLimit means a per-incident cap is reached.
	ErrLimit = errors.New("incidents: limit reached")
	// ErrRestricted means the operation would make a restricted incident public: it is never
	// shown on a status page.
	ErrRestricted = errors.New("incidents: a restricted incident is never public")
	// ErrPostmortemRule means a postmortem rule refuses the change (see postmortems.go).
	ErrPostmortemRule = errors.New("incidents: postmortem rule")
)

// ConflictError is ErrConflict with the version the record has now, so a client can retry
// without reading it again.
type ConflictError struct{ Current int }

func (e *ConflictError) Error() string        { return ErrConflict.Error() }
func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

func conflict(current int) error { return &ConflictError{Current: current} }

// Actor is who performs an operation: one tenant, one user, and its roles.
type Actor struct {
	TenantID uuid.UUID
	UserID   uuid.UUID
	IP       netip.Addr
	Access   authz.Actor
	// APIToken: the request carries an API token instead of a session (metrics only).
	APIToken bool
}

// can reports whether the actor holds a project-scope permission for an incident. A Specula
// incident (no project) needs the permission through the organization role. An organization
// incident is readable by anyone who may read incidents somewhere, writable through an
// organization role or the incident access "work", and managed (published, access list) only
// through an organization role that holds the permission.
func (a Actor) can(in Incident, p authz.Permission) bool {
	switch {
	case in.ProjectID != nil:
		return a.Access.CanIn(*in.ProjectID, p)
	case !in.Organization():
		return a.Access.Holds(p)
	case in.OrgSecurity():
		switch p {
		case "incident.read", "postmortem.read":
			return a.orgSecurity()
		case "incident.manage", "postmortem.publish":
			return a.Access.Holds(p)
		}
		return a.Access.HoldsOrgSecurity(p)
	case p == "incident.read" || p == "postmortem.read":
		// A project role reads only the organization incidents that list its project.
		return a.Access.HoldsIncident(p) || in.listed
	case p == "incident.manage" || p == "postmortem.publish":
		return a.Access.Holds(p)
	}
	return a.Access.HoldsIncident(p)
}

// orgIncidents reports whether the actor may read organization incidents.
func (a Actor) orgIncidents() bool { return a.Access.HoldsIncident("incident.read") }

// orgSecurity reports whether the actor may read organization security findings and incidents,
// all of them whatever their visibility: an owner or maintainer, or a person with security access.
func (a Actor) orgSecurity() bool { return a.Access.HoldsOrgSecurity("security.read") }

// Manager handles manual and security incidents and everything people add to any incident. All
// reads of restricted rows go through it: nothing outside this module reads them.
type Manager struct {
	pool    *db.Pool
	now     func() time.Time
	metrics *Metrics
}

// NewManager returns a Manager.
func NewManager(pool *db.Pool) *Manager {
	return &Manager{pool: pool, now: func() time.Time { return time.Now().UTC() }}
}

// WithMetrics makes the manager count the incidents and findings it creates in mt.
func (m *Manager) WithMetrics(mt *Metrics) *Manager {
	m.metrics = mt
	return m
}

// Incident is one incident as a person sees it.
type Incident struct {
	ID     uuid.UUID
	Source string
	Status string
	// ProjectID is stored for manual and security incidents and is the monitor's current project
	// for a monitor incident; nil for a Specula incident (organization scope).
	ProjectID *uuid.UUID
	Number    *int
	// NumberKind is the counter the number comes from (NumberIncident or NumberRestricted).
	NumberKind      string
	Title           string
	PublicTitle     string
	Severity        string
	Summary         string
	CommanderUserID *uuid.UUID
	CreatedBy       *uuid.UUID
	StartedAt       time.Time
	DetectedAt      *time.Time
	AcknowledgedAt  *time.Time
	MitigatedAt     *time.Time
	ResolvedAt      *time.Time
	ResolveReason   string
	AwareAt         *time.Time
	Visibility      string
	// Reason is the error kind that opened an automatic incident.
	Reason    string
	MonitorID *uuid.UUID
	SpeculaID *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
	Version   int
	// ArchivedAt is set while a resolved incident is in the archive.
	ArchivedAt *time.Time
	// MergedIntoID is the incident this one was merged into; nil while it stands alone.
	MergedIntoID *uuid.UUID
	// Filled by Get only.
	MonitorIDs []uuid.UUID
	// AffectedProjectIDs are the projects an organization incident was linked to by hand.
	AffectedProjectIDs []uuid.UUID
	PageIDs            []uuid.UUID
	// ShownPageIDs and ExcludedPageIDs are, for an automatic incident, the pages that list its monitor and show it
	// or have it unpublished. PageIDs stays the pages a manual or security incident is published on.
	ShownPageIDs, ExcludedPageIDs []uuid.UUID
	// PageImpacts is what the incident does to the components and bars of each page it is on.
	PageImpacts map[uuid.UUID]string
	Tags        []string
	// PendingApprovals are the kinds of approval still asked for; Approvals (all of them) only on Get.
	PendingApprovals []string
	// PostmortemStatus is the state of its postmortem; empty while there is none.
	PostmortemStatus string
	Approvals        []Approval
	// Refs name what the incident is about, whatever the reader may see (filled by Get).
	Refs Refs
	// listed: an organization incident lists a project the actor reads incidents in (set by load).
	listed bool
}

// Refs are the names of the monitors, affected projects and published status pages of an incident.
type Refs struct {
	Monitors    []MonitorRef
	Projects    []NameRef
	StatusPages []NameRef
}

// MonitorRef is a linked monitor with its project.
type MonitorRef struct {
	ID          uuid.UUID
	Name        string
	ProjectID   uuid.UUID
	ProjectName string
}

// NameRef is an id with its name.
type NameRef struct {
	ID   uuid.UUID
	Name string
}

// Automatic reports whether checks opened the incident.
func (i Incident) Automatic() bool { return i.Source == SourceMonitor || i.Source == SourceSpecula }

type incidentRow = incidentsdb.GetIncidentRow

func fromRow(r incidentRow) Incident {
	in := Incident{
		ID: r.ID, Source: r.Source, Status: r.Status, Title: deref(r.Title), PublicTitle: deref(r.PublicTitle),
		Severity: deref(r.Severity), Summary: deref(r.Summary), CommanderUserID: r.CommanderUserID, CreatedBy: r.CreatedBy,
		StartedAt: r.StartedAt, DetectedAt: r.DetectedAt, AcknowledgedAt: r.AcknowledgedAt, MitigatedAt: r.MitigatedAt,
		ResolvedAt: r.ResolvedAt, ResolveReason: deref(r.ResolveReason), AwareAt: r.AwareAt, Visibility: r.Visibility,
		Reason: deref(r.Reason), MonitorID: r.MonitorID, SpeculaID: r.SpeculaID, CreatedAt: r.CreatedAt,
		UpdatedAt: r.UpdatedAt, Version: int(r.Version), ArchivedAt: r.ArchivedAt, MergedIntoID: r.MergedIntoID,
	}
	if !r.NoProject {
		p := r.ProjectID
		in.ProjectID = &p
	}
	if r.Number != nil {
		n := int(*r.Number)
		in.Number, in.NumberKind = &n, r.NumberKind
	}
	return in
}

// visible decides whether the actor may read an incident: it must hold incident.read where the
// incident lives, and a restricted incident additionally needs the actor to be its creator, its
// commander, on its access list or an organization owner. The list and stats queries apply the
// same rule in SQL.
func visible(a Actor, in Incident, hasAccess bool) bool {
	if !a.can(in, "incident.read") {
		return false
	}
	if in.Visibility != VisibilityRestricted {
		return true
	}
	return a.Access.Role == authz.Owner || in.OrgSecurity() || isUser(in.CreatedBy, a.UserID) || isUser(in.CommanderUserID, a.UserID) || hasAccess
}

func isUser(id *uuid.UUID, user uuid.UUID) bool { return id != nil && *id == user }

// load reads an incident the actor may see; lock takes the row lock first (for changes).
func (m *Manager) load(ctx context.Context, q *incidentsdb.Queries, a Actor, id uuid.UUID, lock bool) (Incident, error) {
	if lock {
		if _, err := q.LockIncident(ctx, incidentsdb.LockIncidentParams{TenantID: a.TenantID, ID: id}); errors.Is(err, pgx.ErrNoRows) {
			return Incident{}, ErrNotFound
		} else if err != nil {
			return Incident{}, fmt.Errorf("incidents: lock: %w", err)
		}
	}
	r, err := q.GetIncident(ctx, incidentsdb.GetIncidentParams{UserID: a.UserID, TenantID: a.TenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Incident{}, ErrNotFound
	}
	if err != nil {
		return Incident{}, fmt.Errorf("incidents: get: %w", err)
	}
	in := fromRow(r)
	if in.Organization() && !in.OrgSecurity() && !a.Access.HoldsIncident("incident.read") {
		if ids := a.Access.ScopeFor("incident.read").IDs; len(ids) > 0 {
			if in.listed, err = q.IncidentListsProjects(ctx, incidentsdb.IncidentListsProjectsParams{TenantID: a.TenantID, IncidentID: id, ProjectIds: ids}); err != nil {
				return Incident{}, fmt.Errorf("incidents: listed: %w", err)
			}
		}
	}
	if !visible(a, in, r.HasAccess) {
		return Incident{}, ErrNotFound
	}
	return in, nil
}

// loadFor loads an incident for a change that needs permission p.
func (m *Manager) loadFor(ctx context.Context, q *incidentsdb.Queries, a Actor, id uuid.UUID, p authz.Permission) (Incident, error) {
	in, err := m.load(ctx, q, a, id, true)
	if err != nil {
		return Incident{}, err
	}
	if !a.can(in, p) {
		return Incident{}, authz.ErrProjectForbidden
	}
	return in, nil
}

// tx runs fn in a tenant transaction of the actor.
func (m *Manager) tx(ctx context.Context, a Actor, fn func(q *incidentsdb.Queries, tx pgx.Tx) error) error {
	return db.WithTenantTx(ctx, m.pool, a.TenantID, func(tx pgx.Tx) error { return fn(incidentsdb.New(tx), tx) })
}

func (m *Manager) audit(ctx context.Context, tx pgx.Tx, a Actor, action, entity string, id uuid.UUID, meta map[string]any) error {
	user := a.UserID
	return audit.Record(ctx, tx, audit.Entry{TenantID: a.TenantID, ActorUserID: &user, Action: action,
		EntityType: entity, EntityID: id.String(), Metadata: meta, IP: a.IP})
}

// CreateInput opens a manual or security incident.
type CreateInput struct {
	ProjectID   uuid.UUID
	Source      string // SourceManual (default) or SourceSecurity
	Title       string
	PublicTitle string
	Severity    string
	Summary     string
	// Status is the starting status: investigating by default, never resolved.
	Status     string
	StartedAt  *time.Time
	DetectedAt *time.Time
	AwareAt    *time.Time
	// AcknowledgedAt and MitigatedAt record those moments for an incident entered afterwards; when
	// StartedAt is in the past and they are empty, they stay empty instead of showing now.
	AcknowledgedAt  *time.Time
	MitigatedAt     *time.Time
	CommanderUserID *uuid.UUID
	// Visibility defaults to restricted for a security incident and tenant otherwise.
	Visibility string
	MonitorIDs []uuid.UUID
	// ProjectIDs are the affected projects of an organization incident.
	ProjectIDs []uuid.UUID
	Tags       []string
	// Then runs in the transaction of the new incident; its error leaves no incident.
	Then func(ctx context.Context, tx pgx.Tx, in Incident) error
}

// Create opens a manual or security incident with the next number of its project.
func (m *Manager) Create(ctx context.Context, a Actor, in CreateInput) (Incident, error) {
	verr := &validation.Error{}
	in.Source = defaultTo(in.Source, SourceManual)
	in.Status = defaultTo(in.Status, StatusInvestigating)
	if in.Visibility == "" {
		in.Visibility = VisibilityTenant
		if in.Source == SourceSecurity {
			in.Visibility = VisibilityRestricted
		}
	}
	if in.Source != SourceManual && in.Source != SourceSecurity {
		verr.Add("source", "must be manual or security")
	}
	if in.Status == StatusResolved || !validStatus(in.Status) {
		verr.Add("status", "must be open, investigating, identified or mitigated")
	}
	validateDetails(verr, details{Title: in.Title, PublicTitle: in.PublicTitle, Severity: in.Severity, Summary: in.Summary, Visibility: in.Visibility}, true)
	tags, err := normalizeTags(in.Tags)
	if err != nil {
		verr.Add("tags", err.Error())
	}
	org := in.ProjectID == uuid.Nil
	if !org && len(in.ProjectIDs) > 0 {
		verr.Add("projectIds", "only an organization incident lists affected projects")
	}
	if err := verr.Err(); err != nil {
		return Incident{}, err
	}
	now := m.now()
	started := now
	if in.StartedAt != nil {
		started = in.StartedAt.UTC()
	}
	if in.Source == SourceSecurity && in.AwareAt == nil {
		in.AwareAt = &started
	}
	if in.MitigatedAt != nil && in.Status != StatusMitigated {
		verr.Add("mitigatedAt", "needs the status mitigated")
	}
	validateMilestones(verr, started, now, nil, in.AcknowledgedAt, in.MitigatedAt)
	if err := verr.Err(); err != nil {
		return Incident{}, err
	}
	var out Incident
	err = m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		var err error
		if out, err = m.createIn(ctx, q, tx, a, in, tags, started, now); err != nil || in.Then == nil {
			return err
		}
		return in.Then(ctx, tx, out)
	})
	if err == nil {
		m.metrics.createdBy(a, in.Source)
	}
	return out, err
}

// createIn opens the incident inside the caller's transaction (see Create).
func (m *Manager) createIn(ctx context.Context, q *incidentsdb.Queries, tx pgx.Tx, a Actor, in CreateInput, tags []string, started, now time.Time) (Incident, error) {
	verr := &validation.Error{}
	org := in.ProjectID == uuid.Nil
	var out Incident
	var err error
	var project *uuid.UUID
	if org {
		if in.Source == SourceSecurity && !a.Access.HoldsOrgSecurity("security.manage") ||
			in.Source != SourceSecurity && !a.Access.HoldsIncident("incident.create") {
			return Incident{}, authz.ErrProjectForbidden
		}
	} else {
		live, err := q.LiveProject(ctx, incidentsdb.LiveProjectParams{TenantID: a.TenantID, ID: in.ProjectID})
		if err != nil {
			return Incident{}, fmt.Errorf("incidents: project: %w", err)
		}
		if !live || !a.Access.Sees(in.ProjectID) {
			verr.Add("projectId", "no such project")
			return Incident{}, verr
		}
		if !a.Access.CanIn(in.ProjectID, "incident.create") {
			return Incident{}, authz.ErrProjectForbidden
		}
		project = &in.ProjectID
	}
	if in.CommanderUserID != nil {
		if err := m.checkPersonFor(ctx, q, a.TenantID, Incident{ProjectID: project, Source: in.Source}, *in.CommanderUserID, "commanderUserId", true); err != nil {
			return Incident{}, err
		}
	}
	numberKind := NumberIncident
	if in.Source == SourceSecurity || in.Visibility == VisibilityRestricted {
		numberKind = NumberRestricted
	}
	var n int32
	if org {
		n, err = q.NextOrgNumber(ctx, incidentsdb.NextOrgNumberParams{TenantID: a.TenantID, Kind: numberKind})
	} else {
		n, err = q.NextNumber(ctx, incidentsdb.NextNumberParams{TenantID: a.TenantID, ProjectID: in.ProjectID, Kind: numberKind})
	}
	if err != nil {
		return Incident{}, fmt.Errorf("incidents: number: %w", err)
	}
	id := uuidv7.New()
	ack, mitigated := in.AcknowledgedAt, in.MitigatedAt
	if !started.Before(now.Add(-clockSkew)) {
		ack, mitigated = statusTimes(in.Status, ack, mitigated, now)
		if mitigated != nil {
			ack = capTime(ack, *mitigated)
		}
	}
	user := a.UserID
	if err := q.InsertManualIncident(ctx, incidentsdb.InsertManualIncidentParams{
		ID: id, TenantID: a.TenantID, Source: in.Source, Status: in.Status, ProjectID: project, Number: &n, NumberKind: numberKind,
		Title: &in.Title, PublicTitle: nonEmpty(in.PublicTitle), Severity: nonEmpty(in.Severity), Summary: nonEmpty(in.Summary),
		CommanderUserID: in.CommanderUserID, CreatedBy: &user, StartedAt: started, DetectedAt: in.DetectedAt,
		AcknowledgedAt: ack, MitigatedAt: mitigated, AwareAt: in.AwareAt, Visibility: in.Visibility,
	}); err != nil {
		return Incident{}, fmt.Errorf("incidents: insert: %w", err)
	}
	for _, mon := range in.MonitorIDs {
		if err := m.linkMonitor(ctx, q, a, id, in.ProjectID, mon); err != nil {
			return Incident{}, err
		}
	}
	for _, p := range in.ProjectIDs {
		if err := m.linkProject(ctx, q, a, id, p); err != nil {
			return Incident{}, err
		}
	}
	for _, t := range tags {
		if err := q.InsertTag(ctx, incidentsdb.InsertTagParams{TenantID: a.TenantID, IncidentID: id, Tag: t}); err != nil {
			return Incident{}, fmt.Errorf("incidents: tag: %w", err)
		}
	}
	if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: "created", Audience: AudienceInternal,
		Data: map[string]any{"source": in.Source, "status": in.Status, "severity": in.Severity, "visibility": in.Visibility}}); err != nil {
		return Incident{}, err
	}
	if err := m.audit(ctx, tx, a, "incident.created", "incident", id, map[string]any{
		"source": in.Source, "projectId": projectMeta(project), "number": n, "severity": in.Severity, "visibility": in.Visibility}); err != nil {
		return Incident{}, err
	}
	if out, err = m.get(ctx, q, a, id); err != nil {
		return Incident{}, err
	}
	return out, m.notifyChange(ctx, q, a, out, notify.EventIncidentOpened, "")

}

// projectMeta is the audit value of a project: its id, "" for the whole organization.
func projectMeta(p *uuid.UUID) string {
	if p == nil {
		return ""
	}
	return p.String()
}

// checkPerson refuses (field error) a user who may not see the project.
func (m *Manager) checkPerson(ctx context.Context, q *incidentsdb.Queries, tenantID, project, user uuid.UUID, field string, work bool) error {
	ok, err := q.UserSeesProject(ctx, incidentsdb.UserSeesProjectParams{TenantID: tenantID, UserID: user, ProjectID: project})
	if err != nil {
		return fmt.Errorf("incidents: person: %w", err)
	}
	if !ok {
		verr := &validation.Error{}
		verr.Add(field, "not a member of the project")
		return verr
	}
	if work {
		if ok, err = q.UserWorksProject(ctx, incidentsdb.UserWorksProjectParams{TenantID: tenantID, UserID: user, ProjectID: project}); err != nil {
			return fmt.Errorf("incidents: person: %w", err)
		}
		if !ok {
			verr := &validation.Error{}
			verr.Add(field, "may not change incidents in the project")
			return verr
		}
	}
	return nil
}

// Get returns one incident with its linked monitors, status pages and tags.
func (m *Manager) Get(ctx context.Context, a Actor, id uuid.UUID) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		var err error
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

func (m *Manager) get(ctx context.Context, q *incidentsdb.Queries, a Actor, id uuid.UUID) (Incident, error) {
	in, err := m.load(ctx, q, a, id, false)
	if err != nil {
		return Incident{}, err
	}
	k := incidentsdb.ListIncidentMonitorsParams{TenantID: a.TenantID, IncidentID: id}
	if in.MonitorIDs, err = q.ListIncidentMonitors(ctx, k); err != nil {
		return Incident{}, fmt.Errorf("incidents: monitors: %w", err)
	}
	if in.AffectedProjectIDs, err = q.ListIncidentProjects(ctx, incidentsdb.ListIncidentProjectsParams(k)); err != nil {
		return Incident{}, fmt.Errorf("incidents: projects: %w", err)
	}
	pages, err := q.ListIncidentPageImpacts(ctx, incidentsdb.ListIncidentPageImpactsParams(k))
	if err != nil {
		return Incident{}, fmt.Errorf("incidents: pages: %w", err)
	}
	in.PageImpacts = make(map[uuid.UUID]string, len(pages))
	for _, p := range pages {
		if !pageVisible(a, p.ProjectID, p.Restricted) {
			continue
		}
		in.PageIDs = append(in.PageIDs, p.StatusPageID)
		in.PageImpacts[p.StatusPageID] = p.Impact
	}
	if in.Automatic() {
		auto, err := q.ListAutomaticIncidentPages(ctx, incidentsdb.ListAutomaticIncidentPagesParams(k))
		if err != nil {
			return Incident{}, fmt.Errorf("incidents: automatic pages: %w", err)
		}
		for _, p := range auto {
			switch {
			case !pageVisible(a, p.ProjectID, p.Restricted):
			case p.Excluded:
				in.ExcludedPageIDs = append(in.ExcludedPageIDs, p.StatusPageID)
			default:
				in.ShownPageIDs = append(in.ShownPageIDs, p.StatusPageID)
			}
		}
	}
	if in.Refs, err = m.refs(ctx, q, a, id); err != nil {
		return Incident{}, err
	}
	if in.Approvals, err = m.approvals(ctx, q, a.TenantID, id); err != nil {
		return Incident{}, err
	}
	for _, ap := range in.Approvals {
		if ap.Status == ApprovalPending {
			in.PendingApprovals = append(in.PendingApprovals, ap.Kind)
		}
	}
	one := []Incident{in}
	if err = fillPending(ctx, q, a.TenantID, one); err != nil {
		return Incident{}, err
	}
	in.PostmortemStatus = one[0].PostmortemStatus
	if in.Tags, err = q.ListTags(ctx, incidentsdb.ListTagsParams(k)); err != nil {
		return Incident{}, fmt.Errorf("incidents: tags: %w", err)
	}
	in.MonitorIDs, in.AffectedProjectIDs, in.PageIDs, in.Tags = orEmpty(in.MonitorIDs), orEmpty(in.AffectedProjectIDs), orEmpty(in.PageIDs), orEmpty(in.Tags)
	return in, nil
}

// Organization reports whether the incident belongs to the whole organization: a manual incident
// without a project.
func (in Incident) Organization() bool {
	return in.ProjectID == nil && (in.Source == SourceManual || in.Source == SourceSecurity)
}

// OrgSecurity reports whether the incident is a security incident of the whole organization.
func (in Incident) OrgSecurity() bool { return in.ProjectID == nil && in.Source == SourceSecurity }

// ListFilter narrows a list; zero values mean no filter.
type ListFilter struct {
	ProjectID *uuid.UUID
	Status    string
	Severity  string
	Source    string
	// Open keeps the incidents that are not resolved.
	Open bool
	// Mine keeps the incidents the actor created or commands.
	Mine bool
	// Archived lists the archive instead of the live incidents.
	Archived bool
	// Organization keeps the organization incidents only.
	Organization bool
	Page         pagecursor.Page
}

// List returns the incidents the actor may see, newest first, and the cursor of the next page.
func (m *Manager) List(ctx context.Context, a Actor, f ListFilter) ([]Incident, string, error) {
	var out []Incident
	sc := a.Access.ScopeFor("incident.read")
	size := pageSize(f.Page)
	p := incidentsdb.ListIncidentsParams{
		TenantID: a.TenantID, AllProjects: sc.All, ProjectIds: orEmpty(sc.IDs), OrgOwner: a.Access.Role == authz.Owner, UserID: a.UserID,
		ProjectID: f.ProjectID, Status: nonEmpty(f.Status), Severity: nonEmpty(f.Severity), Source: nonEmpty(f.Source), Mine: f.Mine, OpenOnly: f.Open, ArchivedOnly: f.Archived, OrgOnly: f.Organization, OrgIncidents: a.orgIncidents(), OrgSecurity: a.orgSecurity(),
		MaxRows: int32(size), //nolint:gosec // pageSize caps it at MaxPage+1
	}
	if f.Page.After != nil {
		p.AfterAt, p.AfterID = &f.Page.After.At, &f.Page.After.ID
	}
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		rows, err := q.ListIncidents(ctx, p)
		if err != nil {
			return fmt.Errorf("incidents: list: %w", err)
		}
		out = make([]Incident, 0, len(rows))
		for _, r := range rows {
			out = append(out, fromRow(incidentRow{
				ID: r.ID, Source: r.Source, Status: r.Status, ProjectID: r.ProjectID, NoProject: r.NoProject, Number: r.Number, NumberKind: r.NumberKind, Title: r.Title,
				PublicTitle: r.PublicTitle, Severity: r.Severity, Summary: r.Summary, CommanderUserID: r.CommanderUserID, CreatedBy: r.CreatedBy,
				StartedAt: r.StartedAt, DetectedAt: r.DetectedAt, AcknowledgedAt: r.AcknowledgedAt, MitigatedAt: r.MitigatedAt,
				ResolvedAt: r.ResolvedAt, ResolveReason: r.ResolveReason, AwareAt: r.AwareAt, Visibility: r.Visibility, Reason: r.Reason,
				MonitorID: r.MonitorID, SpeculaID: r.SpeculaID, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: r.Version, ArchivedAt: r.ArchivedAt, MergedIntoID: r.MergedIntoID,
			}))
		}
		return fillPending(ctx, q, a.TenantID, out)
	})
	if err != nil {
		return nil, "", err
	}
	page, next := pagecursor.Trim(pagecursor.Page{Limit: size - 1, After: f.Page.After}, out, func(i Incident) pagecursor.Position {
		return pagecursor.Position{At: i.StartedAt, ID: i.ID}
	})
	return page, next, nil
}

// pageSize is the number of rows to read for a page of at most MaxPage: one more than the page.
func pageSize(p pagecursor.Page) int {
	n := p.Limit
	if n <= 0 || n > MaxPage {
		n = MaxPage
	}
	return n + 1
}

// UpdateInput changes the details of an incident. Version is the version the caller read; the
// change is refused with ErrConflict when the incident changed since.
type UpdateInput struct {
	Version     int
	Title       *string
	PublicTitle *string
	Severity    *string
	Summary     *string
	DetectedAt  *time.Time
	AwareAt     *time.Time
	Visibility  *string
	// StartedAt and ResolvedAt correct the times of a manual or security incident after the fact
	// (incident.manage); ResolvedAt only on a resolved one.
	StartedAt      *time.Time
	ResolvedAt     *time.Time
	AcknowledgedAt *time.Time
	MitigatedAt    *time.Time
}

// Update changes title, public title, severity, summary, detection and awareness times and
// visibility. An automatic incident keeps an empty title unless one is given. A person who makes an
// incident restricted keeps sight of it through the access list.
func (m *Manager) Update(ctx context.Context, a Actor, id uuid.UUID, in UpdateInput) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		if in.Version != cur.Version {
			return conflict(cur.Version)
		}
		d := details{Title: cur.Title, PublicTitle: cur.PublicTitle, Severity: cur.Severity, Summary: cur.Summary, Visibility: cur.Visibility}
		set(&d.Title, in.Title)
		set(&d.PublicTitle, in.PublicTitle)
		set(&d.Severity, in.Severity)
		set(&d.Summary, in.Summary)
		set(&d.Visibility, in.Visibility)
		verr := &validation.Error{}
		validateDetails(verr, d, !cur.Automatic())
		// An automatic incident also feeds the monitor's incident tab, the status pages and the
		// down/up messages, which do not look at visibility, so it stays visible to the project.
		if cur.Automatic() && d.Visibility != cur.Visibility {
			verr.Add("visibility", "an automatic incident is always visible to the project")
		}
		if d.Visibility != cur.Visibility && !a.can(cur, "incident.manage") {
			return authz.ErrProjectForbidden
		}
		started, resolved, ack, mitigated := cur.StartedAt, cur.ResolvedAt, cur.AcknowledgedAt, cur.MitigatedAt
		if (in.StartedAt != nil && !in.StartedAt.Equal(cur.StartedAt)) || (in.ResolvedAt != nil && !sameTime(in.ResolvedAt, cur.ResolvedAt)) ||
			(in.AcknowledgedAt != nil && !sameTime(in.AcknowledgedAt, cur.AcknowledgedAt)) || (in.MitigatedAt != nil && !sameTime(in.MitigatedAt, cur.MitigatedAt)) {
			now := m.now()
			switch {
			case cur.Automatic():
				verr.Add("startedAt", "an automatic incident follows its checks")
			case !a.can(cur, "incident.manage"):
				return authz.ErrProjectForbidden
			case in.ResolvedAt != nil && cur.ResolvedAt == nil:
				verr.Add("resolvedAt", "the incident is not resolved")
			case in.MitigatedAt != nil && cur.Status != StatusMitigated && cur.Status != StatusResolved:
				verr.Add("mitigatedAt", "the incident is not mitigated")
			default:
				if in.StartedAt != nil {
					started = in.StartedAt.UTC()
				}
				if in.ResolvedAt != nil {
					r := in.ResolvedAt.UTC()
					resolved = &r
				}
				if started.After(now.Add(clockSkew)) {
					verr.Add("startedAt", "must not be in the future")
				}
				if in.AcknowledgedAt != nil {
					t := in.AcknowledgedAt.UTC()
					ack = &t
				}
				if in.MitigatedAt != nil {
					t := in.MitigatedAt.UTC()
					mitigated = &t
				}
				if resolved != nil {
					validateWhen(verr, "resolvedAt", *resolved, started, now)
					// a time the caller gave is checked below, not silently pulled back
					if in.AcknowledgedAt == nil {
						ack = capTime(ack, *resolved)
					}
					if in.MitigatedAt == nil {
						mitigated = capTime(mitigated, *resolved)
					}
				}
				if in.AcknowledgedAt != nil || in.MitigatedAt != nil {
					validateMilestones(verr, started, now, resolved, ack, mitigated)
				} else {
					for _, t := range []*time.Time{ack, mitigated} {
						if t != nil && t.Before(started) {
							verr.Add("startedAt", "must not be after the first acknowledgement or mitigation")
							break
						}
					}
				}
			}
		}
		if err := verr.Err(); err != nil {
			return err
		}
		detected, aware := cur.DetectedAt, cur.AwareAt
		if in.DetectedAt != nil {
			detected = in.DetectedAt
		}
		if in.AwareAt != nil {
			aware = in.AwareAt
		}
		if err := q.UpdateIncidentDetails(ctx, incidentsdb.UpdateIncidentDetailsParams{
			Title: nonEmpty(d.Title), PublicTitle: nonEmpty(d.PublicTitle), Severity: nonEmpty(d.Severity), Summary: nonEmpty(d.Summary),
			DetectedAt: detected, AwareAt: aware, Visibility: d.Visibility, TenantID: a.TenantID, ID: id,
		}); err != nil {
			return fmt.Errorf("incidents: update: %w", err)
		}
		timesChanged := !started.Equal(cur.StartedAt) || !sameTime(resolved, cur.ResolvedAt) ||
			!sameTime(ack, cur.AcknowledgedAt) || !sameTime(mitigated, cur.MitigatedAt)
		if timesChanged {
			if err := q.UpdateIncidentTimes(ctx, incidentsdb.UpdateIncidentTimesParams{StartedAt: started, AcknowledgedAt: ack,
				MitigatedAt: mitigated, ResolvedAt: resolved, TenantID: a.TenantID, ID: id}); err != nil {
				return fmt.Errorf("incidents: times: %w", err)
			}
		}
		changed := []string{}
		for name, diff := range map[string]bool{"title": d.Title != cur.Title, "publicTitle": d.PublicTitle != cur.PublicTitle,
			"summary": d.Summary != cur.Summary, "visibility": d.Visibility != cur.Visibility,
			"detectedAt": !sameTime(detected, cur.DetectedAt), "awareAt": !sameTime(aware, cur.AwareAt)} {
			if diff {
				changed = append(changed, name)
			}
		}
		if !started.Equal(cur.StartedAt) {
			changed = append(changed, "startedAt")
		}
		if !sameTime(resolved, cur.ResolvedAt) {
			changed = append(changed, "resolvedAt")
		}
		if !sameTime(ack, cur.AcknowledgedAt) {
			changed = append(changed, "acknowledgedAt")
		}
		if !sameTime(mitigated, cur.MitigatedAt) {
			changed = append(changed, "mitigatedAt")
		}
		if d.Severity != cur.Severity {
			if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: "severity_changed", Audience: AudienceInternal,
				Data: map[string]any{"from": cur.Severity, "to": d.Severity}}); err != nil {
				return err
			}
		}
		data := map[string]any{"fields": changed}
		if d.Visibility != cur.Visibility {
			dest := cur
			dest.Visibility = d.Visibility
			if err := keepSight(ctx, q, a, dest, data); err != nil {
				return err
			}
		}
		if len(changed) > 0 {
			sortStrings(changed)
			if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: "details_changed", Audience: AudienceInternal, Data: data}); err != nil {
				return err
			}
		}
		meta := maps.Clone(data)
		meta["severity"] = d.Severity
		if err := m.audit(ctx, tx, a, "incident.updated", "incident", id, meta); err != nil {
			return err
		}
		if err := m.refreshPages(ctx, q, tx, a, id); err != nil {
			return err
		}
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func set(dst *string, v *string) {
	if v != nil {
		*dst = strings.TrimSpace(*v)
	}
}

func defaultTo(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func (m *Manager) refs(ctx context.Context, q *incidentsdb.Queries, a Actor, id uuid.UUID) (Refs, error) {
	tenantID := a.TenantID
	var r Refs
	mons, err := q.ListIncidentMonitorRefs(ctx, incidentsdb.ListIncidentMonitorRefsParams{TenantID: tenantID, IncidentID: id})
	if err != nil {
		return r, fmt.Errorf("incidents: monitor refs: %w", err)
	}
	r.Monitors = make([]MonitorRef, len(mons))
	for i, x := range mons {
		r.Monitors[i] = MonitorRef{ID: x.ID, Name: x.Name, ProjectID: x.ProjectID, ProjectName: x.ProjectName}
	}
	projects, err := q.ListIncidentProjectRefs(ctx, incidentsdb.ListIncidentProjectRefsParams{TenantID: tenantID, IncidentID: id})
	if err != nil {
		return r, fmt.Errorf("incidents: project refs: %w", err)
	}
	r.Projects = make([]NameRef, len(projects))
	for i, x := range projects {
		r.Projects[i] = NameRef{ID: x.ID, Name: x.Name}
	}
	pages, err := q.ListIncidentPageRefs(ctx, incidentsdb.ListIncidentPageRefsParams{TenantID: tenantID, IncidentID: id})
	if err != nil {
		return r, fmt.Errorf("incidents: page refs: %w", err)
	}
	r.StatusPages = make([]NameRef, 0, len(pages))
	r.StatusPages = r.StatusPages[:0]
	for _, x := range pages {
		if pageVisible(a, x.ProjectID, x.Restricted) {
			r.StatusPages = append(r.StatusPages, NameRef{ID: x.ID, Name: x.Title})
		}
	}
	return r, nil
}

// Person is a person who may be named on an organization incident or finding.
type Person struct {
	ID   uuid.UUID
	Name string
}

// ListOrgPeople returns the people who work on organization incidents, or with security on
// organization security, for a caller who reads that kind (nobody otherwise). It also shows names such
// as the commander's to a person who cannot list the organization's members.
func (m *Manager) ListOrgPeople(ctx context.Context, a Actor, security bool) ([]Person, error) {
	if security && !a.orgSecurity() || !security && !a.orgIncidents() && !a.orgSecurity() {
		return []Person{}, nil // a project role reads no organization incident outright: nobody to name
	}
	var out []Person
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		rows, err := q.ListOrgWorkers(ctx, incidentsdb.ListOrgWorkersParams{TenantID: a.TenantID, Security: security})
		if err != nil {
			return fmt.Errorf("incidents: people: %w", err)
		}
		out = make([]Person, len(rows))
		for i, r := range rows {
			out[i] = Person{ID: r.ID, Name: r.Name}
		}
		return nil
	})
	return out, err
}

// pageVisible reports whether the actor may learn that a status page exists: a public page to
// anyone who sees the incident, a restricted one (members only, or a password) only to those who
// belong to its project, or to the organization for an organization page.
func pageVisible(a Actor, project *uuid.UUID, restricted bool) bool {
	if !restricted {
		return true
	}
	if project == nil {
		return authz.Valid(a.Access.Role)
	}
	return a.Access.Sees(*project)
}
