## Context

### What exists today

- **Questionnaires** (`openspec/specs/questionnaires/spec.md`, code in `backend/internal/questionnaires/`): an
  agent posts a body like the one below to `POST /api/v1/questionnaires` (or runs
  `katalog questionnaire create quiz.yaml`, which sends the same thing as JSON). `ParseCreate` in
  `questionnaires/validate.go` checks it (title 1–200 characters, 1–30 questions, question types `single`,
  `multiple`, `text`, `scale`, unknown fields such as `correct` refused). The learner answers at `/q/<id>`; the
  agent reads the answers only after the learner submits. Only the owner can read a questionnaire; an `attempt`
  link lists it under that attempt and "SHALL NOT give anyone else access".

  ```yaml
  title: Before you fix anything
  intro: Read `bins/bins.go` and `bins/bins_test.go`, but do not change them yet.
  questions:
    - id: output
      type: text
      multiline: true
      prompt: What will `go test ./...` print, and why?
      required: true
    - id: confidence
      type: scale
      min: 1
      max: 5
      prompt: How sure are you?
  ```

- **Teacher instructions**: `instructions.teacher.file: TEACHER.md` in `katalog.yaml`. The file is an ordinary file
  of the kata repository: it is in every attempt clone (an attempt's `main` points at the version commit with its
  history), it is browsable on the kata's Files tab, and `GET …/versions/{v}` returns it. "There SHALL be no spoiler
  protection" (`attempts` spec, "Attempt detail"). The only "hiding" is guidance: the agent reads it and does not
  show it to the learner.
- **Manifest format policy** (`kata-manifest` spec, "Format version", and the archived design of
  `kata-manifest`, Decision 9): strict decoding rejects unknown fields, so even an optional field breaks older
  tools. Therefore "a published format version never changes"; every addition is a new format version, and the
  package then supports both. Version 1 manifests are never migrated.
- **The skill workaround** (MR !7): when a kata wants a prediction in a file, the agent copies the questionnaire
  answers into `ANSWERS.md` and commits it before the fix, so that the reviewer can see it in git.

### What the owner decided (2026-11-29)

1. Answers are **not** committed into files (no `ANSWERS.md` copies). They go into the review directly: the
   platform reviewer reads every questionnaire of the attempt (change `review-evidence`): kata quizzes in full,
   informal ones only as title, submission time and answered question ids (owner, later the same day).
2. A kata may have several questionnaires, from two sources: **informal** (the agent creates them, e.g. because the
   teacher notes ask) and **formal** (defined in the kata, e.g. `quiz/` files in the shape of
   `katalog questionnaire create`).
3. Formal quizzes have a moment when they are due, kept minimal: before work, before submitting, after the pass. The
   agent or CLI creates them then; **no server-side scheduler** at first.
4. A kata author doing a human review sees the answers to the kata's formal quizzes, never to informal ones.

## Goals / Non-Goals

**Goals:**

- A kata declares its quizzes with a stable id and a stage, in the manifest, validated like the rest of the kata.
- A quiz is created for an attempt from the version the learner attempts, not from whatever the clone contains.
- Checks can name a quiz by id ("the `prediction` quiz was submitted before …"), so `review-evidence` can verify
  them from server records.
- Kata writers can read formal quiz answers for their human reviews.
- Skills stop writing answers into files.

**Non-Goals:**

