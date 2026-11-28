-- +goose Up
-- Platform reviews (platform-reviews design.md Decision 2): server_ai reviews have no reviewing user,
-- carry details and the job that produced them; attempts carry the trust of their pass.
ALTER TABLE reviews ALTER COLUMN reviewer_id DROP NOT NULL;
ALTER TABLE reviews DROP CONSTRAINT reviews_reviewer_kind_check;
ALTER TABLE reviews
  ADD CONSTRAINT reviews_reviewer_kind_check CHECK (reviewer_kind IN ('ai', 'human', 'server_ai')),
  ADD COLUMN details   jsonb,
  ADD COLUMN ai_job_id uuid UNIQUE REFERENCES ai_jobs (id) ON DELETE SET NULL,
  ADD CONSTRAINT reviews_server_ai_reviewer CHECK ((reviewer_kind = 'server_ai') = (reviewer_id IS NULL)),
  ADD CONSTRAINT reviews_server_ai_details  CHECK ((reviewer_kind = 'server_ai') = (details IS NOT NULL));

ALTER TABLE attempts ADD COLUMN passed_trust text
  CHECK (passed_trust IN ('self_reported', 'trusted', 'reviewer'));
-- Backfill: the trust of the highest-ranked passing deciding review per attempt (Decision 14).
WITH deciding AS (
  SELECT s.attempt_id, r.reviewer_kind, r.verdict,
         row_number() OVER (PARTITION BY r.submission_id
           ORDER BY CASE r.reviewer_kind WHEN 'human' THEN 3 WHEN 'server_ai' THEN 2 ELSE 1 END DESC,
                    r.created_at DESC, r.id DESC) AS n
  FROM reviews r JOIN submissions s ON s.id = r.submission_id),
best AS (
  SELECT attempt_id, max(CASE reviewer_kind WHEN 'human' THEN 3 WHEN 'server_ai' THEN 2 ELSE 1 END) AS rank
  FROM deciding WHERE n = 1 AND verdict = 'passed' GROUP BY attempt_id)
UPDATE attempts a SET passed_trust = CASE b.rank WHEN 3 THEN 'reviewer' WHEN 2 THEN 'trusted' ELSE 'self_reported' END
FROM best b WHERE b.attempt_id = a.id AND a.status = 'passed';
ALTER TABLE attempts ADD CONSTRAINT attempts_passed_trust CHECK ((status = 'passed') = (passed_trust IS NOT NULL));

-- +goose Down
ALTER TABLE attempts DROP CONSTRAINT attempts_passed_trust, DROP COLUMN passed_trust;
DELETE FROM reviews WHERE reviewer_kind = 'server_ai';
ALTER TABLE reviews DROP CONSTRAINT reviews_server_ai_details, DROP CONSTRAINT reviews_server_ai_reviewer,
  DROP COLUMN ai_job_id, DROP COLUMN details, DROP CONSTRAINT reviews_reviewer_kind_check;
ALTER TABLE reviews ADD CONSTRAINT reviews_reviewer_kind_check CHECK (reviewer_kind IN ('ai', 'human')),
  ALTER COLUMN reviewer_id SET NOT NULL;
