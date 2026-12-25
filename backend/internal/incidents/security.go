package incidents

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
	"github.com/proreta-io/proreta/backend/internal/platform/uuidv7"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Deadline is a reporting deadline recorded on an incident. The product records and reminds; it
// does not decide whether a duty applies and files nothing.
type Deadline struct {
	ID         uuid.UUID
	IncidentID uuid.UUID
	Label      string
	Preset     string
	DueAt      time.Time
	DoneAt     *time.Time
	DoneBy     *uuid.UUID
	CreatedBy  *uuid.UUID
	CreatedAt  time.Time
}

// DeadlineInput adds a deadline: a preset computed from the incident's awareness (or, for the
// final CRA report, mitigation) time, or a custom one with its own DueAt.
type DeadlineInput struct {
	Preset string
	Label  string
	DueAt  *time.Time
}

// AddDeadline records a deadline (at most MaxDeadlines per incident).
func (m *Manager) AddDeadline(ctx context.Context, a Actor, incidentID uuid.UUID, in DeadlineInput) (Deadline, error) {
	verr := &validation.Error{}
	label := strings.TrimSpace(in.Label)
	if _, ok := presetLabels[in.Preset]; !ok && in.Preset != PresetCustom {
		verr.Add("preset", "unknown preset")
	}
	if label == "" {
		label = presetLabels[in.Preset]
	}
	if label == "" || utf8.RuneCountInString(label) > 120 {
		verr.Add("label", "1 to 120 characters")
	}
	if err := verr.Err(); err != nil {
		return Deadline{}, err
	}
	var out Deadline
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, incidentID, "incident.update")
		if err != nil {
			return err
		}
		due, err := deadlineDue(in.Preset, cur.AwareAt, cur.MitigatedAt, in.DueAt)
		if err != nil {
			verr.Add("preset", err.Error())
			return verr
		}
		n, err := q.CountDeadlines(ctx, incidentsdb.CountDeadlinesParams{TenantID: a.TenantID, IncidentID: incidentID})
		if err != nil {
			return fmt.Errorf("incidents: deadlines: %w", err)
		}
		if n >= MaxDeadlines {
			return fmt.Errorf("%w: at most %d deadlines per incident", ErrLimit, MaxDeadlines)
		}
		id, user := uuidv7.New(), a.UserID
		if err := q.InsertDeadline(ctx, incidentsdb.InsertDeadlineParams{ID: id, TenantID: a.TenantID, IncidentID: incidentID,
			Label: label, Preset: in.Preset, DueAt: due, CreatedBy: &user}); err != nil {
			return fmt.Errorf("incidents: add deadline: %w", err)
		}
		data := map[string]any{"deadlineId": id.String(), "preset": in.Preset, "dueAt": due.Format(time.RFC3339)}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: "deadline_added", Audience: AudienceInternal, Body: label, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.deadline_added", "incident", incidentID, data); err != nil {
			return err
		}
		out, err = getDeadline(ctx, q, a.TenantID, id)
		return err
	})
	return out, err
}

// CompleteDeadline marks a deadline done; completing a done one is ErrInvalidTransition.
func (m *Manager) CompleteDeadline(ctx context.Context, a Actor, incidentID, id uuid.UUID) (Deadline, error) {
	var out Deadline
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := m.loadFor(ctx, q, a, incidentID, "incident.update"); err != nil {
			return err
		}
		d, err := getDeadline(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		if d.IncidentID != incidentID {
			return ErrNotFound
		}
		user := a.UserID
		n, err := q.CompleteDeadline(ctx, incidentsdb.CompleteDeadlineParams{DoneBy: &user, TenantID: a.TenantID, ID: id})
		if err != nil {
			return fmt.Errorf("incidents: complete deadline: %w", err)
		}
		if n == 0 {
			return fmt.Errorf("%w: the deadline is already done", ErrInvalidTransition)
		}
		data := map[string]any{"deadlineId": id.String()}
		if _, err := m.appendEvent(ctx, q, a, incidentID, eventInput{Kind: "deadline_done", Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.deadline_completed", "incident", incidentID, data); err != nil {
			return err
		}
		out, err = getDeadline(ctx, q, a.TenantID, id)
		return err
	})
	return out, err
}

