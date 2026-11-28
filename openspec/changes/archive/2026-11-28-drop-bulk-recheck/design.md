## Context

Read `proposal.md` first. Vocabulary, each with the value it takes in this repo:

- **Kata check, trigger.** A row of `kata_checks` judging one commit of a kata, linked to an `ai_jobs` row of kind
  `kata_check`. Its `trigger` is `publish`, `dry_run`, `deferred` or `recheck` (`TriggerPublish` …
  `TriggerRecheck` in `backend/internal/katas/katacheck_kind.go`).
- **Latest version.** `katas.latest_version_id`: the newest *published* version of a kata. A kata with tags that
  are all still `pending_check` or `held` has none.
- **Batched job.** An `ai_jobs` row queued with `Batch: true`. While the kata check task's batch mode
  (`batch.kataCheck` in `GET /api/v1/admin/ai`, `auto` by default, or `off`) is `auto` and the provider has a batch
  interface the api implements (Anthropic Message Batches; OpenRouter's Batch API with data policy `none`), the
  worker collects queued batched jobs and submits them as one batch, polled at most once a minute, at the batch
  price; otherwise each is sent as a single request. `queueCheck(..., checkRequest{batch: true})` is the only place
  a kata check asks for it.
- **The sweep.** `sweepChecks` in `backend/internal/katas/katacheck_states.go`, run periodically while checks are
  ready: a `publish` check (single request) for each `pending_check` version without a live check, and under the
  unchecked-publish policy `allow` a `deferred` check (batched) for each version published unchecked.
- **Filter bar.** `<kt-filter-bar band>` (`frontend/projects/shared/src/kit/data/filter-bar.ts`): a wrapping flex
  row of filter controls, a trailing **Clear** button that is always rendered (`visibility: hidden` while no filter
  is set, so nothing shifts) and optionally `<kt-pager top>`, the list's page controls repeated at the end of the
  bar. Its CSS is unencapsulated and scoped by the `kt-filter-bar` selector.

## Goals / Non-Goals

**Goals:** no way to re-check every kata at once, anywhere (UI or API); the detail page's per-kata re-check keeps
working exactly as before; the automatic checks keep working; a filter bar whose toggle is never squeezed and
whose pager never ends up at the left edge.

**Non-goals:** deleting or changing the provider batch code; changing whether a re-check is batched or escalated;
a re-check of a specific (non-latest) version; any change to the sweep.

## Decisions

### Decision 1: Remove the bulk re-check completely, including its API

The kata-checks design's Decision 16 introduced `POST /api/v1/admin/kata-checks/recheck` with body `{}` (every
kata with a latest version, private ones included) or `{"katas": [... up to 100 refs]}`, and the Submissions tab's
"Re-check latest versions" button that sent `{}` after a confirmation naming the count from the list's
`publishedKatas` field. It was the replacement for the shaping proposal's "decided 10" (no automatic backfill when
the prompt or model changes). The owner overturned it on 2026-11-28. Removed:

- the button, the line "Runs the current prompt and model on the latest version of every kata that has one.", the
  result notice ("Queued 41 checks (1 skipped) through the provider's batch interface.") and the error notice on
  `/admin/ai/submissions` (`frontend/projects/admin/src/app/pages/ai/submissions.ts`);
- the handler `Recheck` and its route in `backend/internal/katas/katacheck_admin.go` and `routes.go`; a request to
  the old path now gets the mux's 404;
- `publishedKatas` from `GET /api/v1/admin/ai/submissions` (and `Service.publishedKatas`, one `count(*)` per list
  request): its only reader was the confirmation text.

"Decided 10" itself stands: nothing is re-checked automatically when the prompt, model or settings change. After
such a change an admin re-checks the katas they care about one by one, from their detail pages.

Rejected:

- **Keep the endpoint, drop only the button.** An admin-only endpoint nobody calls is still a lever (a script or a
  curious admin with the browser console sends every kata to a paid model and can hold any of them), and its
  `{}`-means-everything body is exactly what the owner wanted gone. A spec requirement for an endpoint no client
  uses would also be a requirement nobody tests from the outside.
- **Keep it with a smaller cap (e.g. 10 katas).** Still a bulk action without a use; the per-kata control covers the
  real case.

### Decision 2: The per-kata re-check gets its own endpoint

The detail page's **Re-check** (`frontend/projects/admin/src/app/pages/ai/submission.ts`, shown for every kata
check whose kata still exists, with the confirmation "Re-check alice/go-worker-pool") used the bulk endpoint with
`{"katas": ["alice/go-worker-pool"]}`. Removing the endpoint (Decision 1) would have removed it too, so it moves to
a route next to the existing release route:

