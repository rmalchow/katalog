-- +goose Up
-- The AI call ledger and the safety limits (ai-usage-limits design.md Decisions 2, 5, 6).
ALTER TABLE instance_settings
  ADD COLUMN ai_budget_daily_usd numeric(12,2) CHECK (ai_budget_daily_usd > 0),
  ADD COLUMN ai_calls_per_minute integer NOT NULL DEFAULT 20 CHECK (ai_calls_per_minute BETWEEN 1 AND 600),
  ADD COLUMN ai_calls_per_job    integer NOT NULL DEFAULT 12 CHECK (ai_calls_per_job BETWEEN 1 AND 100);

CREATE TABLE ai_calls (
    id                  uuid          PRIMARY KEY,
    job_id              uuid          REFERENCES ai_jobs (id) ON DELETE SET NULL,
    batch_id            uuid          REFERENCES ai_batches (id) ON DELETE SET NULL,
    job_kind            text          NOT NULL,                 -- review | kata_check | test | …
    task                text          NOT NULL
                        CHECK (task IN ('review', 'kata_check', 'dry_run', 'test', 'repair', 'escalation')),
    attempt             integer       NOT NULL,                 -- 1-based ordinal of the call within its job
    protocol            text          NOT NULL DEFAULT '',      -- openai | anthropic ('' for carried-over rows)
    provider            text          NOT NULL DEFAULT '',      -- display name at call time: "OpenRouter"
    model               text          NOT NULL,                 -- requested: "anthropic/claude-sonnet-5.5"
    provider_model      text          NOT NULL DEFAULT '',      -- reported by the provider
    batch               boolean       NOT NULL DEFAULT false,
    settings_version    bigint,
    input_tokens        integer       NOT NULL DEFAULT 0,
    cached_input_tokens integer       NOT NULL DEFAULT 0,
    output_tokens       integer       NOT NULL DEFAULT 0,       -- includes reasoning tokens
    reasoning_tokens    integer       NOT NULL DEFAULT 0,
    cost_usd            numeric(12,6) NOT NULL DEFAULT 0,
    cost_source         text          NOT NULL DEFAULT 'none'
                        CHECK (cost_source IN ('none', 'provider', 'prices', 'unknown')),
    latency_ms          integer,                                -- NULL for batch results and carried-over rows
    outcome             text          CHECK (outcome IN ('ok', 'invalid', 'error', 'refused')),  -- NULL: in flight
    error_code          text,
    error_message       text,                                   -- redacted, ≤ 300 characters
    started_at          timestamptz   NOT NULL,
    ended_at            timestamptz,
    CONSTRAINT ai_calls_ended CHECK ((outcome IS NULL) = (ended_at IS NULL))
);
CREATE INDEX ai_calls_window  ON ai_calls (started_at) WHERE NOT batch;          -- rate limit (Decision 6)
CREATE INDEX ai_calls_ended   ON ai_calls (ended_at) WHERE ended_at IS NOT NULL;  -- spend, series
CREATE INDEX ai_calls_job     ON ai_calls (job_id) WHERE job_id IS NOT NULL;      -- call limit, job totals
CREATE INDEX ai_calls_list    ON ai_calls (started_at DESC, id DESC);             -- recent calls
CREATE INDEX ai_calls_open    ON ai_calls (started_at) WHERE outcome IS NULL;     -- abandoned sweep

-- Carry over finished jobs as one summary row each, so the month's spend does not drop at deploy.
INSERT INTO ai_calls (id, job_id, batch_id, job_kind, task, attempt, model, provider_model, batch,
                      settings_version, input_tokens, cached_input_tokens, output_tokens, cost_usd, cost_source,
                      outcome, error_code, error_message, started_at, ended_at)
SELECT gen_random_uuid(), j.id, j.batch_id, j.kind,
       CASE WHEN j.kind = 'kata_check' AND j.payload->>'trigger' = 'dry_run' THEN 'dry_run' ELSE j.kind END,
       1, j.model, j.model, j.batch, j.settings_version, j.input_tokens, j.cached_input_tokens, j.output_tokens,
       j.cost_usd, j.cost_source,
       CASE WHEN j.state = 'done' THEN 'ok' ELSE 'error' END,
       CASE WHEN j.state = 'done' THEN NULL ELSE j.error_code END,
       CASE WHEN j.state = 'done' THEN NULL ELSE j.error_message END,
       COALESCE(j.started_at, j.finished_at), j.finished_at
FROM ai_jobs j
WHERE j.finished_at IS NOT NULL AND j.kind IN ('review', 'kata_check', 'test')
  AND (j.input_tokens + j.cached_input_tokens + j.output_tokens > 0 OR j.cost_usd > 0);

-- +goose Down
DROP TABLE ai_calls;
ALTER TABLE instance_settings
  DROP COLUMN ai_calls_per_job,
  DROP COLUMN ai_calls_per_minute,
  DROP COLUMN ai_budget_daily_usd;