// ListDeadlines returns the deadlines of an incident, soonest first.
func (m *Manager) ListDeadlines(ctx context.Context, a Actor, incidentID uuid.UUID) ([]Deadline, error) {
	var out []Deadline
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		if _, err := m.load(ctx, q, a, incidentID, false); err != nil {
			return err
		}
		rows, err := q.ListDeadlines(ctx, incidentsdb.ListDeadlinesParams{TenantID: a.TenantID, IncidentID: incidentID})
		if err != nil {
			return fmt.Errorf("incidents: deadlines: %w", err)
		}
		out = make([]Deadline, 0, len(rows))
		for _, r := range rows {
			out = append(out, deadlineFrom(incidentsdb.GetDeadlineRow(r)))
		}
		return nil
	})
	return out, err
}

func getDeadline(ctx context.Context, q *incidentsdb.Queries, tenantID, id uuid.UUID) (Deadline, error) {
	r, err := q.GetDeadline(ctx, incidentsdb.GetDeadlineParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Deadline{}, ErrNotFound
	}
	if err != nil {
		return Deadline{}, fmt.Errorf("incidents: deadline: %w", err)
	}
	return deadlineFrom(r), nil
}

func deadlineFrom(r incidentsdb.GetDeadlineRow) Deadline {
	return Deadline{ID: r.ID, IncidentID: r.IncidentID, Label: r.Label, Preset: r.Preset, DueAt: r.DueAt, DoneAt: r.DoneAt,
		DoneBy: r.DoneBy, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt}
}

// Finding is an entry of the security findings register.
type Finding struct {
	ID          uuid.UUID
	ProjectID   *uuid.UUID // nil: a finding of the whole organization
	Number      int
	Title       string
	Description string
	Severity    string
	CVSSVector  string
	CVSSScore   *float64
	Status      string
	Component   string
	IncidentID  *uuid.UUID
	DueOn       *time.Time
	ReportedBy  string
	CreatedBy   *uuid.UUID
	// AssigneeUserID is the person responsible for the finding.
	AssigneeUserID *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
	Version        int
	// OpenFollowups are the outstanding follow-ups, OverdueFollowups those past their due day.
	OpenFollowups, OverdueFollowups int
}

// FindingInput creates a finding or, with Version, replaces its fields.
type FindingInput struct {
	Version        int
	ProjectID      uuid.UUID // create only; uuid.Nil: a finding of the whole organization
	Title          string
	Description    string
	Severity       string
	CVSSVector     string
	CVSSScore      *float64
	Status         string
	Component      string
	IncidentID     *uuid.UUID
	DueOn          *time.Time
	ReportedBy     string
	AssigneeUserID *uuid.UUID
}

var (
	findingSeverities = []string{"critical", "high", "medium", "low", "info"}
	findingStatuses   = []string{"open", "triaged", "in_progress", "fixed", "accepted", "false_positive"}
)

func validateFinding(verr *validation.Error, in *FindingInput) {
	in.Title = strings.TrimSpace(in.Title)
	in.Status = defaultTo(in.Status, "open")
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 {
		verr.Add("title", "1 to 200 characters")
	}
	if utf8.RuneCountInString(in.Description) > MaxFindingDescription {
		verr.Add("description", fmt.Sprintf("at most %d characters", MaxFindingDescription))
	} else if err := validateMarkdown(in.Description); err != nil {
		verr.Add("description", err.Error())
	}
	if !slices.Contains(findingSeverities, in.Severity) {
		verr.Add("severity", "must be critical, high, medium, low or info")
	}
	if !slices.Contains(findingStatuses, in.Status) {
		verr.Add("status", "must be open, triaged, in_progress, fixed, accepted or false_positive")
	}
	validateCVSS(verr, in.CVSSVector, in.CVSSScore)
	if utf8.RuneCountInString(in.Component) > 200 {
		verr.Add("component", "at most 200 characters")
	}
	if utf8.RuneCountInString(in.ReportedBy) > 200 {
		verr.Add("reportedBy", "at most 200 characters")
	}
}

