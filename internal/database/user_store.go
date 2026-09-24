package database

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"app/internal/accountcleanup"
	"app/internal/user"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserStore struct{ pool *pgxpool.Pool }

func NewUserStore(pool *pgxpool.Pool) *UserStore { return &UserStore{pool: pool} }

func (s *UserStore) AccountCleanupPolicy(ctx context.Context) (accountcleanup.Policy, error) {
	var value accountcleanup.Policy
	err := s.pool.QueryRow(ctx, `SELECT enabled,inactivity_days,updated_at FROM account_auto_delete_policy WHERE id=1`).Scan(&value.Enabled, &value.InactivityDays, &value.UpdatedAt)
	return value, err
}

func (s *UserStore) RunAccountCleanup(ctx context.Context, now time.Time) (accountcleanup.Report, error) {
	var report accountcleanup.Report
	report.RanAt = now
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
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users u WHERE NOT u.is_demo AND u.last_seen_at < $1 - make_interval(days => $2)
		AND NOT EXISTS (SELECT 1 FROM account_auto_delete_whitelist w WHERE w.user_id=u.id)`, now, days).Scan(&report.Eligible); err != nil {
		return report, fmt.Errorf("count inactive accounts: %w", err)
	}
	rows, err := tx.Query(ctx, `DELETE FROM users u WHERE NOT u.is_demo AND u.last_seen_at < $1 - make_interval(days => $2)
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

func (s *UserStore) RecordActivity(ctx context.Context, id int64) error {
	command, err := s.pool.Exec(ctx, `UPDATE users SET last_seen_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("record user activity: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	return nil
}

func (s *UserStore) HeartbeatPresence(ctx context.Context, id int64, clientID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin presence heartbeat: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	command, err := tx.Exec(ctx, `UPDATE users SET last_seen_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("record presence activity: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_presence_sessions (user_id, client_id, last_seen_at)
		VALUES ($1, $2, CURRENT_TIMESTAMP)
		ON CONFLICT (user_id, client_id) DO UPDATE SET last_seen_at = EXCLUDED.last_seen_at`, id, clientID); err != nil {
		return fmt.Errorf("upsert presence session: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_presence_sessions
		WHERE user_id = $1 AND last_seen_at < CURRENT_TIMESTAMP - INTERVAL '1 day'`, id); err != nil {
		return fmt.Errorf("clean presence sessions: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit presence heartbeat: %w", err)
	}
	return nil
}

func (s *UserStore) EndPresence(ctx context.Context, id int64, clientID string) error {
	return s.endPresence(ctx, id, `DELETE FROM user_presence_sessions WHERE user_id = $1 AND client_id = $2`, clientID)
}

func (s *UserStore) EndAllPresence(ctx context.Context, id int64) error {
	return s.endPresence(ctx, id, `DELETE FROM user_presence_sessions WHERE user_id = $1`)
}

func (s *UserStore) IsOnline(ctx context.Context, id int64) (bool, error) {
	var online bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_presence_sessions
		WHERE user_id = $1 AND last_seen_at >= CURRENT_TIMESTAMP - INTERVAL '2 minutes')`, id).Scan(&online)
	if err != nil {
		return false, fmt.Errorf("check user presence: %w", err)
	}
	return online, nil
}

func (s *UserStore) endPresence(ctx context.Context, id int64, query string, arguments ...any) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin end presence: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	values := append([]any{id}, arguments...)
	if _, err := tx.Exec(ctx, query, values...); err != nil {
		return fmt.Errorf("delete presence session: %w", err)
	}
	command, err := tx.Exec(ctx, `UPDATE users SET last_seen_at = CURRENT_TIMESTAMP WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("record presence end: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit end presence: %w", err)
	}
	return nil
}

