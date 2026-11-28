-- +goose Up
-- Presence of following event streams (follow-agent design.md Decision 2): one row per stream opened
-- with ?follow=1, refreshed at every heartbeat, deleted when the stream ends. A row counts while
-- seen_at is younger than two heartbeats, so rows left behind by a crashed process stop counting.
CREATE TABLE follow_streams (
    id        uuid        PRIMARY KEY, -- the stream id announced in hello
    user_id   uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    opened_at timestamptz NOT NULL,
    seen_at   timestamptz NOT NULL
);
CREATE INDEX follow_streams_user_idx ON follow_streams (user_id, seen_at);

-- +goose Down
DROP TABLE follow_streams;
