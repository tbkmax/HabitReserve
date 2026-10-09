package admin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// RunDueDeletions processes at most 100 due accounts per run. A transaction
// owns each user row, so concurrent admin instances cannot finalize it twice.
// External object keys block deletion until an object-storage cleanup adapter
// exists; preserving the account is safer than orphaning stored objects.
func (s *DatabaseStore) RunDueDeletions(ctx context.Context) (runErr error) {
	var jobID int64
	if err := s.pool.QueryRow(ctx, `INSERT INTO admin_jobs (job_type,state,started_at)
		VALUES ('admin_account_deletion','running',NOW()) RETURNING id`).Scan(&jobID); err != nil {
		return fmt.Errorf("record account deletion job: %w", err)
	}
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		state, progress, summary := "succeeded", 100, ""
		if runErr != nil {
			state, progress, summary = "failed", 0, "Account deletion failed; inspect admin logs"
		}
		if _, err := s.pool.Exec(finishCtx, `UPDATE admin_jobs SET state=$2,progress=$3,error_summary=$4,finished_at=NOW() WHERE id=$1`, jobID, state, progress, summary); err != nil {
			slog.Error("could not finish account deletion job", "job_id", jobID, "error", err)
		}
	}()
	for processed := 0; processed < 100; processed++ {
		done, err := s.deleteOneDueAccount(ctx, jobID)
		if err != nil {
			return err
		}
		if !done {
			break
		}
	}
	var blocked int64
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users u JOIN user_settings us ON us.user_id=u.id
		WHERE u.deletion_due_at <= NOW() AND NOT u.is_demo
		AND (NULLIF(us.avatar_object_key,'') IS NOT NULL OR NULLIF(us.banner_object_key,'') IS NOT NULL)`).Scan(&blocked); err != nil {
		return fmt.Errorf("count blocked due accounts: %w", err)
	}
	if blocked > 0 {
		return fmt.Errorf("%d due account deletions await external object cleanup", blocked)
	}
	return nil
}

func (s *DatabaseStore) deleteOneDueAccount(ctx context.Context, jobID int64) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin due account deletion: %w", err)
	}
	defer tx.Rollback(ctx)
	var id int64
	var label string
	err = tx.QueryRow(ctx, `SELECT u.id,us.display_name
		FROM users u JOIN user_settings us ON us.user_id=u.id
		WHERE u.deletion_due_at <= NOW() AND NOT u.is_demo
		AND NULLIF(us.avatar_object_key,'') IS NULL AND NULLIF(us.banner_object_key,'') IS NULL
		ORDER BY u.deletion_due_at,u.id LIMIT 1 FOR UPDATE OF u SKIP LOCKED`).Scan(&id, &label)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("load due account: %w", err)
	}
	requestID := fmt.Sprintf("admin-deletion-job-%d", jobID)
	if err := recordAudit(ctx, tx, AuditEvent{ActorLabel: "account deletion job", Action: "user.delete", TargetType: "user", TargetID: &id, TargetLabel: label, Result: "success", Reason: "seven-day grace period elapsed", RequestID: requestID}); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id); err != nil {
		return false, fmt.Errorf("delete due account: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit due account deletion: %w", err)
	}
	return true, nil
}
