## Context

What exists when this change starts. F1–F3 are archived (specs in
`openspec/specs/{platform,identity,profiles,oauth}`); two changes are in flight and land before this
one:

- **K1 `kata-manifest`** (`openspec/changes/kata-manifest/`, code in `backend/internal/manifest/`).
  `manifest.Load(fsys fs.FS) (*manifest.Manifest, error)` finds the one manifest
  (`katalog.yaml`, `katalog.yml` or `katalog.json`) at the root of *any* `fs.FS`, decodes it strictly,
  resolves instruction files (`instructions.learner.file: README.md` → the file's Markdown in
  `Instruction.Content`) and on failure returns `manifest.Errors`, a list of
  `manifest.Error{File, Line, Path, Message}` whose `Error()` renders
  `katalog.yaml:10: license: unknown SPDX license id "mit" (did you mean "MIT"?)`. It checks
  symbolic links with `fs.Lstat` when the file system implements `fs.ReadLinkFS`, sizes with
  `fs.Stat`, and reads at most 1 MiB of a manifest and 256 KiB of an instruction file.
  `(*Manifest).SearchText()` builds the text that search will index (teacher instructions excluded,
  because they hold hints and spoilers). `json.Marshal` of a `Manifest` is a valid `katalog.json`;
  the resolved instruction contents and the file name are `json:"-"`. The example kata is
  `examples/katas/go-worker-pool/` (manifest, `README.md`, `TEACHER.md`, `go.mod`, `pool.go`).
- **L1 `git-hosting`** (`openspec/changes/git-hosting/`). A `repositories` table
  (`00005_repositories.sql`: `owner_id` NULL for the platform, `name`, `kind` in
  `kata|attempt|workspace|persona|agent`, `visibility` in `signed_in|private`, `pushed_at`). A git
  binary (`backend/cmd/git`, package `backend/internal/gitserver`) serving
  `https://www.<domain>/git/<owner>/<name>.git` by running `git http-backend`, the only process that
  touches the repo files (`<KATALOG_GIT_REPO_ROOT>/<repository id>.git`). Permissions in the api:
  `repos.CanRead`/`repos.CanWrite` (user-owned `signed_in`: any active user reads, owner writes;
  `private`: owner only; platform repos: admins write, and read when `private`). A **push policy**,
  `repos.Policy`, with three extension points that this change is the first to use:
  `Protect(kind, pattern)` (refs that may be created but never moved or deleted),
  `AddRule(func(ctx, Push) []Rejection)` (runs in pre-receive) and
  `OnPushed(func(ctx, Push))` (runs in post-receive). Internal endpoints under `/internal/v1/`
  protected by the shared secret `KATALOG_INTERNAL_SECRET`, in both directions (api → git:
  `PUT /internal/v1/repos/{id}`; git → api: `POST /internal/v1/git/{access,pre-receive,post-receive}`).
  `repos.Service` has `Create`, `Lookup(ctx, ownerSegment, name)` and `CloneURL`.
- **API conventions** (`backend/internal/httpx`): `WriteJSON`, `ReadJSON`, error envelope
  `{"error":{"code","message"}}`. Requests are authenticated by session cookie or bearer token
  (`identity.UserFrom(ctx)`); anonymous requests pass through unless a handler is wrapped in
  `identity.RequireUser`. A bearer token without scope `katalog` is refused on every api endpoint
  (oauth spec). Lists page by key: `GET /api/v1/admin/users?after=<id>&limit=` (default 50, 1–100),
  answering `{"users":[…]}`.
- **Migrations**: `00001`–`00004` archived, `00005_repositories.sql` from L1. This change takes
  **`00006_katas.sql`**.

Vocabulary used below, explained once:

- **Tag**: a git ref under `refs/tags/` naming one object, normally a commit. A **lightweight** tag
  points straight at the commit; an **annotated** tag (`git tag -a`) points at a tag object (author,
  date, message) which points at the commit. Both are accepted here; "the tagged commit" means the
  commit reached by following tag objects (git writes this `v1.0.0^{commit}`).
- **Semantic version** ("semver"): `MAJOR.MINOR.PATCH`, three non-negative integers without leading
  zeros. **Precedence** compares them numerically left to right: `v1.10.0` > `v1.9.3` > `v1.9.0`,
  even though `"v1.10.0" < "v1.9.0"` as strings.
- **Quarantine**: since git 2.11, `git receive-pack` writes the objects of an incoming push into a
  temporary directory inside the repo, `objects/tmp_objdir-incoming-XXXXXX/`, and only moves them into
  the repo's object store after the pre-receive hook accepts the push. Git runs the hook with
  environment variables (`GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`,
  `GIT_QUARANTINE_PATH`) that let the hook's own git commands see those objects; any other process
  looking at the repo does not see them. If the hook rejects, the directory is deleted, so a rejected
  push leaves no trace.
- **Draft**: in this change, a kata that has no published version yet.
- **Content** versus **metadata**: metadata is what a catalogue card or kata page needs to decide
  whether a kata is interesting (title, summary, licence, classification, objective titles);
  content is what you need to actually take it (instructions, checks, files). Decision 9 draws the
  line field by field.

## Goals / Non-Goals

**Goals:**

- Authors create, push and publish katas with nothing but the API (or later the CLI) and `git`.
- A version is a tag; a version tag with an invalid manifest never enters a repo; a published
  version never changes.
- All kata rules live in the api; the git binary stays a generic "serve and read repos" process.
- An anonymous visitor can browse the catalogue; content needs a signed-in user.
- The indexed state can always be rebuilt from the repos' tags.
- One end-to-end test with the real `git` client covers create → rejected push → accepted push →
  catalogue.

**Non-Goals:**

- Rich search, full-text indexes, embeddings (L4). This change stores the search text and offers
  exact-match filters only.
- Attempts, forks, reviews, progress (L3); workspaces (L5); `katalog kata init/validate` (L6).
- Deleting, renaming, transferring or unpublishing katas or versions; deliberately unlisted or
  private published katas; moderation (hiding a kata, reports, official marks).
- A file-browsing API. Files are read by cloning (signed-in, as L1 requires).
- Pre-release versions (`v2.0.0-beta.1`) and build metadata.
- Hiding katas of disabled users. Moderation will decide what disabling means for content.

## Worked example: Alice publishes `go-worker-pool`

Alice is signed in on `https://www.katalog.acmealias.org` and has a personal access token with
scopes `katalog git:write` (she made it on her token page).

