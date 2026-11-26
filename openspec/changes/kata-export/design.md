## Context

### What exists today

- **Katas are git repositories.** `POST /api/v1/katas` creates a row in `repositories` (kind `kata`)
  and asks the **git binary** (`backend/cmd/git`, package `backend/internal/gitserver`, the only
  process that touches repository files) to initialise a bare repository
  `<KATALOG_GIT_REPO_ROOT>/<repository id>.git`, for example
  `/var/lib/katalog/git/0193c4e2-7f1a-7c3e-9a51-3e2d1f0b8a44.git` (`development/data/git/` on the dev
  stack). Authors push to `https://www.katalog.acmealias.org/git/alice/go-worker-pool.git`.
- **Versions are tags.** Pushing the tag `v1.2.0` makes the api validate the manifest at that commit
  and store a row in `kata_versions` (`major`, `minor`, `patch`, `commit_sha`, the manifest as JSON,
  instructions, `created_at` = publication time). A kata with no row there is a **draft**: its
  repository has visibility `private` and is answered with 404 to everybody who may not write it
  (`find` in `backend/internal/katas/handlers.go`). The first version flips it to `signed_in`.
- **Who may write.** `repos.CanWrite` in `backend/internal/repos/access.go`: the owner for a user's
  repository; admins for a platform repository (owner `katalog`, `owner_id IS NULL`). Its comment
  says it plainly: "Admins get no extra rights on user repos."
- **The api talks to the git binary** over plain HTTP inside the compose network
  (`KATALOG_GIT_INTERNAL_URL`, `http://git:8082` on the dev stack), every request carrying
  `Authorization: Bearer <KATALOG_INTERNAL_SECRET>`, checked by `httpx.InternalOnly`. Today's read
  endpoints are small JSON or capped answers: `GET /internal/v1/repos/{id}/refs`, `…/tree?rev=`,
  `…/blobs/{object}` (capped at 1 MiB + 1 byte). The api's client for them
  (`backend/internal/repos/gitclient.go`) uses an `http.Client` with a 10-second `Timeout`, which is
  right for those and wrong for a 200 MiB download.
- **Long responses already exist**: `live-events` (in flight) adds `GET /api/v1/events`, a response
  that stays open for hours. The api's `http.Server` sets only `ReadHeaderTimeout`
  (`backend/internal/server/server.go`), no `WriteTimeout`, so a long download is not cut by the
  server itself.
- **The web pages.** `/katas/mine` (`frontend/projects/www/src/app/pages/my-katas/my-katas.ts`) lists
  the user's katas through `GET /api/v1/katas?owner=<handle>`, drafts included, with a `kt-page`
  header (it has an `[actions]` slot) and `kt-list` rows (`li[ktRow]`). The kata page
  (`pages/kata/kata.{ts,html}`) has a version `<select>` and a "Start attempt" button in its
  `[actions]` slot. The shared kit has `button[ktAction]`/`a[ktAction]` and `kt-menu`, a button that
  opens a CDK menu of `MenuItem`s (`frontend/projects/shared/src/kit/shell/{menu.ts,nav.ts}`); a
  `MenuItem` with `href` renders as `<a href>`.
- **The CLI** (`backend/internal/cli/`) has `kata init`, `kata validate`, `kata create`. Its api
  client (`api.go`) reads whole JSON answers (capped at 8 MiB) with a 30-second client timeout.

### The worked example used below

Alice (`alice@example.com` on the dev stack, handle `alice`) owns three katas:

| kata | state | refs in the repository |
|---|---|---|
| `alice/go-worker-pool` | published, versions `v1.0.0`, `v1.2.0` | `main`, `refs/heads/solution-sketch`, tags `v1.0.0`, `v1.2.0`, `before-refactor` |
| `alice/rust-lifetimes` | draft, two commits on `main` | `main` |
| `alice/sql-joins` | draft, just created, nothing pushed | none |

She is not an admin. Bob is another signed-in user. The instance is
`https://www.katalog.acmealias.org`. It is 2026-11-26, 10:15:00 UTC.

## Goals / Non-Goals

**Goals**

- One click (web) or one command (CLI) gives an author the files of one version as `.zip`.
- One click or one command gives an author a lossless, portable copy of one kata (git bundle), or of
  all of their katas at once, drafts included, restorable with nothing but git.
- Large exports are bounded, fail with a code a person can understand, and never fill the api's disk
  or memory.
- A download the user abandons stops costing the server immediately.

**Non-Goals**

