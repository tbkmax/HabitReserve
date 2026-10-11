package admin

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *DatabaseStore) Users(ctx context.Context, search string, page, pageSize int, sort, direction string) (UserPage, error) {
	pattern := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
	orderColumn := "u.created_at"
	switch sort {
	case "id":
		orderColumn = "u.id"
	case "status":
		orderColumn = "CASE WHEN u.is_demo OR w.user_id IS NOT NULL THEN 0 WHEN NOT p.enabled THEN 1 ELSE 2 END"
	}
	orderDirection := "DESC"
	if direction == "asc" {
		orderDirection = "ASC"
	}
	result := UserPage{Users: make([]UserSummary, 0), Page: page, PageSize: pageSize}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users u JOIN user_settings us ON us.user_id=u.id
		WHERE $1='%%' OR LOWER(u.email) LIKE $1 OR LOWER(u.login_name) LIKE $1 OR LOWER(us.display_name) LIKE $1`, pattern).Scan(&result.TotalUsers); err != nil {
		return UserPage{}, fmt.Errorf("count admin users: %w", err)
	}
	query := `SELECT u.id,u.login_name,COALESCE(u.email,''),u.created_at,
		GREATEST(u.created_at,u.last_seen_at,us.updated_at,COALESCE(activity.last_session,u.created_at),COALESCE(messages.last_message,u.created_at)),
		CASE WHEN u.is_demo OR w.user_id IS NOT NULL THEN 'protected' WHEN NOT p.enabled THEN 'auto_delete_off' ELSE 'active' END,
		CASE WHEN u.deletion_due_at IS NOT NULL THEN 'deletion_pending' WHEN u.suspended_at IS NOT NULL THEN 'suspended' ELSE 'active' END,u.deletion_due_at,
		u.is_demo,u.can_self_delete,COALESCE(ls.work_seconds,0),COALESCE(ls.play_seconds,0),COALESCE(ls.work_seconds-ls.play_seconds,0)
		FROM users u JOIN user_settings us ON us.user_id=u.id
		LEFT JOIN leaderboard_stats ls ON ls.user_id=u.id
		CROSS JOIN account_auto_delete_policy p
		LEFT JOIN account_auto_delete_whitelist w ON w.user_id=u.id
		LEFT JOIN LATERAL (SELECT MAX(ended_at) AS last_session FROM time_bank_sessions WHERE user_id=u.id) activity ON TRUE
		LEFT JOIN LATERAL (SELECT MAX(created_at) AS last_message FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id) messages ON TRUE
		WHERE $1='%%' OR LOWER(u.email) LIKE $1 OR LOWER(u.login_name) LIKE $1 OR LOWER(us.display_name) LIKE $1
		ORDER BY ` + orderColumn + ` ` + orderDirection + `,u.id DESC LIMIT $2 OFFSET $3`
	rows, err := s.pool.Query(ctx, query, pattern, pageSize, (page-1)*pageSize)
	if err != nil {
		return UserPage{}, fmt.Errorf("query admin users: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var value UserSummary
		if err := rows.Scan(&value.ID, &value.Username, &value.Email, &value.CreatedAt, &value.LastActivity, &value.Status, &value.ModerationStatus, &value.DeletionDueAt, &value.IsDemo, &value.CanSelfDelete, &value.WorkSeconds, &value.PlaySeconds, &value.TotalSeconds); err != nil {
			return UserPage{}, fmt.Errorf("scan admin user: %w", err)
		}
		result.Users = append(result.Users, value)
	}
	if err := rows.Err(); err != nil {
		return UserPage{}, fmt.Errorf("read admin users: %w", err)
	}
	result.TotalPages = int((result.TotalUsers + int64(pageSize) - 1) / int64(pageSize))
	return result, nil
}

func (s *DatabaseStore) UserDetail(ctx context.Context, id int64) (UserDetail, error) {
	var value UserDetail
	err := s.pool.QueryRow(ctx, `SELECT u.id,u.login_name,COALESCE(u.email,''),u.created_at,
		GREATEST(u.created_at,u.last_seen_at,us.updated_at,
			COALESCE(activity.last_session,u.created_at),COALESCE(messages.last_message,u.created_at)),
		CASE WHEN u.is_demo OR w.user_id IS NOT NULL THEN 'protected' WHEN NOT p.enabled THEN 'auto_delete_off' ELSE 'active' END,
		CASE WHEN u.deletion_due_at IS NOT NULL THEN 'deletion_pending' WHEN u.suspended_at IS NOT NULL THEN 'suspended' ELSE 'active' END,u.deletion_due_at,
		u.is_demo,u.can_self_delete,COALESCE(ls.work_seconds,0),COALESCE(ls.play_seconds,0),
		COALESCE(ls.work_seconds-ls.play_seconds,0),us.bio,COALESCE(us.country_code,''),
		us.profile_visibility,COALESCE(t.mode,'idle'),w.user_id IS NOT NULL,COALESCE(w.reason,'')
		FROM users u JOIN user_settings us ON us.user_id=u.id
		LEFT JOIN leaderboard_stats ls ON ls.user_id=u.id
		LEFT JOIN time_bank_states t ON t.user_id=u.id
		LEFT JOIN account_auto_delete_whitelist w ON w.user_id=u.id
		LEFT JOIN LATERAL (SELECT MAX(ended_at) AS last_session FROM time_bank_sessions WHERE user_id=u.id) activity ON TRUE
		LEFT JOIN LATERAL (SELECT MAX(created_at) AS last_message FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id) messages ON TRUE
		CROSS JOIN account_auto_delete_policy p WHERE u.id=$1`, id).Scan(
		&value.User.ID, &value.User.Username, &value.User.Email, &value.User.CreatedAt,
		&value.User.LastActivity, &value.User.Status, &value.User.ModerationStatus, &value.User.DeletionDueAt, &value.User.IsDemo, &value.User.CanSelfDelete, &value.User.WorkSeconds,
		&value.User.PlaySeconds, &value.User.TotalSeconds, &value.Bio, &value.CountryCode,
		&value.Visibility, &value.TimerMode, &value.Whitelisted, &value.WhitelistReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserDetail{}, ErrNotFound
	}
	if err != nil {
		return UserDetail{}, fmt.Errorf("query admin user detail: %w", err)
	}
	return value, nil
}

// SetSelfDeletionPermission updates the public self-service gate and its audit
// record in one transaction. Locking users serializes grants and revocations
// with the public deletion transaction.
func (s *DatabaseStore) SetSelfDeletionPermission(ctx context.Context, actor Administrator, id int64, allowed bool, reason, requestID string) error {
	if !Can(actor.Role, CapSelfDeletionManage) {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin self-deletion permission update: %w", err)
	}
	defer tx.Rollback(ctx)
	var username string
	var current bool
	var demo bool
	err = tx.QueryRow(ctx, `SELECT u.login_name,u.can_self_delete,u.is_demo FROM users u
		WHERE u.id=$1 FOR UPDATE OF u`, id).Scan(&username, &current, &demo)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load self-deletion permission: %w", err)
	}
	if demo {
		return ErrProtectedUser
	}
	if current == allowed {
		return ErrStatusConflict
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET can_self_delete=$2 WHERE id=$1`, id, allowed); err != nil {
		return fmt.Errorf("update self-deletion permission: %w", err)
	}
	action := "user.self_deletion_revoked"
	if allowed {
		action = "user.self_deletion_granted"
	}
	if err := recordAudit(ctx, tx, AuditEvent{ActorID: &actor.ID, ActorLabel: actor.Email, Action: action,
		TargetType: "user", TargetID: &id, TargetLabel: username, Result: "success", Reason: reason, RequestID: requestID}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit self-deletion permission: %w", err)
	}
	return nil
}

