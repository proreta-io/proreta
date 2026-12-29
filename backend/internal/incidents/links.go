package incidents

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/authz"
	"github.com/proreta-io/proreta/backend/internal/incidents/incidentsdb"
	"github.com/proreta-io/proreta/backend/internal/notify"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// LinkMonitor links a monitor of the same project to a manual or security incident. The monitor of
// an automatic incident is linked by the state machine and cannot be changed by hand.
func (m *Manager) LinkMonitor(ctx context.Context, a Actor, id, monitorID uuid.UUID) (Incident, error) {
	return m.monitorLink(ctx, a, id, monitorID, true)
}

// UnlinkMonitor removes a monitor link of a manual or security incident.
func (m *Manager) UnlinkMonitor(ctx context.Context, a Actor, id, monitorID uuid.UUID) (Incident, error) {
	return m.monitorLink(ctx, a, id, monitorID, false)
}

func (m *Manager) monitorLink(ctx context.Context, a Actor, id, monitorID uuid.UUID, link bool) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		if cur.Automatic() {
			return ErrAutomatic
		}
		kind, action := "monitor_linked", "incident.monitor_linked"
		if link {
			if err := m.linkMonitor(ctx, q, a, id, projectOf(cur), monitorID); err != nil {
				return err
			}
		} else {
			n, err := q.UnlinkMonitor(ctx, incidentsdb.UnlinkMonitorParams{TenantID: a.TenantID, IncidentID: id, MonitorID: monitorID})
			if err != nil {
				return fmt.Errorf("incidents: unlink monitor: %w", err)
			}
			if n == 0 {
				return ErrNotFound
			}
			kind, action = "monitor_unlinked", "incident.monitor_unlinked"
		}
		data := map[string]any{"monitorId": monitorID.String()}
		if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: kind, Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, action, "incident", id, data); err != nil {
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

// LinkProject lists a project as affected by an organization incident: the project shows the
// incident and, while it is open, its channels are notified.
func (m *Manager) LinkProject(ctx context.Context, a Actor, id, project uuid.UUID) (Incident, error) {
	return m.projectLink(ctx, a, id, project, true)
}

// UnlinkProject takes a project off the affected projects of an organization incident.
func (m *Manager) UnlinkProject(ctx context.Context, a Actor, id, project uuid.UUID) (Incident, error) {
	return m.projectLink(ctx, a, id, project, false)
}

func (m *Manager) projectLink(ctx context.Context, a Actor, id, project uuid.UUID, link bool) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.update")
		if err != nil {
			return err
		}
		if !cur.Organization() {
			verr := &validation.Error{}
			verr.Add("incidentId", "only an organization incident lists affected projects")
			return verr
		}
		kind, action := "project_linked", "incident.project_linked"
		fresh := false
		if link {
			if fresh, err = m.addProject(ctx, q, a, id, project); err != nil {
				return err
			}
		} else {
			if !a.Access.Sees(project) {
				return ErrNotFound
			}
			n, err := q.UnlinkProject(ctx, incidentsdb.UnlinkProjectParams{TenantID: a.TenantID, IncidentID: id, ProjectID: project})
			if err != nil {
				return fmt.Errorf("incidents: unlink project: %w", err)
			}
			if n == 0 {
				return ErrNotFound
			}
			kind, action = "project_unlinked", "incident.project_unlinked"
		}
		if link && !fresh {
			out, err = m.get(ctx, q, a, id)
			return err
		}
		data := map[string]any{"projectId": project.String()}
		if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: kind, Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, action, "incident", id, data); err != nil {
			return err
		}
		if err := m.refreshPages(ctx, q, tx, a, id); err != nil {
			return err
		}
		if out, err = m.get(ctx, q, a, id); err != nil {
			return err
		}
		if link && out.ResolvedAt == nil {
			// The teams linked later get the same opening message the first channels got.
			return m.notifyChannels(ctx, q, a, out, notify.EventIncidentOpened, "", "", &project)
		}
		return nil
	})
	return out, err
}

// linkProject is addProject for a create, where linking twice is no event.
func (m *Manager) linkProject(ctx context.Context, q *incidentsdb.Queries, a Actor, id, project uuid.UUID) error {
	_, err := m.addProject(ctx, q, a, id, project)
	return err
}

