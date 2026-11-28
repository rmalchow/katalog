## Context

Terms used throughout, with where they live in this repo:

- **Kata check**: the automated review of a kata's text and files by a language model, one row in
  `kata_checks` (columns `id`, `kata_id`, `version_id` — null for a check of `main` —, `commit_sha`,
  `trigger`, `job_id`, `outcome`, `findings`, `reused_from`, …). The model call itself is an *AI job*,
  one row in `ai_jobs`; every call the job makes is one row in the call ledger `ai_calls`, with its
  tokens and cost.
- **Trigger**: why a check exists. `dry_run` — the author asked for a check of `main`
  (`katalog kata check`, "Check main" on the Settings tab); `publish` — a version tag was pushed;
  `recheck` — an admin asked for it; `deferred` — a version published without a check is checked later.
- **Version state** (`kata_versions.state`): `pending_check` (waiting for its check), `published`, or
  `held` (its check was `flagged`; learners do not see it). An admin's **Release**
  (`POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/release`) publishes a held or pending
  version and records `released_at`, `released_by` and `release_note`.
- **Admin status** of a kata check item in the admin AI area (`kataItemSQL` in
  `backend/internal/katas/katacheck_admin.go`): derived per read — `pending`, `failed`, `held` (the
  check is the newest finished check of a held version) or else the outcome `ok`, `advice`, `flagged`.
- **Attention lists**: the places an admin is asked to act. The Overview tab at `/ai` has "Checks
  waiting" (versions `pending_check`, counted from `kata_versions`) and "Flagged" (the five newest
  items of status `held`, plus flagged platform reviews). The Submissions tab at `/ai/submissions`
  filters by status; `status=held` and "Waiting or held" are how an admin finds what to release.
- **Input digest**: `checkDigest` in `katacheck_kind.go`, `sha256(prompt version + "\n" + kata id +
  "\n" + commit)`. `ai.Enqueue` refuses a second job with the same digest (`ai.ErrDuplicate`) and
  returns the existing one; that is how a check of an already checked commit costs nothing.

Before this change, three kinds of `kata_checks` rows existed for one model call:

| Row | When | `job_id` | `reused_from` | Result |
|---|---|---|---|---|
| A, dry run of `02e5d46` at 22:19 | the request that made the call | job J | null | filled when J finished |
| B, publish of `v1.0.0` at 22:25 | J was already done | J | A (or another copy) | copied from the newest finished row of J at insert |
| C, publish of `v1.0.1` at 22:20 | J was still running | J | **null** | filled together with A when J finished |

Row C is a reuse just like B (no call of its own) but was indistinguishable from an original. Row B's
`reused_from` named "the newest finished row of J", which could itself be a copy. And every row was
listed as a check of its own everywhere.

