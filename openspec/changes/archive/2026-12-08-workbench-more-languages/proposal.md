## Why

The in-browser workbench boots a small aarch64 Linux machine in the learner's tab (under
unkernel, a JavaScript emulator) and attaches one *layer* per toolchain: a read-only disk
image such as `katalog-go-<version>.erofs`, mounted at `/opt/katalog/go`, whose programs
appear on `PATH`. The page decides which layers to attach from the kata's manifest: each
image in `/vm/index.json` carries a `provides` list (for example the python layer's
`["python","python3","pip","pytest","venv"]`), and a kata declaring
`languages: [python]` gets every layer whose `provides` contains `python`.

Today there are layers for Go, Node, Python and Java. The dev database also holds katas
that no layer serves, so the page cannot open them in the browser:

| kata | languages | tools |
|---|---|---|
| `ws-smoke/rust-error-handling`, `star-a/rust-ownership-picklist`, `oauthsmoke/rust-iterators-streaming` (and four `e2e-*` test katas) | `rust` | `cargo` |
| `star-b/sql-window-functions`, `ws-smoke/sql-indexes-explain` | `sql` | `postgresql` |
| `gitbob/kotlin-null-safety` | `kotlin` | `gradle` |

The owner asked for Rust, SQL and Kotlin katas to run in the browser too.

## What Changes

- **A `rust` layer**: Alpine's Rust 1.96 toolchain for aarch64 musl: `rustc`, `cargo`,
  `rustfmt`, `cargo clippy`, and gcc as the linker. `provides`:
  `rust, cargo, rustc, rustfmt, clippy`.
- **A `sql` layer**: PostgreSQL 18 (server and `psql`) and SQLite 3, plus a helper
  `katalog-pg` that starts a throwaway PostgreSQL server in the learner's home with one
  command, after which plain `psql` connects. `provides`:
  `sql, postgresql, postgres, psql, sqlite, sqlite3`.
- **A `kotlin` layer**: JetBrains' Kotlin 2.5 compiler (`kotlinc`, `kotlin`). It is a JVM
  program and uses the java layer's JDK, so its index entry says so in a new optional
  field: `"requires": ["java"]`. The page attaches required layers along with the layer
  that names them. `provides`: `kotlin, kotlinc`.
- **`index.json` gains an optional `requires`** per image: names of other images in the
  same index that this one cannot work without.
- **Relay allowlist**: the default egress list gains crates.io's three hosts
  (`crates.io`, `index.crates.io`, `static.crates.io`) so `cargo add` / `cargo build`
  can fetch crates, as pip, Maven and npm already can.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `workbench-images`: three more layers, the optional `requires` field, and `katalog-pg`
  in the guest contract.
- `workbench-relay`: crates.io in the default egress allowlist.

## Impact

- `vm/`: `Dockerfile` (stages `rust-layer`, `sql-layer`, `kotlin-layer`), new
  `vm/apk-layer.sh` (the "install Alpine packages onto a copy of the base and keep only
  the new files" step, so far inlined in the python stage), `pack.sh` and `provides`
  (the `requires=` column), `pins.sh` (Kotlin), `layers/{rust,sql,kotlin}/`, `test.sh`,
  `test-guest.sh`, `README.md`.
- `backend/internal/relay/policy.go` (default allowlist), `deployment/README.md`.
- Frontend: reads `requires` (a separate change by the frontend developer; until then a
  kotlin kata also needs `java` among its languages or tools to get the JDK).
- Downloads: a learner opening a Rust kata fetches the rust layer once (see sizes in
  `design.md`); nothing changes for other katas.
