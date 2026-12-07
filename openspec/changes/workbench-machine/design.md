## Context

Read first: `docs/proposals/browser-workbench/ux.html` (the screens and their wording; this design does not repeat
them) and the designs of `workbench-relay` (relay, bridge), `workbench-images` (images, guest contract) and
`workbench-bridged-cli` (CLI in the machine).

Terms used below:
- **unkernel**: npm package booting Linux in WebAssembly. `createKernel({...})` returns a `vm` with `exec()`,
  `spawn()` (a program on a pseudo-terminal), `output`, `stop()`, `exited`.
- **Worker mode**: the kernel runs in a Web Worker (`worker: true`); with cross-origin isolation it can run several
  CPUs, each in a worker, on one `SharedArrayBuffer`.
- **MemoryFs**: an unkernel file system object that lives in the page, mounted into the guest over 9p; the page
  reads and writes it directly and gets `onChange` for every guest change (13 ms in the spike); a page write is seen
  by the guest within 1 s.
- **Data disk**: a block device whose blocks live in the browser (OPFS: the *origin private file system*, files
  only this origin's scripts can reach). The guest sees an ext4 disk.
- **Host command**: a JavaScript function that appears in the guest as `/run/kw/bin/<name>`, first on `PATH`.

## Goals / Non-Goals

**Goals:** a learner with only a supported browser launches their workspace, signs Claude Code in once, works, and
pushes; a reload or crash loses no file that was written to the machine; no Katalog token or agent credential is
ever sent by the page anywhere.

**Non-Goals (cut, see proposal § 10):** diff view, problem markers and language servers, Ports and Preview,
snapshots, an autosave branch, Codex and opencode, phones.

## Decisions

### Decision 1: Cross-origin isolation for every document, `credentialless`

The machine lives in a root service and survives in-app navigation (ux.html § 6, session pill), so whatever
document the learner first loaded must already be isolated. Hence headers on every document of the public app:

```
Cross-Origin-Opener-Policy: same-origin
Cross-Origin-Embedder-Policy: credentialless
```

`credentialless` lets cross-origin images (e.g. an image a kata author linked in `README.md`) load without cookies,
instead of being blocked as with `require-corp`. The app loads no other cross-origin resource today; sign-in with
OIDC uses top-level redirects (unaffected), the session-expiry popup is same-origin (unaffected by COOP).
Browsers without `credentialless` support are not isolated: the machine then boots with 1 CPU and says so.
Development: a Traefik `headers` middleware on the `katalog-ui` router. Production: `add_header` in the web image's
nginx for the public app's `location /` and `= /index.html` (nginx drops inherited `add_header`s in a location that
has its own: repeat them).

Rejected: headers only on `/workbench/…` (a learner arriving from `/katas` via in-app navigation would get a
non-isolated workbench; forcing a full reload there loses the in-app machine idea); `require-corp` (breaks external
Markdown images).

### Decision 2: The page API — `MachineSession`

One root-provided service per tab. The UI designer's components (ux.html § 9) consume only this API:

```ts
type MachineState = 'idle' | 'starting' | 'running' | 'stopping' | 'stopped' | 'crashed';
interface BootStep { id: 'download' | 'kernel' | 'workspace' | 'attempt' | 'agent'; label: string;
  state: 'pending' | 'active' | 'done' | 'cached' | 'failed'; progress?: { done: number; total: number }; hint?: string }
interface RepoState { path: string; kind: 'workspace' | 'attempt'; name: string;
  place: 'katalog' | 'browser' | 'conflict'; ahead: number; behind: number; changed: { path: string; code: string }[] }
interface Health { online: boolean; relay: 'up' | 'down' | 'unknown'; katalog: 'up' | 'down' | 'signed-out' }

@Injectable({ providedIn: 'root' }) class MachineSession {
  readonly state: Signal<MachineState>;
  readonly workspace: Signal<{ id: string; owner: string; name: string; agent: string } | null>;
  readonly steps: Signal<BootStep[]>;
  readonly console: Signal<string>;              // kernel and boot log, for "Details"
  readonly health: Signal<Health>;
  readonly repos: Signal<RepoState[]>;            // refreshed 2 s after file changes and after git commands
  readonly cpus: Signal<number>; readonly memory: Signal<{ usedMiB: number; totalMiB: number }>;
  readonly files: MemoryFs;                       // /work, for Monaco and the file tree
  readonly fileChanges: Observable<{ path: string; type: string; by: 'guest' | 'page' }>;
  readonly openUrl: Observable<string>;           // the guest ran xdg-open URL
  launch(workspaceName: string): Promise<void>;   // no-op when this workspace already runs here
  stop(): Promise<void>; restart(): Promise<void>;
  terminal(kind: 'agent' | 'shell'): MachineTerminal; // {id, title, output: ReadableStream<Uint8Array>, write, resize, close, exited}
  typeIntoAgent(text: string): void;              // types, never presses Enter
  exec(file: string, args: string[], opts?: { cwd?: string }): Promise<{ stdout: string; stderr: string; exitCode: number }>;
  commitAndPush(repoPath: string, message: string): Promise<void>;
  pull(): Promise<void>;
}
```