// addProject links a live project the actor sees (a field error otherwise) and reports whether the
// link is new.
func (m *Manager) addProject(ctx context.Context, q *incidentsdb.Queries, a Actor, id, project uuid.UUID) (bool, error) {
	live, err := q.LiveProject(ctx, incidentsdb.LiveProjectParams{TenantID: a.TenantID, ID: project})
	if err != nil {
		return false, fmt.Errorf("incidents: project: %w", err)
	}
	if !live || !a.Access.Sees(project) {
		verr := &validation.Error{}
		verr.Add("projectId", "no such project")
		return false, verr
	}
	n, err := q.LinkProject(ctx, incidentsdb.LinkProjectParams{TenantID: a.TenantID, IncidentID: id, ProjectID: project})
	if err != nil {
		return false, fmt.Errorf("incidents: link project: %w", err)
	}
	return n > 0, nil
}

// linkMonitor links a live monitor of project (a field error otherwise); linking twice is a no-op.
func (m *Manager) linkMonitor(ctx context.Context, q *incidentsdb.Queries, a Actor, id, project, monitorID uuid.UUID) error {
	mp, err := q.MonitorProject(ctx, incidentsdb.MonitorProjectParams{TenantID: a.TenantID, ID: monitorID})
	// An organization incident (project nil) takes monitors of any project the actor sees.
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && ((project != uuid.Nil && mp != project) || !a.Access.Sees(mp))) {
		verr := &validation.Error{}
		verr.Add("monitorId", "no such monitor in the incident's project")
		return verr
	}
	if err != nil {
		return fmt.Errorf("incidents: monitor: %w", err)
	}
	if _, err := q.LinkMonitor(ctx, incidentsdb.LinkMonitorParams{TenantID: a.TenantID, IncidentID: id, MonitorID: monitorID}); err != nil {
		return fmt.Errorf("incidents: link monitor: %w", err)
	}
	return nil
}

// PublishOnPage shows a manual or security incident on a status page of its project or of the
// organization. It needs incident.manage, the right to manage that page, and a public title.
// For an automatic incident it takes back an unpublication: the incident is shown again on a page
// that lists its monitor (no impact, no public title).
// impact is what it does to the components and bars of the page: "none", "degraded" or "outage";
// empty takes the default of the severity on first publication and keeps the current one when the
// incident is already there.
func (m *Manager) PublishOnPage(ctx context.Context, a Actor, id, pageID uuid.UUID, impact string) (Incident, error) {
	return m.pageLink(ctx, a, id, pageID, true, impact)
}

// UnpublishFromPage removes the incident from a status page. An automatic incident is on every
// page that lists its monitor by itself, so this leaves it off that one page; only a resolved one
// can be left off (an open outage is not hidden).
func (m *Manager) UnpublishFromPage(ctx context.Context, a Actor, id, pageID uuid.UUID) (Incident, error) {
	return m.pageLink(ctx, a, id, pageID, false, "")
}

