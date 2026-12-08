## Context

Words used below:

- **unkernel**: the JavaScript aarch64 emulator the workbench page runs in the tab. It is
  slow compared with a real machine: every guest instruction is interpreted or
  JIT-translated in the browser, so compilers are the expensive case.
- **layer**: a read-only erofs disk image per toolchain, labelled `kl-<name>`, which
  `/usr/local/sbin/katalog-layers` mounts at `/opt/katalog/<name>` at boot. Programs in
  its `bin/` are linked into `/usr/local/bin`; a `root/` tree inside it is linked into `/`
  file by file (or a whole directory as one link when `/` has nothing there), which is how
  a layer built from Alpine packages puts `/usr/bin/cargo` and `/usr/lib/rustlib/...`
  where those packages expect them.
- **`provides`**: per image in `/vm/index.json`, the kata language and tool names it
  serves. The page attaches the distro plus every layer whose `provides` meets a name in
  the kata's `languages` or `tools`.
- **relay**: the Katalog service the emulated machine's network goes through
  (`backend/cmd/relay`); it opens TCP connections only to an allowlist of host names.

What the katas need, read from the dev database (`kata_versions.manifest`) and the kata
repositories in `development/data/git/`:

- **Rust** (`ws-smoke/rust-error-handling`, `star-a/rust-ownership-picklist`,
  `oauthsmoke/rust-iterators-streaming`): a `Cargo.toml` with `edition = "2021"` and **no
  dependencies**, one `src/lib.rs` or `src/main.rs`. Tools: `cargo`. The learner runs
  `cargo test` / `cargo run`; the objectives are reviewer-judged ("no unwrap remains"),
  there are no automated check commands. The four `e2e-*` "rust" katas are test fixtures
  whose files are actually Go.
- **SQL** (`star-b/sql-window-functions`, `ws-smoke/sql-indexes-explain`): `schema.sql`,
  `queries.sql` / `query.sql`, tool `postgresql`. The second asks for
  `EXPLAIN ANALYZE` before and after an index, so a real PostgreSQL server is needed;
  SQLite cannot show a PostgreSQL plan.
- **Kotlin** (`gitbob/kotlin-null-safety`): a single `src/main/kotlin/Courier.kt`, tool
  `gradle`, but **no** `build.gradle.kts`, `settings.gradle.kts` or `pom.xml` in the
  repository. The file compiles with `kotlinc` alone.

## Goals / Non-Goals

**Goals:**
- Every Rust, SQL and Kotlin kata in the dev database opens in the browser with the tools
  its README assumes, and works offline once the layers are cached.
- One command for a PostgreSQL server, explained to the learner.
- The page learns that kotlin needs java without hard-coding it.

**Non-Goals:**
- Gradle. No kata ships a Gradle build, and Gradle under emulation is the slowest thing
  we could add (see Decision 4).
- A pre-filled crate cache: no kata has dependencies (Decision 1).
- Changing the frontend; it is told about `requires` and changes on its own.

## Decisions

### 1. Rust from Alpine's packages, not rustup

The layer is built like the python layer: `apk --root <copy of the base> --arch aarch64
add rust cargo rustfmt rust-clippy`, then only the files that were not in the base are kept,
under `root/`. This step is now a script of its own, `vm/apk-layer.sh`, shared by the rust
and sql stages. It refuses packages with install scripts (they are not run in a
cross-architecture install) unless the caller names them and replaces what they do.

- *Rejected: rustup with the minimal profile.* rustup downloads the official
  `aarch64-unknown-linux-musl` toolchain. It is pinned by version but not by hash in any
  file we control, adds a second package source next to Alpine, and the official musl
  toolchain is statically linked against its own copy of LLVM, which makes it larger than
  Alpine's (which shares the base's libLLVM and libstdc++). Alpine's rust 1.96.1 is current.
- *Dropped: gcc's LTO compiler* (`lto1`, `lto-dump`, 70 MB unpacked). Rust's link-time
  optimisation happens in rustc's own LLVM; gcc only needs `lto1` for C objects compiled
  with `-flto`.
- *Rejected: no gcc.* Rust links through `cc`; Alpine's `rust` package depends on gcc
  and musl-dev for exactly that reason. They are most of the layer's size, but without a
  linker `cargo test` cannot produce a binary.
- *Kept: rustfmt and clippy.* Together a few MiB; katas about idiomatic Rust ask for them.
- *Rejected: a vendored crate cache.* None of the three katas has a `[dependencies]`
  entry. When one does, the relay now lets cargo reach crates.io (Decision 5); a cache can
  be added the way the java layer warms Maven's repository, once there is something to
  warm.

