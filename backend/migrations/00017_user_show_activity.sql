-- +goose Up
-- Whether the user's activity (days and streaks) is shown on their profile; the user can always see it.
ALTER TABLE users ADD COLUMN show_activity boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE users DROP COLUMN show_activity;
