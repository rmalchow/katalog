-- DEV ONLY (development/dev ai-openrouter): preset the local stack's AI settings for OpenRouter.
-- Applies only while AI is still unconfigured (provider off, no models), so settings made in
-- /admin/ai are never overwritten; every field stays editable there (no KATALOG_AI_* env locks).
-- No API key: paste your own OpenRouter key in /admin/ai, it is stored encrypted under the
-- dev-only KATALOG_SECRETS_KEY of docker-compose.yml. Model ids and prices (USD per million
-- tokens) were taken from https://openrouter.ai/api/v1/models on 2026-11-28; they are editable
-- defaults, check them there before relying on them.
UPDATE instance_settings SET
  ai_provider       = 'openai',
  ai_provider_name  = 'openrouter',
  ai_base_url       = 'https://openrouter.ai/api/v1',
  -- Review: Haiku, escalated once to Sonnet on low confidence (ai_escalate_review).
  -- Kata check (publish checks run synchronously): Haiku, fallback Sonnet; admin re-check
  -- batches use the first check model (Haiku).
  ai_models_review  = ARRAY['anthropic/claude-haiku-5.5'],
  ai_models_check   = ARRAY['anthropic/claude-haiku-5.5', 'anthropic/claude-sonnet-5.5'],
  ai_prices         = '{
    "anthropic/claude-sonnet-5.5": {"input": 2.0, "cachedInput": 0.1,  "output": 10.0, "batchInput": 1.0,  "batchOutput": 5.0},
    "anthropic/claude-haiku-5.5":  {"input": 0.1, "cachedInput": 0.01, "output": 0.5,  "batchInput": 0.05, "batchOutput": 0.25}
  }'::jsonb,
  ai_escalate_review = 'anthropic/claude-sonnet-5.5',
  ai_data_policy    = 'no_training',
  ai_review_mode    = 'on_request',
  ai_budget_usd     = 5.00,
  ai_settings_version = ai_settings_version + 1
WHERE ai_provider = 'off'
  AND cardinality(ai_models_review) = 0
  AND cardinality(ai_models_check) = 0;
