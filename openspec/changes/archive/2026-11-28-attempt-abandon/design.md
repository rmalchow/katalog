# Design: abandoning attempts

## Context

Vocabulary used below:

- **Attempt**: a row in `attempts` whose id is also the id of a row in `repositories` (kind
  `attempt`, owner = the learner, e.g. `bob/go-worker-pool-3`) and of a bare git repository on the
  git service (`/git/bob/go-worker-pool-3.git`). `attempts.id` references `repositories.id` with
  `ON DELETE CASCADE`.
- **Submission**: a row in `submissions` (`attempt_id → attempts ON DELETE CASCADE`) plus the
  server-made tag `submission/<n>` in the attempt's repository. Reviews (`reviews.submission_id`),
  review requests (`review_requests.submission_id`, `.attempt_id`) and platform review jobs
  (`ai_jobs` with `subject_type = 'submission'`) all hang off a submission.
- **Last activity**: `GREATEST(attempts.updated_at, repositories.pushed_at)`; My attempts is sorted
  by it, the weekly reminder (`attempt_reminder`) picks attempts whose last activity is 7 days old.
- **Danger zone**: the shared component `kt-danger-zone` (`frontend/projects/shared/src/kit/data/danger-zone.ts`),
  a red, locked last section of an entity page; typing the entity's name unlocks its operations,
  each of which is a `kt-confirm` (first click arms, second click confirms). Workspace deletion and
  draft kata deletion use it.

## Decision 1: no submission → delete; with submissions → hide

The owner's rule, made precise. "Submitted" means "has at least one row in `submissions`".

Worked example, Bob's three attempts at `alice/go-worker-pool`:

| attempt            | submissions | reviews | what Abandon does                         |
|--------------------|-------------|---------|-------------------------------------------|
| `go-worker-pool-1` | 2           | 3       | hides it (`abandoned_at` set), reversible |
| `go-worker-pool-2` | 1           | 0       | hides it                                  |
| `go-worker-pool-3` | 0           | 0       | deletes it completely, irreversible       |

Why the line is at the first submission: before it, only the learner's own pushes exist; after it,
other people's work refers to the attempt (Alice's human review, the platform's paid AI review, a
review request in Alice's queue), and so do the learner's statistics ("submitted 2" on a heatmap
day). Deleting those would rewrite others' history; hiding does not.

The api keeps the two operations separate (`DELETE /api/v1/attempts/{id}` and
`PUT /api/v1/attempts/{id}/abandoned`) and lets each client choose by `submissionCount`; one
"abandon" endpoint that decides by itself was rejected: a client could not tell beforehand whether
its click deletes or hides, so it could not show the right confirmation, and a submission arriving
between page load and click would silently turn a "hide" into nothing or a "delete" into a hide.
With two endpoints the race is explicit: `DELETE` on an attempt that just got a submission answers
409 `attempt_submitted` and nothing happens.

Abandoning is allowed for **any** attempt, also one without submissions (the api does not
refuse it): there is no harm, and it keeps the operation total. The web and the CLI do not offer
it for unsubmitted attempts, because the owner wants those gone completely.

Rejected: a soft delete for everything (one `deleted_at` column, purge later). It would keep git
storage and rows of throwaway attempts around for no reader, needs a purge job, and contradicts
"they should disappear completely".

Rejected: allow deleting submitted attempts after a stronger confirmation. Explicitly ruled out by
the owner.

## Decision 2: `attempts.abandoned_at timestamptz NULL`

A timestamp rather than a boolean: free to record when, which a later "abandoned 3 months ago"
or cleanup could use, and `NULL`/not `NULL` reads as well as a boolean. The internal name follows
the user-facing word, since there is no reason to translate between "hidden" and "abandoned".

Abandoning is **not activity**. Writing the column through GORM's `Update` would also bump
`updated_at`, which feeds last activity, so restoring an old attempt would jump it to the top of
My attempts and reset its reminder clock. The service writes it with a plain
`UPDATE attempts SET abandoned_at = ? WHERE id = ?` instead. Example: `go-worker-pool-1`, last
active 2026-11-02, abandoned on 2026-11-28 and restored on 2026-11-29, is still "last active
2026-11-02" and still due for the next reminder.

The row is locked `FOR UPDATE` (as `Submit` does), so abandon/restore/delete and a concurrent
submission serialise. Already in the requested state is a no-op without an event (idempotent `PUT`
and `DELETE`, like the star endpoints `PUT/DELETE /api/v1/katas/{owner}/{name}/star`).

## Decision 3: the listing leaves abandoned attempts out by default — `abandoned=exclude|include|only`