```text
POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/release   (exists)
POST /api/v1/admin/katas/{owner}/{name}/recheck                      (new, admin only, no body)
```

Worked example. `v1.2.0` is the latest version of `alice/go-worker-pool`, the provider is Anthropic, batch mode
`auto`:

```text
POST /api/v1/admin/katas/alice/go-worker-pool/recheck
→ 202 {"queued": true, "batch": true}
  kata_checks: new row, trigger 'recheck', version v1.2.0, requested_by carol; ai_jobs: kata_check, batch true
  page: "Re-check queued through the provider's batch interface (results within minutes to hours)."

POST /api/v1/admin/katas/alice/go-worker-pool/recheck        (again, while the first is still queued)
→ 202 {"queued": false, "batch": true}
  page: "The latest version already has a check queued or running."

POST /api/v1/admin/katas/alice/untagged/recheck              (a kata with no published version)
→ 409 {"error": {"code": "no_version", ...}}

POST /api/v1/admin/katas/alice/nope/recheck                  → 404 not_found
any of the above while kata checks are not configured        → 409 ai_off
```

Everything about the check itself is as before: it re-checks the **latest** version, trigger `recheck`, batched
(`batch: true`), no digest (so it is never answered from a stored result), never escalated (kata-checks
"Kata check escalation"), and its outcome applies the state rule (a `flagged` re-check holds a published version).
The answer drops `skipped` (a count) for `queued` (a boolean) because it is about one kata now;
`AdminRecheckResult` in `frontend/projects/shared/src/models.ts` follows.

Rejected:

- **Keep `POST /api/v1/admin/kata-checks/recheck` but require exactly one kata in `katas`.** A list-shaped body that
  must have one entry, under a name that says "all re-checks", invites the bulk form back; a kata-scoped path says
  what it does and matches the release route.
- **Re-check the version the submission shows** (`/versions/{version}/recheck`). Closer to the word "per-version",
  but the detail page also shows dry-run checks of `main`, which have no version, and the control has always
  re-checked the kata's latest version (Decision 16 and the admin-app spec's "a control that re-checks its kata").
  Changing what it re-checks is a separate decision for the owner (see Open Questions).
- **Make the single re-check a single request instead of batched.** One kata through a batch can take minutes to
  hours, so a single request would answer faster; but it changes cost and behaviour beyond what was decided and
  would make the batch path's only admin-facing user disappear. Left as an open question.

### Decision 3: The batch code stays, and is not dormant

The brief asked to leave the provider batch code dormant behind the per-task batch setting if dropping the bulk
re-check left it unused. It does not leave it unused, so nothing is made dormant and nothing is deleted:

| batched job | still produced? | where |
|---|---|---|
| bulk `recheck` of every kata | **no** (this change) | was `Recheck` in `katacheck_admin.go` |
| per-kata `recheck` from the detail page | yes | `RecheckKata`, `checkRequest{batch: true}` |
| `deferred` check of a version published unchecked under `allow` | yes | `sweepChecks`, `queue(c, TriggerDeferred, true)` |

So the Anthropic Message Batches and OpenRouter Batch clients, the worker's batch loop and the batch prices keep
running whenever `batch.kataCheck` is `auto`. Two facts worth stating plainly because the brief assumed otherwise:

