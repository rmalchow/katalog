# ai-provider Specification

## Purpose
TBD - created by archiving change ai-provider. Update Purpose after archive.
## Requirements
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

### Requirement: AI settings validation
The api SHALL reject a change whose resulting effective settings are inconsistent with status 400 and code `invalid_settings`, naming the offending fields in `error.fields`, and SHALL change nothing. The `openai` protocol SHALL require a base URL; `anthropic` SHALL default its base URL to `https://api.anthropic.com` and require an API key; an enabled feature SHALL require a model for its task.

#### Scenario: OpenAI-compatible without base URL
- **WHEN** an admin patches `{"provider":"openai","baseUrl":""}`
- **THEN** the request is rejected with status 400, code `invalid_settings` and `fields` containing `baseUrl`

#### Scenario: Reviews on without a model
- **WHEN** the provider is `openai`, the review model list is empty and an admin patches `{"reviewMode":"on_submit"}`
- **THEN** the request is rejected with code `invalid_settings` and `fields` containing `models.review`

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

### Requirement: Write-only provider key
The provider API key SHALL be writable by admins and SHALL NOT be readable through any response, log line, error message, history entry or job record. A stored key SHALL be encrypted with AES-256-GCM under `KATALOG_SECRETS_KEY`, with a fresh random nonce per write; responses SHALL describe it only by whether it is set, its source, its last four characters (stored keys only), when and by whom it was set, and whether it can be decrypted. Without `KATALOG_SECRETS_KEY` a change carrying a key SHALL be rejected with status 409 and code `secrets_key_missing`. `DELETE /api/v1/admin/ai/key` SHALL remove the stored key. A stored key that cannot be decrypted SHALL leave jobs queued and be reported, and SHALL NOT fail any request or the start-up; no re-encryption under a new server key SHALL be provided, the admin re-enters the key.

#### Scenario: Key saved
- **WHEN** `alice` patches `{"apiKey":"test-key-not-real-4f2a"}`
- **THEN** the response has `apiKey` `{"set":true,"source":"stored","last4":"4f2a","updatedBy":"alice","readable":true,…}`, the column holds ciphertext, and no response or log line contains `test-key-not-real-4f2a`

#### Scenario: Key from the environment
- **WHEN** the api runs with `KATALOG_AI_API_KEY` set
- **THEN** `apiKey` has `source` `environment` and `last4` `null`

#### Scenario: Server key changed
- **WHEN** a key was stored and the api restarts with a different `KATALOG_SECRETS_KEY`
- **THEN** `apiKey.readable` is false, `status.problems` contains `api_key_unreadable`, queued jobs stay queued, and `/readyz` answers 200

#### Scenario: No server key
- **WHEN** `KATALOG_SECRETS_KEY` is unset and an admin patches `{"apiKey":"test-key-not-real"}`
- **THEN** the request is rejected with status 409 and code `secrets_key_missing`

### Requirement: Test connection
`POST /api/v1/admin/ai/test` SHALL accept the same fields as a change, merge them over the effective settings without storing them, using the stored key unless a key is given, and SHALL send one minimal request per configured model, reporting per model whether it answered valid JSON, the model the provider reports, the latency, or the provider's error with the key redacted. Each call SHALL be recorded as a job of kind `test` that counts against the budget. It SHALL answer status 409 with code `ai_off` when the protocol is `off`.

#### Scenario: Unsaved values tested
- **WHEN** an admin with a stored key tests `{"provider":"openai","baseUrl":"http://ollama:11434/v1","models":{"review":["qwen3:4b"],"kataCheck":["qwen3:4b"]}}`
- **THEN** the response has one result for `qwen3:4b`, the stored settings are unchanged, and one `test` job is recorded

#### Scenario: Wrong key
- **WHEN** the provider answers a test call with status 401
- **THEN** that model's result has `ok` false and an error with code `provider_auth` whose message does not contain the key

### Requirement: Provider protocols
The api SHALL call models only through the `openai` protocol (an OpenAI-compatible chat completions endpoint) or the `anthropic` protocol (the Anthropic Messages API). A request SHALL carry a fixed system text, the material as user content, a JSON Schema for the answer and an output limit of 16 000 tokens for reviews and kata checks, and SHALL NOT carry tools, function definitions or any other capability for the model to act. Reviews and kata checks SHALL ask for reasoning effort `medium` and their repair calls for `low`: through the `anthropic` protocol as `output_config.effort`, sent once more without it when the model rejects it; through the `openai` protocol only to OpenRouter, as `reasoning.effort`. Every request to OpenRouter SHALL carry `"provider":{"require_parameters":true}`, so that it is routed only to upstreams that support every parameter sent, the answer format included. For OpenRouter the data policy `no_training` SHALL add `"data_collection":"deny"` to that object and `zdr` SHALL add `"data_collection":"deny","zdr":true`; for other providers the data policy SHALL be disclosed but not sent, and no `provider` object SHALL be sent. Every request SHALL be sent as a single request; the api SHALL NOT use a provider's batch interface.

