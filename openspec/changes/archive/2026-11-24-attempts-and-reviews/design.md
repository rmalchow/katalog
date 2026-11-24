## Context

What exists when this change starts. F1–F3 and K1 are archived (specs in
`openspec/specs/{platform,identity,profiles,oauth,kata-manifest}`); two changes land before this one
and are assumed implemented:

- **L1 `git-hosting`** (`openspec/changes/git-hosting/`). A `repositories` table
  (`00005_repositories.sql`: `owner_id` NULL for the platform, `name` unique per owner across all
  kinds and matching `^[a-z0-9]+(-[a-z0-9]+)*$` (so no double hyphens), at most 100 characters,
  `kind` in `kata|attempt|workspace|persona|agent`, `visibility` in `signed_in|private`,
  `pushed_at`). A git binary (`backend/cmd/git`, package `backend/internal/gitserver`) serving
  `https://www.<domain>/git/<owner>/<name>.git` through `git http-backend`; it is the only process
  that touches repository files (`<KATALOG_GIT_REPO_ROOT>/<repository id>.git`). Permissions in the
  api (`backend/internal/repos/access.go`): `CanRead` (a `signed_in` repo: any active user; a
  `private` one: the owner) and `CanWrite` (the owner; admins for platform repos). The **push policy**
  `repos.Policy` (`backend/internal/repos/policy.go`) with three extension points:
  `Protect(kind, pattern)` (refs that may be created by a push but never moved or deleted; patterns
  use `path.Match`, where `*` does not cross `/`), `AddRule(func(ctx, Push) []Rejection)` (runs in
  the pre-receive hook, before any ref moves; any rejection rejects the whole push, and each reason
  is printed to the pusher as `remote: katalog: <ref>: <reason>`) and `OnPushed` (post-receive).
  `repos.Service` has `Create(ctx, owner, name, kind, vis)` (inserts the row and asks the git binary,
  `PUT /internal/v1/repos/{id}`, to `git init --bare --initial-branch=main`, all in one transaction),
  `Lookup(ctx, ownerSegment, name)` and `CloneURL(ownerSegment, name)`. Internal endpoints live under
  `/internal/v1/` behind the shared secret `KATALOG_INTERNAL_SECRET` (`httpx.InternalOnly`). L1's
  design notes that "server-side git commands that later changes run directly (e.g. L3 setting a
  `submission/N` tag with `git update-ref`) do not run these hooks, which is what they want".
- **L2 `kata-catalogue`** (`openspec/changes/kata-catalogue/`). A kata is a repository of kind
  `kata` plus a row in `katas` (same id) pointing at its latest version; each published **version**
  is a tag `vMAJOR.MINOR.PATCH` and a row in `kata_versions` (`00006_katas.sql`: `kata_id`, `major`,
  `minor`, `patch`, `commit_sha`, `manifest jsonb` holding the whole manifest, resolved instruction
  texts). Published versions never change and are never deleted. Drafts (no version yet) are private.
  `backend/internal/katas` exports `Kata`, `KataVersion`, `ParseVersion("v1.2.0")`. The git binary
  gains read endpoints (`refs`, `tree`, `blobs`) and the error `repos.ErrNotCommit`.
- **The example kata** `examples/katas/go-worker-pool/` (seeded in development as the platform kata
  `katalog/go-worker-pool` by `development/dev seed`) has three objectives, `bounded-concurrency`,
  `all-results` and `clean-cancellation`. The worked example below uses it.
- **API conventions** (`backend/internal/httpx`, platform spec): JSON, camelCase, error envelope
  `{"error":{"code","message"}}`, unknown body fields rejected with 400 `bad_request`, lists keyed by
  id with `after` and `limit` (1–100, default 50). Requests are authenticated by session cookie or
  bearer token (`identity.UserFrom(ctx)`, `identity.RequireUser`); a bearer token needs scope
  `katalog` for the api and `git:write` to push.
- **Migrations** `00001`–`00006` exist. This change takes **`00007_attempts.sql`**.

