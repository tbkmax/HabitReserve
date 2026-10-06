ALTER TABLE time_bank_states
    ADD COLUMN balance_milliseconds BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN activity_elapsed_milliseconds BIGINT NOT NULL DEFAULT 0
        CHECK (activity_elapsed_milliseconds >= 0);

UPDATE time_bank_states SET
    balance_milliseconds = balance_seconds * 1000,
    activity_elapsed_milliseconds = activity_elapsed_seconds * 1000;

ALTER TABLE time_bank_sessions
    ADD COLUMN duration_milliseconds BIGINT NOT NULL DEFAULT 0;
UPDATE time_bank_sessions SET duration_milliseconds = duration_seconds * 1000;
ALTER TABLE time_bank_sessions
    DROP CONSTRAINT IF EXISTS time_bank_sessions_duration_seconds_check,
    ADD CONSTRAINT time_bank_sessions_duration_seconds_check CHECK (duration_seconds >= 0),
    ADD CONSTRAINT time_bank_sessions_duration_milliseconds_check CHECK (duration_milliseconds > 0);

ALTER TABLE leaderboard_stats
    ADD COLUMN work_milliseconds BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN play_milliseconds BIGINT NOT NULL DEFAULT 0;
UPDATE leaderboard_stats SET
    work_milliseconds = work_seconds * 1000,
    play_milliseconds = play_seconds * 1000;

CREATE TABLE time_bank_action_receipts (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    action_id UUID NOT NULL,
    action_name VARCHAR(16) NOT NULL,
    expected_version BIGINT NOT NULL,
    client_action_at TIMESTAMPTZ,
    result JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, action_id)
);

CREATE INDEX time_bank_action_receipts_created_idx
    ON time_bank_action_receipts (user_id, created_at);
