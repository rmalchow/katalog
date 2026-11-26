All paths are relative to the repository root. Read `design.md` first: offset over cursor (Decision
1), parameter ranges and `nextOffset` (2), what `total` counts (3), the stable ranking with the
complete full-text list and its window query (4), the browse orders and their SQL (5), consistency
between pages (6), the response shape (7), CLI (8), MCP (9), the kit pager (10), the catalogue page
(11), the two-line row (12) and the tests (13). Each group ends green: `development/dev check`
(backend and `ui-check`) and, for groups 1–3, `development/dev test`.
**No new dependencies, no migration, no configuration.**

**When to implement.** This change follows the changes in flight on the same files:

- Start only after **`live-events`** (being implemented; edits the shell and `models.ts`) and
  **`tech-icons`** (edits the catalogue page `frontend/projects/www/src/app/pages/katas/` and its
  rows) have landed. Group 5 builds on the catalogue page as `tech-icons` leaves it; keep its
  `[media]` and apply design.md Decision 12 around it.
- If **`kata-export`**'s kit group (`frontend/projects/shared/src/kit/data/list.ts`,
  `data.spec.ts`) has landed, rebase onto it; otherwise keep this change's edits to `data.spec.ts`
  additive (new `describe` block) so either order merges cleanly.
- Spec archive order: no constraint. The MODIFIED requirements (`search` Kata search, Search
  parameters, Rank fusion; `cli` Search; `mcp` Tools) are modified by no change in flight, and the
  web-app requirement is ADDED (design.md "Archive order and coordination").

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 backend: search paging, total, browse order (opus)
         2 cli: --offset, --sort, summary and hint (sonnet)
         3 mcp: search_katas offset and sort (sonnet)
         4 shared kit: kt-more total, models, /_kit (sonnet)
