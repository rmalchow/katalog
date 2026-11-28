## Context

### How a kata is stored and addressed today

A kata is two rows and a directory:

| Where | What | Example |
|---|---|---|
| `repositories` (`backend/migrations/00005_repositories.sql`) | `id`, `owner_id` (NULL = platform), `name`, `kind` = `kata`, `visibility` (`signed_in` or `private`) | `0193d1a2-…`, alice's id, `go-worker-pool`, `kata`, `signed_in` |
| `katas` (`00006_katas.sql`, plus `short_id` from `kata-short-ids`) | `id` = the repository's id, `latest_version_id`, `short_id` | `0193d1a2-…`, the id of `v1.1.0`, `7m3q9xk2` |
| git service volume (`development/data/git/` locally) | a bare repository named by the **id**, not the name (git-hosting "Repository storage") | `0193d1a2-….git` |

Every address is built from the owner's current handle (the *owner segment*, or `katalog` for platform
katas) and `repositories.name`: `/katas/alice/go-worker-pool` (web), `/api/v1/katas/alice/go-worker-pool`
(api), `/git/alice/go-worker-pool.git` (git). `repos.Service.Lookup(ctx, "alice", "go-worker-pool")`
resolves the handle to a user id and then selects the repository by `(owner_id, name)`, which is unique
(`repositories_owner_name_key UNIQUE NULLS NOT DISTINCT`, so two platform repositories cannot share a name
either).

Versions (`kata_versions`), attempts (`attempts.kata_id`, `attempts.kata_version_id`), search embeddings
(`kata_embeddings.kata_id`) and the Qdrant payload (`ownerId`, never the name) all point at the **id**.
Nothing but `repositories.name` holds the name. That is what makes a rename cheap.

### "Draft" is currently implemented as "private"

The katas spec defines a draft as "a kata without a published version", visible only to its writers. The
code takes a shortcut: a new kata's repository is created `private` (`katas.Service.Create`), the first
successful `Sync` flips it to `signed_in` (`sync.go`: `if repo.Visibility == private && len(known) > 0`),
and everywhere a draft must be recognised, the code tests visibility:

- `isDraft(r) = r.Visibility == repos.VisibilityPrivate` in `backend/internal/katas/handlers.go`, used by
  `find` (hide drafts from non-writers) and `detail` (`draft` flag);
- `Draft: row.Visibility == repos.VisibilityPrivate` in `views.go` (catalogue rows);
- the catalogue `WHERE r.visibility = 'signed_in' OR (r.visibility = 'private' AND <writer>)`;
- `backend/internal/attempts/start.go` refuses katas whose visibility is not `signed_in`;
- `backend/internal/attempts/handlers.go` (attempts of a kata) hides private katas from non-writers.

The owner's decision of 2026-11-28 ("published katas are not deleted, but the owner can set them to
private and back: the repository's visibility becomes `private`") breaks that equivalence: a private
published kata is not a draft. This change separates the two (Decision 3).

### The trigger

Five drafts of `smoke` (`cc-first-session`, `sdd-first-change`, `sdd-apply-archive`,
`git-change-branch-flow`, `sdd-shaping-to-changes`) were created by an agent, which then created five
more under new names because it could not rename. With this change the agent would run
`katalog kata rename claude-code-first-session` in `katas/cc-first-session/`, and the owner could clear
leftovers with `katalog kata delete smoke/sdd-first-change`.

### In-flight and draft changes touching the same specs

- `kata-short-ids` (proposed together with this change, archived first): modifies katas "Public
  metadata". This change does not modify that requirement; its "Private katas" rule narrows it the way
  "Drafts" already does. Its short-link handler shares the visibility check this change extends, so
  private katas' short links 404 for others without further work.
- `kata-files` (archived on 2026-11-28 while this change was written; its deltas are now in
  `openspec/specs/`): modified web-app "Kata page" and "Own katas page" and adds katas
  "Repository files". **This change modifies none of those.** The web additions are new requirements
  ("Kata danger zone", "Renamed kata addresses in the web app", "Private katas in the web app") that
  sit on the kata page as `kata-files` leaves it: a parent route with the tabs Overview and Files, the
  draft notice and the clone command, which is the current spec. "Repository files" already follows the repository's read permission, so private
  katas' files 404 for others with no change to its text.
