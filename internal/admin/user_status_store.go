package admin

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (s *DatabaseStore) SuspendUser(ctx context.Context, actor Administrator, id int64, reason, requestID string) error {
	if !Can(actor.Role, CapUsersSuspend) {
		return ErrForbidden
	}
	return s.changeUserStatus(ctx, actor, id, reason, requestID, true)
}

func (s *DatabaseStore) RestoreUser(ctx context.Context, actor Administrator, id int64, reason, requestID string) error {
	if !Can(actor.Role, CapUsersRestore) {
		return ErrForbidden
	}
	return s.changeUserStatus(ctx, actor, id, reason, requestID, false)
}

func (s *DatabaseStore) changeUserStatus(ctx context.Context, actor Administrator, id int64, reason, requestID string, suspend bool) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account status update: %w", err)
	}
	defer tx.Rollback(ctx)
	var username string
	var demo bool
	var suspended, deletionPending bool
	err = tx.QueryRow(ctx, `SELECT us.display_name,u.is_demo,u.suspended_at IS NOT NULL,u.deletion_due_at IS NOT NULL
		FROM users u JOIN user_settings us ON us.user_id=u.id WHERE u.id=$1 FOR UPDATE OF u`, id).Scan(&username, &demo, &suspended, &deletionPending)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load account status: %w", err)
	}
	if demo {
		return ErrProtectedUser
	}
	if deletionPending && !suspend && !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	if suspend && (suspended || deletionPending) || !suspend && !suspended && !deletionPending {
		return ErrStatusConflict
	}
	if suspend {
		if err := settleUserTimer(ctx, tx, id); err != nil {
			return err
		}
	}
	action := "user.restore"
	query := `UPDATE users SET suspended_at=NULL,deletion_due_at=NULL WHERE id=$1`
	if suspend {
		action = "user.suspend"
		query = `UPDATE users SET suspended_at=NOW() WHERE id=$1`
	}
	if _, err := tx.Exec(ctx, query, id); err != nil {
		return fmt.Errorf("update account status: %w", err)
	}
	if err := recordAudit(ctx, tx, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: action, TargetType: "user", TargetID: &id, TargetLabel: username, Result: "success", Reason: reason, RequestID: requestID}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account status: %w", err)
	}
	return nil
}
