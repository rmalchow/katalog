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
- **THEN** the push is accepted and version `v1.2.0` is published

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
After a push to a kata repository, the api SHALL publish every valid version tag of the repository that is not yet published, storing its commit, manifest, resolved instructions and search text. A tag that fails validation at that point SHALL be skipped. The kata's latest version SHALL be its published version of highest precedence. Users who may write a kata SHALL be able to trigger the same synchronisation with `POST /api/v1/katas/{owner}/{name}/sync`.

#### Scenario: Latest by precedence
- **WHEN** `v2.0.0` is published and then `v1.0.1`
- **THEN** the kata's latest version is `v2.0.0`

#### Scenario: Missed notification healed
- **WHEN** the api was not notified of the push that created `v1.1.0` and a later push to the repository succeeds
- **THEN** `v1.1.0` is published

#### Scenario: Manual sync
- **WHEN** the owner posts to `/api/v1/katas/alice/go-worker-pool/sync` while a version tag is not yet published
- **THEN** the version is published and the response contains the kata

#### Scenario: Sync by another user
- **WHEN** `bob` posts to the sync endpoint of `alice`'s published kata
- **THEN** he receives status 403 with code `forbidden`

#### Scenario: Repeated sync
- **WHEN** the sync runs twice without new tags
- **THEN** the published versions are unchanged

### Requirement: Public metadata
Anyone, including anonymous clients, SHALL be able to read a published kata's metadata with `GET /api/v1/katas/{owner}/{name}` and its versions with `GET /api/v1/katas/{owner}/{name}/versions`, highest precedence first. Metadata SHALL comprise owner, name, clone URL, creation time, the latest version's number, commit and publication time, and from the latest version's manifest the title, summary, licence, languages, tools, topics, difficulty, estimated minutes, prerequisites, suggested persona, author names and URLs, and each objective's id, title and description. Metadata SHALL NOT include author email addresses, checks or instructions.

#### Scenario: Anonymous kata page
- **WHEN** an anonymous client requests `GET /api/v1/katas/alice/go-worker-pool` for a published kata
- **THEN** it receives status 200 with title, licence and objective titles, and without checks, instructions or author emails

#### Scenario: Versions listed
- **WHEN** versions `v1.0.0`, `v1.10.0` and `v1.9.0` are published
- **THEN** the versions list is `v1.10.0`, `v1.9.0`, `v1.0.0`

#### Scenario: Unknown kata
- **WHEN** a client requests a kata that does not exist or a repository of another kind
- **THEN** it receives status 404 with code `not_found`

### Requirement: Signed-in content
Signed-in users SHALL be able to read a published version with its content with `GET /api/v1/katas/{owner}/{name}/versions/{version}`, where `{version}` is a version tag or `latest`. The response SHALL contain that version's metadata, author email addresses, each objective's checks, and the learner instructions and, when present, the teacher instructions as Markdown text. Anonymous requests SHALL receive status 401.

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
`GET /api/v1/katas` SHALL list, to anyone, published katas plus the drafts the requester may write, newest kata first, each with owner, name, draft flag, the latest version and the latest version's title, summary, licence, languages, tools, topics, difficulty and estimated minutes. It SHALL filter by exact owner, language, tool, topic, difficulty and licence, combined with AND, and SHALL page by `after` (the id of the last kata of the previous page) and `limit` (1 to 100, default 50). Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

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