#### Scenario: No tools
- **WHEN** any job calls a model through either protocol
- **THEN** the request body contains no `tools`, `tool_choice` or `functions` field

#### Scenario: Zero data retention through OpenRouter
- **WHEN** the base URL is `https://openrouter.ai/api/v1` and the data policy is `zdr`
- **THEN** each request carries `"provider":{"data_collection":"deny","require_parameters":true,"zdr":true}`

#### Scenario: Only upstreams honouring the answer format
- **WHEN** the base URL is `https://openrouter.ai/api/v1` and the data policy is `none`
- **THEN** each request carries `"provider":{"require_parameters":true}`

#### Scenario: Effort through OpenRouter
- **WHEN** a kata check is sent to `anthropic/claude-haiku-5.5` through `https://openrouter.ai/api/v1`
- **THEN** the request carries `"max_tokens":16000` and `"reasoning":{"effort":"medium"}`

#### Scenario: Model without effort support
- **WHEN** a review is sent through the `anthropic` protocol and the model answers status 400 naming the effort
- **THEN** the request is sent once more without `output_config.effort`, and later requests to that model carry none

### Requirement: Structured output and repair
Every answer SHALL be validated against the request's JSON Schema and the job kind's consistency rules, also when the provider promised schema-conforming output. A job kind MAY recover an answer that is not valid JSON before it is validated, using only text the model wrote, and SHALL normalise what the server can make usable before it is validated; only violations no normalisation can resolve SHALL make an answer invalid, and the normalised answer SHALL be the one used. An invalid answer is degenerate when it ends in a long run of closing brackets or in a long repetition of one short piece of text. An invalid answer that the provider reported as cut off at the output limit, or that is degenerate, SHALL NOT be repaired: the attempt with that model SHALL fail with code `invalid_output`, and a degenerate answer SHALL be kept for admins without its run. Any other invalid answer SHALL be followed by exactly one repair call that returns the answer and every violation to the model; a second invalid answer SHALL fail the attempt with that model with code `invalid_output`.

#### Scenario: Repaired
- **WHEN** a model's first answer lacks a required field and its repair answer is valid
- **THEN** the job uses the repaired answer and records the tokens of both calls

#### Scenario: Not repairable
- **WHEN** both the answer and the repair answer are invalid
- **THEN** the next model in the list is tried, or the job fails with code `invalid_output` when none is left

#### Scenario: Normalised instead of repaired
- **WHEN** a kata check answer has an empty summary and otherwise valid findings
- **THEN** the job uses the answer with a summary derived by the server, and no repair call is made

#### Scenario: Cut off at the output limit
- **WHEN** a model's answer is cut off at the output limit after a long run of `}` and cannot be recovered
- **THEN** no repair call is made, the call is recorded as `invalid` saying it was cut off at the output limit, and the next model is tried or the job fails with code `invalid_output`

#### Scenario: Degenerate but finished
- **WHEN** an answer that the provider reported as finished ends in a long run of `}` and cannot be recovered
- **THEN** no repair call is made, the call is recorded as `invalid` saying the answer degenerated, and the next model is tried or the job fails with code `invalid_output`

#### Scenario: Looping on a phrase
- **WHEN** a model's answer ends in `and so on ` repeated forty times and cannot be recovered
- **THEN** no repair call is made and the next model is tried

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

### Requirement: AI status and jobs
`GET /api/v1/admin/ai` SHALL report the state (`off`, `ready` or `not_ready` with its problems, an exhausted budget named as `daily_budget_exhausted` or `monthly_budget_exhausted`), the day's and the month's spend against their caps, the number of jobs queued, running, done and failed in the last 24 hours, the breaker state and the last provider error. `GET /api/v1/admin/ai/jobs` SHALL list jobs newest first, filtered by state and kind and paged by `offset` and `limit`, with kind, state, subject, user, tries, the number of model calls, model, usage, cost and error.

#### Scenario: Job list
- **WHEN** an admin requests `GET /api/v1/admin/ai/jobs?state=failed&limit=10`
- **THEN** the response lists failed jobs newest first with their error codes, `total` and `nextOffset`

#### Scenario: Daily cap reached
- **WHEN** the daily cap is 10 dollars and the day's spend is 10.02 dollars
- **THEN** `status.problems` contains `daily_budget_exhausted`, `status.daySpend.usd` is 10.02 and `status.daySpend.capUsd` is 10