func (m *Manager) pageLink(ctx context.Context, a Actor, id, pageID uuid.UUID, publish bool, impact string) (Incident, error) {
	var out Incident
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.manage")
		if err != nil {
			return err
		}
		auto := cur.Automatic()
		if auto && impact != "" {
			verr := &validation.Error{}
			verr.Add("impact", "applies to manual and security incidents only")
			return verr
		}
		page, err := q.StatusPageForIncident(ctx, incidentsdb.StatusPageForIncidentParams{TenantID: a.TenantID, ID: pageID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("incidents: status page: %w", err)
		}
		if cur.AffectedProjectIDs, err = q.ListIncidentProjects(ctx, incidentsdb.ListIncidentProjectsParams{TenantID: a.TenantID, IncidentID: id}); err != nil {
			return fmt.Errorf("incidents: projects: %w", err)
		}
		if !mayUsePage(a, page.ProjectID, cur) {
			return ErrNotFound
		}
		kind, action := "page_published", "incident.page_published"
		if auto {
			if err := m.autoPage(ctx, q, a, cur, pageID, publish); err != nil {
				return err
			}
			if !publish {
				kind, action = "page_unpublished", "incident.page_unpublished"
			}
		} else if publish {
			if cur.Visibility == VisibilityRestricted {
				return ErrRestricted
			}
			if cur.PublicTitle == "" {
				verr := &validation.Error{}
				verr.Add("publicTitle", "is required before the incident is published")
				return verr
			}
			explicit := impact != ""
			if !explicit {
				impact = defaultImpact(cur.Severity)
			} else if !slices.Contains(Impacts, impact) {
				verr := &validation.Error{}
				verr.Add("impact", "must be none, degraded or outage")
				return verr
			}
			if _, err := q.PublishOnPage(ctx, incidentsdb.PublishOnPageParams{TenantID: a.TenantID, IncidentID: id, StatusPageID: pageID, Impact: impact, Explicit: explicit}); err != nil {
				return fmt.Errorf("incidents: publish: %w", err)
			}
		} else {
			n, err := q.UnpublishFromPage(ctx, incidentsdb.UnpublishFromPageParams{TenantID: a.TenantID, IncidentID: id, StatusPageID: pageID})
			if err != nil {
				return fmt.Errorf("incidents: unpublish: %w", err)
			}
			if n == 0 {
				return ErrNotFound
			}
			kind, action = "page_unpublished", "incident.page_unpublished"
		}
		data := map[string]any{"statusPageId": pageID.String()}
		if publish && !auto {
			data["impact"] = impact
		}
		if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: kind, Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, action, "incident", id, data); err != nil {
			return err
		}
		if err := m.refreshPages(ctx, q, tx, a, id, pageID); err != nil {
			return err
		}
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

// autoPage leaves a resolved automatic incident off a status page that lists its monitor, or
// shows it there again.
func (m *Manager) autoPage(ctx context.Context, q *incidentsdb.Queries, a Actor, cur Incident, pageID uuid.UUID, publish bool) error {
	pages, err := q.ListAutomaticIncidentPages(ctx, incidentsdb.ListAutomaticIncidentPagesParams{TenantID: a.TenantID, IncidentID: cur.ID})
	if err != nil {
		return fmt.Errorf("incidents: automatic pages: %w", err)
	}
	if !slices.ContainsFunc(pages, func(p incidentsdb.ListAutomaticIncidentPagesRow) bool { return p.StatusPageID == pageID }) {
		verr := &validation.Error{}
		verr.Add("statusPageId", "does not list the monitor of this incident")
		return verr
	}
	if publish {
		return q.IncludeOnPage(ctx, incidentsdb.IncludeOnPageParams{TenantID: a.TenantID, IncidentID: cur.ID, StatusPageID: pageID})
	}
	if cur.Status != StatusResolved {
		return fmt.Errorf("%w: only a resolved incident can be unpublished from a page", ErrInvalidTransition)
	}
	return q.ExcludeFromPage(ctx, incidentsdb.ExcludeFromPageParams{TenantID: a.TenantID, IncidentID: cur.ID, StatusPageID: pageID})
}

// mayUsePage: a page of the incident's project (or of a project an organization incident affects) needs statuspage.manage there; an
// organization-level page needs organization.statuspages.manage. Pages of other projects are not
// offered (not found).
func mayUsePage(a Actor, pageProject *uuid.UUID, in Incident) bool {
	if pageProject == nil {
		return a.Access.Holds("organization.statuspages.manage")
	}
	// An organization incident may also go on the page of a project it was linked to.
	mine := in.ProjectID != nil && *pageProject == *in.ProjectID || slices.Contains(in.AffectedProjectIDs, *pageProject)
	return mine && a.Access.CanIn(*pageProject, "statuspage.manage")
}

// projectOf is the incident's project, uuid.Nil for an organization incident.
func projectOf(in Incident) uuid.UUID {
	if in.ProjectID == nil {
		return uuid.Nil
	}
	return *in.ProjectID
}

// SetTags replaces the tags of an incident (at most MaxTags, lower-case slugs).
func (m *Manager) SetTags(ctx context.Context, a Actor, id uuid.UUID, tags []string) (Incident, error) {
	norm, err := normalizeTags(tags)
	if err != nil {
		verr := &validation.Error{}
		verr.Add("tags", err.Error())
		return Incident{}, verr
	}
	var out Incident
	err = m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		if _, err := m.loadFor(ctx, q, a, id, "incident.update"); err != nil {
			return err
		}
		old, err := q.ListTags(ctx, incidentsdb.ListTagsParams{TenantID: a.TenantID, IncidentID: id})
		if err != nil {
			return fmt.Errorf("incidents: tags: %w", err)
		}
		if slices.Equal(orEmpty(old), norm) {
			out, err = m.get(ctx, q, a, id)
			return err
		}
		if err := q.DeleteTags(ctx, incidentsdb.DeleteTagsParams{TenantID: a.TenantID, IncidentID: id}); err != nil {
			return fmt.Errorf("incidents: tags: %w", err)
		}
		for _, t := range norm {
			if err := q.InsertTag(ctx, incidentsdb.InsertTagParams{TenantID: a.TenantID, IncidentID: id, Tag: t}); err != nil {
				return fmt.Errorf("incidents: tag: %w", err)
			}
		}
		data := map[string]any{"tags": norm}
		if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: "tags_changed", Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		if err := m.audit(ctx, tx, a, "incident.tags_changed", "incident", id, data); err != nil {
			return err
		}
		out, err = m.get(ctx, q, a, id)
		return err
	})
	return out, err
}