- `questionnaires` (draft): also modifies mcp "Tools" and web-app "Attempt page" and reserves migration
  `00011`. This change modifies "Tools" against the current spec text; whichever of the two archives
  second must merge the tool list (`rename_kata` plus the questionnaire tools). For "Attempt page" this
  change uses an ADDED requirement instead, to avoid a second competing edit.
- `cli-self-update` and `kata-export` (drafts): both modify cli "Command-line client" (adding `update`
  and `kata export`). This change adds `kata rename` and `kata delete` to the same list, against the
  current text; the later archive merges the list.

## Goals / Non-Goals

**Goals:**

- Owners (writers: the owner, or admins for platform katas) can rename any of their katas and delete
  drafts, from the api, the CLI, the web, and rename also from MCP.
- Old api paths and old clone URLs keep working after a rename, until the owner reuses the name.
- Owners can withdraw a published kata (make it private) without harming learners who started it, and
  publish it again later.
- Agents get a safe path: rename instead of creating duplicates; delete only with explicit `--yes`.

**Non-Goals:**

- Deleting published katas (settled: never).
- Redirects after handle changes (settled: none).
- Renaming attempt repositories (`go-worker-pool-1` keeps the old slug; cosmetic, settled in the
  proposal).
- Renaming the local folder of a clone.
- Visibility changes from the CLI or MCP (Decision 9).
- Live events for rename, delete or visibility changes.
- Transferring a kata to another owner.

## Decisions

### 1. One `PATCH` for name and visibility

```
PATCH /api/v1/katas/smoke/cc-first-session
{"name": "claude-code-first-session"}

PATCH /api/v1/katas/alice/go-worker-pool
{"visibility": "private"}
```

Both fields are optional, at least one is required (otherwise 400 `bad_request`, as is any visibility
other than `private`/`signed_in`, and unknown fields per platform "API conventions"). Both are applied in
one transaction. The answer is the kata (`Detail`, now with `visibility`), status 200, under its new
name. Permission: like `sync`: non-readers get 404 (`find`), readers who may not write get 403
`forbidden`. Renaming to the current name and setting the current visibility are no-ops.

Rejected: `POST /api/v1/katas/{owner}/{name}/rename` and `/visibility` action endpoints. More
endpoints for what are two fields of one resource; `PATCH /api/v1/me` already sets fields this way.

### 2. Redirects: a table of old names, keyed by owner id

```sql
-- +goose Up
CREATE TABLE repository_redirects (
    id            uuid        PRIMARY KEY,
    owner_id      uuid        REFERENCES users (id) ON DELETE CASCADE,       -- NULL: platform
    name          text        NOT NULL CHECK (name ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(name) <= 100),
    repository_id uuid        NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL,
    updated_at    timestamptz NOT NULL,
    CONSTRAINT repository_redirects_owner_name_key UNIQUE NULLS NOT DISTINCT (owner_id, name)
);
CREATE INDEX repository_redirects_repository_id_idx ON repository_redirects (repository_id);
-- +goose Down
DROP TABLE repository_redirects;
```

A UUID primary key per platform "Persistence conventions" (`owner_id` cannot be part of a primary key
because it is NULL for platform repositories).

Worked example, one owner, three operations:

| Step | `repositories` (alice) | `repository_redirects` (alice) |
|---|---|---|
| start | `go-worker-pool` (id R) | — |
| rename to `go-bounded-workers` | `go-bounded-workers` (R) | `go-worker-pool` → R |
| rename to `go-workers` | `go-workers` (R) | `go-worker-pool` → R, `go-bounded-workers` → R |
| create new kata `go-worker-pool` (id S) | `go-workers` (R), `go-worker-pool` (S) | `go-bounded-workers` → R (the `go-worker-pool` redirect *lapsed*) |

Rules, all in `backend/internal/repos` inside the transaction that changes `repositories`:

