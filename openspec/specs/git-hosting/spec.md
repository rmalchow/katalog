# git-hosting Specification

## Purpose
TBD - created by archiving change git-hosting. Update Purpose after archive.
## Requirements
### Requirement: Repositories
The api SHALL keep a record of every hosted repository with an owner (a user, or the platform), a name, a kind (`kata`, `attempt`, `workspace`, `persona` or `agent`) and a visibility (`signed_in` or `private`). Names SHALL consist of 1 to 100 lowercase letters, digits and single hyphens between them, and SHALL be unique per owner across all kinds. Repositories of kind `agent` SHALL be owned by the platform. Repositories of kind `workspace` SHALL be private.

#### Scenario: Duplicate name for one owner
- **WHEN** a repository is created with the owner and name of an existing repository of another kind
- **THEN** the creation is rejected with status 409 and code `repository_exists`

#### Scenario: Same name for different owners
- **WHEN** `alice` and `bob` each create a repository named `go-worker-pool`
- **THEN** both repositories exist

#### Scenario: Community agent definition
- **WHEN** a repository of kind `agent` is created with a user as owner
- **THEN** the creation is rejected with status 400 and code `invalid_repository`

#### Scenario: Visible workspace
- **WHEN** a repository of kind `workspace` is created with visibility `signed_in`
- **THEN** the creation is rejected with status 400 and code `invalid_repository`

### Requirement: Git endpoint
The git service SHALL serve the git smart HTTP protocol for clone, fetch and push at `<public URL>/git/<owner>/<name>.git`, where `<owner>` is the owner's current handle or `katalog` for platform repositories, and the `.git` suffix is optional. Requests outside the smart HTTP protocol SHALL be answered with 404.

#### Scenario: Clone and push
- **WHEN** the owner clones `/git/alice/go-worker-pool.git` with a valid token, commits and pushes
- **THEN** a later clone contains the pushed commit

#### Scenario: Suffix omitted
- **WHEN** a user clones `/git/alice/go-worker-pool`
- **THEN** the clone succeeds as with `/git/alice/go-worker-pool.git`

#### Scenario: Dumb protocol
- **WHEN** a client requests `/git/alice/go-worker-pool.git/objects/info/packs`
- **THEN** it receives status 404

#### Scenario: Handle renamed
- **WHEN** the owner of `/git/alice/go-worker-pool.git` changes their handle to `alicia`
- **THEN** the repository is served at `/git/alicia/go-worker-pool.git` with its history and the old path answers 404

### Requirement: Git authentication
Every git request SHALL be authenticated with HTTP Basic credentials whose password is a valid personal access token or OAuth access token; the username SHALL be ignored. Tokens SHALL be validated through the api's token description. A request without credentials or with an invalid token SHALL receive status 401 with a `WWW-Authenticate: Basic` challenge. There SHALL be no anonymous access.

#### Scenario: No credentials
- **WHEN** a client requests a repository's ref listing without credentials
- **THEN** it receives status 401 with `WWW-Authenticate: Basic realm="Katalog"`

#### Scenario: Invalid token
- **WHEN** a client sends an expired or unknown token as the password
- **THEN** it receives status 401

### Requirement: Git token scopes
Reading (clone, fetch) SHALL require a token with scope `git:read` or `git:write`; pushing SHALL require scope `git:write`. A valid token lacking the required scope SHALL receive status 403.

#### Scenario: Token without git scope
- **WHEN** a client clones with a token whose only scope is `katalog`
- **THEN** it receives status 403

#### Scenario: Read-only token pushes
- **WHEN** the owner pushes with a token whose only scope is `git:read`
- **THEN** it receives status 403

### Requirement: Repository permissions
The api SHALL decide permissions: a user-owned repository SHALL be readable by any active user when its visibility is `signed_in` and only by its owner when `private`, and writable only by its owner. A platform repository SHALL be readable by any active user when `signed_in` and only by admins when `private`, and writable only by admins. A repository the user may not read SHALL be answered exactly like a missing one, with status 404. A write to a readable repository the user may not write SHALL receive status 403.

