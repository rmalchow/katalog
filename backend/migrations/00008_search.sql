-- +goose Up
ALTER TABLE kata_versions ADD COLUMN search_tsv tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english'::regconfig, coalesce(manifest->>'title', '')), 'A') ||
    setweight(to_tsvector('english'::regconfig, coalesce(manifest->>'summary', '')), 'B') ||
    setweight(jsonb_to_tsvector('english'::regconfig,
        coalesce(manifest->'languages', '[]') || coalesce(manifest->'tools', '[]') || coalesce(manifest->'topics', '[]'),
        '["string"]'), 'B') ||
    setweight(to_tsvector('english'::regconfig, search_text), 'D')
) STORED;
CREATE INDEX kata_versions_search_tsv_idx ON kata_versions USING gin (search_tsv);

CREATE TABLE kata_embeddings (
    kata_id             uuid        PRIMARY KEY REFERENCES katas (id) ON DELETE CASCADE,
    embedded_version_id uuid        REFERENCES kata_versions (id) ON DELETE SET NULL,
    collection          text,
    failures            integer     NOT NULL DEFAULT 0,
    retry_after         timestamptz,
    last_error          text,
    created_at          timestamptz NOT NULL,
    updated_at          timestamptz NOT NULL
);

-- +goose Down
DROP TABLE kata_embeddings;
ALTER TABLE kata_versions DROP COLUMN search_tsv;
