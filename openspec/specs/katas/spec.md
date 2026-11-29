# katas Specification

## Purpose
TBD - created by archiving change kata-catalogue. Update Purpose after archive.
## Requirements
### Requirement: Katas
A kata SHALL be a repository of kind `kata`, owned by a user or the platform, and SHALL be addressed in the API by the same owner segment and name as its repository.

#### Scenario: Kata and repository share an address
- **WHEN** `alice` creates the kata `go-worker-pool`
- **THEN** it is served at `/api/v1/katas/alice/go-worker-pool` and cloned from `/git/alice/go-worker-pool.git`

#### Scenario: Owner renamed
- **WHEN** the owner of `alice/go-worker-pool` changes their handle to `alicia`
- **THEN** the kata is served at `/api/v1/katas/alicia/go-worker-pool` and the old path answers 404

### Requirement: Creating katas
A signed-in user SHALL be able to create a kata with `POST /api/v1/katas`, owned by themselves, receiving the kata with its clone URL. Only admins SHALL be able to create a kata owned by the platform. A user SHALL NOT be able to create a kata for another user. Naming rules and conflicts SHALL be those of repositories.

#### Scenario: Create own kata
- **WHEN** `alice` posts `{"name":"go-worker-pool"}`
- **THEN** the response has status 201, `draft` true and `cloneUrl` `<public URL>/git/alice/go-worker-pool.git`

#### Scenario: Platform kata by admin
- **WHEN** an admin posts `{"name":"go-worker-pool","owner":"katalog"}`
- **THEN** a platform kata is created and served at `/api/v1/katas/katalog/go-worker-pool`

#### Scenario: Platform kata by non-admin
- **WHEN** a user without the admin role posts `{"name":"x","owner":"katalog"}`
- **THEN** the request is rejected with status 403 and code `forbidden`

#### Scenario: Kata for another user
- **WHEN** `bob` posts `{"name":"x","owner":"alice"}`
- **THEN** the request is rejected with status 403 and code `forbidden`

#### Scenario: Name taken
- **WHEN** `alice` creates a kata named like one of her existing repositories
- **THEN** the request is rejected with status 409 and code `repository_exists`

#### Scenario: Anonymous
- **WHEN** an anonymous client posts to `/api/v1/katas`
- **THEN** it receives status 401

### Requirement: Drafts
A kata without a published version SHALL be a draft. A draft and its repository SHALL be visible only to users who may write the kata; to everyone else a draft SHALL be answered like a kata that does not exist. When a kata's first version is published, its repository SHALL become readable by signed-in users.

#### Scenario: Draft hidden
- **WHEN** `bob` requests `alice`'s draft kata or clones its repository
- **THEN** he receives status 404, as for a kata that does not exist

#### Scenario: Owner sees the draft
- **WHEN** `alice` lists katas
- **THEN** her draft is included with `draft` true

#### Scenario: First version published
- **WHEN** `alice` publishes `v1.0.0` of her draft
- **THEN** `bob` can clone the repository and the kata is listed for everyone

### Requirement: Version tags
A version of a kata SHALL be published by pushing a tag named `v` followed by three dot-separated decimal numbers without leading zeros (`vMAJOR.MINOR.PATCH`) that points, directly or through tag objects, to a commit. A tag whose name begins with `v` and a digit but does not have that form SHALL be rejected. Other tags and branches SHALL NOT be subject to this requirement. Versions SHALL be ordered by numeric precedence of major, minor and patch.

#### Scenario: Valid version tag
- **WHEN** `alice` pushes the tag `v1.2.0` on a commit with a valid manifest
- **THEN** the push is accepted and version `v1.2.0` is indexed, to be published as the kata-checks capability defines

#### Scenario: Malformed version tag
- **WHEN** `alice` pushes the tag `v1.0` or `v1.0.0-rc1` or `v01.0.0`
- **THEN** the push is rejected with a reason for that ref

#### Scenario: Other tag
- **WHEN** `alice` pushes the tag `before-refactor` on a commit without a manifest
- **THEN** the push is not rejected by this requirement and no version is published

#### Scenario: Branch not validated
- **WHEN** `alice` pushes `main` with an invalid manifest
- **THEN** the push is not rejected by this requirement

#### Scenario: Tag pointing to a tree
- **WHEN** a version tag points to an object that is not a commit and not a tag of a commit
- **THEN** the push is rejected with a reason for that ref

