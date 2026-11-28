## RENAMED Requirements

- FROM: `### Requirement: Monthly budget`
- TO: `### Requirement: Budget caps`

## MODIFIED Requirements

### Requirement: AI settings
The api SHALL keep the AI settings in the instance settings: protocol (`off`, `openai` or `anthropic`), provider name, base URL, an ordered list of models per task (`review`, `kataCheck`), per-model prices with optional batch prices, a batch mode for the kata check task (`auto` or `off`, default `auto`), the unchecked-publish policy (`hold` or `allow`, default `hold`), data policy (`none`, `no_training` or `zdr`), timeout, maximum input tokens, review mode (`off`, `on_request` or `on_submit`), whether kata checks are on, the review and check quotas, an optional monthly and an optional daily budget cap with one warning threshold for both, the maximum number of model calls per minute for the instance (default 20) and the maximum number of model calls per job (default 12). The protocol SHALL default to `off` and the model lists to empty; the system SHALL ship no default provider or model. Admins SHALL read the effective settings with `GET /api/v1/admin/ai` and change any subset with `PATCH /api/v1/admin/ai`. A change SHALL increase a settings version and take effect for every job claimed afterwards in every api process, without restart; a job already running SHALL finish with the settings it started with.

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

### Requirement: Usage and spend
Each model call SHALL record its cost in US dollars: the cost the provider reports when it reports one, else its tokens multiplied by the configured price of the requested model, for a call answered through a batch interface its batch price where configured and otherwise its regular price, else zero marked unknown. Reasoning tokens SHALL be priced as part of the output tokens, not a second time. Each job SHALL record the model the provider used for its answer and the sums of the tokens and costs of all its calls over all its tries. The spend of a period SHALL be the sum of the cost of the calls that ended in it, whether their job succeeded or not; periods SHALL be UTC calendar days and months.

#### Scenario: Cost from prices
- **WHEN** a job used `claude-sonnet-5-5` with 15 000 input and 3 000 output tokens, priced at 2 and 10 dollars per million, and the provider reported no cost
- **THEN** the job's cost is 0.06 dollars with source `prices`

#### Scenario: Unknown price
- **WHEN** the provider reports no cost and no price is configured for the model
- **THEN** the job's cost is 0 with source `unknown` and the admin job list shows it as such

#### Scenario: No batch with zero data retention
- **WHEN** the base URL is `https://openrouter.ai/api/v1`, the data policy is `zdr` and a batched job is queued
- **THEN** it is sent as a single chat completions request

#### Scenario: Cost from batch prices
- **WHEN** a batched job used `claude-haiku-5-5` with 20 000 input and 2 000 output tokens, with batch prices 0.05 and 0.25 dollars per million, and the provider reported no cost
- **THEN** the job's cost is 0.0015 dollars with source `prices`

#### Scenario: Spend of a failing job
- **WHEN** a review job makes three calls of 0.02 dollars each and then fails with `invalid_output`
- **THEN** the day's and the month's spend each grow by 0.06 dollars and the job records 0.06 dollars

#### Scenario: Spend while a job runs
- **WHEN** a job has made two calls that ended and is waiting for its third
- **THEN** the cost of the two ended calls is already part of the day's spend

#### Scenario: Reasoning tokens
- **WHEN** an answer reports 1 000 completion tokens of which 400 are reasoning tokens, no cost, and the model's output price is 10 dollars per million
- **THEN** the call records 1 000 output and 400 reasoning tokens and 0.01 dollars for its output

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

### Requirement: AI status and jobs
`GET /api/v1/admin/ai` SHALL report the state (`off`, `ready` or `not_ready` with its problems, an exhausted budget named as `daily_budget_exhausted` or `monthly_budget_exhausted`), the day's and the month's spend against their caps, the number of jobs queued, running, done and failed in the last 24 hours, the breaker state and the last provider error. `GET /api/v1/admin/ai/jobs` SHALL list jobs newest first, filtered by state and kind and paged by `offset` and `limit`, with kind, state, subject, user, tries, the number of model calls, model, usage, cost and error.

