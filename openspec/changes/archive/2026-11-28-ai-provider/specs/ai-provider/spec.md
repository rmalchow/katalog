## ADDED Requirements

### Requirement: AI settings
The api SHALL keep the AI settings in the instance settings: protocol (`off`, `openai` or `anthropic`), provider name, base URL, an ordered list of models per task (`review`, `kataCheck`), per-model prices, data policy (`none`, `no_training` or `zdr`), timeout, maximum input tokens, review mode (`off`, `on_request` or `on_submit`), whether kata checks are on, the review and check quotas, a monthly budget cap and a warning threshold. The protocol SHALL default to `off` and the model lists to empty; the system SHALL ship no default provider or model. Admins SHALL read the effective settings with `GET /api/v1/admin/ai` and change any subset with `PATCH /api/v1/admin/ai`. A change SHALL increase a settings version and take effect for every job claimed afterwards in every api process, without restart; a job already running SHALL finish with the settings it started with.

#### Scenario: Unconfigured instance
- **WHEN** an admin requests `GET /api/v1/admin/ai` on a fresh instance
- **THEN** `settings.provider` is `off`, both model lists are empty, `settings.reviewMode` is `on_request` and `status.state` is `off`

#### Scenario: Model switch without restart
- **WHEN** an admin patches `{"models":{"review":["claude-opus-5-5"]}}` while a review job runs with `claude-sonnet-5-5`
- **THEN** the running job finishes with `claude-sonnet-5-5` and the next job claimed by any api process uses `claude-opus-5-5`

### Requirement: AI settings validation
The api SHALL reject a change whose resulting effective settings are inconsistent with status 400 and code `invalid_settings`, naming the offending fields in `error.fields`, and SHALL change nothing. The `openai` protocol SHALL require a base URL; `anthropic` SHALL default its base URL to `https://api.anthropic.com` and require an API key; an enabled feature SHALL require a model for its task.

#### Scenario: OpenAI-compatible without base URL
- **WHEN** an admin patches `{"provider":"openai","baseUrl":""}`
- **THEN** the request is rejected with status 400, code `invalid_settings` and `fields` containing `baseUrl`

#### Scenario: Reviews on without a model
- **WHEN** the provider is `openai`, the review model list is empty and an admin patches `{"reviewMode":"on_submit"}`
- **THEN** the request is rejected with code `invalid_settings` and `fields` containing `models.review`

### Requirement: Environment overrides
Every AI setting SHALL have a `KATALOG_AI_*` environment variable. A set variable SHALL override the stored value, `GET /api/v1/admin/ai` SHALL list that field in `locked`, and a change naming it SHALL be rejected with status 409 and code `set_by_environment`. The api SHALL refuse to start when an AI variable cannot be parsed, when a model, base URL, price or key variable is set without `KATALOG_AI_PROVIDER`, or when `KATALOG_AI_PROVIDER` is `openai` without `KATALOG_AI_BASE_URL`.

#### Scenario: Locked field
- **WHEN** the api runs with `KATALOG_AI_DATA_POLICY=zdr` and an admin patches `{"dataPolicy":"none"}`
- **THEN** the request is rejected with status 409 and code `set_by_environment`, and `GET /api/v1/admin/ai` has `settings.dataPolicy` `zdr` and `locked` containing `dataPolicy`

#### Scenario: Model without provider
- **WHEN** the api starts with `KATALOG_AI_MODEL_REVIEW=claude-sonnet-5-5` and without `KATALOG_AI_PROVIDER`
- **THEN** it refuses to start with an error naming `KATALOG_AI_MODEL_REVIEW`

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
The api SHALL call models only through the `openai` protocol (an OpenAI-compatible chat completions endpoint) or the `anthropic` protocol (the Anthropic Messages API). A request SHALL carry a fixed system text, the material as user content and a JSON Schema for the answer, and SHALL NOT carry tools, function definitions or any other capability for the model to act. For OpenRouter the data policy `no_training` SHALL be sent as `"provider":{"data_collection":"deny"}` and `zdr` as `"provider":{"data_collection":"deny","zdr":true}`; for other providers the data policy SHALL be disclosed but not sent.

#### Scenario: No tools
- **WHEN** any job calls a model through either protocol
- **THEN** the request body contains no `tools`, `tool_choice` or `functions` field

#### Scenario: Zero data retention through OpenRouter
- **WHEN** the base URL is `https://openrouter.ai/api/v1` and the data policy is `zdr`
- **THEN** each request carries `"provider":{"data_collection":"deny","zdr":true}`

### Requirement: Structured output and repair
Every answer SHALL be validated against the request's JSON Schema and the job kind's consistency rules, also when the provider promised schema-conforming output. An invalid answer SHALL be followed by exactly one repair call that returns the violations to the model; a second invalid answer SHALL fail the attempt with that model with code `invalid_output`.

#### Scenario: Repaired
- **WHEN** a model's first answer lacks a required field and its repair answer is valid
- **THEN** the job uses the repaired answer and records the tokens of both calls

