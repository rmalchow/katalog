## ADDED Requirements

### Requirement: Repository redirects
Renaming a repository SHALL change only its record's name; its id and storage SHALL stay. Its previous owner and name SHALL be recorded as a redirect to the repository, which SHALL follow the repository through later renames. A redirect SHALL be keyed by the owner, not the owner's handle, SHALL lapse when a repository with the same owner and name is created or renamed to it, and SHALL be removed with its repository. The git endpoint SHALL answer an authenticated ref listing request (`info/refs`) for a redirected name with status 302 to the same request under the repository's current address when the user may read the repository, and SHALL serve the protocol's follow-up requests (`git-upload-pack`, `git-receive-pack`) for a redirected name as for the repository's current address, with the same authentication and authorization; every other request for a redirected name SHALL be answered as for a missing repository.

#### Scenario: Clone through the old URL
- **WHEN** `bob` clones `/git/alice/go-worker-pool.git` after `alice` renamed the kata to `go-bounded-workers`
- **THEN** the clone succeeds with the kata's history

#### Scenario: Push through the old URL
- **WHEN** `alice` pushes to a clone whose `origin` is still the old URL
- **THEN** the push lands in the renamed repository

#### Scenario: Renamed twice
- **WHEN** a repository is renamed from `a` to `b` and then to `c`
- **THEN** both `/git/alice/a.git` and `/git/alice/b.git` redirect to `/git/alice/c.git`

#### Scenario: Name reused
- **WHEN** `alice` renamed `go-worker-pool` and later creates a new kata named `go-worker-pool`
- **THEN** `/git/alice/go-worker-pool.git` serves the new repository and no longer redirects

#### Scenario: Handle changed
- **WHEN** `alice` renamed `go-worker-pool` to `go-bounded-workers` and then changed her handle to `alicia`
- **THEN** `/git/alicia/go-worker-pool.git` redirects to `/git/alicia/go-bounded-workers.git` and `/git/alice/go-worker-pool.git` answers 404

#### Scenario: Unreadable target
- **WHEN** `bob` requests the old URL of `alice`'s renamed draft
- **THEN** he receives status 404, as for a repository that does not exist

### Requirement: Repository deletion
Deleting a repository SHALL remove its record and have the git service remove its storage. When the git service cannot be reached, the deletion SHALL fail with status 503 and code `git_unavailable` and leave the record in place. Removing the storage of an id that has none SHALL succeed.

#### Scenario: Storage removed
- **WHEN** a repository is deleted
- **THEN** its record is gone and the git service holds no repository for its id

#### Scenario: Repeated removal
- **WHEN** the git service is asked twice to remove the same id
- **THEN** both requests succeed
