## Context

What exists when this change starts (F1 `platform-core`, F2 `identity` and F3
`oauth-authorization-server` archived; specs in `openspec/specs/{platform,identity,profiles,oauth}`):

- **Binaries**: `backend/cmd/api` (all domain logic, the only binary with database access) and
  `backend/cmd/mcp` (a stub). The foundation proposal's "modular monolith" rule: a separate binary
  only when it *runs* differently. git does: it streams large request bodies, forks a `git` process
  per request and owns a volume of repos. So it gets its own binary, which asks the api who may read
  or write what.
- **Config** (`backend/internal/config/config.go`): one struct and one `Load<Binary>()` per binary
  (`config.API`, `config.MCP`), a `loader` that collects every problem (`str`, `required`, `boolean`,
  `duration`, `oneOf`, `httpURL`, `integer`, `list`) and fails once. Each service gets only the
  variables it reads (AGENTS.md).
- **API conventions** (`backend/internal/httpx`): `WriteJSON`, `ReadJSON`, the error envelope
  `{"error":{"code","message"}}`, `NotFound`, `Internal`.
- **Persistence**: GORM structs embedding `db.Model` (UUIDv7 `ID` set in Go, `CreatedAt`,
  `UpdatedAt`), goose migrations embedded from `backend/migrations/`: `00001_instance_settings`,
  `00002_identity`, `00003_profile_visibility`, `00004_oauth`. kata-manifest (K1, next in line) adds
  no migration, so this change takes **`00005_repositories.sql`**.
- **Users** (`identity.User`): `Handle` (2–39 chars, `[a-z0-9]` with single hyphens, changeable by the
  user), `Role` (`admin`|`user`), `Status` (`pending`|`active`|`disabled`). The reserved-handle list
  in `backend/internal/identity/handle.go` already contains `git` (so `/git` can never be a profile
  URL) and `katalog` (so no user can be called that).
- **Tokens** (oauth spec, `backend/internal/oauth`): personal access tokens `katalog_pat_…` and OAuth
  access tokens `katalog_at_…`, both opaque, both with scopes from `katalog`, `git:read`, `git:write`
  (`git:write` implies `git:read`). `GET /api/v1/auth/token` with `Authorization: Bearer <token>`
  describes a valid token:

  ```json
  {"kind":"pat","user":{"id":"0193a6f2-5c1e-7b3a-9f4d-2e8c1a7b6d05","handle":"alice"},
   "scopes":["git:write"],"resource":null,"clientId":null,"name":"laptop git",
   "expiresAt":"2027-02-22T10:00:00Z"}
  ```

  and answers 401 `unauthorized` for anything else (unknown, expired, refresh token, disabled user).
  It is exempt from the "bearer tokens need the `katalog` scope" rule, precisely so that a git-only
  token can ask it. F3's design names it "the token validation entry point for git (L1)".
- **Dev stack** (`development/docker-compose.yml`): every Go service runs the dev image
  (`golang:1.26-alpine` plus `git`, `gcc`, air) with the repo mounted at `/app` and air rebuilding on
  save (`development/air/<binary>.toml`). Traefik routes by labels: `/api` on `www.` and `admin.` →
  api, OAuth paths on `www.` → api, `/mcp` on `www.` → mcp, everything else on `www.` → the Angular
  dev server at priority 1. mcp already gets `KATALOG_API_INTERNAL_URL: http://api:8080`.

Vocabulary used below, explained once:

- **Bare repository**: a repo directory with git's internals (`HEAD`, `objects/`, `refs/`) and no
  working tree. Servers keep repos this way; `git init --bare` makes one.
- **Ref**: a named pointer to a commit: a branch (`refs/heads/main`), a tag (`refs/tags/v1.2`). A push
  is a list of **ref updates**, each "move ref R from old commit O to new commit N". O is all zeros
  when R is being created, N is all zeros when R is being deleted.
- **Smart HTTP**: git's HTTP transport. A clone is two requests: `GET <repo>/info/refs?service=git-upload-pack`
  (the server lists its refs) and `POST <repo>/git-upload-pack` (the client says what it wants, the
  server answers with a **pack**, a compressed bundle of objects). A push is
  `GET <repo>/info/refs?service=git-receive-pack` and `POST <repo>/git-receive-pack` (the client
  sends ref updates and a pack). Nothing else is needed; the older "dumb" protocol (fetching raw files
  under `objects/`) is not served.
- **`git http-backend`**: the server half of smart HTTP, shipped with git as a CGI program. **CGI**
  is the old web convention of running a program per request with the request described in
  environment variables (`PATH_INFO`, `QUERY_STRING`, `REQUEST_METHOD`, `CONTENT_TYPE`, …) and the
  body on stdin; the program writes headers and body to stdout. Go's standard library implements the
  calling side in `net/http/cgi`.
- **Server-side hooks**: programs git runs during `receive-pack`. **pre-receive** gets all ref updates
  of a push on stdin (`<old> <new> <ref>` per line) *before* any ref moves; a non-zero exit rejects the
  whole push, and whatever it printed to stderr reaches the pusher as `remote: …` lines.
  **post-receive** gets the same lines *after* the refs moved; its exit code cannot undo anything.

## Goals / Non-Goals

**Goals:**

- Clone, fetch and push over HTTPS with stock git clients, authenticated by Katalog tokens.
- One URL scheme and one table for every repo kind the library needs (kata, attempt, workspace,
  persona, agent).
- The api decides every permission question; the git binary decides nothing about people.
- Only the git binary touches the repo files.
- A push policy that later changes extend (L2 version tags, L3 submission tags) without touching the
  git binary or the hook contract again.
- A real end-to-end test with the real `git` client.

