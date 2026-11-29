## Why

A **questionnaire** (`questionnaires` capability, code in `backend/internal/questionnaires/`) is a small form a
learner answers in the browser at `/q/<id>`. The learner's coding agent (Claude Code, Codex, opencode, …, running
on the learner's machine in their **workspace**, the private repository Katalog generates for them with
`AGENTS.md` and skills) posts questions of four types (`single`, `multiple`, `text`, `scale`) to
`POST /api/v1/questionnaires`, the learner submits, and the agent reads the answers with
`katalog questionnaire wait <id>` or the MCP tool `wait_for_questionnaire`. Today the answers live **only in the
database**, and a submitted questionnaire is kept there until the learner deletes it.

That has two problems the owner raised:

1. **A kata cannot carry its own questions.** A **kata** is a lesson: a git repository with a manifest
   `katalog.yaml` (title, objectives, each objective a list of **checks**: plain sentences a reviewer judges) plus
   starter files and teacher notes (`TEACHER.md`, read by the agent, not shown to the learner). When a kata wants
   the learner to predict something before fixing it, the only place to say so is prose in `TEACHER.md`, and the
   only place a reviewer could see the prediction is a file the learner fills in by hand. The platform kata
   `katalog/go-dejava-zero-values` v1.0.0 does exactly that with `ANSWERS.md`. The owner, in his words: quizzes
   "BELONG with the code (I submit a full package, with everything), the web UI is just a nicer way to present
   them and write the answers. Markdown is annoying because a.) if I am entering my answers, I am typically in the
   EDITOR, which usually does NOT show the rendered markdown, and b.) the options for multiple choice etc. are way
   less intuitive."
2. **The agent's own questions vanish.** A self-assessment ("how sure are you about Go maps?"), a prerequisite
   check or a find-a-kata quiz is answered once and then sits in the database, where nothing uses it again. The
   owner: "agent's ad-hoc questions and their answers become part of the workspace (private) and track my progress
   on the topic over time. This is only used by the client side agent, but committed as well."

The owner then settled how answers reach git (2026-11-29): "When I start an attempt, quizzes get copied into
./answers as empty files. I think the local agent should send the quiz, receive the results back and update the
files. This matches how ad-hoc quizzes work, and the agent cannot forget to pull and run into conflicts." So the
**server never writes answers into any repository**; the learner's own machine does, as ordinary commits.

## What Changes

- **Kata quizzes in the kata repository** (`kata-manifest`). A new manifest **format version 2** (version 1 is
  frozen by the spec: a published format version never changes meaning) adds an optional list
  `quizzes: [{id, file, when}]`, for example `{id: prediction, file: quizzes/prediction.yaml, when: before_work}`.
  A **quiz file** is a questionnaire in exactly the shape `katalog questionnaire create <file>` already accepts
  (`title`, `intro`, `questions`), validated by the same questionnaire rules, by `katalog kata validate` and when a
  version tag is pushed. `when` is `before_work`, `before_submit` or `after_pass`. A kata version may not contain
  an `answers/` folder; that folder belongs to the learner.
- **Answer files** (`kata-manifest`, a new requirement defining their format): `answers/<quiz id>.yaml`, a
  readable YAML file holding the quiz's questions, each with an `answer:` field, plus the kata, version, the
  questionnaire that collected the answers and when they were submitted. Option labels stay next to option ids, so
  the file is easy to fill in an editor that shows no rendered Markdown.
- **The CLI copies quizzes into the attempt** (`cli`). `katalog start` and `katalog resume` write
  `answers/<quiz id>.yaml` with empty answers for every quiz of the attempted version that has no file yet, and
  commit them as one commit of the learner's. Nothing is overwritten.
- **Sending a quiz** (`questionnaires`, `cli`, `mcp`). `katalog questionnaire create --from answers/prediction.yaml`
  (in the attempt clone) creates a questionnaire with `{"attempt": …, "quiz": "prediction"}`: the api builds it
  from **its own copy of the attempted version's quiz**, not from the file, so the learner sees the author's
  questions. The api stores parsed quizzes per kata version at indexing (`katas`). MCP `create_questionnaire`
  accepts `quiz`.
- **Writing the answers back** (`cli`). When the questionnaire is submitted, `questionnaire create --from … --wait`
  or `questionnaire wait --from answers/prediction.yaml` writes the answers into the file and commits **only that
  file** at once, message `Answer quiz prediction`. That commit's place in the history, before the fix, is what shows
  "prediction before the fix". `--no-commit` leaves the commit to the caller.