#### Scenario: Job list
- **WHEN** an admin requests `GET /api/v1/admin/ai/jobs?state=failed&limit=10`
- **THEN** the response lists failed jobs newest first with their error codes, `total` and `nextOffset`

#### Scenario: Daily cap reached
- **WHEN** the daily cap is 10 dollars and the day's spend is 10.02 dollars
- **THEN** `status.problems` contains `daily_budget_exhausted`, `status.daySpend.usd` is 10.02 and `status.daySpend.capUsd` is 10

### Requirement: Batched jobs
A job kind MAY mark a job as batched. While the job's task has batch mode `auto` and the effective provider offers a batch interface the api implements, the worker SHALL send queued batched jobs together through that interface, using the task's first model, SHALL poll the batch at most once a minute, and SHALL store each result as the job's own result after the same validation and at most one repair call, made as a single request. A batched job whose result is missing, failed or invalid after the repair, or whose batch failed or expired, SHALL be queued again as a single request. Otherwise batched jobs SHALL be sent as single requests. While the instance's AI budget is exhausted no new batch SHALL be submitted. A submission SHALL pass the model call gate as one request; a job that has reached its call limit SHALL fail with `ai_call_limit` instead of being submitted, and each result SHALL be recorded as one call of its job. A running batch SHALL hold its jobs' leases until it ends or its provider's completion window has passed.

#### Scenario: Batch through Anthropic
- **WHEN** 41 batched kata check jobs are queued and the provider is `anthropic` with batch mode `auto`
- **THEN** one Message Batch with 41 requests is submitted, and each job is done once the batch has ended and its result is stored

#### Scenario: Failed result
- **WHEN** one request of a batch ends with an error
- **THEN** its job is queued again and sent as a single request

#### Scenario: Batch mode off
- **WHEN** batch mode for the kata check task is `off`
- **THEN** batched jobs are sent as single requests

#### Scenario: Daily cap stops batches
- **WHEN** the daily cap is reached while 41 batched kata check jobs are queued
- **THEN** no batch is submitted and the jobs stay queued until the next UTC day or a raised cap

## ADDED Requirements

### Requirement: AI call ledger
Every request sent to a model SHALL be recorded as a call before it is sent and completed when it ends, linked to its job, with the times it started and ended, its task (`review`, `kata_check`, `dry_run`, `test`, `repair` or `escalation`), the job's kind, the protocol and provider name, the requested model and the model the provider reports, whether it went through a batch interface, its input, cached input, output and reasoning tokens, its cost and cost source, its latency, its outcome (`ok`, `invalid`, `error` or `refused`) and its error code and redacted message. Each result of a batch SHALL be recorded as one call of its job. A call left without an end by a stopped api process SHALL be ended with outcome `error` and code `worker_lost`. A call SHALL hold no prompt and no answer text, and SHALL be kept when its job is deleted.

#### Scenario: Repaired review
- **WHEN** a review job's first answer misses a required field and its repair answer is valid
- **THEN** the job has two calls: task `review` with outcome `invalid`, then task `repair` with outcome `ok`, each with its own tokens, cost and latency

#### Scenario: Dry run
- **WHEN** `alice` runs a dry run of `alice/go-worker-pool`
- **THEN** its call has task `dry_run` and job kind `kata_check`

#### Scenario: Provider cost
- **WHEN** an OpenRouter answer carries `usage.cost` 0.00042
- **THEN** the call's cost is 0.00042 dollars with source `provider`

#### Scenario: Batch result
- **WHEN** a batch of 41 kata checks ends
- **THEN** each of the 41 jobs has one call with `batch` true and no latency

#### Scenario: Process killed mid-call
- **WHEN** the api process making a call is killed
- **THEN** after the call's timeout and two minutes the call is ended with outcome `error`, code `worker_lost` and cost source `unknown`