**1. Create the kata.**

```
POST /api/v1/katas
Authorization: Bearer katalog_pat_Hc71Lp…
{"name":"go-worker-pool"}

→ 201
{"id":"0193c2d8-41aa-7e0b-b1f3-6d2e9a0c5f17","owner":"alice","name":"go-worker-pool",
 "draft":true,"cloneUrl":"https://www.katalog.acmealias.org/git/alice/go-worker-pool.git",
 "createdAt":"2026-11-25T09:00:00Z","latestVersion":null}
```

The api called `repos.Service.Create(alice, "go-worker-pool", kind kata, visibility private)` (which
inserts the `repositories` row and has the git binary run `git init --bare`), then inserted the
`katas` row with the same id. The repo is **private**: only Alice can clone it. `GET /api/v1/katas`
shows the kata to Alice (marked `draft`), to nobody else.

**2. Write and push.** Alice copies the example kata, but makes two mistakes: she writes
`license: mit` and forgets `TEACHER.md`.

```
git clone https://x:katalog_pat_Hc71Lp…@www.katalog.acmealias.org/git/alice/go-worker-pool.git
cd go-worker-pool && cp -R ~/katalog/examples/katas/go-worker-pool/. . && rm TEACHER.md
sed -i 's/license: MIT/license: mit/' katalog.yaml
git add . && git commit -m "Worker pool kata" && git push origin main
```

The push of `main` goes through: branches are never validated, only version tags are.

**3. Tag `v1.0.0` and push it.**

```
git tag v1.0.0 && git push origin v1.0.0
```

Inside the git binary, `git receive-pack` stores the tag's objects in quarantine
(`/var/lib/katalog/git/0193c2d8-….git/objects/tmp_objdir-incoming-Qm3xZa/`) and runs the
pre-receive hook, which sends:

```
POST http://api:8080/internal/v1/git/pre-receive
{"repositoryId":"0193c2d8-…","userId":"0193a6f2-…","quarantine":"tmp_objdir-incoming-Qm3xZa",
 "updates":[{"ref":"refs/tags/v1.0.0","old":"0000000…","new":"8c41e0b2…"}]}
```

`repos.Policy.Check` runs L1's checks (Alice may write; the tag is created, not moved, so protection
does not object), then the rule this change registers. The rule sees a created ref matching
`refs/tags/v[0-9]*`, parses `v1.0.0` (valid), and reads the tagged tree **through the git binary**:

```
GET http://git:8082/internal/v1/repos/0193c2d8-…/tree?rev=8c41e0b2…&quarantine=tmp_objdir-incoming-Qm3xZa
→ 200 {"commit":"8c41e0b2…","entries":[
        {"path":"README.md","mode":"100644","object":"e69de29b…","size":1580},
        {"path":"go.mod","mode":"100644","object":"5d3f…","size":39},
        {"path":"katalog.yaml","mode":"100644","object":"a1f0…","size":2042},
        {"path":"pool.go","mode":"100644","object":"77b2…","size":542}]}
GET http://git:8082/internal/v1/repos/0193c2d8-…/blobs/a1f0…?quarantine=tmp_objdir-incoming-Qm3xZa
→ 200 <the bytes of katalog.yaml>
GET …/blobs/e69de29b…?quarantine=…           → 200 <README.md>
```

`manifest.Load` runs over that tree (wrapped as an `fs.FS`, Decision 5) and reports two errors. The
api answers:

```json
{"rejections":[
  {"ref":"refs/tags/v1.0.0","reason":"katalog.yaml:10: license: unknown SPDX license id \"mit\" (did you mean \"MIT\"?)"},
  {"ref":"refs/tags/v1.0.0","reason":"katalog.yaml:26: instructions.teacher.file: file not found: TEACHER.md"}]}
```

and Alice sees:

```
remote: katalog: refs/tags/v1.0.0: katalog.yaml:10: license: unknown SPDX license id "mit" (did you mean "MIT"?)
remote: katalog: refs/tags/v1.0.0: katalog.yaml:26: instructions.teacher.file: file not found: TEACHER.md
To https://www.katalog.acmealias.org/git/alice/go-worker-pool.git
 ! [remote rejected] v1.0.0 -> v1.0.0 (pre-receive hook declined)
error: failed to push some refs to 'https://www.katalog.acmealias.org/git/alice/go-worker-pool.git'
```

The server has no trace of the tag; the quarantine directory is gone. Locally, Alice still has her
tag `v1.0.0` on the broken commit.

(Had she pushed `git push origin main v1.0.0` in one go, `main` would have been refused too: a
pre-receive hook accepts or rejects a push as a whole. The error lines name the ref at fault.)

**4. Fix and push again.**

```
sed -i 's/license: mit/license: MIT/' katalog.yaml
cp ~/katalog/examples/katas/go-worker-pool/TEACHER.md .
git add . && git commit -m "Fix licence, add teacher notes"
git tag -f v1.0.0             # local only: the server never accepted the old one
git push origin main v1.0.0
```

The pre-receive rule now finds no problem → `{"rejections":[]}` → git moves the refs and runs
post-receive → `POST /internal/v1/git/post-receive` → `Policy.Pushed` → this change's observer
**syncs** the kata (Decision 7):

```
GET http://git:8082/internal/v1/repos/0193c2d8-…/refs?prefix=refs/tags/
→ {"refs":[{"ref":"refs/tags/v1.0.0","object":"d4e5f6a7…"}]}
```

`v1.0.0` is not in `kata_versions` yet, so the api reads the tree at `d4e5f6a7…` (no quarantine
now: the objects are in the repo), loads the manifest again, inserts the version row (manifest as
JSON, resolved learner and teacher instructions, search text), points `katas.latest_version_id` at
it, and, because this is the first version, flips the repo to `signed_in`. Alice sees the usual
`* [new tag] v1.0.0 -> v1.0.0`.

**5. It is in the catalogue.** Anyone, without signing in:

```
GET /api/v1/katas?language=go
→ 200 {"katas":[{"id":"0193c2d8-…","owner":"alice","name":"go-worker-pool","draft":false,
  "title":"Worker pool with channels",
  "summary":"Process a batch of jobs with a fixed number of goroutines, keep every result, and stop cleanly when the context is cancelled.",
  "license":"MIT","languages":["go"],"tools":[],"topics":["concurrency","channels","goroutines","context"],
  "difficulty":"intermediate","estimatedMinutes":60,
  "latestVersion":{"version":"v1.0.0","commit":"d4e5f6a7…","publishedAt":"2026-11-25T09:31:12Z"}}]}
```

