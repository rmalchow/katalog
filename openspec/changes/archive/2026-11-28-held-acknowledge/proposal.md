## Why

Four nits from the owner after a day of using kata checks on the dev instance
(https://www.katalog.acmealias.org, admin app https://admin.katalog.acmealias.org).

**1. A held version an admin has looked at keeps nagging.** A *held* version is a version tag whose
automated kata check ended with outcome `flagged` (a safety flag, or since `kata-check-quality-gate`
a quality flag: the kata cannot be achieved as written). Learners do not see it, the authors see it as
"Held", and admins see it in the admin AI area until someone presses **Release** (publish it anyway).
Today there is no third choice. Example from the dev instance: `smoke/python-baby v1.0.0` is held for
quality, the admin has read the findings, agrees with the check, and the author will push `v1.0.1`.
Releasing would be wrong (the kata really cannot be achieved), but leaving it means it stays forever
at the top of the Overview's "Flagged" list and in the Submissions list filtered by `status=held`, next
to the holds nobody has looked at yet. The owner wants an **"Acknowledge (keep held)"** button next to
Release: it records who acknowledged it, when, and an optional note, keeps the version held, and takes
it out of every attention list until someone asks for acknowledged versions.

**2. A reused kata check looks like a second check.** Since `kata-checks` Decision 8, a check of a
version whose commit already has a done check with the same prompt version (the *input digest*:
`sha256(prompt version + kata id + commit)`) makes no model call; it copies the earlier result. The
typical flow: the author runs `katalog kata check` (a *dry run* of `main` at commit `02e5d46`, 22:19),
sees the findings, then tags `02e5d46` as `v1.0.0`. The publish check of `v1.0.0` reuses the dry run's
result in the same second. Today that is stored as a second `kata_checks` row with `reused_from`
pointing at the dry run, and every surface shows it as a check of its own: the kata's Settings tab
lists it under Versions *and* the dry run under "Dry runs of main", the admin Submissions list has two
rows (`main · 02e5d46 Flagged` and `v1.0.0 Held`), `katalog kata checks` prints two lines (the second
one ending in `(reused)`). It reads as if the kata was checked twice and paid twice. The owner wants
one entry with a note: on the version "v1.0.0 published from commit 02e5d46 — no changes since the dry
run of 22:19; result reused (flagged)", and on the dry run "also used for publishing v1.0.0".

**3. Two confusing CLI errors.** `katalog kata check` without an argument takes the kata from the
`origin` remote of the git clone it runs in. In a *workspace* (the learner's or author's agent folder,
`smoke/python-baby` on the server, with kata clones under `katas/<name>/`) the origin is the
workspace's own repository, so the CLI asked the api for the kata `smoke/python-baby` and printed the
api's bare "not found". And any 404 printed only "not found", without saying which kata on which
instance was looked for.

**4. Raw category codes in findings tables.** Every finding has a category from
`backend/internal/katas/katacheck` (`checkability`, `coherence`, `plausibility`, `licence`,
`safety`); the tables on the kata's Settings tab and the admin submission detail print the code. They
should print "Checkability", "Coherence", …

## What Changes

- **Acknowledge held versions** (admin only). New endpoints
  `POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/acknowledge` (body `{}` or
  `{"note": "…"}`, at most 500 characters, as Release) and `DELETE` on the same path. Three new columns
  on `kata_versions`: `acknowledged_at`, `acknowledged_by`, `acknowledge_note`. An acknowledged held
  version has the new admin status `acknowledged` instead of `held`; it is left out of the Overview's
  Flagged list and out of the Submissions list unless the new filter **Show acknowledged**
  (`acknowledged=true`) is on or the status filter asks for `acknowledged`. Any state change of the
  version (Release, a later check that publishes it) clears the acknowledgement; a new version is a
  new row and needs attention again. Authors see nothing new: the version is "Held" for them as before.
- **One check per result.** A `kata_checks` row that made no model call of its own (copied from a done
  job, or waiting on another row's queued or running job) always carries `reused_from` = the first row
  of that job; a migration backfills existing rows. `GET /api/v1/katas/{owner}/{name}/checks` leaves
  such rows out; every check carries `usedFor` (the reuses, each with trigger, version, commit and
  time) and a reuse read by id carries `original`. The version filter (`?version=v1.0.0`) finds the
  original through its reuse. The admin Submissions list has one row per result: the original, with
  the version and state of its newest reuse when it has no version itself, so a dry run whose result
  held `v1.0.0` is listed as the held `v1.0.0`, with Release and Acknowledge. A dry run of an already
  checked commit answers with the original, never a reuse.
- **Notes instead of duplicates** on the kata Settings tab, the admin Submissions list and detail, and
  in `katalog kata check` / `katalog kata checks`: "v1.0.0 published from commit 02e5d46 — no changes
  since the dry run of 22:19; result reused (flagged)", "also used for publishing v1.0.0", and for a
  dry run of an already checked commit "No changes since the check at 22:19 (commit 02e5d46); showing
  that result."
- **CLI:** in a workspace, `katalog kata check` says "This folder is the workspace smoke/python-baby,
  not a kata. Run it inside katas/<name> or pass <owner>/<name>."; a 404 of `kata check` and `kata
  checks` says "smoke/x was not found as a kata on https://…".
- **Category labels** in both findings tables and in the CLI's findings lines.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kata-checks`: new requirement Acknowledging held versions; Shared kata check results (reuses
  marked and listed once); AI submissions list (one item per result, status `acknowledged`, filter).
- `admin-app`: AI settings page (the requirement holding the whole AI area: Acknowledge control, Show
  acknowledged filter, reuse notes, category labels).
- `web-app`: Kata settings tab (reuse notes, category labels).
- `cli`: Kata checks (reuse notes, already-checked line, workspace and not-found messages, category
  labels).

## Impact

- Backend: `backend/internal/katas` (`katacheck_queue.go`, `katacheck_views.go`, `katacheck_http.go`,
  `katacheck_admin.go`, `katacheck_states.go`, `models.go`, `routes.go`), migration
  `00032_held_acknowledge.sql`; `backend/internal/cli/cmd_kata_check.go`.
- Frontend: `frontend/projects/shared/src/models.ts`; admin `pages/ai/{ack,items,overview,submissions,
  submission}.ts`; www `pages/kata/checks.{ts,html}`.
- No change to usage, cost or quotas: reuses never made calls and were never counted (design
  Decision 5 shows the queries). No new settings or environment variables, no notification changes.
