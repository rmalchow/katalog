## MODIFIED Requirements

### Requirement: AI settings
The api SHALL keep the AI settings in the instance settings: protocol (`off`, `openai` or `anthropic`), provider name, base URL, an ordered list of models per task (`review`, `kataCheck`), an escalation model per task for answers of low confidence (empty by default, meaning off), per-model prices with optional batch prices, a batch mode for the kata check task (`auto` or `off`, default `auto`), the unchecked-publish policy (`hold` or `allow`, default `hold`), data policy (`none`, `no_training` or `zdr`), timeout, maximum input tokens, review mode (`off`, `on_request` or `on_submit`, default `on_submit`), whether kata checks are on, the review and check quotas, an optional monthly and an optional daily budget cap with one warning threshold for both, the maximum number of model calls per minute for the instance (default 20) and the maximum number of model calls per job (default 12). The protocol SHALL default to `off` and the model lists to empty; the system SHALL ship no default provider or model. A review mode that no admin and no environment variable set SHALL follow its default. Admins SHALL read the effective settings with `GET /api/v1/admin/ai` and change any subset with `PATCH /api/v1/admin/ai`. A change SHALL increase a settings version and take effect for every job claimed afterwards in every api process, without restart; a job already running SHALL finish with the settings it started with.

#### Scenario: Unconfigured instance
- **WHEN** an admin requests `GET /api/v1/admin/ai` on a fresh instance
- **THEN** `settings.provider` is `off`, both model lists are empty, `settings.reviewMode` is `on_submit`, `settings.uncheckedPublish` is `hold` and `status.state` is `off`

#### Scenario: Batch mode
- **WHEN** an admin patches `{"batch":{"kataCheck":"off"}}`
- **THEN** `GET /api/v1/admin/ai` has `settings.batch.kataCheck` `off`, the change is recorded in the settings history, and batched jobs queued afterwards are sent as single requests

#### Scenario: Model switch without restart
- **WHEN** an admin patches `{"models":{"review":["claude-opus-5-5"]}}` while a review job runs with `claude-sonnet-5-5`
- **THEN** the running job finishes with `claude-sonnet-5-5` and the next job claimed by any api process uses `claude-opus-5-5`

#### Scenario: Safety limits by default
- **WHEN** an admin requests `GET /api/v1/admin/ai` on a fresh instance
- **THEN** `settings.budget.dailyUsd` is null, `settings.limits.callsPerMinute` is 20 and `settings.limits.callsPerJob` is 12

#### Scenario: Daily cap set by environment
- **WHEN** the api runs with `KATALOG_AI_BUDGET_DAILY_USD=9` and an admin patches `{"budget":{"dailyUsd":20}}`
- **THEN** the request is rejected with status 409 and code `set_by_environment`, and `locked` contains `budget.dailyUsd`

#### Scenario: Escalation model
- **WHEN** an admin patches `{"escalation":{"review":"anthropic/claude-sonnet-5.5"}}` on a fresh instance
- **THEN** `GET /api/v1/admin/ai` has `settings.escalation.review` `anthropic/claude-sonnet-5.5` and `settings.escalation.kataCheck` empty, and the settings history records the field `ai.escalation.review`

#### Scenario: Old default review mode
- **WHEN** an instance whose review mode is `on_request` and whose settings history has no change of `ai.reviewMode` is upgraded
- **THEN** `GET /api/v1/admin/ai` has `settings.reviewMode` `on_submit`

#### Scenario: Chosen review mode kept
- **WHEN** an admin patched `{"reviewMode":"on_request"}` before the upgrade
- **THEN** `settings.reviewMode` stays `on_request`