- Correct answers, scoring or grading of quizzes (the questionnaire capability "SHALL NOT store or evaluate correct
  answers"; that stays).
- Enforcing that a quiz is answered (no blocking of start or submit, no server scheduler, no reminders).
- Hiding quiz files from the learner.
- Feeding questionnaires to the platform reviewer and judging order: that is `review-evidence`.

## Decisions

### 1. Quizzes are declared in the manifest, which needs format version 2

The manifest names each quiz:

```yaml
# katalog.yaml of alice/go-map-copies
formatVersion: 2
title: Copying maps safely
# … identity, classification, instructions as in version 1 …
quizzes:
  - id: prediction
    file: quiz/prediction.yaml
    when: before_work
  - id: reflection
    file: quiz/reflection.yaml
    when: after_pass
verify:
  - go vet ./...
  - gofmt -l .
  - go test ./...
objectives:
  - id: predict
    title: Predict before you fix
    checks:
      - The `prediction` quiz was submitted before the first push that changes `bins/bins.go`.
  - id: fix
    title: Copies do not share state
    checks:
      - "`Bins.Clone` returns a map that shares no entries with the original."
      - "`go vet ./...` reports nothing and `go test ./...` passes with the original test expectations unchanged."
```

- `id` follows the questionnaire id pattern `^[a-z0-9-]{1,40}$`, unique in the manifest. It is the stable handle:
  checks, the API (`"quiz": "prediction"`), the reviewer's source name `katalog:quiz/prediction` and the attempt
  detail all use it. Like an objective id, it identifies the quiz across versions.
- `file` follows the instruction-file rules already in the validator (inside the repository, regular file, not a
  symlink, not the manifest, UTF-8, size limit). `quiz/` is the recommended folder, not a requirement.
- `when` is one of three stages (Decision 4).
- At most 10 quizzes per kata, enough for a multi-step kata, small enough to keep the attempt page readable.

**Format version 2 = version 1 + `quizzes` + `verify`.** Adding `quizzes` to version 1 would break the spec's own
rule (an older `katalog kata validate` would report `quizzes: unknown field`). `verify` is the other field the
owner's request needs (change `review-evidence` runs it); putting both in one bump avoids a version 3 a week later.
The package then dispatches on `formatVersion` for the first time: one decode target per version (`Manifest` gets the
two new fields, and validation of version 1 rejects them as unknown, which the strict decoder already does if the
version-1 rule set simply does not list them). `examples/katas/go-worker-pool` stays version 1 and keeps passing.

*Rejected: quizzes by convention* (every `quiz/*.yaml` is a quiz). No stage, no explicit id, and a version-1 kata
that happens to have a `quiz/` folder would silently change meaning, which is a format change by the back door.
*Rejected: the stage inside the quiz file.* The quiz file is meant to be exactly a `katalog questionnaire create`
body, so an author can try it with `katalog questionnaire create quiz/prediction.yaml`; extra keys would make that
fail (`ParseCreate` refuses unknown fields). *Rejected: a separate version 3 for `verify`.* Two bumps for one owner
request, with no consumer in between.

### 2. Quiz files are questionnaire creation bodies, validated by the same code

A quiz file is YAML (`.yaml`, `.yml`) or JSON (`.json`), decoded with the manifest's strict decoder (no anchors,
no duplicate keys) and then checked by the questionnaire rules. Link fields (`attempt`, `kata`) are refused: the
link is made when the quiz is created.

`ParseCreate` lives in `internal/questionnaires`, which imports `internal/katas` (for kata links), which imports
`internal/manifest`. The manifest package cannot import `questionnaires` without a cycle, so the parsing half
(`CreateRequest`, `Question`, `ParseCreate` and its helpers, no database) moves into a leaf package
`internal/questionnaires/form`, imported by both. Behaviour of `POST /api/v1/questionnaires` does not change.

`ParseCreate` stops at the first problem. The manifest reports every error, but within one quiz file the first is
enough: an author fixes it and re-validates. The error is reported at the manifest path, naming the quiz file and,
where the YAML node can be found, its line:

```
katalog.yaml:14: quizzes[0].file: quiz/prediction.yaml:9: questions[1]: a scale spans 2 to 11 steps
```

Validation runs everywhere manifests are validated today: `katalog kata validate`, the pre-receive check of a
pushed version tag (`katas` spec, "Version tags"), and the kata check's own manifest load.

### 3. The server builds the questionnaire from the version, not from the clone

At indexing (`katas` sync, where `LearnerInstructions` and `TeacherInstructions` are resolved today) the quiz files
are parsed and stored on the version row as a new jsonb column `kata_versions.quizzes`: id → parsed creation body.
Creating a quiz for an attempt then needs no git read:

```
POST /api/v1/questionnaires
{"attempt": "0b6f2c1e-…", "quiz": "prediction"}

201 {"id": "9a3f0c…", "url": "https://www.katalog.acmealias.org/q/9a3f0c…", "status": "open",
     "title": "Before you fix anything", "quiz": "prediction", "attempt": "0b6f2c1e-…", …}
```

- The body must not carry `title`, `intro`, `questions` or `expiresIn` (400 `bad_request`): mixing would make "the
  `prediction` quiz" mean different questions for different learners. `expiresIn` comes from the file or the
  default `24h`.
- Why not read the clone: the learner (or the agent) can edit `quiz/prediction.yaml` in the attempt and push it. A
  quiz must be the author's questions, the same for every learner of the version, or checks about it mean nothing.
