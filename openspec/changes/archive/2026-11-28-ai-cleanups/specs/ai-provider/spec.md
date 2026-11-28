## MODIFIED Requirements

### Requirement: AI settings
The api SHALL keep the AI settings in the instance settings: protocol (`off`, `openai` or `anthropic`), provider name, base URL, an ordered list of models per task (`review`, `kataCheck`), an escalation model per task for answers of low confidence (empty by default, meaning off), per-model prices for input, cached input and output tokens, the unchecked-publish policy (`hold` or `allow`, default `hold`), data policy (`none`, `no_training` or `zdr`), timeout, maximum input tokens, review mode (`off`, `on_request` or `on_submit`, default `on_submit`), whether kata checks are on, the review and check quotas, an optional monthly and an optional daily budget cap with one warning threshold for both, the maximum number of model calls per minute for the instance (default 20) and the maximum number of model calls per job (default 12). The protocol SHALL default to `off` and the model lists to empty; the system SHALL ship no default provider or model. A review mode that no admin and no environment variable set SHALL follow its default. Admins SHALL read the effective settings with `GET /api/v1/admin/ai` and change any subset with `PATCH /api/v1/admin/ai`. A change SHALL increase a settings version and take effect for every job claimed afterwards in every api process, without restart; a job already running SHALL finish with the settings it started with.

#### Scenario: Unconfigured instance
- **WHEN** an admin requests `GET /api/v1/admin/ai` on a fresh instance
- **THEN** `settings.provider` is `off`, both model lists are empty, `settings.reviewMode` is `on_submit`, `settings.uncheckedPublish` is `hold` and `status.state` is `off`

#### Scenario: No batch settings
- **WHEN** an admin patches `{"batch":{"kataCheck":"off"}}`
- **THEN** the request is rejected with status 400 and nothing is changed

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

### Requirement: Provider protocols
The api SHALL call models only through the `openai` protocol (an OpenAI-compatible chat completions endpoint) or the `anthropic` protocol (the Anthropic Messages API). A request SHALL carry a fixed system text, the material as user content and a JSON Schema for the answer, and SHALL NOT carry tools, function definitions or any other capability for the model to act. For OpenRouter the data policy `no_training` SHALL be sent as `"provider":{"data_collection":"deny"}` and `zdr` as `"provider":{"data_collection":"deny","zdr":true}`; for other providers the data policy SHALL be disclosed but not sent. Every request SHALL be sent as a single request; the api SHALL NOT use a provider's batch interface.

#### Scenario: No tools
- **WHEN** any job calls a model through either protocol
- **THEN** the request body contains no `tools`, `tool_choice` or `functions` field

#### Scenario: Zero data retention through OpenRouter
- **WHEN** the base URL is `https://openrouter.ai/api/v1` and the data policy is `zdr`
- **THEN** each request carries `"provider":{"data_collection":"deny","zdr":true}`

### Requirement: Provider resilience
Each call SHALL be bounded by the configured timeout. Timeouts, status 429 and server errors SHALL be retried up to three tries per model with exponential backoff and jitter, honouring `Retry-After`; after the tries of one model, or after another client error, the next model of the task's list SHALL be used. Authentication errors and refusals SHALL end the job without further models. A call cut off because its api process is stopping SHALL be recorded with code `interrupted`, SHALL NOT be retried or followed by another model, and SHALL NOT count towards the circuit breaker. After five consecutive failed calls the api SHALL stop calling the provider for 60 seconds, shared by all api processes, leaving jobs queued. Models SHALL be tried only at the one configured provider.

#### Scenario: Rate limited, then answered
- **WHEN** a model answers 429 with `Retry-After: 2` and then succeeds
- **THEN** the second call is made no earlier than 2 seconds later and the job succeeds with that model

#### Scenario: Fallback model
- **WHEN** the review list is `claude-sonnet-5-5,claude-opus-5-5` and `claude-sonnet-5-5` times out three times
- **THEN** the job is run with `claude-opus-5-5` at the same provider