// CreateFinding adds a finding to a project's register (security.manage).
func (m *Manager) CreateFinding(ctx context.Context, a Actor, in FindingInput) (Finding, error) {
	verr := &validation.Error{}
	validateFinding(verr, &in)
	if err := verr.Err(); err != nil {
		return Finding{}, err
	}
	var out Finding
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		var project *uuid.UUID
		if in.ProjectID == uuid.Nil {
			if !a.Access.HoldsOrgSecurity("security.manage") {
				return authz.ErrProjectForbidden
			}
		} else {
			live, err := q.LiveProject(ctx, incidentsdb.LiveProjectParams{TenantID: a.TenantID, ID: in.ProjectID})
			if err != nil {
				return fmt.Errorf("incidents: project: %w", err)
			}
			if !live || !a.Access.Sees(in.ProjectID) {
				verr.Add("projectId", "no such project")
				return verr
			}
			if !a.Access.CanIn(in.ProjectID, "security.manage") {
				return authz.ErrProjectForbidden
			}
			project = &in.ProjectID
		}
		if err := m.checkFindingIncident(ctx, q, a, project, in.IncidentID); err != nil {
			return err
		}
		if in.AssigneeUserID != nil {
			if err := m.checkFindingPerson(ctx, q, a.TenantID, project, *in.AssigneeUserID, "assigneeUserId"); err != nil {
				return err
			}
		}
		var n int32
		var err error
		if project == nil {
			n, err = q.NextOrgNumber(ctx, incidentsdb.NextOrgNumberParams{TenantID: a.TenantID, Kind: "finding"})
		} else {
			n, err = q.NextNumber(ctx, incidentsdb.NextNumberParams{TenantID: a.TenantID, ProjectID: in.ProjectID, Kind: "finding"})
		}
		if err != nil {
			return fmt.Errorf("incidents: number: %w", err)
		}
		id, user := uuidv7.New(), a.UserID
		if err := q.InsertFinding(ctx, incidentsdb.InsertFindingParams{ID: id, TenantID: a.TenantID, ProjectID: project, Number: n,
			Title: in.Title, Description: in.Description, Severity: in.Severity, CvssVector: nonEmpty(in.CVSSVector), CvssScore: in.CVSSScore,
			Status: in.Status, Component: nonEmpty(strings.TrimSpace(in.Component)), IncidentID: in.IncidentID, DueOn: toDate(in.DueOn),
			ReportedBy: strings.TrimSpace(in.ReportedBy), CreatedBy: &user, AssigneeUserID: in.AssigneeUserID}); err != nil {
			return fmt.Errorf("incidents: add finding: %w", err)
		}
		if err := m.audit(ctx, tx, a, "security.finding_created", "security_finding", id, map[string]any{
			"projectId": projectMeta(project), "number": n, "severity": in.Severity}); err != nil {
			return err
		}
		out, err = m.findingFor(ctx, q, a, id)
		return err
	})
	if err == nil {
		m.metrics.findingCreatedBy(a)
	}
	return out, err
}

