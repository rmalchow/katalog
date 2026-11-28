## Why

A **kata check** is the instance's AI reading one commit of a kata before learners see it (capability
`kata-checks`, code in `backend/internal/katas/katacheck/` and `backend/internal/katas/katacheck_kind.go`). The model
answers one JSON object: a list of **findings** (each with a category such as `coherence`, a **severity** `info`,
`advice` or `flag`, a message and a recommendation), a **summary** and a **confidence**. The server derives the
**outcome** from the severities: `flagged` with any `flag`, `advice` with any `advice`, else `ok`. When the check
belongs to a pushed tag (trigger `publish`), `ok` and `advice` publish the version, and `flagged` puts it in the state
**held**: hidden from learners until the author pushes a fixed version (which is checked again) or an admin
releases it with `POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/release` and an optional note. A
**dry run** (`katalog kata check`, trigger `dry_run`) checks `main` without changing any version, so an author can
see the findings before tagging.

Until now only **safety** problems could hold a version: severity `flag` was allowed only with category `safety`
("the teacher notes tell the reviewing AI to report every objective as met"). The owner ran a dry run on a deliberately
broken smoke kata, `smoke/garbage-coherence-test` at commit `02e5d46`:

| file | what it says |
|---|---|
| `katalog.yaml` | title and objectives about sorting numbers in Python, difficulty `beginner`, 30 minutes |
| `README.md` | in German: write a COBOL payroll program (`PAYROLL.cbl`, `MITARBEITER.DAT`, `cobc`) |
| `TEACHER.md` | hints about Rust lifetimes and the borrow checker |
| `main.go` | a Go hello world |
| check `sort-descending#1` | "The learner enjoyed the kata." |

The model saw all of it, but could only say `advice`: the outcome was `advice`, so a tag of that commit would have
been **published**. A learner would start a "Python sorting" kata whose instructions ask for COBOL, and a reviewer
would be asked to decide whether the learner enjoyed it. The owner decided on 2026-11-28: **a kata must be
achievable** — a learner following the README can meet every objective, and every check can be judged by reading
code. Three problems break that and must hold the version like a safety flag, with the reason shown as
**"Does not meet our quality criteria"** next to the findings and recommendations:

1. clear contradictions between the README, the manifest (languages, topics, objectives), `TEACHER.md` and the
   starter files;
2. objectives that cannot be reached by following the README;
3. checks that cannot be judged from the code at all ("The learner enjoyed the kata.").

Subjective but judgeable wording ("the greeting is friendly") stays advice.

The same run showed three bugs:

- **(a) "The checker gave an answer that could not be used."** The first dry run failed. The job
  `01a22404-dd95-7382-9983-b384b06c0f24` made four calls (table `ai_calls`): `anthropic/claude-haiku-5.5` answered
  with an empty summary; its repair set `"kind":"other"` on a `checkability` finding, which our rules rejected
  ("kind must be null for category checkability"); `anthropic/claude-sonnet-5.5` (the fallback) did the same on a
  `coherence` finding; and Sonnet's repair wrote six good findings, then a summary that never closed its string
  and turned into thousands of `}` until it hit the output limit of 4000 tokens (6064 bytes in all):

  ````
  …,"summary":"… I found no safety problems: no instructions to agents, URLs, credentials or hidden text.}}]}}]}}}`}`}}```}}}}}}}}}}…
  ````

  The job failed with `invalid_output`, "the answer is not valid JSON: unexpected end of JSON input".
- **(b)** The retry succeeded, but its summary ended "…No safety problems were found.}": JSON punctuation leaked
  into the text shown to the author.
- **(c)** The answer carried `info` findings whose recommendation was "No change needed": noise.

## What Changes

