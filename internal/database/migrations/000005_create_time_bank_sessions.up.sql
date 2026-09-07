ALTER TABLE time_bank_states
    ADD COLUMN activity_started_at TIMESTAMPTZ;

UPDATE time_bank_states
SET activity_started_at = anchor_at
WHERE activity_mode IS NOT NULL;

CREATE TABLE time_bank_sessions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    mode VARCHAR(8) NOT NULL CHECK (mode IN ('working', 'playing')),
    started_at TIMESTAMPTZ NOT NULL,
    ended_at TIMESTAMPTZ NOT NULL,
    duration_seconds BIGINT NOT NULL CHECK (duration_seconds > 0),
    CHECK (ended_at >= started_at)
);

CREATE INDEX time_bank_sessions_user_started_idx
    ON time_bank_sessions (user_id, started_at DESC);