func (s *UserStore) Create(ctx context.Context, email, username, passwordHash string, initial user.TimeBankInitial) (user.User, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return user.User{}, fmt.Errorf("begin create user: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const query = `INSERT INTO users (email, password_hash) VALUES ($1, $2)
		RETURNING id, email, password_hash, created_at`
	var value user.User
	err = tx.QueryRow(ctx, query, email, passwordHash).Scan(
		&value.ID, &value.Email, &value.PasswordHash, &value.CreatedAt,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return user.User{}, user.ErrEmailExists
	}
	if err != nil {
		return user.User{}, fmt.Errorf("create user: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO user_settings (user_id, display_name) VALUES ($1, $2)`, value.ID, username); err != nil {
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return user.User{}, user.ErrDisplayNameExists
		}
		return user.User{}, fmt.Errorf("create user settings: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO time_bank_states
		(user_id, balance_seconds, mode, activity_mode, activity_elapsed_seconds, activity_started_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5,
			CASE WHEN $4 = '' THEN NULL ELSE NOW() - make_interval(secs => $6) END)`, value.ID, initial.BalanceSeconds,
		initial.Mode, initial.ActivityMode, initial.ActivityElapsedSeconds, float64(initial.ActivityElapsedSeconds)); err != nil {
		return user.User{}, fmt.Errorf("create time bank state: %w", err)
	}
	for _, session := range initial.Sessions {
		if _, err := tx.Exec(ctx, `INSERT INTO time_bank_sessions
			(user_id, mode, started_at, ended_at, duration_seconds) VALUES ($1, $2, $3, $4, $5)`,
			value.ID, session.Mode, session.StartedAt, session.EndedAt, session.DurationSeconds); err != nil {
			return user.User{}, fmt.Errorf("import time bank session: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO leaderboard_stats (user_id, work_seconds, play_seconds)
		SELECT $1,
			COALESCE(SUM(duration_seconds) FILTER (WHERE mode='working'), 0),
			COALESCE(SUM(duration_seconds) FILTER (WHERE mode='playing'), 0)
		FROM time_bank_sessions WHERE user_id=$1`, value.ID); err != nil {
		return user.User{}, fmt.Errorf("create leaderboard stats: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO friendships (user_id, friend_id, requested_by, status)
		SELECT LEAST($1, id), GREATEST($1, id), id, 'accepted' FROM users
		WHERE is_demo = TRUE AND id <> $1 ON CONFLICT (user_id, friend_id) DO NOTHING`, value.ID); err != nil {
		return user.User{}, fmt.Errorf("add demo friend: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return user.User{}, fmt.Errorf("commit create user: %w", err)
	}
	return value, nil
}

func (s *UserStore) TimeBank(ctx context.Context, id int64) (user.TimeBankState, error) {
	return s.timeBankQuery(ctx, `SELECT balance_seconds, mode, COALESCE(activity_mode, ''),
		activity_elapsed_seconds, anchor_at, COALESCE(activity_started_at, anchor_at), version FROM time_bank_states WHERE user_id = $1`, id)
}

func (s *UserStore) CreateDesktopSession(ctx context.Context, userID int64, tokenHash []byte, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO desktop_sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expiresAt)
	if err != nil {
		return fmt.Errorf("create desktop session: %w", err)
	}
	return nil
}

func (s *UserStore) RotateDesktopSession(ctx context.Context, oldTokenHash, newTokenHash []byte, expiresAt time.Time) (user.DesktopSession, error) {
	var session user.DesktopSession
	err := s.pool.QueryRow(ctx, `UPDATE desktop_sessions SET token_hash=$2, created_at=CURRENT_TIMESTAMP, expires_at=$3
		WHERE token_hash=$1 AND expires_at > CURRENT_TIMESTAMP RETURNING user_id, expires_at`, oldTokenHash, newTokenHash, expiresAt).
		Scan(&session.UserID, &session.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.DesktopSession{}, user.ErrNotFound
	}
	if err != nil {
		return user.DesktopSession{}, fmt.Errorf("rotate desktop session: %w", err)
	}
	return session, nil
}

func (s *UserStore) DeleteDesktopSession(ctx context.Context, tokenHash []byte) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM desktop_sessions WHERE token_hash=$1`, tokenHash)
	if err != nil {
		return fmt.Errorf("delete desktop session: %w", err)
	}
	return nil
}

const (
	maxClientActionAge    = 30 * time.Second
	maxClientActionFuture = 2 * time.Second
)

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
		return user.TimeBankState{}, fmt.Errorf("begin time bank action: %w", err)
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
		return user.TimeBankState{}, fmt.Errorf("lock time bank state: %w", err)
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
			return user.TimeBankState{}, fmt.Errorf("record time bank session: %w", err)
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
				return user.TimeBankState{}, fmt.Errorf("reset time bank sessions: %w", err)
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
		return user.TimeBankState{}, fmt.Errorf("unknown time bank action")
	}
	state.AnchorAt, state.ServerNow, state.Version = actionAt, now, state.Version+1
	_, err = tx.Exec(ctx, `UPDATE time_bank_states SET balance_seconds=$2, mode=$3,
		activity_mode=NULLIF($4, ''), activity_elapsed_seconds=$5, anchor_at=$6,
		activity_started_at=$7, version=$8, updated_at=$6 WHERE user_id=$1`, id, state.BalanceSeconds, state.Mode,
		state.ActivityMode, state.ActivityElapsedSeconds, state.AnchorAt, nullTime(state.ActivityStartedAt), state.Version)
	if err != nil {
		return user.TimeBankState{}, fmt.Errorf("update time bank state: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return user.TimeBankState{}, fmt.Errorf("commit time bank action: %w", err)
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
		return fmt.Errorf("stop all time banks: %w", err)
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
		return user.TimeBankState{}, fmt.Errorf("query time bank state: %w", err)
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
		return user.TimeBankStats{}, fmt.Errorf("query active time bank anchor: %w", err)
	}
	state, err := s.TimeBank(ctx, id)
	if err != nil {
		return user.TimeBankStats{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT mode, started_at, ended_at, duration_seconds
		FROM time_bank_sessions WHERE user_id=$1 ORDER BY started_at`, id)
	if err != nil {
		return user.TimeBankStats{}, fmt.Errorf("query time bank sessions: %w", err)
	}
	defer rows.Close()
	sessions := make([]user.TimeBankSession, 0)
	for rows.Next() {
		var session user.TimeBankSession
		if err := rows.Scan(&session.Mode, &session.StartedAt, &session.EndedAt, &session.DurationSeconds); err != nil {
			return user.TimeBankStats{}, fmt.Errorf("scan time bank session: %w", err)
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return user.TimeBankStats{}, fmt.Errorf("read time bank sessions: %w", err)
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

func (s *UserStore) Friends(ctx context.Context, id int64, search string) ([]user.Friend, error) {
	const base = `SELECT u.id, total_ranking.rank, settings.display_name, settings.accent_color, settings.banner_preset,
		u.is_demo, CASE
			WHEN relation.status = 'accepted' THEN 'friend'
			WHEN relation.requested_by = $1 THEN 'outgoing'
			WHEN relation.status = 'pending' THEN 'incoming'
			ELSE 'none' END,
		CASE WHEN relation.status = 'accepted' THEN state.balance_seconds + CASE
				WHEN state.mode = 'working' THEN GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - state.anchor_at))))::BIGINT
				WHEN state.mode = 'playing' THEN -GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - state.anchor_at))))::BIGINT
				ELSE 0 END
			ELSE 0 END,
		CASE WHEN relation.status = 'accepted' THEN state.mode ELSE 'idle' END, CURRENT_TIMESTAMP,
		settings.allow_friend_requests, settings.profile_visibility,
		relation.status = 'accepted' AND EXISTS (SELECT 1 FROM user_presence_sessions presence
			WHERE presence.user_id = u.id AND presence.last_seen_at >= CURRENT_TIMESTAMP - INTERVAL '2 minutes'),
		CASE WHEN relation.status = 'accepted' THEN LEAST(8, GREATEST(0,
			FLOOR(EXTRACT(EPOCH FROM (CURRENT_TIMESTAMP - u.last_seen_at)) / 86400)::BIGINT)) ELSE 0 END
	FROM users u
	JOIN user_settings settings ON settings.user_id = u.id
	JOIN time_bank_states state ON state.user_id = u.id
	JOIN (
		SELECT user_id, RANK() OVER (ORDER BY work_seconds-play_seconds DESC) AS rank
		FROM leaderboard_stats
	) total_ranking ON total_ranking.user_id = u.id
	LEFT JOIN friendships relation ON relation.user_id = LEAST($1, u.id)
		AND relation.friend_id = GREATEST($1, u.id)
	WHERE u.id <> $1 AND `
	query := base + `relation.user_id IS NOT NULL
		ORDER BY CASE relation.status WHEN 'accepted' THEN 0 ELSE 1 END, settings.display_name, u.id LIMIT 100`
	arguments := []any{id}
	if strings.TrimSpace(search) != "" {
		query = base + `settings.display_name ILIKE $2
			ORDER BY CASE WHEN relation.status = 'accepted' THEN 0 WHEN relation.status = 'pending' THEN 1 ELSE 2 END,
			settings.display_name, u.id LIMIT 30`
		arguments = append(arguments, "%"+strings.TrimSpace(search)+"%")
	}
	rows, err := s.pool.Query(ctx, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("query friends: %w", err)
	}
	defer rows.Close()
	friends := make([]user.Friend, 0)
	for rows.Next() {
		var friend user.Friend
		if err := rows.Scan(&friend.UserID, &friend.Rank, &friend.DisplayName, &friend.AccentColor, &friend.BannerPreset,
			&friend.IsDemo, &friend.Relationship, &friend.BalanceSeconds, &friend.Mode, &friend.AnchorAt, &friend.AllowFriendRequests, &friend.Visibility,
			&friend.Online, &friend.LastSeenDays); err != nil {
			return nil, fmt.Errorf("scan friend: %w", err)
		}
		friends = append(friends, friend)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read friends: %w", err)
	}
	return friends, nil
}

func orderedPair(firstID, secondID int64) (int64, int64) {
	if firstID < secondID {
		return firstID, secondID
	}
	return secondID, firstID
}

func (s *UserStore) RequestFriend(ctx context.Context, requesterID, addresseeID int64) error {
	if requesterID == addresseeID {
		return user.ErrForbidden
	}
	firstID, secondID := orderedPair(requesterID, addresseeID)
	command, err := s.pool.Exec(ctx, `INSERT INTO friendships (user_id, friend_id, requested_by, status)
		SELECT $1, $2, $3, CASE WHEN is_demo THEN 'accepted' ELSE 'pending' END
		FROM users JOIN user_settings ON user_settings.user_id=users.id
		WHERE users.id=$4 AND (users.is_demo OR user_settings.allow_friend_requests)
		ON CONFLICT (user_id, friend_id) DO NOTHING`, firstID, secondID, requesterID, addresseeID)
	if err != nil {
		return fmt.Errorf("request friend: %w", err)
	}
	if command.RowsAffected() == 0 {
		var exists bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id=$1)`, addresseeID).Scan(&exists); err != nil {
			return fmt.Errorf("check friend: %w", err)
		}
		if !exists {
			return user.ErrNotFound
		}
		var allowed bool
		if err := s.pool.QueryRow(ctx, `SELECT is_demo OR allow_friend_requests FROM users JOIN user_settings ON user_settings.user_id=users.id WHERE users.id=$1`, addresseeID).Scan(&allowed); err != nil {
			return fmt.Errorf("check friend permission: %w", err)
		}
		if !allowed {
			return user.ErrForbidden
		}
		return user.ErrConflict
	}
	return nil
}

