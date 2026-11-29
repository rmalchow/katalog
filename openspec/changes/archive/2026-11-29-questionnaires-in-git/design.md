## Context

### Words used below

- **Kata**: a lesson, hosted as a git repository (`/git/<owner>/<name>.git`) with a manifest `katalog.yaml` at its
  root. The manifest names the title, the learner instructions (`README.md`), the teacher instructions
  (`TEACHER.md`: notes for the learner's AI agent, not shown to the learner), and **objectives**, each a list of
  **checks**: plain sentences such as "`go test ./...` passes" that a reviewer judges satisfied or not.
- **Version**: a published tag `v1.1.0` of the kata repository. Versions are immutable (`katas` spec).
- **Attempt**: one learner's go at one version. Starting it creates the learner's own repository, e.g.
  `/git/bob/go-dejava-zero-values-1.git`, whose `main` starts at the version's commit. Attempt repositories are
  readable by every signed-in user ("There SHALL be no spoiler protection", `attempts` spec).
- **Submission**: the learner names a commit on `main`; the server tags it `submission/<n>` and reviews follow.
- **Platform review**: the server's own AI review of a submission (`platform-reviews` spec). It reads the
  submission's files as text, never runs them, and must cite **evidence** as file path plus line range.
- **Kata check**: the server's AI check of a kata version before it is published (`kata-checks` spec); it flags,
  among other things, checks no reviewer could judge.
- **Workspace**: a private repository Katalog generates for the learner (`AGENTS.md`, skills under
  `.claude/skills/` or `.agents/skills/`, `.katalog/workspace.json`). The learner clones it and runs their coding
  agent in it. Attempts are cloned under its `attempts/` folder (git-ignored).
- **Questionnaire**: a form at `/q/<id>`, created by the agent (`katalog questionnaire create`, MCP
  `create_questionnaire`), answered and submitted by the learner in the browser, read back by the agent. Question
  types: `single`, `multiple`, `text`, `scale` (`questionnaires` spec, "Question types and answers").
- **Kata quiz** (new): a questionnaire defined in the kata repository. **Ad-hoc questionnaire**: one the agent
  writes on the spot (self-assessment, prerequisite check, find-a-kata quiz).

### What exists today

- Questionnaire answers live only in the database. "Questionnaire links" says answers "SHALL NOT be written into
  any repository", and its scenario "Nothing committed" says a submit adds no commit to the attempt.
- The skill `katalog-ask` forbids asking the learner to fill in a file and forbids copying answers into files.
- `katalog/go-dejava-zero-values` v1.0.0 asks for a prediction in `ANSWERS.md`, and `platform-reviews`'
  good-faith rule ("Claims only the learner can know") has scenarios built on `ANSWERS.md` naming commit `19df533`
  before `c44e24d`.
- A branch `openspec-kata-quizzes-review-evidence` holds two dropped changes, `kata-quizzes` and
  `review-evidence`, in which the platform reviewer read questionnaires straight from the database. This change
  replaces both (Decision 15).

### What the owner decided

1. Kata quizzes live in the kata repository, listed in `katalog.yaml` with when they are asked, versioned with the
   kata. The web UI is only the nicer way to present them and to write answers.
2. "When I start an attempt, quizzes get copied into ./answers as empty files. I think the local agent should send
   the quiz, receive the results back and update the files. This matches how ad-hoc quizzes work, and the agent
   cannot forget to pull and run into conflicts." The server never commits answers.
3. The answer file stays readable, editable YAML; the learner may fill it in an editor.
4. Ad-hoc questionnaires are committed into the learner's private workspace, in a journal, read only by the
   learner's own agent, to track progress on a topic over time.
5. Kata authors put quizzes in the kata repository; checks may refer to answer files; learners are never asked to
   fill in `ANSWERS.md` by hand.

## Worked example

Bob takes `katalog/go-dejava-zero-values` v1.1.0 (zero values for Java developers; the file names below are
illustrative of the kata, the paths under `answers/` and `quizzes/` are the real convention). The kata's manifest:

```yaml
# katalog.yaml (excerpt) of katalog/go-dejava-zero-values v1.1.0
formatVersion: 2
title: Zero values for Java developers
instructions:
  learner: {file: README.md}
  teacher: {file: TEACHER.md}
quizzes:
  - id: prediction
    file: quizzes/prediction.yaml
    when: before_work
  - id: reflection
    file: quizzes/reflection.yaml
    when: after_pass
objectives:
  - id: predict
    title: Predict before you fix
    checks:
      - "`answers/prediction.yaml` answers every required question and was committed before the first commit that changes `zero/zero.go`."
  - id: fix
    title: Nil maps and zero structs handled
    checks:
      - "`zero.Count` no longer panics on a nil map, and `go test ./...` passes with the original expectations."
```

`quizzes/prediction.yaml`, written by the author, is a questionnaire body:

```yaml
title: Before you change anything
intro: Read `zero/zero.go` and `zero/zero_test.go`. Do not change them yet.
questions:
  - id: panics
    label: Which line panics?
    type: single
    required: true
    prompt: |
      `go test ./...` fails. Which statement in `Count` panics?
    options:
      - {id: a, label: "m[k]++ on a nil map"}
      - {id: b, label: "len(m) on a nil map"}
      - {id: c, label: none, the test fails for another reason}
  - id: why
    label: Why?
    type: text
    multiline: true
    required: true
    prompt: Explain in two or three sentences, the way you would to a Java colleague.
  - id: confidence
    type: scale
    min: 1
    max: 5
    minLabel: guessing
    maxLabel: certain
    prompt: How sure are you?
```

Timeline (the attempt repository's `main`; times on 2026-11-29 UTC):

| Time | Who | What happens | Commit |
|---|---|---|---|
| 10:31 | bob | `katalog start katalog/go-dejava-zero-values` clones `go-dejava-zero-values-1` at v1.1.0, writes `answers/prediction.yaml` and `answers/reflection.yaml` with empty answers, commits them | `a7d01b3 Add quiz answer files` |
| 10:31 | agent | `katalog-start` sees `prediction` is due `before_work` and sends it before showing any code | |
| 10:40 | agent | `katalog questionnaire create --from answers/prediction.yaml --wait` → questionnaire `9a3f0c…` with `quiz: prediction`, shown in bob's following tab | |
| 10:42 | bob | submits on `/q/9a3f0c…` | |
| 10:42 | CLI | the wait returns; the CLI writes the answers into `answers/prediction.yaml` and commits only that file | `3e1f0a2 Answer quiz prediction` |
| 10:55 | bob | fixes `zero/zero.go`, commits | `c44e24d Handle nil maps in Count` |
| 11:02 | bob | `katalog submit`: the CLI checks both answer files (prediction answered, reflection not due yet), pushes, submits `c44e24d` as `submission/1` | |
| 11:04 | server | platform review of `submission/1`. `answers/prediction.yaml` is a file the submission modified, so it is sent in full with numbered lines; the commit list shows `3e1f0a2 Answer quiz prediction (answers/prediction.yaml)` at 10:42 before `c44e24d Handle nil maps in Count (zero/zero.go)` at 10:55. `predict#0` is satisfied with evidence `answers/prediction.yaml` lines 14-27; the review passes | |
| 11:06 | agent | after the pass, sends `reflection` the same way; bob answers; the CLI commits | `5b9e7c0 Answer quiz reflection` |
| 11:20 | agent | in bob's workspace `go-practice`, an ad-hoc self-assessment on Go maps: `katalog questionnaire create maps.yaml --journal --topic go-maps --wait` | |
| 11:23 | CLI | writes `journal/2026-11-29-7c2d9e41-go-maps-where-am-i.yaml` in the workspace clone and commits it there | workspace: `d03aa18 Journal: Go maps: where am I?` |

What the platform review stores for `predict#0` (shape of `details.checks`):

```json
{"check": "predict#0", "satisfied": true,
 "reasoning": "answers/prediction.yaml answers panics (a) and why; the commit list shows it committed at 10:42 in 3e1f0a2, before c44e24d changed zero/zero.go at 10:55. Commit times are the learner's; taken in good faith.",
 "evidence": [{"path": "answers/prediction.yaml", "lines": [14, 27]}]}
```

## Decisions

### 1. Quizzes are declared in the manifest, in format version 2

`katalog.yaml` gets `quizzes`: up to 10 entries `{id, file, when}`.

- `id` matches the questionnaire id pattern `^[a-z0-9-]{1,40}$`, unique in the manifest, and identifies the quiz
  across versions, like an objective id. It also names the answer file `answers/<id>.yaml`.
- `file` follows the instruction-file rules the validator already has (inside the repository, regular file, not a
  symbolic link, not the manifest, UTF-8, size limit). `quizzes/` is the recommended folder, not required.
- `when` is `before_work` (right after the attempt starts, before the agent shows any task code), `before_submit`
  (before the first submission) or `after_pass` (after the attempt passed). The agent sends the quiz at that
  moment; nothing on the server schedules or enforces it. `TEACHER.md` may say more ("after the learner answers,
  do not tell them whether they were right until the tests ran").

**Format version 2 = version 1 + `quizzes`.** The `kata-manifest` spec forbids changing a published format version,
because strict decoding refuses unknown fields: an older `katalog kata validate` would report `quizzes: unknown
field`. Version 2 gets its own JSON Schema at `/api/v1/schemas/kata-manifest/v2.json`; `manifest` dispatches on
`formatVersion` for the first time. `examples/katas/go-worker-pool` stays version 1 and keeps passing.
`katalog kata init` keeps scaffolding version 1; the `katalog-create-kata` skill tells authors to switch to 2 when
they add a quiz.

*Rejected: quizzes by convention* (every `quizzes/*.yaml` is a quiz): no `when`, no explicit id, and a version 1
kata that happens to have such a folder would silently change meaning. *Rejected: `when` inside the quiz file*: the
quiz file is meant to be exactly a `katalog questionnaire create` body so an author can try it with
`katalog questionnaire create quizzes/prediction.yaml`; extra keys would fail there. *Rejected: also adding
`verify` commands now* (they were part of the dropped `kata-quizzes`): nothing in this change runs them.

### 2. A quiz file is a questionnaire body, checked by the questionnaire's own rules

A quiz file is YAML (`.yaml`, `.yml`) or JSON (`.json`), decoded with the manifest's strict decoder (no anchors, no
duplicate keys), then checked by the same code as `POST /api/v1/questionnaires`: 1 to 30 questions, the four types,
option ids, no `correct` field ("The api SHALL NOT store or evaluate correct answers"). Link fields (`attempt`,
`kata`, `quiz`) are refused. Expected answers belong in `TEACHER.md`.

`ParseCreate` lives in `internal/questionnaires`, which imports `internal/katas`, which imports `internal/manifest`.
The parsing half (request types, `ParseCreate`, no database) moves to a leaf package
`internal/questionnaires/form`, imported by both. An error names the manifest path and the place in the quiz file:

```
katalog.yaml:9: quizzes[0].file: quizzes/prediction.yaml:14: questions[1]: a scale spans 2 to 11 steps
```

### 3. A kata version may not contain `answers/`

`answers/` belongs to the learner: the CLI writes there (Decision 5), checks name it, reviewers read it. A kata
whose version ships `answers/prediction.yaml` would either have the author's answers in every attempt or make the
CLI skip writing the file. Validation refuses a path `answers` or under `answers/` in the repository tree, at
`katalog kata validate` and at the version tag push.

*Rejected: allowing it and letting the CLI overwrite*: overwriting a tracked file is a change bob did not make.

### 4. The answer file: the quiz's questions with an `answer:` each

`answers/prediction.yaml` after the CLI wrote bob's answers (the file before differs only in the empty `answer:`
fields and `questionnaire: null`, `submittedAt: null`):

```yaml
# Quiz "prediction" of katalog/go-dejava-zero-values v1.1.0, asked before work.
# Your agent sends it as a questionnaire, or fill in each `answer:` here. Keep the questions as they are.
# single: one option id; multiple: a list of option ids; scale: a number; text: text.
formatVersion: 1
quiz: prediction
kata: katalog/go-dejava-zero-values
version: v1.1.0
when: before_work
questionnaire: 9a3f0c1e-5b7d-4e2a-9c11-0f6a2b8d4e71
submittedAt: 2026-11-29T10:42:07Z
title: Before you change anything
questions:
  - id: panics
    type: single
    required: true
    prompt: |
      `go test ./...` fails. Which statement in `Count` panics?
    options:
      - {id: a, label: "m[k]++ on a nil map"}
      - {id: b, label: "len(m) on a nil map"}
      - {id: c, label: none, the test fails for another reason}
    answer: a
  - id: why
    type: text
    required: true
    prompt: Explain in two or three sentences, the way you would to a Java colleague.
    answer: |
      In Java the field would be null and the increment would throw an NPE.
      In Go reading a nil map is fine but writing to it panics, so `m[k]++` panics.
  - id: confidence
    type: scale
    min: 1
    max: 5
    minLabel: guessing
    maxLabel: certain
    prompt: How sure are you?
    answer: 4
```

- **Questions inline, answer under each.** In an editor without Markdown preview the learner sees the prompt, the
  options with their labels and the `answer:` slot together. This is the owner's point (b): an option id next to
  its label is unambiguous, a ticked box in Markdown is not.
- **Self-contained.** The file carries kata, version and the quiz's questions, so a reviewer (human, AI, or the
  learner in a year) needs nothing else. `formatVersion: 1` is the answer file's own format version.
