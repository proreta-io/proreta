package api

import (
	"context"

	"github.com/proreta-io/proreta/backend/internal/admin"
	"github.com/proreta-io/proreta/backend/internal/api/gen"
)

func (s *server) AdminListAuditLog(ctx context.Context, req gen.AdminListAuditLogRequestObject) (gen.AdminListAuditLogResponseObject, error) {
	a, err := s.adminActor(ctx)
	if err != nil {
		return nil, err
	}
	p := req.Params
	page, err := pageOf(p.Limit, p.Cursor)
	if err != nil {
		return nil, err
	}
	list, next, err := s.admin.ListAuditLog(ctx, a, admin.AuditFilter{OrganizationID: p.OrganizationId, Action: p.Action,
		EntityType: p.EntityType, EntityID: p.EntityId, ActorUserID: p.ActorUserId, From: p.From, To: p.To}, page)
	if err != nil {
		return nil, err
	}
	out := gen.AdminListAuditLog200JSONResponse{Items: make([]gen.AdminAuditEntry, 0, len(list)), NextCursor: nextCursor(next)}
	for _, e := range list {
		item := gen.AdminAuditEntry{Id: e.ID, CreatedAt: e.CreatedAt, OrganizationId: e.OrganizationID, OrganizationSlug: e.OrganizationSlug,
			OrganizationName: e.OrganizationName, ActorUserId: e.ActorUserID, ActorLogin: e.ActorLogin, ActorDisplayName: e.ActorDisplayName,
			ActorDeleted: e.ActorDeleted, Action: e.Action, EntityType: e.EntityType, EntityId: e.EntityID, Metadata: e.Metadata}
		if e.IP != nil {
			ip := e.IP.String()
			item.Ip = &ip
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}
