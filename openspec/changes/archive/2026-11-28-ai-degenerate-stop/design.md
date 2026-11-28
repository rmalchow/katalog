## Context

How a model answer travels today, using a kata check through OpenRouter as the example:

1. `katas/katacheck_kind.go` builds a `provider.Request`: a system text, the kata files as fenced user
   content, the answer's JSON Schema (`katalog_kata_check`), `MaxOutputTokens` 16 000, effort `medium`.
2. `provider.Chain.Run` (`backend/internal/ai/provider/chain.go`) walks the task's model list, for
   example `["anthropic/claude-haiku-5.5", "anthropic/claude-sonnet-5.5"]`. For each model it calls
   `try`, which sends the request up to three times on timeouts, 429 and 5xx (with backoff), and passes
   the *gate* (`ai/ledger.go`'s `dbGate`), which writes one `ai_calls` row per request before it is
   sent and completes it when the call ends.
3. `provider.OpenAI.Complete` posts one non-streaming `POST /chat/completions` and waits for the whole
   body, bounded by the per-call timeout (`ai_timeout_seconds`, 120 s on dev).
4. `evaluate` (`answer.go`) salvages an answer that is not JSON when the kind can (a kata check whose
   summary turned into `}}}` keeps its complete findings), normalises it, validates it against the
   schema and the kind's rules, and puts a reason first among the violations: "cut off at the output
   limit" when the provider said `finish_reason: "length"`, or "ended in a long run of closing
   brackets" when the answer ends in 24 or more `}`, `]`, backticks or quotes.
5. Back in `Run`: a cut-off invalid answer is not repaired (since `ai-answer-tolerance` Decision 4);
   every other invalid answer gets exactly one repair call; a second invalid answer moves to the next
   model.

The degenerate answer of the dev ledger, job `01a22404-…`, as stored in `ai_jobs.raw_answer`:

```
{"confidence":"high","findings":[ …six good findings… ],"summary":"… or hidden text.}}]}}]}}}`}`}}```"}}}}}}}}}}}}}}}}}}}}}}}…
                                                                                              ^ ~5 000 more "}" up to the limit
```

Two shapes reach step 5:

| Provider says | Today | Cost |
|---|---|---|
| `finish_reason: "length"` (ran into 16 000 tokens) | not repaired, next model | one call of 16 000 output tokens |
| `finish_reason: "stop"` (the model stopped by itself after the run) | repaired with the run trimmed off | the repair often loops again: one more full call |
| no answer: the 120 s timeout fired first | retried as a timeout, up to 3 tries | up to 3 × 120 s and 3 × the tokens |

## Goals / Non-Goals

**Goals:**

- Never ask the same model to continue or redo an answer that degenerated.
- Name the case in the ledger so admins can see which models loop.
- Recognise a loop on any short pattern, not only on brackets.
- Ask OpenRouter for upstreams that honour structured output.

**Non-Goals:**

- Cutting a degenerate answer off while it is being written (streaming); see Decision 5.
- Changing timeouts or retries for timeouts in general.
- A new outcome value or a new column in `ai_calls`.

## Decisions

### Decision 1: Degenerate = a long trailing bracket run or a long trailing repetition

`degenerateAt(raw)` returns where a trailing degenerate run starts, or −1. It is the earlier of two
checks:

- **Bracket run** (unchanged from `kata-check-quality-gate`): at least 24 of `}` `]` `` ` `` `"` at
  the end, with any whitespace between them. Valid answers of our schemas close a handful of levels.
- **Repetition** (new): for each unit length `p` from 1 to 32 bytes, take the last `p` bytes as the
  unit and walk backwards while the preceding `p` bytes are the same unit. The run counts when it holds
  at least 16 units and at least 256 bytes. Examples:

| Tail of the answer | Unit | Run | Degenerate? |
|---|---|---|---|
| `…"summary":"x` + 30 × `}` | — | bracket run of 30 | yes (bracket rule) |
| `…"summary":"` + 40 × `and so on ` | `and so on ` (10 bytes) | 400 bytes, 40 units | yes |
| `…"text":"` + 300 × `}\n` | `}\n` (2 bytes) | 600 bytes | yes (both rules) |
| `…"line":"` + 100 × `-` + `"}` | `}` then `"}` … | 1 unit | no |
| `{"a":{"b":[{"c":1}]}}` | — | 4 brackets | no |

Detection runs only on answers that already failed validation (after salvage and normalisation), so
an otherwise valid answer that happens to contain `========` is never touched. 256 bytes is roughly 60
to 80 tokens: long enough that no legitimate answer text of ours ends in it, short enough that a loop
is recognised long before the 16 000-token limit if the model stops by itself.

**Rejected:** a token-level check (counting identical tokens) needs a tokenizer per model and gains
nothing at the byte level. A check over the whole answer instead of its tail would flag legitimate
repetitive content in the middle of a valid-looking answer (a code snippet of `}`), and a degenerate
answer by definition ends in its loop.

### Decision 2: A degenerate answer is treated like a cut-off answer: no repair, next model

`Chain.Run` checks `len(viol) > 0 && (resp.Truncated || degenerate)` before deciding on a repair. Both
mean the same thing: the model cannot produce this answer with this input, so a repair (the same model,
the same input plus its own broken answer) would most likely loop again. The next model is asked
afresh; with no model left the job fails with `invalid_output`, as today for a cut-off answer.

Walkthrough with models `[haiku, sonnet]`:

1. `haiku` answers `{"confidence":"high","findings":[…],"summary":"…` + 3 000 `}`, finish reason
   `stop`. Salvage cannot recover it (a finding is incomplete). → call 1: `invalid`,
   `degenerate_output`, "the answer degenerated into a long run of repeated text instead of finishing
   its JSON". No repair.
2. `sonnet` answers a valid check. → call 2: `ok`. The job uses it.

Before this change step 1 would have been followed by a repair call to `haiku`.

A repair answer that degenerates (the repair of an answer invalid for another reason) is recorded with
`degenerate_output` too, and the chain moves on as it already did.

The repair call no longer needs the answer trimmed (`TrimDegenerate` was there to keep the repair
prompt short): a degenerate answer is never repaired now. `TrimDegenerate` instead shortens the
answer kept on a failed job (`ai_jobs.raw_answer`, 7 days, admins only) and says what it cut:
`…or hidden text.\n[5012 bytes of repeated text removed]`.

**Rejected:** repairing with a lower output limit (the run would just end sooner, the content was
already lost); retrying the same model without the repair message (the same input, the same loop).

### Decision 3: Recorded as outcome `invalid` with code `degenerate_output`

`provider.CallEnd` gets `Degenerate bool`; `ticket.End` in `ai/ledger.go` writes `error_code =
'degenerate_output'` instead of `'invalid_output'` when it is set. The outcome stays `invalid`.

**Rejected:** a fifth outcome `degenerate`. The `ai_calls.outcome` CHECK constraint, the usage
report's outcome filter (`usage.go` `callOutcomes`), the *invalid rate* (invalid answers of all
answers, `ai-answer-tolerance` Decision 6) and the admin filter UI all assume four values; a
degenerate answer *is* an invalid answer and should keep counting in the invalid rate. The code column
is free text and already shown in the admin calls list, so the distinction is visible without a
migration. The job's own error code stays `invalid_output`: for the learner or author the job failed
because no model produced a usable answer, and that is what the existing messages say.

### Decision 4: OpenRouter requests always carry `require_parameters: true`

`openRouterProvider` (`datapolicy.go`) now always returns a `provider` object for OpenRouter:

| Data policy | `provider` sent |
|---|---|
| `none` | `{"require_parameters":true}` |
| `no_training` | `{"data_collection":"deny","require_parameters":true}` |
| `zdr` | `{"data_collection":"deny","require_parameters":true,"zdr":true}` |

Every request we send is a structured-output request (`response_format` `json_schema`, or
`json_object` after a downgrade), so the flag is unconditional. Without it OpenRouter may route to an
upstream that silently drops `response_format`; the model then writes unconstrained text, the
validation fails, and we pay for a repair or the next model. With it, OpenRouter refuses rather than
route there.

Consequences:

- `require_parameters` covers every parameter sent, also `max_tokens` and `reasoning`. For the
  Anthropic models used on dev all upstreams support both. A model none of whose upstreams supports
  them all is answered by OpenRouter with an error (404 "No endpoints found that can handle the
  requested parameters"); that is a client error, the chain moves to the next model, and the admin
  sees the message on the call.
- The `json_object` downgrade (a 400 naming `response_format`, remembered per model) still works: the
  downgraded request carries the flag as well.
- Other OpenAI-compatible backends (OpenAI, Ollama, vLLM) get no `provider` field, as before. The
  `anthropic` protocol has no routing and is unaffected.

**Rejected:** sending it only with `json_schema` and not with `json_object`. Both are structured output,
and the downgraded case is exactly where a weaker upstream is likeliest.

### Decision 5: No streaming abort in this change

The owner asked to abort a streaming call as soon as the loop starts, "where feasible". Both clients
make non-streaming calls today (`OpenAI.do` reads the whole body, `Anthropic.complete` calls
`Messages.New`). Adding streaming is not a clean, small change:

- **Usage and cost come at the end of a stream.** OpenRouter sends `usage` (tokens and `cost`) in the
  last chunk; Anthropic sends output tokens in the closing `message_delta`. An aborted stream has
  neither. The ledger, the budget caps and the usage report depend on those numbers (cost source
  `provider` or `prices`); an aborted call would have to be priced by estimating tokens from the bytes
  received, a new cost source the budget logic does not know.
- **Both protocols need a second response path** (SSE parsing for the OpenAI-compatible client with
  `delta.content`, `delta.refusal`, `finish_reason` and the final usage chunk; `Messages.NewStreaming`
  with accumulation for Anthropic), and the tests' fake servers all answer plain JSON.
- **The batch path** (`parseChat`, `messageResponse` for batch results) stays non-streaming anyway.

What this change does instead is everything that does not need the stream: a degenerate answer that
arrives (finish reason `length` or `stop`) is recognised, not repaired, and named. The remaining gap is
the third row of the table in Context: when the loop runs past the call timeout, no answer arrives,
the call is a timeout and is retried like any timeout. Closing that gap is what streaming would buy; it
is left as an open question.

## Risks / Trade-offs

- [A legitimate answer that fails validation for another reason and happens to end in a long
  repetition is no longer repaired] → it moves to the next model instead, which is the same cost as a
  repair. With 256 bytes of exact repetition at the very end this is not a real answer.
- [`require_parameters` narrows OpenRouter's upstreams and may leave none for an unusual model] → the
  call fails as a client error with OpenRouter's message; the next model is used. Admins can see it in
  the calls list.

## Migration Plan

None: no schema change. Deployed with the api binary.

## Open Questions

- Streaming with an early abort, including how to price an aborted call (Decision 5).