#### Scenario: Breaker open
- **WHEN** five consecutive calls failed with server errors
- **THEN** no job is claimed for 60 seconds, queued jobs stay queued, and `status.breaker.state` is `open`

#### Scenario: Restart during a call
- **WHEN** the api process stops while a review call to `anthropic/claude-haiku-5.5` waits for its answer
- **THEN** the call is recorded with outcome `error` and code `interrupted`, not `provider_server`, and the breaker's count of failed calls is unchanged

### Requirement: AI job queue
Model work SHALL run only as jobs: a request SHALL queue a job and return, and a worker inside each api process SHALL claim queued jobs with row locks that skip rows locked by another process, holding a time-limited lease during the call rather than a transaction. A job whose run is cut off because its api process is stopping SHALL fail at once with code `interrupted` and a message saying it was interrupted and, where it applies, to request it again. A running job whose api process is gone SHALL fail the same way as soon as another api process, or the process started next, notices, without waiting for its lease to expire; a job whose lease expires while its process still runs SHALL be queued again, at most three tries in all, and then fail with code `worker_lost`. A job failed with `interrupted` SHALL NOT count against any quota. Every state change of a job SHALL publish `ai.job.updated`. Queuing SHALL be refused with `ai_off` while the protocol is `off`, and a job kind MAY deduplicate by an input digest, returning the existing job.

#### Scenario: Two api processes
- **WHEN** two api processes run while one job is queued
- **THEN** exactly one of them runs it

#### Scenario: Restart mid-call
- **WHEN** the api process running review job `01a2241b` is restarted while the job waits for a model's answer
- **THEN** the job is `failed` with code `interrupted` before the process exits, and the attempt page shows the review as failed and offers to request it again

#### Scenario: Process killed mid-call
- **WHEN** the api process running a job is killed and an api process starts again
- **THEN** the job is `failed` with code `interrupted` when that process starts, not after its lease expires

#### Scenario: Duplicate input
- **WHEN** a job of a kind is queued with the same input digest as an existing queued, running or done job of that kind
- **THEN** no new job is created and the existing job is returned

### Requirement: Usage and spend
Each model call SHALL record its cost in US dollars: the cost the provider reports when it reports one, else its tokens multiplied by the configured price of the requested model, else zero marked unknown. Reasoning tokens SHALL be priced as part of the output tokens, not a second time. Each job SHALL record the model the provider used for its answer and the sums of the tokens and costs of all its calls over all its tries. The spend of a period SHALL be the sum of the cost of the calls that ended in it, whether their job succeeded or not; periods SHALL be UTC calendar days and months.

#### Scenario: Cost from prices
- **WHEN** a job used `claude-sonnet-5-5` with 15 000 input and 3 000 output tokens, priced at 2 and 10 dollars per million, and the provider reported no cost
- **THEN** the job's cost is 0.06 dollars with source `prices`

#### Scenario: Unknown price
- **WHEN** the provider reports no cost and no price is configured for the model
- **THEN** the job's cost is 0 with source `unknown` and the admin job list shows it as such

#### Scenario: Spend of a failing job
- **WHEN** a review job makes three calls of 0.02 dollars each and then fails with `invalid_output`
- **THEN** the day's and the month's spend each grow by 0.06 dollars and the job records 0.06 dollars

#### Scenario: Spend while a job runs
- **WHEN** a job has made two calls that ended and is waiting for its third
- **THEN** the cost of the two ended calls is already part of the day's spend

#### Scenario: Reasoning tokens
- **WHEN** an answer reports 1 000 completion tokens of which 400 are reasoning tokens, no cost, and the model's output price is 10 dollars per million
- **THEN** the call records 1 000 output and 400 reasoning tokens and 0.01 dollars for its output