`GET /api/v1/attempts` is what My attempts, the profile's Attempts tab, the dashboard's Continue
strip (`?state=open&limit=3`), the kata page's "your attempts", `katalog attempts` and MCP's
`list_my_attempts` read. Filtering in the api (default `exclude`) hides abandoned attempts from all
of them in one place, including older CLI binaries and agents that know nothing of the change.

- `include`: the web's "Show abandoned" (the list shows both, abandoned ones badged) and the CLI's
  attempt lookup (`findAttempt`, the origin-based `attemptHere`), so `katalog resume`, `status`,
  `submit` and `restore` work on an abandoned attempt.
- `only`: `katalog attempts --abandoned`, the list one restores from.
- The facets endpoint shares the filter code (`attemptFilter`), so filter suggestions count the same
  attempts the list shows.

Rejected: a boolean `abandoned=true|false` with "absent = both". Absent must mean "not abandoned"
for old clients, and a boolean cannot also say "only".

Rejected: excluding abandoned attempts in each client. Every client (web, CLI, MCP, the older CLI
binaries out there) would need the change, and the reminder already filters in SQL anyway.

What does **not** filter abandoned attempts, on purpose: the attempt detail
`GET /api/v1/attempts/{id}` (links from reviews, notifications and the author's views keep working),
the kata's attempts list and counts `GET /api/v1/katas/{owner}/{name}/attempts` and profile/kata
stats ("12 attempts" stays 12: those attempts were started), and the activity aggregate. The
dashboard's "open attempts" headline number is `started - passed` from the activity events and so
still counts an abandoned unpassed attempt; it is a statistic of the learner's history like the
heatmap, and the owner asked for stats and activity to stay intact.

## Decision 4: what deleting removes, and how

`attempts.Service.Delete` runs inside `repos.Service.Delete`'s transaction (its `inTx` hook, as
`workspaces.Service.Delete` does):

1. lock the attempt row, check the caller is its learner (403 `forbidden` otherwise; 404 when it
   does not exist);
2. count submissions; any → 409 `attempt_submitted`;
3. `notifications.DeleteAttempt`: `DELETE FROM notifications WHERE attempt_id = ?`, publishing
   `notification.read {"user": …}` to each user who had an unread inbox one (Alice's inbox counter
   drops from 3 to 2 at once);
4. publish `attempt.deleted {"attempt", "kata"}` to the learner and the kata's writers (events
   leave with the commit);
5. `repos.Service.Delete` deletes the `repositories` row — cascading to `attempts` (and so to
   nothing else: no submissions exist), `repository_redirects`; `questionnaires.attempt_id` is set
   to NULL by its foreign key — and removes the bare repository on the git service. If the git
   service is down: 503 `git_unavailable` and everything rolls back.

Not needed, and why: **AI jobs** — platform review jobs exist only for submissions
(`subject_type = 'submission'`), and an attempt without submissions has none; **review requests**
need a submission; **follow/navigate** (`show_in_browser`, `katalog open`) resolves the attempt id
in the database at request time and answers 404 for a deleted one.

Left alone: an earlier weekly reminder whose stored snapshot lists the deleted attempt among
others. It is a dated summary of several attempts; deleting it would also drop the others, and its
link to the deleted attempt now answers 404 like any stale link.

An open attempt page reacts to `attempt.deleted` like the workspace page reacts to
`workspace.deleted`: it re-reads the attempt and only a 404 switches it to "This attempt was
deleted." (the events stream replays callbacks after a reconnect, so the event alone is not proof).
The learner's own delete from the page navigates to `/katas/attempts` with a toast.

## Decision 5: the web

Attempt page (`frontend/projects/www/src/app/pages/attempt/attempt.html`), at the very end, for the
learner only, and only while not abandoned:

```
no submissions                               with submissions
┌ Danger zone ───── Type go-worker-pool-3 ┐  ┌ Abandon attempt ──────────────────────────┐
│ Abandon and delete                      │  │ This attempt has submissions, so it cannot │
│ Nothing was submitted, so abandoning    │  │ be deleted. Abandoning hides it from your  │
│ deletes this attempt and its repository │  │ attempts, the dashboard and the weekly     │
│ for good. Clones … are not touched.     │  │ reminder; its submissions, reviews and     │
│                [Abandon and delete]     │  │ activity are kept, and you can restore it. │
└─────────────────────────────────────────┘  │ [Abandon]                                  │
                                             └────────────────────────────────────────────┘
```

