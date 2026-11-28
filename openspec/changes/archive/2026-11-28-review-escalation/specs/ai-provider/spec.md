## MODIFIED Requirements

### Requirement: AI settings
The api SHALL keep the AI settings in the instance settings: protocol (`off`, `openai` or `anthropic`), provider name, base URL, an ordered list of models per task (`review`, `kataCheck`), an escalation model per task for answers of low confidence (empty by default, meaning off), per-model prices with optional batch prices, a batch mode for the kata check task (`auto` or `off`, default `auto`), the unchecked-publish policy (`hold` or `allow`, default `hold`), data policy (`none`, `no_training` or `zdr`), timeout, maximum input tokens, review mode (`off`, `on_request` or `on_submit`), whether kata checks are on, the review and check quotas, an optional monthly and an optional daily budget cap with one warning threshold for both, the maximum number of model calls per minute for the instance (default 20) and the maximum number of model calls per job (default 12). The protocol SHALL default to `off` and the model lists to empty; the system SHALL ship no default provider or model. Admins SHALL read the effective settings with `GET /api/v1/admin/ai` and change any subset with `PATCH /api/v1/admin/ai`. A change SHALL increase a settings version and take effect for every job claimed afterwards in every api process, without restart; a job already running SHALL finish with the settings it started with.

#### Scenario: Unconfigured instance
- **WHEN** an admin requests `GET /api/v1/admin/ai` on a fresh instance
- **THEN** `settings.provider` is `off`, both model lists are empty, `settings.reviewMode` is `on_request`, `settings.uncheckedPublish` is `hold` and `status.state` is `off`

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

### Requirement: Environment overrides
Every AI setting SHALL have a `KATALOG_AI_*` environment variable. A set variable SHALL override the stored value, `GET /api/v1/admin/ai` SHALL list that field in `locked`, and a change naming it SHALL be rejected with status 409 and code `set_by_environment`. The api SHALL refuse to start when an AI variable cannot be parsed, when a model, escalation model, base URL, price or key variable is set without `KATALOG_AI_PROVIDER`, or when `KATALOG_AI_PROVIDER` is `openai` without `KATALOG_AI_BASE_URL`.

#### Scenario: Locked field
- **WHEN** the api runs with `KATALOG_AI_DATA_POLICY=zdr` and an admin patches `{"dataPolicy":"none"}`
- **THEN** the request is rejected with status 409 and code `set_by_environment`, and `GET /api/v1/admin/ai` has `settings.dataPolicy` `zdr` and `locked` containing `dataPolicy`

#### Scenario: Model without provider
- **WHEN** the api starts with `KATALOG_AI_MODEL_REVIEW=claude-sonnet-5-5` and without `KATALOG_AI_PROVIDER`
- **THEN** it refuses to start with an error naming `KATALOG_AI_MODEL_REVIEW`

#### Scenario: Escalation switched off by environment
- **WHEN** the api runs with `KATALOG_AI_ESCALATE_REVIEW=none` and an admin patches `{"escalation":{"review":"anthropic/claude-sonnet-5.5"}}`
- **THEN** the request is rejected with status 409 and code `set_by_environment`, `settings.escalation.review` is empty and `locked` contains `escalation.review`

## ADDED Requirements

### Requirement: Low-confidence escalation
A job kind MAY let its jobs escalate. When such a job receives a valid answer whose confidence is `low`, its task has an escalation model, that model is not the model that gave the answer, and the job has not escalated in any of its tries, the job SHALL send the same request once more to the escalation model alone, with the same validation and at most one repair call, and SHALL use that answer instead of the first. Requests of the escalation SHALL pass the model call gate without waiting for a free request and SHALL be recorded as calls of the job with task `escalation`, a repair call with task `repair`; the calls of the first answer SHALL stay recorded and counted in the job's usage and cost. When the gate refuses an escalation request because the budget is exhausted, the rate window is full or the job reached its call limit, when the circuit breaker is open, or when the escalation fails or its answer stays invalid, the job SHALL keep the first answer and SHALL NOT fail, wait or be queued again for that reason; a refusal with `job_lost` SHALL end the run as for any other call. The answer of an escalation SHALL NOT be escalated again. A job that used an escalated answer SHALL hand its kind the model the first answer came from, that answer's confidence and the escalation model.

#### Scenario: Escalated
- **WHEN** the review models are `anthropic/claude-haiku-5.5`, the review escalation model is `anthropic/claude-sonnet-5.5`, and the haiku answer is valid with confidence `low`
- **THEN** the job makes one more request to `anthropic/claude-sonnet-5.5`, uses its answer, and its calls are task `review` then task `escalation`, both counted in the job's cost

#### Scenario: Budget reached by the first answer
- **WHEN** the first answer has confidence `low` and its call brought the day's spend to the daily cap
- **THEN** no escalation request is sent and the job is done with the first answer

#### Scenario: Rate window full
- **WHEN** the first answer has confidence `low` and the instance has sent its limit of requests in the last 60 seconds
- **THEN** the job does not wait for a free request and is done with the first answer

#### Scenario: Escalation also unsure
- **WHEN** the escalated answer is valid with confidence `low`
- **THEN** the job uses it and sends no further request

#### Scenario: Escalation fails
- **WHEN** the escalation model answers with status 503 on every try
- **THEN** the job is done with the first answer and the failed calls stay recorded with task `escalation`

#### Scenario: Escalation off
- **WHEN** the review escalation model is empty and an answer has confidence `low`
- **THEN** no further request is sent

#### Scenario: Run again after a crash
- **WHEN** a job's process died after its escalation call and the job runs again and again gets a first answer of confidence `low`
- **THEN** it does not escalate and uses that answer