`GET /api/v1/katas/alice/go-worker-pool` adds authors (names and URLs, no emails), prerequisites,
objectives (id, title, description; no checks), suggested persona and the clone URL. Bob, signed in,
asks for the content his AI tool needs:

```
GET /api/v1/katas/alice/go-worker-pool/versions/latest
→ 200 {… metadata of v1.0.0 …,
       "objectives":[{"id":"bounded-concurrency","title":"At most N jobs run at the same time",
                      "description":"…","checks":["Run never executes more than workers jobs …", "…"]}, …],
       "instructions":{"learner":"# Worker pool\n…","teacher":"# Notes for the teacher\n…"}}
```

and can now clone the repo. The same request without a session or token gets 401 `unauthorized`.

**6. Versions do not move.** A week later Alice amends the README and tries `git tag -f v1.0.0 &&
git push --force origin v1.0.0`:

```
remote: katalog: refs/tags/v1.0.0: protected ref: it cannot be moved or deleted
 ! [remote rejected] v1.0.0 -> v1.0.0 (pre-receive hook declined)
```

She tags `v1.0.1` instead. `latestVersion` becomes `v1.0.1`; `v1.0.0` stays available for attempts
that started on it.

## Decisions

### 1. A kata is a repository of kind `kata` plus one row in `katas`

The repository row (L1) already holds owner, name and visibility; the kata row adds only what is
kata-specific: which version is the latest. They share the id (`katas.id` *is* the repository id,
with a foreign key), so there is no second identifier to keep in sync, and a kata is addressed like
its repo: `/api/v1/katas/alice/go-worker-pool` ↔ `/git/alice/go-worker-pool.git`. A handle change
moves both URLs together.

Platform katas are repositories with `owner_id NULL`, shown as owner `katalog`, exactly like L1's
platform repos; admins write them.

`POST /api/v1/katas` creates both rows: first `repos.Service.Create` (its own transaction around the
git binary's `git init`), then the `katas` row. If the second insert fails, a kata repo without a
kata row remains. Two things heal that: `Sync` (Decision 7) inserts the missing row on the first
push, and a retried create treats "the repository exists, is of kind `kata`, belongs to the
requested owner and has no `katas` row" as success and inserts the row (instead of answering 409). `// ponytail:` two transactions instead of threading a callback
into `repos.Service.Create`; the gap is healed by the next create or push. Repos of kind `kata`
created through L1's admin endpoint get their row the same way, on first push.

Rejected: **metadata columns on `repositories`** (`latest_version_id` there). Every kind would carry
kata columns; L3's attempts and L5's workspaces would follow with theirs. Rejected: **no `katas`
table, latest computed by `ORDER BY major, minor, patch DESC LIMIT 1` per query.** Works, but every
listing then needs a lateral join to find each kata's latest version, and L3/L4 want something to
reference ("attempt of kata X", "index kata X") that exists before the first version.

### 2. Drafts are private repositories

A new kata's repository is created `private` and the kata has no latest version: a **draft**. Only
those who may write it (the owner; admins for platform katas) see it in the API and can clone it.
The first successfully indexed version switches the repository to `signed_in` (new
`repos.Service.SetVisibility`), after which any signed-in user can clone it and the catalogue lists
it.

This answers the kata-library proposal's open question "unlisted or private katas (drafts,
company-internal)?" for the draft half: drafts are invisible, nothing is published by accident by
pushing a branch. A deliberately unlisted kata (published, reachable by link, not listed) and a
private published kata stay deferred: both need a visibility setting on the kata and rules for who
may start attempts, which nobody needs yet.

Rejected: **drafts as `signed_in` repos that are merely not listed** ("unlisted" in the GitHub
sense). Then any signed-in user who guesses `alice/go-worker-pool` can clone half-written work, and
"not listed" becomes an access-control promise the git binary does not keep.

### 3. Version tags: `refs/tags/vMAJOR.MINOR.PATCH`

- A **version tag** is a tag whose name starts with `v` followed by a digit. It must match
  `^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`: three plain numbers, no
  leading zeros, at most nine digits each (so they fit a PostgreSQL `integer`).
- Anything else that starts with `v` and a digit (`v1`, `v1.0`, `v01.0.0`, `v1.0.0-rc1`,
  `v1.0.0+build5`) is rejected on creation with
  `not a valid version tag: use vMAJOR.MINOR.PATCH with plain numbers, e.g. v1.0.0`.
- Other tags (`draft`, `before-refactor`, `vendor-snapshot`) are allowed and ignored. Authors use
  tags for their own purposes; there is no reason to forbid that.
- `v1.2.0` is displayed and addressed as `v1.2.0` everywhere (API, URLs, git): one spelling.
- The **latest version** is the one with the highest precedence, not the one pushed last. A `v1.0.1`
  fix published after `v2.0.0` does not become "latest".
- Any order of publication is allowed (`v2.0.0` first, then `v1.0.0`).

