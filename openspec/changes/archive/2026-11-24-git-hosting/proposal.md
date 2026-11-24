## Why

Almost everything a learner or author touches in Katalog is a git repository. A **kata** (one lesson
in the shared library) is a repo whose **versions** are git tags. A learner's **attempt** at a kata is
a branch in the learner's own copy of that repo (their **fork**). A **workspace** (the learner's
private, generated home project with the AI tool's configuration) is a repo the server generates.
**Personas** (teaching styles for the AI) and **agent definitions** (which config files a given AI tool
needs) are repos too. See `docs/proposals/kata-library/index.html`.

Today nothing can store or serve a repo. The api has users, sessions and, since
`oauth-authorization-server` (F3), access tokens with the scopes `git:read` and `git:write`, but no
git endpoint exists that would accept them. Every later library change depends on this one: L2
`kata-catalogue` validates version tags when they are pushed, L3 `attempts-and-reviews` forks katas
and protects `submission/*` tags, L5 `workspaces` generates workspace, persona and agent repos.

This is change L1 of the kata-library split (`docs/proposals/kata-library/changes.html`). It settles
the open question "our own implementation or an embedded git server?" in favour of running stock
`git http-backend` behind a small Go binary.

## What Changes

- **A new binary, `backend/cmd/git`** (built as `katalog-git`), serving git's **smart HTTP protocol**
  (the protocol `git clone https://…`, `git fetch` and `git push` speak: a ref listing at
  `…/info/refs`, then one POST carrying a pack of objects) at
  `https://www.<domain>/git/<owner>/<name>.git`. It does not speak git itself: for each request it
  checks the caller, then runs `git http-backend` (the CGI program that ships with git) through Go's
  `net/http/cgi`, on a directory of **bare repositories** (repos without a checked-out working tree,
  as servers keep them).
- **One URL scheme for every kind of repo**: `<owner>` is a user's handle (`alice`) or `katalog` for
  repos owned by the platform (personas and agent definitions shipped with the instance). The `.git`
  suffix is optional. Example: `https://www.katalog.acmealias.org/git/alice/go-worker-pool.git`.
- **Sign-in required for everything.** git sends HTTP Basic credentials; the username is ignored and
  the password is a Katalog token: a personal access token (`katalog_pat_…`) or an OAuth access token
  (`katalog_at_…`). The git binary validates it with the api's existing token description endpoint
  (`GET /api/v1/auth/token`). There is no anonymous access.
- **Two independent checks before git runs**: the token's **scope** (what the token may do: cloning
  needs `git:read` or `git:write`, pushing needs `git:write`) and the user's **permission** on the
  repo (what the person may do: read a repo visible to signed-in users or their own, write their
  own). The api decides permission; the git binary asks it.
- **A `repositories` table in the api** (migration `00005_repositories.sql`): owner (a user, or none
  for the platform), name, kind (`kata`, `attempt`, `workspace`, `persona`, `agent`), visibility
  (`signed_in` or `private`) and the time of the last push. Names are unique per owner. Agent
  definitions can only be platform-owned and workspaces are always private.
- **Only the git binary touches the repo volume.** Repos live on disk at `<root>/<repository id>.git`,
  so renaming a user's handle never moves a directory. The api creates a repo by inserting the row and
  asking the git binary to initialise it; if that fails, no row is left behind.
- **Internal endpoints on both binaries, protected by one shared secret** (`KATALOG_INTERNAL_SECRET`),
  under `/internal/v1/`, which Traefik never routes from outside: on the api, "may this user read or
  write this repo?" and the two push hooks; on the git binary, "create this repo".
- **Server-side hooks with a generic contract.** Before any ref of a push moves, a **pre-receive
  hook** (a program git runs on the server with the list of ref updates, which can veto the whole push)
  sends the list of `{ref, old, new}` to the api; after the push, a **post-receive hook** reports the
  same list. The api's **push policy** is pluggable: later changes register rules. In this change it
  enforces write permission and **protected ref patterns per kind** (e.g. a later
  `refs/tags/submission/*` for attempt repos): such refs may be created but never moved or deleted.
  No patterns are registered yet; the mechanism and its tests are.
- **An admin endpoint to create a repo** (`POST /api/v1/admin/repositories`), so operators and the
  manual check can create one before L2 brings a kata flow.
- **Dev stack**: a `git` compose service hot-reloaded by air like `api` and `mcp`, its repos in
  `development/data/git/`, a Traefik route for `/git/` on `www.`, and `DEV_INTERNAL_SECRET` in
  `development/.env.example`.
- **An integration test** that runs the real `git clone` and `git push` against the git handler in
  an `httptest` server, with a fake api.

## Capabilities

### New Capabilities

- `git-hosting`: repositories, the git smart HTTP endpoint, token authentication and repo
  permissions for git, the internal service endpoints, repo creation, and the push policy with
  pre- and post-receive notification.

### Modified Capabilities

None. The token description endpoint and the git scopes already exist in `oauth`; this change only
uses them.

## Impact

- **New code**: `backend/cmd/git/main.go`, `backend/internal/gitserver/` (HTTP handler, api client,
  repo storage, hooks), `backend/internal/repos/` (model, access rules, push policy, internal and admin
  endpoints, git binary client), `backend/internal/httpx/internal.go` (shared-secret middleware),
  `backend/migrations/00005_repositories.sql`.
- **Changed code**: `backend/internal/config/config.go` (`config.Git`, `LoadGit`, two optional api
  settings), `backend/cmd/api/main.go` (mount `repos`).
- **Configuration**: git binary `KATALOG_LISTEN_ADDR` (default `:8082`), `KATALOG_GIT_REPO_ROOT`,
  `KATALOG_API_INTERNAL_URL`, `KATALOG_INTERNAL_SECRET`, `KATALOG_GIT_MAX_PUSH_MB`; api
  `KATALOG_GIT_INTERNAL_URL` and `KATALOG_INTERNAL_SECRET` (both or neither; neither turns git hosting
  off). mcp gets none of them.
- **Dev stack**: `development/docker-compose.yml`, `development/air/git.toml`, `development/dev`
  (creates `development/data/git`), `development/.env.example`, `docs/development.md`.
- **Runtime dependency**: the `git` executable (≥ 2.31, for `GIT_CONFIG_COUNT`) in the git binary's
  image and wherever the test suite runs. The dev image already has it. No new Go modules.
- **Outside the repo**: none now. The later production image for `katalog-git` must contain git, and
  the self-host compose file needs a persistent, backed-up volume plus the `/git/` route.
