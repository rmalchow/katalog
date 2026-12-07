## Context

unkernel boots in three parts. The **kernel** (`unkernel.wasm`, 12 MB, shipped in the npm package) carries a tiny
base system. It then mounts a **distro image**, an erofs or ext4 file system labelled `kwroot`, read-only under an
in-memory overlay as the root, and runs its init. Further **disks** appear as `/dev/wda`, `/dev/wdb`, …; one
labelled `kwdata` (the *data disk*, kept in the browser's IndexedDB or OPFS) is mounted at `/data`. Host
**mounts** (file systems served from JavaScript over 9p on vsock) appear wherever the page asks, here `/work`.

The image engineer started `vm/` in parallel with this change (base + layers, `index.json`, `katalog-layers` init
script, `vm/test.sh`). This change adopts that shape and fixes the contract around it.

How a boot uses the images, for `bob` opening `go-practice` (version strings shortened):

```
page fetches /vm/index.json
  {"format":1,"version":"20261207-c96060b","unkernel":"0.3.0-261202-b033dc7","images":[
    {"name":"base","role":"distro","label":"kwroot","file":"katalog-base-20261207-c96060b.erofs","size":98566144,…},
    {"name":"go","role":"layer","label":"kl-go","file":"katalog-go-20261207-c96060b.erofs","size":81264640,…},
    {"name":"node","role":"layer","label":"kl-node",…}]}
createKernel({
  distro: "/vm/katalog-base-….erofs",                          → / (read-only, changes in memory)
  disks:  [ {kind:"data", template:"bundled", backend:"opfs",
             name:"katalog-0193…-claude-code"},               → /dev/wda, label kwdata → /data → /home/user
            {kind:"http", url:"/vm/katalog-go-….erofs", readOnly:true},   → /dev/wdb, kl-go → /opt/katalog/go
            {kind:"http", url:"/vm/katalog-node-….erofs", readOnly:true} ],
  mounts: { "/work": <MemoryFs of the page> } })                 → /work
```

## Goals / Non-Goals

**Goals:** one reproducible build; a written guest contract with an automated test; images served with Range
support and correct caching in development and production; a first `go test` of a kata in seconds.

**Non-Goals:** choosing layers per kata (the kata manifest's machine block is deferred; the page attaches every
layer in the index); Debian, Docker or k3s images; agents other than Claude Code.

## Decisions

### Decision 1: Base plus layers, not one image per toolchain

Adopted from the image engineer. Each toolchain is its own erofs disk, mounted by `katalog-layers` (run from
`/etc/inittab` before the terminal server) at `/opt/katalog/<name>`, its `bin/` linked into `/usr/local/bin`.
Rejected: one image per toolchain combination (`alpine-go`, `alpine-go-node`, …) multiplies downloads and caches as
toolchains are added. Since disks are read lazily, attaching an unused layer costs nothing but a header read.

### Decision 2: Only the learner's home persists

The data disk is per (Katalog user, agent) (change `workbench-machine`). On it the image keeps **`/home/user`**
(Claude Code's `~/.claude/` and `~/.claude.json`, shell history, `~/.config/katalog/config.json` with the
remembered setup answers, Go's module cache under `~/go`) and the layers' cache upper directories
(`/data/katalog/layers/`). Everything else of the root starts from the image at every boot.

Worked example of why: unkernel's default (`/usr/lib/kw-distro` naming the distro) keeps all root changes in
`/data/distros/katalog/`. After an image update that moved `claude` from `/usr/local/bin` to a layer, the old
overlay would still hold a stale `/usr/local/bin/claude` link, and `apk`'s database in the overlay would describe
packages the new base no longer has. So the image does **not** name a `kw-distro`; its init bind-mounts
`/data/home/user` onto `/home/user` (creating it from `/etc/skel`, owned by uid 1000, on first use) when `/data` is
mounted, and otherwise leaves `/home/user` in memory. Rejected: one data disk per image version (the agent login
would be lost at every image update), persisting the whole root (above).

### Decision 3: The guest contract

| The page relies on | Detail |
| --- | --- |
| account `user`, uid 1000, `sudo` without password | programs started by the page run as `user` |
| `/work` | page mount; `git` treats it as safe (`/etc/gitconfig` `safe.directory`) |
| default ignores | `/etc/gitconfig` `core.excludesFile = /etc/katalog/gitignore`: build output and dependency folders of the images' toolchains (`target/`, `__pycache__/`, `*.py[cod]`, `.pytest_cache/`, `.venv/`, `venv/`, `node_modules/`, `*.class`, `.gradle/`, Go's `*.test`/`*.prof`) are never committed, even in a kata without a `.gitignore` (UAT round 2: Commit & push took `target/` and `__pycache__/`). Not `build/`: a kata's own folder may have that name, and an ignored folder never even shows in the commit dialog. A repository's own `.gitignore` adds to it; `git add -f` still works |
| `/home/user` | persistent as above; `HOME=/home/user` |
| on `PATH` | `git`, `curl`, `bash`, `vi`/`nano`, `claude`, `katalog`, `go`, `gofmt`, `gopls`, `node`, `npm`, `xdg-open` is **not** in the image (the page provides it as a host command, `/run/kw/bin` comes first) |
| `katalog-diagnostics` | prints image version, mounted layers, disk use; for bug reports |
| `/etc/katalog-image`, `/opt/katalog/<name>/.katalog-layer` | `name=`, `version=` lines |
| Go | `GOCACHE` on the warmed cache; `GOTOOLCHAIN=local`; `go test ./...` of `examples/katas/go-worker-pool` under 30 s on a cold boot with a warm layer |
| Claude Code | starts with `claude`; prints its sign-in URL on a line of its own when it cannot open a browser (Claude Code's own behaviour; the test only checks that `claude --version` runs) |
| Environment | images set nothing Katalog-specific; the page passes `KATALOG_*` per session (change `workbench-machine`) |

### Decision 4: Index format

`index.json` with `format` 1, `version`, `unkernel` (the npm version the images were built for; the page refuses
a mismatch with a clear message rather than a kernel panic), and `images[]` each with `name`, `role` (`distro` or
`layer`), `label`, `file`, `size`, `unpacked`, `sha256`, `provides`. Exactly one `distro`. The page shows `size` in its consent
step (ux.html § 2) and the boot steps.

`provides` lists the names a kata may use in its katalog.yaml `languages` or `tools`, lower case, as the katas write them.
The page attaches every layer whose list shares a name with the kata's. Take a Python kata: its manifest says
`languages: [python]`, the `python` layer provides
`["python","python3","pip","pytest","venv"]`, so that layer is attached and go, node and java are not. The lists live in
`vm/provides`. We rejected a hard-coded language→layer table in the page: it would go stale every time a layer is added
or a kata spells a language another way (`golang`, `nodejs`). A kata survey (2026-12, the production export plus the
dev database) found go, java, python, typescript as the languages that matter; hence the python and java layers. Not
covered: hcl/terraform (the AWS provider alone is ~600 MB), yaml/kubernetes (needs docker and k3d), and rust, sql,
kotlin (a handful of test katas each). Rejected: an api endpoint for the index (the proposal's first idea): the
images are static files and their index belongs next to them.

### Decision 5: Serving

Same origin, path `/vm/`, so no CORS and no cross-origin isolation concerns.

| Path | Cache-Control | Notes |
| --- | --- | --- |
| `/vm/index.json` | `no-cache` | the current version's index |
| `/vm/katalog-*-<version>.erofs` | `public, max-age=31536000, immutable` | Range requests, `ETag`, `Accept-Ranges: bytes` |

The served directory holds the current and the previous build's files, so a tab that loaded the previous index
keeps reading its disks after a deploy. Development: service `vm` (`nginx:alpine`) mounting `vm/out/` read-only and
serving `latest` plus the version before it (a small entrypoint script links both into its root), routed by
Traefik for `PathPrefix(/vm/)` on the www hosts. Production: image `katalog-vm` (`nginx:alpine` plus the files),
built by `deployment/build.sh` through `vm/build.sh`, route `/vm/`. Rejected: putting the images into the web
image (every frontend deploy would ship 200 MB); a CDN bucket (an outside dependency the slice does not need; the
`/vm/` path keeps that option open).

### Decision 6: Pins move together

`UNKERNEL_VERSION` in `vm/pins.sh` and the `unkernel` version in `frontend/package.json` are one pin: the image's
init contract is the package's. `vm/test.sh` fails when they differ.

## Risks / Trade-offs

- [CI runners without QEMU binfmt cannot warm the Go cache] → `WARM=0` build still works; the job fails loudly
  rather than publish a cold image silently, unless `ALLOW_COLD=1` is set, and the page then shows the
  "first build takes minutes" note (ux.html § 3).
- [Claude Code's native build changes its install layout] → pinned version and SHA-256; bumping is a reviewed change.
- [Image size] → reported by `vm/build.sh` and in `index.json`; base + go about 180 MB compressed.

## Migration Plan

New files and services only.

## Open Questions

None blocking. Which layers a kata needs (manifest machine block) is deferred.
