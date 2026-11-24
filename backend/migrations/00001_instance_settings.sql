-- +goose Up
CREATE TABLE instance_settings (
    id            uuid        PRIMARY KEY,
    singleton     boolean     NOT NULL DEFAULT true UNIQUE CHECK (singleton),
    name          text        NOT NULL,
    password_auth boolean     NOT NULL,
    self_signup   boolean     NOT NULL,
    imprint_url   text        NOT NULL DEFAULT '',
    privacy_url   text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL,
    updated_at    timestamptz NOT NULL,
    CHECK (password_auth OR NOT self_signup)
);

-- +goose Down
DROP TABLE instance_settings;
