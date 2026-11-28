-- +goose Up
-- AI batching is removed (ai-cleanups design.md Decision 4): kata checks of every trigger run as
-- single requests. Jobs still waiting in a submitted batch go back to the queue and run as single
-- requests; the provider-side batch is abandoned (its results, if any, are never read).
UPDATE ai_jobs SET state = 'queued', run_after = now(), lease_until = NULL, tries = GREATEST(tries - 1, 0)
WHERE state = 'running' AND batch_id IS NOT NULL;

DROP INDEX IF EXISTS ai_jobs_batch;
ALTER TABLE ai_jobs DROP COLUMN batch_id, DROP COLUMN batch;
-- Dropping ai_calls.batch drops the partial index ai_calls_window; it comes back without the predicate.
ALTER TABLE ai_calls DROP COLUMN batch_id, DROP COLUMN batch;
CREATE INDEX ai_calls_window ON ai_calls (started_at);                           -- rate limit
DROP TABLE ai_batches;
ALTER TABLE instance_settings DROP COLUMN ai_batch_check;
-- Batch prices are no longer part of a price; strip them from the stored price table.
UPDATE instance_settings SET ai_prices = COALESCE(
  (SELECT jsonb_object_agg(m, p - 'batchInput' - 'batchOutput') FROM jsonb_each(ai_prices) AS e(m, p)), '{}'::jsonb)
WHERE ai_prices::text LIKE '%batch%';

-- The worker number of the api process running a job (ai-cleanups design.md Decision 2): the second
-- key of that process's session-level advisory lock. A running job whose worker's lock no session
-- holds belongs to a process that is gone and is failed as interrupted. NULL: claimed by a process
-- without a worker lock (older release); lease expiry recovers it.
ALTER TABLE ai_jobs ADD COLUMN worker integer;

-- +goose Down
ALTER TABLE ai_jobs DROP COLUMN worker;
CREATE TABLE ai_batches (
    id                uuid        PRIMARY KEY,
    provider_batch_id text        NOT NULL,
    protocol          text        NOT NULL,
    model             text        NOT NULL,
    state             text        NOT NULL DEFAULT 'submitted' CHECK (state IN ('submitted', 'ended', 'failed')),
    settings_version  bigint      NOT NULL,
    created_at        timestamptz NOT NULL,
    polled_at         timestamptz,
    ended_at          timestamptz,
    expires_at        timestamptz NOT NULL,
    error_message     text
);
CREATE INDEX ai_batches_open ON ai_batches (polled_at) WHERE state = 'submitted';
ALTER TABLE ai_jobs
  ADD COLUMN batch    boolean NOT NULL DEFAULT false,
  ADD COLUMN batch_id uuid REFERENCES ai_batches (id) ON DELETE SET NULL;
CREATE INDEX ai_jobs_batch ON ai_jobs (batch_id) WHERE batch_id IS NOT NULL;
DROP INDEX ai_calls_window;
ALTER TABLE ai_calls
  ADD COLUMN batch_id uuid REFERENCES ai_batches (id) ON DELETE SET NULL,
  ADD COLUMN batch    boolean NOT NULL DEFAULT false;
CREATE INDEX ai_calls_window ON ai_calls (started_at) WHERE NOT batch;
ALTER TABLE instance_settings
  ADD COLUMN ai_batch_check text NOT NULL DEFAULT 'auto' CHECK (ai_batch_check IN ('auto', 'off'));