- **Rename**: lock the repository row; delete any redirect `(owner_id, new name)`; insert the redirect
  `(owner_id, old name) → id`; update `name`. A unique violation on the repository update answers 409
  `repository_exists`. Redirects point at the id, so a chain of renames needs no rewriting (step 3).
- **Lapse**: `repos.Service.create` (used by katas, attempts, workspaces and the platform seed) deletes
  the redirect `(owner_id, name)` before inserting. So the invariant holds: no redirect shares an owner
  and name with an existing repository, and a lookup never has to choose.
- **Delete**: `ON DELETE CASCADE` removes a deleted repository's redirects.
- **Keyed by `owner_id`, not by handle.** `Lookup` resolves the handle first, so after `alice` becomes
  `alicia`, `/git/alicia/go-worker-pool.git` redirects (same owner id) and `/git/alice/…` answers 404
  because `alice` resolves to nobody. That is exactly the settled "no redirects for handle renames":
  handle changes stay 404, kata renames redirect under the current handle.

Rejected:

- **Keeping old names in a column of `repositories`** (`previous_names text[]`). Lookups by old name
  would need an array index, and the lapse rule a scan across every repository of the owner.
- **Keying by handle.** Would make handle renames half-redirecting (old handle + old name redirects,
  old handle + current name 404), which is confusing and contradicts the settled decision.
- **Never lapsing.** The owner could then never reuse a name, or a reused name would be shadowed by an
  old redirect. GitHub lapses redirects the same way.
- **Reusing short ids for redirects** (`/katas/alice/old` → look up the short id → redirect). Short ids
  identify katas, not names; there would still have to be a record of which old name belonged to which
  kata. The two mechanisms stay independent; only the output of this change mentions the short link.

### 3. "Draft" means "no published version"; "private" means "repository visibility private"

| | `katas.latest_version_id` | `repositories.visibility` | Seen by others | `draft` | `visibility` |
|---|---|---|---|---|---|
| new kata | NULL | `private` | no | true | `private` |
| published | set | `signed_in` | yes | false | `signed_in` |
| published, made private | set | `private` | no | false | `private` |

- `isDraft` becomes "has no latest version". `detail` already loads the `katas` row; catalogue rows
  select `k.latest_version_id IS NULL AS draft`.
- Visibility to others is decided by `repos.CanRead` alone, as the git service already does: `find`
  hides a kata the requester may not read (covers drafts and private katas), instead of testing
  `isDraft`.
