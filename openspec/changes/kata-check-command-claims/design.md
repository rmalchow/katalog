## Context

Terms used below:

- **Kata check**: the AI call that reads a kata version before it is published
  (`backend/internal/katas/katacheck`). It answers with JSON findings; the server normalises the answer
  (`NormalizeAnswer` in `validate.go`: trims, shortens, fixes what it can without asking the model
  again), then derives the outcome (`Derive` in `derive.go`): `flagged` when any finding has severity
  `flag`, else `advice`, else `ok`. A `flagged` version is *held*: learners do not get it until an admin
  releases it or the author publishes a fixed version. The *hold reason* is `safety` or `quality`.
- **Quality flag**: one of three rules (`contradiction`, `unreachable_objective`, `unjudgeable_check`)
  that make a kata "not achievable" and therefore hold it for `quality`. This change is only about
  `unjudgeable_check` (category `checkability`).
- **Platform review**: the AI call that judges a learner's submission per check
  (`backend/internal/attempts/aireview`). It must cite a file and line numbers for every check it counts
  as satisfied.
- **Good-faith rule**: the platform review requirement "Claims only the learner can know"
  (`openspec/specs/platform-reviews/spec.md`). Reading cannot show that a command ran, so the reviewer
  takes the learner's word: a statement or pasted output in the submission counts as true, a cached test
  result as a passing run; without a statement, the check is judged by whether the code plausibly bears
  the claim out, and it is failed only when the material contradicts it or nothing speaks for it.

The production incident: under `kata_check/4` three of 61 re-imported katas were held for checks that
claim a command result (see `proposal.md`), while another kata with the same kind of check got only
`advice`. The prompt was ambiguous in two places:

1. Since `kata_check/2` the checkability paragraph said: `"Runs in under 1 second", "the tests pass" or
   "the code is clean" cannot be decided that way.` A model reading that literally flags every
   "tests pass" check.
2. Since `kata_check/4` the "What a platform reviewer sees" block lists "terminal sessions, CI runs" as
   invisible, and the checkability rule says a check satisfiable only by invisible evidence is
   `unjudgeable_check`. A model can reason "test output lives in a terminal session → invisible → flag".

Neither paragraph mentioned the good-faith rule, so the kata check had no way of knowing that the
reviewer *does* accept such checks.

## Goals / Non-Goals

**Goals**

- A check claiming a command result never holds a version.
- Such a check still gets useful advice: name the committed file the output goes in.
- Checks resting on evidence that can never reach the reviewer (questionnaires, chat, CI dashboards,
  external links, commit message bodies) stay `unjudgeable_check` flags, as `review-sees-files` decided.
- Consistency across katas: the same kind of check gets the same severity.

**Non-Goals**

- Changing the platform review or its good-faith rule.
- Releasing the three versions already held on production: an admin re-check or a re-import under
  `kata_check/5` does that (the prompt version is part of the input digest, so the cached answer is not
  reused).
- A new rule name or a new finding category.

## Decisions

### 1. The prompt states the good-faith rule and the command-claim rule explicitly (`kata_check/5`)

The model can only be consistent when the prompt says, in one place, which side of the line a
command claim falls on. Three edits to `System` in `prompt.go`:

**a) The reviewer block gains the good-faith summary**, right after the list of what it does not see:

> It cannot run anything either, so it takes the learner's word on what only the learner can know: that a
> command ran and with which result. A statement or pasted output in a committed file counts as true, a
> cached test result ("(cached)") as a passing run; without one, it judges whether the code plausibly
> bears the claim out (compiles, test expectations unchanged).

**b) The checkability bullet gains the rule**, with the production check texts as examples:

> A check that claims a command ran with a given result ("go test -race ./... passes", "go vet reports
> nothing", "mvn -q -B test passes on repeated runs", "./check.sh prints ALL CHECKS PASSED on a kind
> cluster", "the linter is clean") is judgeable under that good-faith rule and is never a flag, not even
> when no file for the output is named. Report it at most as "advice" when it names no file: recommend
> that the check name the committed file where the learner pastes the output, e.g. a quiz question whose
> answers arrive in answers/<quiz>.yaml, so the reviewer has concrete evidence. Only evidence that can
> never reach the reviewer (questionnaires, the chat, CI dashboards, links outside the repository, full
> commit messages) makes a check unjudgeable.

**c) The `unjudgeable_check` definition gains a negative**: `Never for a claim that a command, test,
build, linter or script ran with a given result.` And the old example `"Runs in under 1 second", "the
tests pass"` is dropped from the "cannot be decided that way" sentence, which now reads `"The code is
clean" or "the learner enjoyed it" cannot be decided that way.`

Worked example, `katalog/go-carrier-cried-wolf` under `kata_check/5`. The check
"`go vet ./...` reports nothing and `go test -race ./...` passes" names no file for the output, so the
expected finding is:

```
category checkability, severity advice, kind null, ref <objective>#<index>
message: The reviewer cannot run go vet or the race tests; it will judge this check on the learner's word or the code's plausibility.
recommendation: Add a quiz question "Paste the output of go vet ./... and go test -race ./..." and let the check name answers/verify.yaml.
```

Outcome `advice`, no hold. A learner who pastes `ok  example/carrier  1.204s` into
`answers/verify.yaml` gives the reviewer a line to cite; a learner who pastes nothing is still judged on
whether the code plausibly passes.

