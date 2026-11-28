-- +goose Up
-- Old names of renamed repositories. Keyed by owner id (NULL: platform), not handle, so a handle change
-- does not carry redirects over. No row shares (owner_id, name) with a repository: repos.Service
-- deletes the redirect when a repository takes that name.
CREATE TABLE repository_redirects (
    id            uuid        PRIMARY KEY,
    owner_id      uuid        REFERENCES users (id) ON DELETE CASCADE,
    name          text        NOT NULL CHECK (name ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(name) <= 100),
    repository_id uuid        NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL,
    updated_at    timestamptz NOT NULL,
    CONSTRAINT repository_redirects_owner_name_key UNIQUE NULLS NOT DISTINCT (owner_id, name)
);
CREATE INDEX repository_redirects_repository_id_idx ON repository_redirects (repository_id);

-- +goose Down
DROP TABLE repository_redirects;