- **First publish flips visibility exactly once.** `Sync` sets `signed_in` only when the kata had no
  latest version before this sync and has one after, in the same transaction as the
  `latest_version_id` update. Otherwise a push of `v1.2.0` to a private kata would silently make it
  public again (today's condition `private && len(known) > 0` would). Doing it in one transaction also
  closes today's small gap where a crash between the two updates would leave a published kata
  invisible with no later sync ever fixing it.
- **A draft's visibility cannot be changed** (409 `kata_draft`): a draft is private by definition, and
  making it `signed_in` would publish a kata without a version.
- **Catalogue listing**: `r.visibility = 'signed_in' OR <requester may write>`, i.e. drafts and private
  katas only for their writers, which is what `/katas/mine` needs. Rows carry `visibility`.
- **Search** needs no code change: full text, facets and the semantic re-check (`recheck` in
  `backend/internal/search/fulltext.go`, reusing `filterSQL` with `r.visibility = 'signed_in'`) already
  require `signed_in`, and `Summaries` loads only `signed_in` katas. A private kata's Qdrant vector stays
  and is filtered out at query time.

Rejected:

- **A separate flag `katas.hidden`** while keeping "private repository = draft". The git service decides
  read access from `repositories.visibility` through the generic `/internal/v1/git/access`; a second
  flag would need every git access check to also consult `katas`, and the settled decision names the
  repository's visibility explicitly.
- **Removing a private kata's vector from Qdrant.** Would need re-embedding when it becomes readable
  again (the embeddings endpoint may be down), for no gain: the vector is never returned without the
  database re-check.

### 4. Api redirects: `GET`/`HEAD` only, 302, path-preserving

`find` in `backend/internal/katas/handlers.go` (and the kata lookup of
`GET /api/v1/katas/{owner}/{name}/attempts` in `backend/internal/attempts/handlers.go`, which gets a
shared helper instead of its own copy) does, when `Lookup` answers `ErrNotFound`:

1. if the method is `GET` or `HEAD`: `repos.Service.Redirect(ctx, ownerSegment, name)` → repository or
   `ErrNotFound`;
2. if the repository is a kata the requester may read: answer 302 with `Location` = the request's escaped
   path with its `/{owner}/{name}` segment pair replaced by the current owner segment and name, plus
   the raw query;
3. otherwise 404 as before.

```
GET /api/v1/katas/alice/go-worker-pool/files/pool.go?ref=v1.0.0
→ 302 Location: /api/v1/katas/alice/go-bounded-workers/files/pool.go?ref=v1.0.0
```

Clients follow this without help: browsers' `fetch` (the web app), Go's `net/http` client (CLI and MCP
api clients; they keep the `Authorization` header because the location is on the same host), `curl -L`.

- **302, not 301/308.** 301 and 308 are cacheable as permanent; a browser that cached
  `go-worker-pool → go-bounded-workers` would keep going there after the redirect lapsed and
  `go-worker-pool` became another kata.
- **Writes at the old path answer 404.** A `DELETE` or `PATCH` must name the kata as it is now.
  Redirecting writes would need 307 (which repeats the method) and would let a stale script delete or
  rename a kata it did not know had moved. Scenario "Write to the old path".
- **Kata references in bodies are not resolved** (`POST /api/v1/attempts {"kata":"alice/go-worker-pool"}`
  answers 404). Resolving them would make every old name a permanent second address, and the response
  would silently be about a kata with another name. An agent that hits the 404 looks the kata up with a
  `GET`, which redirects.

### 5. Git redirects: `info/refs` only, after authentication

Git's smart HTTP protocol starts every clone, fetch and push with
`GET /git/<owner>/<name>.git/info/refs?service=git-upload-pack` (or `git-receive-pack` for a push),
then `POST`s to `/git/<owner>/<name>.git/git-upload-pack` (or `…/git-receive-pack`). By default
(`http.followRedirects=initial`), git follows a redirect on that first `GET` only, takes the new base URL
from the `Location` by stripping the `/info/refs?service=…` tail, sends the `POST` there, and prints:

```
warning: redirecting to https://www.katalog.acmealias.org/git/alice/go-bounded-workers.git/
```

So:

- `/internal/v1/git/access` (in `backend/internal/repos/internal.go`), when `Lookup` fails, looks up a
  redirect; if the user may read the target it answers 200 with
  `{"redirect":{"owner":"alice","name":"go-bounded-workers"}}` instead of a repository id.
- The git service (`backend/internal/gitserver/smarthttp.go`), for a `GET info/refs` route, answers 302
  with `Location: /git/alice/go-bounded-workers.git/info/refs?service=git-upload-pack` (keeping the
  `.git` suffix if the request had it, and the query). For a `POST` (`git-upload-pack`,
  `git-receive-pack`) to a redirected name, the git service serves the request as for the current
  address, with the same authentication and the same read/write checks against the current repository.
  - Correction found during implementation: the first version of this design answered such a `POST`
    with 404, assuming git always moves to the new base URL. It does not when credentials come from a
    credential helper, which is how the CLI sets up every clone: git's first `GET info/refs` goes out
    anonymously and gets 401, git retries with credentials and gets our 302, follows it, but only
    applies a redirect received on the *first* attempt (`http_request_reauth` in git's `http.c`). It
    then `POST`s to the old name; a 404 there made every fetch and push through an old URL fail with
    exit 128 (found by the CLI e2e test `TestE2ERealRename` in `backend/internal/cli/e2e_real_test.go`).
    Serving the `POST` keeps the goal of this decision (old clones keep working). The rejection below
    still holds for `info/refs`: whenever git does apply the redirect it prints the warning; in the
    credential-helper case no warning appears, which is the price of not breaking those clones.
- Authentication happens first (401 without credentials, as for every git request), so the existence of
  a redirect is never revealed to anonymous clients, and a user who may not read the target gets 404
  ("Unreadable target").

Learners' clones of the kata (fetching new versions into an attempt, attempts spec "Kata updates
during an attempt") and the author's own clone in `katas/<old name>/` keep working without any change.

Rejected: **serving the repository under the old name transparently** (the git service resolves the old
name to the id and proceeds). No warning would ever tell anyone the URL changed, so remotes would rely
on the redirect forever, and break silently when it lapses.

### 6. Deleting drafts: one transaction around the record and the storage

```
DELETE /api/v1/katas/smoke/sdd-first-change
  find (404 for non-readers) → CanWrite (403) →
  tx: SELECT … FROM katas WHERE id = ? FOR UPDATE        -- blocks a concurrent Sync
      latest_version_id IS NOT NULL → 409 kata_published (rollback)
      DELETE FROM repositories WHERE id = ?               -- cascades: katas, kata_embeddings, repository_redirects
      git service: DELETE /internal/v1/repos/{id}        -- fails → rollback, 503 git_unavailable
  commit → 204
```

- The row lock on `katas` closes the race "a push publishes `v1.0.0` while the delete runs": `Sync`'s
  `UPDATE katas SET latest_version_id …` waits for the delete's transaction and then finds nothing.
- `attempts.kata_id` is `ON DELETE RESTRICT`; a draft cannot have attempts (attempts spec "Draft kata"),
  so the restriction is a safety net, not a path.
- The git service gets `DELETE /internal/v1/repos/{id}`, removing the bare repository directory;
  removing an id without a directory succeeds (mirror of the idempotent `PUT` that creates it).
- If the commit fails after the directory was removed, a record without storage remains; a repeated
  `DELETE` removes it (removal is idempotent).
- "Search entries" of a draft: drafts are never indexed (only published katas get a `kata_embeddings`
  row or a vector), so the cascade suffices.

Rejected:

- **Soft delete** (`deleted_at`). Keeps the name blocked or needs every unique constraint and query to
  exclude deleted rows; nobody asked for undo.
- **Deleting storage asynchronously** (record now, directory later by a sweeper). One more background
  job for a rare operation; the synchronous call already exists in the reverse direction (creation).
- **Allowing deletion of published katas without attempts.** Settled: published katas are never
  deleted; versions may have been cloned, linked or reviewed even without an attempt record.

### 7. Learners with attempts at a private kata (the open question; recommendation)

What the learner `bob`, with the attempt `bob/go-worker-pool-1` at `alice/go-worker-pool@v1.0.0`, sees
after `alice` makes the kata private:

| Surface | Before | After (recommended) |
|---|---|---|
| `GET /api/v1/attempts/{id}`, `katalog status`, MCP `get_attempt` | full detail | unchanged; `kata` carries `available: false` |
| `GET /api/v1/attempts` | listed | listed, `available: false` |
| push, `katalog submit`, AI review, human review by `alice` | work | work |
| attempt page `/attempts/<id>` | links to the kata | kata owner/name/title without link, "This kata is private" |
| kata page, `versions/v1.0.0` (instructions), MCP `get_kata` | readable | 404 |
| `git fetch` from `/git/alice/go-worker-pool.git` (upstream) | works | 404 ("repository not found") |
| starting a new attempt | works | 404, also for `alice` |

Why this is enough: the attempt repository is a fork of the kata at `v1.0.0` with its history
(attempts spec "Starting an attempt"), so `bob` still has the instructions (`README.md`, `TEACHER.md`)
and starting code locally and on the server. The objectives used for reviews live in `kata_versions`,
which stays. What he loses is only *future* versions, which is what "the author withdrew the kata"
means. `available` is computed per requester (`repos.CanRead` on the kata's repository), so `alice`
still sees `true` and can review.

Rejected:

- **Learners with an attempt keep read access to the private kata** (repository, page, versions). The
  git service's access check is generic per repository; it would have to ask "does this user have an
  attempt at this kata" on every request, and the author's withdrawal would be only partial: the
  people most likely to share the content would still see updates.
- **Hiding the attempts too** (making attempt repositories private, or the detail 404). Attempts are
  the learner's work and record; the author's decision should not erase them.
- **No `available` flag** (the attempt page links to a kata page that then shows "not found"). Works,
  but tells the learner nothing about why; the flag is one boolean.

### 8. CLI

`katalog kata rename [<owner>/<name>] <new name>` in `backend/internal/cli/` (new `cmd_kata_lifecycle.go`):

- With one argument, the kata comes from the current directory, the same way attempt commands find
  their attempt (`originRepo` / `parseOrigin` in `cmd_attempt.go`): `origin` must be the instance's git
  URL; otherwise new client error code `not_in_kata`, exit 1, no api request.
- After a successful rename, if the current directory's repository has `origin` equal to the old URL,
  `git remote set-url origin <cloneUrl from the response>`; the credential helper lines are keyed by
  the instance's origin (`credential.https://www.katalog.acmealias.org.helper`), not by the path, so
  they stay valid.
- Output: `Renamed smoke/cc-first-session to smoke/claude-code-first-session`, the kata page URL, the
  short link (`shortUrl` from `kata-short-ids`), and when `origin` was updated, that it was. The local
  folder is not renamed, said once: `The folder katas/cc-first-session/ keeps its name.`

`katalog kata delete <owner>/<name> [--yes]`:

- **The reference is required**; there is no "the kata of this folder" default.
- On a terminal (stdin is a character device: `os.Stdin.Stat()` and `os.ModeCharDevice`, no new
  dependency), it asks `Type sdd-first-change to delete the draft smoke/sdd-first-change:`; a mismatch
  exits 1 with nothing deleted. `--yes` skips the question. Without a terminal and without `--yes`:
  usage error, exit 2, naming `--yes`, before any api request, so an agent that forgot the flag cannot
  hang on a prompt.
- 409 `kata_published` exits 1 with: `smoke/… is published and cannot be deleted. Make it private on
  its kata page: <url>`.
- Local clones are untouched; the output says the folder can be removed by hand.

Rejected:

- **`kata delete` defaulting to the current folder.** An agent's working directory is easy to get wrong,
  and deletion cannot be undone.
- **Renaming the local folder** in `kata rename`. The shell or agent sitting in it would be left in a
  deleted path, and a moved folder surprises more than a stale name.
- **`--force` instead of `--yes`.** `--yes` says what it does (answer the question), and is what the
  proposal names.

### 9. Visibility only through the api and the web

Making a published kata private is a rare, deliberate decision of the author, with consequences for
learners. It is offered in the web danger zone (behind typing the kata's name) and as an api field, not
as a CLI command or MCP tool. The settled MCP decision ("`rename_kata` yes, no delete tool") is read as
"agents get the harmless lifecycle operation only"; hiding a published kata is not harmless. A CLI
command can be added later on the same api field without spec conflict.

Rejected: `katalog kata visibility <ref> private|signed_in`. Not asked for, and it would invite agents
to toggle it.

### 10. MCP `rename_kata`

`rename_kata {kata: "smoke/cc-first-session", name: "claude-code-first-session"}` →
`PATCH /api/v1/katas/smoke/cc-first-session {"name": …}`; returns the api's kata. `kata` is validated by
the existing "Argument validation" rule for kata references (it is used in the api path); `name` goes in
the body and the api validates it (400 `invalid_repository`). Annotations: not read-only,
`idempotentHint: true` (renaming twice to the same name is a no-op), `destructiveHint: false`. The tool
description says the old address keeps redirecting and that the local clone's `origin` is not changed
by the tool (the agent can run `katalog kata rename` in the folder instead, or `git remote set-url`).

### 11. Web

On the kata page as `kata-files` leaves it (`frontend/projects/www/src/app/pages/kata/`):

- **Danger zone** at the end of the Overview tab, only when the signed-in user may write the kata (the
  owner; for platform katas, admins). `<kt-danger-zone [name]="kata.name" entity="kata">` unlocks by
  typing the kata's name and holds `kt-danger-op` blocks (as on the admin user page,
  `frontend/projects/admin/src/app/pages/user/user.ts`):
  - Correction found during implementation: a draft's Overview tab immediately redirects to its Files
    tab (`kata-files`), so a zone on Overview alone would be unreachable exactly for the drafts it must
    delete. The zone is therefore rendered by the parent kata page
    (`frontend/projects/www/src/app/pages/kata/kata.html`, component `danger.ts`) after the tab outlet,
    and so ends the page on both tabs. The spec ("the kata page SHALL end … with a danger zone") already
    says this; only this design line named the tab.
  - *Rename*: a text field validated against the repository name pattern, submitting `PATCH {name}`;
    on success `router.navigate` to the new path with `replaceUrl`;
  - *Make private* / *Make readable again* for published katas, with a sentence on what learners keep;
  - *Delete draft* for drafts only; on success navigate to `/katas/mine`.
  - Errors (`repository_exists`, `invalid_repository`, `kata_published`, `kata_draft`) shown in the zone.
- **Address replacement**: after loading the kata, if its `owner`/`name` differ from the route's
  parameters (the api followed a redirect), navigate to the same tab, file path and query under the
  current name with `replaceUrl: true`, so Back does not return to the dead address.
- **Private badge** (`kt-badge`, "Private") in the kata page header and on `/katas/mine` rows.
- **Attempt page**: when `attempt.kata.available` is false, the kata is named without a link plus "The
  author has made this kata private."

These are new web-app requirements, not edits of "Kata page", "Own katas page" or "Attempt page",
which `kata-files` and `questionnaires` are editing.

### 12. Workspace guide

`backend/internal/workspaces/core/skills/katalog-create-kata/SKILL.md.tmpl` gains, after the creation
step: if the user wants another name, `katalog kata rename <new>` in the kata folder (never create a
second draft); a draft that is no longer wanted can be deleted with
`katalog kata delete <owner>/<name> --yes` only after the user explicitly agreed. The workspaces spec's
"Core template set" needs no change (it does not enumerate skill content); existing workspaces become
`outdated` and get the text on regeneration.

## Risks / Trade-offs

- [A redirect can point a stale clone at a kata whose name was reused by the same owner for something
  else] → Only after the owner deliberately reuses the name; git's redirect warning made the new URL
  visible on every fetch before that.
- [Changing `isDraft` touches every visibility test in katas and attempts] → Each site is listed in
  tasks; tests cover draft, published, private for owner and others.
- [`Sync` behaviour change on first publish] → Covered by the scenario "New version of a private kata"
  and a test that a crash-free first publish still flips to `signed_in`.
- [Learners lose access to future versions when a kata goes private] → Intended; the danger-zone text
  says so before the author confirms.
- [Old api paths stop redirecting for writes] → Documented; the CLI and MCP always use the current name
  they got from a `GET`.
- [Merge conflicts in the "Command-line client" and "Tools" lists with draft changes] → Recorded above;
  each archive merges the list.

## Migration Plan

1. Deploy api, git service and web together. The migration only adds a table; no back-fill.
2. The `isDraft` change needs no data migration: every existing private kata is a draft today (nothing
   could make a published kata private), so `latest_version_id IS NULL` and `visibility = 'private'`
   agree on all existing rows. A task verifies this with a query before deploying.
3. Rollback: revert the code and drop `repository_redirects`. A kata made private in the meantime would
   then be shown as a draft (the old shortcut); set it back to `signed_in` before rolling back.

## Open Questions

None left open. Decisions taken in this change without an explicit owner statement, each with the
rejected alternative above: learners' view of private katas (Decision 7), visibility not in CLI/MCP
(Decision 9), redirects only for `GET`/`HEAD` and git `info/refs` with 302 (Decisions 4, 5), `kata
delete` requires an explicit reference and exits 2 without terminal and `--yes` (Decision 8), a draft's
visibility cannot be changed (Decision 3).
