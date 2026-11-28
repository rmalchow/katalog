# Design: CI publishing

## Context

The production stack (`deployment/docker-compose.yml`, running in `/docker/katalog` on the server)
pulls four images: `harbor.rand0m.me/public/katalog-api`, `-mcp`, `-git` and `-web`, each at
`${TAG:-latest}`. `TAG` comes from `/docker/katalog/.env`. So "what runs in production" is fully
decided by one line in that file, and the question this change answers is: **where do the images
behind that tag come from, and what guarantees do they carry?**

Before this change the answer was "from the laptop", via `PUSH=1 deployment/build.sh`. A worked
example of what that allowed: the working tree at commit `08aa192` has the unfinished
`follow-agent` work in `backend/internal/...` (unstaged). Running `PUSH=1 deployment/build.sh` there
builds and pushes `katalog-api:08aa192-dirty-202611281651` and `:latest`. If the server runs
`TAG=latest`, the next `docker compose pull` deploys half a feature that no test run has seen and
that no commit can reproduce.

The sibling projects on the same GitLab instance already publish from CI, and this design copies
their conventions rather than inventing new ones:

| Convention | Where seen | Used here |
|---|---|---|
| runner tag `shared` | harness, ondaire, karma | `default: tags: [shared]` |
| host Docker socket mounted into jobs, no docker-in-docker | harness, ondaire, karma | `images` uses the docker CLI against it |
| `CONFIG_JSON` file variable, copied to `~/.docker/config.json` | harness, ondaire, karma | same |
| `golang:1.26-alpine` + `apk add docker-cli docker-cli-buildx`, `build.sh` does the work | harness | `images` |
| `postgres` as a CI *service* (a sidecar container reachable by its alias) | karma | `backend:test` |
| one pipeline per push: branch pipeline suppressed while an MR is open | ondaire | yes, except for `mvp` (below) |
| `auto_cancel: on_new_commit: interruptible` | karma | yes |

## Decisions

### D1. The pipeline calls the scripts, never re-states them

The `check` jobs run `backend/scripts/check.sh`, `backend/scripts/test.sh` and
`frontend/scripts/check.sh`; the `images` job runs `deployment/build.sh`. No `go test`, `ng build`
or `docker build` line appears in `.gitlab-ci.yml`. The YAML only supplies the environment: the
image, the PostgreSQL service and `KATALOG_TEST_DATABASE_URL`, the tag knobs.

This is what `development/dev test` / `dev check` already promise ("exactly what CI runs"): locally
those scripts run in `development/go-dev/Dockerfile` (`golang:1.26-alpine` plus `git git-daemon gcc
musl-dev`), and the CI Go jobs use the same base image with the same four packages. `gcc` and
`musl-dev` are there because `go test -race` needs cgo; `git-daemon` is there because the git
server's tests run `git http-backend`.

For the database, `internal/db/dbtest` skips every database test when `KATALOG_TEST_DATABASE_URL`
is unset, so forgetting it would make CI silently green. `backend:test` therefore sets it to
`postgres://katalog:katalog-ci@postgres:5432/katalog?sslmode=disable`, pointing at a
`postgres:17-alpine` service started with the same `fsync=off` flags as the local `postgres-test`.
The password is a throwaway for a container that lives only as long as the job, not a secret.

*Rejected:* a dedicated CI image with everything preinstalled (saves ~10 s of `apk add` per job, but
is one more image to build and keep in step with `go-dev`); running the Playwright suite in `e2e/`
(it needs the whole stack with Traefik and Dex and its own users, minutes per run; it stays a local
`development/dev e2e`).

### D2. `openspec validate --all --strict` is a check

AGENTS.md makes strict validation the gate for every change, and the sibling `karma` already runs
it in CI. It costs a few seconds (`npx -y @fission-ai/openspec@1.5.0`, the version installed
locally). A spec delta that does not validate then blocks publishing like a failing test.

### D3. Publish from the default branch, `mvp` and release tags; `latest` only from the default branch

Options considered, with the repository as it is today (working branch `mvp`; the default branch
on GitLab is whatever the project settings say, locally the other branch is `master`):

