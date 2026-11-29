-- +goose Up
-- Workspace links (page-breadcrumbs): the workspace an attempt is worked in, and the workspace an
-- ad-hoc questionnaire is journaled into, so the web app can show profile / workspace / attempt /
-- questionnaire breadcrumbs. Deleting the workspace drops the link; nothing else depends on it.
ALTER TABLE attempts ADD COLUMN workspace_id uuid REFERENCES workspaces (id) ON DELETE SET NULL;
ALTER TABLE questionnaires ADD COLUMN workspace_id uuid REFERENCES workspaces (id) ON DELETE SET NULL;

-- A questionnaire keeps at most one link: an attempt, a kata or a workspace.
ALTER TABLE questionnaires DROP CONSTRAINT questionnaires_one_link;
ALTER TABLE questionnaires ADD CONSTRAINT questionnaires_one_link
  CHECK (num_nonnulls(attempt_id, kata_id, workspace_id) <= 1);

-- +goose Down
ALTER TABLE questionnaires DROP CONSTRAINT questionnaires_one_link;
ALTER TABLE questionnaires DROP COLUMN workspace_id;
ALTER TABLE questionnaires ADD CONSTRAINT questionnaires_one_link CHECK (attempt_id IS NULL OR kata_id IS NULL);
ALTER TABLE attempts DROP COLUMN workspace_id;