- **`questionnaire` and `submittedAt`** say the answers came through Katalog and when the learner submitted
  (server time, copied from the questionnaire). For answers typed in the editor both stay `null`.
- **Answer values** use exactly the questionnaire's answer shapes (`{other: text}` for a `single` with `other`).
- The kata version's quiz file (`quizzes/prediction.yaml`) stays in the attempt untouched; the CLI check
  (Decision 10) compares the questions in the answer file with it.

*Rejected: Markdown `ANSWERS.md` filled in by hand*: the owner's two reasons above, and no machine can tell an
unanswered question from a short answer. *Rejected: an answers-only file* (`panics: a`, questions only in
`quizzes/prediction.yaml`): the learner filling it by hand would have to flip between two files, and a reviewer
would too. *Rejected: JSON*: no comments, and multi-line text answers become escaped one-liners.

### 5. The CLI copies quizzes into the attempt after cloning, and commits them

`katalog start` (after cloning) and `katalog resume` (after cloning or fast-forwarding) write
`answers/<id>.yaml` with empty answers for every quiz of the attempted version that has no such file yet, and commit
the new files as one commit authored by the learner's own git identity, `Add quiz answer files`. It never
overwrites an existing file, also not an empty one. The quizzes come from the api's copy of the version (Decision 6
stores them), not from the clone's `quizzes/` folder, which the learner could have edited.

