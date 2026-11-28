All paths are relative to the repository root. Read `design.md` first: Decisions 1, 3, 6, 8 and 9 are the
contract the three groups share, so [cli], [mcp] and [skills] can be built in parallel from it. No api change
is needed (Decision 1). This is a **no-testing run**: tests are written so that `go vet ./...` compiles them
and are **not run**; such tasks say "write, do not run (no-testing run)" and are marked done with "(written,
not run)". Builds only: `cd backend && go build ./... && go vet ./...` and
`npx openspec validate review-delivery --strict`. Never edit `backend/internal/workspaces/core/files/AGENTS.md.tmpl`
or `backend/internal/cli/{cmd_auth.go,oauth.go,oauth_test.go,fakeas_test.go}` (owner-staged).

## 1. [cli] Types and the exclude file

- [x] 1.1 `backend/internal/cli/cmd_attempt.go`: `reviewView` gains `ID`, `Reviewer`, `Summary`, `CreatedAt`, `Details *reviewDetails`; `submissionView` gains `AIReview`; `attemptItem` gains `PassedTrust *string` (Decision 1)
- [x] 1.2 `backend/internal/cli/cmd_review.go`: `aiReviewState` and `reviewDetails` (CLI-side copies of the fields of `aireview.Details` that are rendered; no import of `internal/attempts`)
- [x] 1.3 `backend/internal/cli/git.go`: `ensureExclude(dir)` via `git rev-parse --git-path info/exclude`, appending `/.katalog/` once (Decision 7); call it from `cloneAttempt` after the clone and from `runResume` next to `configureHelper`

## 2. [cli] Review files

- [x] 2.1 `backend/internal/cli/reviewfiles.go`: `writeReviewFiles` (ensure exclude, skip and warn on tracked paths from `git ls-files -- .katalog`, write `<n>.server_ai.md` and `.json` through temp file and rename only when content differs, warnings instead of failures) (Decision 6)
- [x] 2.2 `renderReviewMarkdown` for the CLI: the header, the facts list, notice and low-confidence paragraphs, objectives met/not met with checks, evidence and rejected evidence, recommendations in api order, flags, input; every model-written line blockquoted; UTC times; empty sections omitted (Decision 8)
- [x] 2.3 Tests in `backend/internal/cli/reviewfiles_test.go`: golden `testdata/2.server_ai.md` for Decision 8's review; quoted `## heading`/`<script>` model text; JSON file equals the api object; unchanged mtime on a second write; tracked file not overwritten with a warning; `ensureExclude` once, existing lines kept, missing `info/`, no trailing newline, idempotent; clean `git status --porcelain` after writing (written, not run)

## 3. [cli] Commands