- Exporting data that is not the author's: other learners' attempts at the kata, their submissions
  and reviews, attempt counts.
- Exporting the user's own attempts, workspaces, profile or tokens (a later "export my data" idea).
- Import. Restoring is `git clone` plus `git push`; see Decision 13.
- MCP tools. An agent working in a clone already has the repository.
- Resumable downloads (HTTP `Range`). Exports are bounded at 200 MiB / 1 GiB; a failed one is
  restarted.

## Decisions

### 1. A new capability `kata-export`, plus deltas for git-hosting, cli and web-app

The export endpoints could have gone into the existing `katas` spec. They are kept apart because the
`katas` spec is about what a kata *is* (repository, versions, drafts, indexing, metadata) and is
already 198 lines; export is a self-contained feature with its own limits, error codes and archive
format, which a reader wants to find in one place. The code still lives in `backend/internal/katas/`
(it needs `find`, the version lookup and `Semver`); a capability is a unit of specification, not a
package.

The git binary's new internal endpoints go into `git-hosting` (it owns the git binary's contract),
the command into `cli`, the buttons into `web-app`.

`web-app` gets an **ADDED** requirement `Kata export controls` instead of MODIFIED `Kata page` and
`Own katas page`: `live-events`, in flight, modifies `Own katas page`. OpenSpec applies a MODIFIED
delta by replacing the whole requirement text on archive, so whichever change archives second would
overwrite the other's sentence. `cli` cannot avoid that for `Command-line client` (its command list
must name `kata export`), so its MODIFIED text is written on top of `cli-self-update`'s version (which
adds `update`), and this change is archived after that one.

### 2. Who may export: whoever may write the kata

| caller | `alice/go-worker-pool` (published) | `alice/rust-lifetimes` (draft) | `katalog/go-worker-pool` (platform) |
|---|---|---|---|
| alice | ✓ | ✓ | 403 `forbidden` |
| bob | 403 `forbidden` | 404 `not_found` | 403 `forbidden` |
| an admin | 403 `forbidden` | 404 `not_found` | ✓ |
| anonymous | 401 `unauthorized` | 401 `unauthorized` | 401 `unauthorized` |

The check is `repos.CanWrite(user, repo)`, the same as for pushing and for
`POST /api/v1/katas/{owner}/{name}/sync`. A draft stays invisible (404) to anybody who may not write
it, as `find` already does; a published kata answers 403 because its existence is public anyway.
Anonymous requests are refused by `identity.RequireUser` before any lookup.

The brief said "owner or admin". Read literally ("admins may export anybody's kata") that would be
the first place where an admin gets read access to a user's draft, contradicting the rule written in
`access.go` and in the `git-hosting` spec ("only by its owner when `private`"). Admins already have
what they need: they may export platform katas, and they operate the instance, so a full backup is
a volume backup of `KATALOG_GIT_REPO_ROOT`, not an api call.

**Rejected:** *any signed-in reader may export a published kata.* They can already `git clone` it,
so nothing would leak; but "export" is presented as an author's tool ("my katas"), and allowing it
for every reader would turn the endpoint into a bulk-download path for the whole catalogue that
bypasses the git tokens and their scopes. If readers ever want a zip of a version, that is a separate
decision with its own limits.

**Authentication** is the usual one: the session cookie (browser) or a bearer token with scope
`katalog` (CLI). A token with only `git:read` gets `403 insufficient_scope` by the existing rule
(`oauth` spec, "Bearer scope and session-only endpoints"). Export is not session-only: it manages no
credential, and the CLI needs it.

*Cross-site requests.* The endpoints are `GET` and change nothing, so the `CrossOrigin` middleware
(which refuses unsafe methods from other origins) does not apply. A foreign page could make Alice's
browser download her own kata into her own Downloads folder; it cannot read the response (no CORS on
`/api/v1/`), so nothing leaks. Accepted.

### 3. The single-kata endpoint

```
GET /api/v1/katas/{owner}/{name}/export?format=zip|bundle&version=<v>
```

| parameter | values | default |
|---|---|---|
| `format` | `bundle`, `zip` | `bundle` |
| `version` | `latest`, `main`, or a published version such as `v1.2.0`; only with `format=zip` | `latest` for a published kata, `main` for a draft |

`bundle` is the default because an export should lose nothing: the zip is the convenience, the bundle
is the backup.

Resolution, in the api:

