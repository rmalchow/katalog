All paths are relative to the repository root. Read `design.md` first (Decisions 1–6). The image engineer's work
in `vm/` is the starting point; finish and align it with the contract. Each group ends with `vm/test.sh` green
(and `development/dev check` for the stack groups).

**Archive after `workbench-relay`:** the MODIFIED `Production stack` here already includes that change's relay.

## 1. Build — `vm/`

- [ ] 1.1 `vm/pins.sh`, `vm/Dockerfile`, `vm/pack.sh`: base (`kwroot`), `go` and `node` layers, `index.json` exactly as Decision 4 (format, version, unkernel, images[] fields); reproducible bytes for the same inputs (build twice, compare SHA-256)
- [ ] 1.2 Base: `git`, `curl`, `ca-certificates`, `bash`, `less`, `vi`/`nano`, `sudo` (user `user`, uid 1000, NOPASSWD), Claude Code (pinned native musl build), `katalog` (linux/arm64, `-X …cli.version=<VERSION>`), `katalog-diagnostics`, `/etc/gitconfig` with `safe.directory` for `/work` and below
- [ ] 1.3 Home persistence of Decision 2: no `/usr/lib/kw-distro`; an init step (before the terminal server) bind-mounts `/data/home/user` onto `/home/user` when `/data` is mounted, creating it from `/etc/skel` with uid 1000 on first use; verify that unkernel's base mounts a `kwdata` disk at `/data` without `kw-distro`, and if it does not, mount it in the same init step
- [ ] 1.4 Go layer: toolchain, `gopls`, warmed `GOCACHE` overlay via `katalog-layers`, `GOTOOLCHAIN=local` in the `go` wrapper; node layer as built
- [ ] 1.5 `vm/README.md`: layout, contract table of Decision 3, how to build, test and bump pins

## 2. Contract test — `vm/test.sh`, `vm/test-guest.sh`

- [ ] 2.1 Boot the built images under unkernel in Node (the pinned npm version) with a data disk file and a mount at `/work`; check every scenario of "Guest contract" (tools as `user`, home persists across two boots with the same data disk while a root change does not, layers mounted, `go test ./...` of a copy of `examples/katas/go-worker-pool` under 30 s)
- [ ] 2.2 Fail on an unkernel pin differing from `frontend/package.json`; check `index.json` against the files (size, SHA-256, one distro)

## 3. Serving in development

- [ ] 3.1 `development/docker-compose.yml`: service `vm` (`nginx:alpine`, read-only mount of `vm/out/`, an entrypoint that serves `latest` and the build before it under one root), nginx config of Decision 5 (index `no-cache`, files immutable, ranges, 404 elsewhere), Traefik router `PathPrefix(/vm/)` on the www hosts
- [ ] 3.2 `development/dev`: `vm-build` (runs `vm/build.sh`) and `vm-test` (runs `vm/test.sh`); `docs/development.md`: when to rebuild, QEMU prerequisite, `WARM=0`
- [ ] 3.3 Check on the stack: `curl -sI https://www.katalog.localhost/vm/index.json` shows `no-cache`; `curl -s -r 0-1023 …/katalog-base-<v>.erofs | wc -c` is 1024 with status 206

## 4. Production and CI

- [ ] 4.1 `deployment/build.sh`: build `katalog-vm` (nginx + current build's files, same config as 3.1) tagged like the other images
- [ ] 4.2 `deployment/docker-compose.yml`: service `vm` on `${KATALOG_VM_PORT:-3025}`; `deployment/traefik-katalog.example.yml`: `/vm/`; `deployment/README.md`
- [ ] 4.3 CI: build the VM images where images are published (QEMU binfmt for the warm stage; fail rather than publish a cold go layer unless `ALLOW_COLD=1`); run `vm/test.sh` before publishing