Why commit at once: the later `Answer quiz prediction` commit then changes only the `answer:` lines and
`submittedAt`, so its diff reads as "these are bob's answers". Why `resume` too: an attempt started on the web
(`/katas/<owner>/<name>` → Start) or through MCP `start_attempt` gets its files the first time the CLI touches it.

*Rejected: the server adds the files in the attempt's first commit.* The owner's rule is that the server never
commits answers, and the `attempts` spec says `main` starts **at the version's commit**; a server commit on top would
change every diff against the version and the review input. *Rejected: the kata ships `answers/` itself*:
Decision 3. *Rejected: writing the files without committing*: they would sit as untracked files a beginner might
never commit, and the answer commit's diff would then add the whole file.

### 6. Sending a quiz: the api builds it from the attempted version

At indexing (`internal/katas/sync.go`, where instructions are resolved today) each quiz file is parsed and stored
on the version row (`kata_versions.quizzes`, jsonb: id → `{when, file, body}`), and `GET …/versions/{v}` returns
`quizzes`. Creating a quiz questionnaire:

```
POST /api/v1/questionnaires
{"attempt": "0b6f2c1e-…", "quiz": "prediction", "expiresIn": "24h"}

201 {"id": "9a3f0c1e-…", "url": "https://www.katalog.acmealias.org/q/9a3f0c1e-…", "status": "open",
     "title": "Before you change anything", "quiz": "prediction",
     "kata": "katalog/go-dejava-zero-values", "version": "v1.1.0", "attempt": "0b6f2c1e-…", …}
```

