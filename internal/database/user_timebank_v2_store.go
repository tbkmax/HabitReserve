package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
)

const timeBankV2Columns = `balance_milliseconds, mode, COALESCE(activity_mode, ''),
	activity_elapsed_milliseconds, anchor_at, activity_started_at, version`

func (s *UserStore) TimeBankV2(ctx context.Context, id int64) (user.TimeBankV2State, error) {
	var state user.TimeBankV2State
	err := s.pool.QueryRow(ctx, `SELECT `+timeBankV2Columns+` FROM time_bank_states WHERE user_id=$1`, id).
		Scan(&state.BalanceMilliseconds, &state.Mode, &state.ActivityMode,
			&state.ActivityMilliseconds, &state.BoundaryAt, &state.ActivityStartedAt, &state.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, user.ErrNotFound
	}
	if err != nil {
		return state, fmt.Errorf("query HabitReserve v2 state: %w", err)
	}
	state.SampledAt = time.Now().UTC()
	return state, nil
}

func (s *UserStore) ApplyTimeBankActionV2(ctx context.Context, id int64, action user.TimeBankV2Action) (user.TimeBankV2Result, error) {
	var result user.TimeBankV2Result
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return result, fmt.Errorf("begin HabitReserve v2 action: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var suspended bool
	err = tx.QueryRow(ctx, `SELECT suspended_at IS NOT NULL OR deletion_due_at IS NOT NULL FROM users WHERE id=$1 FOR UPDATE`, id).Scan(&suspended)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, user.ErrNotFound
	}
	if err != nil {
		return result, fmt.Errorf("lock HabitReserve account: %w", err)
	}
	if suspended {
		return result, user.ErrSuspended
	}

	var state user.TimeBankV2State
	err = tx.QueryRow(ctx, `SELECT `+timeBankV2Columns+` FROM time_bank_states WHERE user_id=$1 FOR UPDATE`, id).
		Scan(&state.BalanceMilliseconds, &state.Mode, &state.ActivityMode,
			&state.ActivityMilliseconds, &state.BoundaryAt, &state.ActivityStartedAt, &state.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, user.ErrNotFound
	}
	if err != nil {
		return result, fmt.Errorf("lock HabitReserve v2 state: %w", err)
	}

	// Check the receipt under the state lock. A retry after a lost response must
	// return the original acknowledgement, even if another device acted since.
	if action.ID != "" {
		var receipt []byte
		var name string
		var expectedVersion int64
		var clientActionAt *time.Time
		err = tx.QueryRow(ctx, `SELECT action_name, expected_version, client_action_at, result
			FROM time_bank_action_receipts WHERE user_id=$1 AND action_id=$2`, id, action.ID).
			Scan(&name, &expectedVersion, &clientActionAt, &receipt)
		if err == nil {
			if name != action.Name || action.ExpectedVersion == nil || expectedVersion != *action.ExpectedVersion ||
				!sameOptionalTime(clientActionAt, action.ClientActionAt) {
				return result, user.ErrTimeBankConflict
			}
			if err := json.Unmarshal(receipt, &result); err != nil {
				return result, fmt.Errorf("decode HabitReserve action receipt: %w", err)
			}
			return result, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return result, fmt.Errorf("query HabitReserve action receipt: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM time_bank_action_receipts
			WHERE user_id=$1 AND created_at < NOW() - INTERVAL '30 days'`, id); err != nil {
			return result, fmt.Errorf("prune HabitReserve action receipts: %w", err)
		}
	}
	if action.ExpectedVersion != nil && state.Version != *action.ExpectedVersion {
		return result, user.ErrTimeBankConflict
	}

	receivedAt := time.Now().UTC()
	acceptedAt := acceptedTimeBankActionAt(receivedAt, state.BoundaryAt, action.ClientActionAt)
	clamped := action.ClientActionAt != nil && !acceptedAt.Equal(action.ClientActionAt.UTC())
	elapsedMilliseconds := acceptedAt.Sub(state.BoundaryAt).Milliseconds()
	if elapsedMilliseconds < 0 {
		elapsedMilliseconds = 0
	}
	if state.Mode == "working" {
		state.BalanceMilliseconds += elapsedMilliseconds
		state.ActivityMilliseconds += elapsedMilliseconds
	} else if state.Mode == "playing" {
		state.BalanceMilliseconds -= elapsedMilliseconds
		state.ActivityMilliseconds += elapsedMilliseconds
	}
	if elapsedMilliseconds > 0 && (state.Mode == "working" || state.Mode == "playing") {
		_, err = tx.Exec(ctx, `INSERT INTO time_bank_sessions
			(user_id, mode, started_at, ended_at, duration_seconds, duration_milliseconds)
			VALUES ($1, $2, $3, $4, $5, $6)`, id, state.Mode, state.BoundaryAt,
			acceptedAt, elapsedMilliseconds/1000, elapsedMilliseconds)
		if err != nil {
			return result, fmt.Errorf("record HabitReserve v2 session: %w", err)
		}
		column := "play"
		if state.Mode == "working" {
			column = "work"
		}
		_, err = tx.Exec(ctx, `UPDATE leaderboard_stats SET `+column+`_milliseconds=`+column+`_milliseconds+$2,
			`+column+`_seconds=(`+column+`_milliseconds+$2)/1000, updated_at=$3 WHERE user_id=$1`,
			id, elapsedMilliseconds, receivedAt)
		if err != nil {
			return result, fmt.Errorf("update HabitReserve v2 ranking: %w", err)
		}
	}

	switch action.Name {
	case "work", "play":
		next := "working"
		if action.Name == "play" {
			next = "playing"
		}
		if state.ActivityMode != next {
			state.ActivityMode = next
			state.ActivityMilliseconds = 0
			state.ActivityStartedAt = &acceptedAt
		}
		state.Mode = next
	case "stop":
		state.Mode = "idle"
	case "reset_activity":
		if state.ActivityStartedAt != nil && state.ActivityMode != "" {
			_, err = tx.Exec(ctx, `DELETE FROM time_bank_sessions
				WHERE user_id=$1 AND mode=$2 AND ended_at >= $3`, id, state.ActivityMode, state.ActivityStartedAt)
			if err != nil {
				return result, fmt.Errorf("reset HabitReserve v2 sessions: %w", err)
			}
		}
		if state.ActivityMode == "working" {
			state.BalanceMilliseconds -= state.ActivityMilliseconds
		} else if state.ActivityMode == "playing" {
			state.BalanceMilliseconds += state.ActivityMilliseconds
		}
		_, err = tx.Exec(ctx, `UPDATE leaderboard_stats SET
			work_milliseconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='working'), 0),
			play_milliseconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='playing'), 0),
			work_seconds=FLOOR(COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='working'), 0)/1000),
			play_seconds=FLOOR(COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='playing'), 0)/1000),
			updated_at=$2 WHERE user_id=$1`, id, receivedAt)
		if err != nil {
			return result, fmt.Errorf("reset HabitReserve v2 ranking: %w", err)
		}
		state.Mode, state.ActivityMode, state.ActivityMilliseconds = "idle", "", 0
		state.ActivityStartedAt = nil
	default:
		return result, fmt.Errorf("unknown HabitReserve action")
	}

	state.BoundaryAt = acceptedAt
	state.Version++
	state.SampledAt = receivedAt
	_, err = tx.Exec(ctx, `UPDATE time_bank_states SET
		balance_milliseconds=$2, balance_seconds=$3, mode=$4,
		activity_mode=NULLIF($5, ''), activity_elapsed_milliseconds=$6,
		activity_elapsed_seconds=$7, anchor_at=$8, activity_started_at=$9,
		version=$10, updated_at=$11 WHERE user_id=$1`, id,
		state.BalanceMilliseconds, wholeSecondsFromMilliseconds(state.BalanceMilliseconds), state.Mode,
		state.ActivityMode, state.ActivityMilliseconds, state.ActivityMilliseconds/1000,
		state.BoundaryAt, state.ActivityStartedAt, state.Version, receivedAt)
	if err != nil {
		return result, fmt.Errorf("update HabitReserve v2 state: %w", err)
	}
	result = user.TimeBankV2Result{
		State: state, ActionID: action.ID, ReceivedAt: receivedAt,
		AcceptedAt: acceptedAt, Clamped: clamped,
	}
	if action.ID != "" {
		if action.ExpectedVersion == nil {
			return result, user.ErrTimeBankConflict
		}
		payload, err := json.Marshal(result)
		if err != nil {
			return result, fmt.Errorf("encode HabitReserve action receipt: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO time_bank_action_receipts
			(user_id, action_id, action_name, expected_version, client_action_at, result)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			id, action.ID, action.Name, *action.ExpectedVersion, action.ClientActionAt, string(payload)); err != nil {
			return result, fmt.Errorf("save HabitReserve action receipt: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return result, fmt.Errorf("commit HabitReserve v2 action: %w", err)
	}
	return result, nil
}

func sameOptionalTime(first, second *time.Time) bool {
	if first == nil || second == nil {
		return first == nil && second == nil
	}
	return first.Equal(*second)
}

func wholeSecondsFromMilliseconds(value int64) int64 {
	return value / 1000
}
