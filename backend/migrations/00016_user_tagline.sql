-- +goose Up
-- A one-line plain-text tagline shown on the public profile; '' means none, like display_name.
ALTER TABLE users ADD COLUMN tagline text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE users DROP COLUMN tagline;
