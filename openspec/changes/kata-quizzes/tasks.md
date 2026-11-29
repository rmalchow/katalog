## 1. Questionnaire parsing as a leaf package

- [ ] 1.1 Move `CreateRequest`, `Question`, `Option`, `ParseCreate` and their helpers from `backend/internal/questionnaires/validate.go` into `backend/internal/questionnaires/form` (stdlib and uuid only); `questionnaires` uses it; existing tests move along and pass unchanged
- [ ] 1.2 Add `form.ParseQuiz(body)`: `ParseCreate` without `attempt`/`kata` (refused as unknown fields)

## 2. Manifest format version 2

- [ ] 2.1 `internal/manifest`: accept `formatVersion` 1 and 2; version 1 rules unchanged (`quizzes`/`verify` unknown there); error message names the supported versions
- [ ] 2.2 Add `Quizzes []Quiz` (`id`, `file`, `when`) and `Verify []string` with the rules of the spec (limits, slug, stages, instruction-file rules for `file`, single-line commands)
- [ ] 2.3 Validate each quiz file: strict YAML/JSON decode by extension, `form.ParseQuiz`, error at `quizzes[i].file` naming file, line and inner path; resolved bodies kept on the loaded manifest (`json:"-"`)
- [ ] 2.4 `kata-manifest-v2.schema.json`; serve `GET /api/v1/schemas/kata-manifest/v2.json`; schema/validator agreement test covers both versions
- [ ] 2.5 Tests: version dispatch, version-1 example unchanged, quiz and verify errors from the spec scenarios; a version-2 fixture under `backend/internal/manifest/testdata`

## 3. Versions store quizzes

- [ ] 3.1 Migration `00033_kata_quizzes.sql`: `kata_versions.quizzes jsonb NOT NULL DEFAULT '{}'`, `questionnaires.quiz_id text NULL`, partial unique index `(attempt_id, quiz_id) WHERE quiz_id IS NOT NULL AND status IN ('open','submitted')`
- [ ] 3.2 Kata sync stores the parsed quiz bodies by id when indexing a version; test with a version-2 tag

## 4. Questionnaires from kata quizzes

- [ ] 4.1 `POST /api/v1/questionnaires` with `attempt` + `quiz`: body from the version, `bad_request` for question fields or missing attempt, `unknown_quiz`, 200 with the open one, 409 `quiz_answered`; `quiz` on every read
- [ ] 4.2 Read access for users who may write the kata: kata-quiz questionnaires of attempts at it, answers only when submitted, no drafts or count; every other action stays owner-only (404)
- [ ] 4.3 Attempt detail `quizzes` (id, title, when, preferred questionnaire with status, submittedAt, id for learner and writers)
- [ ] 4.4 Tests for every scenario of the questionnaires and attempts deltas

## 5. CLI

- [ ] 5.1 `katalog questionnaire create --from-kata <quiz>` (attempt from `--attempt` or clone, no file; 200 shown as existing)
- [ ] 5.2 `katalog start`/`resume` name due `before_work` quizzes; `katalog submit` warns before the first submission about unanswered `before_submit` quizzes and names `after_pass` quizzes after a pass; `katalog status` lists quizzes
- [ ] 5.3 `katalog kata validate` prints quiz-file errors (covered by the manifest package; add a CLI test)

## 6. MCP

- [ ] 6.1 `create_questionnaire` accepts `quiz` with `attempt`; descriptions per the mcp delta; `get_attempt` passes `quizzes` through; tests

## 7. Web app

- [ ] 7.1 Shared model: `quiz` on questionnaires, `quizzes` on attempts
- [ ] 7.2 Questionnaire page: kata-quiz notice (kata named, writers can read answers); read-only view for kata writers without answer/decline/cancel/delete controls
- [ ] 7.3 Attempt page: quizzes list with title, due stage, state and link where an id is given; specs for the web-app scenarios

## 8. Workspace skills

- [ ] 8.1 `katalog-ask`: never copy answers into files or commits; the reviewer reads questionnaires directly (reverts the MR !7 instruction)
- [ ] 8.2 `katalog-start`, `katalog-resume`: create `before_work` quizzes before showing task code; `katalog-submit`: `before_submit` before the first submission, `after_pass` after a pass; no answers in files
- [ ] 8.3 `katalog-create-kata`: quizzes under `quiz/`, `when`, quiz ids in checks, expected answers in `TEACHER.md`, no `ANSWERS.md`-style checks
- [ ] 8.4 Template tests for the workspaces scenario; template set version bump so existing workspaces show as outdated

## 9. Wrap-up

- [ ] 9.1 `npx openspec validate --strict --all`; `development/dev check`