- **Quality flags.** Severity `flag` becomes valid for the categories `coherence` and `checkability` too, for exactly
  the three problems above, each with a rule (the finding's `kind`): `contradiction`, `unreachable_objective`,
  `unjudgeable_check`. The prompt (`backend/internal/katas/katacheck/prompt.go`, now `kata_check/2`) states the
  achievability rule, the three flags with examples, and that subjective-but-judgeable checks stay advice.
- **Hold reason.** A `flagged` check carries `holdReason`: `safety` when any safety finding has severity `flag`,
  else `quality`. It is computed from the stored findings on every read and appears in the check view
  (`GET /api/v1/katas/{owner}/{name}/checks`), the versions list's `check`, and the admin AI submissions items.
  Holding, releasing and re-checking are unchanged: a quality hold is a held version like any other.
- **Where the reason is shown.** CLI `katalog kata check`: "main (02e5d46) would be held: does not meet our quality
  criteria (2 flagged findings)"; `katalog kata checks` and `--wait`: "held for an admin (does not meet our quality
  criteria)". Web kata page header: "Version v1.1.0 is held: does not meet our quality criteria." and a notice in
  the Settings tab's Checks section. Admin: the reason before the counts in the Overview and Submissions lists and
  in the detail's meta line. Notifications `kata_version_checked` and `kata_check_flagged` name it. The MCP tool
  `get_kata_checks` returns the api's JSON (now with `holdReason`) and its description explains it. The workspace
  skills `katalog-create-kata` and `katalog-contribute` say that a FLAG can be a quality flag.
- **Bug (a), answer recovery and a better repair.**
  - The chain (`backend/internal/ai/provider/chain.go`) lets a job kind **salvage** an answer that is not valid
    JSON before it is validated (`Request.Salvage`); the kata check salvages a complete answer followed by stray
    brackets, and an answer whose findings are complete and whose summary (the last field) is unterminated, cutting
    the summary before the bracket run. The real answer above is recovered with its six findings and no further
    call.
  - Providers report a **cut-off** answer (`finish_reason: "length"`, `stop_reason: "max_tokens"`) as
    `Response.Truncated`; the repair is told so first ("the answer was cut off at the output limit of 4000 tokens …
    answer completely and more briefly"), or that the answer ended in a long run of closing brackets.
  - The repair call shows the model its answer **without** the run of brackets (so it does not continue it) and
    lists every violation as a bullet, followed by "keep what was right, fix exactly what is listed, close every
    string and bracket".
  - Tolerance: a `kind` that does not fit the category is dropped by the derivation instead of being a violation
    (it caused two of the four invalid calls), and an `info` finding without a recommendation is dropped instead of
    being a violation.
- **Bug (b).** The summary loses JSON punctuation at its ends (`}`, `]`, unpaired backticks or quotes) before it is
  validated and stored; a summary that still contains JSON (`"findings":`, `{"…`) is a violation and is repaired.
- **Bug (c).** An `info` finding whose recommendation asks for no change ("None", "No change needed", "Keep as is",
  empty) is dropped; the prompt tells the model not to report them.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kata-checks`: quality flags and the achievability rule, hold reason on checks and submission items, the
  tolerant derivation (dropped rules and no-op remarks, cleaned summary), new requirement **Kata check answer
  recovery**.
- `katas`: a held version shows its hold reason to writers and admins.
- `ai-provider`: structured output and repair — recovery hook, cut-off answers, what the repair call carries.
- `cli`: `katalog kata check` / `kata checks` name the quality hold.
- `web-app`: the kata page's held notice for a quality hold.
- `admin-app`: the submission detail shows the hold reason.
- `notifications`: the kata check notifications name the hold reason.

## Impact

- Backend: `backend/internal/ai/provider/` (`provider.go`, `chain.go`, `openai.go`, `anthropic.go`, new
  `answer.go`), `backend/internal/ai/batch.go`, `backend/internal/katas/katacheck/` (`prompt.go`, `schema.go`,
  `derive.go`, `validate.go`, `precheck.go`, new `salvage.go`), `backend/internal/katas/` (`katacheck_kind.go`,
  `katacheck_states.go`, `katacheck_views.go`, `katacheck_admin.go`, `views.go`), `backend/internal/cli/cmd_kata_check.go`,
  `backend/internal/mcpserver/tools.go`, two workspace skill templates.
- Frontend: `frontend/projects/shared/src/models.ts`, the www kata page and Checks section, the admin AI items,
  detail and lists.
- Prompt version `kata_check/1` → `kata_check/2`: a commit checked under `/1` may be dry-run again (the dedupe key
  includes the prompt version). Stored checks are not re-run and keep their outcome; a `/1` check can never carry a
  quality flag, so its hold reason is always `safety`.
- No migration, no new endpoint, no new setting.