### Requirement: Validation on publish
A version tag SHALL be accepted only when the repository at its commit satisfies the kata manifest rules. When it does not, the push SHALL be rejected with one reason per manifest error, each naming the manifest file, the line where known, the path and the message. When the tagged commit cannot be read, the push SHALL be rejected.

#### Scenario: Invalid manifest
- **WHEN** `alice` pushes `v1.0.0` on a commit whose `katalog.yaml` has `license: mit` on line 10 and references a missing `TEACHER.md`
- **THEN** the push is rejected, no tag `v1.0.0` exists in the repository, and her git output contains `remote: katalog: refs/tags/v1.0.0: katalog.yaml:10: license:` and a line naming `instructions.teacher.file`

#### Scenario: Fixed and pushed again
- **WHEN** `alice` corrects the manifest, moves her local tag and pushes `v1.0.0` again
- **THEN** the push is accepted

#### Scenario: Tree unreadable
- **WHEN** the tagged commit cannot be read while the push is checked
- **THEN** the push is rejected and no ref changes

### Requirement: Licence
Every published version SHALL carry the licence named in its manifest; there SHALL be no default licence. The licence shown for a kata SHALL be that of its latest version, and each version SHALL keep the licence it was published with.

#### Scenario: No licence
- **WHEN** `alice` pushes a version tag on a commit whose manifest has no `license`
- **THEN** the push is rejected with a reason at path `license`

#### Scenario: Licence changes between versions
- **WHEN** `v1.0.0` was published under `MIT` and `v2.0.0` under `CC-BY-SA-4.0`
- **THEN** the kata shows `CC-BY-SA-4.0` and version `v1.0.0` still shows `MIT`

### Requirement: Immutable versions
Version tags SHALL be protected refs for repositories of kind `kata`. A published version's number, commit, metadata and content SHALL never change, and a version number SHALL NOT be published twice for the same kata.

#### Scenario: Move a version tag
- **WHEN** `alice` force-pushes `v1.0.0` to another commit
- **THEN** the push is rejected with a reason for `refs/tags/v1.0.0`

#### Scenario: Delete a version tag
- **WHEN** `alice` pushes the deletion of `v1.0.0`
- **THEN** the push is rejected

#### Scenario: Number already published
- **WHEN** a tag `v1.0.0` is created in a kata whose version `v1.0.0` is already published
- **THEN** the push is rejected with a reason for that ref

### Requirement: Indexing
After a push to a kata repository, the api SHALL index every valid version tag of the repository that is not yet indexed, storing its commit, manifest, resolved instructions and search text, and SHALL give it its state as the kata-checks capability defines. A tag that fails validation at that point SHALL be skipped. The kata's latest version SHALL be its published version of highest precedence, recomputed whenever a version's state changes. Neither a disabled, waiting or failing kata check nor a failure to queue it SHALL delay, refuse or undo the push. Users who may write a kata SHALL be able to trigger the same synchronisation with `POST /api/v1/katas/{owner}/{name}/sync`.

#### Scenario: Latest by precedence
- **WHEN** `v2.0.0` is published and then `v1.0.1`
- **THEN** the kata's latest version is `v2.0.0`

#### Scenario: Pending version not latest
- **WHEN** `v1.0.0` is published and `alice` pushes `v1.1.0`, which is `pending_check`
- **THEN** the kata's latest version stays `v1.0.0` until `v1.1.0` is published

#### Scenario: Missed notification healed
- **WHEN** the api was not notified of the push that created `v1.1.0` and a later push to the repository succeeds
- **THEN** `v1.1.0` is indexed

#### Scenario: Manual sync
- **WHEN** the owner posts to `/api/v1/katas/alice/go-worker-pool/sync` while a version tag is not yet published
- **THEN** the version is indexed and the response contains the kata

#### Scenario: Sync by another user
- **WHEN** `bob` posts to the sync endpoint of `alice`'s published kata
- **THEN** he receives status 403 with code `forbidden`

#### Scenario: Repeated sync
- **WHEN** the sync runs twice without new tags
- **THEN** the indexed versions are unchanged

