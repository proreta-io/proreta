package api

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/proreta-io/proreta/backend/internal/api/gen"
	"github.com/proreta-io/proreta/backend/internal/entitlements"
	"github.com/proreta-io/proreta/backend/internal/oncall"
)

func (s *server) oncallActor(ctx context.Context) (oncall.Actor, error) {
	a, err := s.projectActor(ctx)
	if err != nil {
		return oncall.Actor{}, err
	}
	return oncall.Actor{TenantID: a.TenantID, IP: a.IP, Access: a.Access}, nil
}

func (s *server) ListOnCallSchedules(ctx context.Context, _ gen.ListOnCallSchedulesRequestObject) (gen.ListOnCallSchedulesResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.oncall.List(ctx, a)
	if err != nil {
		return nil, err
	}
	out := gen.ListOnCallSchedules200JSONResponse{Items: make([]gen.OnCallSchedule, len(list))}
	for i, sc := range list {
		out.Items[i] = toOnCallSchedule(sc)
	}
	return out, nil
}

func (s *server) ListOnCallContacts(ctx context.Context, _ gen.ListOnCallContactsRequestObject) (gen.ListOnCallContactsResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	ids, bot, err := s.telegram.LinkedMembers(ctx, a.TenantID)
	if err != nil {
		return nil, err
	}
	if ids == nil {
		ids = []uuid.UUID{}
	}
	return gen.ListOnCallContacts200JSONResponse{TelegramBot: bot, TelegramUserIds: ids}, nil
}

func (s *server) GetOnCallSchedule(ctx context.Context, req gen.GetOnCallScheduleRequestObject) (gen.GetOnCallScheduleResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.oncall.Get(ctx, a, req.ScheduleId)
	if err != nil {
		return nil, err
	}
	return gen.GetOnCallSchedule200JSONResponse(toOnCallSchedule(sc)), nil
}

func (s *server) CreateOnCallSchedule(ctx context.Context, req gen.CreateOnCallScheduleRequestObject) (gen.CreateOnCallScheduleResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	in, err := fromOnCallShifts(req.Body.Rotation.TimeZone, req.Body.Rotation.Shifts)
	if err != nil {
		return nil, err
	}
	sc, err := s.oncall.Create(ctx, a, req.Body.Name, in)
	if err != nil {
		return nil, err
	}
	return gen.CreateOnCallSchedule201JSONResponse(toOnCallSchedule(sc)), nil
}

func (s *server) UpdateOnCallSchedule(ctx context.Context, req gen.UpdateOnCallScheduleRequestObject) (gen.UpdateOnCallScheduleResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	var in *oncall.RotationInput
	if r := req.Body.Rotation; r != nil {
		rotation, err := fromOnCallShifts(r.TimeZone, r.Shifts)
		if err != nil {
			return nil, err
		}
		rotation.StartsAt = r.StartsAt
		in = &rotation
	}
	c := oncall.Changes{Name: req.Body.Name, Main: req.Body.Main, Rotation: in}
	if p := req.Body.AutomaticPage; p != nil {
		if p.Enabled {
			if err := requireFeature(ctx, s.entitlements, a.TenantID, entitlements.IncidentManagement); err != nil {
				return nil, err
			}
		}
		c.AutoPage = &oncall.AutoPage{Enabled: p.Enabled, DelayMinutes: p.DelayMinutes}
	}
	sc, err := s.oncall.Update(ctx, a, req.ScheduleId, c)
	if err != nil {
		return nil, err
	}
	return gen.UpdateOnCallSchedule200JSONResponse(toOnCallSchedule(sc)), nil
}

func (s *server) DeleteOnCallSchedule(ctx context.Context, req gen.DeleteOnCallScheduleRequestObject) (gen.DeleteOnCallScheduleResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.oncall.Delete(ctx, a, req.ScheduleId); err != nil {
		return nil, err
	}
	return gen.DeleteOnCallSchedule204Response{}, nil
}

func (s *server) CreateOnCallOverride(ctx context.Context, req gen.CreateOnCallOverrideRequestObject) (gen.CreateOnCallOverrideResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.oncall.AddOverride(ctx, a, req.ScheduleId, oncall.Override{UserID: req.Body.UserId, StartsAt: req.Body.StartsAt, EndsAt: req.Body.EndsAt})
	if err != nil {
		return nil, err
	}
	return gen.CreateOnCallOverride201JSONResponse(toOnCallSchedule(sc)), nil
}

func (s *server) DeleteOnCallOverride(ctx context.Context, req gen.DeleteOnCallOverrideRequestObject) (gen.DeleteOnCallOverrideResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.oncall.DeleteOverride(ctx, a, req.ScheduleId, req.OverrideId); err != nil {
		return nil, err
	}
	return gen.DeleteOnCallOverride204Response{}, nil
}

