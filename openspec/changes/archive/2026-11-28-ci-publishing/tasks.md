## 1. Build script

- [x] 1.1 `deployment/build.sh`: `TAG` defaults to `CI_COMMIT_SHORT_SHA` when set; dirty state computed once (untracked included, git failure counts as dirty)
- [x] 1.2 `deployment/build.sh`: `PUSH=1` on a dirty tree exits 1 before building, listing the changes, also with an explicit `TAG`; `ALLOW_DIRTY_PUSH=1` overrides with a warning
- [x] 1.3 `deployment/build.sh`: `EXTRA_TAGS` (tagged and pushed like `latest`) and `DRY_RUN=1` (print tag and image refs, exit)

## 2. Pipeline

- [x] 2.1 `.gitlab-ci.yml` workflow: release tags `vX.Y.Z`, MR pipelines, branch pipelines; one pipeline per push, `mvp` keeps its branch pipeline; auto-cancel of interruptible jobs
- [x] 2.2 `check` stage: `backend:check`, `backend:test` (PostgreSQL service, `KATALOG_TEST_DATABASE_URL`), `frontend:check`, `openspec:validate`; runner tag `shared`
- [x] 2.3 `publish` stage: `images` after all checks, on the default branch (`LATEST=1`), `mvp`, release tags (`EXTRA_TAGS=$CI_COMMIT_TAG`); `CONFIG_JSON` docker login; runs `deployment/build.sh`

## 3. Docs

- [x] 3.1 `deployment/README.md`: build knobs and push refusal, CI section (jobs, tags, GitLab requirements), manual deploy with verification and rollback, deploy job as a later option
- [x] 3.2 `deployment/.env.example`: `TAG` comment points to CI short shas
- [x] 3.3 `docs/proposals/post-mvp-backlog/index.html`: "CI publishing" marked carried by `ci-publishing`

## 4. Verify

- [x] 4.1 `.gitlab-ci.yml` parses; `sh -n deployment/build.sh`; dry runs for `mvp`, default branch, release tag and the dirty refusal
- [x] 4.2 `npx openspec validate ci-publishing --strict` passes
- [ ] 4.3 Owner: commit `deployment/` with its `.gitignore` lines and `.gitlab-ci.yml`; check runner tag `shared`, `CONFIG_JSON` and branch/tag protection in GitLab; push `mvp` and watch the first pipeline