### Requirement: Public metadata
Anyone, including anonymous clients, SHALL be able to read a published kata's metadata with `GET /api/v1/katas/{owner}/{name}` and its versions with `GET /api/v1/katas/{owner}/{name}/versions`, highest precedence first. Metadata SHALL comprise owner, name, short id, short URL (`<public URL>/k/<short id>`), clone URL, creation time, the latest version's number, commit and publication time, and from the latest version's manifest the title, summary, licence, languages, tools, topics, difficulty, estimated minutes, prerequisites, suggested persona, author names and URLs, and each objective's id, title and description, and `checked`, which SHALL be true only when the latest version was published after a kata check with the outcome `ok` or `advice`, or was released by an admin after a check flagged it. Metadata SHALL NOT include kata check outcomes, findings or recommendations, author email addresses, checks or instructions. The versions list SHALL hold the published versions for everyone and, for users who may write the kata and admins, also the versions that are `pending_check` or `held`, each version with its state, whether it was published without a check, and the reason a pending version waits.

#### Scenario: Anonymous kata page
- **WHEN** an anonymous client requests `GET /api/v1/katas/alice/go-worker-pool` for a published kata
- **THEN** it receives status 200 with title, licence and objective titles, and without checks, instructions or author emails

#### Scenario: Short link in the metadata
- **WHEN** a client requests `GET /api/v1/katas/alice/go-worker-pool` whose short id is `7m3q9xk2`
- **THEN** the response has `shortId` `7m3q9xk2` and `shortUrl` `<public URL>/k/7m3q9xk2`

#### Scenario: Checked mark
- **WHEN** the latest version was published after a check with outcome `advice`
- **THEN** the metadata has `checked` `true` and no outcome, findings or recommendations

#### Scenario: Not checked
- **WHEN** the latest version was published without a check
- **THEN** the metadata has `checked` `false`

#### Scenario: Versions listed
- **WHEN** versions `v1.0.0`, `v1.10.0` and `v1.9.0` are published
- **THEN** the versions list is `v1.10.0`, `v1.9.0`, `v1.0.0`

#### Scenario: Unknown kata
- **WHEN** a client requests a kata that does not exist or a repository of another kind
- **THEN** it receives status 404 with code `not_found`

### Requirement: Signed-in content
Signed-in users SHALL be able to read a published version with its content with `GET /api/v1/katas/{owner}/{name}/versions/{version}`, where `{version}` is a version tag or `latest`, meaning the latest published version. Users who may write the kata and admins SHALL also be able to read versions that are `pending_check` or `held`; for everyone else such a version SHALL be answered with status 404. The response SHALL contain that version's metadata, author email addresses, each objective's checks, and the learner instructions and, when present, the teacher instructions as Markdown text. Anonymous requests SHALL receive status 401.

#### Scenario: Content of the latest version
- **WHEN** `bob` requests `GET /api/v1/katas/alice/go-worker-pool/versions/latest`
- **THEN** he receives status 200 with the latest version's checks and learner and teacher instructions

#### Scenario: Older version
- **WHEN** `bob` requests version `v1.0.0` while `v1.0.1` is the latest
- **THEN** he receives the metadata and content of `v1.0.0`

#### Scenario: Anonymous content request
- **WHEN** an anonymous client requests a version's content
- **THEN** it receives status 401 with code `unauthorized`

#### Scenario: Unknown version
- **WHEN** `bob` requests version `v9.0.0` that was never published
- **THEN** he receives status 404 with code `not_found`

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

### Requirement: Repository files
Signed-in users SHALL be able to read a kata repository's files at a ref with `GET /api/v1/katas/{owner}/{name}/tree` and `GET /api/v1/katas/{owner}/{name}/files/{path}`, where the parameter `ref` is a published version tag or `main` and defaults to the latest version, or to `main` for a draft. Access SHALL follow the repository's read permission; a kata whose repository the user may not read SHALL be answered with status 404, as SHALL an unknown version, a path that is not a file at the ref and any other ref. The tree SHALL list the ref, the commit and the entries at that commit with their path, size and kind (`file`, `symlink` or `submodule`), ordered by path, at most 5000 of them and saying when the list was cut; a `main` without commits SHALL be answered with an empty tree and no commit. A file SHALL be answered with its path, ref, commit, size and kind, and with its content as text when it is valid UTF-8 without NUL bytes and at most 1 MiB; otherwise the response SHALL say whether the file is binary or too large and carry no content. A symlink's content SHALL be its target. Contents SHALL be returned inside a JSON document and never with the file's own media type. Anonymous requests SHALL receive status 401.

#### Scenario: Tree of a version
- **WHEN** `bob` requests `GET /api/v1/katas/alice/go-worker-pool/tree?ref=v1.0.0`
- **THEN** he receives the commit of `v1.0.0` and the entries `README.md`, `TEACHER.md`, `go.mod`, `katalog.yaml` and `pool.go`, each with its size and kind `file`

