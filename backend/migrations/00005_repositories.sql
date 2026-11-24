-- +goose Up
CREATE TABLE repositories (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        REFERENCES users (id) ON DELETE RESTRICT,
    name       text        NOT NULL CHECK (name ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(name) <= 100),
    kind       text        NOT NULL CHECK (kind IN ('kata', 'attempt', 'workspace', 'persona', 'agent')),
    visibility text        NOT NULL CHECK (visibility IN ('signed_in', 'private')),
    pushed_at  timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT repositories_owner_name_key UNIQUE NULLS NOT DISTINCT (owner_id, name),
    CONSTRAINT repositories_agent_platform CHECK (kind <> 'agent' OR owner_id IS NULL),
    CONSTRAINT repositories_workspace_private CHECK (kind <> 'workspace' OR visibility = 'private')
);

-- +goose Down
DROP TABLE repositories;
