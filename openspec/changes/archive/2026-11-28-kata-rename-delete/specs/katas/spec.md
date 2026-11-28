## ADDED Requirements

### Requirement: Renaming katas
Users who may write a kata SHALL be able to rename it, draft or published, with `PATCH /api/v1/katas/{owner}/{name}` and a body naming the new `name`, receiving the kata under its new name. Naming rules and conflicts SHALL be those of repositories. A rename SHALL keep the kata's id, short id, versions, attempts and repository contents. Renaming a kata to its current name SHALL change nothing. A user who may read but not write the kata SHALL receive status 403 with code `forbidden`.

#### Scenario: Rename a draft
- **WHEN** `smoke` patches `/api/v1/katas/smoke/cc-first-session` with `{"name":"claude-code-first-session"}`
- **THEN** the response has status 200, `name` `claude-code-first-session` and `cloneUrl` `<public URL>/git/smoke/claude-code-first-session.git`, and the short id is unchanged

#### Scenario: Rename a published kata
- **WHEN** `alice` renames `go-worker-pool`, which has versions `v1.0.0` and `v1.1.0` and attempts by `bob`, to `go-bounded-workers`
- **THEN** `alice/go-bounded-workers` lists both versions, `bob`'s attempts refer to it, and his attempt repository keeps its name `go-worker-pool-1`

#### Scenario: Name taken
- **WHEN** `alice` renames a kata to the name of another of her repositories
- **THEN** she receives status 409 with code `repository_exists`

#### Scenario: Invalid name
- **WHEN** `alice` renames a kata to `Go_Workers`
- **THEN** she receives status 400 with code `invalid_repository`

#### Scenario: Another user
- **WHEN** `bob` patches `alice`'s published kata with a new name
- **THEN** he receives status 403 with code `forbidden`

### Requirement: Renamed kata addresses
After a rename, a `GET` or `HEAD` request for the kata's old api path, or a path below it, SHALL be answered with status 302 to the same path under the kata's current owner segment and name, keeping the query string, when the requester may read the kata, following the repository redirect rules. Otherwise, and for any other method, the old path SHALL be answered as a kata that does not exist. Kata references in request bodies SHALL NOT follow redirects.

#### Scenario: Old path redirected
- **WHEN** a client requests `GET /api/v1/katas/alice/go-worker-pool` after the kata was renamed to `go-bounded-workers`
- **THEN** it receives status 302 with location `/api/v1/katas/alice/go-bounded-workers`

#### Scenario: Path below the kata
- **WHEN** a signed-in client requests `GET /api/v1/katas/alice/go-worker-pool/files/pool.go?ref=v1.0.0` after that rename
- **THEN** the location is `/api/v1/katas/alice/go-bounded-workers/files/pool.go?ref=v1.0.0`

#### Scenario: Write to the old path
- **WHEN** `alice` sends `DELETE /api/v1/katas/smoke/cc-first-session` after `smoke` renamed that draft
- **THEN** she receives status 404 and nothing is deleted

#### Scenario: Draft of another user
- **WHEN** `bob` requests the old path of `alice`'s renamed draft
- **THEN** he receives status 404

#### Scenario: Old name in a body
- **WHEN** `bob` posts `{"kata":"alice/go-worker-pool"}` to `/api/v1/attempts` after the rename
- **THEN** he receives status 404 with code `not_found`

### Requirement: Deleting drafts
Users who may write a draft SHALL be able to delete it with `DELETE /api/v1/katas/{owner}/{name}`, answered with status 204, which SHALL remove the kata, its repository with its storage, its redirects and its search entries, after which its name is free. A published kata SHALL NOT be deleted: the request SHALL be answered with status 409 and code `kata_published` and change nothing. A user who may read but not write the kata SHALL receive status 403 with code `forbidden`.

#### Scenario: Delete a draft
- **WHEN** `smoke` deletes the draft `smoke/sdd-first-change`
- **THEN** the response has status 204, the kata and its clone URL answer 404, and `smoke` can create a new kata named `sdd-first-change`

#### Scenario: Published kata
- **WHEN** `alice` deletes her published kata `go-worker-pool`
- **THEN** she receives status 409 with code `kata_published` and the kata, its versions and attempts are unchanged

#### Scenario: Git service unavailable
- **WHEN** a draft is deleted while the git service cannot be reached
- **THEN** the request fails with status 503 and code `git_unavailable` and the draft still exists

#### Scenario: Another user
- **WHEN** `bob` deletes `alice`'s draft
- **THEN** he receives status 404, as for a kata that does not exist

### Requirement: Private katas
Users who may write a published kata SHALL be able to make it private and readable again with `PATCH /api/v1/katas/{owner}/{name}` and `visibility` `private` or `signed_in`, which SHALL set its repository's visibility. To everyone who may not write it, a private kata SHALL be answered as a kata that does not exist, by every kata endpoint, the git endpoint and the short link, and SHALL be neither listed nor found by search. A private kata SHALL keep its versions and attempts, and new versions SHALL be published without changing its visibility. A draft's visibility SHALL NOT be changed: the request SHALL be answered with status 409 and code `kata_draft`. Whether a kata is a draft SHALL depend only on whether it has a published version. Kata responses SHALL carry the kata's `visibility`. A body without `name` and `visibility`, or with another visibility, SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Make private
- **WHEN** `alice` patches `/api/v1/katas/alice/go-worker-pool` with `{"visibility":"private"}`
- **THEN** the response has `visibility` `private` and `draft` false, and `bob` receives 404 for the kata, its versions and its clone URL

#### Scenario: Owner still sees it
- **WHEN** `alice` requests her private kata `go-worker-pool`
- **THEN** she receives it with its versions

#### Scenario: New version of a private kata
- **WHEN** `alice` pushes `v1.2.0` to her private kata
- **THEN** `v1.2.0` is published and the kata stays private

#### Scenario: Readable again
- **WHEN** `alice` patches the private kata with `{"visibility":"signed_in"}`
- **THEN** `bob` can read and clone it again and it is listed in the catalogue

#### Scenario: Draft
- **WHEN** `alice` patches her draft `rust-lifetimes` with `{"visibility":"signed_in"}`
- **THEN** she receives status 409 with code `kata_draft`

## MODIFIED Requirements

### Requirement: Catalogue listing
`GET /api/v1/katas` SHALL list, to anyone, published katas that are not private, plus the drafts and private katas the requester may write, newest kata first, each with owner, name, draft flag, visibility, the latest version and the latest version's title, summary, licence, languages, tools, topics, difficulty and estimated minutes. It SHALL filter by exact owner, language, tool, topic, difficulty and licence, combined with AND, and SHALL page by `after` (the id of the last kata of the previous page) and `limit` (1 to 100, default 50). Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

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
