# vm/: the workbench's machine images

Disk images for the in-browser workbench: [unkernel](https://github.com/pithings/unkernel) boots
Linux in the tab and runs unmodified **aarch64** Linux programs. These are its disks, not
container images: erofs file systems (compressed, read-only), read lazily with HTTP range
requests. The decisions behind them: `openspec/changes/workbench-images/design.md`
(after archiving: the `workbench-images` spec).

| Image | Label | What | Size (2026-12-08) |
| --- | --- | --- | --- |
| `katalog-base-V.erofs` | `kwroot` (the distro) | unkernel's Alpine 3.24 image + bash, git, curl, ca-certificates, less, nano (vi is busybox's), make, ripgrep, libgcc/libstdc++, Claude Code, `katalog`, the helpers below | 240 MiB (422 MiB unpacked; Claude Code alone is 380 MiB) |
| `katalog-go-V.erofs` | `kl-go` (a layer) | Go toolchain, gopls, a pre-warmed build cache | 125 MiB (321 MiB) |
| `katalog-node-V.erofs` | `kl-node` (a layer) | Node.js (musl build), npm, npx, corepack | 71 MiB (158 MiB) |
| `katalog-python-V.erofs` | `kl-python` (a layer) | Alpine's Python 3.14, pip, venv, pytest (with their bytecode), under `root/`, linked into `/usr` at boot; a prebuilt pip that `python3 -m venv` copies (`layers/python/ensurepip-prebuilt.py`) | 38 MiB (75 MiB) |
| `katalog-java-V.erofs` | `kl-java` (a layer) | Temurin JDK 25 (musl), Maven 3.9, a Maven repository with what a JUnit 5 kata's `mvn test`/`verify`/`clean`/`install` needs offline (cache `m2`, `/var/cache/katalog/m2`); `mvn` runs Maven and the tests' JVM with C1 only (`layers/java/bin/mvn`) | 127 MiB (279 MiB) |
| `katalog-rust-V.erofs` | `kl-rust` (a layer) | Alpine's Rust 1.96: rustc, cargo, rustfmt, clippy, with gcc and binutils as the linker (without gcc's LTO compiler), under `root/` like python (`apk-layer.sh`); no crate cache (no kata has dependencies; crates.io is on the relay's allowlist) | 216 MiB (481 MiB; of that LLVM 168, gcc 75, Rust's std 112) |
| `katalog-sql-V.erofs` | `kl-sql` (a layer) | Alpine's PostgreSQL 18 (server, psql, pg_ctl, …) and SQLite 3 under `root/`; `katalog-pg` starts a throwaway server (below) | 17 MiB (33 MiB) |
| `katalog-kotlin-V.erofs` | `kl-kotlin` (a layer) | JetBrains' Kotlin 2.5 compiler (`kotlinc`, `kotlin`), run by the java layer's JDK (index: `"requires":["java"]`); `bin/kotlinc` sets C1-only JVM flags unless `JAVA_OPTS` is set | 86 MiB (95 MiB) |

What a session downloads is what it reads (unkernel fetches 256 KiB chunks on demand). Measured
with `unkernel --stats` (compressed bytes read from the disks): boot to a shell 1.5 MiB,
`claude --version` 58 MiB, `go version` 8 MiB, the first `go vet` of a kata 40 MiB,
`gopls check` 57 MiB (overlapping); boot + claude + go vet + gopls together 117 MiB. So a Go kata
costs about 120-150 MiB on first use (more as Claude Code touches more of its binary), afterwards
whatever the browser's HTTP cache kept. The page shows `size` from the index (the upper bound).

## Build and test

```sh
development/dev vm-build         # = vm/build.sh: vm/out/<UTC date>-<git sha>[-dirty]/, vm/out/latest
development/dev vm-test          # = vm/test.sh: pins, index, guest contract (two boots)
WARM=0 vm/build.sh               # without the go layer's warm caches (no QEMU needed)
```

`vm/build.sh` runs one BuildKit build of [`Dockerfile`](Dockerfile) (context: the repository root,
narrowed by `Dockerfile.dockerignore`) and exports `vm/out/VERSION/` (gitignored): the three
images and `index.json`. About 3 minutes from scratch, seconds when cached.

