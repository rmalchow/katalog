All paths are relative to the repository root. Read `design.md` first. Implement after `notifications`
(types and `Notify`) and `kata-page-layout` (tab row, Stats card). Archive after `kata-stars`: the
MODIFIED `Command-line client` in `specs/cli/spec.md` starts from its text. Each group ends green with
`development/dev check` and, for backend groups, `development/dev test`.

## 1. Migration and service

- [x] 1.1 `backend/migrations/00015_review_requests.sql`: table and indexes of Decision 2; Down drops it
- [x] 1.2 `backend/internal/attempts/requests.go`: `Request` (learner only, latest submission, `already_reviewed`, `no_reviewer`, idempotent via the partial unique index, withdraw the earlier open request), `Withdraw` (`request_closed`), views
- [x] 1.3 `review.go`: a `human` review answers the open request in the same transaction
- [x] 1.4 Notifications: register `review_requested`, `review_posted`, `request_withdrawn` with their defaults and renderers; `Notify` in the request, withdraw and review transactions (no `request_withdrawn` for automatic withdrawal); poke after commit
- [x] 1.5 Events `review.requested`, `review.request.withdrawn` to learner and writers
- [x] 1.6 Tests: the walkthrough table of Decision 3 step by step, concurrent double POST, AI review does not answer, notifications and events per step, rollback

## 2. Endpoints and views

- [x] 2.1 `routes.go`/`handlers.go`: `POST /api/v1/submissions/{id}/review-requests`, `DELETE /api/v1/review-requests/{id}`, `GET /api/v1/katas/{owner}/{name}/review-requests` (state, paging; 404 when the kata is not readable), `GET /api/v1/review-requests?for=me`
- [x] 2.2 `views.go`: `SubmissionView.ReviewRequest`, attempt kata `humanReviewers`
- [x] 2.3 `backend/internal/katas/`: `stats.openReviewRequests` by SQL
- [x] 2.4 Tests: error codes (403, 404, 409 ×4, 400), queue filters and paging, private kata 404, `for=me` for owner and admin

## 3. CLI and MCP

- [x] 3.1 `backend/internal/cli/cmd_review.go`: `review request [<attempt>] [--message]`, `review requests [--kata]`; usage and command list
- [x] 3.2 CLI tests against the fake api: request from the folder, nothing submitted → exit 1, 409 → exit 1, `--json`, list for me and per kata
- [x] 3.3 `backend/internal/mcpserver/tools.go`: `request_human_review` (UUID validation, description per Decision 10); tool count 10 in tests

## 4. Guides

- [ ] 4.1 `backend/internal/workspaces/core/files/AGENTS.md.tmpl` and `core/skills/katalog-review/SKILL.md.tmpl`: human review paragraph and step, consent first — SKILL.md.tmpl done; AGENTS.md.tmpl paragraph (owner: file is in the staged index)
- [x] 4.2 `render_test.go`: the review skill names `katalog review request` and `request_human_review`

## 5. Web

- [x] 5.1 `pages/kata/reviews.ts` and route; tab `{label: 'Reviews (n)', versioned: false}` in `kata.ts`; open then answered lists, load more, sign-in for visitors, live refresh
- [x] 5.2 `pages/kata/sidebar.ts`: open-requests count linking to the tab
- [x] 5.3 `pages/attempt/`: request control (message, visibility note, hidden when `humanReviewers` false), state per submission, withdraw with confirmation, request shown above the review form for writers, live refresh keeping input
- [ ] 5.4 Specs; on the stack: `bob` requests from the CLI, `alice` sees inbox, email in Mailpit, Reviews tab, answers on the attempt page; `bob` sees `review_posted` — unit specs and e2e done; CLI request and Mailpit on the stack (owner)
- [x] 5.5 `pages/kata/overview.html`: the summary becomes `<kt-section heading="Summary">` above "Instructions" (keep `data-testid="summary"`, Decision 13); spec in `kata.spec.ts`/overview spec: the section and its heading render, the header has no summary
- [x] 5.6 Draft layout (Decision 12): `kata.html` shows `kt-subnav` for drafts too; the "Publish this draft" section moves from the shared content column into the Overview tab for drafts (no version content request); Reviews tab offered on drafts to writers, with an empty state in `reviews.ts`; sidebar unchanged (zeros from `stats`); the draft still opens on Files. Specs: draft renders tabs Overview/Files/Reviews, sidebar, guidance only on Overview, no `/versions/` request, empty Reviews state
- [x] 5.7 `e2e/tests/kata-page.spec.ts` (Playwright, run on the stack): published kata's Overview has a "Summary" heading with the summary above "Instructions"; a pushed draft of the signed-in author shows the tab row (Overview, Files, Reviews) with Files current and the sidebar (Stats with 0 attempts, About with the short link and clone command); its Reviews tab shows the empty state; its Overview shows the clone command and `git tag v1.0.0 && git push origin v1.0.0`; update `delete-draft.spec.ts` if it relied on the guidance being on Files
