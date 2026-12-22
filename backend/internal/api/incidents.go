package api

import (
	"context"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/entitlements"
	"github.com/proreta-io/proreta/backend/internal/incidents"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

// Incident management: every operation needs the incident_management feature; the incidents
// manager decides visibility (a restricted incident the caller may not see is ErrNotFound, 404)
// and the per-project permissions.

func (s *server) incidentActor(ctx context.Context) (incidents.Actor, error) {
	p, err := s.principal(ctx)
	if err != nil {
		return incidents.Actor{}, err
	}
	if err := requireFeature(ctx, s.entitlements, p.TenantID, entitlements.IncidentManagement); err != nil {
		return incidents.Actor{}, err
	}
	access, err := s.access(ctx)
	if err != nil {
		return incidents.Actor{}, err
	}
	return incidents.Actor{TenantID: p.TenantID, UserID: p.UserID, IP: httpx.ClientIP(httpRequest(ctx), s.cfg.TrustedProxyHops), Access: access,
		APIToken: p.APITokenID != uuid.Nil}, nil
}

// seeProject answers 404 (projects.ErrNotFound) unless the caller sees the project of this
// organization; the incidents manager returns empty results for a foreign project instead.
func (s *server) seeProject(ctx context.Context, id *uuid.UUID) error {
	if id == nil {
		return nil
	}
	a, err := s.projectActor(ctx)
	if err != nil {
		return err
	}
	_, err = s.projects.Get(ctx, a, *id)
	return err
}

func (s *server) listIncidents(ctx context.Context, project *uuid.UUID, status *gen.IncidentStatus, severity *gen.IncidentSeverity,
	source *gen.IncidentSource, mine, archived, organization *bool, limit *int, cursor *string) (gen.ManagedIncidentList, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return gen.ManagedIncidentList{}, err
	}
	if err := s.seeProject(ctx, project); err != nil {
		return gen.ManagedIncidentList{}, err
	}
	page, err := pageOf(limit, cursor)
	if err != nil {
		return gen.ManagedIncidentList{}, err
	}
	f := incidents.ListFilter{ProjectID: project, Mine: mine != nil && *mine, Archived: archived != nil && *archived, Organization: organization != nil && *organization, Page: page}
	if status != nil {
		f.Status = string(*status)
	}
	if severity != nil {
		f.Severity = string(*severity)
	}
	if source != nil {
		f.Source = string(*source)
	}
	list, next, err := s.incidents.List(ctx, a, f)
	if err != nil {
		return gen.ManagedIncidentList{}, err
	}
	items := make([]gen.ManagedIncident, len(list))
	for i, in := range list {
		items[i] = toManagedIncident(in, false)
	}
	return gen.ManagedIncidentList{Items: items, NextCursor: nextCursor(next)}, nil
}

func (s *server) ListIncidents(ctx context.Context, req gen.ListIncidentsRequestObject) (gen.ListIncidentsResponseObject, error) {
	p := req.Params
	out, err := s.listIncidents(ctx, p.ProjectId, p.Status, p.Severity, p.Source, p.Mine, p.Archived, p.Organization, p.Limit, p.Cursor)
	if err != nil {
		return nil, err
	}
	return gen.ListIncidents200JSONResponse(out), nil
}

func (s *server) ListProjectIncidents(ctx context.Context, req gen.ListProjectIncidentsRequestObject) (gen.ListProjectIncidentsResponseObject, error) {
	p := req.Params
	out, err := s.listIncidents(ctx, &req.ProjectId, p.Status, p.Severity, p.Source, p.Mine, p.Archived, nil, p.Limit, p.Cursor)
	if err != nil {
		return nil, err
	}
	return gen.ListProjectIncidents200JSONResponse(out), nil
}

func (s *server) ArchiveIncident(ctx context.Context, req gen.ArchiveIncidentRequestObject) (gen.ArchiveIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.Archive(ctx, a, req.IncidentId, true)
	if err != nil {
		return nil, err
	}
	return gen.ArchiveIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) MergeIncident(ctx context.Context, req gen.MergeIncidentRequestObject) (gen.MergeIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.Merge(ctx, a, req.IncidentId, req.Body.IntoId)
	if err != nil {
		return nil, err
	}
	return gen.MergeIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) MoveIncident(ctx context.Context, req gen.MoveIncidentRequestObject) (gen.MoveIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	in, err := moveInput(req.Body.ProjectId, req.Body.Organization, req.Body.Version)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.Move(ctx, a, req.IncidentId, in)
	if err != nil {
		return nil, err
	}
	return gen.MoveIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) MoveSecurityFinding(ctx context.Context, req gen.MoveSecurityFindingRequestObject) (gen.MoveSecurityFindingResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	in, err := moveInput(req.Body.ProjectId, req.Body.Organization, req.Body.Version)
	if err != nil {
		return nil, err
	}
	f, err := s.incidents.MoveFinding(ctx, a, req.FindingId, in)
	if err != nil {
		return nil, err
	}
	return gen.MoveSecurityFinding200JSONResponse(toFinding(f)), nil
}

// moveInput takes the target of a move: exactly one of projectId and organization: true.
func moveInput(project *uuid.UUID, org *bool, version int) (incidents.MoveInput, error) {
	toOrg := org != nil && *org
	if toOrg == (project != nil) {
		verr := &validation.Error{}
		verr.Add("projectId", "send either projectId or organization: true")
		return incidents.MoveInput{}, verr
	}
	in := incidents.MoveInput{Version: version}
	if project != nil {
		if *project == uuid.Nil {
			verr := &validation.Error{}
			verr.Add("projectId", "no such project")
			return incidents.MoveInput{}, verr
		}
		in.ProjectID = *project
	}
	return in, nil
}

