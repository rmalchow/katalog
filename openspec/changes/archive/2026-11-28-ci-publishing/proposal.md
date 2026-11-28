# CI publishing

## Why

Today the production images for https://www.ktlg.dev are built on the owner's laptop with
`PUSH=1 deployment/build.sh` and pushed straight to `harbor.rand0m.me/public/`. Whatever is in the
working tree at that moment ends up in production, committed or not. The script already *marks*
such builds: on a tree with uncommitted changes it tags the images `08aa192-dirty-202611281651`
instead of `08aa192`. But marking is all it does; nothing stops that image from being pushed and
deployed, and nothing guarantees that the tests passed for the source inside it.

The owner decided (2026-11-28): **production is deployed only from clean images built by CI**
(GitLab CI, the pipeline runner of the GitLab instance at `gitlab.rand0m.me` that hosts this
repository). "Clean" means: built from a commit that exists in the repository, by a pipeline whose
checks passed, with no local edits mixed in. The Harbor credentials CI needs already exist as a
GitLab CI variable, shared with the sibling projects (`harness`, `ondaire`, `karma`).

This is the "CI publishing" item of the post-MVP backlog (`docs/proposals/post-mvp-backlog/`).

## What changes

- **A pipeline, `.gitlab-ci.yml`.** A *pipeline* is the set of *jobs* (one container each) that
  GitLab runs for every push; jobs are grouped into *stages* that run in order. Ours has two:
  - `check`, on every push and merge request: `backend/scripts/check.sh` (gofmt, `go vet`,
    `go mod tidy -diff`), `backend/scripts/test.sh` (`go test -race` against a throwaway
    PostgreSQL), `frontend/scripts/check.sh` (both Angular apps: build and unit tests) and
    `openspec validate --all --strict`. These are exactly the scripts `development/dev check` and
    `development/dev test` run locally, so "green locally" and "green in CI" mean the same thing.
  - `publish`, one job `images`, only for the default branch, the `mvp` branch and release tags
    (`v1.2.0`), and only once every check passed. It runs `deployment/build.sh` with `PUSH=1`;
    the script stays the one build definition.
- **Tagging.** Every published image gets `:<short sha>`, GitLab's 8-character
  `CI_COMMIT_SHORT_SHA` (e.g. `katalog-api:08aa192c`). The default branch also moves `:latest`; a
  release tag `v1.2.0` also adds `:v1.2.0`. `mvp` gets the sha tag only.
- **`deployment/build.sh` refuses to push from a dirty tree.** `PUSH=1` on a working tree with
  uncommitted or untracked changes stops before building, lists the changes and exits 1, even if
  `TAG` is set by hand. `ALLOW_DIRTY_PUSH=1` overrides it for a deliberate one-off, with a warning.
  New knobs: `EXTRA_TAGS` (the release tag in CI), `DRY_RUN=1` (print the tag and image refs, build
  nothing). `TAG` defaults to `CI_COMMIT_SHORT_SHA` when that is set.
- **No automatic deploy.** `deployment/README.md` documents the manual procedure: pick a green
  pipeline's short sha, set `TAG=<sha>` in `/docker/katalog/.env` on the server,
  `docker compose pull && docker compose up -d`, then a list of verification checks.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `deployment`: "Production images" gains the push refusal and further tags; a new requirement
  "Continuous integration" states what every pipeline checks, when images are published and that
  CI does not deploy.

## Impact

- New: `.gitlab-ci.yml`.
- Changed: `deployment/build.sh`, `deployment/README.md`, `deployment/.env.example` (comment only).
- No application code, no API, no schema.
- Outside the repository: GitLab runners tagged `shared` with the host's Docker socket mounted
  (already there for the siblings); the file variable `CONFIG_JSON`. If that variable is
  *protected* (GitLab only hands protected variables to protected branches and tags), `mvp` must be
  a protected branch and `v*` protected tags, or the `images` job fails.
- Precondition: `deployment/` and the `.gitignore` lines for `deployment/out/` must be committed
  for the pipeline to find the script and for the CI checkout to count as clean.