// UpdateFinding replaces the fields of a finding (security.manage); Version must match.
func (m *Manager) UpdateFinding(ctx context.Context, a Actor, id uuid.UUID, in FindingInput) (Finding, error) {
	verr := &validation.Error{}
	validateFinding(verr, &in)
	if err := verr.Err(); err != nil {
		return Finding{}, err
	}
	var out Finding
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := q.LockFinding(ctx, incidentsdb.LockFindingParams{TenantID: a.TenantID, ID: id}); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("incidents: finding: %w", err)
		}
		cur, err := m.findingFor(ctx, q, a, id)
		if err != nil {
			return err
		}
		if !canFinding(a, cur, "security.manage") {
			return authz.ErrProjectForbidden
		}
		if in.Version != cur.Version {
			return conflict(cur.Version)
		}
		stored, err := getFinding(ctx, q, a.TenantID, id)
		if err != nil {
			return err
		}
		// A link the actor cannot see was not shown to them (findingFor), so leaving it out keeps it.
		if in.IncidentID == nil && cur.IncidentID == nil && stored.IncidentID != nil {
			in.IncidentID = stored.IncidentID
		} else if err := m.checkFindingIncident(ctx, q, a, cur.ProjectID, in.IncidentID); err != nil {
			return err
		}
		if in.AssigneeUserID != nil && (cur.AssigneeUserID == nil || *cur.AssigneeUserID != *in.AssigneeUserID) {
			if err := m.checkFindingPerson(ctx, q, a.TenantID, cur.ProjectID, *in.AssigneeUserID, "assigneeUserId"); err != nil {
				return err
			}
		}
		if err := q.UpdateFinding(ctx, incidentsdb.UpdateFindingParams{Title: in.Title, Description: in.Description, Severity: in.Severity,
			CvssVector: nonEmpty(in.CVSSVector), CvssScore: in.CVSSScore, Status: in.Status, Component: nonEmpty(strings.TrimSpace(in.Component)),
			IncidentID: in.IncidentID, DueOn: toDate(in.DueOn), ReportedBy: strings.TrimSpace(in.ReportedBy), AssigneeUserID: in.AssigneeUserID, TenantID: a.TenantID, ID: id}); err != nil {
			return fmt.Errorf("incidents: update finding: %w", err)
		}
		if err := m.audit(ctx, tx, a, "security.finding_updated", "security_finding", id, map[string]any{
			"status": in.Status, "severity": in.Severity}); err != nil {
			return err
		}
		out, err = m.findingFor(ctx, q, a, id)
		return err
	})
	return out, err
}

// GetFinding returns a finding the actor may read.
func (m *Manager) GetFinding(ctx context.Context, a Actor, id uuid.UUID) (Finding, error) {
	var out Finding
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		var err error
		out, err = m.findingFor(ctx, q, a, id)
		return err
	})
	return out, err
}

// findingFor loads a finding the actor may read: security.read in its project, its creator, its assignee, or
// someone who may see its linked incident. The link is left out for an actor who may not see the
// incident.
func (m *Manager) findingFor(ctx context.Context, q *incidentsdb.Queries, a Actor, id uuid.UUID) (Finding, error) {
	f, err := getFinding(ctx, q, a.TenantID, id)
	if err != nil {
		return Finding{}, err
	}
	if f.ProjectID != nil && !a.Access.Sees(*f.ProjectID) {
		return Finding{}, ErrNotFound
	}
	sees, err := m.hideLink(ctx, q, a, &f, nil)
	if err != nil {
		return Finding{}, err
	}
	if sees || canFinding(a, f, "security.read") || isUser(f.CreatedBy, a.UserID) || isUser(f.AssigneeUserID, a.UserID) {
		return f, fillFollowupCounts(ctx, q, a.TenantID, []*Finding{&f})
	}
	return Finding{}, ErrNotFound
}

// hideLink clears the finding's incident link unless the actor may see that incident, and reports
// whether they may. seen caches the answers of one list.
func (m *Manager) hideLink(ctx context.Context, q *incidentsdb.Queries, a Actor, f *Finding, seen map[uuid.UUID]bool) (bool, error) {
	if f.IncidentID == nil {
		return false, nil
	}
	ok, cached := seen[*f.IncidentID]
	if !cached {
		_, err := m.load(ctx, q, a, *f.IncidentID, false)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return false, err
		}
		ok = err == nil
		if seen != nil {
			seen[*f.IncidentID] = ok
		}
	}
	if !ok {
		f.IncidentID = nil
	}
	return ok, nil
}

// canFinding reports whether the actor holds p where the finding lives: its project, or the
// organization for a finding without one.
func canFinding(a Actor, f Finding, p authz.Permission) bool {
	if f.ProjectID == nil {
		return a.Access.HoldsOrgSecurity(p)
	}
	return a.Access.CanIn(*f.ProjectID, p)
}