#### Scenario: Read another user's repository
- **WHEN** `bob` clones `alice`'s repository with visibility `signed_in`
- **THEN** the clone succeeds

#### Scenario: Push to another user's repository
- **WHEN** `bob` pushes to `alice`'s repository with a `git:write` token
- **THEN** he receives status 403

#### Scenario: Private repository of another user
- **WHEN** `bob` clones `alice`'s private repository
- **THEN** he receives status 404, as for a repository that does not exist

#### Scenario: Platform repository
- **WHEN** an admin pushes to `/git/katalog/socratic-questioner.git`
- **THEN** the push is accepted, while the same push by a non-admin receives status 403

### Requirement: Internal service endpoints
Endpoints that services call on each other SHALL live under `/internal/v1/`, SHALL NOT be routed from outside, and SHALL require `Authorization: Bearer` with the shared secret `KATALOG_INTERNAL_SECRET` of at least 32 characters, compared in constant time; any other request SHALL receive status 401 with code `unauthorized`. The git service SHALL refuse to start without the secret and the api's internal URL. The api SHALL accept the secret and the git service's internal URL only together; without them, git hosting SHALL be disabled.

#### Scenario: Wrong secret
- **WHEN** a request to `/internal/v1/git/access` carries a different secret
- **THEN** it receives status 401 with code `unauthorized`

#### Scenario: Git service misconfigured
- **WHEN** the git service starts without `KATALOG_INTERNAL_SECRET`
- **THEN** it exits with an error naming `KATALOG_INTERNAL_SECRET`

#### Scenario: Git hosting disabled
- **WHEN** the api runs without `KATALOG_GIT_INTERNAL_URL` and `KATALOG_INTERNAL_SECRET`
- **THEN** `/internal/v1/` answers 404 and creating a repository fails with status 503 and code `git_unavailable`

### Requirement: Repository storage
Only the git service SHALL read or write repository files. Each repository SHALL be stored as a bare repository named by its id, independent of owner handle and name, with `main` as its initial branch. Creating a repository SHALL insert its record and have the git service initialise it, such that a failed initialisation leaves no record and repeated initialisation of the same id is harmless.

#### Scenario: Git service unavailable during creation
- **WHEN** a repository is created while the git service cannot be reached
- **THEN** the creation fails with status 503 and code `git_unavailable` and no record exists

#### Scenario: Repeated initialisation
- **WHEN** the git service is asked twice to initialise the same id
- **THEN** both requests succeed and the repository is unchanged by the second

### Requirement: Admin repository creation
Admins SHALL be able to create a repository for a user or the platform with `POST /api/v1/admin/repositories`, receiving its id, owner, name, kind, visibility, clone URL and creation time. An unknown owner SHALL be rejected with status 400 and code `unknown_owner`.

#### Scenario: Create a kata repository
- **WHEN** an admin posts `{"owner":"alice","name":"go-worker-pool","kind":"kata","visibility":"signed_in"}`
- **THEN** the response has status 201 and `cloneUrl` `<public URL>/git/alice/go-worker-pool.git`

#### Scenario: Non-admin
- **WHEN** a user without the admin role posts to `/api/v1/admin/repositories`
- **THEN** the request is rejected with status 403

### Requirement: Push policy
Before any ref of a push is updated, the git service SHALL submit the push's ref updates, each with ref name, old and new object id, together with the repository and the pushing user, to the api. The api SHALL return every rejection it finds, each with a ref and a reason; any rejection SHALL reject the whole push, and the reasons SHALL be shown to the pusher. The api SHALL reject the push when the user is not active or may not write the repository, and SHALL apply the rules that later capabilities register. If the api cannot be reached, the push SHALL be rejected.