func (s *DatabaseStore) DeletionPreview(ctx context.Context, id int64) (DeletionPreview, error) {
	var value DeletionPreview
	err := s.pool.QueryRow(ctx, `SELECT u.id,u.login_name,COALESCE(u.email,''),u.created_at,
		GREATEST(u.created_at,us.updated_at,COALESCE((SELECT MAX(ended_at) FROM time_bank_sessions WHERE user_id=u.id),u.created_at),COALESCE((SELECT MAX(created_at) FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id),u.created_at)),
		'active',CASE WHEN u.deletion_due_at IS NOT NULL THEN 'deletion_pending' WHEN u.suspended_at IS NOT NULL THEN 'suspended' ELSE 'active' END,u.deletion_due_at,
		u.is_demo,COALESCE(ls.work_seconds,0),COALESCE(ls.play_seconds,0),COALESCE(ls.work_seconds-ls.play_seconds,0),
		(SELECT COUNT(*) FROM time_bank_sessions WHERE user_id=u.id),
		(SELECT COUNT(*) FROM friendships WHERE user_id=u.id OR friend_id=u.id),
		(SELECT COUNT(*) FROM direct_messages WHERE sender_id=u.id OR recipient_id=u.id),
		(CASE WHEN NULLIF(us.avatar_object_key,'') IS NOT NULL THEN 1 ELSE 0 END + CASE WHEN NULLIF(us.banner_object_key,'') IS NOT NULL THEN 1 ELSE 0 END)
		FROM users u JOIN user_settings us ON us.user_id=u.id LEFT JOIN leaderboard_stats ls ON ls.user_id=u.id WHERE u.id=$1`, id).Scan(
		&value.User.ID, &value.User.Username, &value.User.Email, &value.User.CreatedAt, &value.User.LastActivity, &value.User.Status, &value.User.ModerationStatus, &value.User.DeletionDueAt, &value.User.IsDemo,
		&value.User.WorkSeconds, &value.User.PlaySeconds, &value.User.TotalSeconds, &value.SessionCount, &value.FriendshipCount, &value.MessageCount, &value.StoredObjectCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return DeletionPreview{}, ErrNotFound
	}
	if err != nil {
		return DeletionPreview{}, fmt.Errorf("preview user deletion: %w", err)
	}
	value.Permanent = true
	value.GraceDays = 7
	return value, nil
}