// checkFindingPerson checks a finding's assignee: somebody who may change the finding, so naming a
// person never gives them more than their role does: a maintainer of its project, or for an
// organization finding someone who works on organization security.
func (m *Manager) checkFindingPerson(ctx context.Context, q *incidentsdb.Queries, tenantID uuid.UUID, project *uuid.UUID, user uuid.UUID, field string) error {
	if project == nil {
		return m.checkPersonFor(ctx, q, tenantID, Incident{Source: SourceSecurity}, user, field, true)
	}
	if err := m.checkPerson(ctx, q, tenantID, *project, user, field, false); err != nil {
		return err
	}
	ok, err := q.UserManagesProjectSecurity(ctx, incidentsdb.UserManagesProjectSecurityParams{TenantID: tenantID, UserID: user, ProjectID: *project})
	if err != nil {
		return fmt.Errorf("incidents: person: %w", err)
	}
	if !ok {
		verr := &validation.Error{}
		verr.Add(field, "may not change security findings in the project")
		return verr
	}
	return nil
}

// checkFindingIncident checks the incident a finding links, by where the finding is (project nil:
// the organization). A project finding links an incident of its project or an organization
// incident the actor may see; never one of another project, whose people would see the finding
// through it. An organization finding may also link a project incident the actor may change there
// (incident.manage, or organization security for a restricted one).
func (m *Manager) checkFindingIncident(ctx context.Context, q *incidentsdb.Queries, a Actor, project *uuid.UUID, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	in, err := m.load(ctx, q, a, *id, true)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	verr := &validation.Error{}
	switch {
	case err != nil:
		verr.Add("incidentId", "no such incident")
	case in.Organization():
	case project != nil:
		if in.ProjectID == nil || *in.ProjectID != *project {
			verr.Add("incidentId", "no such incident in the project")
		}
	case !a.can(in, "incident.manage") && (in.Visibility != VisibilityRestricted || !a.Access.HoldsOrgSecurity("security.manage")):
		verr.Add("incidentId", "may not link this incident")
	}
	return verr.Err()
}

// FindingFilter narrows the findings list.
type FindingFilter struct {
	ProjectID  *uuid.UUID
	IncidentID *uuid.UUID
	Status     string
	Page       pagecursor.Page
}

// ListFindings returns the findings the actor may read, newest first.
func (m *Manager) ListFindings(ctx context.Context, a Actor, f FindingFilter) ([]Finding, string, error) {
	sc, sec := a.Access.ScopeFor("incident.read"), a.Access.ScopeFor("security.read")
	size := pageSize(f.Page)
	p := incidentsdb.ListFindingsParams{TenantID: a.TenantID, AllProjects: sc.All, ProjectIds: orEmpty(sc.IDs), SecurityAll: sec.All,
		SecurityProjectIds: orEmpty(sec.IDs), UserID: a.UserID, OrgOwner: a.Access.Role == authz.Owner, ProjectID: f.ProjectID,
		IncidentID: f.IncidentID, Status: nonEmpty(f.Status), OrgIncidents: a.orgIncidents(), OrgSecurity: a.orgSecurity(), MaxRows: int32(size)} //nolint:gosec // pageSize caps it at MaxPage+1
	if f.Page.After != nil {
		p.AfterAt, p.AfterID = &f.Page.After.At, &f.Page.After.ID
	}
	var out []Finding
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		if f.IncidentID != nil {
			// An incident the actor cannot see is 404, so the filter cannot probe for its links.
			if _, err := m.load(ctx, q, a, *f.IncidentID, false); err != nil {
				return err
			}
		}
		rows, err := q.ListFindings(ctx, p)
		if err != nil {
			return fmt.Errorf("incidents: findings: %w", err)
		}
		out = make([]Finding, 0, len(rows))
		seen := map[uuid.UUID]bool{}
		for _, r := range rows {
			f := findingFrom(incidentsdb.GetFindingRow(r))
			if _, err := m.hideLink(ctx, q, a, &f, seen); err != nil {
				return err
			}
			out = append(out, f)
		}
		ptrs := make([]*Finding, len(out))
		for i := range out {
			ptrs[i] = &out[i]
		}
		return fillFollowupCounts(ctx, q, a.TenantID, ptrs)
	})
	if err != nil {
		return nil, "", err
	}
	page, next := pagecursor.Trim(pagecursor.Page{Limit: size - 1, After: f.Page.After}, out, func(x Finding) pagecursor.Position {
		return pagecursor.Position{At: x.CreatedAt, ID: x.ID}
	})
	return page, next, nil
}

