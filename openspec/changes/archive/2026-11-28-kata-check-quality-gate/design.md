## Context

How a kata check works today, with the names used below:

- `prepareCheck` (`backend/internal/katas/katacheck_kind.go`) reads the commit from git, runs the deterministic
  **pre-checks** (secrets, hidden text, …; always category `safety`) and builds a `provider.Request`: a fixed system
  text (`katacheck.System` in `prompt.go`), the fenced kata material, and a **per-request JSON Schema**
  (`katacheck.Schema` in `schema.go`). The schema lists the allowed `path` values (files sent in full) and `ref`
  values (the version's check references such as `sort-descending#1`) as nullable enums. Anthropic's structured
  outputs need `anyOf` for nullable enums, `additionalProperties: false` on every object and every property
  required; the schema keeps all three.
- The **chain** (`backend/internal/ai/provider/chain.go`) sends the request to the task's models in order. Every
  answer is checked: JSON syntax, the schema, then the kind's own rules (`katacheck.Validate` in `validate.go`:
  lengths, "flag only for safety", "advice needs a recommendation", …). A failing answer gets exactly **one repair
  call**: the conversation is replayed with the bad answer as the assistant's turn and a user message listing the
  violations. If the repair answer fails too, the next model is tried; when none is left the job fails with
  `invalid_output` and the author sees "The checker gave an answer that could not be used".
- `finishCheck` decodes the valid answer and `katacheck.Derive` (`derive.go`) merges pre-check and model findings,
  drops citations that do not fit (unknown path, line beyond the file, unknown ref), sorts, counts and derives the
  outcome. `storeCheck` writes the `kata_checks` row; for a version `applyCheckResult` (`katacheck_states.go`)
  publishes it (`ok`, `advice`) or holds it (`flagged`) and notifies.

### What happened in the reported run (bug a)

Job `01a22404-dd95-7382-9983-b384b06c0f24`, rows of `ai_calls` in order:

| # | task | model | output tokens | outcome | first violation |
|---|---|---|---|---|---|
| 1 | `dry_run` | `anthropic/claude-haiku-5.5` | 566 | invalid | `summary: must not be empty` |
| 2 | `repair` | `anthropic/claude-haiku-5.5` | 879 | invalid | `findings[1]: kind must be null for category checkability` |
| 3 | `dry_run` | `anthropic/claude-sonnet-5.5` | 83 | invalid | `findings[0]: kind must be null for category coherence` |
| 4 | `repair` | `anthropic/claude-sonnet-5.5` | **4000** | invalid | `the answer is not valid JSON: unexpected end of JSON input` |

The questions asked about it, answered:

- **Is strict structured output requested via OpenRouter?** Yes. `OpenAI.body` (`openai.go`) sends
  `"response_format": {"type": "json_schema", "json_schema": {"name": "katalog_kata_check", "strict": true,
  "schema": …}}`, falling back to `json_object` only after a 400 that names `response_format`. **Is it enforced?**
  For this run, evidently yes: the answers follow the schema's key order exactly, and Go marshals the schema's
  property maps alphabetically (`confidence`, `findings`, `summary`; inside a finding `category`, `kind`, `line`,
  `message`, …) — the order of the saved answer. OpenRouter does not *guarantee* it, though: without
  `"provider": {"require_parameters": true}` it may route to an upstream that ignores `response_format`. That is
  left as an open question (below). Strictness would not have prevented this failure anyway: a grammar constrains
  structure, and inside a JSON string every character is allowed, so the model could write `}` inside the summary
  until the limit.
- **What is `max_tokens`?** `katacheck.MaxOutputTokens` = 4000, sent as `max_tokens`. Call 4 used all 4000: it was
  cut off. The provider said so (`finish_reason: "length"`), but `parseChat` ignored `finish_reason` except for
  `content_filter`, so the chain only saw "not valid JSON".
- **Did the repair run and what did it send?** Yes, twice (calls 2 and 4). Each sent the system text, the material,
  the previous answer as the assistant turn, and `repairText`: "Your answer did not match the schema:\n<violations>\nAnswer
  again with corrected JSON only." Calls 2 and 3 failed on a rule that did not matter (a `kind` on a non-safety
  finding — `Derive` never used it); call 4's answer had six usable findings and a confidence, and lost everything
  over an unterminated summary.

## Goals / Non-Goals