| Option | Effect | Verdict |
|---|---|---|
| Publish on release tags `v*` only | No image exists until someone tags; the MVP is deployed from `mvp` today, so production would have to keep laptop builds until the first tag | rejected |
| Publish on every branch | Every experiment pushes four images to Harbor; costly, and fills the registry | rejected |
| **Publish on the default branch, `mvp` and `vX.Y.Z` tags** | Each pushed `mvp` commit gets a deployable `:08aa192c`; the default branch keeps `:latest` meaning "newest on the default branch"; releases get readable names | **chosen** |

The default branch is referenced as `$CI_DEFAULT_BRANCH`, never by name, so renaming `master` to
`main` (or making `mvp` the default) needs no pipeline change. `mvp` is named literally because it is
the integration branch of the MVP run; when that run merges and ends, its rule can go.

`:latest` moves only on the default branch because it is the tag a casual `docker pull` gets; it
should not jump to an `mvp` commit and back. Release tags get their own name and keep the sha tag,
so the same image is reachable both ways (`katalog-api:v1.2.0` and `katalog-api:1a2b3c4d`). A
release tag does not move `:latest`; the default-branch pipeline of the same commit does.

The tag pattern `^v\d+\.\d+\.\d+` is ondaire's: `v1.2.0` and `v1.2.0-rc1` publish, a stray tag like
`test` runs no pipeline at all.

### D4. Cost: checks everywhere, images rarely

The owner pushes selectively, but every push runs a pipeline. The four `check` jobs run in parallel
and need nothing but public images; the Go module cache is shared between jobs and pipelines under
the cache key `go-mod`, the npm cache keyed by `frontend/package-lock.json`. The expensive part,
compiling seven Go binaries (three servers, the CLI for four platforms) and building four images,
happens only in `images`, only on the refs of D3.

One pipeline per push: for a branch with an open merge request GitLab would start both a branch and
an MR pipeline. As in ondaire the branch pipeline is dropped in favour of the MR pipeline, **except
for `mvp`**: `images` keys on `CI_COMMIT_BRANCH`, which MR pipelines do not set, so for `mvp` the
branch pipeline must survive and its MR pipeline is the one dropped.

`auto_cancel: on_new_commit: interruptible` with every job interruptible: pushing twice in a row on
the same branch cancels the first pipeline. Besides saving runner time, this means an older pipeline
can never push `:latest` after a newer one.

### D5. The tag comes from `build.sh`, the policy from the rules

The job sets `PUSH=1` and `LATEST=0`; its `rules:` entries add `LATEST=1` on the default branch and
`EXTRA_TAGS=$CI_COMMIT_TAG` on release tags. `TAG` stays unset, and `build.sh` now defaults it to
`CI_COMMIT_SHORT_SHA` when that is set, otherwise to `git rev-parse --short HEAD` as before. The
GitLab value is used because it is what the pipeline page shows (8 characters, `08aa192c`), while
`git` picks a length that depends on the repository (`08aa192` today).

Dry runs of the three CI cases (from a clean clone):

```
$ CI_COMMIT_SHORT_SHA=d54b67c8 PUSH=1 LATEST=0 DRY_RUN=1 deployment/build.sh
dry run: TAG=d54b67c8 push=1 dirty=no
  harbor.rand0m.me/public/katalog-api:d54b67c8
  harbor.rand0m.me/public/katalog-mcp:d54b67c8
  harbor.rand0m.me/public/katalog-git:d54b67c8
  harbor.rand0m.me/public/katalog-web:d54b67c8

$ CI_COMMIT_SHORT_SHA=1a2b3c4d PUSH=1 LATEST=1 EXTRA_TAGS=v1.2.0 DRY_RUN=1 deployment/build.sh mcp
dry run: TAG=1a2b3c4d push=1 dirty=no
  harbor.rand0m.me/public/katalog-mcp:1a2b3c4d
  harbor.rand0m.me/public/katalog-mcp:latest
  harbor.rand0m.me/public/katalog-mcp:v1.2.0
```

