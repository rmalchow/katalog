-- +goose Up
CREATE TABLE personas (
    id           uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    title        text        NOT NULL,
    summary      text        NOT NULL,
    instructions text        NOT NULL,
    commit_sha   text        NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);

CREATE TABLE agents (
    id         uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    title      text        NOT NULL,
    summary    text        NOT NULL,
    skills_dir text        NOT NULL,
    files      jsonb       NOT NULL,   -- [{"path": ".mcp.json", "template": "templates/mcp.json.tmpl", "content": "…"}]
    commit_sha text        NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE workspaces (
    id               uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    owner_id         uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    persona_id       uuid        NOT NULL REFERENCES personas (id) ON DELETE RESTRICT,
    agent_id         uuid        NOT NULL REFERENCES agents (id) ON DELETE RESTRICT,
    generated_commit text        CHECK (generated_commit ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
    generated_paths  jsonb       NOT NULL DEFAULT '[]',
    inputs_digest    text,
    generated_at     timestamptz,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL
);
CREATE INDEX workspaces_owner_idx ON workspaces (owner_id, id DESC);

CREATE TABLE platform_seeds (
    repository_id uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    digest        text        NOT NULL,
    commit_sha    text        NOT NULL,
    paths         jsonb       NOT NULL,
    seeded_at     timestamptz NOT NULL
);

-- +goose Down
DROP TABLE platform_seeds;
DROP TABLE workspaces;
DROP TABLE agents;
DROP TABLE personas;