Why semver and not plain integers (`v1`, `v2`)? Authors and learners already know the convention,
and it carries intent that L3 can use later ("your attempt is at `v1.2.0`; `v1.2.1` is a patch,
`v2.0.0` changes the objectives"). Nothing in this change interprets the parts beyond ordering.

Rejected: **pre-releases** (`v2.0.0-beta.1`). They need semver's full precedence rules and a policy
for whether a pre-release can be "latest" or started; nobody asked. Rejected: **a `release/` or
`version/` prefix** (`refs/tags/version/1.2.0`): `v1.2.0` is what every git user types and what
package ecosystems expect. Rejected: **validating every tag** (any tag needs a valid manifest):
punishes authors for ordinary git use.

### 4. Tree access: the api reads through the git binary, which can see the quarantine

The rule that validates a version tag runs in the api (that is where L1 put all policy, and where
the manifest validator, the database and the indexing live). The api cannot read the volume (L1:
only the git binary touches repo files). And during pre-receive the tagged commit exists **only in
quarantine**. So the question is how the api gets to `katalog.yaml`, `README.md` and `TEACHER.md` at
a commit that is not yet in the repo.

**Chosen:** the hook adds the quarantine directory's name to the pre-receive body
(`"quarantine":"tmp_objdir-incoming-Qm3xZa"`, the last element of `GIT_QUARANTINE_PATH`), the api
passes it back when it calls the git binary's new read endpoints (Decision 5), and the git binary runs
its read commands with that directory as object store and the repo's own objects as alternate:

```
GIT_DIR=<root>/<id>.git
GIT_OBJECT_DIRECTORY=<root>/<id>.git/objects/tmp_objdir-incoming-Qm3xZa
GIT_ALTERNATE_OBJECT_DIRECTORIES=<root>/<id>.git/objects
```

which is exactly the view git gives the hook itself. Without a quarantine name (post-receive, sync)
the same endpoints read the repo normally.

Why this one:

- **The api reads exactly what it needs**: one tree listing and two or three small blobs (the
  manifest and the instruction files), never the kata's other files.
- **The validator runs once, in one place, on an `fs.FS`**, as K1 designed it. No second
  interpretation of the manifest in the git binary, no list of "files the api will need" that must
  predict what the manifest references.
- **The git binary learns nothing about katas.** Its new endpoints are "list refs", "list a tree",
  "read a blob": L3 (reading a submission's tree for a review) and L5 (reading persona and agent
  repos) will use the same three.
- The same code path serves pre-receive validation (with quarantine) and post-receive indexing and
  re-sync (without), so what was validated is what gets indexed.

Rejected:

- **The api asks the git binary for files, without the quarantine name.** Simplest-looking, and
  wrong: the tagged commit is invisible to any process outside the hook until the hook says yes, so
  every new version would fail with "object not found".
- **The hook sends the files' contents** (it reads `git show <new>:katalog.yaml` and the instruction
  files itself). The hook does not know which instruction files the manifest references without
  parsing the manifest; either it parses it (a second copy of manifest knowledge in the git binary,
  with a second set of edge cases: two manifests, symbolic links, paths outside the repo) or it sends
  every file (a kata with 20 MB of starter files would ship 20 MB through the api per tag push).
- **The hook validates with `manifest.Load` itself and sends the verdict.** Moves a kata rule into the
  git binary, which must then know which refs are version tags (duplicating Decision 3), and the api
  still needs the parsed manifest and instruction contents for indexing, so either the hook sends
  them too (indexing data produced by a different process than the one that stores it) or the api
  reads them anyway.
- **The api reads the volume directly** (read-only mount). Breaks L1's "only the git binary touches
  repo files", puts git (or go-git) into the api image and the repo layout into the api.
- **`git archive` of the tagged commit, streamed to the api as tar.** One call and stdlib-only
  (`archive/tar`), but transfers the whole tree, and memory grows with the kata's size; the
  listing-plus-blobs approach touches a constant number of small files.
- **Defer validation to post-receive and delete bad tags afterwards.** The tag would be visible
  (and cloneable) for a moment, the author's push would "succeed" and then silently lose the tag, and
  deleting refs from the server bypasses the hooks that protect them.

### 5. Three read endpoints on the git binary, and `repos.Service.Tree` as an `fs.FS`

New file `backend/internal/gitserver/read.go`, routes registered in `Server.Mux()` next to
`PUT /internal/v1/repos/{id}`, all behind `httpx.InternalOnly`:

| Endpoint | git command | Answer |
|---|---|---|
| `GET /internal/v1/repos/{id}/refs?prefix=refs/tags/` | `git for-each-ref --format=%(refname)%00%(objectname) <prefix>` | `{"refs":[{"ref":"refs/tags/v1.0.0","object":"d4e5…"}]}` |
| `GET /internal/v1/repos/{id}/tree?rev=<object id>[&quarantine=<name>]` | `git rev-parse --verify --end-of-options <rev>^{commit}`, then `git ls-tree -r -l -z --full-tree <commit>` | `{"commit":"d4e5…","entries":[{"path","mode","object","size"}]}` |
| `GET /internal/v1/repos/{id}/blobs/{object}[?quarantine=<name>]` | `git cat-file blob <object>` | the blob's bytes, at most 1 MiB + 1 byte, `application/octet-stream` |

Input rules, checked before any command runs (all values end up in argv or paths):

- `{id}` parses as a UUID and `<root>/<id>.git` exists, else 404 `not_found`.
- `rev` and `{object}` are full lowercase hex object ids (40 characters, or 64 for SHA-256 repos),
  else 400 `bad_request`. No revision syntax (`main~2`, `--output=…`) is accepted.
- `prefix` starts with `refs/` and contains no `..`, else 400.
- `quarantine` matches `^tmp_objdir-incoming-[A-Za-z0-9]+$` and is an existing directory in
  `<repo>/objects/`, else 400 (malformed) or 404 (gone, e.g. the push already finished).
- `rev` that is missing or does not peel to a commit → 422 `not_a_commit`. A missing blob → 404.

`ls-tree -r` lists files, symbolic links (mode `120000`, the blob holds the link target) and
submodules (mode `160000`, size `-`, reported as 0); directories are implied by paths. The blob
endpoint stops after 1 MiB + 1 byte and kills the process: every consumer today enforces a lower
limit (manifest 1 MiB, instructions 256 KiB) and needs only to see that the limit is exceeded, so its
error messages ("file is larger than 256 KiB") stay correct. `// ponytail:` the cap is a constant;
make it a query parameter when a consumer needs larger reads.

All read commands run with L1's hermetic configuration (`GIT_CONFIG_NOSYSTEM=1`,
`GIT_CONFIG_GLOBAL=/dev/null`) and a 10 s context.

On the api side, `backend/internal/repos/gitclient.go` gains `refs`, `tree` and `blob`, and two
exported methods expose them:

```go
type Ref struct{ Name, Object string }
func (s *Service) Refs(ctx context.Context, repoID uuid.UUID, prefix string) ([]Ref, error)

// Tree returns the repository's tree at rev (a commit or tag object id) as a read-only fs.FS,
// and the commit id rev resolves to. quarantine is "" outside pre-receive.
func (s *Service) Tree(ctx context.Context, repoID uuid.UUID, rev, quarantine string) (fs.FS, string, error)
var ErrNotCommit = errors.New("not a commit")
```

The returned file system (`backend/internal/repos/tree.go`) is built from the listing: directories
are synthesised from paths, `Stat`/`Lstat` come from mode and size without any further call, and a
file's bytes are fetched from the blob endpoint on `Open`. It implements `fs.FS`, `fs.ReadDirFS`,
`fs.StatFS` and `fs.ReadLinkFS` (`Lstat`, `ReadLink`), so `manifest.Load` applies its symbolic-link
checks. Modes: `100644` → `0o644`, `100755` → `0o755`, `120000` → `fs.ModeSymlink|0o777`,
`160000` → `fs.ModeIrregular`. `fstest.TestFS` checks the implementation. `// ponytail:` the tree
keeps the request's `context.Context` for its lazy reads; it lives for one validation or one
indexing run.

