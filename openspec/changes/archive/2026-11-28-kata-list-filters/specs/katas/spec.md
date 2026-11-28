## MODIFIED Requirements

### Requirement: Catalogue listing
`GET /api/v1/katas` SHALL list, to anyone, published katas that are not private, plus the drafts and private katas the requester may write, each with owner, name, draft flag, visibility, the latest version with its publish time, the latest version's title, summary, licence, languages, tools, topics, difficulty and estimated minutes, the number of stars and the kata's stats. It SHALL filter by exact owner, language, tool, topic, difficulty and licence, by `maxMinutes` (estimated minutes up to the value, 1 to 10000) and by `q` (at most 500 characters), combined with AND; a classification filter or `maxMinutes` SHALL match only katas with a published version. `q` SHALL match a kata when each of its words, as runs of letters and digits, occurs case-insensitively in the kata's name or its latest version's title or summary. `sort` SHALL order as `newest`, `title`, `popular` or `stars` with the search's browse order semantics over the listed katas, drafts counting no stars and no learners; the default SHALL be `newest`, newest kata first. The listing SHALL page by `after` (the id of the last kata of the previous page, only in the `newest` order) or by `offset` (0 or more), not both, and by `limit` (1 to 100, default 50). When `offset` is given, the answer SHALL contain `total`, the number of katas the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when that is less than `total` and `null` otherwise. The number of requests to the database SHALL NOT grow with the number of katas listed. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Filter by language
- **WHEN** a client requests `GET /api/v1/katas?language=go&difficulty=intermediate`
- **THEN** only published katas whose latest version lists `go` and has difficulty `intermediate` are returned

#### Scenario: Paging
- **WHEN** a client requests `limit=2` and then `after=<id of the second kata>&limit=2`
- **THEN** the second page continues with the third kata and repeats none

#### Scenario: Offset paging
- **WHEN** `alice` owns 12 katas and requests `owner=alice&offset=0&limit=10`, then `owner=alice&offset=10&limit=10`
- **THEN** the answers hold 10 and 2 katas, each exactly once, with `total` 12 and `nextOffset` 10 and `null`

#### Scenario: Cursor answer unchanged
- **WHEN** a client requests `GET /api/v1/katas?limit=10` without `offset`
- **THEN** the answer contains `katas` and neither `total` nor `nextOffset`

#### Scenario: Words in name, title or summary
- **WHEN** `alice` owns `go-worker-pool` titled `Worker pool with channels` and the draft `rust-lifetimes`, and requests `owner=alice&q=worker%20channels`, then `owner=alice&q=Lifetimes`, then `owner=alice&q=pool%20lifetimes`
- **THEN** she receives `go-worker-pool`, then `rust-lifetimes`, then no katas

#### Scenario: Draft and classification filters
- **WHEN** `alice` requests `owner=alice&language=rust` and her only Rust-named kata is the draft `rust-lifetimes`
- **THEN** the draft is not returned

#### Scenario: Order by title
- **WHEN** `alice` owns `sql-joins` titled `Joins by example`, `go-worker-pool` titled `Worker pool with channels` and the draft `rust-lifetimes`, and requests `owner=alice&sort=title&offset=0`
- **THEN** they are returned as `sql-joins`, `rust-lifetimes`, `go-worker-pool`

#### Scenario: Cursor with another order
- **WHEN** a client requests `sort=title&after=<id>`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Cursor and offset
- **WHEN** a client requests `after=<id>&offset=10`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Invalid difficulty
- **WHEN** a client requests `GET /api/v1/katas?difficulty=expert`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Platform katas
- **WHEN** a client requests `GET /api/v1/katas?owner=katalog`
- **THEN** only published platform katas are returned

#### Scenario: Private kata
- **WHEN** `alice`'s kata `go-worker-pool` is private and `alice` and `bob` request `GET /api/v1/katas?owner=alice`
- **THEN** `alice`'s list contains it with `visibility` `private` and `draft` false, and `bob`'s does not

#### Scenario: Counts in the listing
- **WHEN** 47 attempts at `alice/go-worker-pool` exist, 19 of them passed, and a client requests `GET /api/v1/katas?owner=alice`
- **THEN** that kata's item has `stats` with `attemptsStarted` 47 and `attemptsPassed` 19 and `latestVersion` with `version` and `publishedAt`

## ADDED Requirements

### Requirement: Listing facets
Anyone SHALL be able to list the values of one listing filter with `GET /api/v1/katas/facets`, taking `field` as one of `language`, `tool`, `topic`, `difficulty` and `owner`, `term` of at most 100 characters, `limit` from 1 to 50 (default 10) and the listing's filters with the listing's validation. The values SHALL be taken from the latest versions of the katas `GET /api/v1/katas` would return to the requester with the same filters, the requested field's own filter cleared, and each SHALL carry the number of such katas that list it. Term matching, value order and owner values SHALL be as for the search's facet value suggestions. Filtering the listing by a returned value together with the same other filters SHALL yield as many katas with a published version as its count. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Own private kata counted
- **WHEN** `alice`'s private kata `sql-joins` lists the topic `postgresql`, no other kata does, and `alice` and `bob` request `field=topic&term=post&owner=alice`
- **THEN** `alice` receives `{"values":[{"value":"postgresql","count":1}]}` and `bob` receives no values

#### Scenario: Drafts contribute nothing
- **WHEN** `alice` owns only the draft `rust-lifetimes` and requests `field=language&owner=alice`
- **THEN** she receives no values

#### Scenario: Text narrows the counts
- **WHEN** `alice` owns two Go katas of which only `go-worker-pool` contains `pool`, and requests `field=language&owner=alice&q=pool`
- **THEN** `go` is a value with count 1

#### Scenario: Own filter ignored
- **WHEN** a client requests `field=language&language=go`
- **THEN** languages other than `go` are values too

#### Scenario: Not a facet
- **WHEN** a client requests `field=maxMinutes`
- **THEN** it receives status 400 with code `bad_request`
