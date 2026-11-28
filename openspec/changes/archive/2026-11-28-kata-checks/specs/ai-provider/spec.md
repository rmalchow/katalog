## MODIFIED Requirements

### Requirement: AI settings
The api SHALL keep the AI settings in the instance settings: protocol (`off`, `openai` or `anthropic`), provider name, base URL, an ordered list of models per task (`review`, `kataCheck`), per-model prices with optional batch prices, a batch mode for the kata check task (`auto` or `off`, default `auto`), the unchecked-publish policy (`hold` or `allow`, default `hold`), data policy (`none`, `no_training` or `zdr`), timeout, maximum input tokens, review mode (`off`, `on_request` or `on_submit`), whether kata checks are on, the review and check quotas, a monthly budget cap and a warning threshold. The protocol SHALL default to `off` and the model lists to empty; the system SHALL ship no default provider or model. Admins SHALL read the effective settings with `GET /api/v1/admin/ai` and change any subset with `PATCH /api/v1/admin/ai`. A change SHALL increase a settings version and take effect for every job claimed afterwards in every api process, without restart; a job already running SHALL finish with the settings it started with.

#### Scenario: Unconfigured instance
- **WHEN** an admin requests `GET /api/v1/admin/ai` on a fresh instance
- **THEN** `settings.provider` is `off`, both model lists are empty, `settings.reviewMode` is `on_request`, `settings.uncheckedPublish` is `hold` and `status.state` is `off`

#### Scenario: Batch mode
- **WHEN** an admin patches `{"batch":{"kataCheck":"off"}}`
- **THEN** `GET /api/v1/admin/ai` has `settings.batch.kataCheck` `off`, the change is recorded in the settings history, and batched jobs queued afterwards are sent as single requests

#### Scenario: Model switch without restart
- **WHEN** an admin patches `{"models":{"review":["claude-opus-5-5"]}}` while a review job runs with `claude-sonnet-5-5`
- **THEN** the running job finishes with `claude-sonnet-5-5` and the next job claimed by any api process uses `claude-opus-5-5`

### Requirement: Provider protocols
The api SHALL call models only through the `openai` protocol (an OpenAI-compatible chat completions endpoint) or the `anthropic` protocol (the Anthropic Messages API). A request SHALL carry a fixed system text, the material as user content and a JSON Schema for the answer, and SHALL NOT carry tools, function definitions or any other capability for the model to act. For OpenRouter the data policy `no_training` SHALL be sent as `"provider":{"data_collection":"deny"}` and `zdr` as `"provider":{"data_collection":"deny","zdr":true}`; for other providers the data policy SHALL be disclosed but not sent. A provider's batch interface SHALL be used only where the api implements it: the Anthropic Message Batches API for the `anthropic` protocol, and OpenRouter's Batch API for the `openai` protocol with an OpenRouter base URL while the data policy is `none`; no other OpenAI-compatible backend SHALL be sent a batch.

#### Scenario: No tools
- **WHEN** any job calls a model through either protocol
- **THEN** the request body contains no `tools`, `tool_choice` or `functions` field

#### Scenario: Zero data retention through OpenRouter
- **WHEN** the base URL is `https://openrouter.ai/api/v1` and the data policy is `zdr`
- **THEN** each request carries `"provider":{"data_collection":"deny","zdr":true}`

### Requirement: Usage and spend
Each job SHALL record the model the provider used, input, cached input and output tokens, and its cost in US dollars: the cost the provider reports when it reports one, else tokens multiplied by the configured price of the model, for a job answered through a batch interface its batch price where configured and otherwise its regular price, else zero marked unknown. The month's spend SHALL be the sum of the cost of jobs finished in the current UTC calendar month.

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

## ADDED Requirements

### Requirement: Batched jobs
A job kind MAY mark a job as batched. While the job's task has batch mode `auto` and the effective provider offers a batch interface the api implements, the worker SHALL send queued batched jobs together through that interface, using the task's first model, SHALL poll the batch at most once a minute, and SHALL store each result as the job's own result after the same validation and at most one repair call, made as a single request. A batched job whose result is missing, failed or invalid after the repair, or whose batch failed or expired, SHALL be queued again as a single request. Otherwise batched jobs SHALL be sent as single requests. While the instance's AI budget is exhausted no new batch SHALL be submitted. A running batch SHALL hold its jobs' leases until it ends or its provider's completion window has passed.

#### Scenario: Batch through Anthropic
- **WHEN** 41 batched kata check jobs are queued and the provider is `anthropic` with batch mode `auto`
- **THEN** one Message Batch with 41 requests is submitted, and each job is done once the batch has ended and its result is stored

#### Scenario: Failed result
- **WHEN** one request of a batch ends with an error
- **THEN** its job is queued again and sent as a single request

#### Scenario: Batch mode off
- **WHEN** batch mode for the kata check task is `off`
- **THEN** batched jobs are sent as single requests