**Goals:**

- Hold a version that cannot be achieved, as the owner defined it, with a reason distinct from safety.
- Never lose a usable answer to a broken tail; when a repair is needed, give the model what it needs to fix it.
- Keep JSON out of author-facing text and remarks without content out of the findings.

**Non-Goals:**

- No new outcome, version state, endpoint, setting or migration.
- No change to how a held version is released or re-checked.
- No change to OpenRouter routing (`require_parameters`), see Open Questions.
- No re-check of versions checked under `kata_check/1`.

## Decisions

### Decision 1: Quality flags are severity `flag` on `coherence` and `checkability`, with a rule

The three holding problems already have a category: a contradiction and an unreachable objective are
**coherence**, an unjudgeable check is **checkability**. So the flag goes on those categories rather than into a new
one, and the rule `kind` (until now only for safety findings: `reviewer_steering`, …) names which of the three it is.
For the smoke kata a good answer now reads:

```json
{"category":"coherence","severity":"flag","kind":"contradiction","path":"README.md","line":1,"ref":null,
 "message":"README.md asks for a COBOL payroll program; the manifest declares a Python sorting kata for beginners.",
 "recommendation":"Rewrite README.md to ask for sort_numbers and sort_numbers_desc in Python."}
{"category":"checkability","severity":"flag","kind":"unjudgeable_check","path":"katalog.yaml","line":33,
 "ref":"sort-descending#1","message":"'The learner enjoyed the kata.' cannot be judged from code.",
 "recommendation":"Replace it with 'sort_numbers_desc does not change the list passed to it'."}
```

`Validate` now allows `flag` for `safety`, `coherence`, `checkability` (`FlagCategories` in `schema.go`); a `flag` on
`plausibility` or `licence` is still a violation. The schema's `kind` enum is `SafetyKinds` + `QualityKinds`.
`Derive` keeps a rule only where it fits (`kindFits`): a safety kind on a safety finding, a quality kind on a quality
flag; anything else is dropped from the finding. The prompt (`kata_check/2`) states the achievability rule, the three
flags with the smoke kata as examples, "a check that is subjective but can be judged from the code ('the greeting is
friendly') is advice, not a flag", and "one finding per problem; do not repeat a contradiction for every file".

Rejected:

- **A new category `quality`** (or `achievability`). The model would have to choose between "coherence/advice" and
  "quality/flag" for the same observation, and the categories would stop describing *what* is wrong. Severity already
  means "how bad".
