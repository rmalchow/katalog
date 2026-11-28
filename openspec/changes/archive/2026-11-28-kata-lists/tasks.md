All paths are relative to the repository root. Read `design.md` first (Decision numbers below refer to
it). `review-requests` and `notifications` are archived. This change comes first in the site-structure
order (`docs/proposals/site-structure/changes.html`): `profile-hub` and `top-bar` build on it. Each
group ends green with `development/dev check` and, for backend groups, `development/dev test`.

## 1. Api: counts in the kata listing

- [x] 1.1 `backend/internal/katas/views.go`: `listRow` gains `AttemptsStarted`, `AttemptsPassed` and `OpenReviewRequests`; `summarySelect` gains the correlated subqueries of Decision 6; `Summary` gains `Stats Stats \`json:"stats"\``, filled by `listRow.summary()` (zeros for a draft)
- [x] 1.2 `backend/internal/katas/handlers.go`: the detail takes `stats` from the shared summary and drops its separate counts query; `Detail` no longer declares `Stats` itself
- [x] 1.3 Tests: listing item and search result carry `stats` equal to the detail's (47/19 example); draft has zeros; a private kata's counts are absent for a non-writer (the kata is absent); the number of SQL statements for `GET /api/v1/katas?limit=10` does not grow with the rows (count queries through a GORM callback or a statement counter)

## 2. Api: attempts listing

- [x] 2.1 `backend/internal/attempts/handlers.go` `List`: parse `offset` (≥ 0) and `limit` (1 to 100) like `KataAttempts`, 400 `bad_request` otherwise; without `limit` no LIMIT (drop the `100000`); `total` by `count(*)` with the same WHERE; answer `{attempts, total, nextOffset}` (Decision 5)
- [x] 2.2 `backend/internal/attempts/views.go` `KataRef`: `Summary`, `Topics` (never null), `Difficulty`, `EstimatedMinutes` from the attempted version's manifest in `h.item`
- [x] 2.3 Tests: 23 attempts paged 10/10/3 with `nextOffset` 10, 20, null; unpaged answer has all and `nextOffset` null; `limit=0`, `limit=101`, `offset=-1`, `offset=x` → 400; `state` combined with paging; kata fields from the attempted, not the latest, version
- [x] 2.4 CLI and MCP: confirm `katalog attempts` and `list_my_attempts` still list everything (existing tests green; add a fake-api assertion that no `limit` is sent)

## 3. Shared models and list helper

- [x] 3.1 `frontend/projects/shared/src/models.ts`: `KataSummary.stats` (`attemptsStarted`, `attemptsPassed`, optional `openReviewRequests`); `Attempt.kata` gains `summary`, `topics`, `difficulty`, `estimatedMinutes`; `AttemptPage` `{attempts, total, nextOffset}`
- [x] 3.2 `frontend/projects/www/src/app/lists/paged-list.ts`: `PagedList` (Decision 3) with offset and cursor fetchers, page size 10, `restore(n)` in chunks of the api maximum, `loadMore()` updating `n` with `replaceUrl`, quiet `refresh()` of the shown count, de-duplication by key, a sequence guard against stale answers
- [x] 3.3 ui-check unit tests (`paged-list.spec.ts`): first page sends `limit=10`; load more sends `offset=10&limit=10` (cursor: `after=<10th id>`) and sets `n=20`; `n=120` on the search restores with 50/50/20; invalid `n` (`15`, `10`, `abc`) shows 10; refresh keeps 20 rows and shows no error on failure; a duplicate row from a reordered page appears once

## 4. Row components

- [x] 4.1 `frontend/projects/www/src/app/lists/kata-head.ts`: title (name when empty) as stretched link, `kt-avatar` + `@handle` (linked except `katalog`, `owner` input to hide it), version line with `kt-time`, two-line clamped summary, tags (tech icons with names, `#topic`, at most four, `+N` with accessible name), difficulty, minutes (Decision 8)
- [x] 4.2 `lists/kata-row.ts` (`li[ktKataRow]`): head plus `★ n`, started, passed with text alternatives; inputs for the My katas extras (Draft / Private badge, review requests link)
- [x] 4.3 `lists/attempt-row.ts` (`li[ktAttemptRow]`): head without version line and counts, linking to `/attempts/<id>`, plus `kt-status`, `kt-progress` with `met/total`, version, `kt-time` of last activity
- [x] 4.4 Phone layout: the parts wrap at the kit row's 36rem container width as sketched in design.md; no horizontal overflow with a 60-character title and six tags
- [x] 4.5 ui-check unit tests: full catalogue row (design.md example values); untitled kata; draft row (no counts, "Draft · not published"); platform owner unlinked; owner hidden; attempt row; accessible names of the stars and `+N`; owner link is reachable by keyboard after the title link

