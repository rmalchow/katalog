-- +goose Up
-- Questionnaires (internal/questionnaires): short forms an agent writes for its own user, answered
-- in the browser at /q/<id>. questions is the normalised JSON (every default filled in); answers are
-- one row per question so drafts from two tabs never overwrite each other. ended_at is set exactly
-- when the status is final; a questionnaire links to at most one attempt or kata.
CREATE TABLE questionnaires (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client     text,                  -- "Claude Code"; NULL when created with a session
    title      text        NOT NULL,
    intro      text        NOT NULL DEFAULT '',
    questions  jsonb       NOT NULL,  -- normalised: every default filled in
    attempt_id uuid        REFERENCES attempts (id) ON DELETE SET NULL,
    kata_id    uuid        REFERENCES katas (id) ON DELETE SET NULL,
    status     text        NOT NULL CHECK (status IN ('open', 'submitted', 'declined', 'cancelled', 'expired')),
    expires_at timestamptz NOT NULL,
    ended_at   timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT questionnaires_ended CHECK ((status = 'open') = (ended_at IS NULL)),
    CONSTRAINT questionnaires_one_link CHECK (attempt_id IS NULL OR kata_id IS NULL)
);
CREATE INDEX questionnaires_user_idx ON questionnaires (user_id, created_at DESC);
CREATE INDEX questionnaires_attempt_idx ON questionnaires (attempt_id) WHERE attempt_id IS NOT NULL;
CREATE INDEX questionnaires_open_expiry_idx ON questionnaires (expires_at) WHERE status = 'open';
CREATE INDEX questionnaires_ended_idx ON questionnaires (ended_at) WHERE status IN ('declined', 'cancelled', 'expired');

CREATE TABLE questionnaire_answers (
    questionnaire_id uuid        NOT NULL REFERENCES questionnaires (id) ON DELETE CASCADE,
    question_id      text        NOT NULL,
    value            jsonb       NOT NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,
    PRIMARY KEY (questionnaire_id, question_id)
);

-- +goose Down
DROP TABLE questionnaire_answers;
DROP TABLE questionnaires;
