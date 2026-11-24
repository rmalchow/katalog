-- +goose Up
CREATE TABLE katas (
    id                uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    latest_version_id uuid,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL
);

CREATE TABLE kata_versions (
    id                   uuid        PRIMARY KEY,
    kata_id              uuid        NOT NULL REFERENCES katas (id) ON DELETE CASCADE,
    major                integer     NOT NULL CHECK (major >= 0),
    minor                integer     NOT NULL CHECK (minor >= 0),
    patch                integer     NOT NULL CHECK (patch >= 0),
    commit_sha           text        NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
    manifest             jsonb       NOT NULL,
    learner_instructions text        NOT NULL,
    teacher_instructions text,
    search_text          text        NOT NULL,
    created_at           timestamptz NOT NULL,
    updated_at           timestamptz NOT NULL,
    CONSTRAINT kata_versions_number_key UNIQUE (kata_id, major, minor, patch)
);

ALTER TABLE katas ADD CONSTRAINT katas_latest_version_fkey
    FOREIGN KEY (latest_version_id) REFERENCES kata_versions (id);

-- +goose Down
ALTER TABLE katas DROP CONSTRAINT katas_latest_version_fkey;
DROP TABLE kata_versions;
DROP TABLE katas;
