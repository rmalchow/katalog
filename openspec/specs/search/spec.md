# search Specification

## Purpose
TBD - created by archiving change kata-search. Update Purpose after archive.
## Requirements
### Requirement: Kata search
Anyone, including anonymous clients, SHALL be able to search published katas with `GET /api/v1/search/katas`. The search SHALL consider only each kata's latest version and SHALL never return drafts or private katas. Each result SHALL contain the kata's catalogue listing item, a score, how it matched (`fulltext`, `semantic`, `both`, or `filters` when no query text is given) and its rank in each list that found it. With query text, results SHALL be ordered by score, highest first; without, by the requested browse order. Results SHALL NOT contain kata content or excerpts of the indexed text. The response SHALL state whether semantic search contributed (`used`), was not applicable or not configured (`off`), or failed (`unavailable`).

#### Scenario: Anonymous search
- **WHEN** an anonymous client requests `GET /api/v1/search/katas?q=worker%20pool`
- **THEN** it receives status 200 with results carrying title, summary, licence and classification, and without instructions, checks, author emails or text excerpts

#### Scenario: Draft not found
- **WHEN** a draft's text matches the query
- **THEN** the draft is not among the results, also for its owner

#### Scenario: Private kata not found
- **WHEN** `alice` made `go-worker-pool` private and its text matches the query
- **THEN** the kata is not among the results, also for `alice`, by full text and by semantic matching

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

### Requirement: Search filters
Filters SHALL restrict results from both full-text and semantic matching and SHALL be combined with AND. `language`, `tool` and `topic` SHALL match when the latest version lists the value; `difficulty` SHALL match exactly; `maxMinutes` SHALL match estimated minutes up to the value; `owner` SHALL match a handle case-insensitively or `katalog` for platform katas, and an unknown owner SHALL yield no results. Filtering SHALL be decided by the database, never by data held only in the vector store. Ranks SHALL be positions after filtering.

#### Scenario: Language and time
- **WHEN** a client searches with `language=go&maxMinutes=50`
- **THEN** every result lists `go` and estimates at most 50 minutes

#### Scenario: Stale vector payload
- **WHEN** the vector store returns a kata whose latest version no longer satisfies the filters
- **THEN** that kata is not a result

#### Scenario: Unknown owner
- **WHEN** a client searches with `owner=nobody` and no such handle exists
- **THEN** it receives status 200 with no results

### Requirement: Full-text matching
The api SHALL match query text against each latest version's search text in PostgreSQL. A kata SHALL match when its text contains any of the query's words after normalisation, and katas whose title or summary and classification contain the words SHALL rank above katas where they appear only in the remaining text. No query text SHALL cause an error. Full-text matching SHALL reflect a newly published version as soon as it is published.

#### Scenario: Any word matches
- **WHEN** a client searches for `concurrency for someone coming from Python`
- **THEN** katas containing `concurrency` but not `python`, and katas containing `python` but not `concurrency`, are both results

#### Scenario: Title outranks body
- **WHEN** one kata has `channels` in its title and another only in its learner instructions
- **THEN** the first ranks higher in the full-text list

#### Scenario: Query syntax is text
- **WHEN** `q` is `a & !b :* 'c'`
- **THEN** the response has status 200

#### Scenario: Published version is immediately searchable
- **WHEN** a version is published and searched for by its title right after the push
- **THEN** the kata is a full-text result

### Requirement: Semantic matching
When semantic search is configured, the api SHALL embed the query text with the configured OpenAI-compatible embeddings endpoint and model and SHALL retrieve the nearest katas from Qdrant. When semantic search is not configured, or the embeddings endpoint or Qdrant fails or does not answer within 3 seconds, the search SHALL answer from full-text matching and filters alone.

#### Scenario: Meaning without shared words
- **WHEN** a kata about goroutines for asyncio users never contains `concurrency` or `python` and a client searches for `concurrency for someone coming from Python`
- **THEN** the kata is a result with `matchedBy` `semantic`

#### Scenario: Not configured
- **WHEN** `KATALOG_EMBEDDINGS_URL` is unset
- **THEN** results have `matchedBy` `fulltext` and the response has `semantic` `off`

#### Scenario: Provider down
- **WHEN** the embeddings endpoint is unreachable during a search
- **THEN** the response has status 200, full-text results and `semantic` `unavailable`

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

### Requirement: Search for me
A signed-in user SHALL be able to request `forMe=true`, which SHALL exclude every kata the user has passed at any version, as defined by the attempts capability, from both lists before ranking. Open attempts SHALL NOT exclude a kata. Anonymous requests with `forMe=true` SHALL receive status 401.

#### Scenario: Passed kata excluded
- **WHEN** a user who passed `katalog/go-worker-pool` searches with `forMe=true`
- **THEN** that kata is not a result even if it matches

#### Scenario: Passed at an older version
- **WHEN** the user passed `v1.0.0` and the kata's latest version is `v1.1.0`
- **THEN** the kata is excluded

#### Scenario: Anonymous for me
- **WHEN** an anonymous client requests `forMe=true`
- **THEN** it receives status 401 with code `unauthorized`