1. `find` (404 for unknown/hidden), then `CanWrite` (403).
2. `format=zip`: `latest` → the kata's `latest_version_id` row; `vX.Y.Z` → the `kata_versions` row
   with that number (unknown → `404 not_found`); `main` → the api asks the git binary for
   `GET /internal/v1/repos/{id}/refs?prefix=refs/` and takes `refs/heads/main`. No refs at all →
   `409 empty_repository`; refs but no `main` → `404 not_found` ("the kata has no branch main").
   `latest` on a draft is `400 bad_request` ("a draft has no versions; use main"). The result is
   always a full commit id; the git binary never resolves names (as with `…/tree?rev=`).
3. `format=bundle` with `version` → `400 bad_request`. Unknown `format`, malformed `version` → 400.

Answers for the worked example:

```
GET /api/v1/katas/alice/go-worker-pool/export?format=zip
200  Content-Type: application/zip
     Content-Disposition: attachment; filename="alice-go-worker-pool-v1.2.0.zip"
     Content-Length: 18342
     Cache-Control: no-store
     X-Content-Type-Options: nosniff

GET /api/v1/katas/alice/go-worker-pool/export?format=zip&version=v1.0.0
200  … filename="alice-go-worker-pool-v1.0.0.zip"

GET /api/v1/katas/alice/rust-lifetimes/export?format=zip
200  … filename="alice-rust-lifetimes-main-3f9a2c1.zip"

GET /api/v1/katas/alice/go-worker-pool/export
200  Content-Type: application/octet-stream
     Content-Disposition: attachment; filename="alice-go-worker-pool.bundle"

GET /api/v1/katas/alice/sql-joins/export
409  {"error":{"code":"empty_repository","message":"the kata has no commits yet"}}

GET /api/v1/katas/alice/go-worker-pool/export?format=zip&version=v9.0.0
404  {"error":{"code":"not_found",…}}
```

There is no registered media type for git bundles; `application/octet-stream` with the `.bundle`
file name is what git hosts use. File names are ASCII by construction (handles, kata names and
versions are `[a-z0-9.-]`), so `filename="…"` needs no `filename*` encoding.

### 4. The two formats, and what git does

**Zip of one commit.** The git binary runs

```
git archive --format=zip --prefix=go-worker-pool-v1.2.0/ <commit id>
```

Every entry sits under one directory named after kata and version, so unpacking never scatters files
into the Downloads folder (a "zip bomb" in the tidiness sense). File times are the commit's time, so
the same version always yields the same zip. `git archive` honours the repository's own
`.gitattributes` at that commit: an author who marked files `export-ignore` will not find them in the
zip. That is git's documented meaning of the attribute and the author's choice; the bundle still
contains everything. Drafts use the prefix `rust-lifetimes-main-3f9a2c1/` (seven hex digits of the
commit), so two exports of a moving branch do not collide.

**Bundle of all refs.**

```
git bundle create - --all HEAD
```

Checked on git 2.56.1 (the dev image `golang:1.26-alpine` installs the current Alpine git):

- `-` as the file name writes the bundle to standard output. Bundle creation writes the header (the
  ref list) and then the pack produced by `pack-objects --stdout` strictly in order and never seeks,
  so a pipe works; the concern that bundles need a seekable output does not apply to creating them
  (it is `git bundle verify` that needs a repository, not a seekable file). Piping into
  `head -c 10` ends cleanly.
- `--all` includes every branch and tag (`refs/heads/*`, `refs/tags/*`, also `before-refactor` and
  `solution-sketch`). `HEAD` adds the `HEAD` line, so `git clone alice-go-worker-pool.bundle`
  checks out `main` instead of guessing a branch; without it a test clone checked out `side`.
- Order matters: `git bundle create - HEAD --all` fails with `option '--all' must come before
  non-option arguments`; `- --all HEAD` works.
- A repository without any ref fails with `fatal: Refusing to create empty bundle.` The git binary
  does not parse that message: it runs `git for-each-ref --count=1` first and answers
  `409 empty_repository` when there is nothing.

**Rejected:** *a `.tar.gz` of the bare repository directory.* Lossless too, but it ships git's
internal layout (hooks path, config, loose objects, quarantine leftovers), depends on git versions,
and is not what anybody expects to unpack. *`git archive` of every version into one zip.* Loses
history and branches, duplicates files per version.

### 5. "Export all"

```
GET /api/v1/me/katas/export
200  Content-Type: application/gzip
     Content-Disposition: attachment; filename="katalog-export-alice-20261126T101500Z.tar.gz"
     Cache-Control: no-store
     (no Content-Length: the size is not known in advance)
```

