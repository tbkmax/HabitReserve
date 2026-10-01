package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
)

func (s *UserStore) TimeBank(ctx context.Context, id int64) (user.TimeBankState, error) {
	return s.timeBankQuery(ctx, `SELECT balance_seconds, mode, COALESCE(activity_mode, ''),
		activity_elapsed_seconds, anchor_at, COALESCE(activity_started_at, anchor_at), version FROM time_bank_states WHERE user_id = $1`, id)
}

func acceptedTimeBankActionAt(now, anchor time.Time, reported *time.Time) time.Time {
	actionAt := now
	if reported != nil {
		candidate := reported.UTC()
		if !candidate.Before(now.Add(-maxClientActionAge)) && !candidate.After(now.Add(maxClientActionFuture)) {
			actionAt = candidate
		}
	}
	if actionAt.After(now) {
		actionAt = now
	}
	if actionAt.Before(anchor) {
		actionAt = anchor
	}
	return actionAt
}

func (s *UserStore) ApplyTimeBankAction(ctx context.Context, id int64, action user.TimeBankAction) (user.TimeBankState, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("begin HabitReserve action: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var state user.TimeBankState
	err = tx.QueryRow(ctx, `SELECT balance_seconds, mode, COALESCE(activity_mode, ''),
		activity_elapsed_seconds, anchor_at, COALESCE(activity_started_at, anchor_at), version FROM time_bank_states
		WHERE user_id = $1 FOR UPDATE`, id).Scan(&state.BalanceSeconds, &state.Mode,
		&state.ActivityMode, &state.ActivityElapsedSeconds, &state.AnchorAt, &state.ActivityStartedAt, &state.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.TimeBankState{}, user.ErrNotFound
	}
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("lock HabitReserve state: %w", err)
	}
	if action.ExpectedVersion != nil && state.Version != *action.ExpectedVersion {
		return user.TimeBankState{}, user.ErrTimeBankConflict
	}

	now := time.Now().UTC()
	actionAt := acceptedTimeBankActionAt(now, state.AnchorAt, action.ClientActionAt)
	elapsed := int64(actionAt.Sub(state.AnchorAt) / time.Second)
	if elapsed < 0 {
		elapsed = 0
	}
	if state.Mode == "working" {
		state.BalanceSeconds += elapsed
		state.ActivityElapsedSeconds += elapsed
	} else if state.Mode == "playing" {
		state.BalanceSeconds -= elapsed
		state.ActivityElapsedSeconds += elapsed
	}
	if elapsed > 0 && (state.Mode == "working" || state.Mode == "playing") {
		if _, err := tx.Exec(ctx, `INSERT INTO time_bank_sessions
			(user_id, mode, started_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, $5)`,
			id, state.Mode, state.AnchorAt, actionAt, elapsed); err != nil {
			return user.TimeBankState{}, fmt.Errorf("record HabitReserve session: %w", err)
		}
		column := "play_seconds"
		if state.Mode == "working" {
			column = "work_seconds"
		}
		if _, err := tx.Exec(ctx, `UPDATE leaderboard_stats SET `+column+`=`+column+`+$2, updated_at=$3 WHERE user_id=$1`, id, elapsed, now); err != nil {
			return user.TimeBankState{}, fmt.Errorf("update leaderboard stats: %w", err)
		}
	}
	switch action.Name {
	case "work", "play":
		next := map[string]string{"work": "working", "play": "playing"}[action.Name]
		if state.ActivityMode != next {
			state.ActivityMode = next
			state.ActivityElapsedSeconds = 0
			state.ActivityStartedAt = actionAt
		}
		state.Mode = next
	case "stop":
		state.Mode = "idle"
	case "reset_activity":
		if !state.ActivityStartedAt.IsZero() && state.ActivityMode != "" {
			if _, err := tx.Exec(ctx, `DELETE FROM time_bank_sessions
				WHERE user_id=$1 AND mode=$2 AND ended_at >= $3`, id, state.ActivityMode, state.ActivityStartedAt); err != nil {
				return user.TimeBankState{}, fmt.Errorf("reset HabitReserve sessions: %w", err)
			}
		}
		if state.ActivityMode == "working" {
			state.BalanceSeconds -= state.ActivityElapsedSeconds
		}
		if state.ActivityMode == "playing" {
			state.BalanceSeconds += state.ActivityElapsedSeconds
		}
		if _, err := tx.Exec(ctx, `UPDATE leaderboard_stats SET
			work_seconds=COALESCE((SELECT SUM(duration_seconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='working'), 0),
			play_seconds=COALESCE((SELECT SUM(duration_seconds) FROM time_bank_sessions WHERE user_id=$1 AND mode='playing'), 0),
			updated_at=$2 WHERE user_id=$1`, id, now); err != nil {
			return user.TimeBankState{}, fmt.Errorf("recalculate leaderboard stats: %w", err)
		}
		state.Mode, state.ActivityMode, state.ActivityElapsedSeconds = "idle", "", 0
		state.ActivityStartedAt = time.Time{}
	default:
		return user.TimeBankState{}, fmt.Errorf("unknown HabitReserve action")
	}
	state.AnchorAt, state.ServerNow, state.Version = actionAt, now, state.Version+1
	_, err = tx.Exec(ctx, `UPDATE time_bank_states SET balance_seconds=$2, mode=$3,
		activity_mode=NULLIF($4, ''), activity_elapsed_seconds=$5, anchor_at=$6,
		activity_started_at=$7, version=$8, updated_at=$6 WHERE user_id=$1`, id, state.BalanceSeconds, state.Mode,
		state.ActivityMode, state.ActivityElapsedSeconds, state.AnchorAt, nullTime(state.ActivityStartedAt), state.Version)
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("update HabitReserve state: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return user.TimeBankState{}, fmt.Errorf("commit HabitReserve action: %w", err)
	}
	return state, nil
}