func (s *UserStore) AcceptFriend(ctx context.Context, addresseeID, requesterID int64) error {
	firstID, secondID := orderedPair(addresseeID, requesterID)
	command, err := s.pool.Exec(ctx, `UPDATE friendships SET status='accepted', updated_at=NOW()
		WHERE user_id=$1 AND friend_id=$2 AND status='pending' AND requested_by=$3`, firstID, secondID, requesterID)
	if err != nil {
		return fmt.Errorf("accept friend: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	return nil
}

func (s *UserStore) DeleteFriend(ctx context.Context, id, otherID int64) error {
	if id == otherID {
		return user.ErrForbidden
	}
	firstID, secondID := orderedPair(id, otherID)
	command, err := s.pool.Exec(ctx, `DELETE FROM friendships WHERE user_id=$1 AND friend_id=$2`, firstID, secondID)
	if err != nil {
		return fmt.Errorf("delete friend: %w", err)
	}
	if command.RowsAffected() == 0 {
		return user.ErrNotFound
	}
	return nil
}

func (s *UserStore) FriendIDs(ctx context.Context, id int64) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT CASE WHEN user_id=$1 THEN friend_id ELSE user_id END
		FROM friendships WHERE status='accepted' AND (user_id=$1 OR friend_id=$1)`, id)
	if err != nil {
		return nil, fmt.Errorf("query friend ids: %w", err)
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var friendID int64
		if err := rows.Scan(&friendID); err != nil {
			return nil, fmt.Errorf("scan friend id: %w", err)
		}
		ids = append(ids, friendID)
	}
	return ids, rows.Err()
}

func (s *UserStore) AreFriends(ctx context.Context, firstID, secondID int64) (bool, error) {
	firstID, secondID = orderedPair(firstID, secondID)
	var value bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM friendships
		WHERE user_id=$1 AND friend_id=$2 AND status='accepted')`, firstID, secondID).Scan(&value)
	if err != nil {
		return false, fmt.Errorf("check friendship: %w", err)
	}
	return value, nil
}

