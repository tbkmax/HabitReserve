package admin

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// The caller holds the users row lock. Public timer actions take that lock
// before their state row, so the settlement and access change serialize.
func settleUserTimer(ctx context.Context, tx pgx.Tx, id int64) error {
	_, err := tx.Exec(ctx, `WITH running AS (
		SELECT user_id,mode,anchor_at AS started_at,CURRENT_TIMESTAMP AS stopped_at,
			GREATEST(0,FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP-anchor_at))*1000))::BIGINT AS elapsed_ms
		FROM time_bank_states WHERE user_id=$1 AND mode IN ('working','playing')
	), recorded AS (
		INSERT INTO time_bank_sessions (user_id,mode,started_at,ended_at,duration_seconds,duration_milliseconds)
		SELECT user_id,mode,started_at,stopped_at,elapsed_ms/1000,elapsed_ms FROM running WHERE elapsed_ms > 0
	)
	UPDATE time_bank_states AS state SET
		balance_milliseconds=state.balance_milliseconds + CASE WHEN running.mode='working' THEN running.elapsed_ms ELSE -running.elapsed_ms END,
		balance_seconds=(state.balance_milliseconds + CASE WHEN running.mode='working' THEN running.elapsed_ms ELSE -running.elapsed_ms END)/1000,
		activity_elapsed_milliseconds=state.activity_elapsed_milliseconds + running.elapsed_ms,
		activity_elapsed_seconds=(state.activity_elapsed_milliseconds + running.elapsed_ms)/1000,
		mode='idle',anchor_at=running.stopped_at,version=state.version+1,updated_at=running.stopped_at
	FROM running WHERE state.user_id=running.user_id`, id)
	if err != nil {
		return fmt.Errorf("settle account timer: %w", err)
	}
	_, err = tx.Exec(ctx, `UPDATE leaderboard_stats AS ranking SET
		work_milliseconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='working'),0),
		play_milliseconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='playing'),0),
		work_seconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='working'),0)/1000,
		play_seconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='playing'),0)/1000,
		updated_at=CURRENT_TIMESTAMP WHERE user_id=$1`, id)
	if err != nil {
		return fmt.Errorf("refresh account ranking: %w", err)
	}
	return nil
}
