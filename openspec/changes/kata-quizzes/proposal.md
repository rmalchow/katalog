## Why

A **questionnaire** (`questionnaires` capability) is a small form the learner answers in the browser at
`/q/<id>`: the agent posts questions (`single`, `multiple`, `text`, `scale`) to `POST /api/v1/questionnaires`, the
learner submits, the agent reads the answers. A questionnaire can be **linked** to an attempt
(`katalog questionnaire create quiz.yaml --attempt go-map-copies-1`) and is then listed under it. Today every
questionnaire is **informal**: the agent writes its questions on the spot, typically because the kata's teacher
instructions (`TEACHER.md`) say "before the learner fixes anything, ask them to predict what `go test` prints".

That leaves two problems the owner raised while looking at a platform review of a kata about Go map copies
(`bins/bins.go`; called `alice/go-map-copies` in the examples below):

1. **The kata cannot say which questions it wants, or when.** The prediction exists only as prose in
   `TEACHER.md`. Different agents ask different questions at different moments, and a kata check cannot see
   whether a check like "The prediction was written before the fix" refers to anything real.
2. **The answers end up in git.** To make the prediction visible to reviewers, the kata asked for it in a file
   (`ANSWERS.md`), and a workspace skill (MR !7) made the agent copy the questionnaire answers into that file and
   commit it before the fix. The owner has now decided against that: **answers never go into files or commits**;
   the platform reviewer reads kata-quiz answers directly and, of informal questionnaires, only their timing (change `review-evidence`).

This change gives katas **formal quizzes**: questionnaires defined in the kata repository, each with a stable id
and a moment when it is due, created for an attempt from the kata's own definition.

## What Changes

- **Manifest format version 2** (`kata-manifest`). Format version 1 is frozen by the spec ("a published format
  version never changes"), so new fields mean a new version. Version 2 = version 1 plus two optional fields:
  - `quizzes`: up to 10 entries `{id, file, when}`, for example
    `{id: prediction, file: quiz/prediction.yaml, when: before_work}`. `when` is one of `before_work` (right after
    the attempt starts, before any work), `before_submit` (before the first submission), `after_pass`.
  - `verify`: up to 5 shell commands whose output a reviewer may use as evidence. Only the field is defined here;
    running them is change `review-evidence`. Both fields share one format bump instead of two.
- **Quiz files** use exactly the YAML/JSON shape of `katalog questionnaire create <file>` (`title`, `intro`,
  `questions`, `expiresIn`), validated with the questionnaire rules by `katalog kata validate` and on every pushed
  version tag; errors name the quiz file, line and question.
- **Creating a quiz for an attempt**: `POST /api/v1/questionnaires` with `{"attempt": …, "quiz": "prediction"}`
  builds the questionnaire from the **server's copy** of the attempted version's quiz file. Idempotent while open
  (200 with the open one), refused once answered (409 `quiz_answered`). Questionnaires carry `quiz` on every read.
  CLI: `katalog questionnaire create --from-kata prediction`; MCP: `create_questionnaire` with `quiz`.
- **No scheduler**: the agent and the CLI create quizzes at their moments. `katalog start`/`resume` name due
  `before_work` quizzes, `katalog submit` warns about unanswered `before_submit` quizzes before the first
  submission (and submits anyway), and names `after_pass` quizzes after a pass. `katalog status` lists them.
- **Attempt detail** carries `quizzes` with each quiz's state for the attempt.
- **Visibility**: answers to **kata quizzes** become readable, read-only, by users who may write the kata (they do
  human reviews); answers to informal, agent-created questionnaires stay private to the learner. The questionnaire
  page of a kata quiz says so.
- **Quiz files are not hidden** from the attempt clone, exactly as `TEACHER.md` is not: quiz files hold no correct
  answers (the questionnaire format refuses `correct`), and expected answers belong in the teacher instructions.
- **Workspace skills**: `katalog-start`/`katalog-resume`/`katalog-submit` create due quizzes; `katalog-ask`,
  `katalog-start` and `katalog-submit` forbid writing answers into files or commits (this reverses MR !7);
  `katalog-create-kata` teaches authors to use `quiz/` and quiz ids in checks instead of `ANSWERS.md`.

## Split and dependencies

The owner's request is split into two changes, implemented in this order:

1. **`kata-quizzes`** (this change): manifest format version 2 (`quizzes`, `verify` field), quiz files, creating
   quizzes for attempts, visibility, CLI/MCP/web/skills. Independent of any other in-flight change.
2. **`review-evidence`**: the platform reviewer gets the push timeline, every questionnaire of the attempt (kata
   quizzes named `katalog:quiz/<id>`), run results from `verify`; a third check outcome "can't be verified"; kata
   checks learn `needs_verify` and quiz-based checks. **Depends on `kata-quizzes`** for the `quiz` id on
   questionnaires and for the `verify` field of format version 2.

Between the two, a kata check may still call a check that refers to a quiz "unjudgeable"; that is fixed by
`review-evidence`, which should follow directly.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `kata-manifest`: format version 2 with `quizzes` and `verify`; quiz file validation; schema v2.
- `questionnaires`: questionnaires from kata quizzes (`quiz`); kata writers read kata-quiz answers.
- `attempts`: `quizzes` in the attempt detail.
- `cli`: `questionnaire create --from-kata`; quiz hints in `start`, `resume`, `submit`, `status`.
- `mcp`: `create_questionnaire` with `quiz`; quizzes in `get_attempt`.
- `web-app`: kata-quiz notice and read-only view for writers; quizzes on the attempt page.
- `workspaces`: kata quiz guidance; no answers in files.

## Impact

- **Backend**: `internal/manifest` (version dispatch, `quizzes`, `verify`, `kata-manifest-v2.schema.json`,
  quiz-file validation using the questionnaire rules moved into a dependency-free package),
  `internal/questionnaires` (create from quiz, `quiz` column, read access for kata writers),
  `internal/attempts` (detail), `internal/cli`, `internal/mcpserver`, `internal/workspaces/core/skills`.
- **Migration**: `00033_kata_quizzes.sql` (`questionnaires.quiz_id`, a partial unique index for one open or
  submitted questionnaire per attempt and quiz).
- **API**: new optional request field `quiz`, response fields `quiz` and `quizzes`, schema URL
  `/api/v1/schemas/kata-manifest/v2.json`, error codes `unknown_quiz`, `quiz_answered`.
- **Frontend**: questionnaire page, attempt page.
- **Outside the repo**: none.