Rejected: the machine owned by the workbench route component (navigation stops it: ux.html rejects that).

### Decision 3: Booting, concretely

For `bob` opening `/workbench/go-practice` (workspace id `0193…`, agent `katalog/claude-code`):

1. Check: `checkSupport()` from unkernel; isolation → `cpus = min(4, floor(hardwareConcurrency / 2))`, else 1;
   memory 2048 MiB (the device check warns below 4 GB device memory). Acquire the Web Lock
   `katalog-workbench:<userId>:<workspaceId>` (Decision 6).
2. `GET /vm/index.json`; refuse with a clear message when its `unkernel` differs from the bundled package's version.
3. Restore `/work` from the OPFS mirror `katalog/<userId>/work/<workspaceId>/` into a new `MemoryFs` (Decision 5).
4. `createKernel({ worker: true, cpus, memoryMiB: 2048, distro: '/vm/<base file>', disks: [dataDisk, ...layers],
   net: { kind: 'net', backend: { kind: 'wisp', servers: 'wss://<host>/relay/wisp?tunnel=<uuid>' } },
   mounts: { '/work': mem }, commands: { 'xdg-open': … }, onProgress, log })` where `dataDisk` is
   `{ kind: 'data', template: 'bundled', backend: 'opfs', name: 'katalog-<userId>-<agent owner>-<agent name>', size: 4 GiB }`
   (`idb` backend when OPFS is unavailable) and each layer is `{ kind: 'http', url: '/vm/<file>', readOnly: true }`.
5. Every program the page starts gets this environment (`exec` and `spawn` options):
   ```
   KATALOG_INSTANCE=<GET /api/v1/instance → urls.public>   KATALOG_BRIDGE=http://katalog.internal
   KATALOG_BASE_DIR=/work   KATALOG_MCP_URL=http://katalog.internal/mcp   BROWSER=xdg-open
   CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1   DISABLE_AUTOUPDATER=1
   ```
   `urls.public` and not `location.origin`: on `www.katalog.localhost` the api's clone URLs still name the public
   URL, and the CLI's `insteadOf` rewrite must match them.
6. Step "workspace": `katalog setup bob/go-practice --harness claude-code --editor none --grant --yes --no-start`
   (clones on first launch, leaves an existing clone), then for every repository in `/work`
   `git pull --ff-only` (a refusal marks it `conflict`, ux.html § 8). When `GET /api/v1/workspaces/<id>` reports the
   workspace outdated, the workbench offers regeneration before this step (the new `.mcp.json` needs it).
7. Step "agent": `spawn('claude', [], { cwd: <workspace dir>, env })` as the agent terminal. `setup --grant` already
   marked the folder trusted for Claude Code. No first message: prompts are typed for the learner to send
   (`workbench-katas-and-questions`).

Worked example of the folder seen in the Files view:
```
/work/katalog.localhost/bob/workspaces/go-practice/   ← agent's working directory (AGENTS.md, CLAUDE.md, .mcp.json)
   attempts -> ../../attempts                          ← link created by setup
/work/katalog.localhost/bob/attempts/go-worker-pool-1/
```

### Decision 4: The agent home never leaves the browser

`/home/user` is on the data disk named per (Katalog user, agent): `katalog-0193…-katalog-claude-code`. The page
never reads its blocks (it only attaches the disk), and nothing in the machine pushes it: it is outside `/work`, and
only repositories under `/work` are ever pushed. The bridge forwards only to Katalog paths, Claude Code's own traffic
goes TLS end to end to Anthropic through the relay. Another Katalog user signing in on the same browser gets another
disk name. "Forget agent login" stops the machine if it runs and calls `resetDataDisk({ name, backend })`.