- **One live questionnaire per attempt and quiz.** While one is open, the same request answers 200 with it: agents
  retry, and the skill can say "create it" without first listing. Once one is submitted, a new request is refused
  with 409 `quiz_answered`: the first answer is the evidence ("predicted before the fix"), and a second answer
  later would muddy it. A declined, cancelled or expired one does not block a new one. Enforced by a partial
  unique index on `(attempt_id, quiz_id) WHERE status IN ('open','submitted')` in `00033_kata_quizzes.sql`.
- Every read carries `quiz` (`null` for informal questionnaires), so clients and the reviewer can tell the two kinds
  apart.

*Rejected: creating all quizzes automatically when the attempt starts.* Questionnaires expire (default 24 h, at most
7 days) and a user may have at most 20 open ones; an `after_pass` quiz created at start would expire long before
the pass, and a learner with a few attempts would hit the limit. *Rejected: a separate "quiz" resource with its own
endpoints.* Everything a quiz needs (page, drafts, submit, wait, events, retention) already exists for
questionnaires; a `quiz` field reuses all of it.

### 4. Three stages, created by the agent or CLI at the right moment

| `when` | Moment | Who creates it | Typical use |
|---|---|---|---|
| `before_work` | right after the attempt starts, before any work | `katalog-start` / `katalog-resume` skills; `katalog start` and `katalog resume` print the command | prediction, prior knowledge |
| `before_submit` | before the attempt's first submission | `katalog-submit` skill; `katalog submit` warns when unanswered | explain your fix in your own words |
| `after_pass` | after the attempt passed | `katalog-submit` / `katalog-review` skills after a passing review; `katalog submit` prints the command | reflection |

There is no scheduler and nothing blocks: a learner may decline, and `katalog submit` submits regardless after its
warning. Whether a quiz was answered in time is **evidence**, judged by the reviewer against the push timeline
(`review-evidence`), not a gate. `before_submit` means the first submission only; resubmissions do not ask again,
because the quiz is "answered" once (Decision 3).

The owner's wording was "before start". An attempt has to exist before a questionnaire can be linked to it, so the
stage is named for what it protects: answered **before work**. The skill creates it right after
`katalog start`, before the agent shows any task code.

*Rejected: more stages* (after each submission, on a timer, at a given objective). Each needs either a scheduler or
a rule about which submission counts; the owner asked to keep it minimal.

### 5. Kata writers read kata-quiz answers; informal answers stay private

| Reader | Informal questionnaire (agent-created) | Kata quiz questionnaire |
|---|---|---|
| the learner | everything, drafts too | everything, drafts too |
| a user who may write the kata | 404 `not_found` | read-only; answers once submitted; no drafts, no count |
| anyone else, admins included | 404 | 404 |
| the platform reviewer (`review-evidence`) | title, submission time, answered question ids; never prompts or answers | answers, once submitted |

Rationale: a kata quiz is part of the kata's teaching design. The author wrote the questions, and a human reviewer
judging "predicted before the fix" needs the prediction. Informal questionnaires are whatever the agent and learner
talked about, sometimes personal ("I mostly write Python", "I find this hard"); they stay as private as today. The
questionnaire page says which kind it is before the learner answers: a kata quiz shows "These questions come from
`alice/go-map-copies`; its writers can read your answers once you submit" instead of the agent notice.

Writers see no drafts, for the same reason tokens don't (`questionnaires` spec, "Answers withheld from tokens until
submitted"): a draft is not an answer yet.

*Rejected: kata writers see every linked questionnaire.* That turns every chat-style check-in into something the
author reads. *Rejected: writers see nothing, only the platform reviewer.* Then a human review, which outranks the
platform review, has less evidence than the AI. *Rejected: a per-questionnaire share toggle.* More UI and a choice the
learner must make under time pressure; the kind of questionnaire already says who wrote the questions and why.

### 6. Quiz files are not hidden from the clone

The owner asked whether quiz files should be hidden from the attempt clone, like teacher instructions. Teacher
instructions are **not** hidden either (see Context): they are in the clone and on the Files tab, and only guidance
keeps the agent from showing them. Quiz files follow the same model:

- A quiz file holds **no answers**: the questionnaire format refuses `correct`, and the API stores no correct answer.
  The expected answer ("the test fails because `Clone` copies the map header, not the entries") goes in `TEACHER.md`,
  where it already belongs.
- The learner's **answers** are never in any repository (questionnaire spec, "Questionnaire links": "answers SHALL
  NOT be written into any repository"); this change makes the skills obey that too.
