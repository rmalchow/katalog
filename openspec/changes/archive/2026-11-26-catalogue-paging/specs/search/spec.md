## MODIFIED Requirements

### Requirement: Kata search
Anyone, including anonymous clients, SHALL be able to search published katas with `GET /api/v1/search/katas`. The search SHALL consider only each kata's latest version and SHALL never return drafts. Each result SHALL contain the kata's catalogue listing item, a score, how it matched (`fulltext`, `semantic`, `both`, or `filters` when no query text is given) and its rank in each list that found it. With query text, results SHALL be ordered by score, highest first; without, by the requested browse order. Results SHALL NOT contain kata content or excerpts of the indexed text. The response SHALL state whether semantic search contributed (`used`), was not applicable or not configured (`off`), or failed (`unavailable`).

#### Scenario: Anonymous search
- **WHEN** an anonymous client requests `GET /api/v1/search/katas?q=worker%20pool`
- **THEN** it receives status 200 with results carrying title, summary, licence and classification, and without instructions, checks, author emails or text excerpts

#### Scenario: Draft not found
- **WHEN** a draft's text matches the query
- **THEN** the draft is not among the results, also for its owner

#### Scenario: Only the latest version counts
- **WHEN** only an older version of a kata contains the query's words
- **THEN** that kata is not a full-text result

#### Scenario: No query text
- **WHEN** a client requests `GET /api/v1/search/katas?language=go` without `q` and `sort`
- **THEN** the published katas listing `go` are returned newest first with `matchedBy` `filters` and `semantic` `off`

### Requirement: Search parameters
The endpoint SHALL accept `q` of at most 500 characters, the filters `language`, `tool`, `topic`, `difficulty`, `maxMinutes` and `owner`, `forMe`, `limit` from 1 to 50 (default 20), `offset` from 0 to 500 (default 0), and, only without `q`, `sort` as one of `newest`, `title` and `popular` (default `newest`). Invalid values, and `sort` together with `q`, SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Limit out of range
- **WHEN** a client requests `limit=51`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Offset out of range
- **WHEN** a client requests `offset=501`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Sort with query text
- **WHEN** a client requests `q=channels&sort=title`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Invalid difficulty
- **WHEN** a client requests `difficulty=expert`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Query too long
- **WHEN** `q` has 501 characters
- **THEN** it receives status 400 with code `bad_request`

### Requirement: Rank fusion
Full-text and semantic results SHALL be merged by Reciprocal Rank Fusion with k = 60: a kata's score SHALL be the sum over the lists containing it of `1 / (60 + rank)`, with ties ordered by newer kata first. The full-text list SHALL contain every full-text match; the semantic list SHALL contain at most 50 candidates. The merged order SHALL NOT depend on `offset` or `limit`.

#### Scenario: Found by both
- **WHEN** a kata is first in the full-text list and second in the semantic list
- **THEN** its score is 1/61 + 1/62 and its `matchedBy` is `both`

#### Scenario: One list only
- **WHEN** semantic search is off
- **THEN** results keep the full-text order with scores `1 / (60 + rank)`

#### Scenario: Beyond fifty full-text matches
- **WHEN** 60 published katas match the query text and semantic search is off
- **THEN** `offset=50&limit=10` returns the full-text matches ranked 51 to 60

## ADDED Requirements

### Requirement: Search paging
Every search answer SHALL contain `total`, the number of results the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when that is less than `total` and at most 500, and `null` otherwise. Without query text, `total` SHALL be the number of published katas passing the filters. With query text, `total` SHALL be the number of distinct katas in the union of the full-text matches and the semantic candidates. Results SHALL be the positions `offset + 1` to `offset + limit` of the complete order, so that while the data is unchanged consecutive pages neither repeat nor skip a kata. An `offset` at or beyond `total` SHALL yield no results with status 200.

#### Scenario: Pages of a browse
- **WHEN** five katas are published and a client requests `limit=2`, then `limit=2&offset=2`, then `limit=2&offset=4`
- **THEN** the answers hold two, two and one kata, each kata exactly once, with `total` 5 and `nextOffset` 2, 4 and `null`

#### Scenario: Offset beyond the end
- **WHEN** five katas are published and a client requests `offset=6`
- **THEN** it receives status 200 with no results, `total` 5 and `nextOffset` `null`

#### Scenario: Pages of a search
- **WHEN** a client requests the same query text with `limit=2` at offsets 0, 2 and 4
- **THEN** the concatenated results equal the first six results of the same query with `limit=6`

#### Scenario: Total with semantic candidates
- **WHEN** 7 katas match the query text in full text, and the semantic list has 50 candidates of which 5 are among those 7
- **THEN** `total` is 52

#### Scenario: Total equals the facet count
- **WHEN** the facet endpoint counts 2 katas for `field=topic` value `concurrency`
- **THEN** a search with `topic=concurrency` and no query text has `total` 2

#### Scenario: Paging cap
- **WHEN** 700 katas are published and a client requests `offset=500&limit=50`
- **THEN** it receives 50 results, `total` 700 and `nextOffset` `null`

### Requirement: Browse order
Without query text, `sort=newest` SHALL order by kata creation, newest first; `sort=title` SHALL order by title case-insensitively, using the kata's name when it has no title; and `sort=popular` SHALL order by the number of distinct learners who started an attempt at the kata in the last 90 days, highest first. Ties in every order SHALL be broken by newer kata first.

#### Scenario: By title
- **WHEN** the published katas are titled `Worker pool with channels`, `go for Python developers` and `Goroutines for asyncio users` and a client requests `sort=title`
- **THEN** they are returned as `go for Python developers`, `Goroutines for asyncio users`, `Worker pool with channels`

#### Scenario: Popular counts learners, not attempts
- **WHEN** within the last 90 days `bob` started two attempts at `katalog/go-worker-pool` and `bob` and `dave` one attempt each at `carol/rust-threads`
- **THEN** with `sort=popular` `carol/rust-threads` comes before `katalog/go-worker-pool`

#### Scenario: Old attempts do not count
- **WHEN** the only attempts at a kata were started more than 90 days ago
- **THEN** with `sort=popular` the kata is ordered among the katas without attempts, newest first