- `batch.kataCheck` defaults to **`auto`**, not `off` (ai-provider "AI settings": "a batch mode for the kata check
  task (`auto` or `off`, default `auto`)"). This change does not flip the default.
- In practice the batch path now sees much less traffic: one job per admin click, plus `deferred` checks only on
  instances that chose `allow`. With the default policy `hold` there are no `deferred` checks at all, so on a
  default instance the only batched jobs are an admin's single re-checks.

The specs keep their wording: kata-checks "Kata checks" still says checks with trigger `deferred` or `recheck` are
batched jobs (true; only its scenario now names one kata), and the ai-provider batch requirements are generic
("41 batched kata check jobs" can still come from the sweep, which queues up to 100 per round). The admin Settings
hint under "Kata checks through a batch interface" said "Half price for re-checks"; it now says "Half price for an
admin's re-check of a kata and for the later checks of versions published unchecked" (`ai.html`).

Whether to delete the batch code (and the setting) because it now carries so little is left to the owner.

### Decision 4: Filter bar layout, fixed in the shared kit

Every filtered list uses the same `kt-filter-bar`, so the fix goes there and every list gets it. The old rules:

```css
kt-filter-bar .kt-filter-clear { margin-left: auto; order: 1; }
kt-filter-bar kt-pager[top]   { order: 2; margin-left: var(--space-4); padding-left: var(--space-4); border-left: 1px solid …; }
```

Clear (`order: 1`) took all free space with its auto margin and the pager (`order: 2`) followed it. When the pager
did not fit after Clear, flex-wrap moved it alone to a new row, where nothing pushed it right: it started at the
left edge with its divider and, on page 1, the empty "previous page" placeholder first: `│ [<] [ ] [1] [2] [>]`.
Because Clear is always rendered (only hidden), this also happened with no filter set. Rendered in a static copy
of the rules at 1300 px, 1100 px, 950 px, 800 px, 600 px and 380 px, the pager wrapped and sat on the left at 1300
px and 380 px.

The new rules:

```css
kt-filter-bar > [ktToggle], kt-filter-bar > kt-segmented, kt-filter-bar > label { flex: none; max-width: 100%; }
kt-filter-bar .kt-filter-clear { order: 1; }
kt-filter-bar:not(:has(> kt-pager[top])) .kt-filter-clear { margin-left: auto; }
kt-filter-bar kt-pager[top] { order: 2; flex: none; margin-left: auto; padding-left: …; border-left: …; }
```

- The pager's own `margin-left: auto` takes the free space of whichever row it is on, so it ends at the right edge
  both on the filters' row and on a row of its own. Clear no longer competes for that space when there is a pager
  (two auto margins would split it and leave Clear floating in the middle); it follows the last filter. Without a
  pager (the admin Usage tab's filter bar) Clear keeps its old place at the right end.
- Toggles (`button[ktToggle]`, e.g. "Flagged only", "Not passed yet"), segmented choices and labelled fields (the
  "From"/"To" date labels) are `flex: none`: they wrap as a whole instead of being shrunk. I could not reproduce the
  clipped "Flagged only" in the static copy (the global `button { white-space: nowrap }` already keeps its text on
  one line) and could not look at the signed-in admin page; `flex: none` removes the one way left for the bar to
  squeeze it, and `max-width: 100%` keeps it inside a very narrow bar.

The `www` lists, reasoned through: the catalogue (`/katas`), My katas, the profile's katas, the workspaces and the
questionnaires lists have comboboxes with `flex: 1 1 10rem` that grow to fill each row, so the pager's auto margin
gets no space there and it sits right after the last control, at the right edge, as before; when it wraps it now
goes right instead of left. `/katas/attempts` gives the search box a row of its own (`flex: 1 1 100%`) and is
otherwise the same. Their Clear moves from the right end to just after the last filter, which on those rows is
the same place whenever the comboboxes fill the row. The kit page (`/kit`) has no pager and is unchanged. The
web-app "List paging" requirement already describes where the top pager goes ("at the right end of the filter
bar, set apart … by a gap and a divider"), so it gets the wrapped case as one clause and one scenario; the toggle
rule is a kit detail and has no spec text.

Rejected:

- **Give the pager `flex-grow` and right-align its content.** It ends right as well, but its divider then sits at
  the left of the grown box, far from the controls.
- **Hide the divider when the pager wraps.** CSS cannot tell that an item wrapped; it would need a ResizeObserver
  for a cosmetic detail. On a row of its own at the right the divider still reads as "apart from the filters".
- **Fix it only in the admin Submissions page's styles.** Every list with a pager in the bar has the same fault.

## Risks / Trade-offs

- An admin who relied on the bulk re-check after changing the prompt or model now has to re-check katas one by
  one. Accepted by the owner's decision.
- `:has()` needs Chrome 105, Safari 15.4, Firefox 121; older browsers ignore that one rule, and Clear then sits
  after the filters even in a bar without a pager, a harmless difference.
- A single re-check through a batch interface may take minutes to hours; the page says so in its notice.

## Migration Plan

None. No table changes; `recheck` remains a valid trigger and old `recheck` rows stay readable. A client that still
calls `POST /api/v1/admin/kata-checks/recheck` gets 404; the only such client was the admin app, changed here.

## Open Questions

- Delete the provider batch code and the `batch.kataCheck` setting, now that only single admin re-checks and
  `deferred` checks under `allow` use it? (Decision 3; left in place, fully working.)
- Should the detail page's single re-check be sent as a single request (faster, regular price) rather than batched?
- Should Re-check on the detail of a check of an older version re-check *that* version rather than the latest?
