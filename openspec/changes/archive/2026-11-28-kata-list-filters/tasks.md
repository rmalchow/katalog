All paths are relative to the repository root. Read `design.md` first (Decision numbers below refer to
it). If `profile-hub` has not been archived yet, coordinate on `frontend/projects/www/src/app/pages/attempts/attempts.ts`:
`profile-hub` turns its hard-coded `PATH` into an input; this change builds on that input. Each group ends
green with `development/dev check` and, for backend groups, `development/dev test`.

## 1. Api: shared pieces

- [x] 1.1 Make the word splitter (the search's `wordRun`, at most 32 words), the per-field facet value SQL (`facetValueSet`) and the browse orders (`browseOrder`) usable from `katas` and `attempts` without an import cycle (a small shared package, e.g. `backend/internal/listing/`, or exported from the lowest package); the search uses the same code afterwards and its tests stay green
- [x] 1.2 A helper that turns `q` into `AND (name ILIKE ? OR title ILIKE ? OR summary ILIKE ?)` per word (Decision 2); unit tests: `pool`, `worker channels`, `Pool`, `a & !b`, 33 words (only 32 used), 501 characters rejected

## 2. Api: kata listing

- [x] 2.1 `backend/internal/katas/handlers.go` `List`: parse `q`, `maxMinutes` (1 to 10000), `sort` (`newest`, `title`, `popular`, `stars`), `offset` (≥ 0); 400 `bad_request` for invalid values, for `after` with `offset`, and for `after` with a `sort` other than `newest` (Decision 4)
- [x] 2.2 Apply the filters to the existing WHERE (drafts drop out of classification and `maxMinutes` filters through the LEFT JOIN, Decision 3), the order from 1.1 with the draft fallbacks (title → name, no stars, no learners), and with `offset` a `count(*)` with the same WHERE answering `total` and `nextOffset`; without the new parameters the answer is unchanged
- [x] 2.3 Handler tests: each spec scenario of "Catalogue listing" (offset paging 10/2 with `total` 12; cursor answer without `total`; words in name/title/summary incl. a draft by name; draft excluded by `language`; title order with a draft; 400s for `sort=title&after`, `after&offset`, `maxMinutes=0`, `offset=-1`, 501-character `q`); a private kata matches `q` for its writer only; the statement count for `limit=10&offset=0&sort=popular` does not grow with the rows

## 3. Api: listing facets

- [x] 3.1 New `backend/internal/katas/facets.go`: `GET /api/v1/katas/facets` (route in `katas/routes.go`), parameters and validation as the search facets plus the listing's filters; values over the listing's WHERE with the field's own filter cleared, counted per kata; order prefix-first, count, alphabetical (Decision 6)
- [x] 3.2 Tests: the spec scenarios (own private kata counted for `alice`, not for `bob`; drafts contribute nothing; `q` narrows the count; own filter ignored; `field=maxMinutes` 400); count equals the listing's `total` for the same filters plus the value

## 4. Api: attempts listing and facets

- [x] 4.1 `backend/internal/attempts/handlers.go` `List`: parse `q`, `language`, `tool`, `topic`, `difficulty`, `maxMinutes`, `owner` (handle or `katalog`, case-insensitive), `status` (the four statuses) and `sort` (`activity`, `started`, `title`); filters on the attempted version's manifest (`v.manifest`) and the kata's owner (`ku.handle` / `kr.owner_id IS NULL`); orders as in Decision 5 with `a.id DESC` as tie-break; `total` counted with the same WHERE (the count query gains the joins it now needs)
- [x] 4.2 New `backend/internal/attempts/facets.go`: `GET /api/v1/attempts/facets` behind `RequireUser` (route in `attempts/routes.go`, registered so that it wins over `/api/v1/attempts/{id}`), values from the attempted versions, owner values from the attempted katas, counted per attempt
- [x] 4.3 Tests: every spec scenario of "Listing own attempts" and "Attempt facets" (needs corrections; filters of the attempted, not the latest, version; words; title order; 400 for `status=done`, `sort=newest`; owners of open attempts with counts; another learner's attempts never counted; `field=status` 400; anonymous 401); a request without the new parameters returns the same JSON as before
- [x] 4.4 CLI and MCP: no code change (Decision 9); the existing `katalog attempts` and `list_my_attempts` tests stay green

## 5. Frontend: shared filter helper and models

- [x] 5.1 `frontend/projects/shared/src/models.ts`: the kata listing page `{katas, total?, nextOffset?}`, `AttemptSort` (`activity` | `started` | `title`), `AttemptStatus` for the `status` parameter
- [x] 5.2 Extract from `frontend/projects/www/src/app/pages/katas/katas.ts` into `frontend/projects/www/src/app/lists/list-filters.ts`: URL keys ↔ form, `submit()`, `clear()` (keeps the order), `sortBy()`, the normalisers and chip display functions, and a facet source parameterised by endpoint, fixed context (e.g. `owner=<me>`) and whether `q` is sent (Decision 11); the All tab uses it with identical behaviour (its existing unit tests unchanged and green)
- [x] 5.3 ui-check unit tests for the helper: committing a value navigates with the other keys and without `n`; clear keeps `sort`; default order omitted from the address; facet request carries the fixed context, never `sort`, `n` or `offset`, and `q` only when configured

## 6. Frontend: the tabs

- [x] 6.1 `pages/my-katas/`: `kt-filter-bar` with search box ("Filter your katas"), Language, Tool, Topic, Difficulty, Max minutes and the sort control Newest / Title / Popular / Most starred shown also with text; `PagedList` switches to offset paging (`offset`, `limit=10`, `total`); facets from `/api/v1/katas/facets` with `owner=<me>` and `q`; "No katas match." with Clear when filtered; the "Write a kata" section stays
- [x] 6.2 `pages/attempts/`: the same bar with Owner added; the segmented control All / Open / Needs corrections / Completed (`state=open|needs_corrections|completed`, the latter two mapped to `status=needs_corrections` and `state=completed` in the request, Decision 7); sort Last activity / Started / Title; facets from `/api/v1/attempts/facets` with `q` and the chosen state or status; works under the base path input (`/katas/attempts` and, with `profile-hub`, `/<handle>/attempts`)
- [x] 6.3 `pages/katas-layout/katas-layout.ts`: remember each tab's last query string without `n` from router events inside the layout and build the tab links from it (Decision 10); links stay real `href`s
- [x] 6.4 ui-check unit tests: My katas first request `owner=<me>&offset=0&limit=10` and "Showing 10 of 12"; `/katas/mine?q=pool&language=go&sort=title` requests those and fills the form; order offered with text; facet request `field=language&term=r&owner=alice&q=pool`; nothing-matches text with Clear. My attempts: `state=needs_corrections` requests `status=needs_corrections`; title order with text; owner facet carries `state=open`; live refresh keeps filters and `n`. Layout: All → My attempts → All → My attempts restores `?state=needs_corrections&language=go` without `n`; a first visit to My katas from `/katas?language=go` is bare

## 7. End-to-end tests (`e2e/`, run with `development/dev e2e`)

- [x] 7.1 New `e2e/tests/kata-list-filters.spec.ts`, with suite-created users and katas (via the existing `pushKata` helpers): `alice` with a Go kata, a Rust kata, a private kata and a draft; on `/katas/mine` type into Language, see only her own languages with counts, choose `go`, see only the Go kata and `language=go` in the address; reload keeps it; search `pool` narrows; Title order reorders; Clear returns to all four rows
- [x] 7.2 Same file: `bob` with an open, a needs-corrections (review posted with `needs_work`) and a passed attempt; on `/katas/attempts` choose Needs corrections, then filter by Owner `alice` via its suggestion; the address carries `state=needs_corrections&owner=alice`; switch to All and back and the filters are still there
- [x] 7.3 `e2e/tests/phone.spec.ts`: at 390 px the filter bars of My katas and My attempts wrap without horizontal scroll (`scrollWidth <= clientWidth`)
- [x] 7.4 Adapt `e2e/tests/kata-lists.spec.ts` where it relied on My katas having no filter bar or on bare tab links

## 8. Close-out

- [x] 8.1 Run `development/dev check`, `development/dev test`, `development/dev e2e`; screenshots of My katas and My attempts with active filters at 1440 and 390 px in `e2e/screenshots/` for the owner's review
- [x] 8.2 Before archiving, re-check that the MODIFIED blocks still hold the then-current text of "Katas page", "Own katas page", "Attempts page", "Catalogue listing" and "Listing own attempts", and that `profile-hub`'s "Own profile tabs" (if archived first) still reads true with the filter bar on `/<handle>/attempts`; run `npx openspec validate kata-list-filters --strict`
