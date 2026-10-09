package database

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"app/internal/accountcleanup"
)

func (s *UserStore) AccountCleanupPolicy(ctx context.Context) (accountcleanup.Policy, error) {
	var value accountcleanup.Policy
	err := s.pool.QueryRow(ctx, `SELECT enabled,inactivity_days,updated_at FROM account_auto_delete_policy WHERE id=1`).Scan(&value.Enabled, &value.InactivityDays, &value.UpdatedAt)
	return value, err
}

func (s *UserStore) RunAccountCleanup(ctx context.Context, now time.Time) (report accountcleanup.Report, runErr error) {
	report.RanAt = now
	var jobID int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO admin_jobs (job_type,state,started_at)
		VALUES ('account_cleanup','running',$1) RETURNING id`, now).Scan(&jobID); err != nil {
		return report, fmt.Errorf("record account cleanup job: %w", err)
	}
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		state, progress, summary := "succeeded", 100, ""
		if runErr != nil {
			state, progress, summary = "failed", 0, "Account cleanup failed; inspect server logs"
		}
		if _, err := s.pool.Exec(finishCtx, `UPDATE admin_jobs SET state=$2,progress=$3,error_summary=$4,finished_at=NOW() WHERE id=$1`,
			jobID, state, progress, summary); err != nil {
			slog.Error("could not finish account cleanup job record", "job_id", jobID, "error", err)
		}
	}()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return report, fmt.Errorf("begin account cleanup: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var enabled bool
	var days int
	if err := tx.QueryRow(ctx, `SELECT enabled, inactivity_days FROM account_auto_delete_policy WHERE id=1`).Scan(&enabled, &days); err != nil {
		return report, fmt.Errorf("load account cleanup policy: %w", err)
	}
	report.Enabled, report.InactivityDays = enabled, days
	if !enabled {
		return report, nil
	}
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users u WHERE NOT u.is_demo AND u.suspended_at IS NULL AND u.deletion_due_at IS NULL AND u.last_seen_at < $1 - make_interval(days => $2)
		AND NOT EXISTS (SELECT 1 FROM account_auto_delete_whitelist w WHERE w.user_id=u.id)`, now, days).Scan(&report.Eligible); err != nil {
		return report, fmt.Errorf("count inactive accounts: %w", err)
	}
	rows, err := tx.Query(ctx, `DELETE FROM users u WHERE NOT u.is_demo AND u.suspended_at IS NULL AND u.deletion_due_at IS NULL AND u.last_seen_at < $1 - make_interval(days => $2)
		AND NOT EXISTS (SELECT 1 FROM account_auto_delete_whitelist w WHERE w.user_id=u.id) RETURNING u.id`, now, days)
	if err != nil {
		return report, fmt.Errorf("delete inactive accounts: %w", err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return report, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if _, err := tx.Exec(ctx, `INSERT INTO admin_audit_events (actor_label,action,target_type,target_id,target_label,result,reason,request_id) VALUES ('account cleanup job','user.auto_delete','user',$1,'','success','inactive account','system')`, id); err != nil {
			return report, fmt.Errorf("audit account cleanup: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return report, fmt.Errorf("commit account cleanup: %w", err)
	}
	report.Deleted = int64(len(ids))
	return report, nil
}
