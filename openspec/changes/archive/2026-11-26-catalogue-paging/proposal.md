## Why

The owner, looking at `https://www.katalog.acmealias.org/katas`: "the katas list is long — no
pagination?" There is none, and it is worse than a long page:

- The catalogue page (`frontend/projects/www/src/app/pages/katas/katas.ts`, line 135) asks the
  search api for one batch: `GET /api/v1/search/katas?limit=50`. A code comment already marks this as
  a stop-gap ("ceiling the first 50 results and no paging (the search api has none)").
- The search api (`backend/internal/search/`, spec `search`) accepts `limit` from 1 to 50 and has no
  way to ask for "the next 50": no `offset` (skip the first N results), no cursor (an opaque token
  meaning "continue after this result"), and no `total` (how many results exist in all). So the
  51st kata of any listing is **unreachable**: from the web page, from `katalog search` and from the
  MCP tool `search_katas` alike.
- The page shows all 50 at once as one long list. Each row is three lines tall (title, summary, a
  facts line), so 50 rows are roughly 3,600 pixels of scrolling with no indication of how many
  katas there are.
- Without query text the order is fixed to "newest first". There is no way to browse
  alphabetically or to see what other learners are taking.

## What Changes

- **Search api paging.** `GET /api/v1/search/katas` gains `offset` (0 to 500; how many results to
  skip). The answer gains `total` (how many results the same request without paging would have)
  and `nextOffset` (the `offset` to send for the next page, or `null` when there is none). Example:
  `?language=go&limit=20&offset=20` answers results 21–40 with `"total": 134, "nextOffset": 40`.
- **Stable ranking across pages.** With query text the results are ranked by Reciprocal Rank Fusion
  (RRF, explained in design.md): today each source list is cut at 50 before merging, so page 3
  simply does not exist. The full-text list becomes complete (every match, ranked in PostgreSQL);
  the semantic list stays at its 50 nearest katas. The merged ranking is then the same no matter
  which page is asked for, so pages neither overlap nor skip results while the data is unchanged.
- **Browse order.** Without query text a new `sort` parameter chooses `newest` (default, today's
  order), `title` (alphabetical) or `popular` (most distinct learners who started an attempt in the
  last 90 days). With query text the order is always relevance, and `sort` is rejected with 400.
- **Catalogue page.** Shows 20 katas at first and a "Load more" button with "Showing 20 of 134"
  (the kit's pager `kt-more`, extended by a total). The URL keeps the order (`sort=title`) and how
  many are shown (`n=60`), so reload and the browser's back button return to the same place. A
  segmented "Newest / Title / Popular" control is shown while there is no search text. A more
  compact two-line row is proposed in design.md.
- **CLI.** `katalog search` gains `--offset` and `--sort`; the human output says "katas 1–20 of 134"
  and prints `more results: --offset 20`. `--json` carries `total` and `nextOffset` because it is
  the api's object.
- **MCP.** The tool `search_katas` gains the arguments `offset` and `sort` and returns `total` and
  `nextOffset` (again: the api's object).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `search`: paging parameters and fields, browse order, complete full-text candidates for fusion;
  the requirements Kata search, Search parameters and Rank fusion are modified, Search paging and
  Browse order are added.
- `web-app`: a requirement for the catalogue's paging and order is added (the existing Catalogue
  and search page requirement is left untouched, see design.md "Archive order").
- `cli`: the Search requirement gains `--offset`, `--sort` and the paging hint.
- `mcp`: the Tools requirement gains a scenario for paging through `search_katas`.

## Impact

- Backend: `backend/internal/search/` (`params.go`, `service.go`, `fulltext.go`, `fusion.go`, their
  tests), `backend/internal/cli/cmd_attempt.go` (`runSearch`) and its tests,
  `backend/internal/mcpserver/tools.go` (`searchKatasIn`, `descSearchKatas`) and its tests. No
  migration: `popular` is computed from the existing `attempts` and `repositories` tables, and the
  existing index `attempts_kata_id_idx` serves it.
- Frontend: `frontend/projects/shared/src/kit/data/more.ts` (optional `total`),
  `frontend/projects/shared/src/models.ts` (`SearchResponse.total`, `nextOffset`), the catalogue
  page `frontend/projects/www/src/app/pages/katas/` and the `/_kit` demo of the pager.
- API clients outside the repository: none exist besides the CLI and MCP server. The change is
  additive for clients that send neither `offset` nor `sort`, except that full-text queries can now
  return more than 50 matches in all (still at most `limit` per answer).
- Ordering with other changes in flight: implementation starts after `live-events` and `tech-icons`
  have landed, because `tech-icons` edits the same catalogue page and its rows. See tasks.md.
- Out of the repository: nothing (no DNS, registry, hosting or configuration change).