**Non-Goals:**

- Anonymous access (no repo is readable without signing in for now).
- SSH transport, git LFS, partial clone tuning, protocol-level rate limiting.
- User-facing repo management: creating katas (L2), forking (L3), generating workspaces (L5),
  renaming or deleting repos, a repo browser in the UI. Only an admin create endpoint exists.
- Server-initiated writes into repos (L3's server-set `submission/N` tags, L5's generated commits):
  later changes add internal endpoints to the git binary for those.
- Backups (a self-host packaging concern; the repo root is one directory to back up).
- Caching token or permission answers.

## Worked example: `git clone`, then `git push`, end to end

Alice has a personal access token with scope `git:write`, created on her token page. The admin has
created her repo (`POST /api/v1/admin/repositories {"owner":"alice","name":"go-worker-pool","kind":"kata","visibility":"signed_in"}`),
which got id `0193c2d8-41aa-7e0b-b1f3-6d2e9a0c5f17`. She runs:

```
git clone https://x:katalog_pat_Hc71Lp…@www.katalog.acmealias.org/git/alice/go-worker-pool.git
```

(`x` is any username; git needs one in the URL to send a password. Putting a token into a URL
stores it in `.git/config`; a credential helper is the better habit, and L6's CLI will act as one.)

**Request 1, the probe.** git first asks without credentials:

```
GET /git/alice/go-worker-pool.git/info/refs?service=git-upload-pack
Host: www.katalog.acmealias.org
Git-Protocol: version=2
```

Traefik matches `Host(www.…) && PathPrefix(/git/)` and forwards to the `git` service on port 8082.
The git binary parses the path (owner `alice`, name `go-worker-pool`, rest `info/refs`, service
`git-upload-pack` → operation **read**), finds no `Authorization` header and answers:

```
HTTP/1.1 401 Unauthorized
WWW-Authenticate: Basic realm="Katalog"
Content-Type: text/plain; charset=utf-8

authentication required: use a Katalog access token as the password
```

**Request 2, with credentials.** git repeats the request with
`Authorization: Basic base64("x:katalog_pat_Hc71Lp…")`. The git binary takes the password and makes
two calls to the api over the compose network:

```
GET http://api:8080/api/v1/auth/token
Authorization: Bearer katalog_pat_Hc71Lp…
→ 200 {"kind":"pat","user":{"id":"0193a6f2-…","handle":"alice"},"scopes":["git:write"],…}
```

Scope check, in the git binary: the operation is read; `git:write` implies `git:read`; pass.

```
POST http://api:8080/internal/v1/git/access
Authorization: Bearer <KATALOG_INTERNAL_SECRET>
{"userId":"0193a6f2-…","owner":"alice","name":"go-worker-pool"}
→ 200 {"repositoryId":"0193c2d8-41aa-7e0b-b1f3-6d2e9a0c5f17","kind":"kata","canWrite":true}
```

The api looked up the user `alice`, then the repo `(owner alice, name go-worker-pool)`, and applied
the read rule (visibility `signed_in`, so any active user may read; she is also the owner, so she may
write). The git binary now runs `git http-backend` through `net/http/cgi` with, among others:

```
PATH_INFO=/0193c2d8-41aa-7e0b-b1f3-6d2e9a0c5f17.git/info/refs
QUERY_STRING=service=git-upload-pack
GIT_PROJECT_ROOT=/var/lib/katalog/git
GIT_HTTP_EXPORT_ALL=1
REMOTE_USER=alice
HTTP_GIT_PROTOCOL=version=2
```

`http-backend` serves `/var/lib/katalog/git/0193c2d8-….git` and answers 200 with
`Content-Type: application/x-git-upload-pack-advertisement` and the ref listing.

**Request 3, the pack.** git sends
`POST /git/alice/go-worker-pool.git/git-upload-pack` (same `Authorization`, git reuses it) with the
list of commits it wants. The git binary repeats the two api calls (no cache, see Decisions) and
runs `http-backend` again; the response is the pack. Clone done: three HTTP requests, four small api
calls.

**The push.** Alice commits and runs `git push origin main`. Requests: `GET …/info/refs?service=git-receive-pack`
(operation **write**: the git binary now requires scope `git:write` and `canWrite: true`), then
`POST …/git-receive-pack` with the ref update and the pack. Inside that second request
`http-backend` starts `git receive-pack`, which stores the objects and then runs the pre-receive hook
with this on stdin:

```
9f8e7d3c… 77c1aa52… refs/heads/main
```

The hook is the same `katalog-git` binary started as `katalog-git hook pre-receive`. It reads its
context from environment variables the git binary put into the CGI environment
(`KATALOG_REPO_ID`, `KATALOG_USER_ID`, `KATALOG_API_INTERNAL_URL`, `KATALOG_INTERNAL_SECRET`) and asks:

```
POST http://api:8080/internal/v1/git/pre-receive
Authorization: Bearer <KATALOG_INTERNAL_SECRET>
{"repositoryId":"0193c2d8-…","userId":"0193a6f2-…",
 "updates":[{"ref":"refs/heads/main","old":"9f8e7d3c…","new":"77c1aa52…"}]}
→ 200 {"rejections":[]}
```

Empty list: the hook exits 0, git moves `refs/heads/main`, then runs post-receive with the same
stdin, which sends the same body to `POST /internal/v1/git/post-receive` (→ 204; the api sets
`repositories.pushed_at` and calls any registered observers). Alice sees the usual
`main -> main`.

**A rejected push.** Suppose L2 has registered `refs/tags/v*` as protected for kind `kata`, and Alice
tries `git push --force origin v1.0` after moving the tag. The api answers
`{"rejections":[{"ref":"refs/tags/v1.0","reason":"protected ref: it cannot be moved or deleted"}]}`,
the hook prints and exits 1, and Alice sees:

```
remote: katalog: refs/tags/v1.0: protected ref: it cannot be moved or deleted
To https://www.katalog.acmealias.org/git/alice/go-worker-pool.git
 ! [remote rejected] v1.0 -> v1.0 (pre-receive hook declined)
error: failed to push some refs to 'https://www.katalog.acmealias.org/git/alice/go-worker-pool.git'
```

**Other outcomes**, as git prints them:

| Situation | git binary answers | git prints |
|---|---|---|
| wrong or expired token | 401 + `WWW-Authenticate: Basic` | `fatal: Authentication failed for '…'` |
| token without `git:read`/`git:write` (e.g. an MCP token with only `katalog`) | 403 | `The requested URL returned error: 403` |
| Bob (not the owner) pushes to Alice's repo | 403 on `info/refs?service=git-receive-pack` | `The requested URL returned error: 403` |
| repo does not exist, or is private and not Bob's | 404 | `fatal: repository '…' not found` |
| api unreachable | 503 | `The requested URL returned error: 503` |

## Decisions

### 1. Run `git http-backend` through `net/http/cgi`

`backend/internal/gitserver` handles authentication and authorization in Go, then hands the request
to `cgi.Handler{Path: <git>, Args: ["http-backend"], Env: […]}` with the URL path rewritten from
`/git/alice/go-worker-pool.git/info/refs` to `/<repository id>.git/info/refs`. Everything below the
HTTP layer (pack negotiation, protocol v2, gzip request bodies, chunked uploads, ref locking,
concurrent pushes, hooks) is git's own, battle-tested code.

Rejected:

- **go-git as a server** (pure Go, `github.com/go-git/go-git`). Its server side is a library of
  pieces, not a server: protocol v2 and some capabilities are incomplete, it has no hook mechanism
  (we would write receive-pack's update logic ourselves), and it is a large new dependency. We would
  own correctness of a protocol we do not want to own.
- **Embedding Gitea, Forgejo or Soft Serve.** Each brings its own user database, permission model,
  token format and admin UI, which we would have to keep in sync with Katalog's users and tokens via
  their APIs or webhooks. Far more moving parts than ~400 lines of Go around `http-backend`.
- **Only indexing repos hosted on GitHub/GitLab.** Loses the login gate on kata content, the push
  hooks (version validation, protected submission tags) and self-hosting without third parties.
  Importing or mirroring can be added later on top of our own hosting.
- **Shelling out to `git upload-pack`/`git receive-pack` directly with `--stateless-rpc`.** That is
  what `http-backend` does internally, plus the HTTP framing and edge cases; reimplementing the
  framing gains nothing.

### 2. URL scheme: `/git/<owner>/<name>.git` on `www.`

- `<owner>` is a user's current handle, or `katalog` for platform repos (personas and agent
  definitions shipped with the instance). `katalog` is already a reserved handle, so it cannot clash.
- `<name>` follows the handle alphabet: lowercase letters, digits, single hyphens, 1–100 characters
  (`go-worker-pool`). Kata slugs from K1 already use this alphabet.
- One namespace per owner for all kinds, like GitHub: Alice's kata `go-worker-pool` and her workspace
  `my-go-workspace` are siblings. Names are unique per owner across kinds. How later changes name
  repos inside that namespace (e.g. L3's fork of `bob/go-channels` for Alice) is theirs to decide.
- The `.git` suffix is optional (`/git/alice/go-worker-pool/info/refs` works too), because people
  paste URLs both ways.
- Examples, one per kind:

  | Kind | Example URL path | Owner |
  |---|---|---|
  | kata | `/git/alice/go-worker-pool.git` | author |
  | attempt (the learner's fork holding attempt branches) | `/git/bob/go-worker-pool.git` | learner |
  | workspace | `/git/bob/my-go-workspace.git` | learner, always private |
  | persona | `/git/katalog/socratic-questioner.git` or `/git/carol/gentle-coach.git` | platform or community |
  | agent | `/git/katalog/claude-code.git` | platform only |

Rejected:

- **`git.<domain>` as its own host.** One more host for self-hosters to route and certify, for no
  functional gain; `www.` is where the OAuth issuer and the API already are.
- **`/<owner>/<name>.git` at the root, like GitHub.** `/<handle>` is the public profile page in the
  Angular app; routing `*.git` and `*/info/refs` away from the UI by regex is fragile.
- **The kind in the path** (`/git/katas/alice/go-worker-pool.git`). The kind is a property of the repo,
  not part of its identity; it would split one owner's namespace into five, and nothing in git cares.
- **Repository ids in URLs** (`/git/0193c2d8-….git`). Stable across renames, but unreadable in
  `git remote -v` and in documentation.

### 3. Repositories in the api, stored by id on disk

`backend/migrations/00005_repositories.sql`:

```sql
-- +goose Up
CREATE TABLE repositories (
    id         uuid        PRIMARY KEY,
    owner_id   uuid        REFERENCES users (id) ON DELETE RESTRICT,
    name       text        NOT NULL CHECK (name ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(name) <= 100),
    kind       text        NOT NULL CHECK (kind IN ('kata', 'attempt', 'workspace', 'persona', 'agent')),
    visibility text        NOT NULL CHECK (visibility IN ('signed_in', 'private')),
    pushed_at  timestamptz,
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT repositories_owner_name_key UNIQUE NULLS NOT DISTINCT (owner_id, name),
    CONSTRAINT repositories_agent_platform CHECK (kind <> 'agent' OR owner_id IS NULL),
    CONSTRAINT repositories_workspace_private CHECK (kind <> 'workspace' OR visibility = 'private')
);

-- +goose Down
DROP TABLE repositories;
```

- `owner_id NULL` means the platform. `UNIQUE NULLS NOT DISTINCT` (PostgreSQL 15+, we run 17) makes
  two platform repos with the same name collide, which a plain `UNIQUE` would allow because NULLs
  are distinct by default. The unique index also serves lookups by owner.
- **`ON DELETE RESTRICT`**: a user who owns repos cannot be deleted by accident. Today users are only
  deleted when an admin rejects a *pending* user, and pending users cannot get tokens, so they own
  nothing. When account deletion arrives it must decide what happens to repos and files.
- **Agent definitions only platform-owned, workspaces always private**: both are product rules from
  the kata-library proposal ("platform and operators only, never the community"; "only the owner sees a
  workspace"), enforced in Go for a clean 400 and in SQL as a backstop.
- **Visibility `signed_in` or `private`, no `public`.** Kata content is gated to signed-in users by
  product decision, and nothing else should be anonymous yet. Adding `public` later is a one-line
  CHECK change plus an anonymous path in the git binary. Same words as profile visibility.
- **`pushed_at`**: set by post-receive. The dashboard's "last activity" will want it, and it makes the
  post-receive path observable in tests without inventing anything else.
- **No `disk_path` column.** The path is derived: `<KATALOG_GIT_REPO_ROOT>/<id>.git`. Only the git
  binary knows the root. Rejected: storing the path (the brief suggested it). A stored path can
  disagree with the disk, leaks the volume layout into the api, and buys nothing while the rule is
  one line; a future layout change (e.g. sharding into subdirectories) is a git-binary-only change
  plus a one-off move.
- **Stored by id, addressed by handle.** Because the directory is named by id, a handle change
  (allowed by identity's account self-service) never moves files: the repo simply answers at the new
  URL. The old URL then answers 404. `// ponytail:` no redirects from old handles; GitHub-style
  redirects need a handle-history table, add it when users complain.

GORM model in `backend/internal/repos/models.go`:

```go
type Kind string       // KindKata "kata", KindAttempt "attempt", KindWorkspace "workspace", KindPersona "persona", KindAgent "agent"
type Visibility string // VisibilitySignedIn "signed_in", VisibilityPrivate "private"

const PlatformOwner = "katalog" // the <owner> path segment of platform repos

type Repository struct {
    db.Model
    OwnerID    *uuid.UUID `gorm:"type:uuid"` // nil: platform
    Name       string
    Kind       Kind
    Visibility Visibility
    PushedAt   *time.Time
}
func (Repository) TableName() string { return "repositories" }
```

### 4. Who may do what: scope in the git binary, permission in the api

Two questions, answered in two places, both must say yes:

1. **Scope** (what the *token* allows). Checked by the git binary from the token description:
   read needs `git:read` or `git:write`, write needs `git:write`. An MCP client's token (scope
   `katalog`) therefore cannot clone, and a CI token with `git:read` cannot push. The oauth design
   already said "git decides by scope, not resource", so OAuth tokens issued for the MCP resource with
   git scopes would work too; none are issued that way today.
2. **Permission** (what the *person* may do). Decided by the api in `repos.CanRead` / `repos.CanWrite`:

   | | read | write |
   |---|---|---|
   | user-owned, `signed_in` | any active user | the owner |
   | user-owned, `private` | the owner | the owner |
   | platform-owned (`katalog`), `signed_in` | any active user | admins |
   | platform-owned, `private` | admins | admins |

   Admins get no extra rights on user repos: "only the owner sees a workspace" holds against admins
   too. Moderation (hiding a kata) is a later change and will act through the api, not through git.

A repo the user may not read is answered exactly like a missing one (404), so private repo names do
not leak. A repo the user may read but not write answers 403 on the write operation.

Rejected: **one internal call carrying the token** (`POST /internal/v1/git/access {"token":…}`, the api
verifying the token itself). It saves one round trip per request, but duplicates F3's token validation
entry point inside a second endpoint and hides the scope decision in the api. Rejected: **scopes
checked in the api's access endpoint** (the git binary passing scopes along): the git binary already
has them, and the rule is about what *git* operation is allowed.

### 5. Internal endpoints protected by one shared secret

Both binaries serve a small internal surface under `/internal/v1/` on their normal listener:

| Binary | Endpoint | Called by |
|---|---|---|
| api | `POST /internal/v1/git/access` | git binary, per smart HTTP request |
| api | `POST /internal/v1/git/pre-receive` | pre-receive hook |
| api | `POST /internal/v1/git/post-receive` | post-receive hook |
| git | `PUT /internal/v1/repos/{id}` | api, when creating a repo |

Every request carries `Authorization: Bearer <KATALOG_INTERNAL_SECRET>`, checked by
`httpx.InternalOnly(secret, h)`: both values are hashed with SHA-256 and compared with
`crypto/subtle.ConstantTimeCompare` (equal-length inputs, no timing leak); a mismatch or missing header
answers 401 `unauthorized`. The secret must be at least 32 characters. Traefik routes only `/api`,
`/oauth/…`, `/.well-known/…` to the api and only `/git/` to the git binary, so `/internal/` is not
reachable from outside at all; the secret is the second wall, against anything else on the internal
network (mcp, a compromised container, a self-hoster's flat network).

Configuration (each service only gets what it reads):

| Binary | Variable | Notes |
|---|---|---|
| api | `KATALOG_INTERNAL_SECRET` | optional; with `KATALOG_GIT_INTERNAL_URL`, both or neither |
| api | `KATALOG_GIT_INTERNAL_URL` | e.g. `http://git:8082` |
| git | `KATALOG_INTERNAL_SECRET` | required |
| git | `KATALOG_API_INTERNAL_URL` | required, e.g. `http://api:8080` (same name mcp already uses) |
| mcp | — | gets neither |

When the api has neither, git hosting is off: `/internal/v1/` is not mounted (404), the admin create
endpoint answers 503 `git_unavailable`, and startup logs a warning. This keeps existing deployments
and the api's tests working without a git binary.

Rejected:

- **Network trust only** (no secret, rely on the compose network). Any process on that network,
  including mcp which handles untrusted client traffic, could then ask "may alice write?" with any
  user id and fake pushes to the policy. One shared secret is cheap.
- **A service token in the database** (a PAT for a "git service" user). Needs a bootstrapping story
  (who creates it before the first start?), rotation UI and a user that is not a person; and the api →
  git direction would still need something else.
- **Mutual TLS between binaries.** A certificate authority and rotation for two processes on one
  network; out of proportion.
- **Two secrets, one per direction.** Doubles configuration; anyone who can read one binary's
  environment can usually read the other's.
- **A separate internal listener port.** Equivalent isolation given path-based routing, at the cost of
  a second port per binary in every compose file and health check.

### 6. Only the git binary touches the volume

The api creates a repo in `repos.Service.Create` like this:

```
BEGIN
INSERT INTO repositories (id, owner_id, name, kind, visibility, …)          -- id is a fresh UUIDv7
PUT http://git:8082/internal/v1/repos/0193c2d8-…   (10 s timeout)           -- git binary initialises it
COMMIT                                                                      -- only if PUT answered 200/201
```

A unique violation answers 409 `repository_exists` before git is called. If the PUT fails, the
transaction rolls back and the caller gets `ErrGitUnavailable` (503). If the COMMIT fails after a
successful PUT, an empty bare repo stays on disk under an id no row refers to: harmless and invisible.
`// ponytail:` a DB transaction held across one short HTTP call; fine at this scale, and orphan
directories can be swept by comparing ids if they ever matter.

The git binary's create endpoint, `PUT /internal/v1/repos/{id}`:

1. `id` must parse as a UUID (it becomes a file name; nothing else is accepted).
2. If `<root>/<id>.git` exists → 200 `{"id":…,"created":false}` (idempotent, so a retry is safe).
3. Otherwise `git init --bare --initial-branch=main <root>/.tmp-<id>-<random>`, then `os.Rename` to
   `<root>/<id>.git` (atomic on one filesystem, so no request ever sees a half-initialised repo) →
   201 `{"id":…,"created":true}`.

Rejected: **the api writes to a shared volume** (runs `git init` itself). Two binaries writing the
same files, the api image needing git, the api knowing the layout, and a second volume mount on the
api in every deployment. Rejected: **the git binary creating repos lazily on first push.** Then the
api's table and the disk would disagree until someone pushes, and a typo in a URL would create a repo.

### 7. Hooks: one binary, configured per request, generic contract

**Installation.** At startup the git binary writes two scripts into a fresh temporary directory
(`os.MkdirTemp`, removed on shutdown):

```sh
#!/bin/sh
exec '/tmp/air/katalog-git' 'hook' 'pre-receive'
```

and the same for `post-receive`, where the command is `os.Executable()` plus `hook` (tests pass
their own command). It then points git at that directory **per request** through git's environment
configuration (`GIT_CONFIG_COUNT`, `GIT_CONFIG_KEY_n`, `GIT_CONFIG_VALUE_n`, git ≥ 2.31), alongside
the other server settings:

| Key | Value | Why |
|---|---|---|
| `core.hooksPath` | the temp directory | our hooks, for every repo |
| `receive.maxInputSize` | `KATALOG_GIT_MAX_PUSH_MB` × 2²⁰ (default 100 MiB) | a push cannot fill the disk |
| `receive.fsckObjects` | `true` | corrupt or malicious objects are refused on push |

plus `GIT_CONFIG_NOSYSTEM=1` and `GIT_CONFIG_GLOBAL=/dev/null`, so nothing outside the binary's
control changes git's behaviour. Repos on disk contain no hooks and no Katalog config: copying one
elsewhere yields a plain bare repo, and the binary's path can change (air rebuilds, image updates)
without touching repos. Server-side git commands that later changes run directly (e.g. L3 setting a
`submission/N` tag with `git update-ref`) do not run these hooks, which is what they want.

Rejected: **hook files inside each repo's `hooks/`** (Gitea's way): every repo must be rewritten when
the binary moves, and a repo's hooks are one `cp` away from running elsewhere. Rejected: **the
`update` hook** (one process per ref): N api calls for a push of N refs, and no view of the push as a
whole. pre-receive still reports reasons per ref.

**Context for the hook.** The git binary adds these to the CGI environment, and `git receive-pack`
passes them on to its hooks: `KATALOG_REPO_ID`, `KATALOG_USER_ID` (the pusher, from the token),
`KATALOG_API_INTERNAL_URL`, `KATALOG_INTERNAL_SECRET`. The hook is `gitserver.RunHook(name, stdin,
stderr, getenv, client) int`, called by `main` when `os.Args[1] == "hook"`, before any config is
loaded.

**Contract.** Both hooks send the same body:

```json
{"repositoryId":"0193c2d8-…","userId":"0193a6f2-…",
 "updates":[{"ref":"refs/tags/v1.0","old":"<40 or 64 hex>","new":"<40 or 64 hex>"}]}
```

- `POST /internal/v1/git/pre-receive` → 200 `{"rejections":[{"ref":"refs/tags/v1.0","reason":"…"}]}`.
  An empty list accepts the push. Any rejection rejects the whole push (git's pre-receive is
  all-or-nothing); the hook prints one line per rejection, `katalog: <ref>: <reason>`, or
  `katalog: <reason>` when `ref` is empty, and exits 1. 404 (unknown repo or user) or any transport
  error also rejects, with `katalog: push rejected: could not reach the server, try again`:
  **fail closed**, because accepting unchecked pushes would let protected refs move.
- `POST /internal/v1/git/post-receive` → 204. A failure prints
  `katalog: warning: the server was not notified of this push` and exits 0: the refs already moved,
  and failing the hook would only confuse the pusher.

"Created" and "deleted" are recognised by an all-zero `old` or `new` (any length, so SHA-256 repos
need no change).

### 8. The push policy in the api

`backend/internal/repos/policy.go`:

```go
type RefUpdate struct{ Ref, Old, New string }   // JSON: ref, old, new
func (u RefUpdate) Created() bool               // Old is all zeros
func (u RefUpdate) Deleted() bool               // New is all zeros

type Push struct {
    Repo    *Repository
    User    *identity.User
    Updates []RefUpdate
}
type Rejection struct{ Ref, Reason string }
type Rule func(ctx context.Context, p Push) []Rejection

type Policy struct{ /* protected map[Kind][]string; rules []Rule; observers []func(context.Context, Push) */ }

func (p *Policy) Protect(k Kind, pattern string)          // path.Match syntax; panics on a bad pattern (programmer error at wiring time)
func (p *Policy) AddRule(r Rule)
func (p *Policy) OnPushed(f func(ctx context.Context, p Push))
func (p *Policy) Check(ctx context.Context, push Push) []Rejection
func (p *Policy) Pushed(ctx context.Context, push Push)
```

`Check` runs, in order, and returns everything found (so the pusher sees all problems at once):

1. **Write permission**: the user must be `active` and `CanWrite` (re-checked here: the access check
   happened at `info/refs`, possibly a minute earlier, and roles can change). If not, one rejection
   with empty `ref` and reason `you may not push to this repository`, and nothing else is checked.
2. **Protected refs** for the repo's kind: an update whose ref matches a registered pattern and that
   is not a creation (i.e. a move or a delete) is rejected with
   `protected ref: it cannot be moved or deleted`. Creation stays allowed: L2's authors create version
   tags; L3 will add a rule that forbids *users* creating `refs/tags/submission/*`, since the server
   sets those without going through hooks.
3. **Registered rules**, in registration order (L2: "a new `refs/tags/v*` must carry a valid
   manifest").

`Pushed` (post-receive) sets `pushed_at = now()` and calls the observers in order, logging and
swallowing their errors, so one observer cannot block another.

Deviation (implementation): the signature is
`Pushed(ctx, push Push, record func(context.Context) error) error`, so `policy.go` stays free of
database access. The service passes the `pushed_at` recorder. `Pushed` calls `record` first, then
every observer whatever `record` returned, and returns `record`'s error. Observers keep the
signature `func(ctx, Push)` with no error result, so here "failing" means panicking: `Pushed` recovers
the panic, logs it and moves on to the next observer.

Patterns use `path.Match`, where `*` does not cross `/`: `refs/tags/submission/*` matches
`refs/tags/submission/3` but not `refs/tags/submission/3/x`. `// ponytail:` no `**`; add it when a
rule needs it.

The policy is a value on `repos.Service`, wired in `cmd/api/main.go`; later changes register on it
there (`reposSvc.Policy.Protect(repos.KindAttempt, "refs/tags/submission/*")`). Nothing is registered
in this change; tests register their own.

Rejected: **a plug-in interface with named policies per kind** (`type KindPolicy interface{…}`): the
three hooks above are all any planned change needs, and functions compose without a type hierarchy.
Rejected: **storing protected patterns in the database**: they are code-level invariants of each
kind, not settings.

### 9. The git binary's request handling

`backend/internal/gitserver`:

```
server.go       Options, New (finds git, checks the root, writes hooks), Mux, Close, repoPath
smarthttp.go    route parsing, Basic auth, scope check, access call, CGI
storage.go      PUT /internal/v1/repos/{id}
apiclient.go    tokenInfo, access, preReceive, postReceive (HTTP calls to the api)
hook.go         RunHook
```

```go
type Options struct {
    RepoRoot     string   // absolute, must exist and be writable
    APIURL       string   // KATALOG_API_INTERNAL_URL
    Secret       string   // KATALOG_INTERNAL_SECRET
    MaxPushBytes int64
    HookCommand  []string // main: {os.Executable(), "hook"}; tests: their own binary
    HTTP         *http.Client // nil: 10 s timeout client
}
func New(o Options) (*Server, error)
func (s *Server) Mux() *http.ServeMux   // "/git/" and "PUT /internal/v1/repos/{id}"
func (s *Server) Close() error          // removes the hooks directory
func RunHook(name string, stdin io.Reader, stderr io.Writer, getenv func(string) string, client *http.Client) int
```

Route parsing accepts exactly:

| Method | Path after `/git/<owner>/<name>[.git]/` | Query | Operation |
|---|---|---|---|
| GET | `info/refs` | `service=git-upload-pack` | read |
| GET | `info/refs` | `service=git-receive-pack` | write |
| POST | `git-upload-pack` | | read |
| POST | `git-receive-pack` | | write |

Anything else, including a malformed owner or name, answers 404 before any api call (dumb HTTP,
`HEAD`, `objects/…`, path tricks like `..` cannot reach `http-backend`). The order after parsing is
the worked example's: Basic credentials (missing or empty password → 401 with challenge) → token
description (401 from the api → 401 with challenge; other failure → 503) → scope (403) → access
(404 → 404; `canWrite` false on write → 403; failure → 503) → CGI. Error bodies are one line of
plain text. The `Authorization` header and the token are never logged; a decision log line carries
operation, owner, name, user handle and outcome.

`cgi.Handler` details: `Path` from `exec.LookPath("git")` at startup (start fails without git),
`Args: ["http-backend"]`, `Env` as in the worked example plus the git config of Decision 7,
`Stderr` into the logger. Git client headers (including `Git-Protocol`) become `HTTP_*` variables,
which is how protocol v2 reaches `http-backend`. Request bodies are streamed, chunked uploads (git
switches to them above its 1 MiB `http.postBuffer`) included.

Deviation (implementation): `net/http/cgi` rejects a request whose `TransferEncoding` is `chunked`.
It answers 400 "Chunked request bodies are not supported by CGI". So a push over 1 MiB failed until the
handler cleared `TransferEncoding` on the cloned request. With `ContentLength` -1, cgi sets no
`CONTENT_LENGTH` and streams the body, and `git http-backend` reads it to EOF. The 1.5 MiB push in the
integration test covers this.

Readiness (`/readyz`): the repo root is a writable directory. The binary listens on `:8082` by
default.

`// ponytail:` no caching of token or access answers: two api round trips per smart HTTP request,
four per clone, on the internal network. If that ever shows up, cache `(token hash, repo) → answer`
for a few seconds in the git binary.

### 10. Configuration

`config.Git` and `config.LoadGit()` in `backend/internal/config/config.go`:

| Field | Variable | Default | Validation |
|---|---|---|---|
| `Common` | `KATALOG_LISTEN_ADDR`, log and shutdown variables | `:8082` | as for every binary |
| `RepoRoot` | `KATALOG_GIT_REPO_ROOT` | `/var/lib/katalog/git` | absolute path |
| `APIInternalURL` | `KATALOG_API_INTERNAL_URL` | — | required, http(s) URL, trailing `/` trimmed |
| `InternalSecret` | `KATALOG_INTERNAL_SECRET` | — | required, ≥ 32 characters |
| `MaxPushBytes` | `KATALOG_GIT_MAX_PUSH_MB` | `100` | integer 1–102400, stored × 2²⁰ |

`config.API` gains `GitInternalURL` (`KATALOG_GIT_INTERNAL_URL`, http(s) URL, trailing `/` trimmed)
and `InternalSecret` (`KATALOG_INTERNAL_SECRET`, ≥ 32 characters), which must be set together
(error: `KATALOG_GIT_INTERNAL_URL and KATALOG_INTERNAL_SECRET must be set together`). A shared
`loader.secret(key)` helper does the length check for both.

The hook does not use `LoadGit`: it reads its four variables directly in `RunHook` and fails closed
when one is missing.

### 11. Admin endpoint

`POST /api/v1/admin/repositories` (`RequireAdmin`; F3 already makes `/api/v1/admin/` session-only):

```
{"owner":"alice","name":"go-worker-pool","kind":"kata","visibility":"signed_in"}
→ 201 {"id":"0193c2d8-…","owner":"alice","name":"go-worker-pool","kind":"kata",
       "visibility":"signed_in","cloneUrl":"https://www.katalog.acmealias.org/git/alice/go-worker-pool.git",
       "createdAt":"2026-11-24T12:00:00Z"}
```

`owner` is a handle or `katalog`. Errors: 400 `bad_request` (body), 400 `invalid_repository` (name,
kind or visibility not allowed, agent not platform-owned, workspace not private; the message says
which), 400 `unknown_owner`, 409 `repository_exists`, 503 `git_unavailable`. It exists so operators
can create platform repos and so the manual check needs no SQL; the real creation flows come with
L2, L3 and L5 and call `repos.Service.Create` directly.

### 12. Dev stack

- **Service `git`** in `development/docker-compose.yml`: the `go-service` anchor, `air -c
  ../development/air/git.toml`, environment `KATALOG_LISTEN_ADDR: ":8082"`,
  `KATALOG_GIT_REPO_ROOT: /var/lib/katalog/git`, `KATALOG_API_INTERNAL_URL: http://api:8080`,
  `KATALOG_INTERNAL_SECRET: ${DEV_INTERNAL_SECRET:?set in development/.env}`; port
  `127.0.0.1:${DEV_GIT_PORT:-8282}:8082`; health check on `/readyz`; `depends_on: api`. Its
  `volumes:` must repeat the anchor's three entries (YAML merge replaces lists) and add
  `./data/git:/var/lib/katalog/git`.
- **Repo storage is a bind mount, `development/data/git/`**, created by `development/dev`'s
  `prepare` as the user (like `data/ui/…`). Rejected: a named volume, as the brief suggested: Docker
  creates it root-owned and the services run as `DEV_UID`, so the git binary could not write;
  `development/data/` is already git-ignored.
- **api** gains `KATALOG_GIT_INTERNAL_URL: http://git:8082` and
  `KATALOG_INTERNAL_SECRET: ${DEV_INTERNAL_SECRET:?…}`.
- **Traefik** label on `git`: router `katalog-git`, rule
  ``Host(`www.${BASE_DOMAIN}`) && PathPrefix(`/git/`)``, `tls=true`, service port 8082. The rule is
  longer than the UI's priority-1 catch-all, so it wins. `www.` only: clone URLs are on `www.`.
- **`development/air/git.toml`**: copy of `mcp.toml` building `./cmd/git` to
  `/tmp/air/katalog-git` (not `/tmp/air/git`: a binary called `git` next to the real one invites
  confusion in hook scripts and process lists), watching `cmd/git`, `internal`, `migrations`.
- **`development/.env.example`**: `DEV_INTERNAL_SECRET=katalog-dev-internal-secret-not-for-production`
  (local only; `dev` appends it to existing `.env` files) and `DEV_GIT_PORT=8282`.
- **`docs/development.md`**: services table, routes table, and a "Git locally" section: create a PAT
  with scope `git:write`, create a repo with the admin endpoint, clone with
  `git clone https://x:<pat>@www.$BASE_DOMAIN/git/<handle>/<name>.git`.

Deviation (implementation): Alpine's `git` package has no `git http-backend`. It is in the
`git-daemon` package. So `development/go-dev/Dockerfile` now installs `git-daemon` too, and the
image tag in `development/dev` was bumped to `katalog-go-dev:1.26-air1.67.4-git1` so that existing
checkouts rebuild the image. Without it, the integration test and the dev `git` service both answer
500 with "'http-backend' is not a git command". A future production image needs the same package.

### 13. Testing

- **`gitserver` integration test** (`backend/internal/gitserver/integration_test.go`): a fake api
  (`httptest.NewServer`) implementing `GET /api/v1/auth/token` (a token table: Alice `git:write`, Bob
  `git:read`, Bob `git:write`, an MCP token with `katalog`), `POST /internal/v1/git/access` (a repo
  table, `private` and `signed_in`), and both hook endpoints (records bodies; rejects moves and
  deletes of `refs/tags/v*`). The real handler under `httptest.NewServer(srv.Mux())`, repos created
  through `PUT /internal/v1/repos/{id}`. Then the real `git` binary, run with a hermetic environment
  (`HOME` a temp dir, `GIT_CONFIG_NOSYSTEM=1`, `GIT_TERMINAL_PROMPT=0`, author via `-c user.name=… -c
  user.email=…`) against `http://x:<token>@127.0.0.1:<port>/git/alice/go-worker-pool.git`:
  clone of an empty repo, commit, push, second clone sees the commit, `.git`-less URL works, Bob
  clones but cannot push (403), wrong token and no token fail authentication, MCP token gets 403, a
  private repo and an unknown repo both give "not found", a tag push succeeds and its forced move is
  rejected with the `remote: katalog: …` line, a push of more than 1 MiB of incompressible data
  (forcing a chunked upload) succeeds, and the fake api saw the expected pre- and post-receive bodies.
  Hooks need a runnable binary: `main_test.go`'s `TestMain` runs `gitserver.RunHook` when
  `os.Args[1] == "hook"`, and the test passes `HookCommand: {os.Args[0], "hook"}`, so the test binary
  is its own hook. The test requires `git` on `PATH` and **fails** (does not skip) without it, so CI
  cannot silently stop testing git hosting.
- **`gitserver` unit tests**: route parsing table (every row above plus rejections: `HEAD`,
  `objects/info/packs`, `..`, uppercase owner, missing service), create endpoint (bad id 400, 201
  then 200, a valid bare repo with `HEAD` → `refs/heads/main`, no `.tmp-*` left), `RunHook` against a
  fake api (accept → 0; rejections printed → 1; api down → 1 for pre-receive, 0 with warning for
  post-receive; missing env → 1).
- **`repos` tests** (`dbtest`): create validation and constraints (agent with owner, public
  workspace, duplicate name for a user and for the platform, bad name), git client failure leaves no
  row (fake git via `httptest`), the permission table above, access endpoint (404 for private and
  missing, `canWrite`), pre-receive (inactive user, non-owner, protected move and delete rejected,
  creation allowed, extra rule called, all rejections returned), post-receive (`pushed_at`, observer
  called, failing observer does not stop the next), internal auth (no header, wrong secret → 401),
  admin endpoint (201 shape with `cloneUrl`, error codes).
- **`httpx`**: `InternalOnly` accepts the right secret, refuses missing, wrong, and `Basic` schemes.
- **`config`**: `LoadGit` defaults and errors, the api pair rule.

## Risks / Trade-offs

- **[Two api calls per git request]** → Small, on the internal network; caching is a local change in
  the git binary if needed (Decision 9).
- **[Fail closed on pre-receive]** An api outage blocks every push → pushes are retried by people; the
  alternative is protected refs silently moving. Clone and fetch also need the api (authentication),
  so git hosting is down with the api anyway.
- **[post-receive notifications can be lost]** If the api is down between the ref update and the
  notification, `pushed_at` and later observers miss that push → acceptable for `pushed_at`; later
  changes that index refs (L2) should reconcile from the repo's refs instead of relying solely on
  notifications.
- **[`receive.fsckObjects` refuses some old imported histories]** (e.g. zero-padded tree modes from
  ancient tools) → rare for katas; an operator can relax it per deployment later if a real import
  needs it.
- **[Token in clone URL ends up in `.git/config`]** → Documented; L6's CLI acts as a credential
  helper so learners never paste tokens.
- **[Traefik's default 60 s read timeout]** in v3 could cut very slow large pushes in production →
  irrelevant locally; the self-host compose file must raise `respondingTimeouts.readTimeout` on its
  entrypoint.
- **[Handle change breaks old clone URLs]** → Accepted (Decision 3); remotes are updated with
  `git remote set-url`.
- **[`ON DELETE RESTRICT`]** will block deleting users with repos → intended until account deletion is
  designed.

## Migration Plan

Additive: one migration (`00005_repositories.sql`), one new binary, new optional api settings, one
compose service. Existing deployments without the git settings keep working with git hosting off.
Rollback: stop the git service, goose down `00005` (drops the table; repo directories stay on the
volume and can be deleted by hand).

## Open Questions

None blocking. Decided here for the owner's review: bind mount instead of a named volume in dev;
no `disk_path` column; admins have no read access to private user repos; protected refs allow
creation.
