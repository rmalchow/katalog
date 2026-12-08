# workbench-images Specification

## Purpose
TBD - created by archiving change workbench-images. Update Purpose after archive.
## Requirements
### Requirement: Image build
`vm/build.sh` SHALL build, from pinned inputs with checksums, one distro image labelled `kwroot` and one layer image per toolchain labelled `kl-<name>`, as erofs files named `katalog-<name>-<version>.erofs`, and an `index.json` of format 1 naming the build's version, the unkernel version it was built for, and per image its name, role (`distro` or `layer`), label, file, size, unpacked size, SHA-256, `provides` (the kata language and tool names, lower case as katas declare them, that the image serves) and optionally `requires` (names of other layers of the same index the image cannot work without), with exactly one distro. Building the same inputs SHALL give the same bytes. The distro SHALL contain `git`, `curl`, `bash`, a terminal editor, Claude Code and the `katalog` CLI built for linux/arm64 from the same source; the `go` layer SHALL contain the Go toolchain and `gopls`; the `node` layer Node.js and npm; the `python` layer Python 3 with `pip`, `venv` and `pytest`; the `java` layer a JDK and Maven with a local repository sufficient to run a Maven/JUnit kata's tests offline; the `rust` layer `rustc`, `cargo`, `rustfmt` and `clippy` with a linker; the `sql` layer a PostgreSQL server and client and SQLite; the `kotlin` layer the Kotlin compiler, requiring the `java` layer.

#### Scenario: Index of a build
- **WHEN** `vm/build.sh` finishes
- **THEN** `vm/out/latest/index.json` lists `base` as `distro` and `go` as `layer`, each file's SHA-256 matches its entry, and the `python` layer's `provides` contains `python`

#### Scenario: Required layer
- **WHEN** `vm/build.sh` finishes
- **THEN** the `kotlin` entry of `index.json` has `requires` `["java"]` and entries without dependencies have no `requires`

#### Scenario: Unkernel pin mismatch
- **WHEN** `vm/pins.sh` names another unkernel version than `frontend/package.json`
- **THEN** `vm/test.sh` fails naming both versions

### Requirement: Guest contract
Booted under unkernel with a data disk and a mount at `/work`, the images SHALL provide an account `user` with uid 1000 and passwordless `sudo`, SHALL mount each attached layer at `/opt/katalog/<name>` with its programs on `PATH`, SHALL treat `/work` and the directories below it as safe for git, and SHALL start a local PostgreSQL server reachable by `psql` without arguments when `katalog-pg` is run with the `sql` layer attached, SHALL keep `/home/user` on the data disk as the only state that persists across boots; without a data disk `/home/user` SHALL live in memory. With the `go` layer attached, `go test ./...` of `examples/katas/go-worker-pool` SHALL finish within 30 seconds of a cold boot. `vm/test.sh` SHALL check this contract by booting the built images under unkernel.

#### Scenario: Home persists, root does not
- **WHEN** a boot writes `/home/user/.claude/x` and `/usr/local/bin/y` and the machine boots again with the same data disk
- **THEN** `/home/user/.claude/x` exists and `/usr/local/bin/y` does not

#### Scenario: Warm Go cache
- **WHEN** the images boot with the `go` layer and run `go test ./...` in a copy of `examples/katas/go-worker-pool` under `/work`
- **THEN** the tests pass within 30 seconds

#### Scenario: Tools present
- **WHEN** the images boot with every layer
- **THEN** `git --version`, `claude --version`, `katalog version`, `go version` and `node --version` each exit 0 as `user`

#### Scenario: Throwaway PostgreSQL
- **WHEN** the images boot with the `sql` layer and `user` runs `katalog-pg` and then `psql -c 'select 1'`
- **THEN** both exit 0

### Requirement: Image serving
The instance SHALL serve the current build's `index.json` at `/vm/index.json` with `Cache-Control: no-cache`, and the files of the current and the previous build at `/vm/<file>` with Range support, an `ETag` and `Cache-Control: public, max-age=31536000, immutable`, on the site's own host. Other paths below `/vm/` SHALL be answered with 404.

#### Scenario: Range request
- **WHEN** the page requests bytes 0–1023 of `/vm/katalog-base-<version>.erofs`
- **THEN** it receives status 206 with those 1024 bytes

#### Scenario: Previous build still served
- **WHEN** a new build is deployed while a tab reads the previous build's go layer
- **THEN** the previous build's files are still answered with 200 or 206

