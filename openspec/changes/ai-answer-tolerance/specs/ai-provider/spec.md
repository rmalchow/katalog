## MODIFIED Requirements

### Requirement: Provider protocols
The api SHALL call models only through the `openai` protocol (an OpenAI-compatible chat completions endpoint) or the `anthropic` protocol (the Anthropic Messages API). A request SHALL carry a fixed system text, the material as user content, a JSON Schema for the answer and an output limit of 16 000 tokens for reviews and kata checks, and SHALL NOT carry tools, function definitions or any other capability for the model to act. Reviews and kata checks SHALL ask for reasoning effort `medium` and their repair calls for `low`: through the `anthropic` protocol as `output_config.effort`, sent once more without it when the model rejects it; through the `openai` protocol only to OpenRouter, as `reasoning.effort`. For OpenRouter the data policy `no_training` SHALL be sent as `"provider":{"data_collection":"deny"}` and `zdr` as `"provider":{"data_collection":"deny","zdr":true}`; for other providers the data policy SHALL be disclosed but not sent. Every request SHALL be sent as a single request; the api SHALL NOT use a provider's batch interface.

#### Scenario: No tools
- **WHEN** any job calls a model through either protocol
- **THEN** the request body contains no `tools`, `tool_choice` or `functions` field

#### Scenario: Zero data retention through OpenRouter
- **WHEN** the base URL is `https://openrouter.ai/api/v1` and the data policy is `zdr`
- **THEN** each request carries `"provider":{"data_collection":"deny","zdr":true}`

#### Scenario: Effort through OpenRouter
- **WHEN** a kata check is sent to `anthropic/claude-haiku-5.5` through `https://openrouter.ai/api/v1`
- **THEN** the request carries `"max_tokens":16000` and `"reasoning":{"effort":"medium"}`

#### Scenario: Model without effort support
- **WHEN** a review is sent through the `anthropic` protocol and the model answers status 400 naming the effort
- **THEN** the request is sent once more without `output_config.effort`, and later requests to that model carry none

### Requirement: Structured output and repair
Every answer SHALL be validated against the request's JSON Schema and the job kind's consistency rules, also when the provider promised schema-conforming output. A job kind MAY recover an answer that is not valid JSON before it is validated, using only text the model wrote, and SHALL normalise what the server can make usable before it is validated; only violations no normalisation can resolve SHALL make an answer invalid, and the normalised answer SHALL be the one used. An invalid answer that the provider reported as cut off at the output limit SHALL NOT be repaired: the attempt with that model SHALL fail with code `invalid_output`. Any other invalid answer SHALL be followed by exactly one repair call that returns the answer and every violation to the model, the answer without a trailing run of closing brackets, and that says first when the answer ended in such a run; a second invalid answer SHALL fail the attempt with that model with code `invalid_output`.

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
- **THEN** the repair call carries the answer without that run and, first among the violations, that it ended in such a run

### Requirement: AI call ledger
Every request sent to a model SHALL be recorded as a call before it is sent and completed when it ends, linked to its job, with the times it started and ended, its task (`review`, `kata_check`, `dry_run`, `test`, `repair` or `escalation`), the job's kind, the protocol and provider name, the requested model and the model the provider reports, its input, cached input, output and reasoning tokens, its cost and cost source, its latency, its outcome (`ok`, `invalid`, `error` or `refused`), the provider's reason the answer ended when it gave one, and its error code and redacted message. A call cut off by its stopping api process SHALL be ended with outcome `error` and code `interrupted`; a call of a job failed because its process is gone SHALL be ended the same way; any other call left without an end by a stopped api process SHALL be ended with outcome `error` and code `worker_lost`. A call SHALL hold no prompt and no answer text, and SHALL be kept when its job is deleted.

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

#### Scenario: Process killed mid-call
- **WHEN** the api process making a call is killed and another api process notices
- **THEN** the call is ended with outcome `error`, code `interrupted` and cost source `unknown`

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