func getFinding(ctx context.Context, q *incidentsdb.Queries, tenantID, id uuid.UUID) (Finding, error) {
	r, err := q.GetFinding(ctx, incidentsdb.GetFindingParams{TenantID: tenantID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Finding{}, ErrNotFound
	}
	if err != nil {
		return Finding{}, fmt.Errorf("incidents: finding: %w", err)
	}
	return findingFrom(r), nil
}

func findingFrom(r incidentsdb.GetFindingRow) Finding {
	f := Finding{ID: r.ID, ProjectID: r.ProjectID, Number: int(r.Number), Title: r.Title, Description: r.Description, Severity: r.Severity,
		CVSSVector: deref(r.CvssVector), Status: r.Status, Component: deref(r.Component), IncidentID: r.IncidentID, DueOn: fromDate(r.DueOn),
		ReportedBy: r.ReportedBy, CreatedBy: r.CreatedBy, AssigneeUserID: r.AssigneeUserID, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Version: int(r.Version)}
	if r.CvssScore >= 0 {
		s := r.CvssScore
		f.CVSSScore = &s
	}
	return f
}

// FindingStats counts the findings the actor may read. Open means open, triaged or in progress.
type FindingStats struct {
	Total, Open, Overdue, Unassigned, Fixed30d int
	OpenBySeverity                             map[string]int
	// OldestOpenSeconds is the age of the oldest open finding, nil when none is open.
	OldestOpenSeconds *int
}

// FindingStats returns the counts of the findings ListFindings would return, of one project or all.
func (m *Manager) FindingStats(ctx context.Context, a Actor, project *uuid.UUID) (FindingStats, error) {
	if project != nil && !a.Access.Sees(*project) {
		return FindingStats{}, ErrNotFound
	}
	sc, sec := a.Access.ScopeFor("incident.read"), a.Access.ScopeFor("security.read")
	var out FindingStats
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		r, err := q.FindingStats(ctx, incidentsdb.FindingStatsParams{TenantID: a.TenantID, AllProjects: sc.All, ProjectIds: orEmpty(sc.IDs),
			SecurityAll: sec.All, SecurityProjectIds: orEmpty(sec.IDs), UserID: a.UserID, OrgOwner: a.Access.Role == authz.Owner, OrgIncidents: a.orgIncidents(), OrgSecurity: a.orgSecurity(), ProjectID: project})
		if err != nil {
			return fmt.Errorf("incidents: finding stats: %w", err)
		}
		out = FindingStats{Total: int(r.Total), Open: int(r.Open), Overdue: int(r.Overdue), Unassigned: int(r.Unassigned), Fixed30d: int(r.Fixed30d),
			OpenBySeverity: map[string]int{"critical": int(r.Critical), "high": int(r.High), "medium": int(r.Medium), "low": int(r.Low), "info": int(r.Info)}}
		if r.OldestOpenSeconds >= 0 {
			s := int(r.OldestOpenSeconds)
			out.OldestOpenSeconds = &s
		}
		return nil
	})
	return out, err
}

// fillFollowupCounts sets the follow-up counts of findings with one query.
func fillFollowupCounts(ctx context.Context, q *incidentsdb.Queries, tenantID uuid.UUID, fs []*Finding) error {
	if len(fs) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(fs))
	for i, f := range fs {
		ids[i] = f.ID
	}
	rows, err := q.FindingFollowupCounts(ctx, incidentsdb.FindingFollowupCountsParams{TenantID: tenantID, FindingIds: ids})
	if err != nil {
		return fmt.Errorf("incidents: follow-up counts: %w", err)
	}
	by := make(map[uuid.UUID]incidentsdb.FindingFollowupCountsRow, len(rows))
	for _, r := range rows {
		by[r.FindingID] = r
	}
	for _, f := range fs {
		f.OpenFollowups, f.OverdueFollowups = int(by[f.ID].Open), int(by[f.ID].Overdue)
	}
	return nil
}
