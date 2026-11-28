## Why

The owner, looking at the admin AI usage page on 2026-11-28: "too many Repairs".

A *repair* is the second model call the api makes when a model's answer breaks a rule: the chain in
`backend/internal/ai/provider/chain.go` sends the broken answer back to the same model together with
the list of violations ("summary: must not be empty") and asks for a corrected answer. Every repair is
a full extra call, paid at the full price, recorded in the call ledger `ai_calls` with task `repair`.

The dev ledger of that day (`development/dev psql -c "select … from ai_calls"`) had:

| Started (UTC) | Task | Model | Outcome | Output tokens | Cost | First violation |
|---|---|---|---|---|---|---|
| 22:19:37 | dry_run | claude-haiku-5.5 | invalid | 178 | $0.0005 | `summary: must not be empty` |
| 22:19:40 | repair | claude-haiku-5.5 | ok | 521 | $0.0007 | |
| 21:17:08 | dry_run | claude-haiku-5.5 | invalid | 566 | $0.0007 | `summary: must not be empty` |
| 21:17:12 | repair | claude-haiku-5.5 | invalid | 879 | $0.0009 | `findings[1]: kind must be null for category checkability` |
| 21:17:17 | dry_run | claude-sonnet-5.5 | invalid | 83 | $0.0088 | `findings[0]: kind must be null for category coherence` |
| 21:17:20 | repair | claude-sonnet-5.5 | invalid | **4000** | **$0.0483** | `the answer is not valid JSON: unexpected end of JSON input` |
| 20:05:21 | review | claude-haiku-5.5 | invalid | 2011 | $0.0016 | `recommendations[1].lines: "18,32" is not a line number or range …` |
| 20:05:31 | repair | claude-haiku-5.5 | ok | 1338 | $0.0014 | |
| 19:57:36 | kata_check | claude-haiku-5.5 | invalid | 1060 | $0.0012 | `findings[0]: kind must be null for category checkability` |
| 19:57:43 | repair | claude-haiku-5.5 | ok | 356 | $0.0009 | |

12 primary calls (task `review`, `kata_check` or `dry_run`), 5 of them `invalid`, 5 repair calls.
The one Sonnet repair cost $0.048, 70 % of the day's spend: its output hit the output limit
(`max_tokens` = 4000) in the middle of the JSON. Its stored raw answer (job
`01a22404-dd95-7382-9983-b384b06c0f24`, column `ai_jobs.raw_answer`) shows why: six good findings, then
the summary string `"… or hidden text.}}]}}]}}}`}`}}```"` followed by roughly 5 000 `}` until the limit.
The model lost track of its JSON and repeated closing braces; a bigger limit would only have bought
more braces.

Every one of those five invalid answers was something the **server** could have fixed on its own:

- an empty summary can be written by the server from the findings;
- a `kind` (the rule name of a quality flag, such as `unjudgeable_check`) on a finding it does not fit
  can simply be cleared — `Derive` (the step that turns an answer into stored findings) already drops
  it since `kata-check-quality-gate`, but the validation in use on the dev binary still rejected it;
- `"18,32"` names line 18 (and 32); keeping `"18"` loses nothing a learner needs.

So the repairs bought nothing the server could not do itself, and in the worst case they cost more
than the original call.

The owner on the output limit: raising it is "surely better than wasting tokens" — a truncated answer
is paid in full and then thrown away.

The owner also wants to *see* the problem: the usage page shows calls and cost per task, but not how
often answers are invalid, and its Calls table spends a column each on Kind, Model, Tokens and Latency
so that error texts overflow their cell, while the "By model and task" table does not fill its card.

## What Changes

