-- +goose Up
-- Stored notifications per user (notifications/notify.go); email_state is the outbox the sender loop
-- (notifications/sender.go) works off. Subject references are typed columns, not a polymorphic pair.
CREATE TABLE notifications (
    id              uuid        PRIMARY KEY,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type            text        NOT NULL,
    actor_id        uuid        REFERENCES users (id) ON DELETE SET NULL,
    kata_id         uuid        REFERENCES katas (id) ON DELETE CASCADE,
    attempt_id      uuid,
    data            jsonb       NOT NULL DEFAULT '{}',
    idempotency_key text,
    inbox           boolean     NOT NULL,
    read_at         timestamptz,
    email_state     text        NOT NULL CHECK (email_state IN ('none', 'pending', 'sent', 'failed')),
    email_attempts  integer     NOT NULL DEFAULT 0,
    email_after     timestamptz,
    created_at      timestamptz NOT NULL
);
CREATE UNIQUE INDEX notifications_user_key ON notifications (user_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
CREATE INDEX notifications_inbox ON notifications (user_id, id DESC) WHERE inbox;
CREATE INDEX notifications_email_pending ON notifications (email_after) WHERE email_state = 'pending';

-- Only deviations from a type's defaults are stored.
CREATE TABLE notification_preferences (
    user_id uuid    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type    text    NOT NULL,
    inbox   boolean NOT NULL,
    email   boolean NOT NULL,
    PRIMARY KEY (user_id, type)
);

-- +goose Down
DROP TABLE notification_preferences;
DROP TABLE notifications;
