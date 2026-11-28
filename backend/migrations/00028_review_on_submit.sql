-- +goose Up
-- Platform reviews run on submission by default (review-on-submit design.md Decision 1). An instance
-- still on the old default is moved along: on_request that no admin ever chose, i.e. no settings
-- history entry for ai.reviewMode. A mode an admin set (or KATALOG_AI_REVIEW_MODE) stays.
ALTER TABLE instance_settings ALTER COLUMN ai_review_mode SET DEFAULT 'on_submit';

-- The settings version is left alone: migrations run before the api serves, so no process holds the
-- old settings, and a fresh instance keeps version 1.
UPDATE instance_settings SET ai_review_mode = 'on_submit'
WHERE ai_review_mode = 'on_request'
  AND NOT EXISTS (
    SELECT 1 FROM instance_settings_history h, jsonb_array_elements(h.changes) c
    WHERE c->>'field' = 'ai.reviewMode');

-- +goose Down
-- The default only; a mode moved by Up stays, as an admin may have kept it since.
ALTER TABLE instance_settings ALTER COLUMN ai_review_mode SET DEFAULT 'on_request';