Deviation (implementation): `Open`, `Stat` and `ReadDir` follow symbolic links, because
`fstest.TestFS` requires `Open` of a link to work and `Stat` to agree with `Open` + `Stat`. A link
whose target is absolute or leaves the tree reports `fs.ErrNotExist`, and more than 40 hops is an
error. Links are followed only as the last element of a path: a path that goes through a link to a
directory is "not found" (`ponytail:` comment). `Lstat` and `ReadLink` still show the link itself,
so `manifest.Load` still rejects `TEACHER.md` when it is a link. A submodule entry opens as an empty
file without fetching a blob. On the git side, `refs` without a `prefix` defaults to `refs/`.

**Hook change** (`backend/internal/gitserver/hook.go`): pre-receive adds
`"quarantine": filepath.Base(GIT_QUARANTINE_PATH)` when that variable is set (git ≥ 2.13 sets it);
post-receive never sends it. The hook's HTTP timeout for pre-receive becomes 60 s instead of 10 s,
because the api now does real work (one tree and a few blob reads per version tag) before answering.
`repos.Push` gains `Quarantine string`, filled by the internal pre-receive handler from the body's
optional `quarantine` field. Both are additive: L1's fake api and tests keep working.

### 6. The publish rule and protection

`katas.New(gdb, reposSvc)` registers on `reposSvc.Policy`:

```go
policy.Protect(repos.KindKata, "refs/tags/v[0-9]*")   // path.Match: "v", a digit, then anything without "/"
policy.AddRule(s.publishRule)
policy.OnPushed(s.onPushed)
```

The protected pattern deliberately covers the same refs as "version tag" (`v` followed by a digit):
a valid version can only be created, and an invalid one cannot be created in the first place.

`publishRule(ctx, push)` does nothing for repos of other kinds. For a kata repo, for each update:

1. Not a version tag (Decision 3), or a move or delete → skip (moves and deletes of version tags are
   L1's protection's job; it already produced the rejection).
2. Malformed version → rejection `not a valid version tag: …`.
3. A `kata_versions` row for this kata and number already exists → rejection
   `version v1.0.0 was already published`. (Protection prevents this through git; the check covers a
   tag removed on disk by an operator and pushed again, which would otherwise silently keep the old
   indexed content under a new commit.)
