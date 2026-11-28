## Why

A **kata check** is the instance's AI reading one commit of a kata (e.g. `v1.2.0` of `alice/go-worker-pool`) and
judging it: outcome `ok`, `advice` or `flagged`, with findings and recommendations. It is stored as a row of
`kata_checks` with a **trigger** saying why it ran:

| trigger | who starts it | when |
|---|---|---|
| `publish` | the api | `alice` pushes the tag `v1.2.0`; the version is `pending_check` until the check passes |
| `dry_run` | `alice` (`katalog kata check`) | she wants to see the findings for `main` before tagging |
| `deferred` | the api's sweep | a version was published unchecked under the policy `allow` and checks can run again |
| `recheck` | an admin | the admin asks for the latest version to be judged again |

Since `kata-checks` (archived as `openspec/changes/archive/2026-11-28-kata-checks/`, its design's Decision 16, which
answered the shaping proposal's "decided 10": no automatic backfill, an admin re-checks instead) the admin
Submissions tab at `/admin/ai/submissions` opens with a button **"Re-check latest versions"** and the line "Runs the
current prompt and model on the latest version of every kata that has one." Pressing it and confirming "Queue
checks of the latest version of 42 katas" sends `POST /api/v1/admin/kata-checks/recheck` with `{}`; the api queues
one `recheck` check per kata, as a **batched job** (sent through the provider's batch interface at half price,
answered within minutes to hours), and answers `{"queued": 41, "skipped": 1, "batch": true}`.

The owner decided on 2026-11-28 to **drop that bulk re-check**. One button that sends every kata on the instance
to a paid model, and can put any of them on hold (a flagged re-check moves a published version to `held` and the
previous version becomes the latest again), is too big a lever for the admin page's first row, and nobody has a
use for it: what an admin actually wants is to look at one submission and have *that* kata judged again. Decision
16's bulk re-check is therefore overturned. What stays:

- the **Re-check** control on the detail page `/admin/ai/submissions/kata_check/<id>`, which re-checks that one
  kata's latest version;
- the **automatic checks** when AI becomes available again: the sweep (`sweepChecks` in
  `backend/internal/katas/katacheck_states.go`) still queues a `publish` check for every version waiting in
  `pending_check` and, under `allow`, a `deferred` check for every version published unchecked.

While looking at the same page the owner also saw two layout faults in the list's **filter bar** (the band of
filter controls above a list, `kt-filter-bar` in `frontend/projects/shared/src/kit/data/filter-bar.ts`, used by
every filtered list in `www` and `admin`): the "Flagged only" toggle must never be clipped, and the copy of the
**pager** (previous, three page positions, next) at the end of the bar sometimes drops onto a row of its own and
then sits at the *left* edge, so the row starts with a divider and the empty placeholder of "no previous page".

## What Changes

Before, on `/admin/ai/submissions` at roughly 1100 px:

```text
[↻ Re-check latest versions]  Runs the current prompt and model on the latest version of every kata that has one.
┌──────────────────────────────────────────────────────────────────────────────────────────────┐
│ [Search kata, owner or learner] [All kinds ▾] [All statuses ▾] [☐ Flagged only] From [..] To [..] │
│ │ [<] [ ] [1] [2] [>]                                                                         │  ← pager wrapped, left
└──────────────────────────────────────────────────────────────────────────────────────────────┘
```

After:

```text
┌──────────────────────────────────────────────────────────────────────────────────────────────┐
│ [Search kata, owner or learner] [All kinds ▾] [All statuses ▾] [☐ Flagged only] From [..] To [..] │
│                                                                       │ [<] [ ] [1] [2] [>]   │  ← right end
└──────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **Removed:** the "Re-check latest versions" button, its explanatory line and its result notice on the
  Submissions tab; the endpoint `POST /api/v1/admin/kata-checks/recheck` (handler `Recheck`, its route, its tests);
  the field `publishedKatas` of `GET /api/v1/admin/ai/submissions`, which only fed the button's confirmation text.
- **New endpoint for the kept per-kata re-check:** the detail page used the bulk endpoint with
  `{"katas": ["alice/go-worker-pool"]}`, so removing the endpoint would have removed it too. It now calls
  `POST /api/v1/admin/katas/alice/go-worker-pool/recheck` (no body) and gets `202 {"queued": true, "batch": true}`;
  `queued` is `false` when that version already has a check queued or running, and a kata without a published
  version is answered `409 no_version`. The check itself is unchanged: trigger `recheck`, batched, never
  escalated.
- **Batch code stays, and stays live.** Batched jobs are still produced by `deferred` checks and by the per-kata
  re-check, so the Anthropic Message Batches and OpenRouter Batch paths are not dormant; nothing about them or
  about the setting `batch.kataCheck` (default `auto`) changes. The Settings tab's hint now says what is batched
  ("an admin's re-check of a kata and the later checks of versions published unchecked").
- **Filter bar:** toggles, segmented choices and labelled fields keep their full width; the top pager always ends
  at the right edge of the bar, on the filters' last row when there is room and on a row of its own otherwise;
  in a bar with a pager, Clear follows the filters instead of being pushed to the right.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `kata-checks`: "Kata re-checks" becomes one kata's latest version through
  `POST /api/v1/admin/katas/{owner}/{name}/recheck`, with no request for every kata; the "Re-check batched"
  scenario of "Kata checks" names one kata.
- `admin-app`: "AI settings page" loses the bulk re-check on the Submissions tab; the detail's re-check shows
  whether the check was queued.
- `web-app`: "List paging" says where the top page controls go when they do not fit on the filters' row.

## Impact

- Backend: `backend/internal/katas/katacheck_admin.go` (`Recheck` → `RecheckKata`, `publishedKatas` removed),
  `backend/internal/katas/routes.go`, `backend/internal/katas/katacheck_test.go`.
- Admin app: `frontend/projects/admin/src/app/pages/ai/submissions.ts`, `submission.ts`, `ai.html`, `area.spec.ts`;
  `frontend/projects/shared/src/models.ts` (`AdminRecheckResult`, `AdminAiItemList`).
- Shared kit: `frontend/projects/shared/src/kit/data/filter-bar.ts` (CSS only), which every `www` and `admin`
  list with a filter bar uses.
- No migration: the trigger value `recheck` stays, and old `recheck` rows remain readable.
- CLI and MCP: nothing; they never called the admin endpoint (the CLI only labels the trigger `recheck`).