- The skills tell the agent not to show a quiz's questions before it is due. A learner who reads
  `quiz/reflection.yaml` early sees reflection questions, which costs nothing.

*Rejected: stripping quiz files from the attempt repository.* An attempt's `main` is the version commit with its
history (`attempts` spec, "Starting an attempt"); removing a file means a rewritten commit, a different tree than the
version, a different `VersionCommit` for the reviewer's diff, and the files are on the public Files tab anyway.

### 7. Attempt detail, CLI and MCP

`GET /api/v1/attempts/{id}` gains `quizzes`:

```json
"quizzes": [
  {"id": "prediction", "title": "Before you fix anything", "when": "before_work",
   "questionnaire": {"id": "9a3f0c…", "status": "submitted", "submittedAt": "2026-11-29T10:01:12Z"}},
  {"id": "reflection", "title": "Looking back", "when": "after_pass", "questionnaire": null}
]
```

The questionnaire's `id` is given only to the learner and kata writers (the two who can open it); others see the
status, which says no more than "the learner answered". An open or submitted questionnaire is preferred over an ended
one when there are several.

CLI: `katalog questionnaire create --from-kata prediction` (attempt from `--attempt` or the clone; no file);
`katalog start`/`resume` print `katalog questionnaire create --from-kata prediction` for each unanswered
`before_work` quiz; `katalog submit` warns before the first submission; `katalog status` lists quizzes. MCP:
`create_questionnaire` accepts `quiz` with `attempt`; `get_attempt` returns the API's object, which now includes
`quizzes`.

### 8. Skills: no answers in files, quizzes at their moments

- `katalog-ask`: already says "never write a file such as `answers.md` for the learner to fill in". It adds: never
  copy submitted answers into a file or commit; the platform reviewer reads kata-quiz answers itself and sees only
  the timing of informal questionnaires, so an answer meant as evidence belongs in a kata quiz. This reverses
  the MR !7 instruction.
- `katalog-start` / `katalog-resume`: after starting, create every `before_work` quiz without a questionnaire and
  wait for it before showing task code.
- `katalog-submit`: before the first submission create `before_submit` quizzes; after a pass create `after_pass`
  quizzes.
- `katalog-create-kata`: define questions due at a moment as `quizzes` under `quiz/`; refer to them by id in checks;
  keep expected answers in `TEACHER.md`; never ask for answers in a file like `ANSWERS.md`.

## Risks / Trade-offs

- [Old CLIs reject format version 2 manifests with "unsupported format version 2"] → Intended by the format policy;
  the message names the cause. The install script updates the CLI.
- [A kata check (until `review-evidence` lands) may call a quiz-order check unjudgeable and hold the version] →
  Implement `review-evidence` right after this change; until then authors can keep such checks out of published
  versions or an admin releases the version.
- [Learner declines the `before_work` quiz, then answers it after the fix] → A declined questionnaire does not block a
  new one, and the timeline (`review-evidence`) shows the late submission: the order check fails on evidence, which
  is the honest result.
- [`quiz_answered` prevents correcting a typo in an answer] → Deliberate: the first answer is the evidence. The
  learner can explain in chat or in a later informal questionnaire.
- [Kata writers can read answers learners may consider private] → Shown on the questionnaire page before
  submitting; only kata-quiz questionnaires, only once submitted.

## Migration Plan

- `00033_kata_quizzes.sql`: `questionnaires.quiz_id text NULL`, partial unique index on
  `(attempt_id, quiz_id) WHERE quiz_id IS NOT NULL AND status IN ('open','submitted')`; `kata_versions.quizzes jsonb
  NOT NULL DEFAULT '{}'`.
- Existing versions are format version 1 and have no quizzes; nothing is backfilled. Existing questionnaires have
  `quiz` `null`.
- Workspaces generated before the new templates are reported `outdated` as usual.
- Rollback: the columns are additive; an older api ignores them, but would reject format version 2 tags at push.

## Settled decisions

Confirmed by the owner on 2026-11-29:

- Format version 2 carries both `quizzes` and `verify` in this change (Decision 1); `review-evidence` runs `verify`.
- Kata writers read kata-quiz answers, read-only and once submitted, and the questionnaire page tells the learner
  before answering (Decision 5).
- `review-evidence` is implemented directly after this change (see Risks).
- `katalog submit` warns about an unanswered `before_submit` quiz and does not refuse (Decision 4: no gates).
- `katalog kata init` keeps scaffolding format version 1; a version 2 scaffold is a follow-up once a real kata has
  used it.