func (s *server) UnarchiveIncident(ctx context.Context, req gen.UnarchiveIncidentRequestObject) (gen.UnarchiveIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.Archive(ctx, a, req.IncidentId, false)
	if err != nil {
		return nil, err
	}
	return gen.UnarchiveIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) ArchiveResolvedIncidents(ctx context.Context, req gen.ArchiveResolvedIncidentsRequestObject) (gen.ArchiveResolvedIncidentsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.incidents.ArchiveResolved(ctx, a, req.Body.ProjectId, req.Body.MonitorId)
	if err != nil {
		return nil, err
	}
	return gen.ArchiveResolvedIncidents200JSONResponse{Archived: n}, nil
}

func (s *server) DeleteIncident(ctx context.Context, req gen.DeleteIncidentRequestObject) (gen.DeleteIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.Delete(ctx, a, req.IncidentId); err != nil {
		return nil, err
	}
	return gen.DeleteIncident204Response{}, nil
}

func (s *server) DeleteArchivedIncidents(ctx context.Context, req gen.DeleteArchivedIncidentsRequestObject) (gen.DeleteArchivedIncidentsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.incidents.DeleteArchived(ctx, a, req.Body.ProjectId, req.Body.MonitorId)
	if err != nil {
		return nil, err
	}
	return gen.DeleteArchivedIncidents200JSONResponse{Deleted: n}, nil
}

func (s *server) DeleteIncidentFollowup(ctx context.Context, req gen.DeleteIncidentFollowupRequestObject) (gen.DeleteIncidentFollowupResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.DeleteFollowup(ctx, a, req.IncidentId, req.FollowupId); err != nil {
		return nil, err
	}
	return gen.DeleteIncidentFollowup204Response{}, nil
}

func (s *server) DeleteFindingFollowup(ctx context.Context, req gen.DeleteFindingFollowupRequestObject) (gen.DeleteFindingFollowupResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.DeleteFindingFollowup(ctx, a, req.FindingId, req.FollowupId); err != nil {
		return nil, err
	}
	return gen.DeleteFindingFollowup204Response{}, nil
}

func (s *server) CreateIncident(ctx context.Context, req gen.CreateIncidentRequestObject) (gen.CreateIncidentResponseObject, error) {
	if err := s.seeProject(ctx, &req.ProjectId); err != nil {
		return nil, err
	}
	created, err := s.createIncident(ctx, req.ProjectId, req.Body)
	if err != nil {
		return nil, err
	}
	return gen.CreateIncident201JSONResponse(created), nil
}

// CreateOrganizationIncident opens an incident of the whole organization (no project).
func (s *server) CreateOrganizationIncident(ctx context.Context, req gen.CreateOrganizationIncidentRequestObject) (gen.CreateOrganizationIncidentResponseObject, error) {
	created, err := s.createIncident(ctx, uuid.Nil, req.Body)
	if err != nil {
		return nil, err
	}
	return gen.CreateOrganizationIncident201JSONResponse(created), nil
}

// createIncident opens an incident in a project, or of the organization when project is uuid.Nil.
func (s *server) createIncident(ctx context.Context, project uuid.UUID, b *gen.ManagedIncidentCreate) (gen.ManagedIncident, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return gen.ManagedIncident{}, err
	}
	in := incidents.CreateInput{ProjectID: project, Title: b.Title, PublicTitle: deref(b.PublicTitle), Severity: string(b.Severity),
		Summary: deref(b.Summary), StartedAt: b.StartedAt, DetectedAt: b.DetectedAt, AwareAt: b.AwareAt, AcknowledgedAt: b.AcknowledgedAt, MitigatedAt: b.MitigatedAt, CommanderUserID: b.CommanderUserId,
		MonitorIDs: deref(b.MonitorIds), ProjectIDs: deref(b.ProjectIds), Tags: deref(b.Tags)}
	if b.Source != nil {
		in.Source = string(*b.Source)
	}
	if b.Status != nil {
		in.Status = string(*b.Status)
	}
	if b.Visibility != nil {
		in.Visibility = string(*b.Visibility)
	}
	created, err := s.incidents.Create(ctx, a, in)
	if err != nil {
		return gen.ManagedIncident{}, err
	}
	return toManagedIncident(created, true), nil
}

func (s *server) GetIncident(ctx context.Context, req gen.GetIncidentRequestObject) (gen.GetIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	in, err := s.incidents.Get(ctx, a, req.IncidentId)
	if err != nil {
		return nil, err
	}
	return gen.GetIncident200JSONResponse(toManagedIncident(in, true)), nil
}

func (s *server) UpdateIncident(ctx context.Context, req gen.UpdateIncidentRequestObject) (gen.UpdateIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.UpdateInput{Version: b.Version, Title: b.Title, PublicTitle: b.PublicTitle, Summary: b.Summary, DetectedAt: b.DetectedAt, AwareAt: b.AwareAt,
		StartedAt: b.StartedAt, ResolvedAt: b.ResolvedAt, AcknowledgedAt: b.AcknowledgedAt, MitigatedAt: b.MitigatedAt}
	if b.Severity != nil {
		v := string(*b.Severity)
		in.Severity = &v
	}
	if b.Visibility != nil {
		v := string(*b.Visibility)
		in.Visibility = &v
	}
	out, err := s.incidents.Update(ctx, a, req.IncidentId, in)
	if err != nil {
		return nil, err
	}
	return gen.UpdateIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) ListIncidentEvents(ctx context.Context, req gen.ListIncidentEventsRequestObject) (gen.ListIncidentEventsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	page, err := pageOf(req.Params.Limit, req.Params.Cursor)
	if err != nil {
		return nil, err
	}
	list, next, err := s.incidents.ListEvents(ctx, a, req.IncidentId, req.Params.Public != nil && *req.Params.Public, page)
	if err != nil {
		return nil, err
	}
	items := make([]gen.IncidentEvent, len(list))
	for i, e := range list {
		items[i] = toIncidentEvent(e)
	}
	return gen.ListIncidentEvents200JSONResponse{Items: items, NextCursor: nextCursor(next)}, nil
}

