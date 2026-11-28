## MODIFIED Requirements

### Requirement: Listing own attempts
A signed-in user SHALL be able to list their own attempts with `GET /api/v1/attempts`, most recent activity first, each with the kata's owner, name and title, the attempted version's summary, languages, tools, topics, difficulty and estimated minutes, version, repository name, branch, clone URL, status, progress, start time, last activity, time passed and number of submissions. The parameter `state` SHALL filter to `open` (not passed) or `completed` (passed) attempts. The parameters `offset` (0 or more, default 0) and `limit` (1 to 100) SHALL select the positions `offset + 1` to `offset + limit` of that order; without `limit` every attempt from `offset` on SHALL be returned. Every answer SHALL contain `total`, the number of attempts the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when `limit` is given and that is less than `total`, and `null` otherwise. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Open attempts
- **WHEN** `bob` has one passed and one unpassed attempt and requests `GET /api/v1/attempts?state=open`
- **THEN** only the unpassed attempt is returned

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
- **THEN** all 23 are returned with `total` 23 and `nextOffset` `null`

#### Scenario: Invalid limit
- **WHEN** a client requests `GET /api/v1/attempts?limit=101`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/attempts`
- **THEN** it receives status 401
