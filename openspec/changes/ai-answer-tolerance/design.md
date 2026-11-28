## Context

Two kinds of AI job ask a model for a JSON answer:

- a **platform review** (`backend/internal/attempts/aireview*`) judges a learner's submission against
  the checks of the kata's objectives; the answer lists every objective, every check with
  `satisfied`, a `reasoning` and `evidence` (file path plus line range), a summary,
  recommendations and flags;
- a **kata check** (`backend/internal/katas/katacheck`) judges a kata before it is published; the
  answer is a list of findings (category, severity, optional `kind`, path, line, message,
  recommendation), a summary and a confidence.

Both go through the **chain** (`backend/internal/ai/provider/chain.go`, `Chain.Run`), which until now
did this with every answer:

```
answer ──► salvage (kata checks only: close a cut-off summary string)
       ──► JSON Schema check ──► the kind's Validate (consistency rules, lengths, …)
       ──► invalid?  ──► one repair call to the same model: "your previous answer broke these rules: …"
       ──► invalid again? ──► next model of the task's list, or the job fails with invalid_output
```

The kind's `Validate` returned human-readable violations; any violation meant a repair call. Many of
those rules are about things the server could fix itself (a summary too long, a `kind` on the wrong
finding, `"18,32"` as a line reference). Each repair is a full model call: the whole prompt is sent
again (much of it cache-read, but not free), plus the broken answer, plus the violations.

The dev ledger of 2026-11-28 (see proposal.md) shows the result: 5 of 12 primary answers invalid,
5 repairs, and one Sonnet repair that alone cost $0.048 because it ran into the 4 000-token output
limit mid-JSON. Classified with the rules of this change, all five invalid answers would have been
**accepted after normalisation with no repair**:

| Call | Violation then | Now |
|---|---|---|
| 22:19:37 dry_run | `summary: must not be empty` | summary derived from the findings |
| 21:17:08 dry_run | `summary: must not be empty` | summary derived from the findings |
| 21:17:17 dry_run (Sonnet) | `findings[0]: kind must be null for category coherence` | `kind` cleared (this rule was already relaxed by `kata-check-quality-gate`; the dev binary was older) |
| 20:05:21 review | `recommendations[1].lines: "18,32" is not a line number …` | lines read as `18` |
| 19:57:36 kata_check | `findings[0]: kind must be null for category checkability` | `kind` cleared |

The 4 000-token Sonnet repair would not have happened, and neither would the job failure that followed
it (job `01a22404-dd95-7382-9983-b384b06c0f24`, whose raw answer was six good findings, a summary that
turned into `}}]}}]}}}` and then braces up to the limit).

## Goals / Non-Goals

**Goals:**

- No repair call for anything the server can make usable.
- No repair call for an answer that was cut off at the output limit.
- An output limit high enough that a normal answer, with reasoning, is never cut off.
- The admin can see per task how often answers are invalid, and the usage page's tables read well.

**Non-Goals:**

- Changing the prompts. They stay as they are (`review/1`, `kata_check/2`), so input digests and
  stored prompt versions do not move; the model is still asked for short texts, recommendations etc.
  Normalisation is the safety net, not a licence for the model.
- Streaming responses (see Decision 3, rejected alternatives).
- Changing what `Derive` does with a valid answer (evidence checks, outcome, verdict).

## Decisions

### Decision 1: Normalisation is a request hook that runs before validation

`provider.Request` gains `Normalize func(raw []byte) []byte` (never sent; `json:"-"`), next to the
existing `Salvage`. `evaluate` in `provider/answer.go` now does:

```
raw := resp.Raw
if Salvage set and raw is not JSON:  raw = Salvage(raw)   (or unchanged when it returns nil)
if Normalize set and raw is JSON:    raw = Normalize(raw) (or unchanged when it returns nil)
JSON Schema check(raw), then the kind's Validate(raw)
```

and the normalised `raw` is what `Result.Raw` carries to the kind's `Derive`. `FailedRaw` (kept on a
failed job for 7 days) stays the model's original text, so an admin sees what the model really wrote.

