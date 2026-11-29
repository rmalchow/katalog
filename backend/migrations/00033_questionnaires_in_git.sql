-- +goose Up
-- Kata quizzes (questionnaires-in-git): a format version 2 kata lists quizzes in its manifest, each a
-- questionnaire body in a file of the repository. Indexing stores them parsed, in manifest order, as
-- [{id, when, file, title, intro, expiresIn, questions}], so the api can create a quiz questionnaire
-- from the attempted version without reading git. Versions indexed before have none.
ALTER TABLE kata_versions ADD COLUMN quizzes jsonb NOT NULL DEFAULT '[]';

-- A questionnaire made from a kata quiz names the quiz and the version it came from (for the page
-- header). fetched_at is the first bearer read of a submitted questionnaire's answers: retention runs
-- from it (7 days), or from the submission when no agent ever fetched them (30 days).
ALTER TABLE questionnaires
  ADD COLUMN quiz_id         text,
  ADD COLUMN kata_version_id uuid REFERENCES kata_versions (id) ON DELETE SET NULL,
  ADD COLUMN fetched_at      timestamptz;

-- One open questionnaire per attempt and quiz: a second create answers with the open one.
CREATE UNIQUE INDEX questionnaires_open_quiz_idx ON questionnaires (attempt_id, quiz_id)
  WHERE quiz_id IS NOT NULL AND status = 'open';
CREATE INDEX questionnaires_submitted_idx ON questionnaires (ended_at) WHERE status = 'submitted';

-- Submitted questionnaires were kept until deleted. Counting them as fetched now deletes them 7 days
-- after the deploy instead of at the first sweep; the learner can journal them meanwhile with
-- `katalog questionnaire get <id> --journal`.
UPDATE questionnaires SET fetched_at = now() WHERE status = 'submitted';

-- +goose Down
DROP INDEX questionnaires_submitted_idx;
DROP INDEX questionnaires_open_quiz_idx;
ALTER TABLE questionnaires DROP COLUMN fetched_at, DROP COLUMN kata_version_id, DROP COLUMN quiz_id;
ALTER TABLE kata_versions DROP COLUMN quizzes;