wave 2:  5 catalogue page: paging, URL state, order control, two-line row (opus; needs 4; its smoke needs 1)
wave 3:  6 verification on the stack (sonnet; needs all)
```

## 1. Backend: search paging, total, browse order (opus) — `backend/internal/search/{params.go,params_test.go,service.go,fulltext.go,fusion.go,fusion_test.go,handlers_test.go,paging_integration_test.go}`

- [x] 1.1 `params.go`: `Params` gains `Offset int` and `Sort string`; `offset` integer 0–500 (default 0, message "offset must be an integer from 0 to 500"); `sort` one of `newest|title|popular` (default `newest`, "sort must be newest, title or popular"); `sort` given together with a non-empty `q` → error "sort applies only without q". The facet endpoint's reuse of `parseParams` must ignore `offset` and `sort` (drop them from the copied values like `limit` and `q`)
- [x] 1.2 `service.go`: `Response` gains `Total int` (`json:"total"`) and `NextOffset *int` (`json:"nextOffset"`, no `omitempty`); `nextOffset` rule of design.md Decision 2 computed from the requested `limit`, never from `len(results)`; `NoMatch` → `total` 0, `nextOffset` null
- [x] 1.3 `fulltext.go` browse mode: `byFilters(ctx, db, f, sort, offset, limit) (ids, total)`; the three ORDER BYs of Decision 5 (`newest` `k.id DESC`; `title` `lower(coalesce(nullif(v.manifest->>'title',''), r.name)), k.id DESC`; `popular` the 90-day distinct-learner `LEFT JOIN` over `attempts` and `repositories`, `coalesce(p.learners,0) DESC, k.id DESC`); `LIMIT/OFFSET`; `total` from `count(*)` over the same `filterSQL` (a second query or `count(*) OVER ()`, but `total` must also be right when `offset` ≥ total, where a window count returns no row)
- [x] 1.4 `fulltext.go` search mode: `fullText` becomes the window query of Decision 4 (`row_number() OVER (ORDER BY ts_rank DESC, k.id DESC)`, `count(*) OVER ()`, `WHERE rank <= offset+limit OR id IN semanticIds`), returning `(id, rank)` pairs and the match count; the full-text match count must be obtained even when the window returns no row (offset beyond the end); `service.go` runs `semantic` first, then `fullText`; `candidates` stays 50 for the semantic list only
- [x] 1.5 `fusion.go`: `fuse` takes `(id, rank)` pairs for both lists (semantic ranks are slice positions + 1 as today) and no limit; `Search` slices `[offset : offset+limit]` after fusion; `total` with `q` = full-text matches + semantic candidates that are not full-text matches; update the `ponytail:` comment
- [x] 1.6 `params_test.go`: table for `offset` (−1, 501, `x` → error; 0, 500 ok), `sort` (each value; `rating` → error; with `q` → error; default `newest`)
- [x] 1.7 `fusion_test.go`: explicit ranks with gaps; the worked example of design.md Decision 4 sliced at offsets 0, 2, 4 equals one unpaged fusion
- [x] 1.8 `paging_integration_test.go` (`dbtest.New`, `workedExample`): the browse table of Decision 2 (`limit=2` at 0, 2, 4, 6); concatenated pages equal `limit=50` for each `sort`; `title` order; `popular` with seeded attempts (two by `bob` and one by `dave` at `go-worker-pool`, one by `bob` at `rust-threads`, one older than 90 days that must not count); 60 extra katas sharing a word reach full-text position 60 with `offset=50&limit=10`; `total` equals the facet count for `topic=concurrency`; `forMe` lowers `total`; unknown owner → `total` 0; every search delta scenario
- [x] 1.9 `handlers_test.go`: 400 cases through the handler (`offset=501`, `sort=title&q=x`); with the stub semantic source, `total` is the union size and pages are slices of the unpaged order; `semantic` `unavailable` → `total` is the full-text count; JSON has `"nextOffset":null` at the end (not omitted)

## 2. CLI: `--offset`, `--sort`, summary and hint (sonnet) — `backend/internal/cli/{cmd_attempt.go,e2e_test.go,flags_test.go}`

- [x] 2.1 `cmd_attempt.go` `runSearch`: pass-through flags `offset` ("skip this many `results` (0–500)") and `sort` ("without search words: newest (default), title or popular"), unvalidated like the others
- [x] 2.2 Human output per design.md Decision 8: the result struct reads `Total` and `NextOffset *int`; summary `katas 1–20 of 61 (semantic search: off)` (positions `offset+1`…`offset+len`); `more results: --offset N` when `nextOffset` is set; `no further pages; narrow the search to see the rest` when it is null but fewer than `total` are reached; empty page beyond the end prints `no katas found` and `0 of 61 katas at offset 200`; `--json` unchanged
- [x] 2.3 Tests: flags forwarded (`offset=20`, `sort=title`); summary and hint against a fake api answer with `total` 61 / `nextOffset` 20; no hint when `nextOffset` null and all reached; the cap line; `--json` carries `total`/`nextOffset` untouched; `--help` lists both flags

## 3. MCP: `search_katas` offset and sort (sonnet) — `backend/internal/mcpserver/{tools.go,tools_test.go}`

- [x] 3.1 `tools.go`: `searchKatasIn` gains `Offset int` (`json:"offset,omitempty"`, schema text of design.md Decision 9) and `Sort string` (`json:"sort,omitempty"`); forwarded when non-zero/non-empty; `descSearchKatas` gains the paging sentence of Decision 9
- [x] 3.2 `tools_test.go`: the scenario "Search next page" (`language=go`, `offset=20`, `sort=popular` forwarded; result carries `total` and `nextOffset` from the fake api); `offset` 0 and empty `sort` are not sent

## 4. Shared kit: `kt-more` total, models, `/_kit` (sonnet) — `frontend/projects/shared/src/kit/data/{more.ts,data.spec.ts}`, `frontend/projects/shared/src/models.ts`, `frontend/projects/www/src/app/pages/kit/{kit.html,kit.ts}`

- [x] 4.1 `more.ts`: optional input `total: number | null` (default `null`); text "Showing {shown}" without, "Showing {shown} of {total}" with; doc comment updated (cursor pager, or offset pager with a total)
- [x] 4.2 `models.ts`: `SearchResponse` gains `total: number` and `nextOffset: number | null`; a `SearchSort = 'newest' | 'title' | 'popular'` type (additive edit; `live-events` also edits this file)
- [x] 4.3 `data.spec.ts` (new `describe` block, additive): "Showing 20" without total, "Showing 20 of 134" with
- [x] 4.4 `/_kit`: the pager section shows both variants; the kit spec's no-request assertion still holds

## 5. Catalogue page (opus) — `frontend/projects/www/src/app/pages/katas/{katas.ts,katas.html,katas.spec.ts}`

- [x] 5.1 `katas.ts`: inputs `sort` and `n`; `params()` stays the search parameters (text keys + `forMe`) and feeds the facets unchanged; a separate `order()` (valid `sort`, else `newest`) and `shown()` (valid `n`: multiple of 20 in 40–520, else 20); the searching `effect` keys on `params()` and `order()` only, not `n`; the search request adds `sort` only when there is no `q` and the order is not `newest`
- [x] 5.2 `katas.ts` loading per design.md Decision 11: initial/restore fetch of `shown()` rows in sequential chunks of ≤ 50 (`offset`, `limit`), stopping at `nextOffset` null; `loadMore()` requests `offset = rows.length`, `limit = 20`, appends dropping kata ids already shown, then `router.navigate` with the same query params plus `n` and `replaceUrl: true`; the semantic-unavailable notice stays once any loaded page reported `unavailable`; a failed "Load more" keeps the rows and shows `kt-error-alert`/retry above the foot (same offset); sequence numbers drop stale answers as today
- [x] 5.3 `katas.ts` navigation: `submit()` and `clear()` keep `sort` (Clear removes text and filters, not the order) and never carry `n`; choosing an order navigates with the current search parameters, the new `sort` (omitted for `newest`) and no `n`
- [x] 5.4 Scroll restoration on back (Decision 11 step 4): take the position from the router's `Scroll` event and apply it with `ViewportScroller.scrollToPosition` after the restoring requests rendered; drop this if the router's own restoration already lands correctly in a manual check on the stack
- [x] 5.5 `katas.html`: `kt-segmented` label "Sort", options Newest / Title / Popular, in the filter bar's band after the filters, rendered only while the URL has no `q`; `<kt-more foot [shown]="rows().length" [total]="response total" [hasMore]="nextOffset !== null" [busy]="loadingMore()" (more)="loadMore()" />`; when `nextOffset` is null and rows < total, a muted "narrow the search to see more" next to the count
- [x] 5.6 `katas.html` rows: the two-line layout of design.md Decision 12 on top of `tech-icons`' row (title + muted owner · version on line 1; summary on line 2; `[end]` difficulty badge, minutes, draft badge); licence, languages and topics leave the row; any page styles stay in the component's `styles`
- [x] 5.7 `katas.spec.ts`: existing cases kept (adapted to `limit: 20`); every scenario of the web-app delta: first request `limit=20` and "Showing 20 of 61"; load more requests `offset=20`, appends, URL `n=40` with `replaceUrl`; `n=120` restores with three requests (50, 50, 20); order choice navigates to `sort=title`; with `q` no segmented control and no `sort` in the request; filter change drops `n`; no load-more control and the narrowing hint when `nextOffset` null below `total`; facet request without `sort`/`n`/`offset`; duplicate kata id dropped on append

## 6. Verification on the stack (sonnet)

- [x] 6.1 `development/dev check`, `development/dev test`, `npx openspec validate catalogue-paging --strict` pass
- [x] 6.2 Through Traefik against the seed: `curl -s 'https://www.katalog.acmealias.org/api/v1/search/katas?limit=1'` has `total` ≥ 1 and `nextOffset` 1 or `null` as the seed's size implies; `offset=501` and `q=x&sort=title` answer 400; `sort=popular` and `sort=title` answer 200; `offset=500` answers 200 with `results` `[]` and `nextOffset` `null`
- [x] 6.3 `katalog search --limit 1 --instance https://www.katalog.acmealias.org` prints `katas 1–1 of N` and, when N > 1, `more results: --offset 1`
- [ ] 6.4 (open for the owner: browser check) `/katas` and `/_kit` load through `https://www.katalog.acmealias.org` (status 200); manually: "Load more", reload with `n`, back from a kata page restores rows and position, the Sort control hides when text is entered
