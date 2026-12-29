// Package invites revokes invitation links when the person who created them loses the right to
// create them. It is apart from auth so that projects, which auth imports, can use it too.
package invites

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/auth/authdb"
	"github.com/proreta-io/proreta/backend/internal/authz"
)

// RevokeUnheld revokes the open links of creator that creator, with the roles it carries now, could
// not create any more: all of them, or only those into project when it is set. A platform admin
// keeps every link. The caller holds the tenant row lock, so no link is created or accepted meanwhile.
func RevokeUnheld(ctx context.Context, tx pgx.Tx, tenantID uuid.UUID, creator authz.Actor, project *uuid.UUID) error {
	q := authdb.New(tx)
	open, err := q.ListOpenInvitationsCreatedBy(ctx, authdb.ListOpenInvitationsCreatedByParams{TenantID: tenantID, UserID: creator.UserID, ProjectID: project})
	if err != nil {
		return fmt.Errorf("list open invitations: %w", err)
	}
	var ids []uuid.UUID
	for _, inv := range open {
		held := authz.CanInvite(creator, authz.Role(inv.Role))
		if inv.ProjectID != nil {
			held = authz.CanManageIn(creator, *inv.ProjectID, "", authz.Role(inv.Role))
		}
		if !held {
			ids = append(ids, inv.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := q.RevokeInvitations(ctx, authdb.RevokeInvitationsParams{TenantID: tenantID, Ids: ids}); err != nil {
		return fmt.Errorf("revoke invitations: %w", err)
	}
	return nil
}