#### Scenario: Default ref
- **WHEN** `bob` requests the tree of `alice/go-worker-pool` without `ref` while `v1.1.0` is the latest version
- **THEN** the response names the ref `v1.1.0`

#### Scenario: Work in progress on main
- **WHEN** `alice` pushed a new file `worker_test.go` to `main` after publishing `v1.1.0` and `bob` requests the tree with `ref=main`
- **THEN** the tree contains `worker_test.go`, and the tree at `v1.1.0` does not

#### Scenario: Owner reads a draft
- **WHEN** `alice` requests the tree of her draft `rust-lifetimes` without `ref`
- **THEN** she receives the tree of `main`

#### Scenario: Other user and a draft
- **WHEN** `bob` requests the tree or a file of `alice`'s draft `rust-lifetimes`
- **THEN** he receives status 404

#### Scenario: Nothing pushed yet
- **WHEN** `alice` requests the tree of a draft whose repository has no commits
- **THEN** she receives the ref `main`, no commit and no entries

#### Scenario: Text file
- **WHEN** `bob` requests `GET /api/v1/katas/alice/go-worker-pool/files/pool.go?ref=v1.0.0`
- **THEN** he receives its size, kind `file` and its content as text

#### Scenario: Binary file
- **WHEN** a kata contains `docs/diagram.png` and `bob` requests it
- **THEN** the response says the file is binary, with its size and no content

#### Scenario: Large file
- **WHEN** a kata contains a 3 MiB `testdata/words.txt` and `bob` requests it
- **THEN** the response says the file is too large, with its size and no content

#### Scenario: Directory path
- **WHEN** `bob` requests `files/internal` and `internal` is a directory
- **THEN** he receives status 404

#### Scenario: Unknown ref
- **WHEN** `bob` requests the tree with `ref=feature-x`
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests the tree of `alice/go-worker-pool`
- **THEN** it receives status 401

### Requirement: Short ids
Every kata SHALL have a short id of 8 characters from the Crockford base32 alphabet (the digits and the lowercase letters without `i`, `l`, `o` and `u`), drawn at random when the kata is created, unique among katas and never changed. Short ids SHALL NOT be derived from any other identifier of the kata. Katas that exist when short ids are introduced SHALL receive one as well.

#### Scenario: New kata
- **WHEN** `alice` creates the kata `go-worker-pool`
- **THEN** the response carries a `shortId` such as `7m3q9xk2`, eight characters of `0123456789abcdefghjkmnpqrstvwxyz`

#### Scenario: Existing katas
- **WHEN** the api starts on a database whose katas have no short ids
- **THEN** every kata has a short id afterwards and no two are equal

#### Scenario: Owner renamed
- **WHEN** the owner of `alice/go-worker-pool` changes their handle to `alicia`
- **THEN** the kata's short id is unchanged

### Requirement: Short links
`GET <public URL>/k/<short id>` SHALL answer status 302 with the location `/katas/<owner>/<name>` of the kata's current owner segment and name, and a request for `/k/<short id>/<rest>` SHALL be redirected to `/katas/<owner>/<name>/<rest>`; the query string SHALL be kept. The short id SHALL be matched case-insensitively. A short id that names no kata, or a kata the requester may not read, SHALL be answered with status 404. Short links SHALL need no sign-in for katas readable by anyone and SHALL recognise the requester's browser session.

#### Scenario: Short link
- **WHEN** a browser opens `https://www.katalog.acmealias.org/k/7m3q9xk2`, the short link of `alice/go-worker-pool`
- **THEN** it receives status 302 with location `/katas/alice/go-worker-pool`

#### Scenario: Rest and query carried over
- **WHEN** a client requests `/k/7m3q9xk2/files/pool.go?version=v1.0.0`
- **THEN** the location is `/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0`

#### Scenario: Upper case
- **WHEN** a client requests `/k/7M3Q9XK2`
- **THEN** it is redirected as for `/k/7m3q9xk2`

#### Scenario: After a handle change
- **WHEN** `alice` changed her handle to `alicia` and a client requests `/k/7m3q9xk2`
- **THEN** the location is `/katas/alicia/go-worker-pool`

#### Scenario: Owner's draft
- **WHEN** `alice`, signed in, opens the short link of her draft `rust-lifetimes`
- **THEN** she is redirected to `/katas/alice/rust-lifetimes`

#### Scenario: Another user's draft
- **WHEN** `bob` or an anonymous client requests the short link of `alice`'s draft
- **THEN** it receives status 404