It contains the katas **owned by the user** (`repositories.owner_id = user`, kind `kata`), drafts
included, ordered by name. For an admin that does not include platform katas: "my katas" means the
katas whose owner segment is my handle, exactly the list `/katas/mine` shows.

Layout (`tar tzf`):

```
katalog-export-alice-20261126T101500Z/README.txt
katalog-export-alice-20261126T101500Z/go-worker-pool.bundle
katalog-export-alice-20261126T101500Z/rust-lifetimes.bundle
katalog-export-alice-20261126T101500Z/index.json
```

- **One top directory** named like the file, so `tar xzf` never spills into the current directory.
- **`<name>.bundle`**, without the owner: every kata in the archive has the same owner, and names are
  unique per owner (`git-hosting`, "Repositories").
- **`README.txt` first, `index.json` last.** A tar entry's header carries its size, so the index can
  only be written once every kata's outcome is known; putting it last lets it say truthfully which
  bundles made it in. `tar` and every archive tool read the whole archive anyway.
- Entries have mode `0644`, owner `0/0`, and the export time as modification time.
- **gzip at `BestSpeed`.** Bundles are already compressed packs; gzip gains little, but `.tar.gz` is
  what people expect and unpack without thinking, and `BestSpeed` costs a few seconds of CPU per GiB.

`index.json` for the worked example:

```json
{
  "formatVersion": 1,
  "exportedAt": "2026-11-26T10:15:00Z",
  "instance": "https://www.katalog.acmealias.org",
  "user": "alice",
  "katas": [
    {
      "owner": "alice",
      "name": "go-worker-pool",
      "title": "Worker pool with channels",
      "visibility": "signed_in",
      "draft": false,
      "createdAt": "2026-11-20T08:01:12Z",
      "cloneUrl": "https://www.katalog.acmealias.org/git/alice/go-worker-pool.git",
      "versions": [
        {"version": "v1.2.0", "commit": "8c1d…", "publishedAt": "2026-11-24T16:40:02Z", "license": "MIT"},
        {"version": "v1.0.0", "commit": "2b7e…", "publishedAt": "2026-11-21T09:12:45Z", "license": "MIT"}
      ],
      "file": "go-worker-pool.bundle",
      "size": 48213,
      "sha256": "9f2c…"
    },
    {
      "owner": "alice", "name": "rust-lifetimes", "title": null, "visibility": "private", "draft": true,
      "createdAt": "2026-11-25T19:03:00Z", "cloneUrl": "https://www.katalog.acmealias.org/git/alice/rust-lifetimes.git",
      "versions": [], "file": "rust-lifetimes.bundle", "size": 2210, "sha256": "41aa…"
    },
    {
      "owner": "alice", "name": "sql-joins", "title": null, "visibility": "private", "draft": true,
      "createdAt": "2026-11-26T10:02:41Z", "cloneUrl": "https://www.katalog.acmealias.org/git/alice/sql-joins.git",
      "versions": [], "file": null, "skipped": "empty_repository"
    }
  ]
}
```

- `formatVersion` lets a later reader (an import tool, or a newer instance) refuse what it does not
  understand. Fields may be added within version 1; removing or changing one makes version 2.
- `title` is the latest version's manifest title, `null` for drafts (a draft's manifest is not
  indexed).
- `versions` are highest precedence first, as `GET …/versions` lists them.
- `sha256` of the bundle bytes lets a careful user check a file after copying it around.
- `skipped` is one of `empty_repository`, `export_too_large` (this kata is over 200 MiB) and
  `export_total_too_large` (the archive would have passed 1 GiB). A skipped kata stays in the index
  with all its metadata, so the user knows it exists and what to fetch separately.

`README.txt` (fixed text, the instance URL and date filled in):

```
Katalog export of alice from https://www.katalog.acmealias.org, 2026-11-26T10:15:00Z.

Each <name>.bundle is a complete git repository: all branches, all tags, full history.
  git clone go-worker-pool.bundle            # a normal repository with main checked out
  git -C go-worker-pool tag                  # v1.0.0, v1.2.0, ...
To push it to another host:
  cd go-worker-pool && git push <url> --all && git push <url> --tags
index.json describes every kata, its versions, and katas that were skipped and why.
```

**Rejected:** *a zip of bundles.* Go's `archive/zip` can stream (sizes go into a trailing "data
descriptor"), so it would avoid knowing sizes in advance. But stored (uncompressed) zip entries with
data descriptors are exactly the case several unzip implementations mishandle, and the owner asked
for `.tar.gz`. *Index first.* Needs every outcome before the first byte, i.e. building all bundles
before sending anything. *One request per kata from the browser.* A user with twenty katas would
click twenty save dialogs.

