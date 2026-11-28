## MODIFIED Requirements

### Requirement: Catalogue listing
`GET /api/v1/katas` SHALL list, to anyone, published katas that are not private, plus the drafts and private katas the requester may write, newest kata first, each with owner, name, draft flag, visibility, the latest version with its publish time, the latest version's title, summary, licence, languages, tools, topics, difficulty and estimated minutes, the number of stars and the kata's stats. It SHALL filter by exact owner, language, tool, topic, difficulty and licence, combined with AND, and SHALL page by `after` (the id of the last kata of the previous page) and `limit` (1 to 100, default 50). The number of requests to the database SHALL NOT grow with the number of katas listed. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Filter by language
- **WHEN** a client requests `GET /api/v1/katas?language=go&difficulty=intermediate`
- **THEN** only published katas whose latest version lists `go` and has difficulty `intermediate` are returned

#### Scenario: Paging
- **WHEN** a client requests `limit=2` and then `after=<id of the second kata>&limit=2`
- **THEN** the second page continues with the third kata and repeats none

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

### Requirement: Kata stats
The kata detail `GET /api/v1/katas/{owner}/{name}`, every item of the catalogue listing and every search result SHALL carry, to everyone who may read the kata, `stats` with `attemptsStarted` and `attemptsPassed`: the number of attempts started at any version of the kata and the number of those passed. The counts SHALL name no learner and SHALL equal those of the attempts of the kata.

#### Scenario: Counts for an anonymous visitor
- **WHEN** 47 attempts at `alice/go-worker-pool` exist, 19 of them passed, and an anonymous client requests `GET /api/v1/katas/alice/go-worker-pool`
- **THEN** the response has `stats` with `attemptsStarted` 47 and `attemptsPassed` 19

#### Scenario: Every version counts
- **WHEN** `bob` started an attempt at `v1.0.0` and `carol` one at `v1.1.0` of the same kata
- **THEN** `stats.attemptsStarted` is 2

#### Scenario: Draft
- **WHEN** `alice` requests her draft `rust-lifetimes`
- **THEN** its `stats` has `attemptsStarted` 0 and `attemptsPassed` 0

#### Scenario: Same counts in a search
- **WHEN** a client requests `GET /api/v1/search/katas?owner=alice` and `GET /api/v1/katas/alice/go-worker-pool`
- **THEN** the search result for `go-worker-pool` carries the same `stats` as the detail