### Requirement: AI call ledger
Every request sent to a model SHALL be recorded as a call before it is sent and completed when it ends, linked to its job, with the times it started and ended, its task (`review`, `kata_check`, `dry_run`, `test`, `repair` or `escalation`), the job's kind, the protocol and provider name, the requested model and the model the provider reports, its input, cached input, output and reasoning tokens, its cost and cost source, its latency, its outcome (`ok`, `invalid`, `error` or `refused`) and its error code and redacted message. A call cut off by its stopping api process SHALL be ended with outcome `error` and code `interrupted`; a call of a job failed because its process is gone SHALL be ended the same way; any other call left without an end by a stopped api process SHALL be ended with outcome `error` and code `worker_lost`. A call SHALL hold no prompt and no answer text, and SHALL be kept when its job is deleted.

#### Scenario: Repaired review
- **WHEN** a review job's first answer misses a required field and its repair answer is valid
- **THEN** the job has two calls: task `review` with outcome `invalid`, then task `repair` with outcome `ok`, each with its own tokens, cost and latency

#### Scenario: Dry run
- **WHEN** `alice` runs a dry run of `alice/go-worker-pool`
- **THEN** its call has task `dry_run` and job kind `kata_check`

#### Scenario: Provider cost
- **WHEN** an OpenRouter answer carries `usage.cost` 0.00042
- **THEN** the call's cost is 0.00042 dollars with source `provider`

#### Scenario: Process killed mid-call
- **WHEN** the api process making a call is killed and another api process notices
- **THEN** the call is ended with outcome `error`, code `interrupted` and cost source `unknown`

### Requirement: Model call gate
Every request to a model, whether a call of a job, a repair call or a Test connection call, SHALL pass one gate before it is sent, deciding for all api processes together. The gate SHALL refuse the request with `job_lost` when its job is no longer running under the caller's lease, with `ai_call_limit` when the job has already made the configured maximum number of calls over all its tries, repairs and fallbacks, and with `ai_budget_exhausted` when the AI budget is exhausted, except for Test connection. It SHALL hold the request back while the instance has sent the configured number of requests within the last 60 seconds, and SHALL refuse it with `ai_rate_limited` after 120 seconds of waiting, 10 seconds for Test connection. A refused request SHALL make no call, SHALL NOT be retried and SHALL NOT count towards the circuit breaker. A job refused with `ai_call_limit` SHALL fail with that code whatever its budget policy; a job refused with `ai_rate_limited`, or with `ai_budget_exhausted` when its policy is wait, SHALL be queued again without using up one of its tries; a job refused with `job_lost` SHALL be left to the process that holds it. Passing the gate SHALL extend the job's lease to cover the call. The worker SHALL NOT claim a job while the instance has no free request in the current window.

#### Scenario: Runaway job
- **WHEN** the call limit is 12 and every answer of every review model is invalid
- **THEN** the job fails with code `ai_call_limit` after its twelfth call and has exactly 12 calls

#### Scenario: Limit across tries
- **WHEN** a job made 8 calls, its lease expired, and the job is claimed again with a call limit of 12
- **THEN** the job may make 4 more calls

#### Scenario: Rate shared by processes
- **WHEN** the limit is 2 calls per minute and two api processes each started a call at 12:00:00
- **THEN** a third call from either process is sent no earlier than 12:01:00

#### Scenario: Lost lease
- **WHEN** a job's lease expired, another process claimed it again, and the first process tries another call for it
- **THEN** the gate refuses with `job_lost`, no call is made and the job stays with the second process

## REMOVED Requirements

### Requirement: Batched jobs
**Reason**: AI batching is removed: every job runs as a single request (ai-cleanups design.md Decision 4).
**Migration**: The table `ai_batches`, the columns `ai_jobs.batch`, `ai_jobs.batch_id`, `ai_calls.batch`, `ai_calls.batch_id` and `instance_settings.ai_batch_check`, the setting `batch.kataCheck`, `KATALOG_AI_BATCH_CHECK` and the batch prices are dropped; jobs waiting in a submitted batch are queued again as single requests.
