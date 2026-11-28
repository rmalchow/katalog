-- +goose Up
-- An abandoned attempt (attempt-abandon design.md Decision 2): hidden from the learner's own lists,
-- the dashboard's Continue strip and the weekly reminder, otherwise untouched. NULL: not abandoned.
-- Setting or clearing it is no activity: last activity stays GREATEST(updated_at, pushed_at), so the
-- column is written without touching updated_at.
ALTER TABLE attempts ADD COLUMN abandoned_at timestamptz;

-- +goose Down
ALTER TABLE attempts DROP COLUMN abandoned_at;