## 5. Katas page, tabs and navigation

- [x] 5.1 `frontend/projects/www/src/app/pages/katas-layout/katas-layout.ts`: `kt-page` heading "Katas", `kt-subnav` with All (`/katas`, exact), My katas (`/katas/mine`), My attempts (`/katas/attempts`), hidden when signed out, `router-outlet` (Decision 2)
- [x] 5.2 `app.routes.ts`: the `katas` layout route with children `''`, `mine`, `attempts` before `katas/:owner/:name`, `attempts/:id` and `:handle`; titles Katas / My katas / My attempts and `authGuard` on the two own tabs; inner pages drop their own `kt-page` heading
- [x] 5.2b `app.routes.ts`: `attempts` (exact) redirects to `/katas/attempts` keeping every query parameter (Decision 1b); `attempts/:id` unchanged
- [x] 5.3 `pages/katas/`: rows via `kt-kata-row`, `PAGE = 10`, `n` bounds from 20 to 510, `PagedList`; live refresh on `kata.version.published`, `attempt.updated`, `review.posted` naming a shown kata (Decision 10); remove the inline star markup (now in the row)
- [x] 5.4 `pages/my-katas/`: `PagedList` with the cursor fetcher and `limit=10`, `n` in the URL; rows via `kt-kata-row` with Draft / Private; delete `loadCounts` and the per-kata requests; keep the "Write a kata" section
- [x] 5.5 `pages/attempts/`: `PagedList` with offset fetcher, `limit=10`, `total`; state filter navigates within `/katas/attempts` and resets `n`; rows via `kt-attempt-row`. Keep it a standalone component without its own heading so that `profile-hub` can mount it as the profile's Attempts tab
- [x] 5.6 `shell/nav.ts`: only the Attempts entry's link becomes `/katas/attempts`; groups and entries otherwise unchanged (Decision 1). `pages/attempt/attempt.html`: the breadcrumb "Attempts" links to `/katas/attempts`
- [x] 5.7 `pages/dashboard/`: Continue strip as `kt-attempt-row`s, requesting `/api/v1/attempts?state=open&limit=3`, its "all attempts" link to `/katas/attempts`
- [x] 5.8 `pages/profile/`: kata list as `kt-kata-row`s without owner
- [x] 5.9 ui-check unit tests: `nav.spec.ts` (Attempts entry links `/katas/attempts`); router test: `/attempts?state=open&n=20` lands on `/katas/attempts?state=open&n=20`, `/attempts/<id>` still opens the attempt page; layout shows tabs All, My katas, My attempts only when signed in and marks the current one; each tab requests `limit=10`; My katas makes no `/attempts` request per kata; Attempts filter change drops `n`; catalogue first page `limit=10`, load more `offset=10&limit=10` and `n=20`; dashboard requests `limit=3`

## 6. End-to-end tests (`e2e/`, run with `development/dev e2e`)

- [x] 6.1 `e2e/tests/catalogue.spec.ts`: adapt to 10 per page; publish 11 katas for a fresh owner (via `pushKata`), filter by that owner, see "Showing 10 of 11", "Load more" → 11 rows and `n=20` in the address; reload keeps 11
- [x] 6.2 New `e2e/tests/kata-lists.spec.ts` (signed in on `https://www.katalog.localhost` as suite-created users): tabs (heading, links All, My katas, My attempts, current marked, address changes, heading stays); rich row content for a published kata with an attempt (owner link to profile, `v1.0.0 · published`, counts `1 started`); My katas lists a draft with the Draft badge and shows counts without any `…/attempts` request (watch `page.on('request')`); My attempts tab shows status, progress and version and filters Open/Completed; opening `/attempts?state=open` lands on `/katas/attempts?state=open` with the Open filter chosen
- [x] 6.3 `e2e/tests/phone.spec.ts`: at 390 px the three tabs and their rows have no horizontal scroll (`scrollWidth <= clientWidth`) and the row shows title, owner and counts
- [x] 6.4 A kata with an open review request shows "1 review request" on My katas, linking to its Reviews tab
- [x] 6.5 `e2e/tests/dashboard.spec.ts`: Continue strip rows and its link to `/katas/attempts`; any spec that opens `/attempts` directly is pointed at `/katas/attempts`

## 7. Close-out

- [x] 7.1 Run `development/dev check`, `development/dev test`, `development/dev e2e`; screenshots of the three tabs at 1440 and 390 px in `e2e/screenshots/` for the owner's review
- [x] 7.2 Before archiving, re-check that the MODIFIED blocks still hold the then-current text of "Catalogue paging and order", "Attempts page", "Own katas page", "Dashboard", "Catalogue listing", "Kata stats" and "Listing own attempts" (other changes may have archived edits to them); run `npx openspec validate kata-lists --strict`
