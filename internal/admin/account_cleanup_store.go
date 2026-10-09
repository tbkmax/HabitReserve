package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"app/internal/accountcleanup"

	"github.com/jackc/pgx/v5"
)

func (s *DatabaseStore) AccountPolicy(ctx context.Context) (accountcleanup.Policy, error) {
	var value accountcleanup.Policy
	err := s.pool.QueryRow(ctx, `SELECT enabled,inactivity_days,updated_at FROM account_auto_delete_policy WHERE id=1`).Scan(&value.Enabled, &value.InactivityDays, &value.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return value, ErrNotFound
	}
	if err != nil {
		return value, fmt.Errorf("query account cleanup policy: %w", err)
	}
	return value, nil
}

func (s *DatabaseStore) UpdateAccountPolicy(ctx context.Context, actor Administrator, policy accountcleanup.Policy, requestID string) error {
	if !Can(actor.Role, CapPolicyManage) {
		return ErrForbidden
	}
	if policy.InactivityDays < 30 || policy.InactivityDays > 3650 {
		return fmt.Errorf("inactivity period must be between 30 and 3650 days")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account policy update: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `UPDATE account_auto_delete_policy SET enabled=$1,inactivity_days=$2,updated_at=NOW() WHERE id=1`, policy.Enabled, policy.InactivityDays); err != nil {
		return fmt.Errorf("update account policy: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events (actor_admin_id,actor_label,action,target_type,target_label,result,reason,request_id) VALUES ($1,$2,'account_cleanup.policy_update','policy','account cleanup','success',$3,$4)`, actor.ID, actor.Email, fmt.Sprintf("enabled=%t inactivity_days=%d", policy.Enabled, policy.InactivityDays), requestID); err != nil {
		return fmt.Errorf("audit account policy: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *DatabaseStore) Whitelist(ctx context.Context) ([]accountcleanup.WhitelistEntry, error) {
	rows, err := s.pool.Query(ctx, `SELECT w.user_id,us.display_name,u.email,w.reason,u.is_demo,w.created_at FROM account_auto_delete_whitelist w JOIN users u ON u.id=w.user_id JOIN user_settings us ON us.user_id=u.id ORDER BY w.created_at`)
	if err != nil {
		return nil, fmt.Errorf("query account whitelist: %w", err)
	}
	defer rows.Close()
	values := make([]accountcleanup.WhitelistEntry, 0)
	for rows.Next() {
		var value accountcleanup.WhitelistEntry
		if err := rows.Scan(&value.UserID, &value.Username, &value.Email, &value.Reason, &value.Protected, &value.CreatedAt); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

func (s *DatabaseStore) AddWhitelist(ctx context.Context, actor Administrator, userID int64, reason, requestID string) error {
	if !Can(actor.Role, CapWhitelistManage) {
		return ErrForbidden
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 1 || len([]rune(reason)) > 500 {
		return fmt.Errorf("reason must be between 1 and 500 characters")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var label string
	var demo bool
	if err := tx.QueryRow(ctx, `SELECT us.display_name,u.is_demo FROM users u JOIN user_settings us ON us.user_id=u.id WHERE u.id=$1`, userID).Scan(&label, &demo); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if demo {
		return ErrProtectedUser
	}
	if _, err := tx.Exec(ctx, `INSERT INTO account_auto_delete_whitelist (user_id,reason) VALUES ($1,$2) ON CONFLICT (user_id) DO UPDATE SET reason=EXCLUDED.reason`, userID, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events (actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id) VALUES ($1,$2,'account_cleanup.whitelist_add','user',$3,$4,'success',$5,$6)`, actor.ID, actor.Email, userID, label, reason, requestID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *DatabaseStore) RemoveWhitelist(ctx context.Context, actor Administrator, userID int64, requestID string) error {
	if !Can(actor.Role, CapWhitelistManage) {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin whitelist removal: %w", err)
	}
	defer tx.Rollback(ctx)
	command, err := tx.Exec(ctx, `DELETE FROM account_auto_delete_whitelist WHERE user_id=$1 AND EXISTS (SELECT 1 FROM users WHERE id=$1 AND NOT is_demo)`, userID)
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,result,request_id)
		VALUES ($1,$2,'account_cleanup.whitelist_remove','user',$3,'success',$4)`, actor.ID, actor.Email, userID, requestID); err != nil {
		return fmt.Errorf("audit whitelist removal: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *DatabaseStore) AccountCleanupPreview(ctx context.Context) (accountcleanup.Report, error) {
	var value accountcleanup.Report
	if err := s.pool.QueryRow(ctx, `SELECT p.enabled,p.inactivity_days,COUNT(u.id) FROM account_auto_delete_policy p LEFT JOIN users u ON NOT u.is_demo AND u.suspended_at IS NULL AND u.deletion_due_at IS NULL AND u.last_seen_at < NOW() - make_interval(days => p.inactivity_days) AND NOT EXISTS (SELECT 1 FROM account_auto_delete_whitelist w WHERE w.user_id=u.id) WHERE p.id=1 GROUP BY p.enabled,p.inactivity_days`).Scan(&value.Enabled, &value.InactivityDays, &value.Eligible); err != nil {
		return value, err
	}
	value.RanAt = time.Now().UTC()
	return value, nil
}