- **Ad-hoc questionnaires go to the workspace journal** (`cli`, `workspaces`). With `--journal`, the CLI writes a
  submitted questionnaire with its questions and answers to `journal/<date>-<id>-<slug>.yaml` of the workspace
  clone it runs in, and commits it there. Topics can be tagged (`--topic go-maps`), so the agent can find earlier
  entries about a topic. Only the learner's own agent reads the journal; the workspace stays private.
- **Editor fallback** (`cli`, `attempts`, `web-app`). The learner may fill `answers/<quiz>.yaml` by hand.
  `katalog status` and `katalog submit` check every answer file against the version's quiz and warn about missing
  required answers, unknown options and edited questions; `katalog submit` submits anyway. The attempt detail
  carries each quiz's state and answers read from the files on `main`, and the attempt page shows them.
- **Database retention** (`questionnaires`). The repository copy is the lasting one. A submitted questionnaire is
  deleted, with its answers, 7 days after an agent first fetched its answers, or 30 days after submission when no
  agent ever did. The questionnaire page says so before submitting.
- **Reviews** (`platform-reviews`, `kata-checks`). Answer files are ordinary submission files: reviewers read and
  cite them by path and lines. The platform review's input additionally lists the commits from the version to the
  submission (short id, time, subject, changed paths), so the reviewer can see that `Answer quiz prediction` came
  before the commit that changed the code. The good-faith scenarios move from `ANSWERS.md` to
  `answers/prediction.yaml`. The kata check is told which answer file each quiz will produce, so checks that refer
  to `answers/prediction.yaml` are judgeable.
- **Skills** (`workspaces`). `katalog-start`, `katalog-resume`, `katalog-submit` and `katalog-ask` send due
  quizzes from their answer files, write and commit the answers before any further code work, and write ad-hoc
  answers to the journal; `katalog-find-kata`, `katalog-start` and `katalog-resume` read the journal for the
  learner's earlier answers on a topic; `katalog-create-kata` teaches authors quizzes and checks that name answer
  files, and forbids asking learners to fill in `ANSWERS.md`. `AGENTS.md` explains `answers/` and `journal/`.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `kata-manifest`: format version 2 with `quizzes`; quiz files; answer file format; no `answers/` in a kata.
- `katas`: parsed quizzes stored per version and returned with the version.
- `questionnaires`: questionnaires from kata quizzes (`quiz`); the api writes into no repository; retention by
  fetch.
- `attempts`: `quizzes` in the attempt detail, read from `answers/` on `main`.
- `cli`: answer files on start and resume; `questionnaire create --from`/`--journal`/`--topic`, write-back and
  commit; quiz checks in `status` and `submit`.
- `mcp`: `create_questionnaire` with `quiz`.
- `web-app`: questionnaire page notices for kata quizzes and retention; quizzes on the attempt page.
- `platform-reviews`: commit list in the input; good-faith scenarios on answer files.
- `kata-checks`: quizzes and their answer paths in the check input.
- `workspaces`: questionnaire guidance for quizzes, answer files and the journal.

## Impact

- **Backend**: `internal/manifest` (format version 2, quiz files, `kata-manifest-v2.schema.json`, answer-file
  parser shared with the CLI), a leaf package `internal/questionnaires/form` (the parsing half of
  `questionnaires/validate.go`, so `manifest` can use it without an import cycle), `internal/katas` (sync stores
  quizzes, version view), `internal/questionnaires` (`quiz`, `fetched_at`, sweep), `internal/attempts` (detail),
  `internal/attempts/aireview` (commit list), `internal/katas/katacheck_input.go`, `internal/cli`,
  `internal/mcpserver`, `internal/workspaces/core` (skills, `AGENTS.md`), `internal/gitserver` (a commit-list read).
- **Migration**: `00033_questionnaires_in_git.sql`: `kata_versions.quizzes jsonb`, `questionnaires.quiz_id`,
  `questionnaires.kata_version_id`, `questionnaires.fetched_at`.
- **API**: request field `quiz`; response fields `quiz`, `quizzes`, `fetchedAt`; schema URL
  `/api/v1/schemas/kata-manifest/v2.json`; error code `unknown_quiz`.
- **Frontend**: questionnaire page, attempt page.
- **Not changed**: the git service writes nothing new; no push policy, protected ref or commit identity changes.
- **Outside the repo**: the platform kata `katalog/go-dejava-zero-values` gets a v1.1.0 with quizzes (owner task).