A worked example, a kata check answer as Claude Haiku wrote it at 22:19:37:

```json
{"confidence":"high","summary":"","findings":[
  {"category":"coherence","severity":"flag","kind":"contradiction","message":"README asks for COBOL.", …},
  {"category":"licence","severity":"advice","kind":"unjudgeable_check","message":"No licence.", …}]}
```

Before: one violation, `summary: must not be empty`, one repair call. Now `katacheck.Normalize`
returns

```json
{"summary":"The check found 2 findings (1 flag, 1 advice). Most important: README asks for COBOL.",
 "confidence":"high","findings":[
  {"category":"coherence","severity":"flag","kind":"contradiction","message":"README asks for COBOL.", …},
  {"category":"licence","severity":"advice","kind":null,"message":"No licence.", …}]}
```

which validates; no repair. (The `kind` on the licence advice is cleared because `unjudgeable_check`
belongs only to a `checkability` flag.)

Normalisation decodes into the kind's typed `Answer` struct and encodes again. That has a useful side
effect: properties the schema does not know are dropped, and a property the model left out is written
with its zero value (`null`, `""`, `false`, `[]`). The schema check runs *after* normalisation, so it
still guards the shape of what is used, and the kind's `Validate` still catches every zero value that
matters (an objective id `""` is unknown, a missing check index shows up as a missing or duplicate
index, an empty reasoning is rejected).

**Rejected alternatives:**

- *Normalise inside `Validate`.* `Validate` is `func(raw) []string` and every caller (the worker,
  escalation, tests) treats it as a pure check. Making it also rewrite the answer would need a new
  signature through `ai.Caller`, the worker and every test kind, for no gain over a field on the
  request, which already carries `Salvage` the same way.
- *Normalise in `Derive` only, keep `Validate` strict.* `Derive` already drops what does not fit
  (paths, lines, refs, kinds), but it runs only after validation passed; a strict `Validate` would
  still send the answer for repair first. The repair is exactly what we want to avoid.
- *Encode the category-dependent rules in the JSON Schema* (an `anyOf` with one finding variant per
  category: safety findings with a safety `kind`, quality flags with a quality `kind`, all others with
  `kind: null` and no `flag`). Anthropic's structured outputs and OpenAI-compatible strict schemas both
  accept `anyOf` in principle, and the schema code already uses it for nullable enums
  (`katacheck/schema.go`, `nullableEnum`). It is rejected:
  - a schema a provider refuses fails **every** check of the instance with `provider_schema_invalid`
    (a 400, not retried). The dev ledger shows exactly that at 19:49:52 and 19:49:54 — "Enum value
    'agent_capability' does not match declared type ['string', 'null']" — from a far smaller schema
    change. A per-category union cannot be verified against the real providers within this change
    (no real model calls in development tests), and the cost of being wrong is total;
  - a union of three object variants makes the grammar the provider compiles from the schema much
    larger, which adds latency to every call and runs into provider limits on schema complexity;
  - the `json_object` fallback of `provider/openai.go` (used for OpenAI-compatible servers that refuse
    `json_schema`) does not enforce any schema, so the server-side rule is needed anyway;
  - with normalisation the constraint costs nothing: a `kind` that does not fit is cleared, a `flag`
    in `plausibility` becomes `advice`. The schema would only move that fix to the provider.
  If the new invalid rates (Decision 6) ever show schema-level violations as a real share, this can be
  revisited with a live test against each provider.

### Decision 2: Every rule classified: normalise or reject

The rule of thumb: **normalise** what the server can make usable without inventing a judgement;
**reject** (repair once, then fail) only what would make the stored result wrong or meaningless —
missing or unknown objectives and checks, wrong ids, broken evidence, an unknown category or severity.

Shortening (`tidy.Shorten`, new package `backend/internal/ai/tidy`) cuts a text after its last full
sentence within the limit, else after its last word with "…". Cutting fences (`tidy.CutFences`) keeps
the first 3 lines of a fenced code block, adds a line "…" and closes the block. Both kinds use them.

**Kata checks** (`katacheck/validate.go`, `NormalizeAnswer`, `ValidateAnswer`):