### Requirement: Model call gate
Every request to a model, whether a call of a job, a repair call, a Test connection call or a batch submission, SHALL pass one gate before it is sent, deciding for all api processes together. The gate SHALL refuse the request with `job_lost` when its job is no longer running under the caller's lease, with `ai_call_limit` when the job has already made the configured maximum number of calls over all its tries, repairs, fallbacks and batch results, and with `ai_budget_exhausted` when the AI budget is exhausted, except for Test connection. It SHALL hold the request back while the instance has sent the configured number of requests within the last 60 seconds, a batch submission counting as one, and SHALL refuse it with `ai_rate_limited` after 120 seconds of waiting, 10 seconds for Test connection. A refused request SHALL make no call, SHALL NOT be retried and SHALL NOT count towards the circuit breaker. A job refused with `ai_call_limit` SHALL fail with that code whatever its budget policy; a job refused with `ai_rate_limited`, or with `ai_budget_exhausted` when its policy is wait, SHALL be queued again without using up one of its tries; a job refused with `job_lost` SHALL be left to the process that holds it. Passing the gate SHALL extend the job's lease to cover the call. The worker SHALL NOT claim a job while the instance has no free request in the current window.

#### Scenario: Runaway job
- **WHEN** the call limit is 12 and every answer of every review model is invalid
- **THEN** the job fails with code `ai_call_limit` after its twelfth call and has exactly 12 calls

#### Scenario: Limit across tries
- **WHEN** a job made 8 calls, its process died, and the job is claimed again with a call limit of 12
- **THEN** the job may make 4 more calls

#### Scenario: Rate shared by processes
- **WHEN** the limit is 2 calls per minute and two api processes each started a call at 12:00:00
- **THEN** a third call from either process is sent no earlier than 12:01:00

#### Scenario: Lost lease
- **WHEN** a job's lease expired, another process claimed it again, and the first process tries another call for it
- **THEN** the gate refuses with `job_lost`, no call is made and the job stays with the second process

### Requirement: AI usage report
`GET /api/v1/admin/ai/usage` SHALL report to admins the calls, tokens and cost of today, of the last 7 days and of the current month; the daily and monthly caps with the spend against them, the warning threshold and the exhausted cap; the calls-per-minute limit with the requests of the last 60 seconds and the calls-per-job limit; and, for the requested range and filters, a series by task and a breakdown by model and task. The range SHALL be `today` (24 hourly buckets), `7d` or `30d` (7 or 30 daily buckets ending today) or `month` (the days of the current month so far), `30d` by default; the filters SHALL be task, model and outcome. `GET /api/v1/admin/ai/calls` SHALL list calls newest first with the same range and filters plus the job, paged by `offset` and `limit`, with `total` and `nextOffset`. Calls in flight SHALL be listed but not counted in totals, series or breakdown. Days and hours SHALL be UTC. An unknown range or filter value SHALL be refused with status 400 and code `bad_request`.

#### Scenario: Thirty days
- **WHEN** an admin requests `GET /api/v1/admin/ai/usage` on 2026-11-28
- **THEN** `range` is `30d` and `series` has 30 buckets from 2026-10-30 to 2026-11-28, each with calls, tokens and cost per task

#### Scenario: Today per hour
- **WHEN** an admin requests `GET /api/v1/admin/ai/usage?range=today`
- **THEN** `series` has 24 buckets from 00:00 to 23:00 UTC of today, later hours empty

#### Scenario: Filtered calls
- **WHEN** an admin requests `GET /api/v1/admin/ai/calls?range=7d&task=repair&outcome=ok&limit=20`
- **THEN** the response lists successful repair calls of the last 7 days newest first with `total` and `nextOffset`

#### Scenario: Unknown range
- **WHEN** an admin requests `GET /api/v1/admin/ai/usage?range=year`
- **THEN** the response has status 400 and code `bad_request`
