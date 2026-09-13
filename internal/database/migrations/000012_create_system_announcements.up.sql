CREATE TABLE system_announcements (
    id BIGSERIAL PRIMARY KEY,
    body VARCHAR(2000) NOT NULL CHECK (LENGTH(BTRIM(body)) > 0),
    audience VARCHAR(16) NOT NULL DEFAULT 'all' CHECK (audience = 'all'),
    status VARCHAR(16) NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'scheduled', 'published', 'cancelled')),
    publish_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    published_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    created_by BIGINT REFERENCES admin_users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK (expires_at IS NULL OR publish_at IS NULL OR expires_at > publish_at)
);

CREATE INDEX system_announcements_visible_idx
    ON system_announcements (publish_at DESC, id DESC)
    WHERE status IN ('scheduled', 'published');

CREATE TABLE system_announcement_reads (
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    announcement_id BIGINT NOT NULL REFERENCES system_announcements(id) ON DELETE CASCADE,
    read_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, announcement_id)
);
