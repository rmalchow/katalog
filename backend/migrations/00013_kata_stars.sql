-- +goose Up
-- One star per user and kata; katas.star_count equals count(*) of a kata's rows, kept in the star
-- transaction (katas/stars.go) so browse order sort=stars and every kata view read it without a join.
CREATE TABLE kata_stars (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kata_id    uuid        NOT NULL REFERENCES katas (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, kata_id)
);
CREATE INDEX kata_stars_kata_id_idx ON kata_stars (kata_id);
ALTER TABLE katas ADD COLUMN star_count integer NOT NULL DEFAULT 0 CHECK (star_count >= 0);

-- +goose Down
ALTER TABLE katas DROP COLUMN star_count;
DROP TABLE kata_stars;