### 6. The git binary builds each file completely before sending it ("spooling")

A tar entry header states the entry's size before its content. A bundle's size is known only after
`git bundle create` has finished. So something must hold the finished bundle before its header can
be written. The choices:

| where the finished file waits | verdict |
|---|---|
| api memory | rejected: 200 MiB per request in a process that also serves everything else |
| api temporary file | rejected by the brief (the api stays stateless, no disk) |
| run `git bundle create` twice, first only to count bytes | rejected: double the CPU, and pack output is not guaranteed byte-identical between runs with multi-threaded delta search |
| **git binary temporary file** | **chosen**: the git binary already owns a writable volume and the repositories on it |

The git binary therefore handles `…/archive` and `…/bundle` the same way:

1. `os.CreateTemp(<repo root>, ".tmp-export-")`, then **unlink the file immediately** while keeping
   it open. On Linux the data stays reachable through the open descriptor and the disk space is freed
   when it is closed, including when the process crashes: no cleanup sweep, no leftovers, nothing
   another request could open.
2. Run git with its standard output going into that file through a counter. When the count exceeds
   the `max` the api sent, kill git and answer `413 export_too_large`.
3. Seek to the start and send it with `Content-Length: <exact size>` and the SHA-256 in a header
   `X-Katalog-Sha256` (computed while writing, used by the api for `index.json` and the log).

The same path for the zip costs a few hundred milliseconds of latency and buys uniformity, an exact
`Content-Length` (the browser shows a real progress bar; the CLI a percentage) and a clean JSON `413`
instead of a download that breaks at 200 MiB.

The disk the spool uses is bounded: at most **4 exports** run at once in the git binary (a
semaphore; further requests wait for a slot as long as their caller waits), each at most the `max`
it was asked for, so at most 4 × 200 MiB of temporary space. Producing one file is bounded by
**5 minutes** (`exec.CommandContext`); a 200 MiB bundle takes seconds.

The brief said "streamed, no temp files on the api, size cap enforced while streaming". All three
hold where they matter: the api writes no file and holds no more than a copy buffer; the bytes are
streamed from the git binary through the api to the client; the cap is enforced while git writes,
before anything is sent. What changed is that the git binary's own step is not a pipe.

### 7. Internal endpoints of the git binary

```
GET /internal/v1/repos/{id}/archive?rev=<full commit id>&prefix=<dir>/&max=<bytes>
GET /internal/v1/repos/{id}/bundle?max=<bytes>
```

| answer | when |
|---|---|
| `200`, `Content-Length`, `X-Katalog-Sha256`, body | success; `application/zip` or `application/octet-stream` |
| `400 bad_request` | `rev` not 40/64 lowercase hex, `prefix` not `^[a-z0-9][a-z0-9.-]*/$`, `max` not a positive integer |
| `404 not_found` | no repository with that id |
| `409 empty_repository` | bundle of a repository without refs |
| `413 export_too_large` | the file would exceed `max` |
| `422 not_a_commit` | `rev` is not a commit (same code as `…/tree`) |
| `401 unauthorized` | wrong or missing internal secret (`httpx.InternalOnly`) |

`max` is required: the git binary has no opinion about limits, the api decides them (Decision 8) and
the git binary enforces whatever it is told. When the caller disconnects, the request context ends,
`exec.CommandContext` kills git, and closing the descriptor frees the spool.

In the api, `backend/internal/repos/gitclient.go` gains `openArchive` / `openBundle` returning the
body, its size and its SHA-256, mapping 409/413/422 to `ErrEmpty`, `ErrTooLarge`, `ErrNotCommit`
and everything else, 404 included, to `ErrGitUnavailable` (the api only asks for repositories whose
record exists; see Migration Plan). They use a copy of the client **without**
the 10-second `Timeout` (as `postRaw` already does for commits); the request context carries the
deadline.

### 8. Limits, timeouts, cancellation

**Sizes.** 200 MiB per kata, 1 GiB per "export all", as constants in `backend/internal/katas/export.go`.
Pushes are capped at 100 MiB per push (`KATALOG_GIT_MAX_PUSH_MB`); a kata is text, instructions and
small code. A kata of 200 MiB is a mistake (a committed `node_modules`, a video), and the user should
hear about it rather than download it. *Rejected: environment variables.* Nothing needs to tune them
yet; a constant with a comment is one edit away from becoming `KATALOG_EXPORT_MAX_MB` when an
instance does.

Single kata over the limit:

