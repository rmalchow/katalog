## MODIFIED Requirements

### Requirement: Listing own attempts
A signed-in user SHALL be able to list their own attempts with `GET /api/v1/attempts`, each with the kata's owner, name and title, the attempted version's summary, languages, tools, topics, difficulty and estimated minutes, version, repository name, branch, clone URL, status, progress, start time, last activity, time passed and number of submissions. The parameter `state` SHALL filter to `open` (not passed) or `completed` (passed) attempts, and `status` to attempts with that status. The parameters `language`, `tool` and `topic` SHALL match when the attempted version lists the value, `difficulty` exactly, `maxMinutes` (1 to 10000) estimated minutes up to the value, and `owner` the kata's owner's handle case-insensitively or `katalog` for platform katas. `q` (at most 500 characters) SHALL match an attempt when each of its words, as runs of letters and digits, occurs case-insensitively in the kata's name or the attempted version's title or summary. All filters SHALL be combined with AND. `sort` SHALL order by `activity` (most recent activity first, the default), `started` (most recently started first) or `title` (the attempted version's title, or the kata's name when it is empty, case-insensitively), ties broken by the more recently started attempt. The parameters `offset` (0 or more, default 0) and `limit` (1 to 100) SHALL select the positions `offset + 1` to `offset + limit` of that order; without `limit` every attempt from `offset` on SHALL be returned. Every answer SHALL contain `total`, the number of attempts the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when `limit` is given and that is less than `total`, and `null` otherwise. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Open attempts
- **WHEN** `bob` has one passed and one unpassed attempt and requests `GET /api/v1/attempts?state=open`
- **THEN** only the unpassed attempt is returned

#### Scenario: Needs corrections
- **WHEN** `bob` has attempts with the statuses `in_progress`, `needs_corrections` and `passed` and requests `status=needs_corrections`
- **THEN** only the attempt with status `needs_corrections` is returned

#### Scenario: Filters of the attempted version
- **WHEN** `bob` attempted `v1.0.0` of `alice/go-worker-pool`, which lists the topic `concurrency`, and its latest version `v2.0.0` no longer does, and he requests `topic=concurrency&owner=alice`
- **THEN** that attempt is returned

#### Scenario: Words
- **WHEN** `bob` has attempts at `alice/go-worker-pool` titled `Worker pool with channels` and `katalog/sql-joins` titled `Joins by example`, and requests `q=pool%20channels`
- **THEN** only the attempt at `alice/go-worker-pool` is returned

#### Scenario: Order by title
- **WHEN** `bob` has those two attempts and requests `sort=title`
- **THEN** the attempt at `katalog/sql-joins` comes first

#### Scenario: Resume information
- **WHEN** `bob` lists his attempts from a new workspace
- **THEN** each attempt carries the clone URL, repository name and branch needed to clone it

#### Scenario: Languages of the attempted version
- **WHEN** `bob` has an attempt at a kata version whose manifest lists the language `go` and no tools
- **THEN** the attempt's kata carries the languages `["go"]` and an empty list of tools

#### Scenario: Pages of attempts
- **WHEN** `bob` has 23 attempts and requests `limit=10`, then `offset=10&limit=10`, then `offset=20&limit=10`
- **THEN** the answers hold 10, 10 and 3 attempts, each attempt exactly once, with `total` 23 and `nextOffset` 10, 20 and `null`

#### Scenario: Unpaged by default
- **WHEN** `bob` has 23 attempts and requests `GET /api/v1/attempts`
- **THEN** all 23 are returned, most recent activity first, with `total` 23 and `nextOffset` `null`

#### Scenario: Invalid limit
- **WHEN** a client requests `GET /api/v1/attempts?limit=101`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Invalid status
- **WHEN** a client requests `GET /api/v1/attempts?status=done`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Invalid order
- **WHEN** a client requests `GET /api/v1/attempts?sort=newest`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/attempts`
- **THEN** it receives status 401

## ADDED Requirements

### Requirement: Attempt facets
A signed-in user SHALL be able to list the values of one attempt filter with `GET /api/v1/attempts/facets`, taking `field` as one of `language`, `tool`, `topic`, `difficulty` and `owner`, `term` of at most 100 characters, `limit` from 1 to 50 (default 10) and the attempt listing's filters with its validation. The values SHALL be taken from the attempted versions of the attempts `GET /api/v1/attempts` would return to the user with the same filters, the requested field's own filter cleared, owner values being the attempted katas' owners, and each SHALL carry the number of such attempts that list it. Term matching, value order and owner values SHALL be as for the search's facet value suggestions. Filtering the attempt listing by a returned value together with the same other filters SHALL yield as many attempts as its count. Invalid parameters SHALL be rejected with status 400 and code `bad_request`; anonymous requests SHALL receive status 401.

#### Scenario: Owners of open attempts
- **WHEN** `bob` has three open attempts at katas of `alice`, one at a platform kata and one passed attempt at a kata of `carol`, and requests `field=owner&term=a&state=open`
- **THEN** he receives `{"values":[{"value":"alice","count":3},{"value":"katalog","count":1}]}`

#### Scenario: Only own attempts
- **WHEN** only `dave` has an attempt at a kata listing `wasm` and `bob` requests `field=topic&term=wasm`
- **THEN** `bob` receives no values

#### Scenario: Not a facet
- **WHEN** `bob` requests `field=status`
- **THEN** he receives status 400 with code `bad_request`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/attempts/facets?field=topic`
- **THEN** it receives status 401