func (s *server) PostIncidentEvent(ctx context.Context, req gen.PostIncidentEventRequestObject) (gen.PostIncidentEventResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	audience := incidents.AudienceInternal
	if b.Audience != nil {
		audience = string(*b.Audience)
	}
	var e incidents.Event
	if b.Sha256 != nil {
		if audience != incidents.AudienceInternal {
			verr := &validation.Error{}
			verr.Add("audience", "evidence is internal only")
			return nil, verr
		}
		e, err = s.incidents.AddEvidence(ctx, a, req.IncidentId, b.Body, *b.Sha256)
	} else {
		e, err = s.incidents.PostUpdate(ctx, a, req.IncidentId, b.Body, audience)
	}
	if err != nil {
		return nil, err
	}
	return gen.PostIncidentEvent201JSONResponse(toIncidentEvent(e)), nil
}

func (s *server) RedactIncidentEvent(ctx context.Context, req gen.RedactIncidentEventRequestObject) (gen.RedactIncidentEventResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	e, err := s.incidents.Redact(ctx, a, req.IncidentId, req.EventId, req.Body.Reason)
	if err != nil {
		return nil, err
	}
	return gen.RedactIncidentEvent200JSONResponse(toIncidentEvent(e)), nil
}

func (s *server) SetIncidentStatus(ctx context.Context, req gen.SetIncidentStatusRequestObject) (gen.SetIncidentStatusResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.StatusInput{Status: string(b.Status), Version: b.Version, Body: deref(b.Body), Audience: incidents.AudienceInternal, At: b.At}
	if b.Audience != nil {
		in.Audience = string(*b.Audience)
	}
	out, _, err := s.incidents.SetStatus(ctx, a, req.IncidentId, in)
	if err != nil {
		return nil, err
	}
	return gen.SetIncidentStatus200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) AcknowledgeIncident(ctx context.Context, req gen.AcknowledgeIncidentRequestObject) (gen.AcknowledgeIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.Acknowledge(ctx, a, req.IncidentId)
	if err != nil {
		return nil, err
	}
	return gen.AcknowledgeIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) SetIncidentCommander(ctx context.Context, req gen.SetIncidentCommanderRequestObject) (gen.SetIncidentCommanderResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.SetCommander(ctx, a, req.IncidentId, req.Body.UserId)
	if err != nil {
		return nil, err
	}
	return gen.SetIncidentCommander200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) LinkIncidentMonitor(ctx context.Context, req gen.LinkIncidentMonitorRequestObject) (gen.LinkIncidentMonitorResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.LinkMonitor(ctx, a, req.IncidentId, req.MonitorId)
	if err != nil {
		return nil, err
	}
	return gen.LinkIncidentMonitor200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) ListIncidentPeople(ctx context.Context, req gen.ListIncidentPeopleRequestObject) (gen.ListIncidentPeopleResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	people, err := s.incidents.ListOrgPeople(ctx, a, req.Params.Source != nil && *req.Params.Source == gen.ListIncidentPeopleParamsSourceSecurity)
	if err != nil {
		return nil, err
	}
	out := gen.IncidentPersonList{Items: make([]gen.IncidentPerson, len(people))}
	for i, p := range people {
		out.Items[i] = gen.IncidentPerson{UserId: p.ID, Name: p.Name}
	}
	return gen.ListIncidentPeople200JSONResponse(out), nil
}

