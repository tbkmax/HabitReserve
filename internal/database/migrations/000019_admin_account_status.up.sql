ALTER TABLE users
    ADD COLUMN suspended_at TIMESTAMPTZ,
    ADD COLUMN deletion_due_at TIMESTAMPTZ;

CREATE INDEX users_deletion_due_idx ON users (deletion_due_at)
    WHERE deletion_due_at IS NOT NULL;

-- A deletion can only finish after its grace period. Related PostgreSQL rows
-- still follow the existing foreign-key cascades.
