CREATE TABLE admin_jobs (
    id BIGSERIAL PRIMARY KEY,
    job_type VARCHAR(64) NOT NULL,
    state VARCHAR(16) NOT NULL CHECK (state IN ('running', 'succeeded', 'failed')),
    progress INTEGER NOT NULL DEFAULT 0 CHECK (progress BETWEEN 0 AND 100),
    retry_count INTEGER NOT NULL DEFAULT 0 CHECK (retry_count >= 0),
    error_summary VARCHAR(240) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    started_at TIMESTAMPTZ,
    finished_at TIMESTAMPTZ
);

CREATE INDEX admin_jobs_recent_idx ON admin_jobs (created_at DESC, id DESC);
CREATE INDEX admin_jobs_failed_idx ON admin_jobs (created_at DESC) WHERE state = 'failed';
