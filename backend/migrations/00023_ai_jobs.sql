-- +goose Up
-- The AI job queue and usage ledger (ai-provider design.md Decision 13). kind has no CHECK: later
-- changes register kinds in code. Prompts are never stored; raw_answer only for failed answers, 7 days.
CREATE TABLE ai_jobs (
    id                  uuid          PRIMARY KEY,
    kind                text          NOT NULL,
    subject_type        text,
    subject_id          uuid,
    user_id             uuid          REFERENCES users (id) ON DELETE SET NULL,
    state               text          NOT NULL DEFAULT 'queued'
                        CHECK (state IN ('queued', 'running', 'done', 'failed', 'cancelled')),
    payload             jsonb         NOT NULL DEFAULT '{}',
    result              jsonb,
    input_digest        text,
    tries               integer       NOT NULL DEFAULT 0,
    run_after           timestamptz   NOT NULL,
    lease_until         timestamptz,
    settings_version    bigint,
    model               text          NOT NULL DEFAULT '',
    input_tokens        integer       NOT NULL DEFAULT 0,
    cached_input_tokens integer       NOT NULL DEFAULT 0,
    output_tokens       integer       NOT NULL DEFAULT 0,
    cost_usd            numeric(12,6) NOT NULL DEFAULT 0,
    cost_source         text          NOT NULL DEFAULT 'none'
                        CHECK (cost_source IN ('none', 'provider', 'prices', 'unknown')),
    error_code          text,
    error_message       text,
    raw_answer          text,
    created_at          timestamptz   NOT NULL,
    started_at          timestamptz,
    finished_at         timestamptz
);
CREATE INDEX ai_jobs_claim    ON ai_jobs (run_after) WHERE state = 'queued';
CREATE INDEX ai_jobs_lease    ON ai_jobs (lease_until) WHERE state = 'running';
CREATE INDEX ai_jobs_digest   ON ai_jobs (kind, input_digest) WHERE input_digest IS NOT NULL;
CREATE INDEX ai_jobs_subject  ON ai_jobs (subject_type, subject_id);
CREATE INDEX ai_jobs_user     ON ai_jobs (user_id, created_at);
CREATE INDEX ai_jobs_created  ON ai_jobs (created_at DESC);
CREATE INDEX ai_jobs_finished ON ai_jobs (finished_at) WHERE finished_at IS NOT NULL;

-- One row: the circuit breaker shared by every api process (Decision 12).
CREATE TABLE ai_provider_state (
    singleton            boolean     PRIMARY KEY DEFAULT true CHECK (singleton),
    consecutive_failures integer     NOT NULL DEFAULT 0,
    open_until           timestamptz,
    settings_version     bigint      NOT NULL DEFAULT 0,
    last_error_at        timestamptz,
    last_error_code      text,
    last_error_message   text
);
INSERT INTO ai_provider_state DEFAULT VALUES;

-- +goose Down
DROP TABLE ai_provider_state;
DROP TABLE ai_jobs;