Vocabulary, explained once (the kata-library proposal's table, made concrete):

- **Attempt**: Bob working through `alice/go-worker-pool` at `v1.0.0`. One attempt is one repository
  of kind `attempt`, owned by Bob, e.g. `/git/bob/go-worker-pool-1.git`. He clones it into
  `attempts/go-worker-pool-1/` of a workspace (L5), or anywhere else.
- **Attempt branch**: the branch `main` of the attempt repository. It starts at the version's commit;
  Bob's commits go on top of it.
- **Saving work**: any `git push` to the attempt. It changes nothing in the database except the
  repository's `pushed_at` (L1), which feeds "last activity".
- **Submission**: Bob saying "judge this commit". One row in `submissions` and one lightweight tag
  (a ref pointing straight at a commit) `refs/tags/submission/<n>` in the attempt repository, set by
  the server. `n` counts per attempt from 1.
- **Review**: one judgement of one submission, with a **reviewer kind** (`ai`: the learner's AI tool,
  posting with the learner's token; `human`: a person, today only the kata's author; `server_ai`:
  later, the server's own AI), a **verdict** (`passed` or `needs_work`), a result per objective and a
  summary.
- **Objective**: an entry of the version's manifest `objectives` list (`id`, `title`, `checks`).
  K1 says an objective's `id` identifies it across versions, and the list is an unordered set.
- **Deciding review** of a submission: the one review that counts for status and progress when a
  submission has several (Decision 8).
- **Progress**: `met` of `total`, where `total` is the number of objectives of the attempt's version
  and `met` is how many the deciding review of the latest reviewed submission marked as met.
- **Trust**: how much a review can be relied on, derived from its kind: `ai` → `self_reported`,
  `human` → `reviewer` (as trusted as the person), `server_ai` → `trusted`. Not stored.

## Goals / Non-Goals

**Goals:**

- A learner starts, saves, resumes and submits an attempt with nothing but the API and `git`.
- A submission is a fact the learner cannot rewrite: the tag cannot be moved, deleted or forged.
- Reviews from the learner's AI tool are recorded per objective, so progress and status follow
  without anyone maintaining them by hand.
- Several attempts at the same kata, by the same learner, are possible and readable.
- The git binary stays generic: its new operations are "fetch a commit from another repository" and
  "create a ref", nothing attempt-specific.
- An end-to-end test with the real `git` client covers start → clone → push → submit → review →
  fix → submit → passed, plus the refused tag push.

**Non-Goals:**

- The CLI (`katalog start/resume/submit/review post`, L6) and MCP tools and workspace skills (L5).
- Questionnaires; a human-review web UI; mentors or peers as reviewers; server-side AI reviews.
- Abandoning, deleting, renaming or transferring attempts; moving an attempt to a newer version.
- Spoiler protection (decided against in the kata-library proposal).
- Events for scoring.

## Worked example: Bob takes `go-worker-pool`

Alice has published `alice/go-worker-pool` `v1.0.0` (L2), whose tagged commit is `7d1e04…`. Bob is
signed in and has a personal access token with scopes `katalog git:write`.

**1. Start the attempt.**

```
POST /api/v1/attempts
Authorization: Bearer katalog_pat_Bq8…
{"kata":"alice/go-worker-pool"}
```

The api looks the kata up (`repos.Lookup("alice","go-worker-pool")`, kind `kata`, published),
takes its latest version `v1.0.0`, picks the name `go-worker-pool-1` (Bob has no repository named
`go-worker-pool-<n>` yet), and calls `repos.Service.Fork`, which in one database transaction inserts
the repository row (owner Bob, kind `attempt`, visibility `signed_in`), asks the git binary to
create the bare repository (`PUT /internal/v1/repos/0193d1…`) and then to seed it:

```
POST /internal/v1/repos/0193d1…/fetch
{"source":"0193c2d8…","object":"7d1e04…","ref":"refs/heads/main"}
```

The git binary runs, inside Bob's new repository, `git fetch --no-tags --no-write-fetch-head
<root>/0193c2d8….git 7d1e04…` (which copies the commit and its ancestors) and creates
`refs/heads/main` at `7d1e04…`. Then the api inserts the `attempts` row. Answer, 201:

```json
{"id":"0193d1…","learner":"bob",
 "kata":{"owner":"alice","name":"go-worker-pool","title":"Worker pool with channels"},
 "version":"v1.0.0","name":"go-worker-pool-1","branch":"main",
 "cloneUrl":"https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git",
 "status":"in_progress","progress":{"met":0,"total":3},
 "startedAt":"2026-11-26T08:00:00Z","lastActivityAt":"2026-11-26T08:00:00Z","passedAt":null,
 "submissionCount":0,
 "objectives":[{"id":"bounded-concurrency","title":"At most N jobs run at the same time","met":null}, …],
 "submissions":[]}
```

**2. Clone and save work.**

```
git clone https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git attempts/go-worker-pool-1
# … edits pool.go …
git commit -am "WIP: workers"            # 9f8e7d…
git push                                  # saves work; nothing is submitted
```

The push goes through L1's hooks: the attempt rule (Decision 6) finds no `submission` ref and says
nothing; post-receive sets `pushed_at`, so `lastActivityAt` moves.

**3. Try to cheat the tag.** `git tag submission/1 && git push origin submission/1`:

```
remote: katalog: refs/tags/submission/1: submission tags are set by the server; submit with katalog submit
 ! [remote rejected] submission/1 -> submission/1 (pre-receive hook declined)
```

**4. Submit.** Bob commits again (`a1b2c3…`), pushes, and submits:

```
POST /api/v1/attempts/0193d1…/submissions
{"commit":"a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"}
```

The api locks the attempt row, computes `n = 1`, and asks the git binary:

```
POST /internal/v1/repos/0193d1…/refs
{"ref":"refs/tags/submission/1","object":"a1b2c3d4…","reachableFrom":"refs/heads/main"}
```

which checks that `a1b2c3…` is a commit (`git cat-file -t`) and an ancestor of (or equal to) `main`
(`git merge-base --is-ancestor`), then creates the tag (`git update-ref --stdin` with
`create refs/tags/submission/1 a1b2c3…`). The api inserts the submission and recomputes the attempt:
status `submitted`. Answer, 201:

```json
{"id":"0193d4…","number":1,"tag":"submission/1","commit":"a1b2c3d4…",
 "submittedAt":"2026-11-26T09:12:00Z","reviews":[]}
```

Had Bob submitted a commit he had not pushed: 422 `unknown_commit`. A commit only on another branch:
422 `commit_not_on_branch`.

**5. AI review: 2 of 3.** Bob's AI tool, following the workspace's skill, reads the version's checks
(`GET /api/v1/katas/alice/go-worker-pool/versions/v1.0.0`), judges the code and posts with Bob's
token:

```
POST /api/v1/submissions/0193d4…/reviews
{"reviewerKind":"ai","verdict":"needs_work",
 "objectives":[
   {"id":"bounded-concurrency","met":true},
   {"id":"all-results","met":true},
   {"id":"clean-cancellation","met":false,
    "comment":"After ctx is cancelled the feeder goroutine blocks on the jobs channel forever."}],
 "summary":"Workers and result ordering are right; cancellation leaks the feeder goroutine."}
```

201 with the review, `"reviewer":"bob"`, `"trust":"self_reported"`, `"met":2,"total":3`. The
attempt is now `needs_corrections` with progress `2 of 3`. The dashboard (L5/frontend) shows exactly
that.

**6. Fix and submit again.** Bob fixes the leak, commits `d4e5f6…`, pushes, submits →
`submission/2`, status `submitted` (the latest submission has no review yet; progress still shows
`2 of 3` from submission 1, the latest *reviewed* one).

**7. Passed.** The AI posts `verdict: passed` with all three objectives met. Status `passed`,
progress `3 of 3`, `passedAt` set. The attempt moves from Bob's "open" to his "completed" list
(`GET /api/v1/attempts?state=completed`).

**8. The author's view.** Alice requests `GET /api/v1/katas/alice/go-worker-pool/attempts`:
`{"started":1,"passed":1,"attempts":[{…"learner":"bob","status":"passed"…}]}`. She may also post a
`human` review on `submission/2`; it then becomes that submission's deciding review (Decision 8).

**9. Later.** Bob starts a second attempt at the same kata to practise again: it becomes
`/git/bob/go-worker-pool-2.git`. If Alice publishes `v1.1.0` meanwhile, Bob can bring it into his
first attempt himself (Decision 11).

## Decisions

### 1. One repository per attempt, work on `main`

Each attempt is its own repository of kind `attempt`, owned by the learner. Its attempt branch is
`main`, the branch L1 initialises every repository with, so a plain `git clone` checks it out.

Why:

- **The workspace layout of the proposal is "attempts are cloned folders"**: `attempts/go-channels/`
  is one clone with its own history. One repository per attempt is exactly one folder per attempt;
  `katalog resume` is a plain `git clone`.
- **Submission tags need no namespace per attempt**: `submission/1` is unambiguous inside one
  repository.
- **Per-attempt facts live on the repository**: `pushed_at` is the attempt's last push; the clone URL
  is the resume information.

Rejected:

- **One fork per learner and kata, one branch per attempt** (the proposal's first sketch: "several
  attempts are just several branches"). A resume would clone every attempt of that kata, submission
  tags would need the branch in their name (`submission/attempt-2/1`), `pushed_at` would no longer
  tell which attempt was worked on, and permissions are per repository anyway, so a branch buys no
  isolation.
- **Branch named `attempt`**: costs a `-b attempt` on every clone (or a HEAD pointing at it) and
  confuses tools expecting `main`, for no gain inside a repository that holds only this attempt.

### 2. Naming: `<kata name>-<n>`

The repository is named after the kata plus the next free number among the learner's repositories
of that shape: `go-worker-pool-1`, `go-worker-pool-2`, … The api finds the highest existing number
with

```sql
SELECT name FROM repositories WHERE owner_id = $1 AND name ~ ('^' || $2 || '-[0-9]+$')
```

(`$2` is a repository name, so it contains only `[a-z0-9-]` and is safe inside the regex), takes the
maximum plus one, and on `repos.ErrExists` (a concurrent start, or a non-attempt repository that
happens to have that name) retries with the next number, at most 5 times. The base is the kata name cut to
94 characters with a trailing hyphen dropped, which leaves room for `-99999` within L1's 100. Katas of different
owners with the same name share the sequence (`alice/go-worker-pool` → `go-worker-pool-1`,
`carol/go-worker-pool` → `go-worker-pool-2`); the API says which kata an attempt belongs to.

Why: readable in URLs and as a folder name (`attempts/go-worker-pool-1/`), valid under L1's name
rule, and the server always finds a free name, so starting never fails on a collision.

Rejected:

- **`<kata owner>--<kata name>`**: `--` violates L1's name rule (single hyphens only), and it allows
  only one attempt per kata.
- **`<kata owner>-<kata name>`**: ambiguous (`alice-x-y` could be `alice/x-y` or `alice-x/y`) and still
  one attempt per kata.
- **`attempt-<short id>`** (`attempt-0193d1f2`): unique and boring, but the learner cannot tell
  their folders apart without the API.
- **A separate URL namespace** (`/git/bob/attempts/go-worker-pool/2`): breaks L1's
  `/git/<owner>/<name>.git` scheme, which every component already parses.

Accepted cost: attempt names share the learner's namespace with their own katas, so Bob cannot later
create a kata named `go-worker-pool-1` (409 `repository_exists`, as for any taken name). Names ending
in `-<n>` are unusual for katas.

### 3. Seeding: the git binary fetches one commit from another repository

New internal endpoint on the git binary, `POST /internal/v1/repos/{id}/fetch`, behind the shared
secret:

```json
{"source":"<repository id>","object":"<full commit id>","ref":"refs/heads/main"}
```

1. `{id}` and `source` parse as UUIDs and both repositories exist on disk, else 404 `not_found`.
2. `object` is a full lowercase hex object id (40, or 64 for SHA-256), else 400 `bad_request`.
   `ref` passes the ref rules of Decision 5, else 400.
3. In the source: `git cat-file -t <object>` must print `commit`, else 422 `not_a_commit`.
4. In the target (`GIT_DIR=<root>/<id>.git`, L1's hermetic config env, 60 s context):
   `git fetch --no-tags --no-write-fetch-head <root>/<source>.git <object>`. Fetching a commit by
   id that no ref points at directly works because protocol v2, git's default since 2.26, accepts
   wants of reachable objects; a version's commit is always reachable from its tag. (Verified with
   git 2.56 on a non-tip commit; the test covers it.) `// ponytail:` if a git version ever refuses,
   add `--upload-pack='git -c uploadpack.allowAnySHA1InWant=true upload-pack'`.
5. Create `ref` at `object` exactly as the refs endpoint does (Decision 5): 201 when created, 200
   when it already points at `object`, 409 `ref_exists` when it points elsewhere.

Answer `{"ref":"refs/heads/main","object":"7d1e04…","created":true}`.

On the api side, `backend/internal/repos/fork.go`:

```go
// Fork creates a repository like Create and seeds ref branch "main" with commit and its history
// from source, all inside Create's transaction.
func (s *Service) Fork(ctx context.Context, owner *identity.User, name string, kind Kind,
    vis Visibility, source *Repository, commit string) (*Repository, error)
```

It is `Create` with one more git call before the commit; a failed fetch rolls back the row (the empty
directory the PUT created stays, invisible and harmless, as L1 already accepts). Transport errors
and 5xx map to `ErrGitUnavailable`; a 404 or 422 from the git binary is a bug or a corrupted
repository (the api passes a version's stored commit) and becomes a plain error (500). The fetch
call uses a 60 s timeout. `// ponytail:` a DB transaction held across two git calls, up to 70 s;
fine at this scale, and the same trade-off L1 made for one call.

Deviation (implementation): the `attempts` row is inserted by `Start` after `Fork`'s transaction
has committed, not inside it, so `Fork` stays a plain `repos` call that knows nothing about
attempts. If that insert fails, an attempt repository without an `attempts` row remains (a
`ponytail:` comment in `start.go` names it); its owner can still clone it, and a new start takes
the next number. Also, `Start` answers 404 for any `private` kata (a draft), even when the caller is
its author: `repos.CanRead` alone would let the author start an attempt at their own draft, which
the spec ("a draft … 404") forbids.

Why a fetch and not a copy of the whole repository: the attempt gets the kata's history up to that
version (the learner can `git log` how the author built the starter files), but none of the author's
later commits, other branches or tags.

Rejected:

- **`git clone --bare` of the kata** into the new directory: brings every branch and tag of the
  author's repository, including unpublished work on `main` after the version.
- **Alternates** (the attempt borrows objects from the kata repository through
  `objects/info/alternates`): saves disk, but the attempt then breaks if the kata repository is ever
  repacked, moved or deleted, and a backup of one repository is no longer self-contained.
- **The api pushes the commit** (`git push` from the kata into the attempt): the api would need git
  and the volume; and a push would run the hooks without a pushing user.
- **Seeding lazily on the learner's first clone**: the clone of an empty repository confuses tools,
  and the server would need a "not yet seeded" state.
- **Squashing the version into one fresh commit** (no author history): loses the history for no
  gain, and then `git merge v1.1.0` from upstream (Decision 11) has no common ancestor.

### 4. Visibility: `signed_in`, no spoiler protection

Attempt repositories are created `signed_in`: any signed-in user can clone them and read their
submissions and reviews through the API, as the kata-library proposal decided ("copying only cheats
yourself"). Only the learner can push (L1's `CanWrite`: the owner).

Rejected: private attempts until passed, or a per-kata author setting: both add access rules for
little gain (proposal). Rejected: private attempts with the kata's author as extra reader: L1 has no
per-repository reader lists.

### 5. Submitting: the server creates the tag with `create-ref`

New internal endpoint on the git binary, `POST /internal/v1/repos/{id}/refs`:

```json
{"ref":"refs/tags/submission/1","object":"<full commit id>","reachableFrom":"refs/heads/main"}
```

Input rules, checked before any command (all values end up in argv):

- `{id}` a UUID of an existing repository, else 404 `not_found`.
- `object` full lowercase hex, else 400 `bad_request`.
- `ref` and the optional `reachableFrom` start with `refs/heads/` or `refs/tags/`, contain no `..`,
  and pass `git check-ref-format`, else 400.

Then:

1. `git cat-file -t <object>` must print `commit`; an unknown object or another type → 422
   `not_a_commit`.
2. With `reachableFrom`: `git merge-base --is-ancestor <object> <reachableFrom>`; exit 1, or a
   missing `reachableFrom` ref → 422 `not_reachable`.
3. If `git rev-parse --verify --quiet <ref>` resolves: same object → 200 `created:false`; another →
   409 `ref_exists`.
4. `git update-ref --stdin` with the line `create <ref> <object>` (create-only: fails if the ref
   appeared meanwhile, in which case step 3 runs again for the answer); success → 201
   `{"ref","object","created":true}`.

`update-ref` run by the git binary itself does not go through `receive-pack`, so no hooks run: the
protection of Decision 6, which forbids pushes from creating these tags, does not stop the server.

`repos.Service.CreateRef(ctx, repoID, ref, object, reachableFrom string) (created bool, err error)`
maps 422 `not_a_commit` → `ErrNotCommit` (L2's), 422 `not_reachable` → `ErrNotReachable`, 409 →
`ErrRefExists`, transport errors and 5xx → `ErrGitUnavailable`.

The api's submit (`attempts.Service.Submit`):

1. `commit` must be a full lowercase hex object id (400 `bad_request`: "commit must be a full
   commit id; use git rev-parse HEAD"). Abbreviated ids are refused because they are ambiguous and
   only the client's repository can expand them.
2. In a transaction: `SELECT … FROM attempts WHERE id = $1 FOR UPDATE` (serialises submissions and
   reviews of one attempt); unknown or unreadable → 404; caller not the learner → 403 `forbidden`.
3. Commit already submitted in this attempt → 409 `already_submitted` ("already submission 1").
4. `n = max(number) + 1`; `CreateRef(repo, "refs/tags/submission/<n>", commit, "refs/heads/main")`:
   `ErrNotCommit` → 422 `unknown_commit` ("push the commit first"); `ErrNotReachable` → 422
   `commit_not_on_branch` ("the commit is not on main; push it to main first");
   `ErrRefExists` → try `n + 1` (at most 3 times); `ErrGitUnavailable` → 503 `git_unavailable`.
5. Insert the submission, recompute the attempt (Decision 8), commit.

If the transaction fails after the tag was created, the tag stays without a row. A retry with the
same commit gets 200 from step 3 of the git side for the same number and heals it; a different
commit skips to the next free number (`ErrRefExists`). `// ponytail:` such a stray tag points at a
pushed commit of the learner's own and harms nothing; no cleanup job.

Why "reachable from `main`": a submission should be something the learner's history contains, not
a commit on a throwaway branch, and the check costs one command. The learner may later rewrite or
force-push `main`; the tag keeps the submitted commit alive, and the reviews stay attached to it.

Rejected: **the learner's own tag or a commit message convention** (proposal: movable, deletable,
easy to get wrong). Rejected: **annotated tags** carrying the submission time: a tag object needs a
tagger identity and adds nothing the `submissions` row lacks. Rejected: **submitting the branch
tip** (no commit in the request): racy with a concurrent push from another machine, and the client
always knows which commit it means.

### 6. Protecting `submission` tags

`attempts.New` registers on `reposSvc.Policy`:

```go
policy.Protect(repos.KindAttempt, "refs/tags/submission/*") // moves and deletes (L1's reason)
policy.AddRule(s.submissionTagRule)                           // creations
```

`submissionTagRule` does nothing for other kinds. For an attempt repository it rejects every update
that **creates** `refs/tags/submission` itself or any ref starting with `refs/tags/submission/`,
with reason `submission tags are set by the server; submit with katalog submit`. Moves and deletes
are left to `Protect`, so each bad ref gets exactly one line. `refs/tags/submission` (without a
slash) must be refused too: if it existed as a ref, git could never create
`refs/tags/submission/1` (a ref cannot be both a file and a directory). Deeper names
(`refs/tags/submission/1/x`) are covered by the prefix test; `path.Match`'s `*` does not cross `/`,
which is why the rule uses a prefix rather than a second pattern.

Rejected: **the rule alone, rejecting moves and deletes too**: duplicates L1's protection and prints
two lines for a forced move.

### 7. Reviews: who may post which kind

| `reviewerKind` | Who may post | Trust (derived) |
|---|---|---|
| `ai` | only the learner (the attempt's owner), usually through their AI tool's token | `self_reported` |
| `human` | only users who may write the kata repository (`repos.CanWrite`: the author; admins for platform katas), never the learner | `reviewer` |
| `server_ai` | nobody through the API: 400 `invalid_review`, "reserved" | `trusted` (later) |

Every review stores `reviewer_id` (the user who posted it) and `reviewer_kind`. The API shows the
reviewer's current handle and the derived `trust`, never a stored trust value: when `server_ai`
arrives it is a new kind with its own trust, and nothing else changes (proposal).

Validation (400 `invalid_review` with a message naming the problem):

- `verdict` is `passed` or `needs_work`.
- `objectives` contains each objective id of the **attempt's version** exactly once: unknown ids,
  duplicates and missing ids are refused. A complete result per objective is what makes "2 of 3"
  well-defined.
- `comment` optional, at most 2 000 characters; `summary` required, 1 to 20 000 characters
  (Markdown, shown as text).
- `passed` requires every objective `met: true` ("a passing review must mark every objective met").
  `needs_work` with all objectives met is allowed (the reviewer may still want changes, e.g. style).

Reviews are immutable: no update or delete. A reviewer who changed their mind posts a new review.

Why the learner posts `ai` reviews: in the MVP the AI runs on the learner's machine, inside their
tool; it has only the learner's token. The kind makes the self-reporting explicit instead of
pretending otherwise.

Why the author for `human`: the kata-library proposal left "author, mentors, any peer who passed?"
open. The author is the one person whose judgement of their own kata needs no extra trust model.
Mentors and peers need a notion of qualification (passed the kata? invited?) and a UI; deferred.

Rejected: **any signed-in user may post `human` reviews**: anyone could mark anyone's attempt as
passed or failed. Rejected: **the learner may post `human` reviews of their own work**: a human
self-review is the same as `ai` without the AI; refused rather than mislabelled.

### 8. Deciding review, status and progress: derived, stored, recomputed

After every submission and every review the api recomputes three columns of the attempt from its
submissions and reviews, inside the same transaction, with the attempt row locked. The logic is a
pure function in `backend/internal/attempts/derive.go`:

1. **Deciding review of a submission**: among its reviews, the one with the highest rank
   (`human` 2, `ai` 1; `server_ai` will slot in when it exists), and among equal ranks the newest
   (`created_at`, then `id`). A submission without reviews has none.
2. **`passed_at`**: the earliest `created_at` among deciding reviews whose verdict is `passed`, over
   all submissions; NULL when there is none.
3. **`objectives_met`**: the deciding review's met count of the **latest reviewed submission**
   (highest number with a deciding review); 0 when none is reviewed.
4. **`status`**: `in_progress` when there are no submissions; else `passed` when `passed_at` is set;
   else `needs_corrections` when the latest submission's deciding review says `needs_work`; else
   `submitted` (the latest submission has no review yet).

Worked through the example: submission 1 with an `ai` `needs_work` (2 of 3) → `needs_corrections`,
2 of 3. Submission 2 arrives → `submitted`, still 2 of 3 (submission 1 is the latest reviewed).
`ai` `passed` on 2 → `passed`, 3 of 3. If Alice then posts a `human` `needs_work` on submission 2,
her review decides it, `passed_at` becomes NULL again and the status `needs_corrections`: the human
outranks the self-report.

Consequences, deliberately accepted:

- **Passed is not sticky against a higher-ranked verdict**, as above, but it is sticky against later
  submissions: once any submission's deciding review passed, the attempt stays `passed` even if the
  learner keeps polishing and a later submission gets `needs_work`. Progress then shows the latest
  reviewed submission (possibly lower than 3 of 3) while the status says `passed`. The dashboard
  shows both.
- **Total** is the number of objectives of the attempt's version (`jsonb_array_length` of the stored
  manifest's `objectives`), computed when read, not stored: versions never change.

Why store derived columns instead of computing on read: the lists (`GET /api/v1/attempts`, a kata's
attempts with "started / passed" counts) then are plain queries with `WHERE passed_at IS NULL` and
`count(*) FILTER (WHERE status = 'passed')`, and there is exactly one function that writes them.
Rejected: **computing status in SQL on every read** (window functions over submissions and reviews in
each list query): correct but hard to read and to test; the pure Go function is tested by a table.
Rejected: **storing status set by whoever acts** ("submit sets submitted, review sets the verdict"):
breaks as soon as reviews arrive out of order or several per submission.

**Last activity** is `GREATEST(attempts.updated_at, repositories.pushed_at)`: the recompute touches
`updated_at` on every submission and review, and L1 records every push. No observer is needed.

### 9. Data model: `00007_attempts.sql`

```sql
-- +goose Up
CREATE TABLE attempts (
    id              uuid        PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    kata_id         uuid        NOT NULL REFERENCES katas (id) ON DELETE RESTRICT,
    kata_version_id uuid        NOT NULL REFERENCES kata_versions (id) ON DELETE RESTRICT,
    status          text        NOT NULL CHECK (status IN ('in_progress', 'submitted', 'needs_corrections', 'passed')),
    objectives_met  integer     NOT NULL CHECK (objectives_met >= 0),
    passed_at       timestamptz,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    CONSTRAINT attempts_passed CHECK ((status = 'passed') = (passed_at IS NOT NULL))
);
CREATE INDEX attempts_kata_id_idx ON attempts (kata_id);

CREATE TABLE submissions (
    id         uuid        PRIMARY KEY,
    attempt_id uuid        NOT NULL REFERENCES attempts (id) ON DELETE CASCADE,
    number     integer     NOT NULL CHECK (number > 0),
    commit_sha text        NOT NULL CHECK (commit_sha ~ '^[0-9a-f]{40}([0-9a-f]{24})?$'),
    created_at timestamptz NOT NULL,
    updated_at timestamptz NOT NULL,
    CONSTRAINT submissions_number_key UNIQUE (attempt_id, number),
    CONSTRAINT submissions_commit_key UNIQUE (attempt_id, commit_sha)
);

CREATE TABLE reviews (
    id             uuid        PRIMARY KEY,
    submission_id  uuid        NOT NULL REFERENCES submissions (id) ON DELETE CASCADE,
    reviewer_id    uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    reviewer_kind  text        NOT NULL CHECK (reviewer_kind IN ('ai', 'human')),
    verdict        text        NOT NULL CHECK (verdict IN ('passed', 'needs_work')),
    objectives     jsonb       NOT NULL,
    objectives_met integer     NOT NULL CHECK (objectives_met >= 0),
    summary        text        NOT NULL,
    created_at     timestamptz NOT NULL,
    updated_at     timestamptz NOT NULL
);
CREATE INDEX reviews_submission_id_idx ON reviews (submission_id);

-- +goose Down
DROP TABLE reviews;
DROP TABLE submissions;
DROP TABLE attempts;
```

- **`attempts.id` is the repository's id**, like `katas.id` in L2: one attempt, one repository, no
  second key. The learner is the repository's `owner_id`; it is not repeated (attempts are never
  transferred). "My attempts" joins `repositories` on `owner_id`, which L1's unique
  `(owner_id, name)` index serves.
- **`kata_id` and `kata_version_id`**: the version decides the objectives; the kata is denormalised
  for the kata's attempt list and counts. `ON DELETE RESTRICT`: L2 never deletes versions, and a kata
  with attempts must not vanish silently when deletion arrives (L2 left this decision to L3).
- **`reviews.objectives`** is the posted array in a fixed order (sorted by objective id) as
  `[{"id":"all-results","met":true,"comment":"…"}]`; `objectives_met` is its count of `met: true`,
  stored for the derivation and the views. `server_ai` will need `reviewer_id` NULL and a new kind;
  a later migration relaxes both CHECKs.
- **No `status` on submissions**: a submission's state is its deciding review, computed when shown.

GORM models in `backend/internal/attempts/models.go`:

```go
type Attempt struct {
    db.Model                         // ID = the repository's id, set explicitly
    KataID        uuid.UUID `gorm:"type:uuid"`
    KataVersionID uuid.UUID `gorm:"type:uuid"`
    Status        Status
    ObjectivesMet int
    PassedAt      *time.Time
}
type Submission struct {
    db.Model
    AttemptID uuid.UUID `gorm:"type:uuid"`
    Number    int
    CommitSHA string
}
type ObjectiveResult struct {
    ID      string `json:"id"`
    Met     bool   `json:"met"`
    Comment string `json:"comment,omitempty"`
}
type Review struct {
    db.Model
    SubmissionID  uuid.UUID `gorm:"type:uuid"`
    ReviewerID    uuid.UUID `gorm:"type:uuid"`
    ReviewerKind  ReviewerKind
    Verdict       Verdict
    Objectives    []ObjectiveResult `gorm:"serializer:json;type:jsonb"`
    ObjectivesMet int
    Summary       string
}
```

Rejected: **a `review_objectives` table** (one row per objective result): nothing queries single
results; the array is written once and read whole.

### 10. HTTP API

All under `/api/v1`, signed-in only (`identity.RequireUser`; a bearer token needs scope `katalog`),
JSON, camelCase. An attempt or submission the caller may not read, or that does not exist, is 404
`not_found` (L1's rule: hidden looks like missing; attempts are `signed_in`, so in practice only
missing ones).

| Method and path | Who | Answer |
|---|---|---|
| `POST /attempts` | signed in | 201 attempt (detail) |
| `GET /attempts?state=open\|completed` | signed in, own attempts | 200 `{"attempts":[item…]}` |
| `GET /attempts/{id}` | signed in | 200 attempt (detail) |
| `POST /attempts/{id}/submissions` | the learner | 201 submission |
| `POST /submissions/{id}/reviews` | Decision 7 | 201 review |
| `GET /katas/{owner}/{name}/attempts` | signed in | 200 `{"started","passed","attempts":[item…]}` |

**Start.** Body `{"kata":"alice/go-worker-pool"}` or with `"version":"v1.0.0"`. `kata` is
`<owner>/<name>` with `<owner>` a handle (case-insensitive) or `katalog`. Errors: malformed `kata` or
`version` → 400 `bad_request`; kata unknown, not of kind `kata`, a draft, or the version not
published → 404 `not_found`; git hosting off or unreachable → 503 `git_unavailable`.

**Attempt item** (lists):

```json
{"id":"0193d1…","learner":"bob",
 "kata":{"owner":"alice","name":"go-worker-pool","title":"Worker pool with channels"},
 "version":"v1.0.0","name":"go-worker-pool-1","branch":"main",
 "cloneUrl":"https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git",
 "status":"needs_corrections","progress":{"met":2,"total":3},
 "startedAt":"…","lastActivityAt":"…","passedAt":null,"submissionCount":1}
```

`kata.title` is the title of the attempt's version. `cloneUrl`, `name` and `branch` are the resume
information: `katalog resume` (L6) runs `git clone <cloneUrl> attempts/<name>`.

**Attempt detail** adds `"objectives":[{"id","title","met"}]` (in manifest order, `met` from the
deciding review of the latest reviewed submission, `null` before any review) and
`"submissions":[submission…]` (by number ascending).

**Submission**: `{"id","number","tag":"submission/1","commit","submittedAt","reviews":[review…]}`
(reviews oldest first; in the detail the deciding one carries `"deciding":true`).

**Review**:

```json
{"id":"0193d5…","submissionId":"0193d4…","reviewerKind":"ai","reviewer":"bob",
 "trust":"self_reported","verdict":"needs_work","met":2,"total":3,
 "objectives":[{"id":"all-results","met":true},{"id":"bounded-concurrency","met":true},
               {"id":"clean-cancellation","met":false,"comment":"…"}],
 "summary":"…","createdAt":"…","deciding":true}
```

(`deciding` only inside an attempt detail; the 201 answer of a POST omits it.)

**My attempts**: the caller's attempts, ordered by last activity, newest first; `state=open` →
`passed_at IS NULL`, `completed` → `IS NOT NULL`, absent → both, anything else 400 `bad_request`.
`// ponytail:` no paging; a learner has dozens of attempts, not thousands. Add `after`/`limit` when
one does.

**A kata's attempts**: the kata lookup is L2's (drafts 404 for non-writers). `started` is the number
of attempts at the kata (any version), `passed` those with `passed_at` set; the list pages by `after`
(an attempt id) and `limit` (1–100, default 50), newest attempt first (`attempts.id DESC`), like
L2's catalogue. Visible to every signed-in user, like the attempts themselves.

Rejected: **attempts addressed by `<learner>/<name>`** (mirroring katas): attempts are referred to by
the API, CLI and MCP tools far more than typed, and an id survives a handle rename. The clone URL
still has the readable path. Rejected: **a separate `GET /attempts/{id}/resume`**: it would return
three fields every attempt already carries. Rejected: **the counts inside L2's kata detail**: would
modify the `katas` spec of a change not yet archived, and costs two counts on every anonymous kata
page view; the author's dashboard calls this endpoint.

### 11. New kata versions: the learner merges upstream

When Alice publishes `v1.1.0`, nothing happens to existing attempts. A learner who wants it runs in
their clone:

```
git remote add upstream https://www.katalog.acmealias.org/git/alice/go-worker-pool.git
git fetch upstream tag v1.1.0
git merge v1.1.0          # or: git rebase v1.1.0
git push
```

This works because the attempt contains the kata's history up to `v1.0.0` (Decision 3), so `v1.1.0`
shares an ancestor with it. The attempt's recorded version stays `v1.0.0`: its objectives (and so
"of 3") and all reviews keep referring to `v1.0.0`, as the proposal requires ("old submissions keep
their reviews against the old version"). Pushing the fetched `v1.1.0` tag into the attempt is
allowed; only `submission` tags are guarded.

`// ponytail:` no "move my attempt to v1.1.0" endpoint; when it exists it updates
`kata_version_id` and the workspace skill offers it after a merge. Starting a new attempt at
`v1.1.0` is the alternative today.

### 12. Code layout and wiring

One package, `backend/internal/attempts/`, holds attempts, submissions and reviews (two spec
capabilities, one tightly coupled data model: a review's validation needs the attempt's version,
and recomputing an attempt needs its reviews). `attempts.New(gdb, reposSvc)` registers the policy
hooks of Decision 6; `attempts.Mount(api, svc)` registers the routes. `cmd/api/main.go` creates it
after `katas.New`. The package reads `katas.Kata` and `katas.KataVersion` rows directly with GORM
and uses `katas.ParseVersion`; it does not call the katas service.

### 13. Testing

- **`attempts` derive** (`derive_test.go`, no database): table over submissions and reviews:
  none → `in_progress` 0; unreviewed → `submitted`; `ai` `needs_work` 2/3 → `needs_corrections` 2;
  second submission unreviewed → `submitted` 2; `ai` `passed` → `passed` 3 with its time; `human`
  `needs_work` after `ai` `passed` on the same submission → `needs_corrections`, `passed_at` NULL;
  `ai` after `human` on the same submission → the human still decides; passed then later
  `needs_work` on a newer submission → still `passed`, met from the newer one; ties broken by
  `created_at` then id.
- **`attempts` names** (`names_test.go`): base for short and 100-character kata names (cut, no
  trailing hyphen), next number from a set of existing names (`go-worker-pool-1`,
  `go-worker-pool-10`, `go-worker-pool-x` ignored).
- **`gitserver` write endpoints** (`write_test.go`, real `git`, fails without it): a source bare
  repo built with plumbing with three commits on `main` and a tag on the middle one; fetch of the
  middle commit (not a tip) into a fresh repo → 201, `main` there is that commit, its parent is
  present, the third commit and the tag are absent; repeat → 200 `created:false`; repeat with
  another commit → 409; unknown source → 404; a tree id → 422; bad object/ref → 400. Refs: create
  tag reachable from `main` → 201; same again → 200; other object → 409; commit not on `main` → 422
  `not_reachable`; unknown object → 422 `not_a_commit`; `reachableFrom` missing → 422; ref without
  `refs/heads/` or `refs/tags/`, with `..` or failing `check-ref-format` (`refs/tags/a..b`,
  `refs/tags/x.lock`) → 400; no secret → 401.
- **`repos` fork** (`fork_test.go`, `dbtest`, fake git binary): `Fork` sends PUT then fetch with the
  right body and keeps the row; fetch 503 or transport error → `ErrGitUnavailable` and no row;
  `CreateRef` maps 201/200/409/422/5xx.
- **`attempts` service** (`dbtest`, fake git binary recording calls; katas and versions inserted
  directly): start picks `-1`, then `-2`, skips a colliding non-attempt repo, default and explicit
  version, draft → not found, unknown version → not found; submit: not learner → forbidden, short id
  → bad request, already submitted, `ErrNotReachable`/`ErrNotCommit` mapping, `ErrRefExists` →
  next number, status after submit; review: permission matrix of Decision 7, every validation rule,
  status and progress after review; push rule: creation of `refs/tags/submission/1`,
  `refs/tags/submission`, `refs/tags/submission/1/x` rejected in attempt repos, not in kata repos,
  branches and other tags pass.
- **`attempts` handlers** (`handlers_test.go`): JSON shapes of the three objects; `state` filter and
  bad value; order by last activity; detail with `deciding`; kata attempts counts and paging;
  anonymous 401 everywhere; 404 for unknown ids and for a draft kata's attempts list.
- **End-to-end** (`e2e_test.go`, real `git`, real `gitserver`, real `repos`, `katas` and `attempts` on
  `dbtest`, the hook being the test binary itself as in L1 and L2): the worked example. Alice
  creates and publishes a kata from a copy of `examples/katas/go-worker-pool/`; Bob starts an
  attempt, clones (`main` is the version commit), pushes a WIP commit, pushing `submission/1` is
  rejected with the reason line, submitting an unpushed commit → 422 `unknown_commit`, submitting
  the pushed commit → `git ls-remote` shows `refs/tags/submission/1`; `ai` review `needs_work` 2/3
  → `needs_corrections`; fix, push, submit → `submission/2`; force-pushing `submission/1` to another
  commit is rejected with `protected ref`; `ai` review `passed` → `passed`; a second attempt is
  `go-worker-pool-2`; Alice's attempts list shows `started` 2, `passed` 1; Alice publishes `v1.1.0`,
  Bob fetches it from upstream into his first attempt and merges it, and the push is accepted.

## Risks / Trade-offs

- **[Self-reported reviews can be faked]** → by design (honour system); the kind and trust are shown
  everywhere, and a human review outranks the AI's. Server-side AI reviews come later as a new kind.
- **[Transactions held across git calls]** (start: up to ~70 s; submit: one short call) → same
  trade-off as L1, fine at this scale; a slow fetch delays only that learner.
- **[Stray submission tags]** after a failed transaction → harmless (Decision 5), healed by a retry.
- **[Attempt names occupy the learner's namespace]** → names ending in `-<n>` rarely collide with a
  kata the learner wants to create; the 409 explains it.
- **[Disk use]** each attempt stores a copy of the kata's history → katas are small text projects;
  L1's push limit bounds them. Alternates were rejected for robustness (Decision 3).
- **[`passed` with lower progress]** after later submissions → documented semantics (Decision 8);
  the dashboard shows both values.
- **[Fetch by commit id depends on protocol v2 behaviour]** → covered by a test with the real git on
  a non-tip commit; the fallback flag is named in the code.

## Migration Plan

Additive: one migration (`00007_attempts.sql`), new endpoints, two new internal endpoints on the git
binary, policy registrations. Deploy the git binary first or together with the api (starting an
attempt needs `fetch`; submitting needs `refs`; both fail with 503 `git_unavailable` or 500 against an
old git binary, nothing is corrupted). Rollback: goose down `00007` drops the three tables; attempt
repositories and their tags stay on disk and in `repositories` as plain repos of kind `attempt`.

## Open Questions

None blocking. Decided here for the owner's review: one repository per attempt named
`<kata>-<n>`, branch `main`, seeded with the kata's history up to the version; `signed_in`; full
commit ids for submissions, which must be on `main`; `ai` reviews only by the learner, `human` only
by the kata's writers and never the learner, `server_ai` reserved; reviews must cover every
objective and `passed` needs all met; a human review outranks AI reviews of the same submission;
`passed` survives later submissions but not a higher-ranked `needs_work`; no paging on my attempts;
no "move to new version" endpoint.
