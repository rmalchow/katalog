## Context

### What exists today

- **The search api** `GET /api/v1/search/katas` (`backend/internal/search/`, spec `search`) is the
  one endpoint behind the catalogue page, `katalog search` and the MCP tool `search_katas`. It takes
  free text `q`, the filters `language`, `tool`, `topic`, `difficulty`, `maxMinutes`, `owner`,
  `forMe`, and `limit` (1–50, default 20). It answers:

  ```json
  {"results":[{"kata":{…summary…},"score":0.0164,"matchedBy":"fulltext","ranks":{"fulltext":1}}],
   "semantic":"used"}
  ```

  There is no `offset`, no cursor and no `total`. Two modes, in `Service.Search`
  (`backend/internal/search/service.go`):

  - **Browse mode** (no `q`): `byFilters` in `fulltext.go` runs
    `SELECT k.id … WHERE <filters> ORDER BY k.id DESC LIMIT ?`. Kata ids are UUIDv7 (assigned in
    `backend/internal/db/model.go`), whose first 48 bits are the creation time in milliseconds, so
    `k.id DESC` is "newest kata first". Every result has `matchedBy` `filters` and score 0.
  - **Search mode** (`q` given): two candidate lists are built and merged.
    1. `fullText` asks PostgreSQL for the katas whose latest version's `search_tsv` matches any word
       of `q`, best `ts_rank` first, **at most 50** (`candidates = 50` in `service.go`).
    2. When semantic search is configured, `semantic` embeds `q`, asks Qdrant (the vector store) for
       the **50** nearest kata vectors, and drops any that PostgreSQL says no longer pass the
       filters (`recheck`).
    3. `fuse` in `fusion.go` merges both by Reciprocal Rank Fusion and cuts the result at `limit`.
- **Reciprocal Rank Fusion (RRF)**: a way to merge ranked lists without comparing their raw scores
  (a `ts_rank` of 0.06 and a cosine similarity of 0.83 are not comparable). Each list only
  contributes positions: a kata at position `r` in a list earns `1 / (60 + r)` from that list, and
  its score is the sum over the lists that contain it. A kata first in full text and second in
  semantic scores `1/61 + 1/62 = 0.03252`; a kata first in full text only scores `1/61 = 0.01639`.
  The constant 60 (`rrfK`) damps the difference between neighbouring positions. Ties are ordered by
  id descending, i.e. newer kata first.
- **The catalogue page** `/katas` (`frontend/projects/www/src/app/pages/katas/katas.ts`, `.html`)
  keeps the search state in its URL (`/katas?q=channels&language=go`). A typed form only navigates;
  an `effect` reads the URL, resets the form and calls `search(p)`, which requests the api with
  `limit: 50` and replaces the whole list. Rows (`li[ktRow]` from the UI kit) have three lines:
  title; summary; "owner · version · languages · topics · difficulty · licence"; minutes at the end.
- **The UI kit's pager** `kt-more` (`frontend/projects/shared/src/kit/data/more.ts`): "Showing 50"
  on the left, a "Load more" button on the right while `hasMore`. It is used by `/katas/mine`, the
  admin lists and `/_kit`, all of which page by cursor against `GET /api/v1/katas`,
  `GET /api/v1/admin/users` etc. The ui-kit design (archived change `2026-11-25-ui-kit`, Decision 8)
  rejected "1–25 of 80" displays because "Katalog's api has no offsets and no totals". This change
  adds both, for the search api only.
- **The other listing endpoint** `GET /api/v1/katas` (spec `katas`, Catalogue listing) pages by a
  cursor `after` (the id of the last kata of the previous page), 1–100 per page, newest first, and
  includes the requester's own drafts. The catalogue page does not use it.
- **The CLI** `katalog search` (`backend/internal/cli/cmd_attempt.go`, `runSearch`) passes its flags
  through as query parameters ("the api validates the values") and prints a table plus
  `5 katas (semantic search: used)`. **The MCP server** registers `search_katas`
  (`backend/internal/mcpserver/tools.go`, `searchKatasIn`) with one argument per api parameter.

### The worked example used below

The search package's tests seed five published katas (`workedExample` in
`backend/internal/search/helpers_test.go`), inserted in this order, so the last one is the newest:

