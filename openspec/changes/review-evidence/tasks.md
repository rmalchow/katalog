Requires `kata-quizzes` to be implemented first (format version 2 with `verify`, `quiz` on questionnaires, quizzes on versions).

## 1. Push record

- [ ] 1.1 Git binary: `GET /internal/v1/repos/{id}/log?to=<sha>&not=<sha>…&limit=` answering commits (id, parents, message, changed paths with status), parents before children; tests in `internal/gitserver`
- [ ] 1.2 `repos` client method `Log`; fake in tests
- [ ] 1.3 Migration `00034_attempt_pushes.sql` (`attempt_pushes`, `attempt_push_commits`, unique `(attempt_id, commit_sha)`)
- [ ] 1.4 Post-receive observer in `internal/attempts` recording pushes and first-brought commits; errors logged, never blocking; tests for the four push-record scenarios

## 2. Submission run results

- [ ] 2.1 Migration `00035_submission_verify.sql` (`submissions.verify jsonb NULL`)
- [ ] 2.2 `POST /api/v1/attempts/{id}/submissions` accepts `verify` (source, commands by index, limits), copies command text from the version, refuses invalid input with `bad_request` before anything is tagged
- [ ] 2.3 `verify` on every submission read; attempt detail `verify` (the version's commands); tests

## 3. Platform reviewer: evidence sources

- [ ] 3.1 `aireview.Material` gains run results, timeline entries (pushes, commits, questionnaire submissions, unrecorded commits) and questionnaires; `reviewMaterial` loads them (questionnaires linked to the attempt, submitted before the submission; kata quizzes with prompts and answers, informal ones as title, submission time and answered question ids and labels only, never loading their content) and adds quiz files to `SpecialFiles`
- [ ] 3.2 `Build`: evidence sources `katalog:run/<n>`, `katalog:history`, `katalog:quiz/<id>`, `katalog:questionnaire/<n>`, fenced and numbered, in `Input.Full`, optional in the new order, whole or omitted; `reserved_name` skip for submission paths starting with `katalog:`; digest covers sources
- [ ] 3.3 Tests: timeline from the design's two-push example, forged commit date absent, late questionnaire excluded, reserved path, omission listed with `input_truncated`; an informal questionnaire's prompts and answers never appear in `Material` or the built input (only title, time, answered ids and labels)

## 4. Platform reviewer: third outcome

- [ ] 4.1 Schema: `outcome` enum and nullable `missing`; `PromptVersion` `review/2`; system prompt (evidence sources, self-reported runs, server clock, when to use `unverifiable`, run results weighed equally whatever their source)
- [ ] 4.2 Validate/normalise: unknown outcome invalid (repair once); `missing` dropped or defaulted to `other`
- [ ] 4.3 `Derive`: per-check table of design Decision 7 including `evidence_withheld`; objective rule (none not satisfied, at least one satisfied); `checks_unverifiable` flag; `Result.unverifiable`; `PreviousReview.UnverifiableChecks`
- [ ] 4.4 Details version 2 (`outcome`, `claimedOutcome`, `missing`, `input.sources`, new `parts`); per-reader filtering of informal questionnaire ids
- [ ] 4.5 Tests for every scenario of the platform-reviews delta and the design's worked-example table

## 5. CLI

- [ ] 5.1 `cmd_verify.go`: `katalog verify [<attempt>]` (commands from the api, digest, allowance state; terminal prompt; `--allow <digest>`, `verify_digest_mismatch`); allowance file in the user config dir
- [ ] 5.2 Runner: clone root, platform shell, stdin closed, per-command timeout, all commands run, output cleaned (control sequences, `~`), cut to 8 KiB head+tail with a marker
- [ ] 5.3 `katalog submit`: verify step before submitting (allowed or terminal consent; clean tree and `HEAD` only; `--no-verify`; `--verify-timeout`); stderr progress; `--json` `verify`
- [ ] 5.4 Review output and review files show three outcomes, missing evidence and sources used; version-1 details from `satisfied`
- [ ] 5.5 Tests for every cli delta scenario (fake api; commands run in a temp clone)

## 6. MCP

- [ ] 6.1 `submit` `verify` argument (source `agent`); descriptions of `submit` and `get_attempt`; server instructions name verify commands as content; tests

## 7. Web app

- [ ] 7.1 Shared models: details v2, `verify` on submissions and attempts
- [ ] 7.2 Platform review card: three outcomes with icon and label, missing evidence, "met · n couldn't be verified", flag notices, evidence-used list, run citations linking to results
- [ ] 7.3 Run results block per submission (self-reported label by source, exit code, timeout, duration, collapsed output)
- [ ] 7.4 Questionnaire page notice for linked questionnaires; component specs for the web-app scenarios

## 8. Kata checks

- [ ] 8.1 Input: verify commands, quizzes and quiz files in the required part
- [ ] 8.2 Prompt: checkability against review evidence; `needs_verify` rule (category checkability, advice) in schema/kinds; unsafe verify commands as safety flags
- [ ] 8.3 Tests for the kata-checks delta scenarios (rule validity, needs_verify, quiz-order check, unsafe verify)

## 9. Workspace skills

- [ ] 9.1 `katalog-submit`: verify consent flow (`katalog verify`, show verbatim, ask, `--allow`; MCP: run after consent, report via `verify`; never edit commands; decline = submit without)
- [ ] 9.2 `katalog-review`: "can't be verified" is not a failure; explain missing evidence; offer running verify and resubmitting when run output was missing
- [ ] 9.3 Template tests; template set version bump

## 10. Wrap-up

- [ ] 10.1 `npx openspec validate --strict --all`; `development/dev check`