```
413 {"error":{"code":"export_too_large","message":"alice/go-worker-pool is larger than 200 MiB; clone it with git instead"}}
```

"Export all": before each kata the api asks for at most `min(200 MiB, 1 GiB − bytes so far)`. A
`413` makes the kata `skipped` in the index, as `export_too_large` when the per-kata limit was the
smaller one and `export_total_too_large` otherwise, and the export continues: a smaller kata later in
the list may still fit.

**One export at a time per user.** A second request while one is running gets
`429 export_in_progress` ("an export is already running; wait for it to finish"). In memory per api
process, a `map[uuid.UUID]struct{}` under a mutex, like the device-code lookup limiter in
`backend/internal/oauth/device_approval.go`, with the same caveat: two api replicas allow two.
Together with the git binary's 4 slots this bounds what one user, or a token in a loop, can cost.
*Rejected: an hourly quota.* Exports are rare and bounded; the concurrency limit already stops a loop
from running exports in parallel, and a quota would need persistence to mean anything.

**Time.** Two bounds, both in the api:

- *Stall*: before every write to the client the api sets a write deadline 60 seconds ahead with
  `http.NewResponseController(w).SetWriteDeadline`. A client that stops reading (a laptop lid
  closed) is dropped after a minute instead of holding a git binary slot forever. A slow but moving
  client is fine.
- *Overall*: the request context gets a deadline of 1 hour. At 1 MiB/s, 1 GiB takes 17 minutes.

**Cancellation chain.** The browser or CLI goes away → the api's `r.Context()` is cancelled → the
outgoing request to the git binary is cancelled (it was made with that context) → the git binary's
`r.Context()` is cancelled → `exec.CommandContext` kills `git` and the spool is closed and gone. No
step needs a timer to notice.

**Failure after the first byte.** Once `200` and the headers are out, an error cannot become a JSON
envelope any more. The api then aborts the connection with `panic(http.ErrAbortHandler)`, which
`net/http` turns into a reset without the final chunk. For a single kata the client also sees fewer
bytes than `Content-Length` announced. Both browsers and Go's HTTP client report that as a failed
download rather than a complete short file. Partial output is never presented as success.

### 9. Audit line

One structured log line per export, at level info, after it ended, whatever the outcome:

```
msg="kata export" user=alice userId=0193… kata=alice/go-worker-pool repo=0193c4e2-… format=zip
    version=v1.2.0 commit=8c1d… bytes=18342 durationMs=412 outcome=ok
msg="kata export all" user=alice userId=0193… katas=3 exported=2 skipped=1 bytes=50423
    durationMs=1890 outcome=ok
```

`outcome` is `ok`, `too_large`, `empty`, `busy` (429), `canceled` (client went away), `failed`. The
bearer token's kind and client id are added when the request was token-authenticated, so a CLI
export can be told from a browser one. *Rejected: an `exports` table.* Nothing reads it; the log is
where operators look, and a table can be added when an admin page wants a history.

### 10. CLI

```
katalog kata export <owner>/<kata> [--format zip|bundle] [--version <v>] [-o <file>] [--force]
katalog kata export --all [-o <file>] [--force]
```

- `<owner>/<kata>` as for `katalog start`; a bare name is a usage error (exit 2) without a request.
  `--all` takes no positional argument and no `--format`/`--version`. `--version` only with
  `--format zip`. These are usage errors (exit 2).
- `-o` defaults to the file name from `Content-Disposition`, in the current directory. An existing
  file is refused (exit 1, "exists; use --force or -o") unless `--force`. `-o -` writes to stdout and
  is refused together with `--json`.
- The download is written to `<file>.part` and renamed to `<file>` only after the last byte arrived
  and, for single katas, the byte count equals `Content-Length`. On any failure, and on Ctrl-C, the
  `.part` file is removed. A truncated download exits 4 ("the instance ended the download early").
- Progress on stderr while stderr is a terminal: `alice-go-worker-pool.bundle  12.4 MiB / 48.0 MiB`
  updated in place, then a final line `wrote alice-go-worker-pool.bundle (48.0 MiB)`. Not a
  terminal: only the final line.
- For `--all` the CLI reads the stream through a gzip and tar reader while writing it to the file
  (`io.TeeReader`), so it can report from `index.json` without a second pass:
  `wrote katalog-export-alice-20261126T101500Z.tar.gz (47.3 MiB): 2 katas, 1 skipped (sql-joins: empty_repository)`.