| Rule | Before | Now |
|---|---|---|
| summary empty (also after removing leaked `}]`) | reject | **normalise**: derived, `The check found 2 findings (1 flag, 1 advice). Most important: <message of the most severe finding>`, or `The check found no problems.` |
| summary over 1000 characters | reject | **normalise**: shortened |
| summary with a fenced block over 3 lines | reject | **normalise**: block cut |
| summary containing JSON (`"findings":`, `{"`) | reject | **normalise**: cut before the fragment, back to the last full sentence; derived when nothing is left |
| confidence not low/medium/high | reject | **normalise**: trimmed, lower-cased, else `low` (conservative: it may trigger the escalation model, which is the designed path for doubtful answers) |
| more than 30 findings | reject | **normalise**: sorted by severity (stable), the least severe dropped, so a safety flag at position 31 survives |
| category unknown | reject | **reject** (after trimming and lower-casing): which check the finding belongs to is a judgement the server cannot make |
| severity unknown | reject | **reject** (after trimming and lower-casing) |
| `flag` outside safety/coherence/checkability | reject | **normalise**: `advice` |
| kind not in the list / not fitting category and severity | reject / dropped by Derive | **normalise**: cleared |
| message empty | reject | **normalise**: the recommendation becomes the message; with neither, the finding is dropped — **reject** only for a `flag` (a flag must never vanish silently) |
| message / recommendation over 400 characters, fences | reject | **normalise**: shortened, cut |
| advice or flag without a recommendation | reject | **normalise**: accepted without one (the finding is still useful to the author) |
| info finding asking for no change | dropped by Derive | unchanged (dropped by Derive) |
| path not sent, line beyond file, unknown ref | dropped by Derive | unchanged |

**Platform reviews** (`aireview/validate.go`, `NormalizeAnswer`, `ValidateAnswer`):

| Rule | Before | Now |
|---|---|---|
| unknown objective id, objective listed twice, objective missing | reject | **reject** |
| check index out of range, listed twice, missing | reject | **reject** |
| reasoning empty | reject | **reject**: a verdict on a check without any reason is not shown to a learner |
| reasoning / comment / summary / hint / note too long, fences | reject | **normalise**: shortened, cut |
| summary empty | reject | **normalise**: `7 of 7 checks are marked as satisfied.` followed by the objectives' comments, shortened |
| evidence path empty | reject | **reject** (broken evidence) |
| evidence lines unreadable | reject | **normalise** what can be read (`L41-L52` → `41-52`, `lines 41–52`, `41 - 52`, `52-41` → `41-52`, `18,32` → `18`); **reject** the rest ("the loop") |
| more than 5 evidence entries | reject | **normalise**: the first 5 |
| recommendation naming an unknown objective | reject | **normalise**: dropped (a hint is advice, not a verdict) |
| recommendation hint empty | reject | **normalise**: dropped |
| priority not high/medium/low | reject | **normalise**: `medium` |
| recommendation / flag path too long, lines unreadable | reject | **normalise**: removed (null) |
| more than 8 recommendations | reject | **normalise**: the lowest priorities dropped |
| flag kind unknown | reject | **reject**: an unknown flag could be an injection report the server would misread |
| more than 10 flags | reject | **normalise**: injection flags first, then the first 10 |
| confidence not low/medium/high | reject | **normalise**: `low` (stored and shown; it never changes the verdict) |

Why evidence lines are normalised but evidence without a path is rejected: `Derive` already treats a
check whose evidence is invalid as *not satisfied* and adds an `evidence_rejected` flag. Accepting
broken evidence silently would turn a learner's pass into `needs_work` because the model mistyped
`41–52`; reading the line range leniently keeps the pass, and a repair is still worth its cost when
there is nothing to read.

### Decision 3: Output limit 16 000 tokens, reasoning effort medium

