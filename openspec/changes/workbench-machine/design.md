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

Bound: a crash loses at most the last 500 ms of writes. (Superseded: see "Crash-safe `/work` mirror" under
Implementation notes; the file-by-file writer could leave a `.git` half old, half new.) Rejected: an `Fs` implementation directly on OPFS (every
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

## Implementation notes

What was built differs from the decisions above in the places below. Each entry says what changed, why, and what
was rejected. Paths are under `frontend/projects/www/src/app/`.

### Measured on the dev stack (task 4.4)

The numbers come from `e2e/tests/workbench.spec.ts`, run in Playwright's Chromium against
`https://www.katalog.localhost` on the owner's desktop (16 cores, so the machine gets 4 CPUs). Images come from the
same host, so the network costs almost nothing here; over the internet the first boot also pays for the downloads.

| What | Time |
|---|---|
| Launch to a usable workbench, fresh browser profile (setup, kernel, `katalog setup`, `claude` spawned) | 2.5–3.1 s |
| Reload to a usable workbench (mirror restored, `git pull --ff-only`, agent spawned again) | 3.4–4.3 s |
| `git status` in the `go-worker-pool` attempt (9p over the in-page `MemoryFs`) | 0.04–0.05 s |
| First `go test ./...` in that attempt (cold build cache) | 4.4–4.9 s |

The 9p risk listed under Risks did not materialise for kata-sized checkouts.

### `MachineSession` API deviations (Decision 2)

- **`files` is nullable.** The `MemoryFs` that backs `/work` only exists once unkernel is loaded. It is created at
  launch, so before launch there is nothing to point at. The rejected alternative was an empty placeholder
  `MemoryFs`: it would let the Files view render an empty tree that looks like "your workspace is empty".
- **`terminal()` is async and returns a `MachineTerminal` with `history()` and `subscribe()`, not a
  `ReadableStream`.** A `ReadableStream` can be read once. A terminal must survive the learner leaving
  `/workbench/my-ws` for the kata page and coming back. So the session pumps each pty's output continuously,
  keeps the last 2 MiB, and each `kt-terminal-view` replays that history into a fresh xterm before it subscribes.
  Keys typed during the replay are dropped, so xterm's answers to escape-sequence queries in the replay never
  reach the shell.
- **The session pill goes through `MachinePresence`.** It is a one-signal service in `shell/` that the top bar
  reads, with the pill inside `@defer`. Importing `MachineSession` from the shell would have pulled the machine
  code into the initial bundle, which is 462 kB before this change and stays there.

### Sign-in and the session

- **`/signin/done` uses a `BroadcastChannel`, not `window.opener`.** Under `Cross-Origin-Opener-Policy:
  same-origin`, the popup loses its opener after the OIDC round trip through the identity provider's origin,
  so `opener.postMessage` has no target. Both pages are same-origin, so the channel `katalog-workbench` carries
  `{type: "katalog-signed-in"}`. The workbench then reloads the session and re-attaches the tunnel
  (`POST /relay/v1/tunnels/{id}/session`). The e2e test covers this: the user's sessions are deleted in the
  database, then within the relay's one-minute session check `katalog whoami` exits 3. The strip appears, the
  popup signs in, and `whoami` works again in the same machine.
- **An ended session is noticed in three ways.** The `/api/v1/me` probe runs every 60 s. The bridged CLI's
  words ("session in the browser ended") are watched in any terminal's output. The tab is checked again when it
  regains focus.
- **Git identity.** `git commit` in the machine failed with "Author identity unknown". On a learner's computer
  that is their own git configuration, and `katalog setup-git` is refused in bridged mode. After the kernel
  starts, the page sets `user.name` and `user.email` globally in the agent's home, but only when unset. The values
  are the account's display name and email, or `<handle>@users.noreply.<host>` when the account has no email.

### Agent sign-in status (owner report, 2026-12-07)

The first build set "connected" only when Claude Code printed `Login successful`. Claude Code draws a full-screen
TUI that moves the cursor between words, so the text sometimes never appeared in one piece. The status stayed
"not signed in" until a reload. Now, while a sign-in URL is pending (state `url`), the page runs a check every
1.5 s:

```sh
d="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"
test -s "$d/.credentials.json" || grep -qs '"oauthAccount"' "$HOME/.claude.json" "$d/.claude.json"
```

The same check runs when the agent process exits and when the tab regains focus. The text match remains as a
faster path and now ignores whitespace. Rejected: watching the data disk from the page. The disk is an ext4
image inside an OPFS file and is never read by the page (Decision 4).

### Layers by language (owner report, 2026-12-07)

The first build attached every layer of `/vm/index.json`. A Python kata then said "python is not installed",
because no python layer existed. Layers are now chosen in `workbench/machine/layers.ts`:

- **Which images cover which language.** Each image may list what it provides (`provides: ["python", "pip"]`,
  lowercase as katas declare languages and tools). An index without it falls back to the image name: `go` covers
  `go`, `node` covers `javascript`, `typescript` and `node`.
- **What to attach at launch.** The page reads the languages and tools of the workspace's attempts
  (`GET /api/v1/attempts`, filtered by `workspaceId`) and attaches the layers that cover them. It also attaches
  the layers remembered for this workspace (localStorage `katalog-workbench:<user>:<workspace>:layers`).
- **When nothing is known yet** (no attempt), every layer is attached. Layers are read lazily over HTTP, so an
  unused layer costs only its mount, and the agent finds the tools for whatever kata it starts first.
- **When a new attempt appears mid-session** and needs a layer the machine lacks, a strip offers "Restart with
  Python tools (+60 MB)". The choice is remembered and the machine restarts.
- **When no image provides a needed language**, the strip says "Rust can't run in the browser yet". It links to
  the workspace page with `?where=computer`, which selects the CLI tab.
- **What counts as unsupported.** Only programming languages are reported. A tool the distro has but does not
  list (`make`) is not.

Rejected: attaching a layer to a running machine. unkernel mounts disks at boot only.

### Crash-safe `/work` mirror (replaces the file-by-file writer of Decision 5)

**What went wrong.** Decision 5's writer copied each dirty path into `tree/…` one file at a time. A git commit
touches several files that only make sense together: `git commit` in `attempts/go-worker-pool-1` writes the new
objects (`.git/objects/ab/cdef…`), then `.git/index`, then moves `.git/refs/heads/main` to the new commit. The writer
sorted paths by depth, so `refs/heads/main` (depth 4) could be stored before `objects/ab/cdef…` (depth 4, later in
the alphabet) — and a reload in between left a branch pointing at a commit this browser never stored. The e2e found
exactly that: part of a `.git` gone after a reload while `/work` was being written. Flushing on `visibilitychange`
and `pagehide` narrows the window but cannot close it: a crashed or killed tab runs no handler at all.

**What is built** (`machine/work-mirror.ts`). The mirror now stores *generations*. A generation is all of `/work` at
one instant:

```
katalog/<userId>/work/<workspaceId>/
  blobs/ab/ab12…(32 hex)   file contents, named by their SHA-256; a blob is never rewritten
  gens/41.json             line 1: the manifest {gen, time, files: {path: [blob, size, mode]}, dirs, links}
                           line 2: SHA-256 of line 1
```

A flush (300 ms after the first unstored change, never pushed further out; also on `visibilitychange` to hidden
and `pagehide`) does three things in order:

1. **Snapshot**, in one synchronous pass over the dirty paths: the guest's 9p requests are answered on the page's
   thread, so nothing in the `MemoryFs` changes during the pass. Unchanged paths keep their entries from the
   previous generation. The result is `/work` as it was at one instant — the same state a power cut at that instant
   would leave on a real disk, which is the state git is written to survive (objects before the ref that names
   them, `*.lock` + rename for refs and the index).
2. **Blobs** the store lacks are written, each with `createWritable()`, which writes a swap file and swaps it in on
   `close()`: a blob is complete or absent. Equal contents are one blob, so a git object renamed from `tmp_obj_*`
   to its final name, or a 50 MB pack kept across generations, is written once.
3. **The generation file**, last. Its existence with a matching checksum *is* the commit: OPFS has no
   rename-over, so instead of swapping a manifest the newest valid `gens/<n>.json` wins.

Restore reads generations newest first and takes the first whose checksum matches and whose blobs all exist with
the right size and hash; newer broken ones are counted (`skipped`) and deleted. A crash at any point therefore
restores either the new generation or the one before it, never a mix. Kept: the three newest generations plus up to
three older ones at least a minute apart (`retained()`), so a fallback can reach a few minutes back; blobs no kept
generation names are deleted after each commit (and leftovers of a cut-off write at the next load). The old
`tree/` format is read once and removed after the first generation commits.

**After the restore, before anything runs git** (`machine-session.ts`):

- `repairInterruptedGit()` removes what an interrupted git leaves, exactly as after a real crash: `*.lock` files
  (a stale `index.lock` makes every later `git add` fail), `tmp_obj_*`, `tmp_pack_*`, `incoming-*` quarantines, and a
  pack without its `.idx` (or the reverse). The last case is not hypothetical: a snapshot taken while `git gc`
  was between renaming `pack-X.pack` and `pack-X.idx` made `git fsck` fail in the e2e. Such a pack holds nothing
  that is not also loose: git removes loose objects only after both files are in place.
- Once the kernel is up, each repository (the workspace clone, every attempt) must pass
  `git fsck --connectivity-only --no-dangling` and `git status`. File contents were already checked against their
  hashes, so connectivity (every object a ref or the reflog reaches exists and parses) is what is left, and it is
  cheap: 0.4–0.7 s for a kata-sized repository, 2.5 s next to a 50 MB checkout. A repository that fails is put
  back, subtree only, to the newest older generation where it passes (`restoreFrom()`, then the guest's caches are
  dropped so it sees the files the page rewrote). The learner gets a notice: "This browser's copy of
  go-worker-pool-1 was damaged when the page closed while it was being saved. It was put back to how it was at
  14:02:31 (40 s before the newest copy); changes after that are lost." If no generation passes, the newest is
  kept and the notice says to push what can be pushed or start the attempt again.

**git's own housekeeping runs in the foreground.** While testing the above, repositories broke in the machine
*without any reload*: on `/work` and on the root file system alike, within a few hundred commits, whenever git's
automatic `gc`/`maintenance` ran detached in the background while the next commits went on (missing blobs, invalid
reflog entries, packs that "cannot be accessed"). With `gc.autoDetach=false` and `maintenance.autoDetach=false`, 8
runs of 300 commits each, on 1 and on 4 CPUs, on `/work` and on the root file system, all passed `git fsck`. The page
sets both in the machine's global git config with the git identity. Why the detached run breaks things here is not
known (it is unkernel's business; a learner's computer does not show it); the setting removes the race.

**Rejected: `/work` on an unkernel OPFS data disk.** unkernel's `OpfsDisk` (the disk `~/.claude` lives on) *is*
crash-safe for a tab crash: every block write goes straight to a `FileSystemSyncAccessHandle` in guest order, the
guest's `FLUSH` becomes `handle.flush()`, and ext4's journal does the rest — so a disk would have needed none of the
above. It was still rejected: the page reads `/work` directly for Monaco, the Files view, the Kata view, the Sync
view and arrival, and gets `onChange` for every guest change; on an ext4 disk all of that would go through `exec` in
the guest plus an inotify bridge to the page, a rewrite of most of the workbench. It also needs a disk per workspace
(attached only at boot, 4 GiB sparse each) beside the agent's disk, and ext4 without `fsync` loses the last ~5 s of
writes anyway (its commit interval), which is more than the mirror's ~0.4 s. Rejected too: a write-ahead journal of
changed files (replaying it needs the same "complete record" marker, and the base it applies to still has to be
consistent, so it is generations with extra steps); copying the whole tree per generation (50 MB every few
hundred ms).

**Measured** (`e2e/tests/workbench-durability.spec.ts`, Playwright's Chromium, dev stack, 4 CPUs). A loop in the
machine rewrites 12 files and commits, without pause; 21 rounds kill the page at a random moment (7 each:
`page.reload()`, `page.close()`, a renderer crash through CDP `Page.crash`) and launch again:

| What | Result |
|---|---|
| `git fsck --no-dangling` after each of 21 kills | passed 21 of 21; the restored HEAD was the last commit seen before the kill or later in every round |
| Change to stored (first change → generation committed), next to a 50 MB checkout | 319–323 ms (300 ms of it is the debounce) |
| Restore of `/work` (generations read, blobs hash-checked, `MemoryFs` filled) | 33–620 ms as the test repository grew to ~365 commits; 1.0 s with the 50 MB checkout beside it |
| Repository check at launch (`fsck --connectivity-only`, `status`) | 0.4–1.3 s; 3.2 s with the 50 MB checkout |
| Reload to a usable workbench | 4.4–6.7 s; 9.8 s with the 50 MB checkout |
| Forced damage (HEAD's commit object deleted in the machine, then a reload) | put back to the previous generation, notice shown, `git fsck` passes |

Blob reads on restore run 32 at a time: one at a time, the same restore took up to 3.3 s (4.4 s with 50 MB).

### Smaller decisions

- **Monaco** is loaded from a trimmed entry (`workbench/editor/monaco.ts`). It takes the editor contributions of
  `editor.main.js` without the language services, plus the Monarch grammars for the usual kata languages.
  Monaco's CSS is not bundled through the JS import: Angular's application builder emits such CSS but never
  links it. Instead it comes from the non-injected style bundle `workbench.css` (`src/workbench.scss`, with the
  xterm CSS too), which the workbench page links when it opens. nginx serves that file `no-cache`, because its
  name has no hash.
- **`git status --no-optional-locks`.** Without the flag, git refreshes the index and writes `.git/index`.
  Inside `/work` that is a guest change, which triggers another status refresh, which writes again: a loop.
- **Memory in the status bar** is read from `/proc/meminfo` every 10 s through `exec`.
- **Data-disk size** in the "This browser" card is summed from the OPFS directory `kwdisk/<name>-v1`, without
  loading unkernel. The contents are never read.
- **Old data.** The owner's browser may hold disks of the spike, for example `kwdisk:spike-data`. The card lists
  OPFS `kwdisk/*` and IndexedDB `kwdisk:*` entries whose names do not start with `katalog-`, and offers "Delete old
  data". They are deleted without being opened.
- **"Clear downloads"** is not offered: a page cannot clear the browser's HTTP cache. The card says where to do it.
- **The default tab** on the workspace page is "In your browser" on a capable device, for an agent with a
  browser build. The page cannot know whether the workspace is also set up on the learner's computer.
- **Skipped for now:** a "Sign out of Claude Code" menu item (Forget login on the workspace page does it) and
  change marks in the Files view.

### UAT round 2 (2026-12-08)

- **Claude Code's sign-in, as 2.1.337 really does it.** Read from its binary (`strings` on the pinned
  `linux-arm64-musl` build): it builds both sign-in URLs in one function from one `state` and one PKCE challenge,
  at `CLAUDE_AI_AUTHORIZE_URL = https://claude.com/cai/oauth/authorize`, differing only in
  `redirect_uri` — `http://localhost:<port>/callback` for the URL it hands to `xdg-open`, the
  `MANUAL_REDIRECT_URL` `https://platform.claude.com/oauth/code/callback` for the "code to paste" flow. What it
  *prints* under "Browser didn't open? Use the URL below to sign in" is that manual URL **shortened**: its function
  `Okt()` packs client and scopes into a few base64url characters and keeps the 43-character challenge, so the
  terminal shows `https://claude.ai/oauth/authorize?z-LlSudKYpt…_R8` (claude.ai expands it; the env
  `CLAUDE_CODE_FULL_SIGN_IN_LINK` would print the long one, which wraps in a 120-column terminal and then can't
  be read back from the output). The page's matcher used to know only `claude.ai/oauth/authorize` and three hosts,
  so the `claude.com/cai/…` URL from `xdg-open` slipped through and was *offered* in the "The machine wants to open"
  banner next to the connect strip — two sign-in paths, one of which can never work. Now:
  - any `https://` URL on claude.ai, claude.com or anthropic.com (any subdomain, any path prefix) ending in
    `/oauth/authorize?…` counts as a sign-in URL, matched against the whole string (a sign-in URL inside another
    site's query is not one);
  - one whose `redirect_uri` is localhost / 127.0.0.1 / [::1] is never offered. Instead its **code-flow twin**
    (the same URL with `redirect_uri` set to `MANUAL_REDIRECT_URL`) becomes the strip's "Open sign-in page" link:
    it arrives whole through `xdg-open`, so it is preferred over anything read from the output;
  - from the output, a URL counts only whole: the short form (`?` and at least 44 base64url characters), or a long
    form with its `state` and `code_challenge`. A piece of a wrapped URL is ignored.
  Rejected: setting `CLAUDE_CODE_FULL_SIGN_IN_LINK=1` (the long URL wraps, see above); following the printed
  short URL only (it appears seconds after `xdg-open`, and an older Claude Code prints no short form).
- **Signed out, the status bar says so.** It said "Nothing to push · Katalog not reachable" — neither true: Katalog
  answered, it refused the session. Now the sync item says "Signed out of Katalog" with a "Sign in" link (the
  same popup as the notice), "Offline" or "Katalog not reachable" when those are the reason, and unpushed work
  keeps its count: "learn-go: 2 commits not on Katalog · Signed out of Katalog". The counts come from git in the
  machine, so they stay honest without Katalog.
- **Keyboard.** The agent terminal no longer takes focus when the workbench loads; a terminal takes it when asked
  for (a new shell, a typed prompt, a click). Ctrl+M toggles the terminals' tab-focus mode, as it does in the
  editor: on, Tab and Shift+Tab move focus out of the terminal instead of reaching the program. Ctrl+M is Enter
  to a terminal program, so nothing is lost. The terminal panel's header shows "Ctrl+M: Tab moves focus" (bold
  while on). Rejected: Escape twice (Claude Code and vi use Escape), a modifier on Tab (browsers and xterm both
  claim them).
- **The machine without network at boot** (the relay down or refused): the bridged CLI failed with Go's
  `lookup katalog.internal on [::1]:53: … address family not supported` — the guest got no resolver from the
  network, and Go falls back to `[::1]:53`. That is not a relay bug (the relay's container resolves through
  Docker's `127.0.0.11`); with the relay unreachable the guest has no network at all. The page now recognises
  such failures (`isNetworkFailure`): with a copy of the workspace in this browser the boot goes on with it, as
  offline does ("Get your workspace" shows *cached*, the relay notice shows); without one it says "Can't reach
  Katalog's network relay. Your files are safe in this browser. Try again in a moment." "Try again" goes
  straight to the boot steps instead of flashing "learn-go is stopped" in between.
- **Commit & push.** The dialog lists the changed files with a checkbox each (new files marked "new"), all ticked;
  only the ticked ones are committed (`git add -A -- <paths>`; all ticked is plain `git add -A`). A repository
  with commits but no changes gets a plain **Push** without a dialog — there is no message to ask for. Build
  output stays out by default through the image's `core.excludesFile` (workbench-images).
- **Layout.** The workbench must never be taller than the viewport; the e2e checks at 1440×900, 1280×640 and
  768×700 that the document does not scroll and that the status bar and terminal panel are inside it. The status
  bar's sync text and the editor's state shrink with an ellipsis; below 64rem the editor's state and the
  CPU/memory item go, so "Editor focus" is never cut. A questionnaire brought to the front switches the layout
  from Terminal focus to Editor focus for the moment (the saved preset stays): its form did not fit the small half.
- **Smaller.** The setup dialog and the workspace page now say the same first download: the base plus the layers
  the workspace's attempts need ("up to 240 MB" vs "up to 601 MB" before: the page summed every image). The
  questionnaire tab says "Asked by a program in your machine. It gets your answers when you submit." instead of
  "… is waiting", which stayed after the CLI had stopped waiting (Katalog does not know whether a client still
  waits). "Forget Claude Code login" is offered only when a login is or may be stored.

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