- `--json` prints one object:

  ```json
  {"file":"alice-go-worker-pool-v1.2.0.zip","bytes":18342,"sha256":"…","kata":"alice/go-worker-pool","format":"zip","version":"v1.2.0"}
  {"file":"katalog-export-alice-20261126T101500Z.tar.gz","bytes":49598012,"sha256":"…","katas":[{"name":"go-worker-pool","file":"go-worker-pool.bundle"},{"name":"rust-lifetimes","file":"rust-lifetimes.bundle"},{"name":"sql-joins","skipped":"empty_repository"}]}
  ```

  `version` is taken from the file name the api sent (it resolved `latest`); for bundles it is
  absent. Errors are the usual envelope (`409 empty_repository`, `413 export_too_large`,
  `429 export_in_progress` exit 1; 401 exit 3; 5xx and truncation exit 4).
- Transport: a new `apiClient.download(ctx, path, query)` returns the open response after the same
  token-refresh-once-on-401 dance as `do`, using an `http.Client` without the 30-second `Timeout`
  (the context and Ctrl-C govern it). Errors before the body are decoded from the JSON envelope as
  today.

### 11. Web

**Kata page** (`/katas/alice/go-worker-pool`): when the signed-in user may write the kata, an
"Export" `kt-menu` (trigger: download icon and the word "Export") appears in the `[actions]` slot
next to the version select:

```
[ v1.2.0 (latest) ▾ ]  [ ⤓ Export ▾ ]  [ ▶ Start attempt ]
                         ├ Download v1.2.0 as .zip
                         └ Download git bundle (all history)
```

The zip item follows the selected version (`?version=v1.0.0` → "Download v1.0.0 as .zip", href with
`version=v1.0.0`). On a draft: "Download main as .zip". "May write" is decided in the page from the
session (`me.handle === owner`, or `owner === 'katalog' && me.role === 'admin'`); the api decides
for real. *Rejected: a `canWrite` field in the kata detail.* It would change a public response shape
for one menu; the rule is two comparisons and mirrors `CanWrite` exactly.

**`/katas/mine`**: an `a[ktAction]` "Export all" (download icon) in the `kt-page` `[actions]` slot,
`href="/api/v1/me/katas/export" download`, shown while the list has at least one kata. Each row gets
the same "Export" menu as an icon trigger (`more`-style, `aria-label="Export alice/go-worker-pool"`)
with "Download latest as .zip" (published) or "Download main as .zip" (draft), and "Download git
bundle". A row with `link` renders its whole content as one `<a>` (`li[ktRow]` in
`frontend/projects/shared/src/kit/data/list.ts`), and a button inside a link is invalid HTML and
breaks keyboard use; so `li[ktRow]` gains a `[actions]` slot rendered **after** the link, at the row's
end. Small kit change, reusable.

**Plain links, not `fetch`.** Each item is an `<a href="/api/v1/katas/alice/go-worker-pool/export?format=zip&version=v1.2.0" download>`.
Same origin, so the browser sends the `katalog_session` cookie; `Content-Disposition` names the file;
the browser's download manager shows progress and handles the 1 GiB case without JavaScript holding
the bytes. `kt-menu` renders `MenuItem.href` already; `MenuItem` gains `download?: boolean`, rendered
as `[attr.download]`. *Rejected: `fetch` into a `Blob` and `URL.createObjectURL`.* Holds the whole
file in tab memory and needs our own progress UI. *Rejected: a service worker that streams to disk.*
A lot of machinery for a rare action.

*The cost of plain links*: an error answer (`429`, `413`, `503`) is a download the browser marks as
failed (Chromium) or a small saved JSON file (Firefox), not a message on the page. Errors are rare
and the limits are stated next to the buttons ("up to 200 MiB per kata"). Accepted.

### 12. Code layout

```
backend/internal/gitserver/export.go         archive + bundle handlers, spool, semaphore
backend/internal/gitserver/export_test.go
backend/internal/gitserver/server.go         two routes
backend/internal/repos/gitclient.go          openArchive, openBundle (no client timeout)
backend/internal/repos/export.go             Service.OpenArchive/OpenBundle + ErrEmpty, ErrTooLarge
backend/internal/katas/export.go             single-kata handler, limits, limiter, audit line
backend/internal/katas/export_all.go         tar.gz writer, index.json, README.txt
backend/internal/katas/export_test.go        handler tests against a fake git binary
backend/internal/katas/export_e2e_test.go    real git binary + db (as e2e_test.go)
backend/internal/katas/routes.go             two routes
backend/internal/cli/cmd_kata_export.go      the command
backend/internal/cli/api.go                  download()
backend/internal/cli/kata_export_test.go     against fakeapi_test.go
frontend/projects/shared/src/kit/shell/{nav.ts,menu.ts,menu.spec.ts}   MenuItem.download
frontend/projects/shared/src/kit/data/list.ts                          li[ktRow] [actions] slot
frontend/projects/www/src/app/pages/kata/{kata.ts,kata.html,kata.spec.ts}
frontend/projects/www/src/app/pages/my-katas/{my-katas.ts,my-katas.spec.ts}
```

