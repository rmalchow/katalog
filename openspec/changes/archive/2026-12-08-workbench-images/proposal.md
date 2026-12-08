## Why

The browser workbench boots Linux in the learner's tab, but Linux alone is not enough: the learner needs `git`, the
kata's toolchain (Go for the first katas), their coding agent (Claude Code) and the `katalog` CLI, without
installing anything. These come as **platform-supplied VM images**: read-only disk images in the **erofs** format
(a compressed read-only Linux file system, the format unkernel reads lazily over HTTP with Range requests, so a
200 MB image costs only the blocks the guest actually touches).

The spike booted unkernel's stock Alpine image plus a hand-made data disk. Nothing in the repository builds,
versions, tests or serves images, and nothing says what the page may rely on inside them (where the checkout is
mounted, where the agent's login lives, which commands exist). Without that contract the page (change
`workbench-machine`) and the image would be built against each other's guesses.

## What Changes

- `vm/` (already started by the image engineer): `vm/build.sh` builds, reproducibly from pins in `vm/pins.sh`:
  - **base** (`katalog-base-<version>.erofs`, label `kwroot`): unkernel's Alpine userland plus `git`, `curl`,
    `ca-certificates`, `bash`, `less`, a terminal editor, Claude Code (native linux-arm64 musl build) and the
    `katalog` CLI cross-compiled for linux/arm64 from the same source;
  - **layers**, one per toolchain (`katalog-go-<version>.erofs`, label `kl-go`, with a pre-warmed Go build cache;
    `katalog-node-…`, label `kl-node`), mounted at `/opt/katalog/<name>` with their programs on `PATH`;
  - `index.json` listing every image with role, file, size, unpacked size and SHA-256.
- The **guest contract** the page relies on: user `user` (uid 1000) with passwordless `sudo`; `/work` is the page's
  mount (the checkouts); `/home/user` lives on the attached data disk and is the only thing that persists; Go's
  first build of a small module takes seconds, not minutes; `vm/test.sh` checks all of it by booting the images
  under unkernel in Node.
- **Serving**: `https://www.<domain>/vm/index.json` (always revalidated) and `https://www.<domain>/vm/<file>`
  (immutable, Range requests). Development: a static `vm` service serving `vm/out/latest` and the previous build.
  Production: an image `katalog-vm` built by `deployment/build.sh` and run in the production stack.
- CI builds the images on the default branch and publishes `katalog-vm` with the other images.

## Capabilities

### New Capabilities
- `workbench-images`: the VM images, their index, their guest contract and how they are served.

### Modified Capabilities
- `deployment`: the production images include `katalog-vm`; the production stack serves `/vm/`.

## Impact

- `vm/` (build, pins, Dockerfile, pack, tests, base rootfs files, layers), `.gitignore` (`vm/out/`).
- `development/docker-compose.yml` (service `vm`, nginx, read-only mount of `vm/out/`), `development/dev`
  (`dev vm-build`, `dev vm-test`), `docs/development.md`.
- `deployment/build.sh`, `deployment/docker-compose.yml`, `deployment/traefik-katalog.example.yml`, CI
  configuration.
- Build needs docker with BuildKit; the warmed Go cache needs QEMU user emulation for arm64 (`WARM=0` builds without).
- Licences: the images redistribute GPL-2.0 and other open-source software; `index.json` names the sources and
  the page's legal page links them (task in `workbench-machine`).
