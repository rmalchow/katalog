All paths are relative to the repository root. Read `design.md` first: the worked example, then Decisions 1-4
(manifest, quiz files, no `answers/` in katas, answer file format), 5-8 (CLI copies, sends, writes back, journals),
9 (retention), 10-11 (checks, attempt detail, web), 12-13 (review and kata check input), 14-15 (skills, MCP).
Each group ends green: `development/dev check` and, for backend groups, `development/dev test`.
The server writes into no repository in this change: if an implementation step seems to need a server commit,
stop and re-read Decision 7.

Order:

```
wave 1:  1 manifest + form package
wave 2:  2 katas: stored quizzes        5 git log read + review/kata-check input   (need 1)
wave 3:  3 questionnaires   4 attempt detail   (need 2)
wave 4:  6 CLI (needs 3, 4)   7 MCP (needs 3)   8 web (needs 3, 4)   9 skills (needs 6's command names)
wave 5:  10 verification; 11 owner tasks
```

## 1. Manifest: format version 2, quiz files, answer files — `backend/internal/manifest/`, `backend/internal/questionnaires/form/`

- [x] 1.1 Move the parsing half of `questionnaires/validate.go` (request types, `ParseCreate`, draft-answer checks) into the leaf package `internal/questionnaires/form`; `questionnaires` imports it; no behaviour change (existing tests pass unchanged)
- [x] 1.2 `formatVersion` dispatch: versions 1 and 2; version 1 keeps refusing `quizzes` as an unknown field; the unsupported-version error names both versions
- [x] 1.3 `quizzes` (≤ 10; id pattern, unique; `file` with the instruction-file rules; `when` enum) and quiz-file loading: strict decode by extension, `form.ParseCreate`, refuse `attempt`/`kata`/`quiz`; errors as `katalog.yaml:<line>: quizzes[i].file: <file>:<line>: <path>: <message>`
- [x] 1.4 Refuse any repository path `answers` or under `answers/` (Decision 3)
- [x] 1.5 `kata-manifest-v2.schema.json` and the schema/validator agreement test for both versions; serve `/api/v1/schemas/kata-manifest/v2.json`
- [x] 1.6 Answer file and journal entry types, a renderer (comment header, field order, `answer:` last per question, as in design.md Decision 4) and the checker of the "Answer files" requirement returning problems with line and question; round-trip test: render → parse → render is byte-identical
- [x] 1.7 Tests: every scenario of `specs/kata-manifest/spec.md`; search text excludes quiz files; `examples/katas/go-worker-pool` still validates

## 2. Katas: stored quizzes — `backend/internal/katas/{sync.go,models.go,views.go}`, migration

- [x] 2.1 `backend/migrations/00033_questionnaires_in_git.sql`: `kata_versions.quizzes jsonb NOT NULL DEFAULT '{}'`; `questionnaires.quiz_id text NULL`, `questionnaires.kata_version_id uuid NULL REFERENCES kata_versions ON DELETE SET NULL`, `questionnaires.fetched_at timestamptz NULL`; partial unique index `(attempt_id, quiz_id) WHERE quiz_id IS NOT NULL AND status = 'open'`; `UPDATE questionnaires SET fetched_at = now() WHERE status = 'submitted'` (design.md Migration Plan)
- [x] 2.2 Sync stores parsed quizzes per version; the version view returns `quizzes` with `answerPath`; `[]` for version 1
- [x] 2.3 Tests: the scenarios of `specs/katas/spec.md`; a version tag with an invalid quiz file is rejected at push with the quiz error

## 3. Questionnaires: `quiz`, retention — `backend/internal/questionnaires/`

- [x] 3.1 Create with `quiz`: requires `attempt`; refuses `title`/`intro`/`questions`/`kata`; `unknown_quiz`; body from the attempted version's stored quiz; `expiresIn` body → quiz → default; 200 with the open one (rely on the partial unique index under concurrent posts)
- [x] 3.2 Reads carry `quiz`, `kata` (current `<owner>/<name>`), `version` and `fetchedAt`
- [x] 3.3 First bearer read returning answers of a submitted questionnaire sets `fetched_at` (single `UPDATE … WHERE fetched_at IS NULL`), on `GET …/{id}` and `…/result`
- [x] 3.4 Sweep: delete submitted 7 days after `fetched_at`, or 30 days after submission without it; others unchanged
- [x] 3.5 Tests: every scenario of `specs/questionnaires/spec.md`, including "Nothing committed" for a kata quiz

## 4. Attempt detail: `quizzes` — `backend/internal/attempts/`

- [x] 4.1 Read `answers/<id>.yaml` for each quiz at the tip of `main` through the existing internal tree/blob reads (one tree read, ≤ 10 blobs, a short timeout); check with the manifest package's checker; `state`, `answers`, `submittedAt`, `problems`; `unknown` on any git failure without failing the request
- [x] 4.2 Tests: the scenarios of `specs/attempts/spec.md` against a real git service as the other attempt tests do

## 5. Review input: commit list; kata check input — `backend/internal/gitserver/`, `backend/internal/repos/`, `backend/internal/attempts/aireview/`, `backend/internal/katas/katacheck_input.go`