`katacheck.MaxOutputTokens` and `aireview.MaxOutputTokens` are 16 000 (were 4 000 and 6 000). The
models in use (Claude Haiku 5.5 and Sonnet 5.5 through OpenRouter) can produce up to 128 000 output
tokens; reasoning tokens count against `max_tokens`. The longest answer the limits allow — 30 findings
of 400 + 400 characters plus a 1 000-character summary — is roughly 7 000 tokens; a review of 8
objectives with full reasoning, recommendations and flags is in the same range. 16 000 leaves room for
reasoning on top. Tokens are paid as produced, not as allowed, so the higher limit costs nothing for
a normal answer.

Why not higher: the Anthropic Go SDK (`anthropic-sdk-go` v1.84.0, `CalculateNonStreamingTimeout` in
`client.go`) refuses a non-streaming request whose `max_tokens` implies more than 10 minutes of
generation, which is `128 000 × 10 / 60 ≈ 21 333` tokens. 16 000 stays clearly below that for the
`anthropic` protocol, and it matches Anthropic's own guidance for the `max_tokens` of non-streaming requests (~16 000).

**Effort.** `provider.Request` gains `Effort` (`low` or `medium`). Reviews and kata checks ask for
`medium` (`katacheck.Effort`, `aireview.Effort`): they are structured judgements of given material,
not open-ended problems. A repair call asks for `low`: it fixes listed violations. On the wire:

- `anthropic` protocol: `output_config.effort`. Claude Haiku 5.5's default is already `medium`;
  Sonnet 5.5's is `high`, so this caps Sonnet's reasoning spend. Some older models (Haiku 4.5,
  Sonnet 4.5) reject the field with a 400; the client then sends the request once more without it and
  remembers that per model (the same pattern as the `json_object` downgrade in `openai.go`).
- `openai` protocol to OpenRouter: `"reasoning":{"effort":"medium"}`. OpenRouter maps it to each
  model's own control and ignores it for models without reasoning.
- `openai` protocol to anything else (OpenAI, Ollama, vLLM, LM Studio): nothing is sent. OpenAI's
  `reasoning_effort` is refused by non-reasoning models, and local servers vary; an operator of those
  picks the model and gets its default.

**Rejected alternatives:**

- *Streaming with a larger limit (64 000).* It would need a streaming path in both clients and a
  detector for degenerate output to be worth anything; the answers do not need the room.
- *No effort parameter.* Sonnet would reason at `high` by default on a task that does not need it.
- *Effort `low` for the primary calls.* Kata checks must find contradictions between README, manifest
  and teacher notes; that is where reasoning pays. `medium` is the documented default of Haiku 5.5.

**Risk:** the per-call timeout is an operator setting (`ai_timeout_seconds`, default 120). A model
that loses track and repeats `}` (the 21:17:20 case) now runs up to 16 000 tokens before it is cut off
— four times the tokens of the old limit, and possibly past the timeout, which the chain retries up to
three times. Salvage plus normalisation (Decision 2, empty summary) now *use* such an answer when its
findings are complete; when they are not, Decision 4 prevents the repair. The remaining exposure is a
degenerate primary call itself; it is visible as a "cut off" badge in the calls list (Decision 5).

### Decision 4: A truncated answer is never repaired; the chain moves to the next model

When an answer is still invalid after salvage and normalisation **and** the provider reported it as
cut off at the output limit (`finish_reason: "length"` from OpenAI-compatible providers,
`stop_reason: "max_tokens"` from Anthropic; `Response.Truncated`), the chain records the call as
`invalid` with the message `the answer was cut off at the output limit of 16000 tokens before it was
complete`, keeps the raw answer as `FailedRaw`, and moves on to the next model of the task's list; with
none left, the job fails with `invalid_output`.

Why not repair: the repair call goes to the same model with the same limit and adds the broken answer
to its input. The 21:17:20 Sonnet repair is the case in point: 4 000 output tokens, $0.048, invalid
again. A model that ran out of room once with the full limit will run out again; a model that lost
track of its JSON is shown its own broken JSON.

Why not escalate once with a higher limit: above ~21 333 tokens the Anthropic SDK requires streaming
(Decision 3), and an answer of these kinds that does not fit into 16 000 tokens is not a long answer
but a degenerate one (it needs well under half of that). More room would mostly buy more braces. The
next model of the list is a fresh attempt, which is what the owner's model list is for.