No change to `backend/cmd/api/main.go`: `katas.Mount` already receives the service, which holds the
repos service and its `Cfg.PublicURL`.

### 13. Restoring, worked through

From the export-all file, onto a fresh instance where Alice is `alice` again:

```
$ tar xzf katalog-export-alice-20261126T101500Z.tar.gz
$ cd katalog-export-alice-20261126T101500Z
$ git clone go-worker-pool.bundle && cd go-worker-pool
$ git remote remove origin                      # origin points at the bundle file
$ katalog kata create go-worker-pool --here     # draft on the new instance, origin set
$ git push origin --all && git push origin --tags
```

The new instance validates `v1.0.0` and `v1.2.0` on push (`katas` spec, "Validation on publish") and
publishes both; `before-refactor` is an ordinary tag and passes. The versions' publication times
are the new instance's, not the old ones: `index.json` keeps the original times for the record. A
dedicated `katalog kata import` that does these steps is a possible later change; nothing here
blocks it, and `formatVersion` exists for it.

### 14. Tests

- **git binary** (`export_test.go`, real git in a temp root like the existing gitserver tests): zip
  of a commit lists `prefix/…` entries and nothing else; bundle has `HEAD`, all branches and tags and
  clones with `main` checked out; `Content-Length` equals the bytes and `X-Katalog-Sha256` their hash;
  empty repo → 409; `max` below the size → 413 and no body; tree object as `rev` → 422; bad
  `prefix`/`max` → 400; a client that cancels mid-body leaves no process (`git` killed) and no
  `.tmp-export-*` entry in the root; wrong secret → 401; the fifth concurrent request waits.
- **api** (`export_test.go`, fake git binary via `httptest`): the permission table of Decision 2;
  defaults and resolution of Decision 3 incl. `latest` on a draft, `main` missing, unknown version;
  headers; `413`/`409` passthrough; second concurrent export → 429 and the limiter released after
  success, error and cancellation; a fake that dies mid-body makes the response abort (the test
  client sees an error, not EOF); audit line fields via a `slog` handler in the test.
- **export all**: tar entries in order with the top directory; `index.json` content for the worked
  example (published, draft, empty draft); per-kata and total limits yield the two `skipped` codes
  and later smaller katas still included; only the user's own katas (an admin's export has no
  platform katas).
- **e2e** (`export_e2e_test.go`, real git binary and database as `e2e_test.go`): publish `v1.0.0`,
  export bundle, `git clone` it, the tag is there; zip of `v1.0.0` unpacks to the committed files.
- **CLI**: usage errors; default file name; `--force`; `.part` removed on a truncated body (exit 4);
  `--json` shapes; `--all` summary parsed from `index.json`; 429/413 messages and exit codes.
- **web**: kata page shows the menu only to the owner (and to an admin on a platform kata), item
  hrefs follow the selected version; `/katas/mine` row menus and the "Export all" link carry
  `download`; `kt-menu` renders `download` on href items; `li[ktRow]` `[actions]` content is outside
  the row link.

## Risks / Trade-offs

- **Spool disk on the git binary** (up to 4 × 200 MiB) → on the same volume as the repositories,
  freed on close even after a crash; the semaphore bounds it.
- **Errors after the first byte cannot be explained** → aborted connections; the CLI says why; the
  browser marks the download failed. Size errors, the likely ones, happen before the first byte.
- **Per-process limiter** → with several api replicas a user can run one export per replica; the git
  binary's 4 slots still bound the total.
- **Plain links show errors poorly in the browser** → accepted (Decision 11).
- **`export-ignore` attributes shape zips** → git's documented behaviour; the bundle is complete.

## Migration Plan

Nothing to migrate: no table, no setting, no environment variable. Deploy the git binary and the api
together. The api only calls the new internal endpoints for a repository whose record exists, so a
`404` from the git binary there means "endpoint unknown" (an old git binary) or a lost repository
directory; either way the api answers `503 git_unavailable` and logs the detail, never `404` to
the user.

## Open Questions

None.
