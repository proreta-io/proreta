package auth

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/proreta-io/proreta/backend/internal/auth/authdb"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/db"
	"github.com/proreta-io/proreta/backend/internal/platform/validation"
)

var (
	// ErrOrganizationsChanged means the deletion would delete an organization the user did not confirm.
	ErrOrganizationsChanged = errors.New("auth: an organization to delete was not confirmed")
	// ErrDeleteSystemAdmin means the configured system admin cannot delete its account.
	ErrDeleteSystemAdmin = errors.New("auth: the system admin cannot be deleted")
	// ErrDeletePlatformAdmin means a platform admin cannot delete its account; the flag is revoked first.
	ErrDeletePlatformAdmin = errors.New("auth: a platform admin cannot be deleted")
)

// AccountDeletionError is ErrLastOwner or ErrOrganizationsChanged when a user deletes its own
// account: Organizations names the organizations (comma separated) that stopped it.
type AccountDeletionError struct {
	Reason        error
	Organizations string
}

func (e *AccountDeletionError) Error() string { return e.Reason.Error() + ": " + e.Organizations }
func (e *AccountDeletionError) Unwrap() error { return e.Reason }

// AccountDeletionOrganization is an organization the user owns alone. NeedsOwner: it stops the
// deletion of the account, otherwise it is deleted with it.
type AccountDeletionOrganization struct {
	ID         uuid.UUID
	Name       string
	NeedsOwner bool
}

// AccountDeletion lists what deleting the account means for the user's organizations.
func (s *Service) AccountDeletion(ctx context.Context, userID uuid.UUID) ([]AccountDeletionOrganization, error) {
	var out []AccountDeletionOrganization
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT tenant_id, name, needs_owner FROM auth_account_deletion($1)`, userID)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[AccountDeletionOrganization])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("auth: account deletion: %w", err)
	}
	return out, nil
}

// DeleteAccountInput is a user deleting its own account. Current is empty when the user left the
// password out; Confirmed are the organizations the user agreed to delete.
type DeleteAccountInput struct {
	Current   string
	Confirmed []uuid.UUID
	IP        netip.Addr
}

// DeleteAccount erases the user p through auth_delete_account, which checks the guards and writes the
// audit rows. The user proves the identity by the rule of ChangePassword: the current password, with
// the same limiters and hashing queue, or a session a provider sign-in has just opened.
func (s *Service) DeleteAccount(ctx context.Context, p Principal, in DeleteAccountInput) error {
	var cred authdb.GetUserCredentialRow
	fresh := false
	err := db.WithTenantTx(ctx, s.pool, p.TenantID, func(tx pgx.Tx) error {
		q := authdb.New(tx)
		var err error
		if cred, err = q.GetUserCredential(ctx, p.UserID); err != nil || in.Current != "" {
			return err
		}
		fresh, err = s.freshFromProvider(ctx, q, p)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && cred.Status != userStatusActive {
		return ErrUnauthenticated
	}
	if err != nil {
		return fmt.Errorf("auth: delete account: get user: %w", err)
	}
	if !fresh {
		if err := s.checkOwnPassword(ctx, p, cred, in); err != nil {
			return err
		}
	}

	erase := func(tx pgx.Tx) error {
		u, err := authdb.New(tx).LockUserForPasswordChange(ctx, p.UserID)
		if err != nil {
			return fmt.Errorf("lock user: %w", err)
		}
		if u.Status != userStatusActive {
			return ErrUnauthenticated
		}
		if !fresh && (u.PasswordHash == nil || *u.PasswordHash != *cred.PasswordHash) {
			return errCredentialChanged
		}
		var ip *netip.Addr
		if in.IP.IsValid() {
			ip = &in.IP
		}
		_, err = tx.Exec(ctx, `SELECT auth_delete_account($1, $2, $3, $4)`, p.UserID, p.SessionID, in.Confirmed, ip)
		return err
	}
	var pgErr *pgconn.PgError
	err = db.WithTenantTx(ctx, s.pool, p.TenantID, erase)
	// A member or quota change of the same person locks the organization first and then the user, for
	// the audit row. It finishes once the deadlock (40P01) has rolled this transaction back.
	if errors.As(err, &pgErr) && pgErr.Code == "40P01" {
		err = db.WithTenantTx(ctx, s.pool, p.TenantID, erase)
	}
	switch {
	case errors.Is(err, ErrUnauthenticated):
		return ErrUnauthenticated
	case errors.Is(err, errCredentialChanged):
		return wrongOwnPassword()
	}
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "PRU01":
			return ErrUnauthenticated
		case "PRU02":
			return ErrDeleteSystemAdmin
		case "PRU03":
			return ErrDeletePlatformAdmin
		case "PRU04":
			return &AccountDeletionError{Reason: ErrLastOwner, Organizations: pgErr.Detail}
		case "PRU05":
			return &AccountDeletionError{Reason: ErrOrganizationsChanged, Organizations: pgErr.Detail}
		}
	}
	if err != nil {
		return fmt.Errorf("auth: delete account: %w", err)
	}
	s.log.InfoContext(ctx, "account deleted by its user", "user_id", p.UserID)
	return nil
}

// checkOwnPassword verifies the current password. A wrong one stays counted in the limiters.
func (s *Service) checkOwnPassword(ctx context.Context, p Principal, cred authdb.GetUserCredentialRow, in DeleteAccountInput) error {
	if !s.passwordAllowed(cred.Email) {
		return ErrPasswordLoginDisabled
	}
	if cred.PasswordHash == nil {
		return ErrNoPassword
	}
	if in.Current == "" {
		var verr validation.Error
		verr.Add("currentPassword", "is required")
		return verr.Err()
	}
	refund, err := s.reservePasswordCheck(in.IP, p.UserID)
	if err != nil {
		s.log.WarnContext(ctx, "account deletion rate limited")
		return err
	}
	current, err := crypto.ParseArgon2idHash(*cred.PasswordHash)
	if err != nil {
		refund()
		return fmt.Errorf("auth: delete account: stored hash: %w", err)
	}
	if err := s.acquireHash(ctx); err != nil {
		refund()
		return err
	}
	match := current.Verify(in.Current)
	<-s.hashSem
	if !match {
		s.log.WarnContext(ctx, "account deletion with a wrong current password", "user_id", p.UserID)
		return wrongOwnPassword()
	}
	refund()
	return nil
}

func wrongOwnPassword() error {
	var verr validation.Error
	verr.Add("currentPassword", "is not correct")
	return verr.Err()
}
