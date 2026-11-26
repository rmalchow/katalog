## ADDED Requirements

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