#### Scenario: Not repairable
- **WHEN** both the answer and the repair answer are invalid
- **THEN** the next model in the list is tried, or the job fails with code `invalid_output` when none is left

### Requirement: Provider resilience
Each call SHALL be bounded by the configured timeout. Timeouts, status 429 and server errors SHALL be retried up to three tries per model with exponential backoff and jitter, honouring `Retry-After`; after the tries of one model, or after another client error, the next model of the task's list SHALL be used. Authentication errors and refusals SHALL end the job without further models. After five consecutive failed calls the api SHALL stop calling the provider for 60 seconds, shared by all api processes, leaving jobs queued. Models SHALL be tried only at the one configured provider.

#### Scenario: Rate limited, then answered
- **WHEN** a model answers 429 with `Retry-After: 2` and then succeeds
- **THEN** the second call is made no earlier than 2 seconds later and the job succeeds with that model

#### Scenario: Fallback model
- **WHEN** the review list is `claude-sonnet-5-5,claude-opus-5-5` and `claude-sonnet-5-5` times out three times
- **THEN** the job is run with `claude-opus-5-5` at the same provider

#### Scenario: Breaker open
- **WHEN** five consecutive calls failed with server errors
- **THEN** no job is claimed for 60 seconds, queued jobs stay queued, and `status.breaker.state` is `open`

### Requirement: AI job queue
Model work SHALL run only as jobs: a request SHALL queue a job and return, and a worker inside each api process SHALL claim queued jobs with row locks that skip rows locked by another process, holding a time-limited lease during the call rather than a transaction. A job whose lease expires SHALL be queued again, at most three tries in all, and then fail with code `worker_lost`. Every state change of a job SHALL publish `ai.job.updated`. Queuing SHALL be refused with `ai_off` while the protocol is `off`, and a job kind MAY deduplicate by an input digest, returning the existing job.

#### Scenario: Two api processes
- **WHEN** two api processes run while one job is queued
- **THEN** exactly one of them runs it

#### Scenario: Process dies mid-call
- **WHEN** the api process running a job is killed
- **THEN** after its lease expires another process queues the job again and runs it

#### Scenario: Duplicate input
- **WHEN** a job of a kind is queued with the same input digest as an existing queued, running or done job of that kind
- **THEN** no new job is created and the existing job is returned

### Requirement: Usage and spend
Each job SHALL record the model the provider used, input, cached input and output tokens, and its cost in US dollars: the cost the provider reports when it reports one, else tokens multiplied by the configured price of the model, else zero marked unknown. The month's spend SHALL be the sum of the cost of jobs finished in the current UTC calendar month.

#### Scenario: Cost from prices
- **WHEN** a job used `claude-sonnet-5-5` with 15 000 input and 3 000 output tokens, priced at 2 and 10 dollars per million, and the provider reported no cost
- **THEN** the job's cost is 0.06 dollars with source `prices`

#### Scenario: Unknown price
- **WHEN** the provider reports no cost and no price is configured for the model
- **THEN** the job's cost is 0 with source `unknown` and the admin job list shows it as such

### Requirement: Monthly budget
When a monthly budget cap is set, every active admin SHALL be notified once per month and cap when the month's spend reaches the warning threshold and again when it reaches the cap. While the spend is at or above the cap, queuing a job of a kind whose budget policy is fail SHALL be refused with status 409 and code `ai_budget_exhausted`, queued jobs of such kinds SHALL fail with that code when claimed, and jobs of kinds whose policy is wait SHALL stay queued until the next month or a raised cap. Test connection SHALL NOT be refused.

#### Scenario: Warning at 80 %
- **WHEN** the cap is 50 dollars, the threshold 80 % and a finished job brings the month's spend from 39.90 to 40.10 dollars
- **THEN** every active admin receives one `ai_budget` notification of level warning

#### Scenario: Cap reached
- **WHEN** the month's spend reaches the cap of 50 dollars
- **THEN** queuing a review job is refused with code `ai_budget_exhausted` and a queued kata check job stays queued

#### Scenario: Cap raised
- **WHEN** an admin raises the cap from 50 to 80 dollars at a spend of 50.03
- **THEN** waiting jobs are claimed again and a warning is sent when the spend reaches 64 dollars

### Requirement: AI status and jobs
`GET /api/v1/admin/ai` SHALL report the state (`off`, `ready` or `not_ready` with its problems), the month's spend against the cap, the number of jobs queued, running, done and failed in the last 24 hours, the breaker state and the last provider error. `GET /api/v1/admin/ai/jobs` SHALL list jobs newest first, filtered by state and kind and paged by `offset` and `limit`, with kind, state, subject, user, tries, model, usage, cost and error.

#### Scenario: Job list
- **WHEN** an admin requests `GET /api/v1/admin/ai/jobs?state=failed&limit=10`
- **THEN** the response lists failed jobs newest first with their error codes, `total` and `nextOffset`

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