// Access is one entry of an incident's access list.
type Access struct {
	UserID    uuid.UUID
	GrantedBy *uuid.UUID
}

// GrantAccess lets a person of the project read a restricted incident (incident.manage).
func (m *Manager) GrantAccess(ctx context.Context, a Actor, id, user uuid.UUID) error {
	return m.access(ctx, a, id, user, true)
}

// RevokeAccess removes a person from the access list.
func (m *Manager) RevokeAccess(ctx context.Context, a Actor, id, user uuid.UUID) error {
	return m.access(ctx, a, id, user, false)
}

func (m *Manager) access(ctx context.Context, a Actor, id, user uuid.UUID, grant bool) error {
	return m.tx(ctx, a, func(q *incidentsdb.Queries, tx pgx.Tx) error {
		cur, err := m.loadFor(ctx, q, a, id, "incident.manage")
		if err != nil {
			return err
		}
		k := incidentsdb.CountAccessParams{TenantID: a.TenantID, IncidentID: id}
		kind, action := "access_granted", "incident.access_granted"
		if grant {
			if err := m.checkPersonFor(ctx, q, a.TenantID, cur, user, "userId", false); err != nil {
				return err
			}
			n, err := q.CountAccess(ctx, k)
			if err != nil {
				return fmt.Errorf("incidents: access: %w", err)
			}
			if n >= MaxAccess {
				return fmt.Errorf("%w: at most %d people on an access list", ErrLimit, MaxAccess)
			}
			granter := a.UserID
			if _, err := q.GrantAccess(ctx, incidentsdb.GrantAccessParams{TenantID: a.TenantID, IncidentID: id, UserID: user, GrantedBy: &granter}); err != nil {
				return fmt.Errorf("incidents: grant: %w", err)
			}
		} else {
			n, err := q.RevokeAccess(ctx, incidentsdb.RevokeAccessParams{TenantID: a.TenantID, IncidentID: id, UserID: user})
			if err != nil {
				return fmt.Errorf("incidents: revoke: %w", err)
			}
			if n == 0 {
				return ErrNotFound
			}
			kind, action = "access_revoked", "incident.access_revoked"
		}
		data := map[string]any{"userId": user.String()}
		if _, err := m.appendEvent(ctx, q, a, id, eventInput{Kind: kind, Audience: AudienceInternal, Data: data}); err != nil {
			return err
		}
		return m.audit(ctx, tx, a, action, "incident", id, data)
	})
}

// ListAccess returns the access list (incident.manage).
func (m *Manager) ListAccess(ctx context.Context, a Actor, id uuid.UUID) ([]Access, error) {
	var out []Access
	err := m.tx(ctx, a, func(q *incidentsdb.Queries, _ pgx.Tx) error {
		cur, err := m.load(ctx, q, a, id, false)
		if err != nil {
			return err
		}
		if !a.can(cur, "incident.manage") {
			return authz.ErrProjectForbidden
		}
		rows, err := q.ListAccess(ctx, incidentsdb.ListAccessParams{TenantID: a.TenantID, IncidentID: id})
		if err != nil {
			return fmt.Errorf("incidents: access: %w", err)
		}
		out = make([]Access, 0, len(rows))
		for _, r := range rows {
			out = append(out, Access{UserID: r.UserID, GrantedBy: r.GrantedBy})
		}
		return nil
	})
	return out, err
}

// Impacts are the values of what a published incident does to a status page.
var Impacts = []string{"none", "degraded", "outage"}

// defaultImpact is the first choice for a published incident: sev1 is an outage, sev2 and sev3
// degrade the linked components, sev4 and an unset severity do not mark them.
func defaultImpact(severity string) string {
	switch severity {
	case "sev1":
		return "outage"
	case "sev2", "sev3":
		return "degraded"
	}
	return "none"
}
