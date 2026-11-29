## Context

The CLI (`backend/internal/cli`, built as `backend/cmd/katalog`) clones three kinds of repositories
today, each relative to the current directory:

| Command | Clones | Target today (`cmd_*.go`) |
|---|---|---|
| `katalog setup bob/go-practice` | the workspace | `./go-practice` (`runSetup`, `cmd_setup.go`) |
| `katalog start katalog/go-worker-pool` | the attempt `bob/go-worker-pool-1` | `<workspace>/attempts/go-worker-pool-1`, else `./go-worker-pool-1` (`cloneTarget`, `cmd_attempt.go`) |
| `katalog resume go-worker-pool-1` | the same attempt | same as `start` |
| `katalog kata create http-retry` | the new kata `bob/http-retry` | `./http-retry` (`cmd_kata_create.go`) |

The *workspace* (a server-generated repository holding `AGENTS.md`, skills and the coding agent's
config, see `backend/internal/workspaces/core/`) finds its instance through `.katalog/workspace.json`
(`findWorkspace` in `instance.go`). Its `.gitignore` ignores `/attempts/` and `/katas/` so attempts and
katas can live inside it as repositories of their own.

On the server, repository names are unique **per owner across all kinds**
(`openspec/specs/git-hosting/spec.md`): `bob/go-practice` (workspace), `bob/go-worker-pool-1`
(attempt) and `bob/http-retry` (kata) can never collide. An *attempt* is created by the api as a new
repository of the learner whose `main` points at the kata version's commit with that commit's history
(`openspec/specs/attempts/spec.md`), so the attempt already contains the kata's files, including the
teacher instructions (`TEACHER.md`, named by `instructions.teacher` in `katalog.yaml`).

The CLI keeps its state in the *config directory*: `$KATALOG_CONFIG_DIR`, else
`os.UserConfigDir()/katalog` (`~/.config/katalog` on Linux, `~/Library/Application Support/katalog`
on macOS). Today that directory holds only `credentials.json` (tokens, mode 0600, keyed by instance
URL) and its lock file.

## Goals / Non-Goals

**Goals**

- One place per machine where everything Katalog clones lives, found again by every command and
  every workspace, separated by instance and by owner.
- The base remembered per instance, so a second run, a second workspace or a second instance needs no
  answer.
- A read-only copy of each kata the learner attempts, at the attempted version (owner decision 4).

**Non-Goals**

- Asking the learner anything: `guided-setup` adds the questions. Here `setup` takes the guessed base.
- Moving existing clones (owner decision 5: no migration, no documentation of one).
- Changing the server. The layout is purely local.

## Worked example: Bob's first day, then his second workspace

Bob runs `katalog setup bob/go-practice --instance https://www.ktlg.dev` on a fresh Linux machine.
Nothing is remembered, no `~/Katalog/.katalog-base` exists, so the base is the default `~/Katalog`:

```
Logged in to https://www.ktlg.dev as bob.
git already uses katalog for https://www.ktlg.dev.
Base folder: /home/bob/Katalog (remembered for https://www.ktlg.dev).
Cloned bob/go-practice into /home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice.
Linked attempts and katas in the workspace.
```

`~/.config/katalog/config.json` now reads:

```json
{
  "formatVersion": 1,
  "instances": {
    "https://www.ktlg.dev": { "baseDir": "/home/bob/Katalog" }
  }
}
```

In the workspace his agent runs `katalog start katalog/go-worker-pool`. The CLI clones the attempt
into `/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1` (reached from the workspace as
`attempts/go-worker-pool-1`, through the link), then the kata reference:

```
Started go-worker-pool-1 (katalog/go-worker-pool v1.0.0).
Cloned into /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1.
Kata reference: /home/bob/Katalog/ktlg.dev/katalog/katas/go-worker-pool (v1.0.0, read-only).
```

