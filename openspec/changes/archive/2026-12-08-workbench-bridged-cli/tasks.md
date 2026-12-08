All paths are relative to the repository root. Read `design.md` first (Decisions 1–4). Each group ends green with
`development/dev check` and `development/dev test`. No new dependency, no migration.

## 1. Bridged session — `backend/internal/cli/`

- [x] 1.1 `bridged.go`: read and validate `KATALOG_BRIDGE` (absolute http(s) URL, trailing slash dropped; else usage error naming it); `isBridged(c)`
- [x] 1.2 `session.go`: in bridged mode return a session with a synthetic entry (`Kind: "bridged"`), api client on the bridge URL without a token func, credentials file untouched; 401 → `loginErr("session_expired", …)` with the message of Decision 2, exit 3
- [x] 1.3 `cmd_auth.go`, `cmd_update.go`: `login`, `logout`, `setup-git`, `update` → error code `bridged`, exit 1, before any effect; `credhelper.go`: `get` answers `quit=1`; `whoami` shows kind `bridged` with the handle from `GET /api/v1/me`
- [x] 1.4 Tests against the fake api (`fakeapi_test.go`): requests reach the bridge URL without `Authorization`, no `credentials.json` created, every scenario of "Bridged mode"

## 2. Git through the bridge — `backend/internal/cli/git.go` and callers

- [x] 2.1 `git.go`: `configureClone(dir, origin)` writes either the helper entries (as today) or, bridged, `url.<bridge>/git/.insteadOf=<instance>/git/` and removes the instance's helper entries; `cloneRepo` passes `-c url.….insteadOf=…` when bridged
- [x] 2.2 Use it everywhere a clone is configured or repaired: `start`, `resume`, `setup`, `learn`, `kata create`, reference clones (`kataref.go`), review files
- [x] 2.3 `cmd_setup.go`: bridged → skip login and `setup-git`, editor default `none`; the rest unchanged
- [x] 2.4 Tests with real git and an `httptest` git smart-HTTP stand-in at the "bridge" URL: clone, commit, `git push origin main` without the CLI succeed through the rewrite; global config (`HOME` of the test) unchanged

## 3. Claude Code MCP URL — `backend/internal/workspaces/defaults/agents/claude-code/templates/mcp.json.tmpl`

- [x] 3.1 Template of Decision 4; workspace generation tests: the rendered `.mcp.json` is valid JSON with url `${KATALOG_MCP_URL:-<public>/mcp}`; agent validation on push still passes; `No secrets in workspaces` test still passes
- [x] 3.2 Shipped definitions are re-seeded on start (check how seeding updates `katalog/claude-code`); existing workspaces report outdated

## 4. Verification on the dev stack (needs `workbench-relay`)

- [x] 4.1 `backend/internal/cli/e2e_real_test.go` (existing real-stack test style): a test helper obtains a workbench token with an e2e user's session (`POST /api/v1/me/workbench/token`) and serves a local reverse proxy that adds it as the bridge does; the host-built CLI with `KATALOG_BRIDGE=http://127.0.0.1:<port>` and no credentials file runs `setup`, `start katalog/go-worker-pool` (or the seeded example kata), commits, `git push`es and `status`es successfully; the commit is on Katalog
- [x] 4.2 The full in-browser path is verified by `workbench-machine` task group "Verification"
