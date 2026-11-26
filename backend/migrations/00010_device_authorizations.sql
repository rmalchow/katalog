-- +goose Up
CREATE TABLE oauth_device_authorizations (
    id               uuid        PRIMARY KEY,
    device_code_hash bytea       NOT NULL UNIQUE,
    user_code        text        NOT NULL UNIQUE CHECK (user_code ~ '^[BCDFGHJKLMNPQRSTVWXZ]{8}$'),
    client_id        uuid        NOT NULL REFERENCES oauth_clients (id) ON DELETE CASCADE,
    scopes           text[]      NOT NULL,
    resource         text,
    status           text        NOT NULL CHECK (status IN ('pending', 'approved', 'denied', 'redeemed')),
    user_id          uuid        REFERENCES users (id) ON DELETE CASCADE,
    decided_at       timestamptz,
    interval_seconds integer     NOT NULL,
    last_polled_at   timestamptz,
    expires_at       timestamptz NOT NULL,
    grant_id         uuid        REFERENCES oauth_grants (id) ON DELETE SET NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL
);
CREATE INDEX oauth_device_authorizations_expires_at_idx ON oauth_device_authorizations (expires_at);

-- +goose Down
DROP TABLE oauth_device_authorizations;
