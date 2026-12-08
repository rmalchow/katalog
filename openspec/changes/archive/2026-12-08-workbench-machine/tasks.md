All paths are relative to the repository root. Read `design.md` (Decisions 1–9) and
`docs/proposals/browser-workbench/ux.html` (§ 1–4, 6, 8, 9) first. The UI designer owns look and wording; this
change owns behaviour. Each group ends green with `development/dev check` (incl. `ui-check`).

**Needs on the stack:** `workbench-relay`, `workbench-images` (a build in `vm/out/latest`), `workbench-bridged-cli`.
New dependencies: `unkernel` (exact version of `vm/pins.sh`), `monaco-editor`, `@xterm/xterm`, `@xterm/addon-fit`.

## 1. Isolation and assets

- [x] 1.1 `development/docker-compose.yml`: Traefik `headers` middleware (`customResponseHeaders` COOP/COEP of Decision 1) on the `katalog-ui` router
- [x] 1.2 `deployment/web/nginx.conf`: the two headers on the public app's `location /` and `location = /index.html` (repeated, nginx does not inherit `add_header`)
- [x] 1.3 `angular.json` (www): copy `node_modules/unkernel/dist/**` to `/unkernel/<version>/`; a test that the copied version equals `package.json`'s and `vm/pins.sh`'s
- [x] 1.4 Legal page: unkernel (MIT, GPL-2.0 kernel) and the images' sources with links

## 2. `MachineSession` — `frontend/projects/www/src/app/workbench/machine/`

- [x] 2.1 `machine-session.ts`: the API of Decision 2; state machine; boot of Decision 3 steps 1–5 (dynamic import of unkernel, index check, disks, Wisp URL with a fresh tunnel UUID, `cpus` from isolation, environment); `console` from `log` and the kernel output; `stop`, `restart`, `exited` → `crashed`
- [x] 2.2 `work-mirror.ts`: OPFS mirror of Decision 5 (load into `MemoryFs`, 500 ms flush, `pagehide` flush, symlinks and modes in `.katalog-mirror.json`, keyed `katalog/<userId>/work/<workspaceId>/`); unit tests with an in-memory directory handle
- [x] 2.2a Crash-safe mirror (design.md "Crash-safe `/work` mirror"): generations of content-addressed blobs with a checksummed manifest as commit marker, restore from the newest complete one, `repairInterruptedGit`, repository check with fallback and notice, git housekeeping in the foreground; unit tests (crash at every write, torn and damaged generations, pruning, fallback) and `e2e/tests/workbench-durability.spec.ts` (21 reloads, closes and crashes while git commits; 50 MB checkout)
- [x] 2.3 `device-store.ts`: data disk names per (user, agent), `dataDiskInfo`, sizes, `resetDataDisk`, mirror deletion, `navigator.storage.persist()`; never reads disk contents
- [x] 2.4 Boot steps 6–7: `katalog setup … --no-start`, `git pull --ff-only` per repository (conflict marking), agent terminal `claude` in the workspace folder; outdated workspace → regeneration offer before step 6
- [x] 2.5 Terminals: `spawn` with the environment, resize, close; `typeIntoAgent` writes without a newline; host command `xdg-open` → `openUrl`
- [x] 2.6 `locks.ts`: Web Lock and `BroadcastChannel` handover of Decision 6; `DiskInUseError` handled the same way
- [x] 2.7 `sync.ts`: repository discovery, `status --porcelain=v2 --branch` parsing (unit tests on captured outputs), places of Decision 7, `commitAndPush`, `pull`
- [x] 2.8 `health.ts`: Decision 8 (online, relay ping, `/api/v1/me` probe); popup route `/signin/done` posting to its opener; tunnel re-attachment call

## 3. Pages and components (designer's specs from ux.html)

- [x] 3.1 Route `/workbench/:workspace` (lazy, `authGuard`, full-bleed layout keeping the top bar), placed before `:handle` routes; not-found for unknown names
- [x] 3.2 Boot steps with Details console; workbench frame (activity bar with Files and Sync, editor tabs, bottom panel, status bar, two splitters, Agent | Code presets remembered per device)
- [x] 3.3 Files view (`kt-file-tree` over `/work`, rooted at the workspace, attempts folded in); Monaco tabs (lazy, editor worker only), save 1 s after the last edit, changed-in-machine notice, follow edits toggle
- [x] 3.4 Sync view and status-bar summary; Commit & push dialog; leave guard (`beforeunload`, Stop, sign-out)
- [x] 3.5 Agent connect strip (detects the sign-in URL and "Login successful" in the agent output; Open sign-in page); `openUrl` → toast with Open
- [x] 3.6 Session pill in the shell (Back to workbench, Stop) on every page while a machine runs
- [x] 3.7 Workspace page: "In your browser" / "On your computer" tabs, setup dialog (check, storage consent with sizes from `/vm/index.json`, ready), "This browser" card with Forget controls, unsupported and agent-without-browser-build states
- [x] 3.8 Notices and blocking cards of ux.html § 8 for every `Health` and machine state
- [x] 3.9 Component tests (vitest) for the frame, Sync view, setup dialog, health notices, with `MachineSession` faked

## 4. Verification on the dev stack (`https://www.katalog.localhost`, e2e users only)

- [x] 4.1 `e2e/tests/workbench.spec.ts` (Chromium; skip with a clear reason when JSPI is missing): an e2e user creates workspace `wb-<hex>` with `katalog/claude-code`, sets it up in the browser, launches; asserts `crossOriginIsolated`, boot steps done, Files view shows `AGENTS.md`; in a shell terminal `katalog whoami` prints the user with kind `bridged`; `curl -s -X POST http://katalog.internal/mcp -H 'content-type: application/json' -H 'accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'` lists Katalog tools (initialize first if the server requires it)
- [x] 4.2 Same test: `katalog start` of the seeded example kata in the shell; edit a file in Monaco; Commit & push; `GET /api/v1/attempts/<id>` shows the push; write `~/.claude/marker` in the shell; reload; launch again: the file edit is still there, `~/.claude/marker` exists, and no pushed repository contains `marker`
- [x] 4.3 Same test: second tab shows the handover choice; a signed-out popup flow (delete the session through the e2e admin helper) re-attaches and `katalog whoami` succeeds again
- [x] 4.4 Record boot time (cached), `git status` time in an attempt and first `go test` time in the change's notes for the archive
- [x] 4.5 (owner tested interactively 2026-12-07/08 and approved the release) Manual, by the owner (needs a real Claude subscription; never automated): sign Claude Code in from the agent terminal, ask it to run `katalog whoami` and to call the `katalog` MCP server's `whoami` tool; both work