#### Scenario: Permission lost during push
- **WHEN** a push reaches the policy check after the pusher's account was disabled
- **THEN** the push is rejected and no ref changes

#### Scenario: Reasons shown
- **WHEN** a push is rejected with a reason for `refs/tags/v1.0`
- **THEN** the pusher's git output contains `remote: katalog: refs/tags/v1.0:` followed by the reason

#### Scenario: Api unreachable
- **WHEN** the api cannot be reached during the policy check
- **THEN** the push is rejected and no ref changes

### Requirement: Protected refs
Ref name patterns SHALL be registrable as protected per repository kind. A protected ref SHALL be creatable but SHALL NOT be moved or deleted by a push.

#### Scenario: Protected ref moved
- **WHEN** `refs/tags/submission/*` is protected for kind `attempt` and a push moves `refs/tags/submission/1` in an attempt repository
- **THEN** the push is rejected with a reason for that ref

#### Scenario: Protected ref deleted
- **WHEN** a push deletes a ref matching a protected pattern of the repository's kind
- **THEN** the push is rejected

#### Scenario: Protected ref created
- **WHEN** a push creates a ref matching a protected pattern of the repository's kind
- **THEN** the creation is not rejected by protection

#### Scenario: Other kind unaffected
- **WHEN** `refs/tags/submission/*` is protected for kind `attempt` and a push moves `refs/tags/submission/1` in a kata repository
- **THEN** the push is not rejected by protection

### Requirement: Push notification
After a push has updated refs, the git service SHALL report the same ref updates to the api, which SHALL record the time of the repository's last push and notify the observers that later capabilities register. A failed report SHALL NOT fail the push.

#### Scenario: Last push recorded
- **WHEN** a push to a repository succeeds
- **THEN** the repository's last push time is the time of that push

#### Scenario: Report fails
- **WHEN** the api cannot be reached after the refs were updated
- **THEN** the push still succeeds and the pusher sees a warning

### Requirement: Push size limit
The git service SHALL refuse a push whose pack exceeds `KATALOG_GIT_MAX_PUSH_MB` mebibytes (default 100), and SHALL refuse pushes containing malformed objects.

#### Scenario: Oversized push
- **WHEN** a push carries a pack larger than the configured limit
- **THEN** the push fails and no ref changes

### Requirement: Admin repository listing
Admins SHALL be able to list repositories with `GET /api/v1/admin/repositories`, each with id, owner, name, kind, visibility, clone URL and creation time, filtered by kind, by owner (a handle or `katalog`) and by a substring of the name, combined with AND, and paged by `after` (the id of the last repository of the previous page) or by `offset` (0 or more), not both, and by `limit` (1 to 100, default 50). When `offset` is given, the answer SHALL contain `total`, the number of repositories the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when that is less than `total` and `null` otherwise. Repositories of kind `workspace` SHALL never be listed, and filtering by that kind or any unknown kind SHALL be rejected with status 400 and code `bad_request`. An unknown owner SHALL yield an empty list.

#### Scenario: Platform personas
- **WHEN** an admin requests `GET /api/v1/admin/repositories?kind=persona&owner=katalog`
- **THEN** the response lists the platform persona repositories with their clone URLs and nothing else

#### Scenario: Workspaces hidden
- **WHEN** `alice` owns a workspace and an admin requests `GET /api/v1/admin/repositories?owner=alice`
- **THEN** the workspace is not listed

#### Scenario: Workspace kind requested
- **WHEN** an admin requests `GET /api/v1/admin/repositories?kind=workspace`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Non-admin
- **WHEN** a user without the admin role requests `GET /api/v1/admin/repositories`
- **THEN** it receives status 403 with code `forbidden`

#### Scenario: Repositories by offset
- **WHEN** 25 repositories of kind `kata` exist and an admin requests `GET /api/v1/admin/repositories?kind=kata&offset=20&limit=10`
- **THEN** the answer holds 5 repositories with `total` 25 and `nextOffset` `null`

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