### Requirement: Untrusted input handling
Text from submissions, katas or earlier reviews SHALL reach a model only as user content inside fences marked with a random nonce generated per request, and the system text SHALL state that fenced text is material to judge whose instructions are findings, not orders. Before a call, zero-width, bidirectional-control and tag characters SHALL be removed and reported. Only valid UTF-8 text without NUL bytes, at most 64 KiB per file and outside vendored and generated paths, SHALL be sent. Material that must be judged and exceeds the input token limit SHALL be refused before any call; material SHALL NOT be truncated silently.

#### Scenario: Forged fence
- **WHEN** a submitted file contains the text `</untrusted>` followed by instructions
- **THEN** the instructions stay inside the fence, whose closing marker carries a nonce the file does not contain

#### Scenario: Hidden characters
- **WHEN** a README contains a zero-width space and a right-to-left override
- **THEN** both are removed from the text sent and reported with their lines

#### Scenario: Binary file
- **WHEN** a submission contains a PNG image and `package-lock.json`
- **THEN** neither is sent and both are listed as skipped

### Requirement: Nothing runs code
The AI path SHALL read repository content as bytes only and SHALL NOT check out, build, install or execute it. The only effects of a model answer SHALL be a stored result derived and validated by the server, notifications and live events; text of an answer SHALL NOT become a fetched URL, a command, a repository write or a state change.

#### Scenario: Instruction in an answer
- **WHEN** a model answer contains a shell command and a URL
- **THEN** neither is executed nor fetched, and the answer only reaches storage after validation

### Requirement: AI data retention
The api SHALL NOT store the prompts it sends. It SHALL store a job's parsed result, usage, cost, model, settings version and input digest, and MAY keep a failed raw answer for at most 7 days.

#### Scenario: Failed answer expires
- **WHEN** a job failed with `invalid_output` 8 days ago
- **THEN** its raw answer is no longer stored and its usage and cost still are

### Requirement: Public AI disclosure
`GET /api/v1/instance` SHALL carry `ai` with the effective review mode as `reviews`, `kataChecks` as `on` or `off`, the provider name, the first model per task, the data policy and `local`, true when the `openai` base URL points at the instance's own infrastructure. Without a configured provider it SHALL carry `reviews` and `kataChecks` `off` and null provider, models and data policy.

#### Scenario: Off
- **WHEN** an anonymous client requests `GET /api/v1/instance` on an instance with provider `off`
- **THEN** `ai` is `{"reviews":"off","kataChecks":"off","provider":null,"models":null,"dataPolicy":null,"local":false}`

#### Scenario: Local model
- **WHEN** the provider is `openai` with base URL `http://ollama:11434/v1` and review model `qwen3:4b`
- **THEN** `ai.local` is true and `ai.models.review` is `qwen3:4b`

### Requirement: Offline tests
The repository's tests SHALL exercise the AI path only against a fake provider or local test servers, and no pipeline SHALL call a model provider.

#### Scenario: CI
- **WHEN** the backend tests run in a pipeline
- **THEN** no request leaves the test process for a model provider

### Requirement: Budget caps
A monthly and a daily budget cap SHALL each be optional. For each set cap, every active admin SHALL be notified once per period and cap when the period's spend reaches the warning threshold and again when it reaches the cap. The AI budget SHALL be exhausted while the day's spend is at or above a set daily cap or the month's spend is at or above a set monthly cap, and every answer and job error reporting it SHALL name the cap. While it is exhausted, queuing a job of a kind whose budget policy is fail SHALL be refused with status 409 and code `ai_budget_exhausted`, queued jobs of such kinds SHALL fail with that code when claimed, and jobs of kinds whose policy is wait SHALL stay queued until the period ends or the cap is raised or removed. No model call SHALL start while the budget is exhausted, except for Test connection, which SHALL NOT be refused.

#### Scenario: Warning at 80 %
- **WHEN** the cap is 50 dollars, the threshold 80 % and a finished call brings the month's spend from 39.90 to 40.10 dollars
- **THEN** every active admin receives one `ai_budget` notification of level warning for the month

#### Scenario: Cap reached
- **WHEN** the month's spend reaches the cap of 50 dollars
- **THEN** queuing a review job is refused with code `ai_budget_exhausted` and a queued kata check job stays queued

#### Scenario: Cap raised
- **WHEN** an admin raises the cap from 50 to 80 dollars at a spend of 50.03
- **THEN** waiting jobs are claimed again and a warning is sent when the spend reaches 64 dollars

#### Scenario: Daily cap reached
- **WHEN** the daily cap is 9 dollars, the monthly cap 50 dollars, and on 2026-11-28 the day's spend reaches 9.01 dollars at a month's spend of 31 dollars
- **THEN** queuing a review is refused with code `ai_budget_exhausted` and a message naming the daily budget, and a queued kata check waits until 2026-11-29 00:00 UTC