### Requirement: Search indexing
When semantic search is configured, the api SHALL keep one vector per published kata, computed from its latest version's search text, in a Qdrant collection named after the embedding model and document prefix. Indexing SHALL run in the background: publishing SHALL NOT wait for or fail because of the embeddings endpoint or Qdrant. Failed indexing SHALL be retried with increasing delays. A kata whose vector is missing, belongs to an older version or to another collection SHALL be indexed again, and a configured model change SHALL therefore re-index every published kata into the new collection. When the current collection is missing at startup, every published kata SHALL be indexed again.

#### Scenario: New version indexed
- **WHEN** `v1.1.0` becomes a kata's latest version
- **THEN** within seconds the kata's vector is replaced by one of `v1.1.0`'s search text

#### Scenario: Provider down during a push
- **WHEN** a version is published while the embeddings endpoint is down
- **THEN** the push succeeds, and the kata is indexed after the endpoint is reachable again

#### Scenario: Model changed
- **WHEN** the api restarts with a different `KATALOG_EMBEDDINGS_MODEL`
- **THEN** every published kata is indexed into the new model's collection and searches use that collection

#### Scenario: Vector store wiped
- **WHEN** the api starts and the current collection does not exist
- **THEN** every published kata is indexed again

### Requirement: Search reindex
Admins SHALL be able to rebuild the vector index with `POST /api/v1/admin/search/reindex`, which SHALL discard the current collection, re-index every published kata in the background and answer status 202 with the number of katas queued. It SHALL answer 409 with code `semantic_search_off` when semantic search is not configured and 503 with code `search_unavailable` when Qdrant cannot be reached. Non-admins SHALL receive status 403.

#### Scenario: Reindex
- **WHEN** an admin posts to `/api/v1/admin/search/reindex` while 12 katas are published
- **THEN** the response has status 202 and `queued` 12, and all 12 are indexed again

#### Scenario: Semantic search off
- **WHEN** an admin posts to the reindex endpoint while `KATALOG_EMBEDDINGS_URL` is unset
- **THEN** the response has status 409 with code `semantic_search_off`

#### Scenario: Not an admin
- **WHEN** a user without the admin role posts to the reindex endpoint
- **THEN** the response has status 403 with code `forbidden`

### Requirement: Search configuration
Semantic search SHALL be enabled exactly when `KATALOG_EMBEDDINGS_URL` is set, which SHALL then require `KATALOG_EMBEDDINGS_MODEL` and `KATALOG_QDRANT_URL`. `KATALOG_EMBEDDINGS_API_KEY`, `KATALOG_EMBEDDINGS_QUERY_PREFIX`, `KATALOG_EMBEDDINGS_DOCUMENT_PREFIX` and `KATALOG_QDRANT_API_KEY` SHALL be optional. Setting `KATALOG_QDRANT_URL` without `KATALOG_EMBEDDINGS_URL` SHALL be a configuration error. Vector dimensions SHALL be taken from the model's answers. The api's readiness SHALL NOT depend on the embeddings endpoint or Qdrant.

#### Scenario: Model missing
- **WHEN** the api starts with `KATALOG_EMBEDDINGS_URL` set and `KATALOG_EMBEDDINGS_MODEL` unset
- **THEN** it refuses to start with an error naming `KATALOG_EMBEDDINGS_MODEL`

#### Scenario: Qdrant without embeddings
- **WHEN** the api starts with `KATALOG_QDRANT_URL` set and `KATALOG_EMBEDDINGS_URL` unset
- **THEN** it refuses to start with an error naming both variables

#### Scenario: Qdrant down
- **WHEN** semantic search is configured and Qdrant is unreachable
- **THEN** `/readyz` returns 200

### Requirement: Facet value suggestions
Anyone, including anonymous clients, SHALL be able to list the values of one search filter with `GET /api/v1/search/katas/facets`. The values SHALL be taken from the latest versions of the katas a search could return and SHALL never come from drafts or private repositories. Each value SHALL carry the number of such katas that list it. Values SHALL match the term case-insensitively anywhere in the value and SHALL be ordered with values starting with the term first, then by count, highest first, then alphabetically. Owner values SHALL be handles, and `katalog` for platform katas. The search filters other than the requested field SHALL restrict the counted katas with the search's semantics; the requested field's own filter and the query text SHALL NOT. Without query text, filtering by a returned value together with the same other filters SHALL yield as many katas as its count.

#### Scenario: Topic values
- **WHEN** the published katas list the topics `concurrency` twice and `context` once and an anonymous client requests `GET /api/v1/search/katas/facets?field=topic&term=con`
- **THEN** it receives status 200 with `{"values":[{"value":"concurrency","count":2},{"value":"context","count":1}]}`

#### Scenario: Prefix first
- **WHEN** the owners `alice`, `carol` and `dave` each own one published kata and a client requests `field=owner&term=a`
- **THEN** `alice` is the first value

