## MODIFIED Requirements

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