`vm/test.sh` fails when the unkernel pin of `vm/pins.sh` differs from `frontend/package.json`
(until the page depends on unkernel, `vm/pins.sh` is the only pin and the test says so), checks
`index.json` against the files, then boots the images twice with unkernel's CLI (the pinned npm
version, in one `node:26-alpine` container; files go in with `docker cp`, so it also works where
the docker daemon is the CI runner's host) on one new data disk, with every layer and copies of
`examples/katas/go-worker-pool` and the layers' samples at `/work`, running [`test-guest.sh`](test-guest.sh) as `user`:
the account and sudo, the layers, every tool, `go test ./...` under 30 s, and that
`/home/user/.claude/x` survives the reboot while `/usr/local/bin/y` does not.

Timings from `vm/test.sh` (unkernel's CLI on Node 26, x86-64 laptop, 1 CPU, no network; the
browser is slower, by roughly the factor the spike measured):

| | first boot (new data disk) | second boot |
| --- | --- | --- |
| boot to shell (guest uptime) | 2.0 s | 2.0 s |
| `claude --version` (first, again) | 0.32 s, 0.11 s | same |
| `go version` / `gopls version` | 0.05 s / 0.39 s | same |
| `go test ./...` on go-worker-pool, then `go vet ./...` twice | 2.0 s, 1.7 s, 0.8 s | 0.8 s, 0.8 s, 0.7 s |
| `node --version` / `npm --version` | 0.22 s / 4.0 s | same |
| `python3 -m pytest -q` (the python layer's sample) | 4.6 s | 4.0 s |
| `python3 -m venv .venv` | 4.0 s (Alpine's own ensurepip: 49–52 s) | 4.1 s |
| `mvn -B -q test` (the java layer's sample, offline) | about 50 s (JVM defaults: 107–137 s) | about 50 s |
| `cargo test` (the rust layer's sample, two tests), first build / again | 10.7 s / 0.7 s | 0.7 s |
| `katalog-pg` (initdb + start) then `psql` queries | 8 s, then < 0.1 s | start < 1 s |
| `kotlinc Courier.kt -include-runtime` (the kotlin layer's sample) | 70 s (JetBrains' JVM flags: 118–131 s) | same |
| `git`, `curl`, `katalog`, `nano` | < 0.1 s | same |
| whole test, `docker run` to poweroff (all layers) | 257 s | 229 s |

The spike's first `go vet` in the browser, without a warm cache, took 264 s.

### Bumping a pin

Edit [`pins.sh`](pins.sh) (each pin has its source URL and checksum next to it), then
`vm-build` and `vm-test`. `UNKERNEL_VERSION` moves together with the `unkernel` version in
`frontend/package.json` (design.md Decision 6): bump `UNKERNEL_ALPINE_SHA256` from the release's
`distros.json` and check the init contract below still holds (`vm-test` does).

### How the build works, and why

- **Derived from unkernel's own Alpine image** (`alpine.erofs` of the pinned release, checked by
  sha256), unpacked and extended. It already meets unkernel's init contract (busybox init running
  `/usr/lib/kw/rc` and `kwbox tty serve`, the account `user` with password-less sudo, poweroff for
  the user); rebuilding it from upstream's scripts would mean vendoring them. Rejected: a plain
  Alpine container export (no init contract), Debian (78 MiB before anything is added; nothing here
  needs glibc).
- **No emulation for the base**: packages are installed for aarch64 from an x86-64 container with
  `apk --root --arch aarch64 --no-scripts` (the build fails if a newly added package has an install
  script other than bash's, which is replayed by hand); `katalog` and gopls are cross-compiled.
- **The one emulated step** is `go-warm`: it runs the go layer on linux/arm64 under QEMU, mounted
  at `/opt/katalog/go` as uid 1000, vetting and testing `vm/layers/go/warm/` (the standard packages
  katas use most) and the example kata, so the cache keys match unkernel's. Cache entries get a
  time in 2100: go then never touches them (a touch would copy a file up into the
  overlay); `katalog-layers` writes the boot time into `trim.txt`, so go does not trim (a trim
  stats every entry: 13 s on a session's second go command) within a day of uptime.
- Fedora's `mkfs.erofs` (Alpine's lacks zstd) with `-zzstd -C65536 -Ededupe`, a UUID derived from
  name and version, fixed file times: the same inputs give the same bytes. Alpine packages float
  within the 3.24 branch (Alpine keeps only the newest build), so a rebuild weeks later may differ
  there; the exact set is in the image's `/lib/apk/db/installed`.
- The first 128 bytes carry unkernel's distro header (`KWDISTRO`: size, image id), `prefetch` 0.
  Not done: upstream's boot-order layout (a patched mkfs.erofs that puts what a boot reads first, so
  it is prefetched in one request); worth it if boot latency over HTTP shows.

## The guest contract (design.md Decision 3)

| The page relies on | In the image |
| --- | --- |
| account `user`, uid 1000, `sudo` without password | unkernel's Alpine image (`doas` with the sudo shim) |
| `/work` | the page's mount; `/etc/gitconfig` marks `/work` and `/work/*` safe, default branch `main` |
| `/home/user` persistent, `HOME=/home/user` | `katalog-home` (inittab, before the terminal server): with a data disk (unkernel mounts the ext4 disk labelled `kwdata` at `/data`) it binds `/data/home/user` onto `/home/user`, created from `/etc/skel` for uid 1000 on first use; without one the home is in memory. The image names no `/usr/lib/kw-distro`, so nothing else of the root persists (the console shows unkernel's notice "the image has no valid /usr/lib/kw-distro …, so its changes cannot be kept": expected) |
| on `PATH` | `git`, `curl`, `bash`, `vi`, `nano`, `less`, `rg`, `make`, `claude`, `katalog`; with layers `go`, `gofmt`, `gopls`, `node`, `npm`, `npx`, `python`/`python3`, `pip`, `pytest`, `java`, `javac`, `jshell`, `mvn`, `rustc`, `cargo` (with `fmt`, `clippy`), `cc`, `psql`, `pg_ctl`, `sqlite3`, `katalog-pg`, `kotlinc`, `kotlin`. No `xdg-open`: the page provides it as a host command (`/run/kw/bin` comes first) |
| layers | `katalog-layers` (inittab, after `katalog-home`): each disk labelled `kl-NAME` read-only at `/opt/katalog/NAME`, its `bin/*` linked from `/usr/local/bin`, its caches writable at `/var/cache/katalog/*` (overlay; upper on `/data/katalog/layers/NAME-VERSION/`, older versions' uppers dropped) |
| `katalog-diagnostics` | image version, layers, home, disks, memory, the init steps' logs: for bug reports |
| `/etc/katalog-image`, `/opt/katalog/NAME/.katalog-layer` | `name=`, `version=` lines (plus `claude=`, `go=`, `node=`) |
| Go | the `go` wrapper sets `GOTOOLCHAIN=local` (also in `go.env`) and `GOCACHE=/var/cache/katalog/go-build`; module cache `~/go` and gopls' cache `~/.cache/gopls` (persistent; gopls' cache is not pre-warmed: its contents differ from build to build) |
| Claude Code | `/usr/local/bin/claude`, a wrapper (`DISABLE_AUTOUPDATER=1`, `CLAUDE_CODE_NO_FLICKER=1` unless set) around the pinned binary; login in `~/.claude/` and `~/.claude.json`; needs `bash` (present) |
| environment | the image sets nothing Katalog-specific; the page passes it per session (below) |

Also in the image: `katalog-problems [DIR...]`, one JSON object per problem of `go vet` in each Go
module under DIR (`{"file","line","col","severity","source","message"}`), for editor markers once
they return (cut from the first slice).

## Interface for the page

### Where the images live (design.md Decision 5)

Same origin, under `/vm/`: in development the stack's service `vm` (nginx over `vm/out/`, the
last two builds, picked up within 5 s); in production the image `katalog-vm` built by
`deployment/build.sh` (this build plus the previous `katalog-vm:latest`'s). Both run
[`serve/serve.sh`](serve/serve.sh) with [`serve/nginx.conf`](serve/nginx.conf):

```
/vm/index.json                          the current build's index        Cache-Control: no-cache
/vm/katalog-base-VERSION.erofs          current and previous build       public, max-age=31536000, immutable
/vm/katalog-go-VERSION.erofs            (Range, ETag, Accept-Ranges)
/vm/katalog-node-VERSION.erofs
```

Images are `application/octet-stream`, never gzipped (a transformed body would break ranges and
the ETag unkernel pins); every answer carries `Cross-Origin-Resource-Policy: same-origin`, which a
cross-origin-isolated page (COEP `require-corp`) accepts for its own origin. Anything else below
`/vm/` is 404.

`index.json`, exactly as `pack.sh` writes it:

```json
{
  "format": 1,
  "version": "20261207-439a05f",
  "unkernel": "0.3.0-261202-b033dc7",
  "images": [
    {"name":"base","role":"distro","label":"kwroot","file":"katalog-base-20261207-439a05f.erofs","size":251244544,"unpacked":442243756,"sha256":"…","provides":["bash","shell","git","curl","make"]},
    {"name":"go","role":"layer","label":"kl-go","file":"katalog-go-20261207-439a05f.erofs","size":133304320,"unpacked":340603254,"sha256":"…","provides":["go","golang","gofmt","gopls"]},
    {"name":"node","role":"layer","label":"kl-node","file":"katalog-node-20261207-439a05f.erofs","size":74194944,"unpacked":165484225,"sha256":"…","provides":["javascript","typescript","node","nodejs","npm","npx"]},
    {"name":"python","role":"layer","label":"kl-python","file":"katalog-python-20261207-439a05f.erofs","size":34910208,"unpacked":67335193,"sha256":"…","provides":["python","python3","pip","pytest","venv"]},
    {"name":"java","role":"layer","label":"kl-java","file":"katalog-java-20261207-439a05f.erofs","size":133672960,"unpacked":292683845,"sha256":"…","provides":["java","javac","jdk","maven","mvn","junit"]},
    …
    {"name":"kotlin","role":"layer","label":"kl-kotlin","file":"katalog-kotlin-20261208-7c272c4.erofs","size":90189824,"unpacked":99260899,"sha256":"…","provides":["kotlin","kotlinc"],"requires":["java"]}
  ]
}
```

The page refuses an index whose `unkernel` differs from the unkernel it loaded. It attaches the
distro and every layer whose `provides` holds one of the kata's `languages` or `tools`
(katalog.yaml). `provides` comes from [`provides`](provides): add a name there when katas spell a
language or tool another way. An image may also name `requires`: layers of the same index it
cannot work without (kotlin needs java's JDK); the page attaches those too. In `provides` that is a
third column, `requires=java`. Languages without a layer (katas as of 2026-12: hcl/terraform,
yaml/kubernetes) need network installs or cannot run in the tab at all. `gradle` is in no
`provides`: no kata ships a Gradle build, and Gradle under emulation would take minutes; the
kotlin kata compiles with `kotlinc`.

### Booting

```js
const vm = await createKernel({
  worker: true, cpus: 2, memoryMiB: 2048,
  distro: `/vm/${base.file}`,
  disks: [
    { kind: "data", template: "bundled", backend: "opfs", name: `katalog-${userId}-katalog-claude-code` },
    ...layers.map((l) => ({ kind: "http", url: `/vm/${l.file}`, readOnly: true })),
  ],
  mounts: { "/work": workFs },
  net: { kind: "net", backend: { kind: "wisp", servers: relayUrl } },
});
```

- Disks are found by label, so their order is free; layers are `readOnly` (no overlay in
  IndexedDB). Attaching an unused layer costs a 16-byte label read.
- No init command: the image boots by itself. `createKernel()` resolves when the kernel runs; the
  first `exec()`/`spawn()` waits for the terminal server, which starts after `katalog-home` and
  `katalog-layers`.
- Environment for `exec()`/`spawn()` (they get a fixed environment, not a login shell's):
  `KATALOG_INSTANCE=<public url>`, `KATALOG_BRIDGE=http://katalog.internal`,
  `KATALOG_BASE_DIR=/work` (checkouts then sit where the local CLI puts them:
  `/work/<host>/<owner>/attempts/<name>`), `KATALOG_MCP_URL=http://katalog.internal/mcp`,
  `BROWSER=xdg-open`, `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1`, `DISABLE_AUTOUPDATER=1`.
  `TERM` comes with the pty; `PATH` needs nothing.
- The agent: `vm.spawn("claude", [], { cwd, env, cols, rows })`; plain terminals: `vm.spawn()`.

### Claude Code's first sign-in in the terminal

Checked with Claude Code 2.1.337 (the x64 musl build of the same version, in an Alpine container
on a pty with a fresh home, 80 and 120 columns; in the VM, scripted `--input` of unkernel's CLI
did not get past the theme step, which renders the same). After the theme and the login-method
steps:

```
Browser didn't open? Use the URL below to sign in (c to copy)

https://claude.ai/oauth/authorize?z-cfDw_mXgeHM9qQln0cr2MqslQRH5H31WYJG8ULD24c8

Hold Shift while selecting to use your terminal's native copy

Paste code here if prompted
>
```

- The URL is short (about 80 characters) and on a line of its own, wrapped in an OSC 8 hyperlink
  (`ESC ] 8 ; id=… ; URL BEL`). At 80 columns it just fits; narrower terminals wrap it, so the
  terminal should be at least 80 columns or the page should take the link from OSC 8 (xterm.js:
  `linkHandler`) rather than from the screen text.
- Before printing it, Claude Code runs `$BROWSER`: with the page's `xdg-open` host command the
  page can open the URL itself and skip the copy step.
- "c to copy" writes the URL with OSC 52 (xterm.js needs its clipboard addon for that).
- After signing in, claude.ai shows a code the learner pastes at the `>` prompt.
- Claude Code queries the terminal at start (`ESC [ > 0 q`, device attributes, cursor position);
  xterm.js answers these.

### Java and Python under emulation

unkernel runs aarch64 code on an emulated CPU, so work that is cheap natively costs 10 to 50 times
more. Two places mattered for katas:

- `python3 -m venv .venv` (every Python kata's README) runs ensurepip, which runs pip from its
  bundled wheel to install pip into the venv. pip's sources are compiled twice along the way:
  once when imported from the zip, once when the installed copy is byte-compiled. That took 50 s.
  The layer ships the same pip already installed and compiled (`ensurepip/_prebuilt/`, bytecode
  in checked-hash mode, which holds no file times and so builds reproducibly). The patched
  ensurepip copies it into the venv and writes the `pip`, `pip3` and `pip3.14` scripts the way
  pip does. It falls back to Alpine's path for `--root`, `--user`, or a venv that already has pip.
  Rejected: `PIP_NO_COMPILE`/`pip.conf` (ensurepip ignores pip's configuration on purpose, and it
  removes only half of the cost).
- Maven. Measured on the java layer's sample, two runs per setting:

  | Setting | Time |
  |---|---|
  | JVM defaults | 107–137 s |
  | C1 only for Maven's JVM | 70 s |
  | C1 only for Maven's JVM and the tests' JVM (what the layer does) | 50–56 s |
  | as above, plus an AppCDS archive of Maven | no change: Maven loads its classes through its own class loaders, which CDS does not archive |
  | `-Xint` | 83 s |
  | tests in Maven's JVM (`forkCount=0`) | about 40 s, rejected: it changes how tests run (no module path, Maven's system properties) |

  Of the remaining 50 s, about 20 s is Maven starting a build at all (`mvn validate`); `mvn -v`
  takes 4 s. The next lever would be a resident Maven (mvnd), which would change the Maven
  version and memory use; not done.


### Rust, SQL and Kotlin

- **Rust**: `cargo test` of a kata-sized crate builds in 3–11 s and reruns in under a second;
  `cargo clippy` 2–3 s. No crate cache: no kata has dependencies yet; `cargo add` reaches
  crates.io through the relay. The layer is Alpine's packages installed onto the base
  (`apk-layer.sh`), which turns relative links to base files into absolute ones: musl-dev's
  `libc.so -> ../../lib/ld-musl-aarch64.so.1` would otherwise dangle inside the layer and `ld`
  would silently link `libc.a` (programs then crash when a thread exits).
- **SQL**: `katalog-pg` starts a PostgreSQL 18 server for the learner: cluster in
  `~/.local/share/katalog-pg` (kept across reboots), Unix socket in `/run/postgresql`, no TCP,
  the learner as superuser with a database of the same name, so plain `psql` connects. fsync
  is off (exercise data; `katalog-pg reset` starts over). `katalog-pg stop|status|reset|help`.
  Alpine links PostgreSQL's programs into `/usr/bin` from an install script; the layer carries
  those links. SQLite 3 too (`sqlite3`).
- **Kotlin**: `kotlinc` takes about 70 s for a one-file kata; `kotlinc -version` alone is 42 s
  (loading the compiler, not compiling). CDS does not help: JetBrains' Preloader loads the
  compiler with its own class loader (details in the change workbench-more-languages). No
  Gradle.

## Known issues

### git repositories corrupt under detached background repacking (unkernel, draft upstream report)

Not filed. Workaround in the image: `/etc/gitconfig` sets `gc.autoDetach = false` and
`maintenance.autoDetach = false` (the page sets both in its clones too), so git's housekeeping
runs in the foreground of the command that triggered it. With that, 600 commits stay intact.

**Draft report for unkernel 0.3.0-261202-b033dc7**

Summary: with git's automatic housekeeping running detached (the default), a repository on a
host mount (`--mount H:G`, 9p) loses objects after about 440 commits: `git commit` fails with
`error: invalid object 100644 <sha> for 'g2'` / `Error building trees`, and `git fsck` then reports
`missing blob` / `missing tree` for objects that were written moments before. The same loop with
the housekeeping in the foreground does not corrupt.

Reproduction (unkernel's CLI, Alpine 3.24 aarch64 guest, git from Alpine, `--mount /host/dir:/work`,
`--no-net`, 1 CPU):

```sh
mkdir /work/b && cd /work/b && git init -q && git config user.email a@b && git config user.name a
git config gc.auto 0            # no gc; git maintenance's own auto repack still runs, detached
i=0; while [ $i -lt 600 ]; do
  echo $i >> f; echo $i > g$((i % 7)); git add -A; git commit -qm c$i || { echo "fail at $i"; break; }
  i=$((i + 1))
done
git fsck --full
```

| Variant | Result |
|---|---|
| `/work` (9p), housekeeping detached (`gc.auto 20` or `0`) | fails at commit 439–456, three runs out of three; leftover `tmp_pack_*` and `bitmap-ref-tips_*` files |
| `/work` (9p), `gc.autoDetach false`, `gc.auto 20` | 600 commits, `fsck` clean |
| overlay root `/tmp`, detached | 300 commits clean (one run); the storage investigation saw corruption on the root too in the browser |
| `/work`, detached repack killed with SIGKILL every third commit | 300 commits clean |

What it is not (checked): clock or mtime skew between guest and host (file times on `/work`
match the guest clock); inode or directory aliasing on 9p (3000 files and two 256-directory
fan-outs, no duplicate inode numbers, every file reads back its own content).

Suspects, not verified: the detached child is daemonized (fork, `setsid`, parent exits) and
repacks while the next `git commit` runs. It writes a new pack, renames it into place,
deletes the old packs and loose objects (`repack -d`, `prune-packed`) while the other
process has those packs open and mmapped. A difference to Linux in how the 9p server (or the
guest's 9p client with `cache=0x3`) handles unlink or rename of a file another process still
has open or mapped, or in the ordering of rename and unlink between two processes, would match:
it only shows when two git processes overlap. The leftover temporary files also suggest that
detached children do not always finish.
