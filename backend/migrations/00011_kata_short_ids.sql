-- +goose Up
ALTER TABLE katas ADD COLUMN short_id text;

-- Back-fill: 8 characters of lowercase Crockford base32 from gen_random_uuid() bytes 0-5, 9, 10
-- (the version and variant bits sit in bytes 6 and 8; 256 = 8 × 32, so byte % 32 is uniform).
-- The subquery references katas.id so it is evaluated per row, not once for the whole UPDATE.
-- Duplicates (all but the first of each group) are redrawn until none is left.
-- +goose StatementBegin
DO $$
BEGIN
    LOOP
        UPDATE katas SET short_id = (
            SELECT string_agg(substr('0123456789abcdefghjkmnpqrstvwxyz', 1 + get_byte(r.b, i) % 32, 1), '' ORDER BY i)
            FROM (SELECT uuid_send(gen_random_uuid()) AS b, katas.id) r, unnest(ARRAY[0, 1, 2, 3, 4, 5, 9, 10]) AS i
        ) WHERE short_id IS NULL OR id IN (
            SELECT id FROM (SELECT id, row_number() OVER (PARTITION BY short_id ORDER BY id) AS n FROM katas) d WHERE n > 1
        );
        EXIT WHEN NOT EXISTS (SELECT 1 FROM katas GROUP BY short_id HAVING count(*) > 1);
    END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE katas ALTER COLUMN short_id SET NOT NULL;
ALTER TABLE katas ADD CONSTRAINT katas_short_id_key UNIQUE (short_id);
ALTER TABLE katas ADD CONSTRAINT katas_short_id_format CHECK (short_id ~ '^[0-9a-hjkmnp-tv-z]{8}$');

-- +goose Down
ALTER TABLE katas DROP COLUMN short_id;