func (s *server) LinkIncidentProject(ctx context.Context, req gen.LinkIncidentProjectRequestObject) (gen.LinkIncidentProjectResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.LinkProject(ctx, a, req.IncidentId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	return gen.LinkIncidentProject200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) UnlinkIncidentProject(ctx context.Context, req gen.UnlinkIncidentProjectRequestObject) (gen.UnlinkIncidentProjectResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.UnlinkProject(ctx, a, req.IncidentId, req.ProjectId)
	if err != nil {
		return nil, err
	}
	return gen.UnlinkIncidentProject200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) UnlinkIncidentMonitor(ctx context.Context, req gen.UnlinkIncidentMonitorRequestObject) (gen.UnlinkIncidentMonitorResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.UnlinkMonitor(ctx, a, req.IncidentId, req.MonitorId)
	if err != nil {
		return nil, err
	}
	return gen.UnlinkIncidentMonitor200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) PublishIncident(ctx context.Context, req gen.PublishIncidentRequestObject) (gen.PublishIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	impact := ""
	if req.Body != nil && req.Body.Impact != nil {
		impact = string(*req.Body.Impact)
	}
	out, err := s.incidents.PublishOnPage(ctx, a, req.IncidentId, req.StatusPageId, impact)
	if err != nil {
		return nil, err
	}
	return gen.PublishIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) UnpublishIncident(ctx context.Context, req gen.UnpublishIncidentRequestObject) (gen.UnpublishIncidentResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.UnpublishFromPage(ctx, a, req.IncidentId, req.StatusPageId)
	if err != nil {
		return nil, err
	}
	return gen.UnpublishIncident200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) SetIncidentTags(ctx context.Context, req gen.SetIncidentTagsRequestObject) (gen.SetIncidentTagsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	out, err := s.incidents.SetTags(ctx, a, req.IncidentId, req.Body.Tags)
	if err != nil {
		return nil, err
	}
	return gen.SetIncidentTags200JSONResponse(toManagedIncident(out, true)), nil
}

func (s *server) ListIncidentFollowups(ctx context.Context, req gen.ListIncidentFollowupsRequestObject) (gen.ListIncidentFollowupsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.incidents.ListFollowups(ctx, a, req.IncidentId)
	if err != nil {
		return nil, err
	}
	items := make([]gen.IncidentFollowup, len(list))
	for i, f := range list {
		items[i] = toFollowup(f)
	}
	return gen.ListIncidentFollowups200JSONResponse{Items: items}, nil
}

func (s *server) CreateIncidentFollowup(ctx context.Context, req gen.CreateIncidentFollowupRequestObject) (gen.CreateIncidentFollowupResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.FollowupInput{Title: &b.Title, OwnerUserID: b.OwnerUserId, DueOn: dateOf(b.DueOn), ExternalURL: b.ExternalUrl, Notes: b.Notes}
	if b.Status != nil {
		v := string(*b.Status)
		in.Status = &v
	}
	f, err := s.incidents.AddFollowup(ctx, a, req.IncidentId, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateIncidentFollowup201JSONResponse(toFollowup(f)), nil
}

func (s *server) UpdateIncidentFollowup(ctx context.Context, req gen.UpdateIncidentFollowupRequestObject) (gen.UpdateIncidentFollowupResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.FollowupInput{Title: b.Title, OwnerUserID: b.OwnerUserId, DueOn: dateOf(b.DueOn), ExternalURL: b.ExternalUrl, Notes: b.Notes}
	if b.Status != nil {
		v := string(*b.Status)
		in.Status = &v
	}
	for _, c := range deref(b.Clear) {
		switch c {
		case gen.IncidentFollowupUpdateClearOwnerUserId:
			in.ClearOwner = true
		case gen.IncidentFollowupUpdateClearDueOn:
			in.ClearDueOn = true
		}
	}
	f, err := s.incidents.UpdateFollowup(ctx, a, req.IncidentId, req.FollowupId, in)
	if err != nil {
		return nil, err
	}
	return gen.UpdateIncidentFollowup200JSONResponse(toFollowup(f)), nil
}

func (s *server) ListFindingFollowups(ctx context.Context, req gen.ListFindingFollowupsRequestObject) (gen.ListFindingFollowupsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.incidents.ListFindingFollowups(ctx, a, req.FindingId)
	if err != nil {
		return nil, err
	}
	items := make([]gen.IncidentFollowup, len(list))
	for i, f := range list {
		items[i] = toFollowup(f)
	}
	return gen.ListFindingFollowups200JSONResponse{Items: items}, nil
}

func (s *server) CreateFindingFollowup(ctx context.Context, req gen.CreateFindingFollowupRequestObject) (gen.CreateFindingFollowupResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.FollowupInput{Title: &b.Title, OwnerUserID: b.OwnerUserId, DueOn: dateOf(b.DueOn), ExternalURL: b.ExternalUrl, Notes: b.Notes}
	f, err := s.incidents.AddFindingFollowup(ctx, a, req.FindingId, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateFindingFollowup201JSONResponse(toFollowup(f)), nil
}
func (s *server) UpdateFindingFollowup(ctx context.Context, req gen.UpdateFindingFollowupRequestObject) (gen.UpdateFindingFollowupResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.FollowupInput{Title: b.Title, OwnerUserID: b.OwnerUserId, DueOn: dateOf(b.DueOn), ExternalURL: b.ExternalUrl, Notes: b.Notes}
	if b.Status != nil {
		v := string(*b.Status)
		in.Status = &v
	}
	for _, c := range deref(b.Clear) {
		switch c {
		case gen.IncidentFollowupUpdateClearOwnerUserId:
			in.ClearOwner = true
		case gen.IncidentFollowupUpdateClearDueOn:
			in.ClearDueOn = true
		}
	}
	f, err := s.incidents.UpdateFindingFollowup(ctx, a, req.FindingId, req.FollowupId, in)
	if err != nil {
		return nil, err
	}
	return gen.UpdateFindingFollowup200JSONResponse(toFollowup(f)), nil
}

func (s *server) GetPostmortem(ctx context.Context, req gen.GetPostmortemRequestObject) (gen.GetPostmortemResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	pm, err := s.incidents.GetPostmortem(ctx, a, req.IncidentId)
	if err != nil {
		return nil, err
	}
	return gen.GetPostmortem200JSONResponse(toPostmortem(pm)), nil
}

func (s *server) PutPostmortem(ctx context.Context, req gen.PutPostmortemRequestObject) (gen.PutPostmortemResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	pm, err := s.incidents.PutPostmortem(ctx, a, req.IncidentId, incidents.PostmortemInput{Version: deref(b.Version), BodyMD: b.BodyMd, PublicBodyMD: deref(b.PublicBodyMd)})
	if err != nil {
		return nil, err
	}
	return gen.PutPostmortem200JSONResponse(toPostmortem(pm)), nil
}

func (s *server) SetPostmortemStatus(ctx context.Context, req gen.SetPostmortemStatusRequestObject) (gen.SetPostmortemStatusResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	pm, err := s.incidents.SetPostmortemStatus(ctx, a, req.IncidentId, string(req.Body.Status), req.Body.Version)
	if err != nil {
		return nil, err
	}
	return gen.SetPostmortemStatus200JSONResponse(toPostmortem(pm)), nil
}

func (s *server) GetPostmortemTemplate(ctx context.Context, _ gen.GetPostmortemTemplateRequestObject) (gen.GetPostmortemTemplateResponseObject, error) {
	if _, err := s.incidentActor(ctx); err != nil {
		return nil, err
	}
	return s.template(ctx)
}

func (s *server) template(ctx context.Context) (gen.GetPostmortemTemplate200JSONResponse, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return gen.GetPostmortemTemplate200JSONResponse{}, err
	}
	body, custom, err := s.incidents.PostmortemTemplateText(ctx, a)
	if err != nil {
		return gen.GetPostmortemTemplate200JSONResponse{}, err
	}
	version := incidents.PostmortemTemplateVersion
	if custom {
		version = 0
	}
	return gen.GetPostmortemTemplate200JSONResponse{Version: version, BodyMd: body, Custom: custom}, nil
}

func (s *server) incidentTemplate(ctx context.Context) (gen.IncidentTemplate, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return gen.IncidentTemplate{}, err
	}
	body, custom, err := s.incidents.IncidentTemplateText(ctx, a)
	return gen.IncidentTemplate{BodyMd: body, Custom: custom}, err
}

func (s *server) GetIncidentTemplate(ctx context.Context, _ gen.GetIncidentTemplateRequestObject) (gen.GetIncidentTemplateResponseObject, error) {
	t, err := s.incidentTemplate(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetIncidentTemplate200JSONResponse(t), nil
}

func (s *server) SetIncidentTemplate(ctx context.Context, req gen.SetIncidentTemplateRequestObject) (gen.SetIncidentTemplateResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.SetIncidentTemplate(ctx, a, req.Body.BodyMd); err != nil {
		return nil, err
	}
	t, err := s.incidentTemplate(ctx)
	if err != nil {
		return nil, err
	}
	return gen.SetIncidentTemplate200JSONResponse(t), nil
}

func (s *server) GetIncidentReopenWindow(ctx context.Context, _ gen.GetIncidentReopenWindowRequestObject) (gen.GetIncidentReopenWindowResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	n, err := s.incidents.ReopenWindow(ctx, a)
	if err != nil {
		return nil, err
	}
	return gen.GetIncidentReopenWindow200JSONResponse{Minutes: n}, nil
}

func (s *server) SetIncidentReopenWindow(ctx context.Context, req gen.SetIncidentReopenWindowRequestObject) (gen.SetIncidentReopenWindowResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.SetReopenWindow(ctx, a, req.Body.Minutes); err != nil {
		return nil, err
	}
	return gen.SetIncidentReopenWindow200JSONResponse{Minutes: req.Body.Minutes}, nil
}

func (s *server) findingTemplate(ctx context.Context) (gen.IncidentTemplate, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return gen.IncidentTemplate{}, err
	}
	body, custom, err := s.incidents.FindingTemplateText(ctx, a)
	return gen.IncidentTemplate{BodyMd: body, Custom: custom}, err
}

func (s *server) GetFindingTemplate(ctx context.Context, _ gen.GetFindingTemplateRequestObject) (gen.GetFindingTemplateResponseObject, error) {
	t, err := s.findingTemplate(ctx)
	if err != nil {
		return nil, err
	}
	return gen.GetFindingTemplate200JSONResponse(t), nil
}

func (s *server) SetFindingTemplate(ctx context.Context, req gen.SetFindingTemplateRequestObject) (gen.SetFindingTemplateResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.SetFindingTemplate(ctx, a, req.Body.BodyMd); err != nil {
		return nil, err
	}
	t, err := s.findingTemplate(ctx)
	if err != nil {
		return nil, err
	}
	return gen.SetFindingTemplate200JSONResponse(t), nil
}

func (s *server) SetPostmortemTemplate(ctx context.Context, req gen.SetPostmortemTemplateRequestObject) (gen.SetPostmortemTemplateResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.SetPostmortemTemplate(ctx, a, req.Body.BodyMd); err != nil {
		return nil, err
	}
	t, err := s.template(ctx)
	return gen.SetPostmortemTemplate200JSONResponse(t), err
}

func (s *server) RequestIncidentApproval(ctx context.Context, req gen.RequestIncidentApprovalRequestObject) (gen.RequestIncidentApprovalResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in, err := s.incidents.RequestApproval(ctx, a, req.IncidentId, string(b.Kind), deref(b.RequestedFrom), deref(b.Note))
	if err != nil {
		return nil, err
	}
	return gen.RequestIncidentApproval200JSONResponse(toManagedIncident(in, true)), nil
}

func (s *server) DecideIncidentApproval(ctx context.Context, req gen.DecideIncidentApprovalRequestObject) (gen.DecideIncidentApprovalResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in, err := s.incidents.DecideApproval(ctx, a, req.IncidentId, req.ApprovalId, b.Decision == gen.IncidentApprovalDecisionDecisionApproved, deref(b.Note))
	if err != nil {
		return nil, err
	}
	return gen.DecideIncidentApproval200JSONResponse(toManagedIncident(in, true)), nil
}

func (s *server) ListIncidentDeadlines(ctx context.Context, req gen.ListIncidentDeadlinesRequestObject) (gen.ListIncidentDeadlinesResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.incidents.ListDeadlines(ctx, a, req.IncidentId)
	if err != nil {
		return nil, err
	}
	items := make([]gen.IncidentDeadline, len(list))
	for i, d := range list {
		items[i] = toDeadline(d)
	}
	return gen.ListIncidentDeadlines200JSONResponse{Items: items}, nil
}

func (s *server) AddIncidentDeadline(ctx context.Context, req gen.AddIncidentDeadlineRequestObject) (gen.AddIncidentDeadlineResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	d, err := s.incidents.AddDeadline(ctx, a, req.IncidentId, incidents.DeadlineInput{Preset: string(b.Preset), Label: deref(b.Label), DueAt: b.DueAt})
	if err != nil {
		return nil, err
	}
	return gen.AddIncidentDeadline201JSONResponse(toDeadline(d)), nil
}

func (s *server) CompleteIncidentDeadline(ctx context.Context, req gen.CompleteIncidentDeadlineRequestObject) (gen.CompleteIncidentDeadlineResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	d, err := s.incidents.CompleteDeadline(ctx, a, req.IncidentId, req.DeadlineId)
	if err != nil {
		return nil, err
	}
	return gen.CompleteIncidentDeadline200JSONResponse(toDeadline(d)), nil
}

func (s *server) ListIncidentAccess(ctx context.Context, req gen.ListIncidentAccessRequestObject) (gen.ListIncidentAccessResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.incidents.ListAccess(ctx, a, req.IncidentId)
	if err != nil {
		return nil, err
	}
	items := make([]gen.IncidentAccessEntry, len(list))
	for i, x := range list {
		items[i] = gen.IncidentAccessEntry{UserId: x.UserID, GrantedBy: x.GrantedBy}
	}
	return gen.ListIncidentAccess200JSONResponse{Items: items}, nil
}

func (s *server) GrantIncidentAccess(ctx context.Context, req gen.GrantIncidentAccessRequestObject) (gen.GrantIncidentAccessResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.GrantAccess(ctx, a, req.IncidentId, req.UserId); err != nil {
		return nil, err
	}
	return gen.GrantIncidentAccess204Response{}, nil
}

func (s *server) RevokeIncidentAccess(ctx context.Context, req gen.RevokeIncidentAccessRequestObject) (gen.RevokeIncidentAccessResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.incidents.RevokeAccess(ctx, a, req.IncidentId, req.UserId); err != nil {
		return nil, err
	}
	return gen.RevokeIncidentAccess204Response{}, nil
}

func (s *server) GetIncidentStats(ctx context.Context, req gen.GetIncidentStatsRequestObject) (gen.GetIncidentStatsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	// The manager counts nothing for a project of another organization; this makes it a 404.
	if err := s.seeProject(ctx, p.ProjectId); err != nil {
		return nil, err
	}
	st, err := s.incidents.Stats(ctx, a, p.ProjectId, p.From, p.To)
	if err != nil {
		return nil, err
	}
	rec := make([]gen.IncidentMonitorCount, len(st.Recurrence))
	for i, r := range st.Recurrence {
		rec[i] = gen.IncidentMonitorCount{MonitorId: r.MonitorID, Incidents: r.Incidents}
	}
	return gen.GetIncidentStats200JSONResponse{From: p.From, To: p.To, Total: st.Total, Open: st.Open, BySeverity: orEmptyMap(st.BySeverity),
		BySource: orEmptyMap(st.BySource), Acknowledge: durations(st.AcknowledgeP50, st.AcknowledgeP90),
		Mitigate: durations(st.MitigateP50, st.MitigateP90), Resolve: durations(st.ResolveP50, st.ResolveP90), Recurrence: rec}, nil
}

func (s *server) ListSecurityFindings(ctx context.Context, req gen.ListSecurityFindingsRequestObject) (gen.ListSecurityFindingsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	if err := s.seeProject(ctx, p.ProjectId); err != nil {
		return nil, err
	}
	page, err := pageOf(p.Limit, p.Cursor)
	if err != nil {
		return nil, err
	}
	f := incidents.FindingFilter{ProjectID: p.ProjectId, IncidentID: p.IncidentId, Page: page}
	if p.Status != nil {
		f.Status = string(*p.Status)
	}
	list, next, err := s.incidents.ListFindings(ctx, a, f)
	if err != nil {
		return nil, err
	}
	items := make([]gen.SecurityFinding, len(list))
	for i, x := range list {
		items[i] = toFinding(x)
	}
	return gen.ListSecurityFindings200JSONResponse{Items: items, NextCursor: nextCursor(next)}, nil
}

func (s *server) GetSecurityFindingStats(ctx context.Context, req gen.GetSecurityFindingStatsRequestObject) (gen.GetSecurityFindingStatsResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	st, err := s.incidents.FindingStats(ctx, a, req.Params.ProjectId)
	if err != nil {
		return nil, err
	}
	b := st.OpenBySeverity
	out := gen.GetSecurityFindingStats200JSONResponse{Total: st.Total, Open: st.Open, Overdue: st.Overdue, Unassigned: st.Unassigned,
		FixedLast30Days: st.Fixed30d, OldestOpenSeconds: st.OldestOpenSeconds}
	out.OpenBySeverity.Critical, out.OpenBySeverity.High, out.OpenBySeverity.Medium = b["critical"], b["high"], b["medium"]
	out.OpenBySeverity.Low, out.OpenBySeverity.Info = b["low"], b["info"]
	return out, nil
}

func (s *server) CreateSecurityFinding(ctx context.Context, req gen.CreateSecurityFindingRequestObject) (gen.CreateSecurityFindingResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.FindingInput{ProjectID: deref(b.ProjectId), Title: b.Title, Description: deref(b.Description), Severity: string(b.Severity),
		CVSSVector: deref(b.CvssVector), CVSSScore: b.CvssScore, Component: deref(b.Component), IncidentID: b.IncidentId,
		DueOn: dateOf(b.DueOn), ReportedBy: deref(b.ReportedBy), AssigneeUserID: b.AssigneeUserId}
	if b.Status != nil {
		in.Status = string(*b.Status)
	}
	f, err := s.incidents.CreateFinding(ctx, a, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateSecurityFinding201JSONResponse(toFinding(f)), nil
}

func (s *server) GetSecurityFinding(ctx context.Context, req gen.GetSecurityFindingRequestObject) (gen.GetSecurityFindingResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	f, err := s.incidents.GetFinding(ctx, a, req.FindingId)
	if err != nil {
		return nil, err
	}
	return gen.GetSecurityFinding200JSONResponse(toFinding(f)), nil
}

// UpdateSecurityFinding merges the sent fields into the finding as read; the manager replaces
// all of them and refuses a stale version, so a concurrent change is never overwritten.
func (s *server) UpdateSecurityFinding(ctx context.Context, req gen.UpdateSecurityFindingRequestObject) (gen.UpdateSecurityFindingResponseObject, error) {
	a, err := s.incidentActor(ctx)
	if err != nil {
		return nil, err
	}
	cur, err := s.incidents.GetFinding(ctx, a, req.FindingId)
	if err != nil {
		return nil, err
	}
	b := req.Body
	in := incidents.FindingInput{Version: b.Version, Title: cur.Title, Description: cur.Description, Severity: cur.Severity, CVSSVector: cur.CVSSVector,
		CVSSScore: cur.CVSSScore, Status: cur.Status, Component: cur.Component, IncidentID: cur.IncidentID, DueOn: cur.DueOn, ReportedBy: cur.ReportedBy, AssigneeUserID: cur.AssigneeUserID}
	set(&in.Title, b.Title)
	set(&in.Description, b.Description)
	set(&in.CVSSVector, b.CvssVector)
	set(&in.Component, b.Component)
	set(&in.ReportedBy, b.ReportedBy)
	if b.Severity != nil {
		in.Severity = string(*b.Severity)
	}
	if b.Status != nil {
		in.Status = string(*b.Status)
	}
	if b.CvssScore != nil {
		in.CVSSScore = b.CvssScore
	}
	if b.IncidentId != nil {
		in.IncidentID = b.IncidentId
	}
	if b.DueOn != nil {
		in.DueOn = dateOf(b.DueOn)
	}
	if b.AssigneeUserId != nil {
		in.AssigneeUserID = b.AssigneeUserId
	}
	for _, c := range deref(b.Clear) {
		switch c {
		case gen.SecurityFindingUpdateClearCvssVector:
			in.CVSSVector = ""
		case gen.SecurityFindingUpdateClearCvssScore:
			in.CVSSScore = nil
		case gen.SecurityFindingUpdateClearComponent:
			in.Component = ""
		case gen.SecurityFindingUpdateClearIncidentId:
			in.IncidentID = nil
		case gen.SecurityFindingUpdateClearDueOn:
			in.DueOn = nil
		case gen.SecurityFindingUpdateClearAssigneeUserId:
			in.AssigneeUserID = nil
		}
	}
	f, err := s.incidents.UpdateFinding(ctx, a, req.FindingId, in)
	if err != nil {
		return nil, err
	}
	return gen.UpdateSecurityFinding200JSONResponse(toFinding(f)), nil
}

// toManagedIncident maps an incident; detail adds the linked monitors, pages and tags, which only
// the operations on one incident read.
func toManagedIncident(in incidents.Incident, detail bool) gen.ManagedIncident {
	out := gen.ManagedIncident{Id: in.ID, Source: gen.IncidentSource(in.Source), Status: gen.IncidentStatus(in.Status), ProjectId: in.ProjectID,
		Number: in.Number, Title: in.Title, PublicTitle: nonEmpty(in.PublicTitle), Summary: in.Summary, CommanderUserId: in.CommanderUserID,
		CreatedBy: in.CreatedBy, StartedAt: in.StartedAt, DetectedAt: in.DetectedAt, AcknowledgedAt: in.AcknowledgedAt, MitigatedAt: in.MitigatedAt,
		ResolvedAt: in.ResolvedAt, ResolveReason: nonEmpty(in.ResolveReason), AwareAt: in.AwareAt, Visibility: gen.IncidentVisibility(in.Visibility),
		Reason: nonEmpty(in.Reason), MonitorId: in.MonitorID, SpeculaId: in.SpeculaID, CreatedAt: in.CreatedAt, UpdatedAt: in.UpdatedAt, Version: in.Version, ArchivedAt: in.ArchivedAt, MergedIntoId: in.MergedIntoID}
	if in.Number != nil {
		kind := gen.ManagedIncidentNumberKind(in.NumberKind)
		out.NumberKind = &kind
	}
	if in.Severity != "" {
		sev := gen.IncidentSeverity(in.Severity)
		out.Severity = &sev
	}
	pending := make([]gen.IncidentApprovalKind, len(in.PendingApprovals))
	for i, k := range in.PendingApprovals {
		pending[i] = gen.IncidentApprovalKind(k)
	}
	out.PendingApprovals = &pending
	if in.PostmortemStatus != "" {
		st := gen.PostmortemStatus(in.PostmortemStatus)
		out.PostmortemStatus = &st
	}
	if detail {
		monitorIDs, pageIDs, tags, projectIDs := orEmpty(in.MonitorIDs), orEmpty(in.PageIDs), orEmpty(in.Tags), orEmpty(in.AffectedProjectIDs)
		out.MonitorIds, out.StatusPageIds, out.Tags, out.AffectedProjectIds = &monitorIDs, &pageIDs, &tags, &projectIDs
		shownPageIDs, excludedPageIDs := orEmpty(in.ShownPageIDs), orEmpty(in.ExcludedPageIDs)
		out.ShownStatusPageIds, out.ExcludedStatusPageIds = &shownPageIDs, &excludedPageIDs
		refs := gen.IncidentReferences{Monitors: []gen.IncidentMonitorReference{}, Projects: []gen.IncidentReference{}, StatusPages: []gen.IncidentReference{}}
		for _, m := range in.Refs.Monitors {
			refs.Monitors = append(refs.Monitors, gen.IncidentMonitorReference{Id: m.ID, Name: m.Name, ProjectId: m.ProjectID, ProjectName: m.ProjectName})
		}
		for _, p := range in.Refs.Projects {
			refs.Projects = append(refs.Projects, gen.IncidentReference{Id: p.ID, Name: p.Name})
		}
		for _, p := range in.Refs.StatusPages {
			refs.StatusPages = append(refs.StatusPages, gen.IncidentReference{Id: p.ID, Name: p.Name})
		}
		out.References = &refs
		approvals := make([]gen.IncidentApproval, len(in.Approvals))
		for i, ap := range in.Approvals {
			approvals[i] = gen.IncidentApproval{Id: ap.ID, Kind: gen.IncidentApprovalKind(ap.Kind), Status: gen.IncidentApprovalStatus(ap.Status), RequestedFrom: ap.RequestedFrom,
				Note: ap.Note, RequestedBy: ap.RequestedBy, RequestedByName: nonEmpty(ap.RequestedByName), RequestedAt: ap.RequestedAt,
				DecidedBy: ap.DecidedBy, DecidedByName: nonEmpty(ap.DecidedByName), DecidedAt: ap.DecidedAt, DecisionNote: ap.DecisionNote}
		}
		out.Approvals = &approvals
		impacts := make(map[string]gen.StatusPageImpact, len(in.PageImpacts))
		for id, v := range in.PageImpacts {
			impacts[id.String()] = gen.StatusPageImpact(v)
		}
		out.StatusPageImpacts = &impacts
	}
	return out
}

func toIncidentEvent(e incidents.Event) gen.IncidentEvent {
	data := e.Data
	if data == nil {
		data = map[string]any{}
	}
	return gen.IncidentEvent{Id: e.ID, IncidentId: e.IncidentID, At: e.At, Kind: e.Kind, Audience: gen.IncidentAudience(e.Audience),
		ActorUserId: e.ActorUserID, ActorLabel: e.ActorLabel, Body: e.Body, Data: data, RedactedAt: e.RedactedAt, RedactedBy: e.RedactedBy}
}

func toFollowup(f incidents.Followup) gen.IncidentFollowup {
	return gen.IncidentFollowup{Id: f.ID, IncidentId: f.IncidentID, FindingId: f.FindingID, Title: f.Title, OwnerUserId: f.OwnerUserID, Status: gen.IncidentFollowupStatus(f.Status),
		DueOn: toDate(f.DueOn), ExternalUrl: nonEmpty(f.ExternalURL), Notes: f.Notes, CreatedBy: f.CreatedBy, CreatedAt: f.CreatedAt,
		UpdatedAt: f.UpdatedAt, CompletedAt: f.CompletedAt}
}

func toPostmortem(p incidents.Postmortem) gen.Postmortem {
	return gen.Postmortem{Id: p.ID, IncidentId: p.IncidentID, Status: gen.PostmortemStatus(p.Status), BodyMd: p.BodyMD, PublicBodyMd: p.PublicBodyMD,
		TemplateVersion: p.TemplateVersion, PublishedAt: p.PublishedAt, CreatedBy: p.CreatedBy, UpdatedBy: p.UpdatedBy, CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt, Version: p.Version}
}

func toDeadline(d incidents.Deadline) gen.IncidentDeadline {
	return gen.IncidentDeadline{Id: d.ID, IncidentId: d.IncidentID, Label: d.Label, Preset: gen.IncidentDeadlinePreset(d.Preset), DueAt: d.DueAt,
		DoneAt: d.DoneAt, DoneBy: d.DoneBy, CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt}
}

func toFinding(f incidents.Finding) gen.SecurityFinding {
	return gen.SecurityFinding{Id: f.ID, ProjectId: f.ProjectID, Number: f.Number, Title: f.Title, Description: f.Description,
		Severity: gen.SecurityFindingSeverity(f.Severity), CvssVector: nonEmpty(f.CVSSVector), CvssScore: f.CVSSScore,
		Status: gen.SecurityFindingStatus(f.Status), Component: nonEmpty(f.Component), IncidentId: f.IncidentID, DueOn: toDate(f.DueOn),
		ReportedBy: f.ReportedBy, CreatedBy: f.CreatedBy, AssigneeUserId: f.AssigneeUserID, CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt, Version: f.Version,
		OpenFollowups: f.OpenFollowups, OverdueFollowups: f.OverdueFollowups}
}

func durations(p50, p90 *time.Duration) gen.IncidentDurations {
	return gen.IncidentDurations{P50Seconds: seconds(p50), P90Seconds: seconds(p90)}
}

func seconds(d *time.Duration) *int {
	if d == nil {
		return nil
	}
	n := int(d.Seconds())
	return &n
}

func dateOf(d *openapi_types.Date) *time.Time {
	if d == nil {
		return nil
	}
	return &d.Time
}

func toDate(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	return &openapi_types.Date{Time: *t}
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func orEmptyMap(m map[string]int) map[string]int {
	if m == nil {
		return map[string]int{}
	}
	return m
}

func set(dst *string, v *string) {
	if v != nil {
		*dst = *v
	}
}
