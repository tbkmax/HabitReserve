ALTER TABLE user_settings
    ADD COLUMN banner_object_key TEXT,
    ADD COLUMN banner_updated_at TIMESTAMPTZ,
    ADD COLUMN banner_preset VARCHAR(16) NOT NULL DEFAULT 'midnight'
        CHECK (banner_preset IN ('midnight', 'sunset', 'dusk', 'breeze'));