func (s *UserStore) CanDirectMessage(ctx context.Context, senderID, recipientID int64) (bool, error) {
	if senderID == recipientID {
		return false, nil
	}
	var visibility user.Visibility
	err := s.pool.QueryRow(ctx, `SELECT profile_visibility FROM user_settings WHERE user_id=$1`, recipientID).Scan(&visibility)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, user.ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("check direct message permission: %w", err)
	}
	if visibility == user.VisibilityPublic {
		return true, nil
	}
	if visibility == user.VisibilityFriendsOnly {
		return s.AreFriends(ctx, senderID, recipientID)
	}
	return false, nil
}

func (s *UserStore) DMConversations(ctx context.Context, id int64) ([]user.DMConversation, error) {
	rows, err := s.pool.Query(ctx, `WITH messages AS (
		SELECT DISTINCT ON (other_id) other_id, body, created_at
		FROM (SELECT CASE WHEN sender_id=$1 THEN recipient_id ELSE sender_id END AS other_id,
			body, created_at, id FROM direct_messages WHERE sender_id=$1 OR recipient_id=$1) all_messages
		ORDER BY other_id, id DESC
	), unread AS (
		SELECT sender_id AS other_id, COUNT(*) AS count FROM direct_messages
		WHERE recipient_id=$1 AND read_at IS NULL GROUP BY sender_id
	)
	SELECT m.other_id, s.display_name, s.accent_color, s.profile_visibility,
		m.body, m.created_at, COALESCE(u.count, 0)
	FROM messages m JOIN user_settings s ON s.user_id=m.other_id
	LEFT JOIN unread u ON u.other_id=m.other_id ORDER BY m.created_at DESC`, id)
	if err != nil {
		return nil, fmt.Errorf("query direct message conversations: %w", err)
	}
	defer rows.Close()
	values := make([]user.DMConversation, 0)
	for rows.Next() {
		var value user.DMConversation
		if err := rows.Scan(&value.UserID, &value.DisplayName, &value.AccentColor, &value.Visibility,
			&value.LastMessage, &value.LastMessageAt, &value.UnreadCount); err != nil {
			return nil, fmt.Errorf("scan direct message conversation: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read direct message conversations: %w", err)
	}
	sort.Slice(values, func(i, j int) bool { return values[i].LastMessageAt.After(values[j].LastMessageAt) })
	return values, nil
}

func (s *UserStore) SystemAnnouncements(ctx context.Context, userID int64, beforeID int64, limit int) ([]user.SystemAnnouncement, error) {
	rows, err := s.pool.Query(ctx, `SELECT a.id,a.body,COALESCE(a.published_at,a.publish_at,a.created_at),reads.read_at
		FROM system_announcements a LEFT JOIN system_announcement_reads reads
			ON reads.announcement_id=a.id AND reads.user_id=$1
		WHERE (a.status='published' OR (a.status='scheduled' AND a.publish_at<=NOW()))
			AND (a.expires_at IS NULL OR a.expires_at>NOW()) AND ($2=0 OR a.id<$2)
		ORDER BY a.id DESC LIMIT $3`, userID, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("query system announcements: %w", err)
	}
	defer rows.Close()
	values := make([]user.SystemAnnouncement, 0)
	for rows.Next() {
		var value user.SystemAnnouncement
		if err := rows.Scan(&value.ID, &value.Body, &value.CreatedAt, &value.ReadAt); err != nil {
			return nil, fmt.Errorf("scan system announcement: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read system announcements: %w", err)
	}
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
	}
	return values, nil
}

func (s *UserStore) MarkSystemAnnouncementsRead(ctx context.Context, userID, upToAnnouncementID int64) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO system_announcement_reads (user_id,announcement_id)
		SELECT $1,a.id FROM system_announcements a
		WHERE a.id<=$2 AND (a.status='published' OR (a.status='scheduled' AND a.publish_at<=NOW()))
			AND (a.expires_at IS NULL OR a.expires_at>NOW())
		ON CONFLICT (user_id,announcement_id) DO NOTHING`, userID, upToAnnouncementID)
	if err != nil {
		return fmt.Errorf("mark system announcements read: %w", err)
	}
	return nil
}

func (s *UserStore) SystemAnnouncementUnreadCount(ctx context.Context, userID int64) (int64, error) {
	var count int64
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM system_announcements a
		LEFT JOIN system_announcement_reads reads ON reads.announcement_id=a.id AND reads.user_id=$1
		WHERE reads.announcement_id IS NULL AND (a.status='published' OR (a.status='scheduled' AND a.publish_at<=NOW()))
			AND (a.expires_at IS NULL OR a.expires_at>NOW())`, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread system announcements: %w", err)
	}
	return count, nil
}