And the questionnaire case from `review-sees-files` is unchanged: "The learner explains why, answered in
the attempt's questionnaires" still yields `unjudgeable_check`, severity `flag`, hold reason `quality`,
because the explanation itself never reaches the reviewer and the good-faith rule covers only *that a
command ran*, not content the learner wrote somewhere else.

*Why "CI dashboards" stay invisible while "tests pass" is fine:* "the CI pipeline is green" points at a
specific external artefact as the evidence; a learner cannot paste "the dashboard" into a file, and a
platform review taking the word for an external system's state is not what the good-faith rule was
written for. Checks of the form "the tests pass" are about the learner's own run, which is exactly
what the rule covers. The CI case stays a flag, as `review-sees-files` decided.

*Why "terminal sessions" stays in the "does not see" list:* it is still true that the reviewer does not
see a terminal session. The new paragraph says what follows for command claims; repeating the list
without "terminal" would have hidden that fact from the model, which also uses it to steer
recommendations away from "show it in the terminal".

*Rejected: advice only when the check names no file, and `info` otherwise.* A check that already names
the file ("`answers/verify.yaml` holds the output of `go test ./...`") needs no finding at all; the
prompt's "never report what needs no change" covers that. So "at most advice" is the whole rule.

*Rejected: a new rule (`command_claim`) on the advice.* Rules exist only on quality flags; an advice
needs no rule for the web app or for the outcome.

### 2. A cheap server guard downgrades command-only `unjudgeable_check` flags

The prompt makes the model consistent most of the time, but the incident came from the model drifting
between two readings, and a wrong flag is costly (a held version, an admin round trip). A wrong advice
is cheap (the author reads a remark). So a deterministic guard in `NormalizeAnswer` catches the drift:

```go
if commandClaimFlag(f) {
    f.Severity, f.Kind = SeverityAdvice, nil
}
```

`commandClaimFlag` is true when the finding is category `checkability`, severity `flag`, kind
`unjudgeable_check`, and its message plus recommendation:

- match a *command word*: `test`, `tests`, `vet`, `lint`/`linter`, `build`, `compile`, `run`/`ran`,
  `execute`, `command`, `output`, `pass`/`passes`, `check.sh`, `cluster`, `kubectl`, `k3d`, `mvn`/`maven`,
  `gradle`, `pytest`, `npm`, `cargo`; and
- match no *invisible word*: `questionnaire`, `chat`, `conversation`, `commit message`, `message body`,
  `CI`, `pipeline`, `dashboard`, `link`, `URL`, `screenshot`, and no *learner-trait word*: `enjoy`,
  `understand`/`understood`, `feel`/`felt`, `learned`, `opinion`, `interview`, `survey`.

Rows from the tests (`commandclaims_test.go`):

| Message (abridged) | Result |
| --- | --- |
| The reviewer cannot run `go vet ./...` or `go test -race ./...`, so it cannot tell whether they pass. | advice, no rule |
| Whether `mvn -q -B test` passes on repeated runs cannot be judged by reading code. | advice, no rule |
| ./check.sh ending with ALL CHECKS PASSED on a k3d or kind cluster needs a live cluster. | advice, no rule |
| The explanation exists only in the questionnaire, which the reviewer does not see. | flag kept |
| The CI pipeline being green cannot be seen by the reviewer. | flag kept |
| … the commit message explaining the test cannot be read. | flag kept |
| Whether the learner understood why the test fails cannot be judged from code. | flag kept |
| Enjoyment cannot be judged from code. | flag kept |

**Risk of false downgrades, and why it is acceptable.** The guard reads the model's *message*, not the
check text (the normaliser runs before `Derive` and has no access to the kata input; the check texts are
not part of `Input` either). A genuinely unjudgeable check could be downgraded when the model explains
it with command words only, e.g. a check "The learner ran the tests with curiosity" explained as "the
reviewer cannot see how the tests were run". The invisible and learner-trait words catch the common
cases (questionnaires, chat, CI, commit messages, understanding, enjoyment), and the remaining miss
costs an `advice` instead of a hold: the author still sees the finding, the kata is merely published.
The opposite error, which this guard removes, held real katas on production. The guard only ever
lowers severity; it never creates a flag.

*Rejected: no guard, prompt only.* The incident itself showed the model splitting the same kind of
check between flag and advice; the prompt fix makes that rarer, not impossible, and the guard costs a
regular expression.

*Rejected: guard on the check text.* It would be more precise, but needs the check texts carried into
the normaliser (today it is the provider's `Normalize` hook on raw bytes) or into `Derive` via `Input`.
The message-based guard catches the incident's cases without plumbing; it can move to the check text
if false downgrades show up.

*Rejected: dropping such a finding entirely.* The advice ("name the file for the output") is useful;
only the severity was wrong.

### 3. Prompt version `kata_check/5`

The system text changed, so `PromptVersion` changes; it goes into the input digest and into every
`kata_checks` row. Stored checks keep `kata_check/4`; the next check of the same kata runs fresh.

## Risks / Trade-offs

- **False downgrades** by the guard (Decision 2): a rare unjudgeable check is published with advice
  instead of held. Accepted; the guard can tighten to the check text later.
- **Model still flags** a command claim with a message containing an invisible word ("CI run" when the
  check says "tests pass"): the version is held as before. The prompt names that exact distinction, so
  this should be rare; an admin release remains the fallback.

## Migration Plan

None. Deploy; re-check or re-import the three held katas (`katalog/go-carrier-cried-wolf`,
`katalog/java-virtual-threads`, `katalog/k8s-probes-and-resources`), or release them as admin.