// StopAllTimeBanks settles elapsed time and changes every running timer to idle.
// A single statement keeps the balance, activity time, and stop time consistent.
func (s *UserStore) StopAllTimeBanks(ctx context.Context) error {
	const query = `WITH running AS (
		SELECT user_id, mode,
			GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - anchor_at))))::BIGINT AS elapsed,
			anchor_at AS started_at, CURRENT_TIMESTAMP AS stopped_at
		FROM time_bank_states
		WHERE mode IN ('working', 'playing')
	), recorded AS (
		INSERT INTO time_bank_sessions (user_id, mode, started_at, ended_at, duration_seconds)
		SELECT user_id, mode, started_at, stopped_at, elapsed FROM running WHERE elapsed > 0
	)
	UPDATE time_bank_states AS state
	SET balance_seconds = state.balance_seconds + CASE
			WHEN running.mode = 'working' THEN running.elapsed
			ELSE -running.elapsed
		END,
		activity_elapsed_seconds = state.activity_elapsed_seconds + running.elapsed,
		mode = 'idle',
		anchor_at = running.stopped_at,
		version = state.version + 1,
		updated_at = running.stopped_at
	FROM running
	WHERE state.user_id = running.user_id`
	if _, err := s.pool.Exec(ctx, query); err != nil {
		return fmt.Errorf("stop all HabitReserve timers: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `UPDATE leaderboard_stats AS ranking SET
		work_seconds=COALESCE((SELECT SUM(duration_seconds) FROM time_bank_sessions WHERE user_id=ranking.user_id AND mode='working'), 0),
		play_seconds=COALESCE((SELECT SUM(duration_seconds) FROM time_bank_sessions WHERE user_id=ranking.user_id AND mode='playing'), 0),
		updated_at=CURRENT_TIMESTAMP`); err != nil {
		return fmt.Errorf("refresh leaderboard stats: %w", err)
	}
	return nil
}

func (s *UserStore) timeBankQuery(ctx context.Context, query string, id int64) (user.TimeBankState, error) {
	var state user.TimeBankState
	err := s.pool.QueryRow(ctx, query, id).Scan(&state.BalanceSeconds, &state.Mode,
		&state.ActivityMode, &state.ActivityElapsedSeconds, &state.AnchorAt, &state.ActivityStartedAt, &state.Version)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.TimeBankState{}, user.ErrNotFound
	}
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("query HabitReserve state: %w", err)
	}
	now := time.Now().UTC()
	elapsed := int64(now.Sub(state.AnchorAt) / time.Second)
	if elapsed > 0 && state.Mode == "working" {
		state.BalanceSeconds += elapsed
		state.ActivityElapsedSeconds += elapsed
	}
	if elapsed > 0 && state.Mode == "playing" {
		state.BalanceSeconds -= elapsed
		state.ActivityElapsedSeconds += elapsed
	}
	state.AnchorAt, state.ServerNow = now, now
	return state, nil
}

func nullTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func (s *UserStore) TimeBankStats(ctx context.Context, id int64) (user.TimeBankStats, error) {
	var activeAnchor time.Time
	if err := s.pool.QueryRow(ctx, `SELECT anchor_at FROM time_bank_states WHERE user_id=$1`, id).Scan(&activeAnchor); errors.Is(err, pgx.ErrNoRows) {
		return user.TimeBankStats{}, user.ErrNotFound
	} else if err != nil {
		return user.TimeBankStats{}, fmt.Errorf("query active HabitReserve anchor: %w", err)
	}
	state, err := s.TimeBank(ctx, id)
	if err != nil {
		return user.TimeBankStats{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT mode, started_at, ended_at, duration_seconds
		FROM time_bank_sessions WHERE user_id=$1 ORDER BY started_at`, id)
	if err != nil {
		return user.TimeBankStats{}, fmt.Errorf("query HabitReserve sessions: %w", err)
	}
	defer rows.Close()
	sessions := make([]user.TimeBankSession, 0)
	for rows.Next() {
		var session user.TimeBankSession
		if err := rows.Scan(&session.Mode, &session.StartedAt, &session.EndedAt, &session.DurationSeconds); err != nil {
			return user.TimeBankStats{}, fmt.Errorf("scan HabitReserve session: %w", err)
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return user.TimeBankStats{}, fmt.Errorf("read HabitReserve sessions: %w", err)
	}
	if state.Mode == "working" || state.Mode == "playing" {
		duration := int64(time.Since(activeAnchor) / time.Second)
		if duration > 0 {
			sessions = append(sessions, user.TimeBankSession{Mode: state.Mode, StartedAt: activeAnchor,
				EndedAt: time.Now().UTC(), DurationSeconds: duration})
		}
	}
	return calculateTimeBankStats(state.BalanceSeconds, sessions, time.Now().UTC()), nil
}

func calculateTimeBankStats(currentBalance int64, sessions []user.TimeBankSession, now time.Time) user.TimeBankStats {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	weekStart := dayStart.AddDate(0, 0, -int((int(dayStart.Weekday())+6)%7))
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	stats := user.TimeBankStats{History: make([]user.BalancePoint, 0, len(sessions)+1)}
	var net int64
	for _, session := range sessions {
		stats.SessionCount++
		if session.Mode == "working" {
			stats.WorkSeconds += session.DurationSeconds
			net += session.DurationSeconds
		} else {
			stats.PlaySeconds += session.DurationSeconds
			net -= session.DurationSeconds
		}
		addPeriod := func(period *user.TimePeriodStats, start time.Time) {
			overlapStart := session.StartedAt
			if overlapStart.Before(start) {
				overlapStart = start
			}
			seconds := int64(session.EndedAt.Sub(overlapStart) / time.Second)
			if seconds < 0 {
				seconds = 0
			}
			if seconds > session.DurationSeconds {
				seconds = session.DurationSeconds
			}
			if session.Mode == "working" {
				period.WorkSeconds += seconds
			} else {
				period.PlaySeconds += seconds
			}
			period.TotalSeconds = period.WorkSeconds + period.PlaySeconds
		}
		addPeriod(&stats.Day, dayStart)
		addPeriod(&stats.Week, weekStart)
		addPeriod(&stats.Month, monthStart)
	}
	stats.TotalSeconds = stats.WorkSeconds + stats.PlaySeconds
	balance := currentBalance - net
	if len(sessions) > 0 {
		stats.History = append(stats.History, user.BalancePoint{Timestamp: sessions[0].StartedAt, BalanceSeconds: balance, Mode: "idle"})
	}
	for _, session := range sessions {
		stats.History = append(stats.History, user.BalancePoint{Timestamp: session.StartedAt, BalanceSeconds: balance, Mode: session.Mode})
		if session.Mode == "working" {
			balance += session.DurationSeconds
		} else {
			balance -= session.DurationSeconds
		}
		stats.History = append(stats.History, user.BalancePoint{Timestamp: session.EndedAt, BalanceSeconds: balance, Mode: "idle"})
	}
	if len(stats.History) > 2000 {
		stats.History = stats.History[len(stats.History)-2000:]
	}
	return stats
}
