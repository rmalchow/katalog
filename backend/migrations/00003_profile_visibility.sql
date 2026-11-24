-- +goose Up
ALTER TABLE instance_settings
    ADD COLUMN profile_visibility text NOT NULL DEFAULT 'public'
        CHECK (profile_visibility IN ('public', 'signed_in', 'private'));

-- +goose Down
ALTER TABLE instance_settings DROP COLUMN profile_visibility;