| # | owner/name | title | languages | topics |
|---|---|---|---|---|
| 1 | `bob/go-for-pythonistas` | Go for Python developers | go | syntax, errors, slices |
| 2 | `katalog/go-worker-pool` | Worker pool with channels | go | concurrency, channels, goroutines, context |
| 3 | `dave/python-generators` | Lazy pipelines with Python generators | python | generators, iterators |
| 4 | `carol/rust-threads` | Share work between threads in Rust | rust | concurrency, threads, ownership |
| 5 | `alice/goroutines-for-asyncio-users` | Goroutines for asyncio users | go | goroutines, select |

For the page, imagine the same catalogue grown to 134 published katas, 61 of them listing `go`.

### Terms used below

- **Offset paging**: the client says how many results to skip (`offset=40`) and how many to return
  (`limit=20`); the server computes the full ordered list (conceptually) and returns positions
  41–60. Page 3 at 20 per page is `offset=40&limit=20`.
- **Cursor / keyset paging**: the client sends a token derived from the last result it saw, e.g.
  `after=<id>`; the server returns the results that sort after that key. `GET /api/v1/katas` works
  this way.
- **Total**: the number of results the same request would have without `offset` and `limit`.
- **Candidate list**: one source's ranked list (full text or semantic) before fusion.
- **Depth** of a candidate list: how many of its top entries are taken into fusion.

## Goals / Non-Goals

**Goals**

- Every result of a browse or search is reachable, page by page, from the web page, the CLI and MCP.
- Pages of the same request do not overlap or skip while the data is unchanged.
- The catalogue says how many katas match ("Showing 20 of 134").
- Browsing without text can be ordered newest, alphabetically, or by recent popularity.
- Reload and back on the catalogue return to the same order and the same number of rows.

**Non-Goals**

- Numbered pages ("1 2 3 … 7") or a page-size selector on the web page.
- Live updates of the catalogue (the `live-events` change leaves the catalogue out on purpose).
- Changing the cursor paging of `GET /api/v1/katas`, `/katas/mine` or the admin lists.
- A relevance floor for semantic matches (see Decision 3, "Rejected: a similarity threshold").
- Exposing popularity numbers ("12 learners") in results.

## Decisions

### 1. Offset paging, not a cursor

`GET /api/v1/search/katas` gains `offset`. Page 2 of `?language=go` at 20 per page:

```
GET /api/v1/search/katas?language=go&limit=20&offset=20
→ {"results":[…20 katas, positions 21–40…],"semantic":"off","total":61,"nextOffset":40}
```

Why offset:

- **The ranking is recomputed on every request.** In search mode a kata's score is not a stored
  value; it is `1/(60 + rank)` summed over lists that PostgreSQL and Qdrant build per request. A
  keyset cursor would have to encode "after score 0.01562, id 0192…": that works only if the next
  request computes the same scores, which is exactly the property offset needs too (Decision 4). A
  cursor buys nothing here and costs an encoding.
- **Four orders, one mechanism.** Relevance, `newest`, `title` and `popular` would each need their
  own keyset (`(score,id)`, `(id)`, `(lower(title),id)`, `(learners,id)`), and the cursor would have
  to carry which one. An offset is the same integer for all four.
- **The page needs a count it can restore.** The catalogue keeps "how many are shown" in its URL
  (Decision 9). With offsets, restoring 60 rows is "offset 0, limit 50; offset 50, limit 10". With a
  cursor, the page would have to store the cursor of row 60, which is meaningless after the data
  changes and unreadable in a shared link.

The cost of offset, re-reading the skipped rows on every page, is bounded by Decision 2's cap.

Rejected:

- **Opaque cursor** (`nextCursor` token), for the reasons above.
- **A server-side result snapshot** (store the full ordered id list under a token for a few minutes
  and page through it): perfectly stable pages, but state in the api process. The `live-events`
  design already runs two api processes behind Traefik, so the snapshot would need PostgreSQL or a
  shared cache, plus expiry. Too much machinery for a catalogue of hundreds of katas.
- **Browse through `GET /api/v1/katas?after=` instead** (the upgrade path named in the page's
  `ponytail:` comment): that endpoint lists the requester's drafts too, filters by exact owner and
  licence rather than the search's filters, has no `forMe`, no `total` and no orders other than
  newest. The page would run two code paths that disagree on which katas exist.

### 2. Parameter ranges and `nextOffset`

