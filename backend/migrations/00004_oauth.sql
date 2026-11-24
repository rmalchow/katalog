-- +goose Up
CREATE TABLE oauth_clients (
    id                  uuid        PRIMARY KEY,
    client_id           text        NOT NULL UNIQUE,
    kind                text        NOT NULL CHECK (kind IN ('builtin', 'dynamic', 'metadata_document')),
    name                text        NOT NULL,
    redirect_uris       text[]      NOT NULL CHECK (cardinality(redirect_uris) BETWEEN 1 AND 10),
    metadata_fetched_at timestamptz,
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL
);

CREATE TABLE oauth_grants (
    id           uuid        PRIMARY KEY,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client_id    uuid        NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    scopes       text[]      NOT NULL,
    resource     text,
    last_used_at timestamptz NOT NULL,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);
CREATE INDEX oauth_grants_user_id_idx ON oauth_grants (user_id);

CREATE TABLE oauth_authorization_codes (
    id             uuid        PRIMARY KEY,
    code_hash      bytea       NOT NULL UNIQUE,
    client_id      uuid        NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    user_id        uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    redirect_uri   text        NOT NULL,
    code_challenge text        NOT NULL,
    scopes         text[]      NOT NULL,
    resource       text,
    expires_at     timestamptz NOT NULL,
    used_at        timestamptz,
    grant_id       uuid        REFERENCES oauth_grants (id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL
);

CREATE TABLE oauth_tokens (
    id         uuid        PRIMARY KEY,
    grant_id   uuid        NOT NULL REFERENCES oauth_grants (id) ON DELETE CASCADE,
    kind       text        NOT NULL CHECK (kind IN ('access', 'refresh')),
    token_hash bytea       NOT NULL UNIQUE,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL
);
CREATE INDEX oauth_tokens_grant_id_idx ON oauth_tokens (grant_id);

CREATE TABLE personal_access_tokens (
    id           uuid        PRIMARY KEY,
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name         text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    token_hash   bytea       NOT NULL UNIQUE,
    scopes       text[]      NOT NULL CHECK (cardinality(scopes) >= 1),
    expires_at   timestamptz NOT NULL,
    last_used_at timestamptz,
    created_at   timestamptz NOT NULL,
    updated_at   timestamptz NOT NULL
);
CREATE INDEX personal_access_tokens_user_id_idx ON personal_access_tokens (user_id);

INSERT INTO oauth_clients (id, client_id, kind, name, redirect_uris, created_at, updated_at)
VALUES ('0193b000-0000-7000-8000-000000000001', 'katalog-cli', 'builtin', 'Katalog CLI',
        ARRAY['http://127.0.0.1/callback'], now(), now());

-- +goose Down
DROP TABLE personal_access_tokens;
DROP TABLE oauth_tokens;
DROP TABLE oauth_authorization_codes;
DROP TABLE oauth_grants;
DROP TABLE oauth_clients;
