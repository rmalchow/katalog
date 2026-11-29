## Why

Two AI calls on Katalog judge a kata's checks by reading, and neither runs anything:

- the **platform review** (`backend/internal/attempts/aireview`): when a learner submits an attempt, a
  model reads the submission and says, per *check* (one statement under an objective of the kata's
  manifest, referenced as `<objective id>#<index>`, e.g. `useful-zero-value#3`), whether the submitted
  repository makes it true. The server derives the verdict (`passed` or `needs_work`) from those answers,
  and counts a check as satisfied only when the model cites *evidence*: a path of a file sent in full and
  line numbers that exist in it.
- the **kata check** (`backend/internal/katas/katacheck`): before a kata version is published, a model
  reads the kata and reports *findings* (problems for the author) of severity `info`, `advice` or `flag`.
  A `flag` holds the version back from learners until an admin releases it or the author fixes it.

A real incident on www.ktlg.dev, before `questionnaires-in-git` landed (the platform reviewer then ran the
prompt `review/2`, the kata check `kata_check/2`):

- Kata `katalog/go-dejava-zero-values` v2.0.0 had checks such as `useful-zero-value#3` and
  `no-ceremony#3` that were to be "answered in the attempt's questionnaires (or the commit messages without
  one)". A *questionnaire* is the quiz the learner's coding agent sends at a set moment (before work,
  after work); in those days its answers lived only on the server.
- The pre-publish kata check said these checks "can be judged from the submitted answers and commit
  messages". False: the platform review never saw questionnaires, and `review/2` did not see commit
  messages either.
- The platform review of a learner's submission came back `needs_work` and told the learner: "Put those in
  the questionnaires or the commit messages so they can be reviewed." Also false: the reviewer could see
  neither. A learner following that advice would resubmit in a loop and never pass.

`questionnaires-in-git` (on main, prompts `review/3` and `kata_check/3`) fixed half of it: a quiz's
answers are now committed to the attempt as `answers/<quiz>.yaml`, and the review input gained the
commit list from the version to the submission. The owner's decision stands: **answers belong in the
repository**. But neither prompt says what the reviewer does *not* see, so both models can still invent
the same wrong advice: a learner may still be told to "answer in the questionnaire", and a kata can still
be published with a check only a chat transcript could satisfy.

## What Changes

- **The platform reviewer is told exactly what it sees** (`review/4`): the repository files of the
  submission (changed ones in full, others while they fit), the diff against the version, the commit list
  (short id, author time, **subject line only**, changed paths), the learner instructions, the teacher
  notes and the previous review. It is told what it does not see: questionnaires, the learner's chat with
  an agent, terminal sessions, CI runs, the rest of a commit message, and anything outside the repository
  and the commit list. The commit-list heading in the input says "subject lines only" too.
- **Hints and the summary ask only for what the learner can put into the repository**: a change to a
  file, the kata's answer files (`answers/<quiz>.yaml`), or command output pasted into the file a quiz or
  check names. Never "the questionnaire", "the commit message" or "the chat".
- **A cheap server guard** in the answer normalisation: a hint that mentions a questionnaire without
  naming a file under `answers/` is dropped, and so is such a sentence of the summary. No repair call.
- **The kata check knows what the reviewer will see** (`kata_check/4`) and reports every check that
  depends on evidence the reviewer cannot see:
  - only invisible evidence can satisfy it ("answered in the questionnaire", "explained in the commit
    message", "shown in the chat"): the existing quality flag `unjudgeable_check` (severity `flag`), since
    no learner can pass it;
  - it names invisible evidence beside a committed file ("in `answers/reflection.yaml` or the
    questionnaire"): severity `advice`;
  - a `formatVersion: 1` kata whose checks rely on a file the learner fills in by hand (`ANSWERS.md`):
    severity `advice`, recommending quizzes (`formatVersion: 2`), whose answers arrive in
    `answers/<quiz>.yaml` with their commit.
  The kata check input's metadata now carries the manifest's format version, and the note after the
  quizzes says the commit list carries subject lines only.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `platform-reviews`: "Platform review input" (what the model is told it sees and does not see);
  "Platform review output" (hints and summary only ask for repository content; the questionnaire guard).
- `kata-checks`: "Kata check findings and outcome" (findings for checks resting on evidence the platform
  review cannot see; advice for hand-filled answer files in `formatVersion: 1` katas).

## Impact

- `backend/internal/attempts/aireview/prompt.go`, `input.go` (heading), `validate.go` (guard), tests.
- `backend/internal/katas/katacheck/prompt.go`, `input.go` (format version, quizzes note), tests.
- Both prompt versions go into the input digests, so an unchanged submission or kata is judged again under
  the new prompts instead of reusing an older answer.
- No migration, no API change, no web app change. Existing reviews and checks keep their stored prompt
  version.