- **A new severity `hold`.** Every consumer that sorts or counts severities (`Count`, `Sort`, the counts in the admin
  list, the CLI's `FLAG` column, the web badges) would need a fourth value, for something that behaves exactly like
  `flag`.
- **A new outcome `unachievable`.** The outcome drives the state rule, the AI submissions status filter
  (`ok`, `advice`, `flagged`, `held`), the `flagged` counter and the notifications; a second "holding" outcome doubles
  each of them. The difference matters only for the wording, so it lives in a derived reason (Decision 2).
- **Requiring a quality kind on every quality flag.** Another rule to break means another repair; the reason is
  derived from the category instead (Decision 2), so a missing kind costs nothing.

### Decision 2: The hold reason is derived, not stored

`katacheck.HoldReason(outcome, findings)` returns `nil` unless the outcome is `flagged`; then `safety` when any
finding of category `safety` has severity `flag` (a pre-check flag counts), otherwise `quality`. It is computed on
read wherever the findings are at hand:

| where | field |
|---|---|
| `CheckView` (`GET …/checks`, `GET …/checks/{id}`, the admin detail's `check`) | `holdReason` |
| `VersionItem.check` (`GET …/versions` for writers and admins) | `holdReason` |
| `AdminAiItem` (`GET /api/v1/admin/ai/submissions`, overview, detail item) | `holdReason` |
| notification data of `kata_version_checked` (event `held`) and `kata_check_flagged` | `hold` |

A check of `smoke/garbage-coherence-test` with the two flags above and one advice reads
`"outcome":"flagged","holdReason":"quality","counts":{"flag":2,"advice":1,"info":0}`. If the same answer also had a
safety flag for a hidden instruction, `holdReason` would be `safety`: safety is the stronger statement and the one an
admin must look at first.

Rejected: **a `hold_reason` column on `kata_checks`.** It would need a migration and a backfill, and could disagree
with the findings it is derived from. The findings are already loaded for the counts.

### Decision 3: Cut-off and degenerate answers are named in the repair

`Response` gets `Truncated` (OpenAI-compatible `finish_reason == "length"`, Anthropic `stop_reason == "max_tokens"`,
also for batch results, which go through the same parsers). The chain's new `evaluate` (`answer.go`) runs on every
answer: salvage (Decision 4), validate, and when there are violations put first

- `the answer was cut off at the output limit of 4000 tokens before the JSON was complete; answer completely and more
  briefly` when the provider said so, or
- `the answer ended in a long run of closing brackets instead of closing its last string; it is shown cut before that
  run` when it ends in at least 24 of `}`, `]`, backticks or quotes (`degenerateAt`).

The repair call's assistant turn is `TrimDegenerate(answer)`: the answer up to that run. Replaying 6000 bytes of `}`
invites the model to continue the pattern; the cut answer ends in "…or hidden text." and the user turn says what is
missing. `repairText` now lists the violations as bullets and ends "Answer again with the complete corrected JSON
object and nothing else. Keep what was right, fix exactly what is listed, close every string and bracket, and keep
every text short." It applies to platform reviews as well; the wording is generic.

Rejected:

- **Raising `MaxOutputTokens`.** A degenerate loop fills any limit; a good check answer is far below 4000 (call 4's
  six findings and summary were 3292 bytes, well under 1000 tokens, before the loop). A higher limit only makes the failure dearer.
- **Not replaying the broken answer at all.** The six findings are right; without them the repair starts from zero
  and may produce a different, also long, answer.

### Decision 4: Salvage only what the model completed

`Request.Salvage func([]byte) []byte` (not serialised; providers never see it) is called by the chain, the chain's
`Repair` and the batch path (`provider.CheckResponse` in `batch.go`) for an answer that is not valid JSON, before
validation. `katacheck.Salvage` (`salvage.go`) recovers two shapes and nothing else:

1. **A complete object followed by junk**: `{"confidence":"high","findings":[…],"summary":"Fine."}}}` + "```" → the
   first JSON value, when only brackets, backticks, quotes and space follow.
2. **An unterminated summary as the last field**: the last `"summary":"` starts a string that never closes. The text
   is cut before the first `}` or `]` followed by another bracket, backtick or quote, or — if the model simply ran out
   in prose — after the last `.`, `!` or `?`; then `"}` closes it. For the reported answer:

   ```
   before: …"summary":"The kata is internally incoherent: … I found no safety problems: no instructions to agents, URLs, credentials or hidden text.}}]}}]}}}`}`}}```}}}}…
   after:  …"summary":"The kata is internally incoherent: … I found no safety problems: no instructions to agents, URLs, credentials or hidden text."}
   ```

The result must parse, decode as an `Answer` and have `findings`, `summary` and `confidence`; then it is validated
like any answer. Because the summary is last (alphabetical schema order) the findings array is necessarily complete
when shape 2 applies; an answer cut inside a finding fails to parse and goes to the repair. Nothing is ever
invented: no finding is completed, no confidence guessed. The salvaged answer is used without a repair call (the
reported run would have ended at call 4 with a result — and with the tolerance of Decision 5 possibly already at
call 2, whose only recorded violation was the `kind`).

Rejected:

- **Salvage after the repair failed, not before.** The repair costs a call (call 4 cost USD 0.048) and, as seen, can
  fail the same way; the salvaged answer is the model's own complete work.
- **A general JSON-repair library** (closing every open bracket and string). It would "complete" a finding cut off
  mid-message and store a message the model never finished.

### Decision 5: Tolerate what the derivation ignores anyway

Two rules made answers invalid although `Derive` would have produced the same check without them:

- `kind must be null for category …` — `Derive` dropped non-safety kinds anyway. Now `Validate` only rejects a kind
  that is not in the enum at all, and `Derive` drops one that does not fit (Decision 1).
- `recommendation: must not be empty (use null)` for `info` — an `info` finding without a recommendation is now
  dropped (Decision 6), so emptiness is not an error.

`advice` and `flag` still need a recommendation; that is content, not form.

### Decision 6: No-op remarks are dropped; the summary is cleaned

`Derive` drops a **model** finding of severity `info` whose recommendation `NoOpRecommendation` recognises: nil,
empty, "None", "N/A", "No change needed.", "No changes required; the licence is fine.", "Keep as is.", "Nothing to
change.", "No action needed". The match is on the start of the normalised text and stops at a word boundary, so
"None of the files names a licence; add LICENSE." and "Nothing in README.md says which file to edit; name it." are
kept. `advice` and `flag` findings are never dropped this way (an advice saying "no change needed" contradicts
itself; it is kept so the author sees it). The prompt now says "info only for an optional improvement … never report
what needs no change".

`SanitizeSummary` strips closing braces and brackets from the end, opening ones from the start, and backticks or
quotes when they are unpaired: "…No safety problems were found.}" → "…No safety problems were found.", while
"Use `sorted()` instead." and `Say "hi"` stay. `Derive` stores the cleaned summary and `Validate` judges the cleaned
one: a summary of only `}}]` is "must not be empty", and one that still contains JSON (`"findings":`, `{"`, `"}`) is
`summary: contains JSON (…); write the summary as plain prose`, which goes to the repair.

Rejected: **rejecting every summary with a stray brace.** The leaked `}` is cosmetic; a repair call for it costs
money and risks a worse answer.

### Decision 7: Where the reason is worded

One phrase everywhere, from the owner: **"does not meet our quality criteria"**.

- CLI (`backend/internal/cli/cmd_kata_check.go`), dry run:

  ```
  main (02e5d46): flagged (does not meet our quality criteria) · 3 flags, 1 advice · anthropic/claude-sonnet-5.5 via OpenRouter
    FLAG    coherence     README.md:1      README.md asks for a COBOL payroll program; …
            → Rewrite README.md to ask for sort_numbers and sort_numbers_desc in Python.
  …
  A version like this would be held for an admin instead of being published: it does not meet our quality criteria. Fix the flagged findings before you tag.
  error: main (02e5d46) would be held: does not meet our quality criteria (3 flagged findings)
  ```

  Exit 1 with `kata_check_flagged`, as for any flagged dry run. `katalog kata checks` shows "held for an admin (does
  not meet our quality criteria)"; `--wait` fails with `version_held` "v1.1.0 is held: does not meet our quality
  criteria (2 flagged findings)". A safety hold keeps today's wording.
- Web: the kata header notice "Version v1.1.0 is held: does not meet our quality criteria." (linking to the
  Settings tab); in the Checks section the reason next to the `Flagged` badge and a notice explaining the three
  problems and what happens next (push a fixed version, or an admin releases it).
- Admin: `itemCounts` prefixes the reason ("Does not meet our quality criteria · 2 flags, 1 advice") in the
  Overview's waiting list, the flagged list and the Submissions table; the detail shows it in its meta line. The
  release dialog's "despite its flagged findings" fits both reasons.
- Notifications: `kata_version_checked` "alice/kata v1.1.0 held: does not meet our quality criteria";
  `kata_check_flagged` "The automated check found that it does not meet our quality criteria: 2 blocking findings
  (README.md, katalog.yaml)."
- MCP `get_kata_checks` returns the api object unchanged (so `holdReason` is in it); its description names the field.

## Risks / Trade-offs

- **Over-flagging.** A model may call a small inconsistency a contradiction and hold a fine kata. Mitigations: the
  prompt's "clearly", the examples and "small inconsistencies … are advice"; an admin release with a note; the
  author can push a new version. Low-confidence publish checks and dry runs still escalate to the stronger model.
- **Salvage hides a model problem.** A recovered answer is stored like a clean one. The call is still recorded as
  made; the degenerate tail is visible in the call's output tokens (4000). Recording "salvaged" on the check was
  considered and left out as not needed for any decision today.
- **Prompt version bump** lets authors dry-run an already-checked commit once more under `/2` (one quota unit).

## Migration Plan

None. Deploy; new checks use `kata_check/2`. Old rows keep outcome and findings; their `holdReason` is derived the
same way (always `safety` for a `/1` flag).

## Open Questions

- **OpenRouter `require_parameters`.** Sending `"provider": {"require_parameters": true}` would make OpenRouter route
  only to upstreams that honour `response_format`. It changes the provider object the `ai-provider` spec pins for
  the data policies (`{"data_collection":"deny","zdr":true}`) and, if no upstream qualifies, answers 404 instead of
  falling back. Left to the owner; this change works with or without it.
