-- +goose Up
-- A learner's request for a human review of a submission (attempts/requests.go). kata_id and
-- attempt_id are copies of what the submission implies, so the kata queue and ?for=me are
-- single-table index scans.
CREATE TABLE review_requests (
    id               uuid        PRIMARY KEY,
    submission_id    uuid        NOT NULL REFERENCES submissions (id) ON DELETE CASCADE,
    attempt_id       uuid        NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
    kata_id          uuid        NOT NULL REFERENCES katas (id) ON DELETE CASCADE,
    requester_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    message          text        NOT NULL DEFAULT '' CHECK (char_length(message) <= 2000),
    state            text        NOT NULL CHECK (state IN ('open', 'answered', 'withdrawn')),
    answer_review_id uuid        REFERENCES reviews (id) ON DELETE SET NULL,
    created_at       timestamptz NOT NULL,
    closed_at        timestamptz
);
-- At most one open request per submission, even under concurrent requests.
CREATE UNIQUE INDEX review_requests_one_open ON review_requests (submission_id) WHERE state = 'open';
CREATE INDEX review_requests_kata ON review_requests (kata_id, state, id DESC);

-- +goose Down
DROP TABLE review_requests;
