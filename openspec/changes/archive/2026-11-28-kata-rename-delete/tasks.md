## 1. Data and repositories

- [x] 1.1 Before writing code: confirm on the development database that every `private` kata repository has `katas.latest_version_id IS NULL` (Migration Plan step 2)
- [x] 1.2 `backend/migrations/000NN_repository_redirects.sql` (next free number after `kata-short-ids`): table, unique `(owner_id, name)` with `NULLS NOT DISTINCT`, index on `repository_id`, `Down` (design Decision 2)
- [x] 1.3 `repos.Service.Rename(ctx, repoID, newName)`: one transaction, row lock, delete redirect `(owner, new)`, insert redirect `(owner, old) → id`, update name; `ErrExists` on conflict; no-op for the same name
- [x] 1.4 `repos.Service.create` deletes the redirect `(owner, name)` in its transaction (lapse)
- [x] 1.5 `repos.Service.Redirect(ctx, ownerSegment, name)` resolving an old name to the repository
- [x] 1.6 `repos.Service.Delete(ctx, repoID, inTx func)`: transaction around the record deletion and the git service removal; `ErrGitUnavailable` rolls back (Decision 6)
- [x] 1.7 Tests: rename chain a→b→c, rename back, lapse on create, handle change (old handle 404, new handle redirects), platform owner (NULL) redirects, delete cascades redirects

## 2. Git service

- [x] 2.1 `DELETE /internal/v1/repos/{id}` in `backend/internal/gitserver`, idempotent; `repos/gitclient.go` client
- [x] 2.2 `/internal/v1/git/access` answers `{"redirect":{"owner","name"}}` for a readable redirected name (Decision 5)
- [x] 2.3 `smarthttp.go`: 302 for `GET …/info/refs` with a redirect answer, keeping `.git` and the query; a `POST` to a redirected name is served as for the current address (git does not apply a redirect received after a 401 retry); log outcome `redirect`
- [x] 2.4 Integration tests with real git: clone, fetch and push through the old URL succeed, with credentials in the URL (git prints the redirect warning) and through a credential helper (401 first); unreadable target 404; repeated removal succeeds

## 3. Katas api

- [x] 3.1 Draft from versions: `isDraft` = no latest version in `handlers.go` and catalogue rows in `views.go`; `find` hides by `repos.CanRead`; `Detail` and `Summary` carry `visibility` (Decision 3)
- [x] 3.2 `Sync`: flip `private → signed_in` only when the latest version goes from NULL to set, in the same transaction as the `latest_version_id` update
- [x] 3.3 Catalogue `WHERE`: `signed_in` or writer; `draft` from `latest_version_id`
- [x] 3.4 `PATCH /api/v1/katas/{owner}/{name}` with `name` and/or `visibility` (Decision 1): 400 empty or invalid body, 403 readers, 409 `repository_exists`, 409 `kata_draft`
- [x] 3.5 `DELETE /api/v1/katas/{owner}/{name}`: 204, 409 `kata_published` under `FOR UPDATE` on `katas`, 503 `git_unavailable` (Decision 6)
- [x] 3.6 Redirect in `find` for `GET`/`HEAD`: 302 with the path's owner/name pair replaced and query kept; shared helper also used by `attempts/handlers.go` for `…/attempts` (Decision 4)
- [x] 3.7 Tests for every scenario in `specs/katas/spec.md`, including files under the old path (`kata-files` endpoints) and the short link of a private kata answering 404 to others

## 4. Attempts and search

- [x] 4.1 `attempts/start.go`: refuse katas whose repository is `private` (drafts and private katas) with 404, also for writers
- [x] 4.2 `available` on the attempt's kata reference in list and detail (`repos.CanRead` of the requester) (Decision 7)
- [x] 4.3 Tests for every scenario in `specs/attempts/spec.md` (learner keeps working, author reviews, fetch 404, start 404)
- [x] 4.4 Search: test that a private kata is found neither by full text nor semantically (re-check) nor in facets, also for its owner; no code change expected

## 5. CLI

- [x] 5.1 `kata rename` in `backend/internal/cli`: kata from argument or `origin` (`not_in_kata`), `PATCH`, `git remote set-url origin` when the folder's origin was the old URL, output with page URL and short link (Decision 8)
- [x] 5.2 `kata delete`: required reference, terminal detection via `os.ModeCharDevice`, typed confirmation, `--yes`, exit 2 without terminal and `--yes`, `kata_published` message
- [x] 5.3 Usage texts, `not_in_kata` in the client error code list (`cli.go`), `--json` output
- [ ] 5.4 Tests for every scenario in `specs/cli/spec.md` against the fake api, and an e2e rename in a real clone

## 6. MCP

- [x] 6.1 `rename_kata` in `backend/internal/mcpserver/tools.go`: arguments `kata`, `name`; annotations not read-only, idempotent, not destructive; description mentions redirects and the local `origin` (Decision 10)
- [x] 6.2 Tests: tool list of nine, rename request forwarded with the header, invalid `kata` refused before the api

## 7. Web

- [x] 7.1 Shared models: `visibility` on `Kata`/`KataSummary`, `available` on the attempt's kata
- [x] 7.2 Danger zone on the kata page's Overview tab for writers: rename, make private/readable, delete draft; errors in place; navigation after rename and delete (Decision 11)
- [x] 7.3 Address replacement when the loaded kata's owner/name differ from the route, keeping tab, path and query, `replaceUrl`
- [x] 7.4 "Private" badge on the kata page and `/katas/mine`; attempt page without kata link and with the private note when `available` is false
- [x] 7.5 Page specs for every scenario in `specs/web-app/spec.md`

## 8. Workspace guide

- [x] 8.1 `katalog-create-kata` skill: rename instead of a second draft; delete abandoned drafts only after the user's explicit consent, with `--yes` (Decision 12); render test

## 9. Verification

- [x] 9.1 `development/dev check` and `development/dev test` green; `npx openspec validate kata-rename-delete --strict`
- [ ] 9.2 By hand on the stack: rename one of the `smoke/…` drafts from its folder and push; delete another with the prompt; make a published kata private and check its page, clone URL, short link and search as another user, and that user's attempt page
