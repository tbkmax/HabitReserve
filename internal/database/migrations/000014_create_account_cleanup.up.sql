CREATE TABLE account_auto_delete_policy (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    inactivity_days INTEGER NOT NULL DEFAULT 30 CHECK (inactivity_days BETWEEN 30 AND 3650),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO account_auto_delete_policy (id) VALUES (1);

CREATE TABLE account_auto_delete_whitelist (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    reason TEXT NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO account_auto_delete_whitelist (user_id, reason)
SELECT id, 'Built-in demo account'
FROM users WHERE is_demo = TRUE
ON CONFLICT (user_id) DO NOTHING;