The deleting variant uses the danger zone like workspace and draft deletion (typing the name,
then `kt-confirm` with the confirm label "Delete go-worker-pool-3"). The hiding variant is
reversible, so a plain section with an in-place `kt-confirm` ("Abandon go-worker-pool-1") is
enough; putting it in a danger zone was rejected because typing a name for an undoable action
teaches people to type names without reading.

Once abandoned, the page header carries the badge "Abandoned", and the learner sees an info notice
"You abandoned this attempt: it is hidden from your attempts, the dashboard and the weekly
reminder. Its submissions, reviews and activity are kept." with a "Restore" button.

My attempts (`pages/attempts/attempts.ts`, mounted at `/katas/attempts` and `/<me>/attempts`): a
`ktToggle` "Show abandoned" next to the Show choice, like the catalogue's "Not passed yet". It sets
`abandoned=true` in the address (the URL is the list's state); the request maps it to
`abandoned=include`. Rows of abandoned attempts (`lists/attempt-row.ts`) carry the badge
"Abandoned", lose the warm "open" accent, and offer "Restore" (a text button above the row's
stretched link). Rejected: showing only abandoned attempts when the toggle is on — the owner's
wording ("shows the abandoned attempts", a badge per row) reads as an addition to the list, and
mixed rows need the badge to be told apart, which a separate view would not.

Live refresh: the dashboard, the catalogue, My katas and the profile's Katas tab already refresh on
`attempt.updated`; they now also refresh on `attempt.deleted` (counts and lists change). My
attempts refreshes on both.

## Decision 6: the CLI

`katalog attempt abandon <attempt> [--yes]`, `katalog attempt restore <attempt>` — a new command
group `attempt` next to the existing `attempts` list command, named as the owner asked.

```
$ katalog attempt abandon go-worker-pool-3
Nothing was submitted in go-worker-pool-3, so abandoning deletes it and its repository for good.
Type go-worker-pool-3 to delete it: go-worker-pool-3
Deleted the attempt go-worker-pool-3 (nothing was submitted). Local clones are untouched; remove them by hand.

$ katalog attempt abandon go-worker-pool-1
Abandoned the attempt go-worker-pool-1: it has 2 submissions, so it is hidden from your lists instead of deleted. Undo with: katalog attempt restore go-worker-pool-1
```

- Deleting asks like `katalog workspace delete`: type the name on a terminal, `--yes` for scripts
  and agents, a usage error naming `--yes` when stdin is no terminal.
- Hiding asks nothing: it is undone with one command, and asking would make agents pass `--yes`
  habitually, blunting the prompt that matters.
- `--json` prints `{"id", "name", "deleted", "abandoned"}`.
- `katalog attempts --abandoned` lists only abandoned attempts (`abandoned=only`); combining it
  with `--all`/`--completed` is a usage error.
- The CLI decides by the listing's `submissionCount`; if a submission arrives in between, `DELETE`
  answers 409 `attempt_submitted` and the command fails with that message (nothing deleted).

## Decision 7: MCP gets no tool

The MCP server's tools wrap safe, mostly additive api operations; there is deliberately no tool
that deletes a kata or a workspace. Deleting an attempt is the same kind of destructive operation.
Abandon-as-hide is reversible, so an `abandon_attempt` tool was considered; it was rejected
because giving up a kata is a decision the learner makes about their own learning, and an agent
"tidying up" open attempts would hide exactly the attempts the learner wanted to come back to. The
agent can point the learner to `katalog attempt abandon` or the attempt page. `list_my_attempts`
inherits the default and no longer lists abandoned attempts; `get_attempt` shows `abandonedAt`.
The MCP spec is unchanged (its tool list is exhaustive already).

## Decision 8: events

- `attempt.deleted {"attempt": id, "kata": "<owner>/<name>"}` to the learner and the kata's
  writers: their lists and counts change (Alice's kata page loses one "started").
- `attempt.updated` on abandon and restore, same recipients as for a push; harmless for the
  writers, whose views do not filter abandoned attempts, and it keeps one publish helper.
- `notification.read {"user": id}` to users whose unread notifications were deleted with the
  attempt; the web's inbox counter refetches on it. A new `notification.deleted` was rejected: the
  clients would treat it exactly like `notification.read` with a user.

## Risks and trade-offs

- An abandoned attempt still counts as open in the dashboard's "open attempts" number
  (Decision 3). If that confuses, a later change can subtract abandoned attempts there.
- Deleting while the git service is down fails with 503 rather than leaving storage behind;
  `repos.Service.Delete` already documents the rare "row gone, storage left" case on a failed
  commit.
- The workspace guide (`AGENTS.md.tmpl`) does not yet mention `katalog attempt abandon`; agents
  learn it from `katalog --help`.