- [x] 5.1 Git service: `GET /internal/v1/repos/{id}/log?from=&to=&max=` (`git log --reverse --format=%h%x00%aI%x00%s --name-only from..to`, newest `max` kept), validated object ids, bounded time; tests with real git
- [x] 5.2 `repos` client method; `aireview/input.go`: the commit list after the diff, optional under the input limit, listed as left out when it does not fit; prompt wording for the good-faith rule on the list (bump the prompt version)
- [x] 5.3 Kata check input: quizzes with `when` and answer path plus the fixed explanation sentence; bump the kata check prompt version
- [x] 5.4 Tests: the scenarios of `specs/platform-reviews/spec.md` and `specs/kata-checks/spec.md` with the fake provider; evidence in `answers/prediction.yaml` passes the evidence rule

## 6. CLI — `backend/internal/cli/`

- [x] 6.1 Answer files on `start` and `resume` (from the api's version quizzes; never overwrite; one commit `Add quiz answer files`; warnings on failure); name due unanswered quizzes
- [x] 6.2 `questionnaire create --from <file>` (quiz + attempt from the clone; record `questionnaire` in the file), `wait --from`, `get --write`
- [x] 6.3 Write-back: fill answers and `submittedAt` with the renderer of 1.6, `git commit --only -- <file>` with message and trailer; `--no-commit`; the three refusals; declined/cancelled/expired reset `questionnaire`
- [x] 6.4 `--journal`/`--topic` on `create`, `wait`, `get`: nearest `.katalog/workspace.json`, path and slug rules, `Journal: <title>` commit; `not_in_workspace` before any api request
- [x] 6.5 Quiz checks in `status` and `submit` (text and `--json` `quizzes`); `submit` never refuses because of them
- [x] 6.6 Tests against the fake api with real git in temp dirs: every scenario of `specs/cli/spec.md`, including "Other work untouched" (staged and unstaged changes survive the answer commit)

## 7. MCP — `backend/internal/mcpserver/`

- [x] 7.1 `create_questionnaire` passes `quiz`; descriptions of `create_questionnaire` and `get_attempt` per the delta; tool count stays nineteen
- [x] 7.2 Tests: the new scenarios of `specs/mcp/spec.md`

## 8. Web — `frontend/`

- [x] 8.1 Questionnaire page: kata quiz header, the two answer notices next to the secrets notice, submitted text for kata quizzes
- [x] 8.2 Attempt page: Quizzes section for every reader (prompts with the Markdown/code rules, option labels for ids, problems, learner hint), refresh with the page, `unknown` state
- [x] 8.3 Frontend unit tests for both; e2e (`development/dev e2e`, self-made users on `www.katalog.localhost`): an attempt with an answered and an unanswered quiz shown to another user (e2e/tests/attempt-quizzes.spec.ts written and type-checked; not run: the running stack serves main, not this branch)

## 9. Workspace skills and AGENTS.md — `backend/internal/workspaces/core/`

- [x] 9.1 `katalog-ask`: kata quizzes with `--from`, write-and-commit before further work, journal with `--journal` and topics, editor fallback, MCP-only path with the answer file format, older versions with `ANSWERS.md`; drop the "never copy answers into files or commits" paragraph it replaces
- [x] 9.2 `katalog-start`, `katalog-resume`: `before_work` quizzes before task code; read `journal/` for the topic; `katalog-find-kata` reads `journal/`
- [x] 9.3 `katalog-submit`: `before_submit`, quiz warnings, `after_pass`
- [x] 9.4 `katalog-create-kata`: quizzes, format version 2, checks naming `answers/<id>.yaml`, expected answers in `TEACHER.md`, no `answers/`, never `ANSWERS.md`
- [x] 9.5 `AGENTS.md`: `answers/` (public with the attempt) and `journal/` (private); `katalog-update`/session end: push the workspace after `git pull --rebase`
- [x] 9.6 Template tests: the scenarios of `specs/workspaces/spec.md`; the template set change marks existing workspaces outdated

## 10. Verification on the stack

- [ ] 10.1 `development/dev up`; create a format version 2 smoke kata with two quizzes, publish, start an attempt with the dev CLI, check the answer files and their commit
- [ ] 10.2 Send the prediction quiz with `--from … --wait`, answer in the browser, check the answer commit touches only the file; commit a fix; submit; check the platform review cites `answers/prediction.yaml` and its input carries the commit list
- [ ] 10.3 Journal a self-assessment from the workspace clone; check the file and commit
- [x] 10.4 `npx -y @fission-ai/openspec@1.5.0 validate --strict --all`

## 11. Owner tasks (manual)

- [x] 11.1 Owner: decide the open question on the commit list in the platform review input (design.md, Open Questions 1) before group 5
- [ ] 11.2 Owner: walk through 10.1-10.3 in a real Claude Code session on the local stack and confirm the flow (send, answer, file committed before the fix)
- [ ] 11.3 Owner: publish `katalog/go-dejava-zero-values` v1.1.0 (format version 2, `quizzes/prediction.yaml` and `quizzes/reflection.yaml`, checks naming `answers/prediction.yaml`, `ANSWERS.md` removed, `TEACHER.md` updated) after the deploy, and check its kata check passes
- [ ] 11.4 Owner: release note telling users that submitted questionnaires are deleted 7 days after the deploy and how to journal them (`katalog questionnaire get <id> --journal`)