The CLI inside the api image is stamped with `TAG` (the sha), also on a release. Stamping it with
`v1.2.0` instead would make `TAG` mean two things; it can be revisited when the CLI's self-update
(`cli-self-update`, a draft) needs comparable versions.

*Rejected:* computing tags in the YAML and passing a finished list to the script (the script would
lose its own defaults and local runs would differ from CI); setting `TAG=$CI_COMMIT_TAG` on release
pipelines (no sha tag for releases, and the CLI version would differ between branch and tag builds
of one commit).

### D6. `build.sh` refuses to push from a dirty tree

The script now computes the working tree's state once, with `git status --porcelain`, which lists
modified, staged *and* untracked files. With `PUSH=1` and a non-empty result:

```
$ PUSH=1 deployment/build.sh api
refusing to push from a dirty working tree:
 M .gitignore
 M backend/cmd/api/main.go
 ...                                   (first 20 lines)
Commit (or stash) first and let CI publish, or set ALLOW_DIRTY_PUSH=1
for a deliberate one-off. Production deploys CI-built images only.
$ echo $?
1
```

Details that matter:

- The check runs before anything is compiled, so a refusal costs nothing.
- It applies with an explicit `TAG` too: `TAG=hotfix PUSH=1` on a dirty tree is refused, otherwise
  the guard could be bypassed by naming the image.
- If `git status` itself fails (no git, not a checkout) the state counts as dirty. That is why the
  `images` job installs `git` and marks the checkout as a `safe.directory`: without git, the guard
  would (correctly) refuse to push in CI.
- `ALLOW_DIRTY_PUSH=1` is the explicit override; it prints `WARNING: pushing … from a dirty working
  tree` and the image keeps its `-dirty-` tag unless `TAG` is given.
- Builds without `PUSH` are unaffected: building a dirty image locally to try it is fine.

The CI checkout must stay clean for this to pass. GitLab cleans the checkout between jobs; the only
paths the `images` job writes before `build.sh` runs are the Go caches, which live in
`deployment/out/.gocache/` (gitignored, also where the script's container fallback keeps them) for
exactly this reason, and so that `gofmt -l .` in `backend/` never walks them. The `.gitignore`
entry for `deployment/out/` must therefore be committed along with `deployment/`.

*Rejected:* a warning only (the whole point is that a dirty push does not happen by accident;
a warning scrolls by); refusing without an override (a real emergency fix should not require
editing the script); checking only tracked files (`git diff --quiet HEAD`) and ignoring untracked
ones (a new, uncommitted `.go` file is compiled into the binary all the same).

### D7. Deploying stays manual

CI never touches the server. The procedure in `deployment/README.md` ("Update") is: pick a commit
whose pipeline is green and whose `images` job ran, set `TAG=08aa192c` in `/docker/katalog/.env`
(keeping a dated copy of the old file as the rollback), `docker compose pull && docker compose up
-d`, then check `docker compose ps`, the api log, `/api/v1/instance`, that `/install.sh` names the
new version, and `/` and `/admin/` answering 200.

Production should pin a sha, not `latest`: with `TAG=latest` an unrelated `docker compose pull`
silently moves production to whatever the default branch built last.

*Rejected for now:* a manual `deploy` job in the pipeline (a button on the pipeline page that SSHes
to the server and runs the same steps). It needs an SSH private key and the server's host key as CI
variables and a deploy user on the server; the owner chose not to set that up yet. It is the obvious
next step and fits on top of this pipeline without changes to it.

## Risks / Trade-offs

- **Protected variable.** If `CONFIG_JSON` is protected, GitLab exposes it only to protected refs.
  `mvp` and `v*` tags must then be protected, or `images` fails at `cp "$CONFIG_JSON"`. Visible
  immediately as a failed job, not a silent skip.
- **Shared Docker daemon.** Jobs drive the runner host's daemon, as in the siblings. Concurrent
  pipelines of different projects share its build cache and image store; tags are fully qualified
  (`harbor.rand0m.me/public/katalog-…`), so they do not collide.
- **Partial push on cancel.** A pipeline cancelled mid-`images` may have pushed some images of a
  commit but not others. Harmless: production pins a sha only after the job finished green.
