-- +goose Up
-- An admin's acknowledgement of a held version (held-acknowledge design.md Decision 1): the version
-- stays held, but leaves the admin's attention lists. Cleared whenever the version changes state
-- (released, published by a later check), so it is per version and per hold.
ALTER TABLE kata_versions
  ADD COLUMN acknowledged_at   timestamptz,
  ADD COLUMN acknowledged_by   uuid REFERENCES users (id) ON DELETE SET NULL,
  ADD COLUMN acknowledge_note  text;

-- Reused results (Decision 4): every row that shares a job with an earlier row made no model call of
-- its own. Before this change only rows copied from a done job carried reused_from, and that could
-- point at another copy; rows that waited on a queued or running job carried nothing. From now on
-- reused_from always names the first row of the job, the one whose request made the call.
UPDATE kata_checks c SET reused_from = o.id
  FROM (SELECT DISTINCT ON (job_id) id, job_id FROM kata_checks WHERE job_id IS NOT NULL
        ORDER BY job_id, created_at, id) o
  WHERE c.job_id = o.job_id AND c.id <> o.id AND c.reused_from IS DISTINCT FROM o.id;
UPDATE kata_checks c SET reused_from = NULL
  FROM (SELECT DISTINCT ON (job_id) id FROM kata_checks WHERE job_id IS NOT NULL
        ORDER BY job_id, created_at, id) o
  WHERE c.id = o.id AND c.reused_from IS NOT NULL;
CREATE INDEX kata_checks_reused_from ON kata_checks (reused_from) WHERE reused_from IS NOT NULL;

-- +goose Down
DROP INDEX kata_checks_reused_from;
ALTER TABLE kata_versions
  DROP COLUMN acknowledge_note, DROP COLUMN acknowledged_by, DROP COLUMN acknowledged_at;
