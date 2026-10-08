\set ON_ERROR_STOP on

-- Required invocation:
--   psql -v recovery_cutoff='2026-09-27T01:02:03Z' -f scripts/settle_restored_time_banks.sql ...
--
-- Run this only against an isolated restored database, after an operator has
-- approved the recovery cutoff. It prevents restored running timers from
-- counting the entire outage as work or play time.

BEGIN;

CREATE TEMPORARY TABLE recovery_running_time_banks ON COMMIT DROP AS
SELECT user_id,
       mode,
       anchor_at AS started_at,
       GREATEST(anchor_at, LEAST(:'recovery_cutoff'::timestamptz, CURRENT_TIMESTAMP)) AS stopped_at,
       GREATEST(
           0,
           floor(extract(epoch FROM (
               GREATEST(anchor_at, LEAST(:'recovery_cutoff'::timestamptz, CURRENT_TIMESTAMP)) - anchor_at
           )) * 1000)::bigint
       ) AS elapsed_ms
FROM time_bank_states
WHERE mode IN ('working', 'playing');

INSERT INTO time_bank_sessions
    (user_id, mode, started_at, ended_at, duration_seconds, duration_milliseconds)
SELECT user_id, mode, started_at, stopped_at, elapsed_ms / 1000, elapsed_ms
FROM recovery_running_time_banks
WHERE elapsed_ms > 0;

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
FROM recovery_running_time_banks AS running
WHERE state.user_id = running.user_id;

UPDATE leaderboard_stats AS ranking
SET work_milliseconds = COALESCE((
        SELECT sum(duration_milliseconds)
        FROM time_bank_sessions
        WHERE user_id = ranking.user_id AND mode = 'working'
    ), 0),
    play_milliseconds = COALESCE((
        SELECT sum(duration_milliseconds)
        FROM time_bank_sessions
        WHERE user_id = ranking.user_id AND mode = 'playing'
    ), 0),
    work_seconds = floor(COALESCE((
        SELECT sum(duration_milliseconds)
        FROM time_bank_sessions
        WHERE user_id = ranking.user_id AND mode = 'working'
    ), 0) / 1000),
    play_seconds = floor(COALESCE((
        SELECT sum(duration_milliseconds)
        FROM time_bank_sessions
        WHERE user_id = ranking.user_id AND mode = 'playing'
    ), 0) / 1000),
    updated_at = CURRENT_TIMESTAMP
WHERE ranking.user_id IN (SELECT user_id FROM recovery_running_time_banks);

COMMIT;