- `quiz` requires `attempt`, and the body may not carry `title`, `intro`, `questions` or `kata` (400
  `bad_request`): "the `prediction` quiz" means the author's questions for every learner of the version. A quiz the
  attempted version does not have answers 400 `unknown_quiz`.
- While a questionnaire for the same attempt and quiz is **open**, the request answers 200 with it: agents retry,
  and a lost wait can be resumed. After it ended (submitted, declined, …) a new one may be created: the answer file
  is the record, and if the CLI crashed before writing, asking again is the way out.
- `katalog questionnaire create --from answers/prediction.yaml` reads the file only for `quiz` and the attempt (the
  clone it is in); it sends no questions. It then writes the new questionnaire's id into the file's
  `questionnaire:` (uncommitted), so a later `katalog questionnaire wait --from answers/prediction.yaml` finds it.

*Rejected: sending the questions from the answer file.* Bob (or his agent) could have edited them; the page would
then show questions the author never wrote, and the review would judge answers to them. *Rejected: the web attempt
page creates the questionnaire.* The owner wants the local agent to send it, receive the answers and write the
file; a questionnaire created on the web would have no one waiting to write the file.

### 7. Writing the answers back: the CLI writes, and commits only that file

When the questionnaire is submitted, `questionnaire create --from <file> --wait` or `questionnaire wait --from
<file>` (or `questionnaire get <id> --write <file>`) fills each `answer:` and `submittedAt`, keeps every other line
as rendered by the CLI, and runs `git commit --only -- answers/prediction.yaml` with the message `Answer quiz
prediction` and a trailer `Katalog-Questionnaire: 9a3f0c1e-…`. `--only` commits that path alone and leaves anything
else bob has staged or changed exactly as it was. It does not push: the order in history is what counts, and the
next `katalog submit` pushes. `--no-commit` writes without committing.

When the questionnaire ended without answers (declined, cancelled, expired), the file is left as it was, apart from
`questionnaire:` set back to `null`.

The CLI refuses to write (and says why, exit code 1) when the file's `quiz` differs from the questionnaire's, when
the file's `answer:` fields are already filled (bob typed answers in the editor meanwhile: the CLI shows both and
leaves the choice to him), or when the clone is not a git repository. "Test, inform, abort": nothing is half written.

