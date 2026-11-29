## Why

Today the `katalog` CLI clones wherever the shell happens to be:

```
$ cd ~/Downloads
$ katalog setup bob/go-practice          # clones into ~/Downloads/go-practice
$ cd go-practice
$ katalog start katalog/go-worker-pool   # clones into ~/Downloads/go-practice/attempts/go-worker-pool-1
$ katalog kata create http-retry         # clones into whatever directory you are in
```

Three problems follow from that:

- **Nothing is found again.** A second workspace (`bob/rust-practice`) knows nothing about the first
  one's attempts: `katalog resume go-worker-pool-1` in it clones the same attempt a second time into
  `rust-practice/attempts/`. The generated `AGENTS.md` already says "the learner can resume any attempt
  in any of them", and it does so by duplicating clones.
- **Dev and prod mix on disk.** The owner runs the development instance
  (`https://www.katalog.acmealias.org`) and production (`https://www.ktlg.dev`) on one machine, with the
  same handle on both. A `bob/go-practice` clone in `~/` could belong to either; only its
  `.katalog/workspace.json` tells.
- **The coming guided setup (`guided-setup`) has nowhere to put things.** The owner wants one command
  that ends with a coding agent running inside a ready workspace; for that the CLI must know, without
  asking every time, where workspaces, attempts and katas live.

The owner's request (2026-11-29), for the folder structure:

> remember / recommend / guess basedirs (per instance), default being ~/Documents/ or ~/Katalog/ and
> create the structure inside: `<hostname>/<handle>/<katas>` and `<hostname>/<my handle>/[katas,workspaces]/`

and the decisions on the shaping questions (same day): default base `~/Katalog` with
`~/Documents/Katalog` offered; the host folder drops `www.`; **katas are cloned when they are used in
an attempt**; no migration of the old layout at all.

This change builds the layout, the per-instance memory of the base, and the clone targets that follow
it. The questions themselves come with `guided-setup`; here `katalog setup` picks the guessed base
without asking.

## What Changes

- **A base directory per instance, remembered.** A *base* is the folder under which the CLI keeps
  everything it clones, for example `/home/bob/Katalog`. It is remembered per instance in a new,
  non-secret file `config.json` in the CLI's config directory, next to the existing
  `credentials.json` (which holds tokens and stays as it is):

  ```json
  { "formatVersion": 1,
    "instances": { "https://www.ktlg.dev": { "baseDir": "/home/bob/Katalog" } } }
  ```

  `katalog setup` resolves the base (flag `--base-dir`, `KATALOG_BASE_DIR`, the remembered value for
  this instance, the remembered value of another instance, an existing base found by its marker file,
  else `~/Katalog`), creates it with a marker file `.katalog-base`, and remembers it.

- **A fixed layout under the base**, one folder per instance host and per repository owner, mirroring
  the server's repositories:

  ```
  ~/Katalog/
    .katalog-base
    ktlg.dev/                         instance https://www.ktlg.dev ("www." dropped)
      bob/                            the learner
        workspaces/go-practice/       clone of bob/go-practice
          attempts -> ../../attempts  symlink
          katas    -> ../../katas     symlink
        attempts/go-worker-pool-1/    clone of bob/go-worker-pool-1
        katas/http-retry/             clone of bob/http-retry, a kata Bob writes
      katalog/
        katas/go-worker-pool/         read-only reference of the kata Bob attempts, at v1.0.0
    katalog.acmealias.org/            the development instance, never mixed with production
  ```

- **Clone targets follow the layout** whenever a base is remembered for the instance:
  `katalog setup` clones the workspace into `<base>/<host>/<me>/workspaces/<name>`, `katalog start`
  and `katalog resume` clone the attempt into `<base>/<host>/<me>/attempts/<name>`, `katalog kata
  create` clones into `<base>/<host>/<owner>/katas/<name>`. Without a remembered base everything
  behaves as today. `katalog setup --dir <dir>` still clones exactly there.

- **Workspace links.** In a workspace clone under the base the CLI creates the symlinks `attempts` and
  `katas`, pointing at the learner's shared folders. So the paths the generated `AGENTS.md` and skills
  use (`attempts/go-worker-pool-1/`, `katas/http-retry/`) stay true, and an attempt started from one
  workspace is already present in all of them.

- **Kata reference clones (owner decision 4).** Starting or resuming an attempt also clones the
  attempted kata into `<base>/<host>/<author>/katas/<kata>`, or updates that clone: only the
  attempt's published version tag is fetched and checked out, detached, and git hooks refuse commits
  and pushes there. It is a reference the learner and the agent read and compare against, never a
  place to work. A kata the learner may not read (private) is skipped with a note; the learner's own
  kata is never touched when its folder exists. `katalog status` names the reference's path.

- **Workspace template.** `.gitignore` ignores `/attempts`, `/katas` and `/.katalog/local/`
  (without trailing slash, because git treats a symlink as a file and `attempts/` only matches
  directories); `AGENTS.md` explains the shared folders and the kata reference. Every workspace is
  reported `outdated` once.

- **No migration** (owner decision 5). The old placement (a workspace anywhere, with real
  `attempts/` and `katas/` directories inside) gets no conversion, no documentation and no tests; what
  keeps working keeps working only because the fallback without a base is unchanged code.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli`: new requirements for the client configuration file, the local layout and kata reference
  clones; "Starting attempts", "Resuming attempts", "Kata creation" and "Setup" clone into the layout.
- `workspaces`: "Core template set" changes the `.gitignore` entries and what `AGENTS.md` explains.

## Impact

- **Code**: `backend/internal/cli/` (new `config.go`, `layout.go`, `kataref.go`; `cloneTarget` in
  `cmd_attempt.go`, `cmd_kata_create.go`, `cmd_setup.go`, `runStatus`), `backend/internal/workspaces/core/files/.gitignore.tmpl`
  and `AGENTS.md.tmpl`.
- **Every existing workspace** reports `outdated` once after deploy (core templates changed).
- **No api endpoint, table, migration or environment variable on the server.** New client-side
  variable `KATALOG_BASE_DIR`.
- **Other work in flight:** `cli-self-update` also modifies the workspaces "Core template set"; the
  second of the two to archive rebases its delta onto the other's text. `guided-setup` builds on this
  change and modifies "Setup" again.
