CREATE TABLE time_bank_states (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    balance_seconds BIGINT NOT NULL DEFAULT 0,
    mode VARCHAR(8) NOT NULL DEFAULT 'idle'
        CHECK (mode IN ('idle', 'working', 'playing')),
    activity_mode VARCHAR(8)
        CHECK (activity_mode IN ('working', 'playing')),
    activity_elapsed_seconds BIGINT NOT NULL DEFAULT 0
        CHECK (activity_elapsed_seconds >= 0),
    anchor_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    version BIGINT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO time_bank_states (user_id)
SELECT id FROM users
ON CONFLICT (user_id) DO NOTHING;