#### Scenario: Draft and private values hidden
- **WHEN** a topic occurs only in a draft or in a kata in a private repository
- **THEN** it is not a value, also for the owner

#### Scenario: Other filters narrow the counts
- **WHEN** a client requests `field=language&topic=concurrency`
- **THEN** only languages of katas with the topic `concurrency` are values, counted over those katas

#### Scenario: Own filter ignored
- **WHEN** a client requests `field=language&language=go`
- **THEN** languages other than `go` are values too

#### Scenario: Unknown owner context
- **WHEN** a client requests `field=topic&owner=nobody` and no such handle exists
- **THEN** it receives status 200 with no values

### Requirement: Facet parameters
The facet endpoint SHALL require `field` as one of `language`, `tool`, `topic`, `difficulty` and `owner`, and SHALL accept `term` of at most 100 characters, `limit` from 1 to 50 (default 10) and the search filters with the search's validation. Invalid values SHALL be rejected with status 400 and code `bad_request`. Anonymous requests with `forMe=true` SHALL receive status 401 with code `unauthorized`.

#### Scenario: Missing field
- **WHEN** a client requests `GET /api/v1/search/katas/facets` without `field`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Not a facet
- **WHEN** a client requests `field=maxMinutes`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Limit out of range
- **WHEN** a client requests `field=topic&limit=51`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Anonymous for me
- **WHEN** an anonymous client requests `field=topic&forMe=true`
- **THEN** it receives status 401 with code `unauthorized`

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
Without query text, `sort=newest` SHALL order by kata creation, newest first; `sort=title` SHALL order by title case-insensitively, using the kata's name when it has no title; `sort=popular` SHALL order by the number of distinct learners who started an attempt at the kata in the last 90 days, highest first; and `sort=stars` SHALL order by the kata's number of stars, highest first. Ties in every order SHALL be broken by newer kata first.

#### Scenario: By title
- **WHEN** the published katas are titled `Worker pool with channels`, `go for Python developers` and `Goroutines for asyncio users` and a client requests `sort=title`
- **THEN** they are returned as `go for Python developers`, `Goroutines for asyncio users`, `Worker pool with channels`

#### Scenario: Popular counts learners, not attempts
- **WHEN** within the last 90 days `bob` started two attempts at `katalog/go-worker-pool` and `bob` and `dave` one attempt each at `carol/rust-threads`
- **THEN** with `sort=popular` `carol/rust-threads` comes before `katalog/go-worker-pool`

#### Scenario: Old attempts do not count
- **WHEN** the only attempts at a kata were started more than 90 days ago
- **THEN** with `sort=popular` the kata is ordered among the katas without attempts, newest first

#### Scenario: By stars
- **WHEN** `katalog/go-worker-pool` has 12 stars, `carol/rust-threads` 30 and `alice/sql-joins` none, and a client requests `sort=stars`
- **THEN** they are returned as `carol/rust-threads`, `katalog/go-worker-pool`, `alice/sql-joins`

### Requirement: Quick search
Anyone, including anonymous clients, SHALL be able to search katas and users at once with `GET /api/v1/search`, given `q` of 1 to 100 characters after trimming and an optional `limit` from 1 to 10 (default 5); other values SHALL be rejected with status 400 and code `bad_request`. The answer SHALL hold two groups of at most `limit` entries each. `katas` SHALL hold catalogue listing items of katas the kata search could return whose search text matches the query's words by full-text matching, the last word also matching as the start of a word, ordered as full-text matching ranks them and then newest first; semantic matching SHALL NOT be used. `users` SHALL hold the handle and display name of active users whose profile the requester may see and whose handle, or a word of whose display name, starts with the query text, case-insensitively, those matching by handle first, then by handle alphabetically.

#### Scenario: Grouped answer
- **WHEN** the published kata `alice/go-worker-pool` is titled `Worker pool with channels`, the active user `chandra` with display name `Chandra Rao` has a `public` profile, and an anonymous client requests `GET /api/v1/search?q=chan`
- **THEN** it receives status 200 with `go-worker-pool` among `katas` and `{"handle":"chandra","displayName":"Chandra Rao"}` among `users`

#### Scenario: Display name word
- **WHEN** a signed-in client requests `q=rao` and `chandra`'s display name is `Chandra Rao`
- **THEN** `chandra` is among `users`

#### Scenario: Hidden profile
- **WHEN** `carol` has the effective visibility `signed_in` and an anonymous client requests `q=car`
- **THEN** `carol` is not among `users`, and a signed-in client requesting the same finds her

#### Scenario: Private and draft katas
- **WHEN** only a draft and a private kata match the query text
- **THEN** `katas` is empty, also for their owner

#### Scenario: No semantic search
- **WHEN** semantic search is configured and a client requests `q=concurrency`
- **THEN** no embeddings request is made

#### Scenario: Limit
- **WHEN** 12 katas and 8 users match and a client requests `limit=3`
- **THEN** the answer holds 3 katas and 3 users

#### Scenario: Invalid query
- **WHEN** a client requests `q=%20%20` or `limit=11`
- **THEN** it receives status 400 with code `bad_request`