*Rejected: the server commits the answers to the attempt at submit time.* It was this change's first design: the
server would author a commit as the learner and tag it. The owner rejected it: the learner's clone would then need
a pull before every push, an agent that forgets runs into a rejected push or a conflict, and kata quizzes and
ad-hoc questionnaires would follow two different models. With the client writing, there is no pull, no conflict,
one model. *Rejected: the agent edits the YAML itself*, as the only way: an agent can get the answer shapes wrong
and forget to commit; the CLI does both the same way every time. Agents without the CLI still can, following the
format (the skill says how). *Rejected: leaving the commit to the agent*: the commit's place before the fix is
the evidence, and the owner's point is that the agent "cannot forget".

### 8. Ad-hoc questionnaires go to the workspace journal, written by the CLI

`katalog questionnaire create <file> --journal [--topic <slug>]…` (also `wait`/`get` with `--journal`), run inside a
workspace clone (the nearest `.katalog/workspace.json` above the current directory names it; elsewhere it fails
with `not_in_workspace` before creating anything), writes the submitted questionnaire to

```
journal/2026-11-29-7c2d9e41-go-maps-where-am-i.yaml
        └ date ──┘ └ id ──┘ └ title slug ────┘
```

(date of submission in UTC, the first 8 hex digits of the questionnaire id, the title's lowercase letters and
digits joined by `-`, at most 40 characters) and commits it in the workspace repository with the message
`Journal: <title>`. Content:

```yaml
# Answers to a questionnaire your agent asked. Private to this workspace.
formatVersion: 1
questionnaire: 7c2d9e41-0a5b-4f3e-8d2c-6b1e9a7f0c33
title: "Go maps: where am I?"
client: Claude Code
topics: [go-maps]
attempt: go-dejava-zero-values-1
kata: katalog/go-dejava-zero-values
createdAt: 2026-11-29T11:20:31Z
submittedAt: 2026-11-29T11:23:02Z
questions:
  - id: nil-write
    type: scale
    min: 1
    max: 5
    prompt: How sure are you what happens when you write to a nil map?
    answer: 5
  …
```

- Same shape as an answer file (questions with an `answer:` each), so one parser serves both; plus `client`,
  `topics`, the optional attempt and kata context, `createdAt`.
- **Topics** are slugs the agent chooses (`go-maps`, `go-concurrency`), at most 5, kept only in the file: the
  server is not involved, the journal is for the learner's agent. `katalog-find-kata`, `katalog-start` and
  `katalog-resume` read `journal/` (newest first, grep by topic or kata) to see how the learner rated themselves
  before and to pitch hints accordingly.
- Declined, cancelled and expired questionnaires are not journaled.
- The CLI commits but does not push the workspace; `katalog-update` and the session end in the skills push
  (`git pull --rebase` first, since regenerations commit to the workspace's `main` on the server; journal files are
  own files that regeneration never touches, `workspaces` "Generated and own files").
- The journal is private because the workspace repository is private (`git-hosting`: kind `workspace` is always
  `private`, readable only by its owner, not even listed to admins).

An ad-hoc questionnaire linked to an attempt (`--attempt`) is still journaled in the workspace, never written into
the attempt: attempt repositories are readable by every signed-in user, and a self-assessment ("I find this hard")
is personal. Only kata quizzes go to `answers/`.

*Rejected: a server-side workspace link and server commit into the workspace*: Decision 7's reasons, and it would
need a rule for which of several workspaces gets it. *Rejected: one growing `journal.yaml`*: merge conflicts between
two machines, and no per-entry history. *Rejected: Markdown journal entries*: the agent has to read them back
reliably. *Rejected: keeping ad-hoc answers in the database only (today)*: the owner wants them committed.

### 9. The database holds the questionnaire while it is in flight; retention follows the fetch

The api is unchanged for open questionnaires: drafts, expiry, decline, cancel, the wait, events, the page. Once
submitted, the repository copy is the lasting one, so the database copy only has to survive until an agent fetched
it:

- A bearer-authenticated read that returns the answers of a submitted questionnaire (`GET …/{id}`, `…/result`)
  records `fetchedAt` the first time.
- A submitted questionnaire is deleted with its answers **7 days after `fetchedAt`**, or **30 days after
  submission** when it was never fetched. Declined, cancelled and expired ones stay as today (30 days after they
  ended). The owner can still delete earlier.
- The 7 days cover a crashed CLI: `questionnaire get <id> --write <file>` can still write the file the next day.
- The questionnaire page says before submitting: kata quiz: "Your agent writes these answers into
  `answers/prediction.yaml` of your attempt and commits them. Attempts are readable by every signed-in user and
  reviewers read this file. Katalog deletes its own copy a week after your agent fetched it." Ad-hoc: "Your agent
  receives these answers and may save them in your private workspace. Katalog deletes its own copy a week after your
  agent fetched it."

*Rejected: keeping submitted questionnaires until the owner deletes them (today)*: two copies that can disagree,
and the database one serves nobody once the file exists. *Rejected: deleting at the first fetch*: a CLI that
crashed between fetch and write would lose the answers.