- [x] 3.1 `review request --ai [<attempt>] [--wait] [--timeout]`: POST to the latest submission, "requested"/"already running" wording, disclosure line, usage errors (`--message` with `--ai`; `--wait`/`--timeout` without `--ai`), hints for `ai_off` and quota codes (Decision 2); usage string updated
- [x] 3.2 `waitAIReview` shared by `review request --ai --wait` and the new `review wait [<attempt>] [--submission] [--timeout]`: 50 s rounds, 100 s default, round timeout wait + 10 s, outcomes and exit codes of Decision 3 (`no_platform_review` for state `none`), files written on `done`
- [x] 3.3 New `review show [<attempt>] [--submission]`: attempt detail + state, rendering of Decision 4, files written, `--json` with `reviews` and `reviewFiles`
- [x] 3.4 `showStatus`: platform review suffixes per submission, `passed (<trust>)`, files written when cloned here, `platform review: <path> (<n> recommendations)`, `--json` `reviewFiles` (Decision 5); `resume` inherits it
- [x] 3.5 `runSubmit`: one `GET …/ai-review?wait=0` after submitting, the "Next" lines of Decision 5's table, disclosure on `on_submit`, warning on failure, `--json` `aiReview`
- [x] 3.6 `backend/internal/cli/fakeapi_test.go`: `POST|GET /api/v1/submissions/{id}/ai-review` with a scriptable state sequence and honoured `wait`, `aiReview`/`details`/`passedTrust` in the attempt view (do not touch `fakeas_test.go`)
- [x] 3.7 Tests in `backend/internal/cli/review_test.go` (and `main_test.go` helpers as needed): request (body, output, already running, `ai_off` exit 1, usage errors exit 2 without requests); wait (done after two rounds, still running at timeout exit 0, failed exit 1 with code in the JSON envelope, none exit 1, `wait=50` per round); show (met/unmet, rejected evidence, notice, low confidence, JSON fields); status (suffixes, trust, files, `reviewFiles`); submit (every row of Decision 5's table, GET failure warns and exits 0) (written, not run)

## 4. [mcp] Tools

- [x] 4.1 `backend/internal/mcpserver/tools.go`: `request_ai_review` (writer, `addNoted` with the disclosure and the `wait_for_review` hint) and `wait_for_review` (reader, `Wait *int` 0–110 default 50, `api.doWithin` with `wait*waitUnit+waitGrace`, notes per state) (Decision 9)
- [x] 4.2 Descriptions: `descRequestAIReview`, `descWaitForReview`, additions to `descGetAttempt` and `descPostReview`, one sentence in the server instructions; both new descriptions end with `safety`
- [x] 4.3 `backend/internal/mcpserver/fakeapi_test.go`: the ai-review endpoints; tests in `tools_test.go`: eighteen tools with `wait_for_review` read-only; `request_ai_review` path and note; `ai_off` tool error; `wait_for_review` default `wait=50`, explicit `wait=0`, `300` → `bad_request` without an api call, slow answer still returned (shortened `waitUnit`), notes per state; description wording (write, do not run (no-testing run)) (written, not run)

## 5. [skills] Templates

- [x] 5.1 `backend/internal/workspaces/core/skills/katalog-submit/SKILL.md.tmpl`: step 5 as Decision 10 (on_submit: disclosure once, `katalog review wait` / `wait_for_review`; on_request: offer, `katalog review request --ai --wait` / `request_ai_review` + `wait_for_review`; otherwise own review)
- [x] 5.2 `backend/internal/workspaces/core/skills/katalog-review/SKILL.md.tmpl`: "A platform review first", "Teach from it, never fix" (one recommendation at a time after `needs_work`, path and lines, never the fix, low confidence → suggest a human review), today's steps as "Your own review" only when off or failed; step 8 wording of Decision 11; keep every phrase the existing render tests assert (`katalog-ask`, `katalog open`, `show_in_browser`, `objective`, `.katalog/workspace.json`, `katalog review request`, `request_human_review`)
- [x] 5.3 `backend/internal/workspaces/core/skills/katalog-resume/SKILL.md.tmpl`: step 3 reads the newest `.katalog/reviews/` file after `katalog status`
- [x] 5.4 Append the `AGENTS.md.tmpl` suggestions of Decision 12 (framing sentence, concepts bullet, Tools row, skill-list line) under a new heading `## Addition (2026-11-28, change review-delivery): platform reviews` to `/tmp/claude-1000/-home-rm-Git-gitlab-rand0m-me-share-katalog/ada9443a-bfc7-4779-9182-839d2f0930c7/scratchpad/questionnaires-agents-md.md` with `cat >> … <<'EOF'` (read it first; never overwrite it; do not edit `AGENTS.md.tmpl`)
- [x] 5.5 Tests in `backend/internal/workspaces/render_test.go`: the skill assertions of the Platform review guidance scenarios, `katalog-resume` names `.katalog/reviews/`, `katalog-review` names a human review for low confidence; `AGENTS.md` framing names platform reviews before the persona (expected to fail until the owner applies 5.4) (write, do not run (no-testing run)) (written, not run)

## 6. Verify and gate

- [x] 6.1 `cd backend && go build ./... && go vet ./...`
- [x] 6.2 `npx openspec validate review-delivery --strict` exits 0
- [x] 6.3 Handed to the owner (AGENTS.md.tmpl is owner-staged; archived without it in the no-testing run): apply the suggested `AGENTS.md.tmpl` lines from 5.4, then run the test suite; the `AGENTS.md` assertion of 5.5 must pass (Decision 12)