A week later Bob creates `bob/rust-practice` and sets it up. The base is remembered, so it lands in
`.../bob/workspaces/rust-practice`, gets the same two links, and `attempts/go-worker-pool-1` is already
there: no second clone. On the dev stack the owner runs `katalog setup --instance
https://www.katalog.acmealias.org`; nothing is remembered for that instance, but `ktlg.dev` has a base,
so the same `~/Katalog` is used and everything goes under `~/Katalog/katalog.acmealias.org/`.

## Decisions

### 1. `config.json`, separate from `credentials.json`

A new file `<config dir>/config.json`, `formatVersion` 1, an object `instances` keyed by the
normalised instance URL (the same key `credentials.json` uses, from `normalizeInstance`). Each entry
holds `baseDir` (absolute path) here; `guided-setup` adds `harness`, `editor` and `workspace`.
Written like `credentials.json` (temporary file in the same directory, sync, rename), mode 0644 (no
secret in it), under the same lock. Each entry also carries `updatedAt` (RFC 3339, set on every write of
that entry): it is how step 3 of decision 2 finds "the most recently written" other instance, since
a JSON object keeps no order. *Rejected: a top-level `lastInstance`*: it says nothing about the
other instances once that one is forgotten. Unknown fields are kept on rewrite, so an older CLI does not drop
what a newer one wrote.

*Rejected: adding the base to `credentials.json`.* That file is about secrets; it is deleted and
rewritten on logout paths, the uninstall script removes it on its own terms, and a support request
"send me your config" must never involve it.

### 2. Resolving the base

In this order, first hit wins:

1. `--base-dir` (on `setup`) or `KATALOG_BASE_DIR`;
2. `config.json` for this instance;
3. `config.json` for any other instance (the most recently written): dev and prod share a base, the
   host folder separates them;
4. an existing marker `.katalog-base` in, in this order, `~/Katalog`, `~/katalog`,
   `$XDG_DOCUMENTS_DIR/Katalog` (read from `~/.config/user-dirs.dirs` as data, never by running
   `xdg-user-dir`), `~/Documents/Katalog`;
5. the default `~/Katalog`.

Steps 4 and 5 are *guesses*: `setup` applies them (and `guided-setup` will offer them as the default
answer). `start`, `resume` and `kata create` use only steps 1 and 2: a plain `katalog start` must not
invent a `~/Katalog` the learner never agreed to; without a remembered base they clone as today.

