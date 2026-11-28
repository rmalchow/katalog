## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: Version states
Every indexed version SHALL have a state: `pending_check` while it waits for its kata check, `published`, or `held` after a check flagged it, as the kata-checks capability defines. Only `published` versions SHALL count as published versions: they alone SHALL be listed, searched, startable, eligible as the latest version, and count towards a kata no longer being a draft. A version that is `pending_check` or `held` SHALL be visible, with its state, its content and the reason a pending version waits, only to users who may write the kata and to admins; to everyone else it SHALL be answered like a version that does not exist. A version's number SHALL stay taken in every state. A published version SHALL carry whether it was published without a check, and its publication time SHALL be the time it became published.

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