A *degenerate* answer the provider reported as finished (a long trailing run of brackets, but
`finish_reason: "stop"`) is still repaired as before (`kata-check-quality-gate` Decision 3): it is shown
cut before the run, and the model is told why.

### Decision 5: The finish reason is recorded on every call

New column `ai_calls.finish_reason text` (migration `00031_ai_answer_tolerance.sql`; `00030` was
taken by the parallel `attempt-abandon` work). It holds the provider's own word, unchanged: `stop`,
`length`, `content_filter` (OpenAI-compatible) or `end_turn`, `max_tokens`, `refusal` (Anthropic);
`NULL` for calls without an answer and for rows written before. `Response.FinishReason` carries it from
both clients to `ticket.End` in `ai/ledger.go`. `GET /api/v1/admin/ai/calls` returns it as
`finishReason`; the usage tab shows a "cut off" badge next to the outcome when it is `length` or
`max_tokens`.

Rejected: a boolean `truncated` column. The raw reason is more useful when debugging a provider (a
`content_filter` stop, an unexpected `tool_use`) and costs the same.

### Decision 6: Invalid rate = invalid answers of all answers, per task

`GET /api/v1/admin/ai/usage` gains

```json
"invalidRates": [{"task":"review","answers":3,"invalid":1,"rate":0.333}, …]
```

one entry per task (in the fixed task order) with at least one answer in the range. An *answer* is a
call with outcome `ok` or `invalid`; calls ending in `error` or `refused` returned no answer to judge
and are left out, as are calls in flight. The model filter applies; the outcome filter does not (a rate
over only `ok` calls would always be 0). `repair` and `escalation` get their own rows: the invalid rate
of repairs shows whether repairing is worth it at all.

The owner's wording was "invalid primary answers / primary calls". Counting errors in the denominator
would let a provider outage *lower* the invalid rate (more calls, same invalid answers), so the rate is
taken over answers; recorded as an open question.

### Decision 7: Usage tab layout

- **Invalid answers** section after the charts: one `kt-stat` tile per task — value `12.5 %`, label
  the task (`Reviews`), secondary `1 of 8 answers invalid`.
- **Calls** list: six columns instead of eight (`--cols: 9.5rem 7rem minmax(10rem, 2fr)
  minmax(10rem, 1.2fr) 5.5rem minmax(9rem, 1.5fr)`): Time, Task, *Kind · model* (job kind on line 1,
  model and reported model muted on line 2), *Tokens · duration* (`in / cached / out / reasoning` on
  line 1, latency muted on line 2), Cost, Outcome (badges on line 1, error code and message below,
  wrapping). Every cell gets `min-width: 0`, so a grid column may shrink below its content and a
  300-character error message wraps instead of widening the row.
- **By model and task**: the table has `width: 100%` with its own cell styles (the shared table
  styles of `_base.scss` apply only inside `.prose`), text columns left, number columns right-aligned
  with tabular digits.

## Risks / Trade-offs

- **The server writes text the model did not write** — a derived summary, an ellipsis, a `…` line in a
  code block. → The derived summaries say plainly what they are built from (counts and the most
  important finding); shortened texts end in "…"; nothing is ever *invented* as a judgement.
- **A flag that the model put in `plausibility` becomes advice and no longer holds the version.** →
  The prompt allows flags only for safety and the three quality problems; a plausibility "flag" is by
  definition not one of those. Safety findings are never downgraded.
- **Longer outputs on degenerate answers** (Decision 3, Risk).
- **Repairs remain for real problems** (missing checks, unknown objectives). That is intended.

## Migration Plan

Migration `00031` adds a nullable column; old rows keep `NULL`. No data is rewritten. Rollback: revert
the code first (the ledger writes `finish_reason`), then run the down migration.

## Open Questions

- Invalid rate denominator: answers (as built) or all primary calls (owner's literal wording)?
- Should the default per-call timeout (120 s) go up with the 16 000-token limit? A Sonnet answer that
  really uses 16 000 tokens takes about two minutes.
