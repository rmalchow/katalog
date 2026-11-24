-- +goose Up
CREATE TABLE attempts (
    id              uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    kata_id         uuid        NOT NULL REFERENCES katas (id) ON DELETE RESTRICT,
    kata_version_id uuid        NOT NULL REFERENCES kata_versions (id) ON DELETE RESTRICT,
    status          text        NOT NULL CHECK (status IN ('in_progress', 'submitted', 'needs_corrections', 'passed')),
    objectives_met  integer     NOT NULL CHECK (objectives_met >= 0),
    passed_at       timestamptz,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    CONSTRAINT attempts_passed CHECK ((status = 'passed') = (passed_at IS NOT NULL))
);
CREATE INDEX attempts_kata_id_idx ON attempts (kata_id);

CREATE TABLE submissions (
    id         uuid        PRIMARY KEY,
    attempt_id uuid        NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
    number     integer     NOT NULL CHECK (number > 0),
    commit_sha text        NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT submissions_number_key UNIQUE (attempt_id, number),
    CONSTRAINT submissions_commit_key UNIQUE (attempt_id, commit_sha)
);

CREATE TABLE reviews (
    id             uuid        PRIMARY KEY,
    submission_id  uuid        NOT NULL REFERENCES submissions (id) ON DELETE CASCADE,
    reviewer_id    uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    reviewer_kind  text        NOT NULL CHECK (reviewer_kind IN ('ai', 'human')),
    verdict        text        NOT NULL CHECK (verdict IN ('passed', 'needs_work')),
    objectives     jsonb       NOT NULL,
    objectives_met integer     NOT NULL CHECK (objectives_met >= 0),
    summary        text        NOT NULL,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL
);
CREATE INDEX reviews_submission_id_idx ON reviews (submission_id);

-- +goose Down
DROP TABLE reviews;
DROP TABLE submissions;
DROP TABLE attempts;
