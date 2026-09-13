ALTER TABLE users ADD COLUMN last_seen_at TIMESTAMPTZ;

UPDATE users SET last_seen_at = created_at;

ALTER TABLE users ALTER COLUMN last_seen_at SET NOT NULL;
ALTER TABLE users ALTER COLUMN last_seen_at SET DEFAULT NOW();