4. `reposSvc.Tree(ctx, repo.ID, update.New, push.Quarantine)`: `ErrNotCommit` → rejection
   `a version tag must point to a commit`; any other error → rejection
   `could not read the tagged commit, try again` (fail closed, like L1's hook).
5. `manifest.Load(tree)`: each `manifest.Error` becomes one rejection with `reason = err.Error()`
   (`katalog.yaml:10: license: …`). The pusher sees every problem at once.

Several version tags in one push are checked independently; all their problems are reported.

Deviation (implementation): if the database lookup in the "already published" step fails, the tag
is rejected with the reason `could not check the version, try again`. Letting the tag through when
the check can't run would be the wrong way to fail. The design gave no reason string for this case.

### 7. Indexing is a sync from the repo's tags

The post-receive observer does not look at which refs the push changed. For a kata repo it calls
`Sync(ctx, repo)` and logs a returned error (L1's observers have no error result: `Policy.Pushed`
only recovers panics, so the observer must log its own failures):

1. Ensure the `katas` row exists (`INSERT … ON CONFLICT DO NOTHING`).
2. `reposSvc.Refs(ctx, repo.ID, "refs/tags/")`, keep valid version tags.
3. For each version not yet in `kata_versions`: `Tree` at the ref's object (no quarantine),
   `manifest.Load`, insert a row (`ON CONFLICT DO NOTHING`, so two concurrent syncs are harmless).
   A tag that fails validation now (possible only for tags that bypassed the hook, e.g. pushed before
   this change was deployed) is skipped with a warning log line naming the repo, tag and errors.
4. Recompute the latest version in SQL:
   `UPDATE katas SET latest_version_id = (SELECT id FROM kata_versions WHERE kata_id = $1 ORDER BY major DESC, minor DESC, patch DESC LIMIT 1), updated_at = now() WHERE id = $1`.
5. If the kata now has a latest version and its repo is `private`, set it to `signed_in`.

Why sync instead of "index the tags in this push": L1 warns that post-receive notifications can be
lost (api restarting while a push completes; the pusher sees
`katalog: warning: the server was not notified of this push`). With a sync, *any* later push heals
the gap, and `POST /api/v1/katas/{owner}/{name}/sync` (writers only) heals it without one. It costs
one `refs` call per push to a kata repo, which is nothing. Reads are idempotent, so running it twice
changes nothing.

Indexed versions are never updated or deleted, even if their tag were to disappear on disk:
attempts (L3) will point at them.

Rejected: **index in pre-receive** (store the row while validating). The push can still fail after
the hook (another ref's lock, disk full), leaving a version the repo does not have. Rejected: **a
periodic background reconciler** over all kata repos: a goroutine, a schedule and a full scan for a
gap the next push or one explicit call already closes.

Deviation (implementation): a tag whose `Tree` answers `repos.ErrNotCommit` is skipped with the
same warning as a tag with an invalid manifest. Any other error from `Refs` or `Tree` (for example
the git binary being unreachable) stops `Sync` and is returned, so `POST …/sync` can answer 503
`git_unavailable` and not report a sync that skipped everything.

### 8. Data model: `00006_katas.sql`

```sql
-- +goose Up
CREATE TABLE katas (
    id                uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    latest_version_id uuid,
    created_at        timestamptz NOT NULL,
    updated_at        timestamptz NOT NULL
);

CREATE TABLE kata_versions (
    id                   uuid        PRIMARY KEY,
    kata_id              uuid        NOT NULL REFERENCES katas (id) ON DELETE CASCADE,
    major                integer     NOT NULL CHECK (major >= 0),
    minor                integer     NOT NULL CHECK (minor >= 0),
    patch                integer     NOT NULL CHECK (patch >= 0),
    commit_sha           text        NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
    manifest             jsonb       NOT NULL,
    learner_instructions text        NOT NULL,
    teacher_instructions text,
    search_text          text        NOT NULL,
    created_at           timestamptz NOT NULL,
    updated_at           timestamptz NOT NULL,
    CONSTRAINT kata_versions_number_key UNIQUE (kata_id, major, minor, patch)
);

ALTER TABLE katas ADD CONSTRAINT katas_latest_version_fkey
    FOREIGN KEY (latest_version_id) REFERENCES kata_versions (id);

-- +goose Down
ALTER TABLE katas DROP CONSTRAINT katas_latest_version_fkey;
DROP TABLE kata_versions;
DROP TABLE katas;
```

- **`manifest jsonb`** is `json.Marshal(manifest.Manifest)`: the manifest as the author wrote it, in
  its canonical JSON form (`{"formatVersion":1,"title":"Worker pool with channels",…,
  "instructions":{"learner":{"file":"README.md"},"teacher":{"file":"TEACHER.md"}},…}`). Everything
  the API shows is read from it. Filters use it directly: `manifest->'languages' @> to_jsonb($1::text)`
  is true when the array contains the string (PostgreSQL's documented special case for a scalar on
  the right of `@>`), `manifest->>'difficulty' = $1`.
- **Instructions are stored resolved**, as Markdown text, because the content endpoint must not need
  the git binary (versions are immutable, so the copy can never go stale), and the `file` reference in
  the manifest is meaningless without the tree.
- **`search_text`** is `SearchText()` of K1, stored now so L4 can index it without re-reading repos.
- **`publishedAt`** in the API is `created_at` of the version row: when Katalog accepted it, not the
  commit's or the tag's date, which authors control.
- **The tag name is not stored**: `v%d.%d.%d` of the numbers *is* the tag name (no leading zeros are
  allowed, so the mapping is one-to-one).
- **No indexes beyond keys.** `// ponytail:` catalogue filters scan `kata_versions` joined through
  `katas.latest_version_id`; fine for thousands of katas. L4 adds full-text and filter indexes.
- **`ON DELETE CASCADE` from repositories**: there is no deletion yet; when repo deletion arrives,
  the kata and its versions go with the repo. L3's attempts will reference versions and decide their
  own delete rule.

GORM models in `backend/internal/katas/models.go`:

```go
type Kata struct {
    db.Model                         // ID = the repository's id, set explicitly
    LatestVersionID *uuid.UUID `gorm:"type:uuid"`
}
type KataVersion struct {
    db.Model
    KataID              uuid.UUID `gorm:"type:uuid"`
    Major, Minor, Patch int
    CommitSHA           string
    Manifest            manifest.Manifest `gorm:"serializer:json;type:jsonb"`
    LearnerInstructions string
    TeacherInstructions *string
    SearchText          string
}
```

Rejected: **one column per metadata field** (`title`, `languages text[]`, …). Twelve columns that
duplicate the manifest and need a migration whenever format version 2 adds a field; `text[]` also
needs a pgx array type through GORM. The jsonb copy is exact and the queries are as short.

### 9. What is public and what needs sign-in

| Field | Anonymous | Signed in | Why |
|---|---|---|---|
| owner, name, clone URL, created, latest version (number, commit, published) | yes | yes | identity of the kata; the clone URL is useless without a token |
| title, summary, licence, languages, tools, topics, difficulty, estimated minutes, prerequisites | yes | yes | what a catalogue card and a kata page need |
| objectives: id, title, description | yes | yes | "what you will learn"; progress (L3) shows them |
| suggested persona | yes | yes | a hint shown before starting |
| authors: name, url | yes | yes | credit |
| authors: email | no | yes | personal data; the repo content (where it is written) is signed-in only too |
| objectives: checks | no | yes | the review criteria: content, close to an answer key |
| learner and teacher instructions | no | yes | the lesson itself |
| files | no | yes (git clone) | L1: no anonymous git |

The kata-library proposal says "metadata public, content needs a login"; this table is that line
drawn per field. The search text (stored, not served) contains content too; L4 must not return it to
anonymous callers as snippets. An author's handle is public through their katas even if their
profile is private: publishing a kata is publishing under your handle, like a GitHub repo.

Rejected: **an instance setting that makes the whole catalogue signed-in only** (a self-hosted
company instance might want it). Nobody has asked; it is a single check in the handlers when they do.
Rejected: **checks public** ("so learners can judge a kata before starting"): the objectives' titles
and descriptions serve that; checks are what the reviewer judges against.

### 10. HTTP API

All under `/api/v1`, JSON, camelCase, error envelope. `{owner}` is a handle (case-insensitive, like
profiles) or `katalog`; `{version}` is `vMAJOR.MINOR.PATCH` or `latest`.

| Method and path | Who | Answer |
|---|---|---|
| `POST /katas` | signed in | 201 kata (draft) |
| `GET /katas` | anyone | 200 `{"katas":[summary…]}` |
| `GET /katas/{owner}/{name}` | anyone; drafts only writers | 200 kata |
| `GET /katas/{owner}/{name}/versions` | anyone; drafts only writers | 200 `{"versions":[…]}`, highest first |
| `GET /katas/{owner}/{name}/versions/{version}` | signed in | 200 version with content |
| `POST /katas/{owner}/{name}/sync` | writers | 200 kata |

A kata that does not exist, is not of kind `kata`, or is a draft the requester may not write is 404
`not_found` (same rule as L1: hidden looks like missing). An unknown version is 404.

**Create.** Body `{"name":"go-worker-pool"}` or `{"name":"…","owner":"katalog"}`. `owner` may be
omitted, the caller's own handle, or `katalog` (admins only, else 403 `forbidden`); another user's
handle is 403 `forbidden`. Errors from `repos.Service.Create` map as in L1: 400
`invalid_repository` (bad name), 409 `repository_exists`, 503 `git_unavailable`. Bearer tokens with
scope `katalog` are accepted, including for platform katas: L1 already lets admins push platform
repos with tokens, so creating one with a token is not a new power. This is what makes
`development/dev seed` possible without a browser session.

**Summary** (list item) and **kata** (detail):

```json
{"id":"0193c2d8-…","owner":"alice","name":"go-worker-pool","draft":false,
 "title":"…","summary":"…","license":"MIT","languages":["go"],"tools":[],
 "topics":["concurrency","channels","goroutines","context"],"difficulty":"intermediate",
 "estimatedMinutes":60,
 "latestVersion":{"version":"v1.0.0","commit":"d4e5f6a7…","publishedAt":"2026-11-25T09:31:12Z"}}
```

The detail adds `"cloneUrl"`, `"createdAt"`, `"authors":[{"name":"Alice Example","url":""}]`
(url omitted when empty), `"prerequisites":[…]`, `"objectives":[{"id","title","description"}]` and
`"suggestedPersona"` (omitted when empty). Lists are always arrays, never `null`. A draft has
`"draft":true`, `"latestVersion":null` and no metadata fields.

**Versions list**: `{"versions":[{"version":"v1.0.1","commit":"…","publishedAt":"…","title":"…"}, …]}`,
highest precedence first. No paging: `// ponytail:` a kata with hundreds of versions is unlikely;
add `after`/`limit` when one exists.

**Version with content**: the detail fields of *that* version (not the latest) without `cloneUrl`
and `draft`, plus `"version"`, `"commit"`, `"publishedAt"`, authors with `email`, objectives with
`checks`, and `"instructions":{"learner":"…","teacher":"…"}` (`teacher` omitted when the manifest
has none). Anonymous → 401 `unauthorized` (via `identity.RequireUser`).

**Listing.** Query parameters, all optional, combined with AND, exact match:

| Parameter | Matches |
|---|---|
| `owner` | handle (case-insensitive) or `katalog` |
| `language`, `tool`, `topic` | the latest version's list contains the value |
| `difficulty` | `beginner`, `intermediate`, `advanced` (anything else 400 `bad_request`) |
| `license` | the latest version's SPDX id, exactly (`MIT`) |
| `after` | a kata id from the previous page (400 if not a UUID) |
| `limit` | 1–100, default 50 (else 400) |

Order: newest kata first (`katas.id` descending; UUIDv7 ids sort by creation time); `after` returns
katas with a smaller id. The list contains published katas plus the drafts the requester may write
(so an author finds their drafts in the same list, flagged `draft`); filters on metadata naturally
exclude drafts. This is the convention of the admin user list (`after`, `limit`, keyed by id),
reversed in direction because a catalogue shows new things first.

Rejected: **`page`/`offset` paging**: shifts when katas are added while paging, and the codebase
already uses keys. Rejected: **a `q` text parameter now**: it would be a slow `ILIKE` that L4
replaces next; better that clients wait for the real thing.

**Sync.** `POST /api/v1/katas/{owner}/{name}/sync`, no body. Writers only (403 `forbidden` for a
published kata the requester cannot write; 404 for a draft they cannot see). Runs Decision 7 and
returns the kata. 503 `git_unavailable` when the git binary cannot be reached.

Deviations (implementation):

- The handlers are methods on `type Handlers struct{ S *Service }`, not on `*Service`, because
  `Service` already has methods called `Create` and `Sync`. `Mount(api, s)` builds the `Handlers`
  value itself, so callers don't see the difference.
- A `{version}` that doesn't parse (for example `1.0.0` or `v1.0`) answers 404 `not_found`, the same
  as an unknown version. A 400 would tell an anonymous caller nothing useful that a 404 doesn't.
- `{owner}` and the `owner` list filter go through `identity.NormalizeHandle` before
  `repos.Service.Lookup`, because `Lookup` matches handles exactly and owners are case-insensitive.

### 11. Licence

The kata-library proposal asked "default licence, and is a licence required to publish?". Settled:

- **Required.** K1 already makes `license` a required manifest field holding a non-deprecated SPDX
  identifier in canonical spelling. Because every version passes K1 validation before it exists,
  every published version has a licence. Nothing new to implement, but now enforced at the one place
  that matters (publishing) and recorded as a `katas` requirement.
- **No default.** Silently applying a licence the author never chose would make forks legally
  unclear, which is the reason licences are required at all. L6's `katalog kata init` may *suggest*
  one in its template; that is a CLI convenience, not a platform default.
- **Per version.** Each version carries the licence it was published under (in its stored
  manifest); the catalogue shows the latest version's. Changing the licence in `v2.0.0` does not
  relicense `v1.0.0`, which matches how licences work.

### 12. Seeding the example kata in development: `development/dev seed`

The example kata `examples/katas/go-worker-pool/` becomes the platform kata
`katalog/go-worker-pool`, version `v1.0.0`, through the real flow:

```
development/dev seed
```

1. Reads `DEV_ADMIN_PAT` from `development/.env` (an admin's personal access token with scopes
   `katalog git:write`; `.env.example` gets an empty `DEV_ADMIN_PAT=` with a comment). If empty, it
   prints how to create one (sign in as the bootstrap admin, token page, both scopes, paste into
   `development/.env`) and exits 1.
2. `POST http://127.0.0.1:$DEV_API_PORT/api/v1/katas {"name":"go-worker-pool","owner":"katalog"}`
   with the token; 201 or 409 are fine.
3. `git ls-remote` against `http://x:<token>@127.0.0.1:$DEV_GIT_PORT/git/katalog/go-worker-pool.git`:
   if `refs/tags/v1.0.0` exists, print "already seeded" and stop.
4. Copy the example into a temporary directory (removed by a `trap`), `git init -b main`, commit as
   `Katalog <noreply@katalog.invalid>`, `git tag v1.0.0`, push `main` and `v1.0.0` to the same URL.
5. `GET /api/v1/katas/katalog/go-worker-pool` and print its title and latest version.

It talks to the api and git binary on their published local ports (plain HTTP, no Traefik and no
certificate questions). Re-running it is harmless. A rejected push shows the hook's lines, which makes
`dev seed` a quick manual check of the whole publish path.

Rejected: **seeding at api startup from embedded files.** The api cannot write repos; the git binary
would need an "import this tree" endpoint that builds commits server-side, a big piece of code for
development convenience. Rejected: **an admin seed endpoint**: same problem. Rejected: **SQL
inserts**: skips validation and leaves the repo empty, so cloning the seeded kata would fail.

Deviation (implementation): step 1 no longer exits when `DEV_ADMIN_PAT` is empty, because the owner
should not have to sign in and create a token by hand just to seed. `DEV_ADMIN_PAT` stays as an
optional override. When it is empty, `dev seed` creates the credentials itself, directly in the dev
database through `development/dev psql` (SQL piped on stdin):

- an admin user with handle `katalog-dev` (`role = 'admin'`, `status = 'active'`, no password, no
  email), upserted on `handle`, so a second run reuses it;
- a fresh personal access token named `dev seed` for that user, scopes `{katalog,git:write}`, expiring
  after one day. Older `dev seed` tokens of `katalog-dev` are deleted first, so tokens don't pile up.

The token has exactly the format `backend/internal/oauth/secret.go` produces: `katalog_pat_` followed
by 32 random bytes in base64url without padding (55 characters in all). The stored `token_hash` is the
SHA-256 of the whole token string, so the api's bearer check accepts it like any other PAT. The raw
token never appears in SQL, on a command line or in a file: the API call reads the
`Authorization` header from stdin (`curl -H @-`), and git gets it as an `http.extraHeader` through the
`GIT_CONFIG_COUNT`/`GIT_CONFIG_KEY_0`/`GIT_CONFIG_VALUE_0` environment variables, not in the URL. Row ids
come from `gen_random_uuid()` (UUIDv4, where the app itself writes UUIDv7). That's harmless for local
dev rows. This doesn't break the "SQL inserts" rejection above: only the credential is inserted, and
the kata still goes through the real create-and-push path with validation.

### 13. Testing

- **`katas` semver** (`semver_test.go`, no database): valid tags, each malformed form of Decision 3,
  non-version tags (`refs/tags/draft`, `refs/heads/v1.0.0`), nine-digit limit, ordering (`v1.10.0` >
  `v1.9.0`), `String()`.
- **`repos` tree** (`tree_test.go`): a fake git binary (`httptest`) serving a listing and blobs for a
  copy of the example kata plus `docs/notes.md`, an executable file, a symbolic link and a submodule
  entry; `fstest.TestFS` passes; `Lstat` of the link reports `ModeSymlink`; `manifest.Load` over the
  tree succeeds for the example and fails with `must not be a symbolic link` when `TEACHER.md` is the
  link; the quarantine name is forwarded on every call; 422 maps to `ErrNotCommit`.
- **`gitserver` read endpoints** (`read_test.go`, real `git`, fails without it): a bare repo filled
  through plumbing (`hash-object -w`, `mktree`, `commit-tree`, `update-ref`) with a nested file, an
  executable, a symlink and an annotated tag; `refs` lists the tags; `tree` resolves the annotated tag
  to its commit and reports modes and sizes; blob of 2 MiB returns exactly 1 MiB + 1 byte; bad
  `rev`/`object`/`prefix`/`quarantine` → 400, missing repo → 404, tree of a blob id → 422; objects
  written into a hand-made `objects/tmp_objdir-incoming-test01` with `GIT_OBJECT_DIRECTORY` are
  readable with `quarantine=tmp_objdir-incoming-test01` and give 422 without it; no secret → 401.
- **`gitserver` hook**: pre-receive body carries `quarantine` when `GIT_QUARANTINE_PATH` is set (base
  name only), omits it otherwise; post-receive never carries it.
- **`katas` service** (`dbtest`, a fake reader returning `os.DirFS` trees from `t.TempDir()` copies
  of the example): publish rule (valid tag accepted; malformed tag; annotated and lightweight;
  invalid manifest → one rejection per error with `katalog.yaml:<line>:` reasons; read failure →
  fail closed; already-published number; non-kata repo ignored; branch ignored; move left to
  protection); sync (indexes missing versions only, idempotent, skips an invalid tag, latest by
  precedence when `v2.0.0` is synced before `v1.0.1`, flips `private` → `signed_in` once, creates a
  missing `katas` row); create (draft is private, platform kata by admin, 403 for non-admin and for
  another user's handle, idempotent recovery of a repo without kata row).
- **`katas` handlers** (`handlers_test.go`): anonymous list shows published only; owner's list adds
  their drafts; filters and paging (`after`, `limit` bounds, bad `difficulty`); detail fields match
  the table of Decision 9 (no email, no checks anonymously); draft 404 for others; versions order;
  version content 401 anonymous, 200 signed in with checks and instructions, `latest` alias, unknown
  version 404; sync permission matrix.
- **End-to-end** (`e2e_test.go`, real `git`, real `gitserver`, real `repos` and `katas` on `dbtest`,
  the hook being the test binary itself as in L1): the worked example. Create kata; Bob cannot clone
  the draft ("not found"); push `main`; push `v1.0.0` with `license: mit` and no `TEACHER.md` →
  push fails and stderr contains both `remote: katalog: refs/tags/v1.0.0: katalog.yaml:…` lines; the
  repo has no `v1.0.0`; fix and push → accepted; `GET /api/v1/katas` lists it; Bob can now clone;
  forced move of `v1.0.0` rejected with `protected ref`; `v1.0.0-rc1` rejected; `v1.0.1` becomes
  latest. The fake parts are only the token description endpoint and the user injection.

## Risks / Trade-offs

- **[Pre-receive now waits for real work]** One tree listing and two or three blob reads per version
  tag, over the internal network → milliseconds for normal katas; the hook's timeout is raised to
  60 s. A push with dozens of new version tags at once is the worst case and still well inside it.
- **[Quarantine is a git implementation detail]** The directory name format
  (`tmp_objdir-incoming-*`) and `GIT_QUARANTINE_PATH` have been stable since git 2.13 (2017) and are
  documented in `git-receive-pack(1)` ("Quarantine environment"). If a future git changed the name,
  the read endpoints would answer 400 and every version push would fail closed, loudly, in tests
  first (the end-to-end test exercises it with the real git).
- **[The api trusts the hook's quarantine name]** It only ever reaches the git binary, which accepts
  names of one exact shape inside one repo's `objects/` directory, behind the internal secret.
- **[A lost post-receive notification delays a version]** → healed by the next push or `sync`; the
  pusher sees L1's warning line.
- **[jsonb filters without indexes]** → fine at MVP scale; L4 replaces them with indexed search.
- **[Validator changes after publication]** (e.g. the SPDX list drops a licence) → already indexed
  versions are never re-validated; only sync of unindexed tags could skip one, with a log line.
- **[Search text contains gated content]** → stored only; L4 must not return snippets to anonymous
  callers.

## Migration Plan

Additive: one migration (`00006_katas.sql`), new endpoints, three new internal endpoints on the git
binary, an optional field in the hook body. The api and git binary are deployed together (the
api's read calls need the new git binary; an old hook simply sends no quarantine name, and version
pushes would then fail closed with "could not read the tagged commit", so deploy git first or both
at once). Rollback: goose down `00006` (drops both tables; repos and tags stay, and a later re-deploy
rebuilds the index with one `sync` per kata).

## Open Questions

None blocking. Decided here for the owner's review: semver tags without pre-releases; latest by
precedence; drafts are private repos flipped to `signed_in` on first publish; authors' emails and
checks are content; platform katas may be created with a token; no deletion; `dev seed` needs an
admin PAT in `development/.env`.
