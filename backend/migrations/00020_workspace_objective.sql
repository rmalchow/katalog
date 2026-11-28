-- +goose Up
-- The learner's goal for a workspace, one line of at most 280 characters (workspace-objective-delete
-- design.md Decision 1); '' means none, like users.tagline.
ALTER TABLE workspaces ADD COLUMN objective text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE workspaces DROP COLUMN objective;
