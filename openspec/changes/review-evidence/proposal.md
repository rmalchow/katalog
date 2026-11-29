## Why

The **platform reviewer** is the server-side AI that judges a submission (`platform-reviews`; code in
`backend/internal/attempts/aireview/` and `backend/internal/attempts/aireview_input.go`). It reads the attempt
repository as bytes and, by an owner decision that stays, **never runs anything**. Each kata objective has
**checks**: single sentences from the kata's `katalog.yaml` that a reviewer marks satisfied or not; an objective is
met when all its checks are satisfied, and the attempt's progress is the number of met objectives.

The owner's screenshot shows a platform review of a kata about Go map copies (`bins/bins.go`; called
`alice/go-map-copies` below) that marks two checks "not satisfied" for reasons that have nothing to do with the
learner's work:

| Check (from the kata's manifest) | What the reviewer said | Why that is wrong |
|---|---|---|
| "`go vet ./...` reports nothing, `gofmt -l .` lists no files, and `go test ./...` passes with the original test expectations unchanged" | unmet: "cannot be run from the material… claimed command results are not confirmed by reading" | The reviewer can never run commands, so this check is unmet **for every learner, forever**. |
| "The prediction in `ANSWERS.md` was written before the fix" | unmet: "The prediction was added in the same commit as the fix, as the diff shows" | The reviewer gets **one cumulative diff** from the version to the submission and no commits at all, so "the same commit" is an artefact of how we present the material. It also gets no questionnaires. |

Today's system prompt (`aireview/prompt.go`) tells the model: "When the material does not let you decide a check,
mark it not satisfied". So a check that needs evidence nobody gave the reviewer is counted against the learner.

## What Changes

- **Order evidence from the server's clock.** The git server today records only the time of a repository's last
  push (`repositories.pushed_at`). This change records **every push** to an attempt repository (new tables
  `attempt_pushes` and `attempt_push_commits`, written by the existing post-receive observer, with a new read
  endpoint `GET /internal/v1/repos/{id}/log` on the git binary). The reviewer gets the **timeline**
  `katalog:history`: each push with its server time and the commits it brought (message, paths changed),
  interleaved with the submission times of the attempt's questionnaires. **Commit dates are never used**: they are
  set by the learner's machine (`git commit --date`).
- **Questionnaires as first-class review material.** Every questionnaire linked to the attempt and submitted before
  the submission goes into the input: kata quizzes (change `kata-quizzes`) in full with their answers as
  `katalog:quiz/<quiz id>`; informal agent-created ones as `katalog:questionnaire/<n>` with **only** their title,
  submission time and the ids of the questions answered, never prompts or answers. A check such as "The
  `prediction` quiz was submitted before the first push changing `bins/bins.go`" becomes decidable.
- **Run evidence from `verify`.** Format version 2 manifests (defined by `kata-quizzes`) may name `verify` commands
  (`go vet ./...`, `gofmt -l .`, `go test ./...`). **`katalog submit` runs them only with the learner's consent**:
  kata text is content, never permission. The CLI shows the exact commands from the server's copy of the version,
  asks on a terminal, and otherwise runs nothing until the learner allowed exactly those commands with
  `katalog verify --allow <digest>` (stored outside the clone). Output (8 KiB per command) and exit codes are
  attached to the submission, labelled **self-reported**. New `katalog verify`, `katalog submit --no-verify`.
- **MCP `submit` takes run results from the agent** (`verify` argument): the MCP server runs on the instance and
  cannot run anything on the learner's machine; the agent runs the commands itself after the learner agreed.
- **A third check outcome, "can't be verified".** The model answers per check `satisfied`, `not_satisfied` or
  `unverifiable` with the missing evidence (`run`, `history`, `other`). An unverifiable check neither satisfies nor
  fails its objective: an objective is met when none of its checks is not satisfied and at least one is satisfied.
  Marking a check unverifiable for lack of run output while the kata declares `verify` and the learner reported
  none counts as **not satisfied** (`evidence_withheld`), so withholding evidence never beats providing it.
- **Visibility of evidence, enforced in code.** Reviews are readable by every signed-in user, so content the review
  must not reveal is never sent: informal answers never reach the model (a prompt rule "don't quote" was rejected as
  unenforceable). The stored review lists the evidence sources it used; the learner sees all of them, others see
  informal ones without their id. Kata writers read kata-quiz answers directly (`kata-quizzes`).
- **Shown distinctly** on the attempt page (third icon and label, run results block, evidence list), in
  `katalog review show` and review files, and in MCP texts.
- **Kata checks** (the author-side automated check) judge checkability against all review evidence: a check only a
  command can decide, without a matching `verify` command, becomes an `advice` finding with the new rule
  `needs_verify` instead of an "unjudgeable" flag; quiz-order checks are judgeable; unsafe `verify` commands are
  safety flags.
- **Skills**: verify consent flow in `katalog-submit`; "can't be verified" explained in `katalog-review`.

## Depends on

**`kata-quizzes`** must land first: it defines manifest format version 2 (with the `verify` field this change
runs) and the `quiz` id on questionnaires that names the `katalog:quiz/<id>` sources.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `platform-reviews`: timeline, questionnaires and run results as citable evidence sources; outcome
  `unverifiable`; new derivation; evidence list and visibility.
- `attempts`: push record; run results on submissions; verify commands in the attempt detail.
- `questionnaires`: linked questionnaires are read by the attempt's platform reviews.
- `cli`: `katalog verify`; `submit` runs allowed verify commands; third outcome in output and review files.
- `mcp`: `submit` accepts run results; verify commands are content.
- `kata-checks`: verify commands and quiz files in the input; review evidence for checkability; `needs_verify`;
  verify commands under safety.
- `web-app`: third outcome, evidence sources and run results on the attempt page; notice on linked questionnaires.
- `workspaces`: verify guidance.

## Impact

- **Backend**: `internal/attempts/aireview` (input, prompt, schema, validate, derive, details),
  `internal/attempts` (material, submissions, push observer, detail), `internal/repos` and `internal/gitserver`
  (log endpoint), `internal/katas/katacheck`, `internal/mcpserver`, `internal/cli` (new `cmd_verify.go`,
  submit, review files), `internal/workspaces/core/skills`.
- **Migrations**: `00034_attempt_pushes.sql`, `00035_submission_verify.sql`.
- **API**: new optional request field, new response fields, no removals. Details version 2 and prompt version
  `review/2`; stored reviews of details version 1 stay readable (outcome derived from `satisfied`).
- **Frontend**: `frontend/projects/www/src/app/pages/attempt/platform-review.ts`, the attempt page, the
  questionnaire page, shared models.
- **Outside the repo**: none.
