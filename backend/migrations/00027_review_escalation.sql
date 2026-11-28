-- +goose Up
-- Escalation model per task for answers of low confidence (review-escalation design.md Decision 2).
ALTER TABLE instance_settings
  ADD COLUMN ai_escalate_review text NOT NULL DEFAULT '' CHECK (length(ai_escalate_review) <= 200),
  ADD COLUMN ai_escalate_check  text NOT NULL DEFAULT '' CHECK (length(ai_escalate_check) <= 200);

-- +goose Down
ALTER TABLE instance_settings DROP COLUMN ai_escalate_check, DROP COLUMN ai_escalate_review;
