## Why

Katalog runs two AI calls that judge a kata's *checks* by reading, never by running anything. A check is
one statement under an objective of a kata's manifest (`katalog.yaml`), referenced as
`<objective id>#<index>`, e.g. `useful-zero-value#3`.

- The **platform review** (`backend/internal/attempts/aireview`, prompt `review/4`) reads a learner's
  submitted repository and says, per check, whether the submission makes it true.
- The **kata check** (`backend/internal/katas/katacheck`, prompt `kata_check/4`) reads a kata before a
  version is published and reports *findings* for the author, of severity `info`, `advice` or `flag`. A
  `flag` in category `checkability` with the rule `unjudgeable_check` is a *quality flag*: it holds the
  version back from learners ("held for quality") until an admin releases it or the author fixes it.

The archived change `review-sees-files` taught `kata_check/4` what the platform reviewer sees (files,
diff, commit subject lines) and what it does not see (questionnaires, the chat with an agent, terminal
sessions, CI runs, external links, commit message bodies), and made every check that rests on unseen
evidence an `unjudgeable_check` flag. The same prompt, since `kata-check-quality-gate`, also lists
`"the tests pass"` as an example of a check that "cannot be decided" by reading code.

On production (www.ktlg.dev), re-importing 61 katas under `kata_check/4` held three versions for checks
like these:

| Kata | Check |
| --- | --- |
| `katalog/go-carrier-cried-wolf` | "`go vet ./...` reports nothing and `go test -race ./...` passes" |
| `katalog/java-virtual-threads` | "`mvn -q -B test` passes on repeated runs" |
| `katalog/k8s-probes-and-resources` | "`./check.sh` ends with ALL CHECKS PASSED on a k3d or kind cluster" |

while `katalog/go-dejava-zero-values`, whose check says its "tests … pass", got only `advice`. The model
was inconsistent because the prompt told it two contradictory things: "terminal sessions" and "CI runs"
are invisible (so: flag), but nothing said how the reviewer treats such claims.

The platform review in fact has a rule for exactly these claims, the **good-faith rule**
(`openspec/specs/platform-reviews/spec.md`, requirement "Claims only the learner can know"): the reviewer
takes the learner's word on what reading cannot show. A statement or pasted output in the submission
counts as true, a cached test result (`ok  example/zero  (cached)`) counts as a passing run, and without
any statement the check is judged by whether the code plausibly bears the claim out (it compiles, test
expectations are unchanged). So a learner *can* satisfy "`go test -race ./...` passes": by pasting the
output into a committed file, or simply by submitting code that plausibly passes. Holding such a kata
version is wrong: it blocks learners from a kata they can pass.

## What Changes

- **`kata_check/5`** (`backend/internal/katas/katacheck/prompt.go`):
  - The "What a platform reviewer sees" block gains a summary of the good-faith rule: the reviewer
    cannot run anything either, so it takes the learner's word on what commands ran and with which
    result; pasted output in a committed file counts as true, `(cached)` as a passing run, and without one
    it judges plausibility.
  - Under checkability, a check that claims a command, test, build, linter, script or cluster run ended
    with a given result is judgeable and **never a flag**. When it names no file for the output it is at
    most `advice`: recommend that the check name the committed file where the learner pastes the output
    (e.g. a quiz question whose answers arrive in `answers/<quiz>.yaml`), so the reviewer has concrete
    evidence. Only evidence that can never reach the reviewer (questionnaires, the chat, CI dashboards,
    external links, full commit messages) makes a check unjudgeable.
  - The old example `"the tests pass"` (and `"Runs in under 1 second"`) is removed from the list of
    checks that "cannot be decided" by reading code.
- **A cheap server guard** in the answer normalisation (`katacheck.NormalizeAnswer`): an
  `unjudgeable_check` flag whose message and recommendation speak of running something (tests, vet,
  build, run, output, `check.sh`, cluster, `mvn`, …) and name neither unseen evidence (questionnaire,
  chat, CI, pipeline, dashboard, link, commit message, …) nor a trait of the learner (enjoyed,
  understood, …) is stored as `advice` without the rule. No repair call.
- The prompt version goes into the kata check's input digest, so re-importing or re-checking the three
  held katas judges them again under `kata_check/5`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kata-checks`: "Kata check findings and outcome" (claims about running commands are judgeable and at
  most advice; the guard that downgrades a command-only `unjudgeable_check` flag).

## Impact

- `backend/internal/katas/katacheck/prompt.go` (text, `PromptVersion` `kata_check/5`),
  `validate.go` (guard), tests (`commandclaims_test.go`, `sees_test.go`).
- No migration, no API change, no web app change. Stored checks keep their prompt version and outcome;
  the three versions held on production stay held until they are re-checked (re-import or the admin
  re-check) or released by an admin.