- **Tolerant validation** (design Decisions 1 and 2). A new step, *normalisation*, runs between
  recovery ("salvage", which closes a cut-off summary string) and validation. It fixes what the server
  can fix and the answer it produces is the one that is used:
  - kata checks: texts shortened to their limits and fenced code cut to 3 lines; JSON cut out of the
    summary and an empty summary derived from the findings; a `flag` in a category that may not carry
    one becomes `advice`; a `kind` that does not fit is cleared; missing recommendations accepted;
    findings beyond 30 dropped (least severe first); an unknown confidence becomes `low`;
  - platform reviews: texts shortened and fenced code cut; line references read leniently (`L41-L52`,
    `52-41`, `41–52`, first item of `18,32`); surplus evidence, recommendations and flags dropped
    (injection flags kept first); recommendations naming an unknown objective or without a hint
    dropped; an unknown priority becomes `medium`; an empty summary derived from checks and comments;
  - only genuinely unusable answers stay invalid: kata checks with an unknown category or severity or a
    flag without a message; reviews with a missing, unknown or duplicate objective or check index, an
    empty reasoning, evidence without a path or with unreadable lines, or a flag of an unknown kind.
  - Salvage also accepts a summary that was braces from its first character (it is closed empty and
    normalisation writes one), so job `01a22404-…` above would now be used as it is.
- **Output limit and effort** (Decision 3): `max_tokens` 16 000 for reviews and kata checks (was 6 000
  and 4 000); reasoning effort `medium`, `low` for repair calls, sent as `output_config.effort` to
  Anthropic (resent without it when a model rejects it) and as `reasoning.effort` to OpenRouter.
- **Truncated answers are never repaired** (Decision 4): an invalid answer the provider reports as cut
  off at the output limit (`finish_reason: "length"`, `stop_reason: "max_tokens"`) moves straight to
  the next model, or fails the job with `invalid_output` when none is left.
- **Finish reason in the ledger** (Decision 5): new column `ai_calls.finish_reason`
  (`backend/migrations/00031_ai_answer_tolerance.sql`), shown as a "cut off" badge in the calls list.
- **Admin usage page** (Decisions 6 and 7):
  - `GET /api/v1/admin/ai/usage` gains `invalidRates`: per task, answers (calls with outcome `ok` or
    `invalid`), invalid answers and their ratio; the tab shows them as tiles under "Invalid answers";
  - the Calls list has six columns: Time, Task, Kind over Model (muted), Tokens over duration (muted),
    Cost, Outcome with the error text wrapping inside its cell;
  - the "By model and task" table fills its card, text left, numbers right in tabular digits.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `ai-provider`: Provider protocols (output limit, effort), Structured output and repair
  (normalisation, no repair for truncated answers), AI call ledger (finish reason), AI usage report
  (invalid rates, finish reason in the calls list).
- `kata-checks`: Kata check findings and outcome (what is normalised, what is still invalid), Kata
  check answer recovery (empty summary, truncated answers).
- `platform-reviews`: Platform review output (what is normalised, what is still invalid).
- `admin-app`: AI usage tab (invalid rates, calls columns, breakdown table).

## Impact

- Backend: `backend/internal/ai/provider` (request fields `Effort`, `Normalize`; response field
  `FinishReason`; chain; both clients), new package `backend/internal/ai/tidy` (shortening and fence
  cutting shared by both answer kinds), `backend/internal/ai/ledger.go`, `usage.go`,
  `backend/internal/katas/katacheck` (normalise, validate, salvage, limits),
  `backend/internal/katas/katacheck_kind.go`, `backend/internal/attempts/aireview` (normalise,
  validate, limits), `backend/internal/attempts/aireview_kind.go`; migration `00031`.
- Frontend: `frontend/projects/shared/src/models.ts`, admin `pages/ai/usage/*`.
- No new endpoints, settings or environment variables; the prompts are unchanged, so prompt versions
  and input digests stay as they are.
- Cost: higher limits cost nothing by themselves (tokens are paid as produced); fewer repairs and no
  repairs of cut-off answers cost less. A degenerate answer can now run to 16 000 instead of 4 000
  tokens before it is cut off — see design Decision 3, Risks.