func (s *DatabaseStore) ScheduleUserDeletion(ctx context.Context, actor Administrator, targetID int64, confirmedUsername, reason, requestID string) error {
	if !actor.CanDeleteUsers() {
		return ErrForbidden
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin admin deletion: %w", err)
	}
	defer tx.Rollback(ctx)
	var username string
	var demo bool
	var dueAt *time.Time
	err = tx.QueryRow(ctx, `SELECT u.login_name,u.is_demo,u.deletion_due_at FROM users u WHERE u.id=$1 FOR UPDATE OF u`, targetID).Scan(&username, &demo, &dueAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load deletion target: %w", err)
	}
	if demo {
		return ErrProtectedUser
	}
	if username != confirmedUsername {
		return ErrConfirmation
	}
	if dueAt != nil {
		return ErrStatusConflict
	}
	if err := settleUserTimer(ctx, tx, targetID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO admin_audit_events
		(actor_admin_id,actor_label,action,target_type,target_id,target_label,result,reason,request_id)
		VALUES ($1,$2,'user.deletion_requested','user',$3,$4,'success',$5,$6)`, actor.ID, actor.Email, targetID, username, reason, requestID)
	if err != nil {
		return fmt.Errorf("audit admin deletion: %w", err)
	}
	command, err := tx.Exec(ctx, `UPDATE users SET suspended_at=COALESCE(suspended_at,NOW()),deletion_due_at=NOW() + INTERVAL '7 days' WHERE id=$1`, targetID)
	if err != nil {
		return fmt.Errorf("schedule user deletion: %w", err)
	}
	if command.RowsAffected() != 1 {
		return ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit admin deletion: %w", err)
	}
	return nil
}