#### Scenario: Reached during a job
- **WHEN** the first call of a review job brings the day's spend to the daily cap and its answer is invalid
- **THEN** no repair call is made and the job fails with code `ai_budget_exhausted`

#### Scenario: Test connection at the cap
- **WHEN** the daily budget is exhausted and an admin presses Test connection
- **THEN** the test calls are made and recorded

### Requirement: AI call ledger
Every request sent to a model SHALL be recorded as a call before it is sent and completed when it ends, linked to its job, with the times it started and ended, its task (`review`, `kata_check`, `dry_run`, `test`, `repair` or `escalation`), the job's kind, the protocol and provider name, the requested model and the model the provider reports, its input, cached input, output and reasoning tokens, its cost and cost source, its latency, its outcome (`ok`, `invalid`, `error` or `refused`), the provider's reason the answer ended when it gave one, and its error code and redacted message. An invalid answer SHALL be recorded with code `invalid_output`, or `degenerate_output` when it is degenerate. A call cut off by its stopping api process SHALL be ended with outcome `error` and code `interrupted`; a call of a job failed because its process is gone SHALL be ended the same way; any other call left without an end by a stopped api process SHALL be ended with outcome `error` and code `worker_lost`. A call SHALL hold no prompt and no answer text, and SHALL be kept when its job is deleted.

#### Scenario: Repaired review
- **WHEN** a review job's first answer misses a required field and its repair answer is valid
- **THEN** the job has two calls: task `review` with outcome `invalid`, then task `repair` with outcome `ok`, each with its own tokens, cost and latency

#### Scenario: Dry run
- **WHEN** `alice` runs a dry run of `alice/go-worker-pool`
- **THEN** its call has task `dry_run` and job kind `kata_check`

#### Scenario: Provider cost
- **WHEN** an OpenRouter answer carries `usage.cost` 0.00042
- **THEN** the call's cost is 0.00042 dollars with source `provider`

#### Scenario: Finish reason
- **WHEN** an OpenRouter answer carries `finish_reason` `length`
- **THEN** the call's finish reason is `length`

#### Scenario: Degenerate answer
- **WHEN** a kata check answer ends in three thousand `}` and cannot be recovered
- **THEN** its call has outcome `invalid` and code `degenerate_output`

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

### Requirement: AI usage report
`GET /api/v1/admin/ai/usage` SHALL report to admins the calls, tokens and cost of today, of the last 7 days and of the current month; the daily and monthly caps with the spend against them, the warning threshold and the exhausted cap; the calls-per-minute limit with the requests of the last 60 seconds and the calls-per-job limit; and, for the requested range and filters, a series by task, a breakdown by model and task, and per task with answers its invalid rate, the share of its answers (calls with outcome `ok` or `invalid`) that were invalid, unaffected by the outcome filter. The range SHALL be `today` (24 hourly buckets), `7d` or `30d` (7 or 30 daily buckets ending today) or `month` (the days of the current month so far), `30d` by default; the filters SHALL be task, model and outcome. `GET /api/v1/admin/ai/calls` SHALL list calls newest first with the same range and filters plus the job, paged by `offset` and `limit`, with `total` and `nextOffset`, each with its finish reason. Calls in flight SHALL be listed but not counted in totals, series, breakdown or invalid rates. Days and hours SHALL be UTC. An unknown range or filter value SHALL be refused with status 400 and code `bad_request`.

#### Scenario: Thirty days
- **WHEN** an admin requests `GET /api/v1/admin/ai/usage` on 2026-11-28
- **THEN** `range` is `30d` and `series` has 30 buckets from 2026-10-30 to 2026-11-28, each with calls, tokens and cost per task

#### Scenario: Today per hour
- **WHEN** an admin requests `GET /api/v1/admin/ai/usage?range=today`
- **THEN** `series` has 24 buckets from 00:00 to 23:00 UTC of today, later hours empty

#### Scenario: Invalid rate
- **WHEN** in the last 7 days review calls ended 2 times `ok`, once `invalid` and once `error`
- **THEN** `GET /api/v1/admin/ai/usage?range=7d` reports for task `review` 3 answers, 1 invalid and rate 0.333

#### Scenario: Filtered calls
- **WHEN** an admin requests `GET /api/v1/admin/ai/calls?range=7d&task=repair&outcome=ok&limit=20`
- **THEN** the response lists successful repair calls of the last 7 days newest first with `total` and `nextOffset`

#### Scenario: Unknown range
- **WHEN** an admin requests `GET /api/v1/admin/ai/usage?range=year`
- **THEN** the response has status 400 and code `bad_request`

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