#### Scenario: Unknown short id
- **WHEN** a client requests `/k/zzzzzzzz` and no kata has that short id
- **THEN** it receives status 404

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

### Requirement: Stars
A signed-in user who may read a kata SHALL be able to star it with `PUT /api/v1/katas/{owner}/{name}/star` and remove their star with `DELETE` on the same path, each answered with status 200, the kata's number of stars and whether the requester has starred it. A user SHALL hold at most one star per kata; starring a starred kata and unstarring a kata without the user's star SHALL change nothing and succeed. Every kata response SHALL carry `stars`, the number of users who starred the kata, and the kata detail SHALL carry `starred` for a signed-in requester. Stars SHALL be kept when a kata becomes private, and SHALL be visible only to those who may read the kata. Anonymous requests SHALL receive status 401, and a kata the requester may not read SHALL be answered with status 404.

#### Scenario: Star
- **WHEN** `bob` requests `PUT /api/v1/katas/alice/go-worker-pool/star` while 12 users have starred it
- **THEN** he receives status 200 with `stars` 13 and `starred` true

#### Scenario: Star twice
- **WHEN** `bob` stars `alice/go-worker-pool` a second time
- **THEN** he receives status 200 and `stars` is unchanged

#### Scenario: Unstar
- **WHEN** `bob` requests `DELETE /api/v1/katas/alice/go-worker-pool/star`
- **THEN** he receives status 200 with `starred` false and `stars` one less

#### Scenario: Owner stars
- **WHEN** `alice` stars her own kata `go-worker-pool`
- **THEN** the star is counted

#### Scenario: Counts in listings
- **WHEN** a client lists or searches katas
- **THEN** each kata carries `stars`

#### Scenario: Private kata
- **WHEN** `bob` starred `alice/go-worker-pool` and `alice` makes it private
- **THEN** `bob` receives 404 for the kata and its star, and when `alice` makes it readable again `bob`'s star is counted and `starred` is true for him

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `PUT /api/v1/katas/alice/go-worker-pool/star`
- **THEN** it receives status 401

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

### Requirement: Version states
Every indexed version SHALL have a state: `pending_check` while it waits for its kata check, `published`, or `held` after a check flagged it, as the kata-checks capability defines. Only `published` versions SHALL count as published versions: they alone SHALL be listed, searched, startable, eligible as the latest version, and count towards a kata no longer being a draft. A version that is `pending_check` or `held` SHALL be visible, with its state, its content, the reason a pending version waits and the hold reason of a held version, only to users who may write the kata and to admins; to everyone else it SHALL be answered like a version that does not exist. A version's number SHALL stay taken in every state. A published version SHALL carry whether it was published without a check, and its publication time SHALL be the time it became published.

#### Scenario: Pending version hidden
- **WHEN** `v1.1.0` of `alice/go-worker-pool` is `pending_check` and `bob` requests its versions
- **THEN** the list has `v1.0.0` only and `bob` receives status 404 for `v1.1.0`

#### Scenario: Author sees the pending version
- **WHEN** `alice` requests the versions of `alice/go-worker-pool`
- **THEN** the list has `v1.1.0` with state `pending_check` and `v1.0.0` with state `published`

#### Scenario: First version pending
- **WHEN** `alice` pushes `v1.0.0` of her draft and it is `pending_check`
- **THEN** the kata stays a draft for everyone else until `v1.0.0` is published

#### Scenario: Number taken
- **WHEN** `v1.1.0` is `held` and `alice` pushes the tag `v1.1.0` again on another commit
- **THEN** the push is rejected because the version exists

### Requirement: Version quizzes
Indexing a version SHALL store its quizzes parsed from their files, each with id, `when`, file path and questionnaire body. A version read with `GET /api/v1/katas/{owner}/{name}/versions/{version}` SHALL carry `quizzes`, the empty list for a version without quizzes, each with id, `when`, `file`, `answerPath` `answers/<id>.yaml` and the body. Versions indexed before quizzes existed SHALL carry the empty list.

#### Scenario: Quizzes of a version
- **WHEN** `bob` requests `GET /api/v1/katas/katalog/go-dejava-zero-values/versions/v1.1.0`
- **THEN** the response carries `quizzes` with `prediction` (`when` `before_work`, `file` `quizzes/prediction.yaml`, `answerPath` `answers/prediction.yaml`) and `reflection`, each with its title and questions

#### Scenario: Format version 1
- **WHEN** `bob` requests version `v1.0.0` of the same kata
- **THEN** the response carries `quizzes` `[]`