### 2. SQL: PostgreSQL 18 and SQLite, plus `katalog-pg`

Both PostgreSQL katas declare `postgresql`; one depends on PostgreSQL's planner output. The
layer carries Alpine's `postgresql18` and `postgresql18-client`, and `sqlite` because it
costs about 2 MiB and is the natural engine for beginner SQL katas written later.

Alpine places PostgreSQL's programs in `/usr/libexec/postgresql18/` and links them into
`/usr/bin` from the `postgresql-common` install trigger (`pg_versions set-default`). The
trigger cannot run in the cross-architecture install, so the stage creates those links in
the layer itself (`/usr/bin/psql -> ../libexec/postgresql18/psql`, and `pg_ctl`, `initdb`,
`createdb`, `pg_dump`, ...). The other skipped scripts only print notices or create the
`postgres` system account, which is not needed: the learner runs the server as `user`.

Starting PostgreSQL by hand needs `initdb`, a config, a socket directory and `pg_ctl`,
which is not what an SQL kata is about. `katalog-pg` does it in one command:

```
$ katalog-pg
katalog-pg: creating a database cluster in /home/user/.local/share/katalog-pg (once)
katalog-pg: running; connect with: psql   (log: /home/user/.local/share/katalog-pg/server.log)
$ psql -f schema.sql
$ katalog-pg stop | status | reset
```

- The cluster lives in the home, which is on the data disk, so tables survive a reload of
  the tab. `reset` deletes it.
- The learner is the superuser (`initdb -U user --auth=trust`) and a database named
  `user` exists, so `psql` needs no arguments.
- Unix socket only, in `/run/postgresql` (psql's built-in default, created with the
  passwordless `sudo` the guest contract already grants); no TCP port.
- `fsync`, `synchronous_commit` and `full_page_writes` are off and `shared_buffers` is
  32 MB: this is a throwaway exercise database on an emulated disk, and the fsyncs
  are what make PostgreSQL slow there. The help text says so.
- *Rejected: starting PostgreSQL at boot.* It would cost every SQL learner boot time and
  memory before they need it, and a service would not know whose home to use.
- *Rejected: PostgreSQL 17.* 18 is Alpine v3.24's newest; katas written now target it.

### 3. Kotlin: the compiler zip, and `requires`

The layer is JetBrains' `kotlin-compiler-2.5.0.zip` (pinned by SHA-256 in `vm/pins.sh`),
unpacked at `/opt/katalog/kotlin/kotlinc`. `bin/kotlinc` (also reached as `kotlin` and
`kotlinc-jvm`) runs JetBrains' script of that name with `JAVA_OPTS` set, when unset, to the
flags the java layer's `mvn` uses: only the C1 JIT compiler, one compiler thread, the serial
garbage collector (`-XX:TieredStopAtLevel=1 -XX:CICompilerCount=1 -XX:+UseSerialGC`). That
halves the compile time (Measurements). It contains no JVM: `kotlinc` is a shell script that runs `java`, and
the java layer (Temurin JDK 25) provides that.

The dependency is stated in the index instead of in the page's code:

```json
{"name":"kotlin","role":"layer","label":"kl-kotlin", ...,
 "provides":["kotlin","kotlinc"],"requires":["java"]}
```

- `requires` is optional and absent on images without dependencies. Its values are image
  names of the same index. The page attaches each required image too (one level is enough
  today; it may resolve transitively).
- In the build it is a third column of `vm/provides`: `kotlin  kotlin,kotlinc  requires=java`.
- *Rejected: copying the JDK into the kotlin layer.* 127 MiB downloaded twice by a learner
  who also opens a Java kata, and two JDKs to keep in step.
- *Rejected: listing `kotlin` in the java layer's `provides` and putting kotlinc into the
  java layer.* Every Java learner would download the Kotlin compiler.
- *Rejected: adding `java` to the kotlin kata's tools.* It fixes one kata, not the next
  one, and authors should not need to know how the images are cut.

### 4. No Gradle

The only Kotlin kata names `gradle` as a tool but ships no Gradle build. Gradle's own
start-up (a daemon JVM, the Kotlin DSL compiler for `build.gradle.kts`, plugin
resolution from `plugins.gradle.org`) costs on a real machine what Maven's ~20 s fixed
cost under emulation costs here, multiplied: we measured Maven at ~50 s for a
one-test-class project in the browser. A Gradle Kotlin build would be several minutes.
`kotlinc Courier.kt -include-runtime -d courier.jar && java -jar courier.jar` does the job
the kata asks for. So `gradle` is not in any `provides`, which also means a kata that only
lists `gradle` among its tools does not pull in a layer by that name. If a Gradle kata
appears, the options are a pre-warmed Gradle distribution and cache in this layer, or
(cheaper) the Kotlin Maven plugin in the java layer's warmed repository; Maven Central is
already allowlisted. `services.gradle.org` and `plugins.gradle.org` stay off the relay
allowlist until then.