The marker `.katalog-base` is an empty file the CLI writes when it creates or adopts a base. It lets a
reinstall after `uninstall.sh` (which removes `config.json` but never the learner's folders) find the
base again in step 4.

*Rejected: `~/Documents` itself as the base* (the owner's first idea, and his decision 2 confirms
`~/Katalog`). `~/Documents/ktlg.dev/` would scatter host-named folders among a person's documents;
and on macOS `~/Documents` is often synced to iCloud ("Desktop & Documents Folders"), which evicts
files and writes conflict copies inside `.git`. `~/Documents/Katalog` stays a choice in step 4 and in
`guided-setup`, with that warning. *Rejected: a separate base per instance by default*: two trees to
look in, for a separation the host folder already gives.

### 3. The host folder

The instance URL's host, lowercased, with one leading `www.` removed and a port appended after `_`:

| Instance | Host folder |
|---|---|
| `https://www.ktlg.dev` | `ktlg.dev` |
| `https://www.katalog.acmealias.org` | `katalog.acmealias.org` |
| `http://localhost:8080` | `localhost_8080` |

`_` because `:` is awkward in paths on macOS Finder and invalid on Windows file systems (WSL users may
put the base under `/mnt/c`). Two instances that differ only by `www.` would collide; such a pair is
not a real deployment, and guarding against it (a marker per host folder) was rejected as weight
without a user.

### 4. The layout

```
<base>/<host>/<owner>/workspaces/<name>
<base>/<host>/<owner>/attempts/<name>
<base>/<host>/<owner>/katas/<name>
```

`<owner>` is the repository owner's current handle, or `katalog` for platform katas. Only the
learner's own folder gets `workspaces/` and `attempts/`; other owners' folders only ever hold
`katas/` (decision 7). A folder per kind instead of one flat `<owner>/<name>` because the learner reads
these folders: "my attempts" and "my katas" are what they look for.

*Rejected: attempts inside each workspace (today's placement).* It duplicates an attempt per workspace
and contradicts the owner's `<host>/<me>/katas` outside workspaces. *Rejected: absolute paths in
`AGENTS.md`*: the server renders `AGENTS.md` and does not know the local base.

### 5. Workspace links

In a workspace clone that lies under `<base>/<host>/<me>/workspaces/`, the CLI creates two relative
symlinks if missing: `attempts -> ../../attempts` and `katas -> ../../katas` (relative, so moving or
renaming the base keeps them valid). It creates the target folders first. An existing `attempts` or
`katas` that is not such a link is left untouched and reported once (`attempts in <ws> is a directory,
not the shared folder; left as it is`). The links are made by `setup` after cloning, and by `start`
and `resume` when run inside such a workspace.

The generated `.gitignore` changes from `/attempts/` and `/katas/` to `/attempts` and `/katas`: with
a trailing slash a pattern only matches directories, and git sees a symlink as a file, so `git
status` would list the links as untracked. `/.katalog/local/` is added for the local files
`guided-setup` writes.

### 6. Clone targets

With a base from decision 2 steps 1–2:

| Command | Target |
|---|---|
| `setup <owner>/<ws>` | `<base>/<host>/<me>/workspaces/<ws>` (`--dir` overrides, as the old `[dir]` argument did) |
| `start`, `resume` | `<base>/<host>/<me>/attempts/<attempt>`, wherever the command runs |
| `kata create <name>` | `<base>/<host>/<owner>/katas/<name>` (`--owner` decides `<owner>`); `--here` unchanged |

Without a base, today's targets, unchanged code (owner decision 5: kept because it costs nothing, not
because the old layout is supported). `resume`'s existing check "is the current directory already a
clone of this attempt" stays.

### 7. Kata reference clones (owner decision 4)

**What.** When `start` or `resume` runs with a base, after the attempt is cloned, the CLI makes sure
`<base>/<host>/<author>/katas/<kata>` is a *reference clone*: a clone of the kata repository with only
the attempt's version tag fetched and checked out as a detached `HEAD`.

```
$ git -C ~/Katalog/ktlg.dev/katalog/katas/go-worker-pool status
HEAD detached at v1.0.0
nothing to commit, working tree clean
$ git -C ~/Katalog/ktlg.dev/katalog/katas/go-worker-pool tag
v1.0.0
v1.2.0        # Bob later started go-worker-pool-2 at v1.2.0
```

**What it is for.** The attempt already starts from the version's commit, so the reference is not
needed to *do* the kata. It gives three things the attempt cannot:

- an untouched copy at the version, next to the attempt the learner keeps changing: "what did the
  starter `pool.go` look like?" is `diff ../katalog/katas/go-worker-pool/pool.go pool.go` instead of
  digging through the attempt's history;
- one place per kata shared by all its attempts, with every attempted version as a tag, so the agent
  can show `git diff v1.0.0 v1.2.0` when the learner retakes a kata at a newer version;
- the place in the layout where the kata *is*, for the learner to browse and, later, to base a fork or
  a kata of their own on (licence permitting).

**How it stays clean.**

- Only version tags of attempts are fetched, explicitly (`git fetch origin
  refs/tags/v1.0.0:refs/tags/v1.0.0`), with `remote.origin.fetch` cleared so a manual `git fetch`
  brings nothing else. No `main`, no other tags. The git endpoint would serve the kata's unpublished
  commits and `pending_check`/`held` tags to any signed-in user (`git-hosting` reads by repository
  visibility); the CLI deliberately never asks for them: unchecked content does not land on the
  learner's disk by Katalog's doing.
- `.git/hooks/pre-commit` and `.git/hooks/pre-push` exit 1 with "read-only reference of
  katalog/go-worker-pool; work in your attempt (katalog attempts)". `git config katalog.reference
  true` marks the clone so the CLI recognises it.
- On a later `start`/`resume` the CLI fetches the new attempt's tag, and checks it out only when the
  working tree is clean and `HEAD` is detached at a tag; otherwise it leaves the checkout and warns.
  It never resets, cleans or deletes anything there.
- The CLI never writes files into the reference's working tree.

**Access rights.** Fetching uses the normal git credential helper and the learner's token (`git:read`).
The api decides:

- a `signed_in` kata: readable, cloned;
- a kata that became private after the attempt started: the api reports the attempt's kata with
  `available` false and the git endpoint answers 404 (`openspec/specs/attempts/spec.md`, "Attempts at
  private katas"). The CLI does not try, prints one line (`kata reference skipped: katalog/x is not
  available`) and leaves an existing reference as it is: it holds versions the learner legitimately
  fetched while the kata was readable, and deleting files on the learner's disk is not the CLI's call;
- a draft or private kata cannot be started at all (the api answers 404), so it never gets here;
- a renamed kata: the git redirect follows the rename; the reference is created under the new name
  (the old folder, if any, stays and is not touched);
- a deleted kata or an unreachable instance: a warning, never a failure. **The attempt is the
  product; the reference is a convenience, and a failure in it never fails `start` or `resume`.**

**Teacher instructions.** The reference at the attempt's version holds exactly the files the attempt
already holds, `TEACHER.md` included; it reveals nothing new. Fetching only attempted versions (not
the latest) keeps it that way: no newer teacher text arrives unless the learner starts that version.
The `AGENTS.md` rule to follow teacher instructions but never show them verbatim covers the reference
as it covers the attempt.

**The learner's own kata.** When Bob attempts `bob/http-retry`, its folder
`<base>/<host>/bob/katas/http-retry` is his authoring clone. If that folder exists the CLI does not
touch it at all (no fetch, no hooks, no checkout). If it does not exist the CLI clones it as a normal
authoring clone (`main` checked out, no hooks), exactly as `kata create` would have.

**Status.** `katalog status` in an attempt shows `Kata reference: <path>` when the folder exists
(`kataDir` in `--json`), so the agent can find it without knowing the layout rule.

*Rejected: no reference at all* (the original shaping recommendation, overruled by the owner).
*Rejected: fetching `main` or all tags*: brings unchecked content and newer teacher text.
*Rejected: sharing objects between reference and attempts (`objects/info/alternates`)*: saves a few
kilobytes and breaks attempts if the reference is deleted.

### 8. `AGENTS.md`

The "This workspace" section says that `attempts/` and `katas/` may be links to the learner's shared
folders, used by all their workspaces; that every attempt has a read-only kata reference whose path
`katalog status` prints; and that nothing is ever committed in a reference. The core template change
makes every workspace `outdated` once, as any template change does.

### 9. No migration (owner decision 5)

The only user of the old placement is the owner. No `katalog layout adopt`, no hint, no
documentation, no tests of old-layout behaviour beyond the existing ones that still pass.

## Risks / Trade-offs

- **Symlinks and coding agents.** A harness that confines file access to its working directory may
  treat `attempts/x` (resolving outside the workspace) as outside. `guided-setup` grants the base's
  host folder to the harness explicitly; until then the agent may ask once. → Verified per harness in
  `guided-setup`.
- **Symlinks on Windows** are irrelevant (Windows is unsupported; WSL has real symlinks).
- **A learner who moves the base** by hand: links are relative and keep working; `config.json` points to
  the old path and `setup` would recreate an empty base there. → `setup --base-dir <new>` re-remembers.
- **Hooks can be bypassed** with `--no-verify`. They signal intent; there is nothing to push to anyway
  (the learner cannot write another owner's kata).
- **Disk**: one more clone per attempted kata, small (katas are small repositories).

## Migration Plan

None for local files (decision 9). Deploy order: the template change ships with the api; the CLI
change ships with the next CLI build. A CLI without this change works with the new templates (the new
`.gitignore` still ignores real `attempts/` directories).

## Open Questions

None. Owner decisions 2 (default base), 3 (host folder), 4 (kata references) and 5 (no migration) are
applied above.
