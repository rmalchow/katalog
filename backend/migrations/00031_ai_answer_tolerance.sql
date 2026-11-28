-- +goose Up
-- Why a model's answer ended, in the provider's own words (ai-answer-tolerance design.md Decision 5):
-- "stop" or "end_turn" for a finished answer, "length" or "max_tokens" for one cut off at the output
-- limit. NULL for calls without an answer and for calls recorded before this column existed.
ALTER TABLE ai_calls ADD COLUMN finish_reason text;

-- +goose Down
ALTER TABLE ai_calls DROP COLUMN finish_reason;