func (s *UserStore) DirectMessages(ctx context.Context, id, otherID int64, beforeID int64, limit int) ([]user.DirectMessage, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, sender_id, recipient_id, body, created_at, read_at
		FROM direct_messages WHERE ((sender_id=$1 AND recipient_id=$2) OR (sender_id=$2 AND recipient_id=$1))
		AND ($3=0 OR id<$3) ORDER BY id DESC LIMIT $4`, id, otherID, beforeID, limit)
	if err != nil {
		return nil, fmt.Errorf("query direct messages: %w", err)
	}
	defer rows.Close()
	values := make([]user.DirectMessage, 0)
	for rows.Next() {
		var value user.DirectMessage
		if err := rows.Scan(&value.ID, &value.SenderID, &value.RecipientID, &value.Body, &value.CreatedAt, &value.ReadAt); err != nil {
			return nil, fmt.Errorf("scan direct message: %w", err)
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for left, right := 0, len(values)-1; left < right; left, right = left+1, right-1 {
		values[left], values[right] = values[right], values[left]
	}
	return values, nil
}

func (s *UserStore) CreateDirectMessage(ctx context.Context, senderID, recipientID int64, body string) (user.DirectMessage, error) {
	var value user.DirectMessage
	err := s.pool.QueryRow(ctx, `INSERT INTO direct_messages (sender_id, recipient_id, body)
		SELECT $1::BIGINT, $2::BIGINT, $3::TEXT FROM user_settings settings WHERE settings.user_id=$2::BIGINT AND $1::BIGINT<>$2::BIGINT AND
		(settings.profile_visibility='public' OR (settings.profile_visibility='friends_only' AND EXISTS (
			SELECT 1 FROM friendships f WHERE f.user_id=LEAST($1::BIGINT, $2::BIGINT) AND f.friend_id=GREATEST($1::BIGINT, $2::BIGINT) AND f.status='accepted')))
		RETURNING id, sender_id, recipient_id, body, created_at, read_at`, senderID, recipientID, body).
		Scan(&value.ID, &value.SenderID, &value.RecipientID, &value.Body, &value.CreatedAt, &value.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.DirectMessage{}, user.ErrForbidden
	}
	if err != nil {
		return user.DirectMessage{}, fmt.Errorf("create direct message: %w", err)
	}
	return value, nil
}

func (s *UserStore) MarkDirectMessagesRead(ctx context.Context, recipientID, senderID, upToMessageID int64) (user.DirectMessageReadReceipt, error) {
	var receipt user.DirectMessageReadReceipt
	err := s.pool.QueryRow(ctx, `WITH updated AS (
		UPDATE direct_messages SET read_at=NOW()
		WHERE recipient_id=$1 AND sender_id=$2 AND id<=$3 AND read_at IS NULL
		RETURNING id, read_at
	), candidates AS (
		SELECT id, read_at FROM updated
		UNION ALL
		SELECT id, read_at FROM direct_messages
		WHERE recipient_id=$1 AND sender_id=$2 AND id<=$3 AND read_at IS NOT NULL
	)
	SELECT $1, id, read_at FROM candidates ORDER BY id DESC LIMIT 1`, recipientID, senderID, upToMessageID).
		Scan(&receipt.ReaderID, &receipt.UpToMessageID, &receipt.ReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.DirectMessageReadReceipt{}, user.ErrNotFound
	}
	if err != nil {
		return user.DirectMessageReadReceipt{}, fmt.Errorf("mark direct messages read: %w", err)
	}
	return receipt, nil
}

func (s *UserStore) ByEmail(ctx context.Context, email string) (user.User, error) {
	return s.queryOne(ctx, `SELECT id, email, password_hash, created_at FROM users WHERE email = $1`, email)
}

func (s *UserStore) ProfileByID(ctx context.Context, id int64) (user.Profile, error) {
	const query = `SELECT u.id, s.display_name, s.bio, COALESCE(s.country_code, ''),
		COALESCE(s.avatar_object_key, ''), COALESCE(s.banner_object_key, ''),
		s.banner_preset, s.accent_color, s.profile_visibility, s.allow_friend_requests,
		u.created_at, s.updated_at
		FROM users u JOIN user_settings s ON s.user_id = u.id WHERE u.id = $1`
	return s.queryProfile(ctx, query, id)
}

func (s *UserStore) UpdateSettings(ctx context.Context, id int64, update user.SettingsUpdate) (user.Profile, error) {
	const query = `UPDATE user_settings SET display_name = $2, bio = $3,
		country_code = NULLIF($4, ''), accent_color = $5, profile_visibility = $6,
		banner_preset = $7, allow_friend_requests = $8,
		updated_at = NOW() WHERE user_id = $1
		RETURNING user_id, display_name, bio, COALESCE(country_code, ''),
		COALESCE(avatar_object_key, ''), COALESCE(banner_object_key, ''),
		banner_preset, accent_color, profile_visibility, allow_friend_requests,
		(SELECT created_at FROM users WHERE id = $1), updated_at`
	profile, err := s.queryProfile(ctx, query, id, update.DisplayName, update.Bio, update.CountryCode, update.AccentColor, update.Visibility, update.BannerPreset, update.AllowFriendRequests)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return user.Profile{}, user.ErrDisplayNameExists
	}
	return profile, err
}

func (s *UserStore) UpdateAccount(ctx context.Context, id int64, update user.AccountUpdate) (user.User, error) {
	const query = `UPDATE users SET email=$2,
		password_hash=COALESCE(NULLIF($3, ''), password_hash)
		WHERE id=$1 RETURNING id, email, password_hash, created_at`
	var value user.User
	err := s.pool.QueryRow(ctx, query, id, update.Email, update.PasswordHash).Scan(
		&value.ID, &value.Email, &value.PasswordHash, &value.CreatedAt,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return user.User{}, user.ErrEmailExists
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("update account: %w", err)
	}
	return value, nil
}

// DeleteAccount permanently removes an account after atomically confirming its
// current display name. Foreign-key cascades remove all product data owned by
// or connected to the user.
func (s *UserStore) DeleteAccount(ctx context.Context, id int64, confirmedDisplayName string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account deletion: %w", err)
	}
	defer tx.Rollback(ctx)

	var displayName string
	err = tx.QueryRow(ctx, `SELECT display_name FROM user_settings WHERE user_id=$1 FOR UPDATE`, id).Scan(&displayName)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load account deletion confirmation: %w", err)
	}
	if displayName != confirmedDisplayName {
		return user.ErrConfirmationMismatch
	}

	command, err := tx.Exec(ctx, `DELETE FROM users WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete account: %w", err)
	}
	if command.RowsAffected() != 1 {
		return user.ErrNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account deletion: %w", err)
	}
	return nil
}