### 5. crates.io on the relay allowlist

cargo's default registry needs three hosts: `index.crates.io` (the sparse index, one small
file per crate), `static.crates.io` (the `.crate` archives) and `crates.io` (the API, used
by `cargo search`, `cargo publish` and login). They are added to `DefaultEgress` in
`backend/internal/relay/policy.go`, next to PyPI, Maven Central and npm, for the same
reason: read-only public package downloads that a kata's README tells the learner to do.
`crates.io` alone would not do: subdomains need their own entries, and `*.crates.io` would
also admit any future subdomain.

## Measurements

Measured with unkernel's CLI on Node 26 (x86-64 laptop, one CPU, no network), the same
setup as `vm/test.sh`; the browser is slower by roughly the factor the spike measured. The
kata repositories are the dev database's, copied to `/work`; their starter code has no tests
yet, so `vm/test.sh` also runs a sample crate with two tests (`vm/layers/rust/sample`).

| Step | Time |
|---|---|
| `cargo test`, sample crate with two tests, first build / again | 10.7 s / 0.7 s |
| `cargo test` on the three Rust katas, first build / again | 3–6 s / 0–1 s |
| `cargo clippy` on a kata | 2–3 s |
| `katalog-pg`, first time (initdb + start) / later starts | 8 s / under 1 s |
| `psql -f schema.sql`, insert 20 000 rows, the window-function query | under 1 s each |
| 100 000 shipments + `ANALYZE`; `EXPLAIN ANALYZE` before / after the partial index | 6 s; 148 ms / 0.6 ms query time |
| `kotlinc Courier.kt` (the kotlin kata), with `-include-runtime` into a jar | 66 s, 70 s |
| same, JetBrains' default JVM flags | 118–131 s |
| `java -jar courier.jar` | 1 s |

Nothing exceeds the 3-minute budget. Kotlin is the slow one: `kotlinc -version` alone takes
about 42 s, so the time is the JVM loading and verifying the 60 MB compiler, not compiling
the kata. Tried and rejected for it:

- *A CDS archive* (Class Data Sharing: the JVM maps classes it loaded earlier from a file
  instead of parsing them again). `kotlinc` loads the compiler through JetBrains'
  Preloader, its own class loader, whose classes CDS cannot archive (as with Maven, see the
  java layer). Calling the compiler class directly on the classpath works (65 s without an
  archive) but the auto-created archive failed to dump, and a build-time archive would have
  to be generated under arm64 emulation against the exact JDK of the java layer: a lot of
  coupling for at most ~20 s.
- *Bypassing the Preloader* by default: 65 s instead of 70 s, not worth departing from
  JetBrains' launcher.

If Kotlin katas become common, the next step is the Kotlin daemon or a long-running
compile server kept warm in the tab, not more JVM flags.

One defect found on the way: the first rust layer produced binaries that crashed when a
thread exited (every `cargo test`, which runs tests in threads). musl-dev's
`/usr/lib/libc.so` is a relative link, `../../lib/ld-musl-aarch64.so.1`; inside the layer it
resolved below `/opt/katalog/rust/root/lib/`, where the base's file is not, so `ld` fell
back to `libc.a` and linked a second, static C library into a dynamic program.
`vm/apk-layer.sh` now turns relative links whose target is not in the layer into absolute
ones. The same binary had crashed under QEMU too, which pointed away from the emulator.

## Risks / Trade-offs

- **Sizes** (compressed erofs, as served; unpacked in brackets): rust 216 MiB (481), sql
  17 MiB (33), kotlin 86 MiB (95) plus the java layer's 127 MiB if not already there. Rust's
  size is mostly LLVM (168 MiB unpacked, shared by rustc) and gcc (75 MiB), which Rust needs
  to link. unkernel fetches 256 KiB chunks on demand, so a session downloads what it reads,
  not the whole image.
- **Compile times under emulation** are the real cost; see Measurements. Rust and SQL are
  quick; Kotlin takes over a minute per compile, within the 3-minute budget but noticeable.
- **`requires` before the frontend reads it**: until it does, a kotlin kata gets the
  kotlin layer without the JDK and `kotlinc` fails with "java: not found". Harmless to
  other katas; the frontend change is small.
- **fsync off in `katalog-pg`**: a tab closed mid-write can leave a damaged cluster;
  `katalog-pg reset` recovers. Acceptable for exercises, and said in `katalog-pg --help`.
