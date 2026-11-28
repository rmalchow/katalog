-- +goose Up
-- Kata checks and checked publishing (kata-checks design.md Decisions 2, 11) and batched AI jobs (12, 13).
ALTER TABLE kata_versions
  ADD COLUMN state        text        NOT NULL DEFAULT 'published'
             CHECK (state IN ('pending_check', 'published', 'held')),
  ADD COLUMN unchecked    boolean     NOT NULL DEFAULT false,   -- published without a finished check
  ADD COLUMN published_at timestamptz,                          -- when it became published
  ADD COLUMN released_at  timestamptz,
  ADD COLUMN released_by  uuid        REFERENCES users (id) ON DELETE SET NULL,
  ADD COLUMN release_note text;
UPDATE kata_versions SET published_at = created_at;            -- every existing version is published
ALTER TABLE kata_versions ADD CONSTRAINT kata_versions_published_at
  CHECK ((state = 'published') = (published_at IS NOT NULL) OR state = 'held');
CREATE INDEX kata_versions_waiting ON kata_versions (created_at) WHERE state IN ('pending_check', 'held');

CREATE TABLE kata_checks (
    id             uuid        PRIMARY KEY,
    kata_id        uuid        NOT NULL REFERENCES katas (id) ON DELETE CASCADE,
    version_id     uuid        REFERENCES kata_versions (id) ON DELETE CASCADE,  -- NULL: a check of main
    commit_sha     text        NOT NULL,
    trigger        text        NOT NULL CHECK (trigger IN ('publish', 'dry_run', 'deferred', 'recheck')),
    requested_by   uuid        REFERENCES users (id) ON DELETE SET NULL,          -- dry run, re-check
    job_id         uuid        REFERENCES ai_jobs (id) ON DELETE SET NULL,        -- shared by reused rows
    prompt_version text        NOT NULL,                                          -- "kata_check/1"
    outcome        text        CHECK (outcome IN ('ok', 'advice', 'flagged')),    -- NULL until stored
    findings       jsonb       NOT NULL DEFAULT '[]',
    summary        text,
    details        jsonb,                          -- model, label, confidence, input, escalation (reserved)
    reused_from    uuid        REFERENCES kata_checks (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL,
    finished_at    timestamptz,
    CONSTRAINT kata_checks_target CHECK ((trigger = 'dry_run') = (version_id IS NULL)),
    CONSTRAINT kata_checks_finished CHECK ((outcome IS NULL) = (finished_at IS NULL))
);
CREATE INDEX kata_checks_kata    ON kata_checks (kata_id, created_at DESC);
CREATE INDEX kata_checks_version ON kata_checks (version_id, created_at DESC) WHERE version_id IS NOT NULL;
CREATE INDEX kata_checks_job     ON kata_checks (job_id) WHERE job_id IS NOT NULL;
CREATE INDEX kata_checks_quota   ON kata_checks (requested_by, created_at) WHERE trigger = 'dry_run';

CREATE TABLE ai_batches (
    id                uuid        PRIMARY KEY,
    provider_batch_id text        NOT NULL,          -- "msgbatch_01…" (Anthropic), "batch_…" (OpenRouter)
    protocol          text        NOT NULL,          -- anthropic | openrouter
    model             text        NOT NULL,
    state             text        NOT NULL DEFAULT 'submitted'
                      CHECK (state IN ('submitted', 'ended', 'failed')),
    settings_version  bigint      NOT NULL,
    created_at        timestamptz NOT NULL,
    polled_at         timestamptz,
    ended_at          timestamptz,
    expires_at        timestamptz NOT NULL,          -- created_at + the provider's completion window + 1 h
    error_message     text                           -- redacted, ≤ 300 chars
);
CREATE INDEX ai_batches_open ON ai_batches (polled_at) WHERE state = 'submitted';

ALTER TABLE ai_jobs
  ADD COLUMN batch    boolean NOT NULL DEFAULT false,   -- the kind asked for a batch (Decision 13)
  ADD COLUMN batch_id uuid REFERENCES ai_batches (id) ON DELETE SET NULL;
CREATE INDEX ai_jobs_batch ON ai_jobs (batch_id) WHERE batch_id IS NOT NULL;

ALTER TABLE instance_settings
  ADD COLUMN ai_batch_check       text NOT NULL DEFAULT 'auto' CHECK (ai_batch_check IN ('auto', 'off')),
  ADD COLUMN ai_unchecked_publish text NOT NULL DEFAULT 'hold' CHECK (ai_unchecked_publish IN ('hold', 'allow'));

-- +goose Down
ALTER TABLE instance_settings DROP COLUMN ai_unchecked_publish, DROP COLUMN ai_batch_check;
ALTER TABLE ai_jobs DROP COLUMN batch_id, DROP COLUMN batch;
DROP TABLE ai_batches;
DROP TABLE kata_checks;
UPDATE kata_versions SET state = 'published' WHERE state <> 'published';  -- development only
ALTER TABLE kata_versions DROP CONSTRAINT kata_versions_published_at, DROP COLUMN release_note,
  DROP COLUMN released_by, DROP COLUMN released_at, DROP COLUMN published_at, DROP COLUMN unchecked, DROP COLUMN state;
