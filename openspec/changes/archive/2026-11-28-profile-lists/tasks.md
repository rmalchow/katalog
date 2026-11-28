## 1. Api: workspace listing

- [x] 1.1 `backend/internal/workspaces/handlers.go` `List`: parse `q` (at most 500 characters), `outdated` (`true`/`false`), `offset` (≥ 0) and `limit` (1 to 100); 400 `bad_request` otherwise; filter and page the caller's workspaces in memory (Decision 2) and answer `total` and `nextOffset` always; without parameters every workspace, newest first
- [x] 1.2 Handler test: words over name, persona and agent name and title (case-insensitive); `outdated=true|false`; `limit`, `offset`, `offset` past the end; `total`/`nextOffset`; each invalid parameter 400
- [x] 1.3 CLI and MCP: no code change; `katalog workspace status` and `katalog workspace regenerate` and `katalog setup` tests stay green

## 2. Frontend: models

- [x] 2.1 `frontend/projects/shared/src/models.ts`: the workspace listing page `{workspaces, total, nextOffset}`

## 3. Frontend: Katas tab

- [x] 3.1 `pages/profile/katas.ts`: content in `kt-section` "Katas"; `kt-filter-bar` with the search box, Language, Tool, Topic, Difficulty, Max minutes and the order of `/katas/mine` via `lists/list-filters.ts`, facets from `/api/v1/katas/facets` with `owner=<handle>` and `q`; `PagedList` with offset paging (`offset`, `limit=10`, `total`) instead of `after`; "No katas match." with Clear; filters and `n` in the tab's address
- [x] 3.2 ui-check unit tests: first request `owner=alice&offset=0&limit=10` and "Showing 10 of 12"; `/alice/katas?q=pool&language=go&sort=title` requests those and fills the form; facet request `field=language&term=r&owner=alice&q=pool`; nothing-matches with Clear to `/alice/katas`; drafts marked on the own profile

## 4. Frontend: Workspaces tab

- [x] 4.1 `pages/profile/workspaces/workspaces.ts`: content in `kt-section` "Workspaces" with "New workspace" in its actions; search box ("Filter your workspaces") and segmented All / Outdated / Up to date (`outdated=true|false`); `PagedList` with offset paging; "No workspaces match." with Clear; `q`, `outdated` and `n` in the address; `workspace.updated` refreshes without dropping loaded rows
- [x] 4.2 ui-check unit tests: first request `offset=0&limit=10`, "Showing 10 of 12", Load more to `?n=20`; `/bob/workspaces?q=coach&outdated=true` requests those and fills the controls; nothing-matches with Clear; live refresh keeps filters and `n`

## 5. End-to-end tests (`e2e/`, `development/dev e2e`)

- [x] 5.1 New `e2e/tests/profile-lists.spec.ts`: `alice` with a Go kata, a Rust kata and a draft filters `/alice/katas` by Language `go` via its suggestion, the address carries `language=go`, reload keeps it, Clear returns all three; `bob` sees the filter bar on `/alice/katas` without the draft; `bob` with two workspaces searches `/bob/workspaces` by persona title and chooses Outdated
- [x] 5.2 `e2e/tests/phone.spec.ts`: at 390 px both tabs' filter bars wrap without horizontal scroll

## 6. Close-out

- [x] 6.1 Run `development/dev check`, `development/dev test`, `development/dev ui-check`, `development/dev e2e`; screenshots of both tabs with active filters at 1440 and 390 px in `e2e/screenshots/` for the owner's review
- [x] 6.2 Before archiving, re-check that the MODIFIED blocks still hold the then-current text of "Profile page", "Workspace pages" and "Reading workspaces" (in particular after `settings-tabs` is archived); run `npx openspec validate profile-lists --strict`