func (s *server) GetProjectOnCall(ctx context.Context, req gen.GetProjectOnCallRequestObject) (gen.GetProjectOnCallResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.oncall.ForProject(ctx, a, req.ProjectId)
	if err != nil {
		return nil, err
	}
	return gen.GetProjectOnCall200JSONResponse(toProjectOnCall(sc)), nil
}

func (s *server) SetProjectOnCall(ctx context.Context, req gen.SetProjectOnCallRequestObject) (gen.SetProjectOnCallResponseObject, error) {
	a, err := s.oncallActor(ctx)
	if err != nil {
		return nil, err
	}
	sc, err := s.oncall.SelectForProject(ctx, a, req.ProjectId, req.Body.ScheduleId)
	if err != nil {
		return nil, err
	}
	return gen.SetProjectOnCall200JSONResponse(toProjectOnCall(sc)), nil
}

// fromOnCallShifts maps the shifts of a request; the contract has checked their shape.
func fromOnCallShifts(zone string, shifts []gen.OnCallShift) (oncall.RotationInput, error) {
	in := oncall.RotationInput{TimeZone: zone, Shifts: make([]oncall.Shift, len(shifts))}
	for i, s := range shifts {
		start, err := time.Parse("15:04", s.Start)
		if err != nil {
			return in, &badRequestError{detail: "start is not a time"}
		}
		end, err := time.Parse("15:04", s.End)
		if err != nil {
			return in, &badRequestError{detail: "end is not a time"}
		}
		in.Shifts[i] = oncall.Shift{Name: s.Name, Start: start.Hour()*60 + start.Minute(), End: end.Hour()*60 + end.Minute(),
			Days: s.Days, People: s.UserIds, TurnDays: s.TurnDays, FirstDay: s.FirstDay.Time}
	}
	return in, nil
}

func toOnCallSchedule(sc oncall.Schedule) gen.OnCallSchedule {
	out := gen.OnCallSchedule{Id: sc.ID, Name: sc.Name, Main: sc.Main, AutomaticPage: gen.OnCallAutomaticPage{Enabled: sc.Enabled, DelayMinutes: sc.DelayMinutes}, Current: toOnCallRotation(sc.Current), Now: toOnCallNow(sc.Now),
		Overrides: make([]gen.OnCallOverride, len(sc.Overrides)), ProjectIds: sc.ProjectIDs, People: []gen.OnCallPerson{}}
	if sc.Planned != nil {
		p := toOnCallRotation(*sc.Planned)
		out.Planned = &p
	}
	for i, o := range sc.Overrides {
		out.Overrides[i] = gen.OnCallOverride{Id: o.ID, UserId: o.UserID, StartsAt: o.StartsAt, EndsAt: o.EndsAt}
	}
	if out.ProjectIds == nil {
		out.ProjectIds = []uuid.UUID{}
	}
	for _, p := range sc.SortedPeople() {
		out.People = append(out.People, toOnCallPerson(p))
	}
	return out
}

func toOnCallRotation(r oncall.Settings) gen.OnCallRotation {
	clockTime := func(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }
	out := gen.OnCallRotation{TimeZone: r.Location.String(), StartsAt: r.StartsAt,
		Shifts: make([]gen.OnCallShift, len(r.Shifts)), Gaps: make([]gen.OnCallInterval, len(r.Gaps))}
	for i, s := range r.Shifts {
		out.Shifts[i] = gen.OnCallShift{Name: s.Name, Start: clockTime(s.Start), End: clockTime(s.End), Days: s.Days,
			UserIds: s.People, TurnDays: s.TurnDays, FirstDay: openapi_types.Date{Time: s.FirstDay}}
	}
	for i, g := range r.Gaps {
		out.Gaps[i] = gen.OnCallInterval{From: g.From, To: g.To}
	}
	return out
}

func toOnCallPerson(p oncall.Person) gen.OnCallPerson {
	return gen.OnCallPerson{UserId: p.ID, DisplayName: p.Name, Available: p.Available}
}

func toOnCallNow(n oncall.Now) gen.OnCallNow {
	out := gen.OnCallNow{Until: n.Until}
	if n.Duty != nil {
		p := toOnCallPerson(n.Person)
		out.Person = &p
		if out.Override = n.Duty.OverrideID != nil; !out.Override {
			out.Shift = &n.Duty.Shift
		}
	}
	return out
}

// toProjectOnCall shows a project only who is on call now: a reader with nothing but a project role
// does not see the other people of the organization.
func toProjectOnCall(sc *oncall.Schedule) gen.ProjectOnCall {
	var out gen.ProjectOnCall
	if sc == nil {
		return out
	}
	now := toOnCallNow(sc.Now)
	out.Now = &now
	out.Schedule = &gen.OnCallScheduleRef{Id: sc.ID, Name: sc.Name, TimeZone: sc.Current.Location.String()}
	return out
}