### 10. Editor fallback and validation: a CLI check, the attempt page, the review

The learner may fill `answer:` fields by hand. Validation happens where the file is used:

- **CLI**: `katalog status` and `katalog submit` check every `answers/*.yaml` of the attempt clone against the
  version's quizzes (from the api): file present for each quiz; parses; `quiz`, `kata`, `version` match; the
  questions equal the quiz's (ids, types, prompts, options); each answer fits its question (the questionnaire's
  draft rules: known option, at most `max`, length, scale range); required questions answered. Problems are listed
  with file and line (`answers/prediction.yaml:22: panics: "d" is not an option (a, b, c)`). A quiz whose `when`
  has come (`before_work` always, `before_submit` before submitting, `after_pass` after a pass) and that is
  unanswered is named with the command that sends it. `katalog submit` warns and submits anyway: no gates.
- **Attempt detail and page** (Decision 11): the same check, run by the api on the files at the tip of `main`.
- **Review**: the files are submission files; a reviewer judges them like any other file.

*Rejected: `katalog kata validate` checking answer files*: it validates kata repositories, and Decision 3 forbids
`answers/` there. *Rejected: blocking `katalog submit`*: a declined quiz must not lock the learner out.

### 11. Attempt detail and web pages

`GET /api/v1/attempts/{id}` gains `quizzes`, one entry per quiz of the attempted version, read from the tip of
`main`:

```json
"quizzes": [
  {"id": "prediction", "title": "Before you change anything", "when": "before_work",
   "path": "answers/prediction.yaml", "state": "answered", "submittedAt": "2026-11-29T10:42:07Z",
   "answers": {"panics": "a", "why": "In Java the field would be null…", "confidence": 4}, "problems": []},
  {"id": "reflection", "title": "Looking back", "when": "after_pass",
   "path": "answers/reflection.yaml", "state": "unanswered", "submittedAt": null, "answers": null, "problems": []}
]
```

`state` is `missing` (no file), `unanswered` (no answer), `partial` (some required answer missing) or `answered`;
`problems` lists what the check of Decision 10 found. Any reader of the attempt gets it: the file is readable in the
repository anyway. The read is one tree read plus at most 10 small blobs through the git service's existing
internal read endpoints; a failing read yields `quizzes` with state `unknown` and no error for the page.

Web:

- **Attempt page**: a "Quizzes" section when the version has quizzes: per quiz its title, when it is asked, its
  state, the answers rendered with the question prompts and option labels, problems, and for the learner a line on
  how to answer ("Ask your agent, or run `katalog questionnaire create --from answers/prediction.yaml`").