- `offset`: integer 0–500, default 0. 501 or a non-integer → 400 `bad_request` ("offset must be an
  integer from 0 to 500"). `limit` stays 1–50, default 20. The furthest reachable result is
  therefore position 550 (`offset=500&limit=50`).
- Why a cap at all, and why 500: offset paging reads and discards `offset` rows per request, and in
  search mode the full-text window grows with it (Decision 4). Nobody pages through 25 screens of a
  catalogue; they refine the search. 500 keeps the worst request small while being far beyond what a
  person reads. When the catalogue grows past this, the answer says so (`total` > what is reachable)
  and the page tells the visitor to narrow the search (Decision 9).
- `nextOffset` is `offset + limit` when that is less than `total` **and** at most 500; otherwise
  `null`. It is always present in the JSON (as `null`, not omitted), so clients can test it
  directly. It is computed from the requested `limit`, not from the number of results returned:
  `respond` in `service.go` silently skips a kata whose summary vanished between ranking and loading
  (deleted in between), and counting returned rows would make the next page repeat a result.
- An `offset` at or beyond `total` is not an error: `offset=200` with `total` 61 answers status 200,
  `results` `[]`, `total` 61, `nextOffset` `null`. A client that stored a page number and comes back
  after katas were removed gets an empty page, not a failure.

Worked example over the five katas, browse mode, `limit=2`:

| request | results | total | nextOffset |
|---|---|---|---|
| `limit=2` | alice/goroutines…, carol/rust-threads | 5 | 2 |
| `limit=2&offset=2` | dave/python-generators, katalog/go-worker-pool | 5 | 4 |
| `limit=2&offset=4` | bob/go-for-pythonistas | 5 | `null` |
| `limit=2&offset=6` | (none) | 5 | `null` |

### 3. What `total` counts

- **Browse mode**: the number of published katas passing the filters (and the `forMe` exclusion):
  `SELECT count(*)` over the same `fromPublished` join and `filterSQL` as `byFilters`. With an
  unknown owner (`filter.NoMatch`) it is 0 without a query. Because the facet endpoint's counts use
  the same filters, `total` of `?topic=concurrency` equals the count shown next to `concurrency` in
  the topic suggestions — the search-autocomplete spec already promises that equality.
- **Search mode**: the number of distinct katas in the union of the two candidate lists as Decision 4
  defines them: **every** full-text match, plus the semantic list's (at most 50) katas that are not
  full-text matches. Example: catalogue of 134, `q=channels` with `language=go`. Full text matches
  7 Go katas. Qdrant returns its 50 nearest Go katas (it always returns the nearest, however far),
  `recheck` keeps 50; 5 of them are among the 7. `total` = 7 + (50 − 5) = 52. With semantic search
  `off` or `unavailable`, `total` is the full-text count, 7.

This is the honest size of what the ranking produces today: the semantic list has no relevance
floor, so today a search with semantic search on already returns up to 50 katas for any text. The
total makes that visible instead of changing it.

Rejected:

- **A similarity threshold** (only semantic hits with cosine similarity ≥ x count): would make
  `total` feel more like "matches", but the right x depends on the embedding model (`bge-m3`
  similarities cluster differently from `text-embedding-3-small`'s), so it is one more tuning knob
  per deployment, and the instance cannot tell a bad threshold from a bad query. Recorded as the
  knob to add if the semantic tail proves noisy (it would cut both the results and `total`).
- **Relative cutoff** (keep semantic hits within y% of the best one): same tuning problem, and a
  query with one excellent hit would cut everything else.
- **No total in search mode** (`total: null` with `q`): the page would show "Showing 20" for
  searches and "Showing 20 of 134" for browsing; inconsistent, and the CLI hint could not say how
  far the results go.
- **An estimate** (`EXPLAIN` row estimates): cheap for huge tables, wrong for small ones; the
  catalogue is small and an exact `count(*)` over it costs nothing.

### 4. Stable ranking across pages: complete full text, semantic at a fixed 50

The property needed: the ordering of the whole result set must be a function of the request
**without** `offset`/`limit` and the data, so that page 1 and page 2 are slices of the same list.

Today the full-text list is cut at depth 50, so there is no position 51. Making depth grow with the
page (`(offset + limit) × k`, the first idea) does not give the property: with depth 100 for page 1
and depth 140 for page 2, a kata whose full-text rank is 120 and semantic rank is 30 scores
`1/90` on page 1's computation but `1/90 + 1/180` on page 2's. It can climb from position 23 (not
on page 1) to position 19 (not on page 2): skipped. Growing the semantic depth with the page has the
same problem and a worse one: Qdrant always returns the nearest katas however unrelated, so a
deeper semantic list makes every page larger and `total` depend on how far the client paged.

Decision:

- **Semantic list: fixed depth 50**, as today (`candidates`), independent of `offset`. Its katas are
  rechecked against the filters as today.
- **Full-text list: complete.** Every match is ranked in PostgreSQL (`ts_rank DESC, k.id DESC`, as
  today); only the part fusion can need is fetched. With `n = offset + limit`:

  ```sql
  WITH m AS (
    SELECT k.id,
           row_number() OVER (ORDER BY ts_rank(v.search_tsv, query) DESC, k.id DESC) AS rank,
           count(*) OVER () AS matches
    FROM katas k JOIN kata_versions v ON v.id = k.latest_version_id JOIN repositories r ON r.id = k.id,
         to_tsquery('english', $q) query
    WHERE v.search_tsv @@ query AND <filterSQL>
  )
  SELECT id, rank, matches FROM m WHERE rank <= $n OR id IN ($semanticIds)
  ```

  This returns the top `n` full-text katas **plus** the exact full-text rank of every semantic
  candidate that is also a full-text match, and the number of full-text matches for `total`. So the
  semantic search runs first (within its 3-second budget, as today), then this query.
- **Fusion** takes `(id, rank)` pairs instead of positions in a slice (`fuse` today derives the rank
  from the slice index; with gaps in the ranks it must take them as given), merges as today and the
  service slices `[offset : offset+limit]`.

Why the top `n` of the complete full-text list are enough: a kata outside the semantic list whose
full-text rank is `r > n` scores `1/(60 + r)`. Each of the `n` katas with full-text rank ≤ n scores
at least `1/(60 + n)`, strictly more. So at least `n` katas rank above it, and it cannot be in the
first `n` positions. Every kata that *can* be in the first `n` positions is either in the full-text
top `n` or in the semantic list, and for those the query returns exact ranks in both lists. The
first `n` fused positions are therefore exactly those of the complete ranking, for every `n`, and
pages are slices of one ordering.

Worked example (semantic on, `q=goroutines channels`, `limit=2`): full text ranks
`go-worker-pool` 1, `goroutines-for-asyncio-users` 2, `rust-threads` 3 (it mentions channels in its
readme); Qdrant's semantic list is `goroutines-for-asyncio-users`, `go-worker-pool`,
`rust-threads`, `go-for-pythonistas`, `python-generators` (all five, it has no floor).

| kata | ft rank | sem rank | score |
|---|---|---|---|
| go-worker-pool | 1 | 2 | 1/61 + 1/62 = 0.03252 |
| goroutines-for-asyncio-users | 2 | 1 | 1/62 + 1/61 = 0.03252 (tie: newer first) |
| rust-threads | 3 | 3 | 1/63 + 1/63 = 0.03175 |
| go-for-pythonistas | – | 4 | 1/64 = 0.01563 |
| python-generators | – | 5 | 1/65 = 0.01538 |

`offset=0` (n = 2) fetches full-text ranks ≤ 2 plus the semantic ids' ranks (`rust-threads` 3) and
answers `goroutines-for-asyncio-users`, `go-worker-pool`, `total` 5, `nextOffset` 2. `offset=2`
(n = 4) answers `rust-threads`, `go-for-pythonistas`. `offset=4` answers `python-generators`,
`nextOffset` null. The same table, sliced.

Cost: PostgreSQL ranks all full-text matches on each search request, as `ORDER BY ts_rank … LIMIT
50` already must (it cannot know the top 50 without scoring every match). The catalogue is hundreds
of katas; the GIN index on `search_tsv` finds the matches.

The `Rank fusion` requirement's "each list SHALL contribute at most 50 candidates" becomes "the
semantic list at most 50, the full-text list every match".

### 5. Browse order: `sort=newest|title|popular`

Without `q`, `sort` chooses the order; every order ends with `k.id DESC` so ties are deterministic
(and newest first):

| `sort` | ORDER BY | five-kata example |
|---|---|---|
| `newest` (default) | `k.id DESC` | alice/goroutines…, carol/rust-threads, dave/python-generators, katalog/go-worker-pool, bob/go-for-pythonistas |
| `title` | `lower(coalesce(nullif(v.manifest->>'title',''), r.name)), k.id DESC` | Go for Python developers, Goroutines for asyncio users, Lazy pipelines…, Share work…, Worker pool… |
| `popular` | `coalesce(p.learners, 0) DESC, k.id DESC` | see below |

- **`newest`** keeps today's meaning: kata (repository) creation, not latest version. A kata that
  published `v2.0.0` yesterday but was created a year ago is not "new". Rejected for now: "recently
  updated" (latest version's `created_at`); easy to add later as a fourth value.
- **`title`**: case-insensitive by `lower()`, in the database's default collation. A kata without a
  title in its manifest (the manifest requires one, but the guard is cheap) sorts by its repository
  name, which is what the page shows in that case (`r.kata.title || r.kata.name`).
- **`popular`**: the number of **distinct learners** (owners of attempt repositories) who
  **started an attempt** at the kata in the **last 90 days**:

  ```sql
  LEFT JOIN (
    SELECT a.kata_id, count(DISTINCT ar.owner_id) AS learners
    FROM attempts a JOIN repositories ar ON ar.id = a.id
    WHERE a.created_at > now() - interval '90 days'
    GROUP BY a.kata_id
  ) p ON p.kata_id = k.id
  ```

  - Distinct learners, not attempts: a learner may start several attempts at the same kata
    (`go-worker-pool-1`, `go-worker-pool-2`; spec `attempts`, Attempt repository names); one
    persistent learner should not outweigh five curious ones.
  - Started, not passed: passing depends on the kata's difficulty and on review latency; "what are
    people taking" is the question the order answers.
  - 90 days, not all time: all-time counts let the first katas of the instance stay on top forever,
    and a good new kata could never climb. With no recent activity every kata has 0 and the order
    falls back to the tie-breaker, i.e. newest first, which is a sensible empty state.
  - Only existing tables (`attempts`, `repositories`), served by `attempts_kata_id_idx`; no
    migration, no counters to keep in sync. At catalogue scale the aggregate is cheap; a
    materialised counter is the upgrade if it ever is not.

  Example: in the last 90 days `bob` and `dave` started `go-worker-pool` (bob twice), `bob` started
  `rust-threads`, nobody else started anything: order `go-worker-pool` (2), `rust-threads` (1),
  then `alice/goroutines…`, `dave/python-generators`, `bob/go-for-pythonistas` (0, newest first).

- **`sort` with `q` is rejected** with 400 `bad_request` ("sort applies only without q"). With
  text the order is relevance; a title or popularity order over semantic near-misses would put
  irrelevant katas first. Rejected: silently ignoring `sort` with `q`. A CLI user typing
  `katalog search channels --sort popular` would get relevance order and believe it is popularity;
  an agent would never learn the parameter did nothing. The web page avoids the 400 by not sending
  `sort` while there is text (Decision 9).
- Invalid values (`sort=rating`) → 400 `bad_request`.

### 6. Consistency between pages

Offset pages are slices of a list that is recomputed per request. If the data changes between two
requests, items can shift:

- A kata is published between page 1 and page 2 of `newest`: everything moves down by one, and the
  last kata of page 1 appears again at the top of page 2. The web page drops results whose kata id
  it already shows when appending (Decision 9), so the visitor sees no duplicate.
- A kata is deleted or made private between pages: everything moves up by one, and one kata is
  never shown. Accepted: the next reload shows it.
- `popular` changes as attempts start; the 90-day window moves with `now()`. Same effect, same
  acceptance.
- Search mode: re-indexing a kata in Qdrant, or semantic search flipping between `used` and
  `unavailable` between two pages, changes the semantic list and so the fused order. Accepted; the
  page keeps showing the "results match words only" notice once any loaded page reported
  `unavailable`.

This is the documented trade-off of Decision 1's rejection of snapshots. A catalogue that changes
a few times a day, read a few pages at a time, will rarely show it.

### 7. Response shape

```json
{
  "results": [ { "kata": {…}, "score": 0, "matchedBy": "filters" } ],
  "semantic": "off",
  "total": 134,
  "nextOffset": 20
}
```

`Response` in `service.go` gains `Total int` (`json:"total"`) and `NextOffset *int`
(`json:"nextOffset"`, no `omitempty`, so `null` is written). The request is not echoed (no
`offset`, `limit` or `sort` in the answer): the client sent them. `score` stays 0 and `matchedBy`
`filters` in browse mode for every `sort`.

### 8. CLI: `--offset`, `--sort`, a hint

`runSearch` gains the pass-through flags `--offset` (`offset`) and `--sort` (`sort`) next to the
existing `--limit`; as today the CLI does not validate them, the api does (an api 400 is exit 1 by
the Exit codes requirement). Human output after the table:

```
$ katalog search --language go
KATA                                VERSION  DIFFICULTY    TIME    TITLE
alice/goroutines-for-asyncio-users  v1.0.0   intermediate  40 min  Goroutines for asyncio users
…
katas 1–20 of 61 (semantic search: off)
more results: --offset 20
```

- The summary line replaces `20 katas (semantic search: off)`: positions `offset+1` to
  `offset+len(results)`, then `total`.
- `more results: --offset N` is printed when `nextOffset` is not null, with `N = nextOffset`. It
  names only the flag, not the whole command line: re-quoting the user's words safely for every shell
  is not worth it, and the user has the command in their history.
- When `nextOffset` is null but `offset + len(results) < total` (the 500 cap), the line is
  `no further pages; narrow the search to see the rest`.
- An empty page beyond the end prints `no katas found` as today, followed by the summary
  `0 of 61 katas at offset 200` so it does not look like "no matches at all".
- `--json` prints the api object unchanged; `total` and `nextOffset` are in it.
- `--help` texts: `--offset` "skip this many `results` (0–500)", `--sort` "without search words:
  newest (default), title or popular".

### 9. MCP: `search_katas` gains `offset` and `sort`

`searchKatasIn` gains `Offset int` (`json:"offset,omitempty"`, "skip this many results, 0–500; use
the previous answer's nextOffset") and `Sort string` (`json:"sort,omitempty"`, "without q: newest
(default), title or popular"). Both are passed through when set; the tool returns the api's object,
so `total` and `nextOffset` arrive without code. `descSearchKatas` gains one sentence: "Results come
in pages: the answer's total says how many there are, and nextOffset, when not null, is the offset
for the next page." An agent asked "show me all Go katas" can then page instead of believing the
first 20 are all.

`omitempty` on `Offset` means `offset: 0` is not sent; 0 is the api's default, so that is the same
request.

### 10. Kit pager: `kt-more` with a total

`kt-more` gains an optional input `total` (`number | null`, default `null`):

- `total` null: "Showing 50" as today (the cursor-paged lists keep calling it this way).
- `total` set: "Showing 20 of 134".

`/_kit` shows both variants. No other kit change; the list's `count` input keeps its meaning (the
number of rows, for the empty state).

### 11. The catalogue page

**Page size and URL.** The page asks for 20 per page. The URL gains two parameters:

- `sort` (`newest` | `title` | `popular`), absent = `newest`.
- `n`, the number of results shown, absent = 20. Valid values are multiples of 20 from 40 to 520
  (520 = the 500 cap + one page); anything else is treated as absent (no error page for a hand-edited
  URL).

Walkthrough:

1. A visitor opens `/katas?language=go`. The page requests
   `/api/v1/search/katas?language=go&limit=20` (no `offset`, it is 0) and shows 20 rows, the foot
   "Showing 20 of 61" and "Load more".
2. "Load more" requests `…&limit=20&offset=20`, **appends** the 20 rows (dropping any whose kata id
   is already shown, Decision 6), and replaces the URL with `/katas?language=go&n=40`
   (`router.navigate` with `replaceUrl: true`, so "Load more" does not add history entries: back
   leaves the catalogue rather than un-loading pages; and with `scroll: 'manual'`, because with
   `scrollPositionRestoration: 'enabled'` the router otherwise scrolls to the top on every forward
   navigation, including this one). The `offset` of each further request, here and when restoring
   in step 3, is the previous answer's `nextOffset` rather than the number of rows shown: the two
   differ only after a duplicate was dropped, and then the row count would ask again for a position
   already covered. So `n` stays the requested offset + 20, always a multiple of 20.
3. The visitor opens the 31st kata and presses back. `/katas?language=go&n=40` is restored. The
   page fetches the `n` rows in **chunks of up to 50** (the api's `limit` maximum), sequentially:
   for `n=40` one request `offset=0&limit=40`; for `n=120` three, `offset=0&limit=50`,
   `offset=50&limit=50`, `offset=100&limit=20`. The next "Load more" continues with `offset=120`.
   If the restored list ends early (`nextOffset` null before `n` rows), the page shows what it got.
4. Scroll position: the router's `scrollPositionRestoration: 'enabled'` (`app.config.ts`) restores
   the position on back navigation, but the rows arrive asynchronously, so the page is not yet tall
   enough. The page therefore reads the restored position from the router's `Scroll` event and
   applies it with `ViewportScroller.scrollToPosition` after the restoring requests have rendered.
   (Implementation detail; if the router's own restoration already lands correctly in practice, the
   extra code is dropped.)
5. When `nextOffset` is null but fewer than `total` rows are shown (the 500 cap), the foot shows
   "Showing 520 of 734 — narrow the search to see more" and no button.

**Reloading on change.** The `effect` that searches today keys on every URL parameter. It must key
on the search parameters and `sort` only: changing `n` through "Load more" must not reload from
scratch. Any change of text, a filter or the order navigates without `n` (back to 20 rows), as
today's `submit()` does for filters.

**Order control.** A `kt-segmented` labelled "Sort" with Newest / Title / Popular. Kit guidance
(ui-kit Decision 8): `kt-segmented` is for "one choice out of a few", `kt-combobox` for free text
with suggestions; three fixed exclusive options are the segmented case. It sits in the filter
bar's band at the end of the row (it wraps on narrow screens like the other controls), and is
**rendered only while the URL has no `q`**. While `q` is set the band shows nothing in its place and
the request omits `sort`; the URL keeps `sort` (the `submit()` navigation carries it), so clearing
the text returns to the visitor's chosen order. "Clear" (filters and text) keeps `sort` too: the order is a view choice, not a filter. Choosing an order navigates to the same parameters
with the new `sort` and without `n`. Rejected: a native `<select>` (one more click, hides the
options); a combobox (suggestions for three fixed values add nothing).

**Facets unaffected.** The facet requests (`facet(field)` in `katas.ts`) build their context from
`params()`, which keeps excluding `q` and the own field; it must also not carry `sort`, `n` or
`offset`. Counts in the suggestions stay counts of katas, independent of order and page.

**Busy and errors.** The first load and a reload use the list's `loading` state as today. "Load
more" uses `kt-more`'s `busy` and leaves the rows in place; a failed "Load more" keeps the rows and
shows the error alert above the foot with Retry (retrying the same offset), rather than replacing
the list with the error state.

### 12. Row density: a two-line row

Today every row is three lines (title; summary; owner · version · languages · topics · difficulty ·
licence) plus minutes at the end, about 72 px. At 20 rows that is ~1,450 px, more than two screens
for one page of results. The third line repeats data that matters less while choosing (licence,
version) and grows with the number of topics.

Proposed (layout only; concrete CSS is left to implementation; `tech-icons` puts the lead
language's or tool's logo into the row's `[media]`, shown as ◇ below):

```
┌────┬──────────────────────────────────────────────────────────┬─────────────────────────┐
│ ◇  │ Worker pool with channels   katalog · v1.2.0             │ intermediate   60 min › │
│    │ Build a bounded worker pool with channels and context c… │                         │
└────┴──────────────────────────────────────────────────────────┴─────────────────────────┘
```

- Line 1: title (500 weight), then owner and version muted on the same line, truncated first when
  space runs out.
- Line 2 (`[secondary]`): summary, one line with ellipsis.
- `[end]`: difficulty as a neutral `kt-badge`, minutes `.kit-num`, draft badge when set.
- Dropped from the row: licence (shown on the kata page), languages and topics as text. Languages
  are what `tech-icons` puts into `[media]`; topics are what the filter suggestions show. If the
  owner misses topics in the row, a third line can come back as an opt-in later.
- Target: ~56 px per row, about 20 % less height, and 20 rows fit one and a half screens.

The implementer keeps whatever `[media]` `tech-icons` defines and applies only the two-line
structure and the `[end]` cluster.

### 13. Tests

- `params_test.go`: `offset` −1, 501, `x` → 400; `offset` 500 accepted; `sort` values; `sort` with
  `q` → 400; `sort` invalid → 400.
- `fusion_test.go`: `fuse` with explicit ranks with gaps; the worked example of Decision 4 sliced at
  every offset gives the same sequence as one unpaged fusion.
- Integration (`fulltext_integration_test.go` or a new `paging_integration_test.go`, `dbtest.New`,
  `workedExample`): browse `limit=2` at offsets 0, 2, 4, 6 (the table of Decision 2); concatenated
  pages equal `limit=50` for each `sort`; `title` order; `popular` with seeded attempts (two by
  `bob`, one by `dave` at `go-worker-pool`, one by `bob` at `rust-threads`, one older than 90 days
  that must not count); full-text search with more than 50 matches (seed 60 extra katas sharing a
  word) reaches position 60; `total` equals the facet count for `topic=concurrency`; `forMe` lowers
  `total`; unknown owner → `total` 0.
- Search mode with a fake semantic source (the existing handler tests' stubs): `total` is the union
  size; pages are slices of the unpaged order; semantic `unavailable` → `total` is the full-text
  count.
- CLI (`cmd_attempt` tests with the fake api): flags forwarded; summary line; hint present / absent
  / cap variant; `--json` unchanged.
- MCP (`tools_test.go`): `offset` and `sort` forwarded, omitted when zero/empty.
- Frontend: `more.spec` (or `data.spec.ts`) "Showing 20 of 134"; `katas.spec.ts`: first request
  `limit=20`; "Load more" requests `offset=20`, appends, replaces URL with `n=40`; `n=120` restores
  with three requests; `sort` sent without `q`, not sent with `q`; segmented hidden with `q`;
  duplicates dropped on append; facet requests carry neither `sort` nor `n`.

## Risks / Trade-offs

- **Semantic tail inflates `total`.** With semantic search on, most queries report up to ~50 extra
  results of decreasing relevance. Visible now where it was hidden before. Mitigation path: the
  threshold of Decision 3, as a separate change once there is data.
- **Shifts between pages** (Decision 6): duplicates hidden by the page, skips accepted.
- **Deep offsets** cost more; capped at 500.
- **Full-text ranking of all matches per request**: already the case; the window function adds a
  `count(*) OVER ()` and the `OR id IN (…)` filter over at most 50 ids.
- **`popular` aggregate per request**: fine at hundreds of katas and thousands of attempts; a stored
  counter is the upgrade.
- **Clients relying on "at most 50 full-text matches"**: none known; the per-answer maximum is
  still `limit`.

## Archive order and coordination with changes in flight

- This change's MODIFIED requirements are `search` (Kata search, Search parameters, Rank fusion),
  `cli` Search and `mcp` Tools. None of the changes in flight (`live-events`, `cli-self-update`,
  `kata-export`) modifies these: `cli-self-update` and `kata-export` both modify the cli
  requirement **Command-line client** (the command list), not **Search**; this change does not add a
  command and leaves that requirement alone. So archive order between them does not matter for the
  specs.
- `web-app`: `live-events` modifies Attempt page, Workspace pages, Dashboard, Attempts page and Own
  katas page and adds Live updates; `kata-export` adds Kata export controls; `tech-icons` adds
  Technology icons (and modifies `attempts` Listing own attempts). None modifies **Catalogue and
  search page**. This change still **adds** a separate requirement, **Catalogue paging and order**,
  rather than modifying Catalogue and search page, so that a later change to that requirement (or a
  late edit to `tech-icons`) cannot overwrite or be overwritten by this one on archive.
- Code overlap: `tech-icons` edits the catalogue page and its rows (same files as Decisions 11–12:
  its group 3 puts `<kt-tech-icon media …>` for the kata's lead language or tool into each row's
  `[media]` and leaves the facts line as is; Decision 12 keeps that icon and drops the facts line);
  `kata-export` edits `frontend/projects/shared/src/kit/data/list.ts` and `data.spec.ts` (this
  change edits `more.ts` and adds pager cases to `data.spec.ts`); `live-events` edits the shell and
  `models.ts`. Implementation therefore starts after `live-events` and `tech-icons` have landed and
  rebases onto `kata-export`'s kit group if that has landed (tasks.md).

## Migration Plan

No migration, no configuration. Deploying the api first is safe: old clients send neither
`offset` nor `sort` and ignore the new fields. The page and CLI/MCP need the new api; they are
deployed together from the same repository.

## Open Questions

(none)
