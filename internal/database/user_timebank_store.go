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
	result, err := s.ApplyTimeBankActionV2(ctx, id, user.TimeBankV2Action{
		Name: action.Name, ClientActionAt: action.ClientActionAt, ExpectedVersion: action.ExpectedVersion,
	})
	if err != nil {
		return user.TimeBankState{}, err
	}
	return legacyTimeBankState(result.State), nil
}

func legacyTimeBankState(state user.TimeBankV2State) user.TimeBankState {
	legacy := user.TimeBankState{
		BalanceSeconds: wholeSecondsFromMilliseconds(state.BalanceMilliseconds),
		Mode:           state.Mode, ActivityMode: state.ActivityMode,
		ActivityElapsedSeconds: state.ActivityMilliseconds / 1000,
		AnchorAt:               state.BoundaryAt, ServerNow: state.SampledAt,
		Version: state.Version,
	}
	if state.ActivityStartedAt != nil {
		legacy.ActivityStartedAt = *state.ActivityStartedAt
	}
	return legacy
}

// StopAllTimeBanks settles elapsed time and changes every running timer to idle.
// A single statement keeps the balance, activity time, and stop time consistent.
func (s *UserStore) StopAllTimeBanks(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin HabitReserve shutdown settlement: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	const query = `WITH running AS (
		SELECT user_id, mode,
			GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - anchor_at)) * 1000))::BIGINT AS elapsed_ms,
			anchor_at AS started_at, CURRENT_TIMESTAMP AS stopped_at
		FROM time_bank_states
		WHERE mode IN ('working', 'playing')
	), recorded AS (
		INSERT INTO time_bank_sessions (user_id, mode, started_at, ended_at, duration_seconds, duration_milliseconds)
		SELECT user_id, mode, started_at, stopped_at, elapsed_ms / 1000, elapsed_ms
		FROM running WHERE elapsed_ms > 0
	)
	UPDATE time_bank_states AS state
	SET balance_milliseconds = state.balance_milliseconds + CASE
			WHEN running.mode = 'working' THEN running.elapsed_ms
			ELSE -running.elapsed_ms
		END,
		balance_seconds = (state.balance_milliseconds + CASE
			WHEN running.mode = 'working' THEN running.elapsed_ms
			ELSE -running.elapsed_ms END) / 1000,
		activity_elapsed_milliseconds = state.activity_elapsed_milliseconds + running.elapsed_ms,
		activity_elapsed_seconds = (state.activity_elapsed_milliseconds + running.elapsed_ms) / 1000,
		mode = 'idle',
		anchor_at = running.stopped_at,
		version = state.version + 1,
		updated_at = running.stopped_at
	FROM running
	WHERE state.user_id = running.user_id`
	if _, err := tx.Exec(ctx, query); err != nil {
		return fmt.Errorf("stop all HabitReserve timers: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE leaderboard_stats AS ranking SET
		work_milliseconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=ranking.user_id AND mode='working'), 0),
		play_milliseconds=COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=ranking.user_id AND mode='playing'), 0),
		work_seconds=FLOOR(COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=ranking.user_id AND mode='working'), 0)/1000),
		play_seconds=FLOOR(COALESCE((SELECT SUM(duration_milliseconds) FROM time_bank_sessions WHERE user_id=ranking.user_id AND mode='playing'), 0)/1000),
		updated_at=CURRENT_TIMESTAMP`); err != nil {
		return fmt.Errorf("refresh leaderboard stats: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit HabitReserve shutdown settlement: %w", err)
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
	rows, err := s.pool.Query(ctx, `SELECT mode, started_at, ended_at, duration_seconds, duration_milliseconds
		FROM time_bank_sessions WHERE user_id=$1 ORDER BY started_at`, id)
	if err != nil {
		return user.TimeBankStats{}, fmt.Errorf("query HabitReserve sessions: %w", err)
	}
	defer rows.Close()
	sessions := make([]user.TimeBankSession, 0)
	for rows.Next() {
		var session user.TimeBankSession
		if err := rows.Scan(&session.Mode, &session.StartedAt, &session.EndedAt, &session.DurationSeconds, &session.DurationMilliseconds); err != nil {
			return user.TimeBankStats{}, fmt.Errorf("scan HabitReserve session: %w", err)
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return user.TimeBankStats{}, fmt.Errorf("read HabitReserve sessions: %w", err)
	}
	if state.Mode == "working" || state.Mode == "playing" {
		duration := time.Since(activeAnchor).Milliseconds()
		if duration > 0 {
			sessions = append(sessions, user.TimeBankSession{Mode: state.Mode, StartedAt: activeAnchor,
				EndedAt: time.Now().UTC(), DurationSeconds: duration / 1000, DurationMilliseconds: duration})
		}
	}
	return calculateTimeBankStats(state.BalanceSeconds, sessions, time.Now().UTC()), nil
}

func calculateTimeBankStats(currentBalance int64, sessions []user.TimeBankSession, now time.Time) user.TimeBankStats {
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	weekStart := dayStart.AddDate(0, 0, -int((int(dayStart.Weekday())+6)%7))
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	stats := user.TimeBankStats{History: make([]user.BalancePoint, 0, len(sessions)+1)}
	var netMilliseconds, workMilliseconds, playMilliseconds int64
	var dayWork, dayPlay, weekWork, weekPlay, monthWork, monthPlay int64
	for _, session := range sessions {
		durationMilliseconds := session.DurationMilliseconds
		if durationMilliseconds == 0 {
			durationMilliseconds = session.DurationSeconds * 1000
		}
		stats.SessionCount++
		if session.Mode == "working" {
			workMilliseconds += durationMilliseconds
			netMilliseconds += durationMilliseconds
		} else {
			playMilliseconds += durationMilliseconds
			netMilliseconds -= durationMilliseconds
		}
		addPeriod := func(work, play *int64, start time.Time) {
			overlapStart := session.StartedAt
			if overlapStart.Before(start) {
				overlapStart = start
			}
			milliseconds := session.EndedAt.Sub(overlapStart).Milliseconds()
			if milliseconds < 0 {
				milliseconds = 0
			}
			if milliseconds > durationMilliseconds {
				milliseconds = durationMilliseconds
			}
			if session.Mode == "working" {
				*work += milliseconds
			} else {
				*play += milliseconds
			}
		}
		addPeriod(&dayWork, &dayPlay, dayStart)
		addPeriod(&weekWork, &weekPlay, weekStart)
		addPeriod(&monthWork, &monthPlay, monthStart)
	}
	stats.WorkSeconds, stats.PlaySeconds = workMilliseconds/1000, playMilliseconds/1000
	stats.TotalSeconds = stats.WorkSeconds + stats.PlaySeconds
	stats.Day = user.TimePeriodStats{WorkSeconds: dayWork / 1000, PlaySeconds: dayPlay / 1000, TotalSeconds: (dayWork + dayPlay) / 1000}
	stats.Week = user.TimePeriodStats{WorkSeconds: weekWork / 1000, PlaySeconds: weekPlay / 1000, TotalSeconds: (weekWork + weekPlay) / 1000}
	stats.Month = user.TimePeriodStats{WorkSeconds: monthWork / 1000, PlaySeconds: monthPlay / 1000, TotalSeconds: (monthWork + monthPlay) / 1000}
	balanceMilliseconds := currentBalance*1000 - netMilliseconds
	if len(sessions) > 0 {
		stats.History = append(stats.History, user.BalancePoint{Timestamp: sessions[0].StartedAt, BalanceSeconds: wholeSecondsFromMilliseconds(balanceMilliseconds), Mode: "idle"})
	}
	for _, session := range sessions {
		durationMilliseconds := session.DurationMilliseconds
		if durationMilliseconds == 0 {
			durationMilliseconds = session.DurationSeconds * 1000
		}
		stats.History = append(stats.History, user.BalancePoint{Timestamp: session.StartedAt, BalanceSeconds: wholeSecondsFromMilliseconds(balanceMilliseconds), Mode: session.Mode})
		if session.Mode == "working" {
			balanceMilliseconds += durationMilliseconds
		} else {
			balanceMilliseconds -= durationMilliseconds
		}
		stats.History = append(stats.History, user.BalancePoint{Timestamp: session.EndedAt, BalanceSeconds: wholeSecondsFromMilliseconds(balanceMilliseconds), Mode: "idle"})
	}
	if len(stats.History) > 2000 {
		stats.History = stats.History[len(stats.History)-2000:]
	}
	return stats
}
