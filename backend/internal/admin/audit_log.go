package admin

import (
	"context"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/pagecursor"
)

// AuditEntry is one audit row of any organization. The actor is nil when no signed-in user acted;
// its login and display name are nil for a deleted account too.
type AuditEntry struct {
	ID               uuid.UUID
	CreatedAt        time.Time
	OrganizationID   uuid.UUID
	OrganizationSlug string
	OrganizationName string
	ActorUserID      *uuid.UUID
	ActorLogin       *string
	ActorDisplayName *string
	ActorDeleted     bool
	Action           string
	EntityType       string
	EntityID         *string
	IP               *netip.Addr
	Metadata         map[string]any
}

// AuditFilter narrows the audit log; a nil field matches everything. An Action that ends with a dot
// matches every action that starts with it. From is inclusive, To exclusive.
type AuditFilter struct {
	OrganizationID *uuid.UUID
	Action         *string
	EntityType     *string
	EntityID       *string
	ActorUserID    *uuid.UUID
	From, To       *time.Time
}

// ListAuditLog returns one page of the audit rows of every organization, newest first, and the
// cursor of the next page.
func (s *Service) ListAuditLog(ctx context.Context, actor Actor, f AuditFilter, page pagecursor.Page) ([]AuditEntry, string, error) {
	var beforeAt *time.Time
	var beforeID *uuid.UUID
	if page.After != nil {
		beforeAt, beforeID = &page.After.At, &page.After.ID
	}
	var out []AuditEntry
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, created_at, organization_id, organization_slug, organization_name, actor_user_id, actor_login,
			actor_display_name, actor_deleted, action, entity_type, entity_id, ip, metadata
			FROM admin_audit_log_list($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			actor.UserID, f.OrganizationID, f.Action, f.EntityType, f.EntityID, f.ActorUserID, f.From, f.To, beforeAt, beforeID, page.Size())
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
		return err
	})
	if err != nil {
		return nil, "", mapError("list audit log", err)
	}
	out, next := pagecursor.Trim(page, out, func(e AuditEntry) pagecursor.Position {
		return pagecursor.Position{At: e.CreatedAt, ID: e.ID}
	})
	return out, next, nil
}