func (s *UserStore) Ranking(ctx context.Context, id int64) (user.Ranking, error) {
	const query = `SELECT rank, work_seconds-play_seconds, work_seconds, play_seconds FROM (
		SELECT user_id, work_seconds, play_seconds,
			RANK() OVER (ORDER BY work_seconds-play_seconds DESC) AS rank
		FROM leaderboard_stats
	) ranked WHERE user_id=$1`
	var value user.Ranking
	err := s.pool.QueryRow(ctx, query, id).Scan(&value.Rank, &value.ScoreSeconds, &value.WorkSeconds, &value.PlaySeconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Ranking{}, user.ErrNotFound
	}
	if err != nil {
		return user.Ranking{}, fmt.Errorf("query ranking: %w", err)
	}
	return value, nil
}

func (s *UserStore) Leaderboard(ctx context.Context, metric, direction string, page, pageSize int) (user.LeaderboardPage, error) {
	expression := "work_seconds-play_seconds"
	if metric == "work" {
		expression = "work_seconds"
	} else if metric == "play" {
		expression = "play_seconds"
	}
	order := "DESC"
	if direction == "asc" {
		order = "ASC"
	}
	query := `SELECT user_id, display_name, accent_color, profile_visibility, rank,
		work_seconds, play_seconds, work_seconds-play_seconds
		FROM (
			SELECT ranking.user_id, settings.display_name, settings.accent_color, settings.profile_visibility,
				ranking.work_seconds, ranking.play_seconds,
				RANK() OVER (ORDER BY ` + expression + ` DESC) AS rank
			FROM leaderboard_stats ranking
			JOIN user_settings settings ON settings.user_id=ranking.user_id
		) ranked
		ORDER BY ` + expression + ` ` + order + `, user_id ASC LIMIT $1 OFFSET $2`
	result := user.LeaderboardPage{Entries: make([]user.LeaderboardEntry, 0), Page: page, PageSize: pageSize}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM leaderboard_stats`).Scan(&result.TotalUsers); err != nil {
		return user.LeaderboardPage{}, fmt.Errorf("count leaderboard: %w", err)
	}
	rows, err := s.pool.Query(ctx, query, pageSize, (page-1)*pageSize)
	if err != nil {
		return user.LeaderboardPage{}, fmt.Errorf("query leaderboard: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var entry user.LeaderboardEntry
		if err := rows.Scan(&entry.UserID, &entry.DisplayName, &entry.AccentColor, &entry.Visibility,
			&entry.Rank, &entry.WorkSeconds, &entry.PlaySeconds, &entry.TotalSeconds); err != nil {
			return user.LeaderboardPage{}, fmt.Errorf("scan leaderboard: %w", err)
		}
		result.Entries = append(result.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		return user.LeaderboardPage{}, fmt.Errorf("read leaderboard: %w", err)
	}
	result.TotalPages = int((result.TotalUsers + int64(pageSize) - 1) / int64(pageSize))
	return result, nil
}

func (s *UserStore) queryProfile(ctx context.Context, query string, arguments ...any) (user.Profile, error) {
	var profile user.Profile
	err := s.pool.QueryRow(ctx, query, arguments...).Scan(
		&profile.UserID, &profile.DisplayName, &profile.Bio, &profile.CountryCode,
		&profile.AvatarObjectKey, &profile.BannerObjectKey, &profile.BannerPreset,
		&profile.AccentColor, &profile.Visibility,
		&profile.AllowFriendRequests,
		&profile.JoinedAt, &profile.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Profile{}, user.ErrNotFound
	}
	if err != nil {
		return user.Profile{}, fmt.Errorf("query user profile: %w", err)
	}
	return profile, nil
}

func (s *UserStore) ByID(ctx context.Context, id int64) (user.User, error) {
	return s.queryOne(ctx, `SELECT id, email, password_hash, created_at FROM users WHERE id = $1`, id)
}

func (s *UserStore) queryOne(ctx context.Context, query string, argument any) (user.User, error) {
	var value user.User
	err := s.pool.QueryRow(ctx, query, argument).Scan(
		&value.ID, &value.Email, &value.PasswordHash, &value.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.User{}, user.ErrNotFound
	}
	if err != nil {
		return user.User{}, fmt.Errorf("query user: %w", err)
	}
	return value, nil
}
