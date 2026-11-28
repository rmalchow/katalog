## Why

On dev a model answered a kata check with thousands of `}`: it lost track of its JSON, kept closing
braces it had never opened, and only stopped at the output limit (`max_tokens` = 16 000, set by
`ai-answer-tolerance`) or at the call timeout (`ai_timeout_seconds`, 120 s on dev). We call such an
answer *degenerate*: the model is no longer writing content, it is looping on one token or one short
pattern. The owner (2026-11-29): stop or discard it early instead of letting it run to the limit, do
not ask the same model again with the same input, and record that this is what happened.

Two things made such an answer cost more than it had to:

1. **The repair call.** A *repair* is the second call the chain in
   `backend/internal/ai/provider/chain.go` makes when an answer breaks a rule: it sends the answer
   back to the same model with the list of violations. Since `kata-check-quality-gate`, an answer
   that ended in a run of closing brackets *without* the provider saying it was cut off was repaired
   (the brackets were trimmed off first). That is the same model on almost the same input: the dev
   ledger of 2026-11-28 shows exactly this repair of `anthropic/claude-sonnet-5.5` writing 4 000
   tokens of `}` again for $0.048, 70 % of that day's spend.
2. **Nothing names it.** The call ledger `ai_calls` records such a call as `invalid` with code
   `invalid_output`, the same as an empty summary. An admin looking at the usage page cannot tell a
   model that loops from a model that missed a field.

The second owner decision of the same day rides along: OpenRouter, the provider dev uses, routes one
model id (`anthropic/claude-haiku-5.5`) to one of several *upstreams* (Anthropic itself, Amazon
Bedrock, Google Vertex, …). Not every upstream of every model honours `response_format` with a JSON
Schema; one that ignores it lets the model write free text, which is where looping JSON starts. The
OpenRouter request field `provider.require_parameters: true` tells OpenRouter to route only to
upstreams that support every parameter in the request.

## What Changes

- **Degenerate detection widened**: besides a trailing run of closing brackets (24 or more), an answer
  that ends in one unit of 1 to 32 bytes repeated at least 16 times over at least 256 bytes (`"and so
  on and so on …"`, `"}\n}\n}\n…"`) is degenerate. Detection only looks at answers that already failed
  validation, after salvage and normalisation.
- **A degenerate answer is not repaired**, exactly like an answer cut off at the output limit: the
  call is recorded `invalid`, the next model of the task is asked afresh, or the job fails with
  `invalid_output` when none is left.
- **The ledger names it**: such a call keeps outcome `invalid` but gets error code
  `degenerate_output` instead of `invalid_output`. The raw answer kept on a failed job (7 days) is
  stored without the run, with a note of how many bytes were cut.
- **OpenRouter requests carry `"provider":{"require_parameters":true}`**, merged with the data policy
  fields (`data_collection`, `zdr`). Other OpenAI-compatible backends and the `anthropic` protocol are
  unaffected.
- **Not done: aborting a stream.** The clients make non-streaming calls; streaming is not added here
  (design.md Decision 5 says why). A degenerate answer is therefore discarded after it arrived, not
  cut off while it is written.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ai-provider`: Provider protocols (OpenRouter `require_parameters`), Structured output and repair (a
  degenerate answer is not repaired), AI call ledger (code `degenerate_output`).

## Impact

- `backend/internal/ai/provider/answer.go`, `chain.go`, `gate.go`, `datapolicy.go`;
  `backend/internal/ai/ledger.go`; tests in `answer_test.go`, `provider_test.go`.
- No migration: `ai_calls.error_code` is free text, `outcome` keeps its four values, so the usage
  report, its filters and the admin calls list need no change.
- OpenRouter may answer a request no upstream can serve with all its parameters with an error
  (status 404 "no endpoints found …"); that is a client error, so the chain moves to the next model.