- **Questionnaire page**: for a kata quiz, the header names the kata, version and quiz ("Quiz `prediction` of
  katalog/go-dejava-zero-values v1.1.0") instead of the creating client alone, and the retention/visibility notice
  of Decision 9 is shown on every step next to the secrets notice. After submitting: "Sent to your agent, which
  writes the answers into `answers/prediction.yaml`."

The existing "Questionnaires on the attempt page" (learner only, linked questionnaires) stays as it is.

### 12. Platform review: answers are files; the input gains the commit list

Answer files need **no new channel**: `answers/prediction.yaml` is added or modified by the submission relative to
the version, so the platform review already sends it in full with numbered lines, and evidence `answers/prediction.yaml`
lines 14-27 passes the existing evidence rule ("whose path was sent in full and whose lines exist"). The untrusted
input rules apply unchanged: a prompt injection in a text answer is flagged like one in a code comment.
Normalisation and the derived verdict are unchanged.

What the review cannot see today is **order**: its input has the files and the diff, not the history. The owner's
point is that the answer commit's place before the fix proves the prediction came first. So the input gains, after
the diff and before the instructions, **the commits from the version to the submission**, oldest first, at most 100
(the newest 100 when there are more, with the count left out): short id, author time, subject, and the changed
paths:

```
3e1f0a2 2026-11-29T10:42:09Z Answer quiz prediction  [answers/prediction.yaml]
c44e24d 2026-11-29T10:55:40Z Handle nil maps in Count  [zero/zero.go]
```

Commit times and subjects are the learner's (a learner can rewrite history before pushing), so the good-faith rule
("Claims only the learner can know") covers them: the order stated by the history counts as true unless the material
contradicts it. The rule's scenarios move from `ANSWERS.md` to `answers/prediction.yaml`. The list comes from a new
read of the git service, `GET /internal/v1/repos/{id}/log?from=<version>&to=<submission>&max=100`
(`git log --reverse --format=… --name-only`). The commit list is the only new input; it is optional material that
yields to the input limit like the diff.

### 13. Kata checks know the answer paths

The kata check judges whether a check can be judged at all. "`answers/prediction.yaml` … was committed before …"
would look unjudgeable to a checker that does not know Katalog creates that file. Its input therefore gains the
manifest's quizzes with their `when` and the answer path each produces, and the prompt says that the learner's
answers to a quiz arrive in that file, committed when answered, and that the platform review sees the commit list.
Quiz files are text files of the version and are already sent.

### 14. Skills

- `katalog-start` / `katalog-resume`: after `katalog start`/`resume`, send every `before_work` quiz whose answer file
  is unanswered, wait, and **only after the answers are committed** show task code or start on the work.
- `katalog-submit`: before the first submission send `before_submit` quizzes; read `katalog submit`'s quiz
  warnings; after a pass send `after_pass` quizzes.
- `katalog-ask`: kata quizzes with `--from answers/<id>.yaml`; ad-hoc questionnaires with `--journal` and topics;
  never copy answers into other files; never ask the learner to fill in a file by hand, but if they prefer the
  editor, `answers/<id>.yaml` is the place and `katalog status` checks it; for an attempt at an older version whose
  instructions ask for a file like `ANSWERS.md`, follow the version (the learner writes it), and say the newer
  version has a quiz. Without the CLI: create with `create_questionnaire` (`quiz`), write the file in the format
  shown, commit only that file.
- `katalog-find-kata`, `katalog-start`, `katalog-resume`: read `journal/` entries for the topic or kata.
- `katalog-create-kata`: quizzes under `quizzes/`, format version 2, `when`, checks that name `answers/<id>.yaml`,
  expected answers in `TEACHER.md`, no `answers/` folder in the kata, never `ANSWERS.md`.
- `AGENTS.md`: explains `answers/` (kata quizzes, public with the attempt) and `journal/` (private).

### 15. MCP

`create_questionnaire` accepts `quiz` (with `attempt`); its description says the answers must be written to
`answers/<quiz>.yaml` and committed at once, and that ad-hoc answers belong in the workspace journal. `get_attempt`
returns the api's object, now with `quizzes`. No new tool: there is no clone on the MCP side to write into.

### 16. What happened to the dropped changes

`kata-quizzes` and `review-evidence` had the platform reviewer read questionnaires from the database (kata quizzes in
full, ad-hoc ones as titles and times), and kata writers read kata-quiz answers through the api. *Rejected* in favour
of this change: reviewers would have a second input channel besides the submission, answers would not be part of
"a full package" the learner submits, human reviewers cloning the attempt would not see them, and the database would
have to keep answers forever as evidence. From them this change keeps format version 2, quiz files as questionnaire
bodies, the leaf `form` package, the three `when` stages and the idempotent create.

### Other rejected alternatives

- **Questions only described in `TEACHER.md`** (today): different agents ask different questions at different
  moments, and no check can refer to them.
- **A Markdown `ANSWERS.md` filled in by hand**: Decision 4.
- **The server writes `answers/` at submit time**: Decision 7 (the owner's reasons).

## Risks / Trade-offs

- [The learner rewrites history so the answer commit appears before the fix] → Commit times are the learner's; the
  review takes them in good faith, as it already does for stated commit order. A pushed answer commit followed by a
  pushed fix is the honest normal case.
- [The CLI crashes between submit and write] → The questionnaire keeps the answers for 30 days unfetched, 7 days
  after the fetch; `katalog questionnaire get <id> --write answers/prediction.yaml` (the id is in the file).
- [Agents without the CLI write a wrong file] → `katalog status`/`submit` check it; the attempt page shows problems.
- [Old CLIs refuse format version 2 manifests] → Intended by the format policy; the message names the version and
  `katalog update` fixes it.
- [Answers are readable by every signed-in user] → Said on the questionnaire page before submitting; ad-hoc answers
  never go into an attempt.
- [Review input grows by the commit list] → Optional material, at most 100 lines, dropped first by the input limit
  after unchanged files.

## Migration Plan

- `00033_questionnaires_in_git.sql`: `kata_versions.quizzes jsonb NOT NULL DEFAULT '{}'`;
  `questionnaires.quiz_id text NULL`, `questionnaires.kata_version_id uuid NULL` (the version the quiz came from,
  for the page header); `questionnaires.fetched_at timestamptz NULL`; a partial unique index on
  `(attempt_id, quiz_id) WHERE quiz_id IS NOT NULL AND status = 'open'`.
- Existing questionnaires have no quiz and no `fetched_at`. To avoid deleting every older submitted questionnaire
  on the first sweep, the migration sets `fetched_at = now()` for submitted questionnaires: they go 7 days after
  the deploy. Bob's existing reflections can be journaled in that week with
  `katalog questionnaire get <id> --journal` (owner task: tell users in the release note).
- Existing versions are format version 1 with no quizzes; nothing is backfilled.
- `katalog/go-dejava-zero-values` v1.0.0 stays as it is (versions are immutable); its attempts keep `ANSWERS.md`.
  The author publishes v1.1.0: `formatVersion: 2`, `quizzes/prediction.yaml` and `quizzes/reflection.yaml`, checks
  naming `answers/prediction.yaml`, `ANSWERS.md` removed, `TEACHER.md` saying when to send what. New attempts start
  at v1.1.0. A minor version, because objectives keep their ids.
- Workspaces generated before the new templates are reported `outdated` as usual.
- Rollback: the columns are additive; an older api would refuse format version 2 tags at push and ignore `quiz`.

## Deviations found during implementation

Where the code made the design above impractical, the implementation follows the code; each case and its reason:

1. **`answers/` is refused only in format version 2** (Decision 3). The `kata-manifest` spec says a published format
   version never changes meaning; refusing `answers/` in a version 1 kata would make a tag that validated yesterday fail
   today, and the kata checks re-load old versions' trees. Version 1 katas have no quizzes, so the CLI never writes
   `answers/` into their attempts and nothing conflicts. The `kata-manifest` delta says "a format version 2 kata
   repository".
2. **`kata_versions.quizzes` is an ordered list**, `[{id, when, file, title, intro, expiresIn, questions}]` with default
   `'[]'`, not an object keyed by id (Decision 6, Migration Plan). A JSON object loses the manifest's order, which the
   version view, the attempt page and the answer-file commit all show.
3. **Answer file layout** (Decision 4): each question renders `id`, `type`, `label`, `required` (only when true),
   `prompt`, then its type's fields with defaults left out (`other: false`, `multiline: false`, `maxLength: 2000`, a
   `multiple`'s `min: 0` and `max` equal to the option count), then `answer:`. The design's example was illustrative and
   dropped `label`; the renderer keeps every field the quiz has so the check "questions equal the quiz's" can compare
   them after parsing. Render → parse → render is byte-identical.
4. **`answered` also needs no problems.** A file whose required answers are all present but whose questions were edited
   is `partial`, not `answered`. A file that does not parse is `unanswered` with one problem naming the line.
5. **The attempt detail reads `refs/heads/main` first** (Decision 11): the tree endpoint takes a full object id, so the
   read is one refs read, one tree read and one blob per answer file present, bounded by 3 seconds.
6. **The git log endpoint lists at most 20 changed paths per commit** and says "and N more" (Decision 12), so one huge
   commit cannot crowd out the commit list in the review input. The review input notes "the newest 100 of N commits"
   when it left older ones out.
7. **Prompt versions**: the platform review prompt is `review/3` (commit list, answer files), the kata check prompt
   `kata_check/3` (quizzes with answer paths). Existing stored reviews and checks keep their versions.
8. **CLI output**: `status` lists quiz problems and due quizzes under `quizzes:` on stdout; `submit` prints them as
   warnings on stderr before pushing. `status --json` carries `quizzes` at the top level; `resume --json` keeps the
   api's `quizzes` from the attempt detail (read from the server's `main`). Commands that write an answer file or a
   journal entry add `written: {file, commit}` to their `--json` object. `get <id> --write` takes `--no-commit` too.
   The CLI prints error messages, not codes, so the `not_in_workspace` message starts with the code to name it.
   Before_submit quizzes are due while the attempt has no submission, so `start` names them too.
9. **CLI tests** run against the CLI's fake api with real git in temp dirs; the attempt detail tests use the attempts
   package's fake git service (as its platform review tests do), not a real git server.
10. **Web**: the learner's "how to answer" line shows for `unanswered`, `partial` and `missing` quizzes (all "not
    answered"); the kata quiz line on the questionnaire page sits beside "From <client>" rather than replacing it.
11. **`katalog-update` always pulls with `--rebase`** before pushing the workspace: journal commits are the learner's
    own, so `--ff-only` would now fail routinely; rebasing discards nothing.
12. **Verification on the stack (tasks 10.1-10.3) was not run by the implementer**: the local stack runs the main
    checkout's code and must not be switched from a worktree. The flows are covered by the CLI tests with real git and
    by the owner's walk-through (task 11.2).

## Open Questions

Decided here with a recommendation; only the first needed the owner, and he has decided it:

1. **Commit list in the platform review input** (Decision 12). The brief said "no new input channel". Answers need
   none; but without the history the reviewer cannot see the order the owner wants it to see. Recommended: add the
   list. Alternative: the reviewer relies on `submittedAt` in the answer file and on the learner's statements only.
   **Resolved (owner, 2026-11-29): yes.** The platform review input carries the commit list from the version to the
   submission, at most the newest 100, each with short id, author time, subject and changed paths, as the
   `platform-reviews` delta already says.
2. Retention periods 7 days after fetch / 30 days unfetched (Decision 9). Recommended as stated.
3. `katalog kata init` keeps format version 1 (Decision 1). Recommended; switch once a quiz kata exists.
