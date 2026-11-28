## MODIFIED Requirements

### Requirement: Reading workspaces
`GET /api/v1/workspaces` SHALL list the caller's own workspaces, newest first, and `GET /api/v1/workspaces/{id}` SHALL return one. Each workspace SHALL carry its id, owner, name, clone URL, persona and agent references with titles, generated commit, generation time, creation time and `outdated`. `outdated` SHALL be true when generating now would use different inputs than the last generation: the persona, the agent definition, the core template set, or any template variable. The listing's parameter `q` (at most 500 characters) SHALL match a workspace when each of its words, as runs of letters and digits, occurs case-insensitively in the workspace's name or its persona's or agent's name or title, and `outdated` (`true` or `false`) SHALL match workspaces with that value; the two SHALL be combined with AND. The parameters `offset` (0 or more, default 0) and `limit` (1 to 100) SHALL select the positions `offset + 1` to `offset + limit` of the listing; without `limit` every workspace from `offset` on SHALL be returned. Every listing answer SHALL contain `total`, the number of workspaces the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when `limit` is given and that is less than `total`, and `null` otherwise. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Persona updated
- **WHEN** an admin pushes a new valid commit to `katalog/socratic-questioner` after `alice` generated her workspace with it
- **THEN** her workspace is returned with `outdated` `true`

#### Scenario: Handle renamed
- **WHEN** `alice` changes her handle to `alicia` after generating her workspace
- **THEN** her workspace is returned with `outdated` `true` and `cloneUrl` under `/git/alicia/`

#### Scenario: Words
- **WHEN** `alice` has the workspaces `go-practice` (persona Socratic questioner, agent Claude Code) and `sql-notes` (persona Beginner coach, agent OpenCode) and requests `GET /api/v1/workspaces?q=coach%20open`
- **THEN** only `sql-notes` is returned, with `total` 1

#### Scenario: Outdated only
- **WHEN** only `go-practice` of those is outdated and `alice` requests `outdated=true`
- **THEN** only `go-practice` is returned

#### Scenario: Paged
- **WHEN** `alice` has 12 workspaces and requests `offset=10&limit=10`
- **THEN** the two oldest are returned with `total` 12 and `nextOffset` `null`, and `offset=0&limit=10` answers `nextOffset` 10

#### Scenario: Unpaged
- **WHEN** `alice` has 12 workspaces and requests `GET /api/v1/workspaces` without parameters
- **THEN** all 12 are returned with `total` 12 and `nextOffset` `null`
