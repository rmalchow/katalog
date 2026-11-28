-- +goose Up
-- The AI block of the instance settings (ai-provider design.md Decision 2). Provider off and empty
-- model lists: no product default. The key is AES-256-GCM ciphertext under KATALOG_SECRETS_KEY.
ALTER TABLE instance_settings
  ADD COLUMN ai_provider               text    NOT NULL DEFAULT 'off'
             CHECK (ai_provider IN ('off', 'openai', 'anthropic')),
  ADD COLUMN ai_provider_name          text    NOT NULL DEFAULT '',
  ADD COLUMN ai_base_url               text    NOT NULL DEFAULT '',
  ADD COLUMN ai_models_review          text[]  NOT NULL DEFAULT '{}',
  ADD COLUMN ai_models_check           text[]  NOT NULL DEFAULT '{}',
  ADD COLUMN ai_prices                 jsonb   NOT NULL DEFAULT '{}',
  ADD COLUMN ai_data_policy            text    NOT NULL DEFAULT 'none'
             CHECK (ai_data_policy IN ('none', 'no_training', 'zdr')),
  ADD COLUMN ai_timeout_seconds        integer NOT NULL DEFAULT 120
             CHECK (ai_timeout_seconds BETWEEN 5 AND 600),
  ADD COLUMN ai_max_input_tokens       integer NOT NULL DEFAULT 60000
             CHECK (ai_max_input_tokens BETWEEN 1000 AND 1000000),
  ADD COLUMN ai_review_mode            text    NOT NULL DEFAULT 'on_request'
             CHECK (ai_review_mode IN ('off', 'on_request', 'on_submit')),
  ADD COLUMN ai_kata_checks            boolean NOT NULL DEFAULT true,
  ADD COLUMN ai_reviews_per_user_day   integer NOT NULL DEFAULT 5 CHECK (ai_reviews_per_user_day BETWEEN 0 AND 1000),
  ADD COLUMN ai_reviews_per_submission integer NOT NULL DEFAULT 1 CHECK (ai_reviews_per_submission BETWEEN 1 AND 10),
  ADD COLUMN ai_checks_per_author_day  integer NOT NULL DEFAULT 10 CHECK (ai_checks_per_author_day BETWEEN 0 AND 1000),
  ADD COLUMN ai_budget_usd             numeric(12,2) CHECK (ai_budget_usd > 0),
  ADD COLUMN ai_budget_warn_percent    integer NOT NULL DEFAULT 80 CHECK (ai_budget_warn_percent BETWEEN 1 AND 99),
  ADD COLUMN ai_key_ciphertext         bytea,
  ADD COLUMN ai_key_last4              text    NOT NULL DEFAULT '',
  ADD COLUMN ai_key_updated_at         timestamptz,
  ADD COLUMN ai_key_updated_by         uuid REFERENCES users (id) ON DELETE SET NULL,
  ADD COLUMN ai_settings_version       bigint  NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE instance_settings
  DROP COLUMN ai_provider,
  DROP COLUMN ai_provider_name,
  DROP COLUMN ai_base_url,
  DROP COLUMN ai_models_review,
  DROP COLUMN ai_models_check,
  DROP COLUMN ai_prices,
  DROP COLUMN ai_data_policy,
  DROP COLUMN ai_timeout_seconds,
  DROP COLUMN ai_max_input_tokens,
  DROP COLUMN ai_review_mode,
  DROP COLUMN ai_kata_checks,
  DROP COLUMN ai_reviews_per_user_day,
  DROP COLUMN ai_reviews_per_submission,
  DROP COLUMN ai_checks_per_author_day,
  DROP COLUMN ai_budget_usd,
  DROP COLUMN ai_budget_warn_percent,
  DROP COLUMN ai_key_ciphertext,
  DROP COLUMN ai_key_last4,
  DROP COLUMN ai_key_updated_at,
  DROP COLUMN ai_key_updated_by,
  DROP COLUMN ai_settings_version;
