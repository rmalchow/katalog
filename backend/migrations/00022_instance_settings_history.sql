-- +goose Up
-- Every change of instance settings, existing and AI ones (ai-provider design.md Decision 8).
-- changes: [{"field":"ai.provider","old":"off","new":"openai"}, …]; the AI key only as "…last4".
CREATE TABLE instance_settings_history (
    id           uuid        PRIMARY KEY,
    changed_at   timestamptz NOT NULL,
    actor_id     uuid        REFERENCES users (id) ON DELETE SET NULL,
    actor_handle text        NOT NULL,
    changes      jsonb       NOT NULL
);
CREATE INDEX instance_settings_history_changed_at ON instance_settings_history (changed_at DESC);

-- +goose Down
DROP TABLE instance_settings_history;