The nag about held versions: grepping for `held` and `StateHeld` across `backend/internal` and the
admin app shows exactly three readers that put a held version in front of an admin — the Overview's
Flagged list, the Submissions list (status filter `held`, "Waiting or held", and the unfiltered list),
and the `kata_check_flagged` notification. The notification is sent once per check
(`notifyFlaggedAdmins`, key `kata_check_flagged:<check id>`); there is no digest, reminder or badge
that repeats it (the admin navigation's only badge is "Approvals"). So "stop nagging" means: leave the
two lists. Nothing lives in `backend/internal/notifications` that needs silencing.

## Goals / Non-Goals

**Goals:**

- An admin can acknowledge a held version, with an optional note, so that it leaves the attention lists
  while staying held; find it again; undo it; release it later.
- One model call is one check on every surface; reuses are notes on it.
- `katalog kata check` explains a workspace folder and names kata and instance in a 404.
- Findings tables show category names, not codes.

**Non-Goals:**

- No history of acknowledgements (who acknowledged and un-acknowledged when). The last one is stored,
  as for Release.
- No change to what authors or learners see, to the version states, or to notifications.
- No change to when a reuse happens (same commit, same prompt version) or to its cost (none).

## Decisions

### Decision 1: Acknowledgement is three columns on `kata_versions`, cleared on every state change

```sql
ALTER TABLE kata_versions
  ADD COLUMN acknowledged_at  timestamptz,
  ADD COLUMN acknowledged_by  uuid REFERENCES users (id) ON DELETE SET NULL,
  ADD COLUMN acknowledge_note text;
```

The same shape as the release columns (`released_at`, `released_by`, `release_note`), the same note
rules (blank is none, at most 500 characters, shared by both handlers in `readAdminNote`), the same
"audit": who, when, why, on the row. Endpoints:

```
POST   /api/v1/admin/katas/smoke/python-baby/versions/v1.0.0/acknowledge   {"note":"author knows, v1.0.1 coming"}
→ 200 {"acknowledged":{"at":"2026-11-28T23:04:11Z","by":{"handle":"carol"},"note":"author knows, v1.0.1 coming"}}
DELETE /api/v1/admin/katas/smoke/python-baby/versions/v1.0.0/acknowledge
→ 200 {"acknowledged":null}
```

Acknowledging a version that is not held answers 409 `not_held` (the code Release already uses for
the opposite case). Acknowledging twice replaces who, when and the note. Un-acknowledging a version
without an acknowledgement is answered as it is (idempotent, nothing to refuse). Both are behind
`identity.RequireAdmin` and publish `kata.version.updated` **to admins only**, so open admin tabs
refresh; authors' tabs have nothing to refresh.

**Per version, per hold.** `setVersionState`, the one place every state transition goes through,
clears the three columns whenever the state changes. Walk-through:

1. `v1.0.0` held, carol acknowledges → stays held, acknowledged.
2. An admin releases it → `held → published`, acknowledgement cleared (it was about the hold).
3. A later re-check flags it again → `published → held`; it needs attention again, as it should: the
   earlier acknowledgement was about a different situation.
4. The author pushes `v1.0.1`, also flagged → a new `kata_versions` row without acknowledgement.

A re-check that flags an already held, acknowledged version does not change the state, so the
acknowledgement stays: same commit, same text, an admin already looked at it.

Rejected:

- *A fourth version state `acknowledged`.* Every reader of `state` (learner visibility, latest
  version, search, the authors' badge, the CLI's `stateText`, the MCP tool description) would have to
  learn it and treat it as `held`; the owner explicitly wants the author view unchanged. The
  acknowledgement is an admin-side annotation, not a state.
- *A separate `kata_version_acknowledgements` table with history.* Nobody asked for the history; the
  release has none either. Three nullable columns are the least to migrate and to read.
- *Keeping the acknowledgement across state changes.* Then step 3 above would silently stay out of the
  lists — the case where an admin most needs to look again.

### Decision 2: A new derived admin status `acknowledged`, hidden unless asked for

`kataItemSQL` derives the status per read; where it said `held`, it now says `acknowledged` when the
version has `acknowledged_at`. Two rows of the Submissions list for the same kata, before and after:

| Subject | Before | After carol acknowledges `v1.0.0` |
|---|---|---|
| `smoke/python-baby v1.0.0` | Held | Held · acknowledged (hidden by default) |
| `smoke/python-baby v1.0.1` | Held | Held |

`GET /api/v1/admin/ai/submissions` leaves status `acknowledged` out unless `acknowledged=true` (the
**Show acknowledged** toggle on the Submissions tab) or `status=acknowledged` is given. Because the
Overview's Flagged list asks for `status=held`, it drops acknowledged versions with no change of its
own; the "All flagged" link (`flagged=true`) also drops them. Each acknowledged item carries
`acknowledged: {at, by, note}`, shown in the list's details column ("Acknowledged by @carol: author
knows, v1.0.1 coming") and on the detail page, which offers **Un-acknowledge** and **Release**.
"Checks waiting" counts `pending_check` versions only; a held version is never in it, so it needs no
change.

Rejected:

- *Only a boolean `acknowledged` on the item, status stays `held`.* Every consumer (the Overview
  query, the status filter, the "Waiting or held" choice, the badge) would have to filter on a second
  field; one derived status keeps the one switch the code already has.
- *Showing acknowledged items by default and offering a "Hide acknowledged" filter.* The point is that
  they stop asking for attention; the owner asked for a filter to *find* them.

### Decision 3: The authors' view does not change

No author-facing view carries the acknowledgement: `CheckView`, `VersionStateView` and the versions
list (`versionItems`) are untouched, the event goes to admins only, and no notification is sent. The
author still sees `v1.0.0` as "Held" with its findings, which is the truth: it is held.

### Decision 4: A reuse stays a row, marked consistently, and is listed as a note on its original

The rows are load-bearing: `version_id` on a reuse row is how the state rule (`applyCheckResult`),
the sweep (`sweepChecks` looks for versions without a queued check), the versions list (newest check
per version), the public "checked" mark (`checked()`), the unchecked-publish policy (`checkFailed`)
and the `kata_check_flagged` notification (which names a check id) find "the check of this version".
Removing them would mean rewriting all of those to also look through `reused_from` or a new pointer on
`kata_versions`. Instead the change makes the existing marker reliable and changes only how lists
present it:

1. **Marker.** `queueCheck` sets `reused_from` on *every* row that joins an existing job: copied from
   a done job (row B) and waiting on a queued or running one (row C). It always names the job's first
   row (`ORDER BY created_at, id LIMIT 1`, `COALESCE(reused_from, id)` as a guard), never a copy. A dry
   run of an already checked commit answers with that first row too, not the newest. Migration
   `00032` backfills: for every job, every row but the first gets `reused_from` = the first, the first
   gets null; an index on `reused_from` serves the lookups below.
2. **Reading.** `GET …/checks` filters `c.reused_from IS NULL`; with `?version=v1.0.0` it also matches an
   original that a reuse of `v1.0.0` points at, so `katalog kata checks --version v1.0.0` still shows
   the findings. Every `CheckView` gets `usedFor` (the reuses, oldest first: id, trigger, version,
   commit, time) and a reuse read by id (`GET …/checks/{id}`, still used by `katalog kata checks --wait`,
   which waits on the version's check id) gets `original`. `attachReuse` loads both with one query per
   answer.
3. **Admin list.** `kataItemSQL` lists only originals. An original without a version of its own (a dry
   run) takes the version of its newest reuse (`rep`, a `LATERAL` subquery) for its subject, its
   version state and its status. So the example becomes **one** row:

   | Before | After |
   |---|---|
   | `smoke/python-baby main · 02e5d46` · Flagged · dry run 22:19 | `smoke/python-baby v1.0.0` · Held · "Dry run · also used for publishing v1.0.0" |
   | `smoke/python-baby v1.0.0` · Held · publish 22:25 | — |

   Release and Acknowledge work on that row because its subject names `v1.0.0`. The detail endpoint
   accepts a reuse's id (older links, the id in a `kata_check_flagged` notification) and answers with
   the original, taking the version state from the newest reuse of that version.
4. **Notes.** Settings tab, version `v1.0.0`: "v1.0.0 published from commit 02e5d46 — no changes since
   the dry run of 22:19; result reused (flagged)." above the dry run's findings; the dry run's own
   entry: "Also used for publishing v1.0.0". CLI `katalog kata check` on an unchanged `main`: "No
   changes since the check at 22:19 (commit 02e5d46); showing that result." `katalog kata checks`
   prints one line for the dry run, its last column "02e5d46 also used for publishing v1.0.0", where it
   used to print a second line ending "(reused)".

Rejected:

- *A pointer `kata_versions.result_check_id` instead of reuse rows.* Cleanest on paper, but every
  query listed in the first paragraph would change, and a running job's result would have to be
  propagated to versions by a second path. Much larger than the problem.
- *Deleting reuse rows after copying the result.* Breaks the same queries, loses the publish trigger's
  own time (when the version was tagged), and the notification's check id would dangle.
- *Leaving the rows listed and only adding the note.* Two entries with the same findings would still
  read as two checks, which is what the owner objected to.
- *Showing the dry run's subject as `main · 02e5d46` in the admin list.* Then the list row would not
  name the version an admin can release or acknowledge; the version is what needs attention.

### Decision 5: Reuses never counted in usage, cost or quotas — verified, nothing to fix

Read from the code, not measured:

- Usage, cost and the budget caps read only `ai_calls` (`backend/internal/ai/usage.go` lines with
  `FROM ai_calls`, `budget.go`'s `SUM(cost_usd) FROM ai_calls`). A reuse creates neither a job nor a
  call: the done case inserts a row pointing at the existing job, the running case inserts a row that
  waits on it. The finishing transaction (`storeCheck`) fills every waiting row of the job from one
  answer.
- The dry-run quota (`dryRunQuota`) counts rows with `trigger = 'dry_run'` of the requester whose job
  is queued, running or done. A reuse row is never a dry run: a dry run of an already checked commit
  inserts nothing and answers with the existing check. The one exception — a job whose rows are all
  gone gets a new dry-run row attached "free of charge" — cannot happen while the kata exists (rows are
  deleted only with the kata, and the digest contains the kata id).
- Re-checks never deduplicate (`dedup` false), so they are always their own call, as the
  `kata-checks` spec requires.

### Decision 6: CLI messages for a workspace folder and for a 404

`kataArg` (the resolver behind `kata check` and `kata checks`) already reads the clone's `origin`.
When no kata is passed and the nearest `.katalog/workspace.json` (found by `findWorkspace`, as the
`workspace` commands do) names the same `<owner>/<name>` as the origin, the folder is the workspace
itself:

```
$ cd ~/work/python-baby && katalog kata check
error: This folder is the workspace smoke/python-baby, not a kata. Run it inside katas/<name> or pass <owner>/<name>.
```

Inside `katas/go-worker-pool/` of the same workspace the clone's origin is the kata, which differs
from the workspace name, so nothing changes there. Any 404 of the checks or versions request is
rewritten to name both:

```
error: smoke/x was not found as a kata on https://www.katalog.acmealias.org
hint: check the name with katalog katas, or that you are logged in to the right instance
```

Rejected: *asking the api what kind of repository the origin is.* One more request per command and an
endpoint the CLI does not use otherwise; the workspace file is already the CLI's source of truth for
"am I in a workspace".

### Decision 7: Category labels are a client-side map

`FINDING_CATEGORY` in `frontend/projects/shared/src/models.ts` and `categoryLabels` in the CLI map the
five codes of `katacheck.Categories` to "Checkability", "Coherence", "Plausibility", "Licence",
"Safety"; an unknown code (a newer server) is shown as it came. The api keeps sending codes:
`--json`, the MCP tool and the exports stay stable. Rejected: *a `categoryLabel` field per finding* —
it would add a field to every stored finding view for a presentation concern, and the CLI and two
apps already hold the other labels (severity, hold reason) the same way.

## Risks / Trade-offs

- **One commit tagged twice** (`v1.0.0` and `v1.0.1` on `02e5d46`): both versions reuse the dry run;
  the admin list shows one row with the newer version (`rep` is the newest reuse), the Settings tab
  shows the note on both versions. The older version then has no row of its own in the admin list, so
  Release and Acknowledge for it are only reachable through the api. Tagging one commit twice is rare
  (and the second tag is usually the one that matters); recorded as an open question.
- **`LATERAL` per listed row** in `kataItemSQL`: one index lookup on `kata_checks (reused_from)` per
  row; the list is paged at 100 at most.
- **Acknowledged and re-flagged by a re-check** stays acknowledged (Decision 1). An admin who wants it
  back un-acknowledges it.
- The Overview text "versions wait for a check or are held" counts pending versions only; this was so
  before and is unchanged here.

## Migration Plan

`00032_held_acknowledge.sql` adds the columns, backfills `reused_from`, adds the index. Down drops the
columns and the index; the backfilled `reused_from` values stay (they are correct under the old code
too, which only read them for display). No data is lost either way.

## Open Questions

- Should acknowledging send the authors anything ("an admin looked at it and keeps it held")? Left out
  on purpose (Decision 3); easy to add as a `kata_version_checked` event later.
- One commit tagged as two versions shows only the newer in the admin list (Risks). If that matters,
  the list could show one row per reused version instead of one per result.