Rejected: one disk per browser (bob's Claude login would be in alice's machine); a disk per workspace (one sign-in
per workspace; ux.html asks for one per user and agent); `~/.claude` on the `/work` mount (the page would hold the
credential in its own memory and the mirror, and a careless `git add -A` in the workspace could include it).

### Decision 5: `/work` mirrored to OPFS (checkouts survive a reload)

`MemoryFs` lives in tab memory. The page keeps a mirror in OPFS under `katalog/<userId>/work/<workspaceId>/`:
every `fileChanges` event (guest or page) marks the path dirty; a writer flushes dirty paths every 500 ms
(create/write → write file, remove → remove, rename → rename) and on `pagehide`. At launch the mirror is loaded into
the `MemoryFs` before the kernel mounts it. Symbolic links and modes are kept in a small `.katalog-mirror.json`
beside the tree. The page's own editor writes go to the `MemoryFs` and so to the mirror the same way.

Bound: a crash loses at most the last 500 ms of writes. Rejected: an `Fs` implementation directly on OPFS (every
guest file operation would be an async OPFS call: `git status` over a checkout is thousands of them); putting
`/work` on the ext4 data disk (the page could no longer read files for Monaco without going through the guest).

### Decision 6: One machine per workspace per browser

Web Lock `katalog-workbench:<userId>:<workspaceId>` held while the machine runs (the OPFS data disk is single-writer
anyway). A second tab finds the lock held and shows "go-practice is running in another tab" (ux.html § 8) with
Switch to it (a `BroadcastChannel('katalog-workbench')` message asks the holder to focus) and Run here instead (asks
the holder to flush and stop, then acquires the lock). Two different workspaces in two tabs share the agent's data
disk name only if they have the same agent: the second then fails to open the disk (`DiskInUseError`) and says
the agent's home is in use by the other tab, offering the same handover.

### Decision 7: Sync state, Commit & push, leaving

Repositories: the workspace clone and every directory under `/work/<host>/<handle>/attempts/`. Two seconds after the
last file change, and after any git command the page runs, the page runs
`git -C <repo> status --porcelain=v2 --branch` and derives:

| place | when |
| --- | --- |
| `katalog` | no changes, `ahead` 0 |
| `browser` | changes or `ahead` > 0 |
| `conflict` | the boot pull was refused, or `behind` > 0 and `ahead` > 0 |

Commit & push runs `git add -A && git commit -m <message> && git push` in the repository through `exec`, as the
learner (the workspace's `.gitignore` applies). Leaving: `beforeunload` is armed while any repository is not
`katalog`; Stop and sign-out in the app show the ux.html dialog with Push and leave.

### Decision 8: Health and the expired session

- `online`: `navigator.onLine` plus failed fetches.
- `relay`: down when unkernel logs `wisp server … unavailable` or `GET /relay/v1/ping` fails; up on the next
  successful connect or ping (every 30 s while down).
- `katalog`: `GET /api/v1/me` every 60 s and on the event stream's errors: 401 → `signed-out`; network error or 5xx →
  `down`.

When `signed-out`, the strip's Sign in opens `/signin?returnTo=/signin/done` in a popup; that route posts
`{type: 'katalog-signed-in'}` to its opener and closes; the workbench then posts
`/relay/v1/tunnels/<id>/session` (204: done; 409: another account → stop the machine with the leave guard).

### Decision 9: Loading the heavy parts

The workbench route and everything it imports are lazy. unkernel's `dist/` is copied as assets to
`/unkernel/<version>/` and imported at run time with `import(/* @vite-ignore */ '/unkernel/<version>/web.mjs')`,
so its own workers and wasm resolve next to it and Angular's bundler never rewrites them (the spike needed
`optimizeDeps.exclude` for the same reason). Monaco is bundled in the lazy chunk with only its editor worker
(no language workers). xterm.js with the fit add-on.

## Risks / Trade-offs

- [9p and OPFS speed for large checkouts] → katas are small; measure `git status` time in the e2e task and record it.
- [OPFS quota or eviction] → persistent storage requested at consent; the "evicted" and "storage full" states of
  ux.html § 8.
- [Safari without `credentialless`] → 1 CPU, said in the device check.
- [unkernel is a 0.x package with a GPL-2.0 kernel] → pinned version; legal page names it with its source.

## Migration Plan

New route and components; the workspace page gains a tab. Rollback: remove the route and the tab.

## Open Questions

None blocking. Autosave branch, snapshots, diff view and language servers are deferred.
