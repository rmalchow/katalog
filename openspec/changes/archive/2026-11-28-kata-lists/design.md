## Context

### Three lists, three implementations

Today a signed-in user meets katas in three pages of the `www` app (the learner-facing Angular app in
`frontend/projects/www/`), each written on its own:

- **`/katas`**, `pages/katas/katas.ts` + `katas.html`: the public **catalogue**. It calls the search api
  `GET /api/v1/search/katas` (not `GET /api/v1/katas`), which answers with *offset paging*: the client
  asks for `offset=20&limit=20` ("skip 20, give me 20") and gets back `total` (how many results exist)
  and `nextOffset` (`40`, or `null` when nothing more can be loaded). The page shows 20 rows, "Load more"
  appends 20, and the number shown is kept in the URL as `n` (`/katas?language=go&n=40`), so reloading
  restores 40 rows. It has a *filter bar* (`kt-filter-bar`: a search input, autocomplete comboboxes for
  language, tool, topic, difficulty, max minutes, owner, the "Not passed yet" toggle and the order
  choice). It does **not** refresh live.
- **`/katas/mine`**, `pages/my-katas/my-katas.ts`: the user's own katas from `GET /api/v1/katas?owner=<me>`.
  That endpoint uses *cursor paging*: the client passes `after=<id of the last kata it has>` and gets the
  next `limit` katas, but no total. It loads 50 at a time. Its rows show "3 started · 1 passed", fetched
  with one `GET /api/v1/katas/{owner}/{name}/attempts?limit=1` **per published kata** (the code says so:
  `// ponytail: one request per published kata of the loaded page (N+1)`). It refreshes live.
- **`/attempts`**, `pages/attempts/attempts.ts`: the user's attempts from `GET /api/v1/attempts`, which
  has no paging at all (`backend/internal/attempts/handlers.go`, `List`: `h.rows(..., 100000, u.ID)` and
  the comment `// ponytail: no paging`). A segmented control filters All / Open / Completed
  (`?state=open`). It refreshes live.

All three render rows with the kit's generic `li[ktRow]` (`frontend/projects/shared/src/kit/data/list.ts`):
a *media* slot (the leading tech icon), a title line, one *secondary* line and an *end* slot for badges,
the whole row wrapped in one `<a>`. Because the whole row is one link, nothing inside it can be a link of
its own (an `<a>` inside an `<a>` is invalid HTML), which is one reason the owner is shown as plain text.

### What the api returns today

`GET /api/v1/katas` items are `katas.Summary` (`backend/internal/katas/views.go`), built by one SQL query
(`summarySelect`) whose rows become JSON like this:

```json
{
  "id": "0193…", "owner": "alice", "name": "go-worker-pool", "draft": false, "visibility": "signed_in",
  "title": "Worker pool with channels", "summary": "Fan work out to N goroutines…", "license": "MIT",
  "languages": ["go"], "tools": [], "topics": ["concurrency"], "difficulty": "intermediate",
  "estimatedMinutes": 45,
  "latestVersion": { "version": "v1.2.0", "commit": "9f3c…", "publishedAt": "2026-11-25T10:12:00Z" },
  "stars": 12
}
```

So the listing already carries everything the rich row needs **except the attempt counts**. `stats`
(`attemptsStarted`, `attemptsPassed`, and, from the in-flight `review-requests` change,
`openReviewRequests`) exists only on the detail `GET /api/v1/katas/alice/go-worker-pool`, computed by a
separate query in `handlers.go`. The search's results embed the same `Summary` (spec `search`, "Kata
search": "Each result SHALL contain the kata's catalogue listing item"), via `Service.Summaries`, which
also runs `summarySelect`. The avatar needs no api field: `kt-avatar` (`shared/src/kit/core/avatar.ts`)
draws the handle's first letter in a circle.

`GET /api/v1/attempts` items (`attempts.Item`, `backend/internal/attempts/views.go`) carry a `kata`
(`KataRef`) with only `owner`, `name`, `title`, `languages`, `tools` and `available`; the manifest of the
attempted version is already loaded for each row (`h.items` unmarshals it to count objectives), so
summary, topics, difficulty and minutes are free to add.

### Relation to other changes

This change was first written on 2026-11-28 and **revised the same day, before any work started**, when
the owner reshaped the whole site (shaping proposal `docs/proposals/site-structure/`): the side
navigation goes, a top bar with search, inbox and an avatar menu replaces it, and the profile `/<handle>`
becomes the hub for everything personal. The revision removed this change's side-navigation work and
moved the attempts list from `/attempts` to `/katas/attempts`. The other changes:

- **`notifications`** and **`review-requests`** are archived. Their text is the base of the MODIFIED
  blocks here. `review-requests` gave the kata listing `stats.openReviewRequests` and the Reviews tab
  `/katas/<owner>/<name>/reviews`, which the My katas rows link to.
- **`attempt-reminders`** (in flight) only adds a `notifications` requirement, but its reminder links
  "Your open attempts" to `/attempts?state=open`. That address keeps working through the redirect of
  Decision 1b, so `attempt-reminders` needs no edit.
- **`profile-tagline`** (queued) modifies `Public profile page`. This change does **not** modify that
  requirement: the profile's rows change through the general `Kata rows` requirement ("every list of
  katas in `www`"), so the two deltas never collide.
- **`profile-hub`** (after this one) shows the same attempts list as the profile's Attempts tab
  (`/<handle>/attempts`) and a profile Katas tab built from `PagedList` and `kt-kata-row`; both are built
  here first, which is why `profile-hub` depends on this change.
- **`top-bar`** (last) removes the side navigation. Until then the side navigation keeps its entries;
  this change only points its Attempts entry at `/katas/attempts`.

The `Dashboard` requirement ("the three most recently active open attempts with kata, status and
progress") is likewise left as it is; the Continue strip gets attempt rows through `Kata rows`.

## Goals / Non-Goals

**Goals:**
- One Katas page with three link tabs (All, My katas, My attempts) under one prefix `/katas`, one list behaviour (filter band, paging by 10, `n` in the URL,
  live refresh) and one row component.
- Rows that answer "who wrote it, how fresh, what is it about, is it any good" at a glance.
- No request per row anywhere; the N+1 in `/katas/mine` is removed.
- CLI and MCP behaviour unchanged.

**Non-Goals:**
- The side navigation. It is removed by `top-bar`; this change only re-points its Attempts entry.
- New filters or orders for My katas and Attempts (see Decision 9).
- A "Starred" tab, a "Reviews to do" tab, or tabs for workspaces.
- Rich rows on the workspace page (`/workspaces/<id>` lists the attempts in a workspace; its rows are
  about the workspace's files and stay as they are) and in the admin application.
- Avatars from images (there are none; `kt-avatar` stays the initial letter).

## Decisions

### 1. No side-navigation work (revised)

The first draft of this change regrouped the side navigation (`shell/nav.ts`) into "Learn: Dashboard,
Katas, Workspaces" and dropped the Build group. The owner has since decided that the side navigation goes
entirely (`docs/proposals/site-structure/`, change `top-bar`). Regrouping it now would be work that
`top-bar` throws away a few changes later, and it would make this change's `Application layout` delta
collide with `profile-hub`'s and `top-bar`'s. So the side navigation stays exactly as it is, with one
edit: its Attempts entry links to `/katas/attempts` instead of `/attempts`. In the meantime the nav marks
"Attempts" on `/katas/attempts` and "My katas" on `/katas/mine`, as it does today; no spec text changes,
because "Application layout" names the entries without their paths.

*Rejected: keeping the regrouping because it is "nearly free".* It is not: it changes `NavEntry` in the
shared kit (`also` prefixes), the nav unit tests and two e2e specs, all of which `top-bar` deletes.

### 1b. The attempts list moves to `/katas/attempts`; `/attempts` redirects

The owner named the three tabs **All**, **My katas** and **My attempts**, and the coordinator settled their
addresses as `/katas`, `/katas/mine` and `/katas/attempts`. Before and after:

```
before                          after
/katas            catalogue     /katas              All          (tab)
/katas/mine       own katas     /katas/mine         My katas     (tab)
/attempts         own attempts  /katas/attempts     My attempts  (tab)
                                /attempts           → redirect to /katas/attempts, query kept
/attempts/<id>    attempt page  /attempts/<id>      unchanged
```

Why move it at all: with every tab under `/katas`, the page is one subtree of the router (one layout
route with a path, Decision 2), and "Katas" can be marked current on the whole subtree by one prefix
once `top-bar` puts a Katas entry into the avatar menu. Why keep `/attempts/<id>`: it is the most linked
address of the app (notification links `"/attempts/" + id` in `backend/internal/attempts/notify.go`,
`reminders.go`, review-request links `/attempts/<id>#submission-<n>` in `requests.go`, the CLI's output),
it is a page of its own rather than a tab, and moving it would only add redirects.

The redirect keeps the query, so the reminder's link works:

```
/attempts?state=open        → /katas/attempts?state=open
/attempts?state=open&n=20   → /katas/attempts?state=open&n=20
```

It is an Angular route `{ path: 'attempts', pathMatch: 'full', redirectTo: … }` with a function that
copies the query parameters (Angular's string `redirectTo` drops nothing either, but the function makes
it explicit and testable). The route keeps no guard: a signed-out visitor reaches `/katas/attempts`,
whose guard sends them to `/signin?returnTo=/katas/attempts?state=open`.

*Rejected: `/katas/attempts` only, without a redirect.* `attempt-reminders` emails and bookmarks would
break; that change is in flight and must not be edited.
*Rejected: keeping `/attempts` as the tab's address.* The tab would sit outside the page's prefix, and
the owner's site map groups it under Katas.

### 2. The tabs live in a layout route; each tab stays its own page component

The heading "Katas" and the tab row are rendered by a parent route without a path of its own, whose
children are the three existing paths:

```ts
{ path: 'attempts', pathMatch: 'full', redirectTo: ({ queryParams }) => /* /katas/attempts + same query */ },
{
  path: 'katas',
  loadComponent: () => import('./pages/katas-layout/katas-layout').then((m) => m.KatasLayout),
  children: [
    { path: '', pathMatch: 'full', title: 'Katas', loadComponent: …KatasPage },
    { path: 'mine', title: 'My katas', canActivate: [authGuard], loadComponent: …MyKatasPage },
    { path: 'attempts', title: 'My attempts', canActivate: [authGuard], loadComponent: …AttemptsPage },
  ],
},
```

`KatasLayout` holds `<kt-page heading="Katas">`, the tab row (`kt-subnav`, the kit's "tab-styled row of
router links" already used by the account pages and the kata page) and a `<router-outlet>`. Angular keeps
a parent route's component alive while only its child changes, so switching from Katas to Attempts does
not re-render the heading or tabs: no flicker, and focus can stay on the tab the user activated. The
existing routes `katas/:owner/:name` and `attempts/:id` stay outside the layout (they are full pages of
their own; `katas/:owner/:name` has three segments and never matches a two-segment tab path); the layout
route goes before them and before `:handle`.

*Rejected: one component with a `tab` input switching three templates.* It would merge three pages with
different data sources into one file, and a tab would no longer be lazily loaded.
*Rejected: each page rendering the heading and tabs itself.* Simple, but the header re-renders on every
switch, and three copies of the tab list drift.
*Rejected: tabs as buttons (`role="tablist"`).* ARIA tabs switch panels in place without changing the
address; the owner wants each tab to have its own linkable URL, which is what links do. The kit's
`kt-subnav` marks the current link with `aria-current="page"`.

Signed-out visitors see `/katas` without the tab row (`KatasLayout` hides it when `Session.me()` is
null): the other two tabs would only send them to sign-in.

### 3. One list helper, three data sources

The shared behaviour is a small class in `frontend/projects/www/src/app/lists/paged-list.ts`, used by
each tab component through composition (not inheritance):

```ts
const list = new PagedList<Attempt>({
  pageSize: 10,
  fetch: (offset, limit) => api.get<AttemptPage>('/api/v1/attempts', { ...filter, offset, limit }),
  key: (a) => a.id,
});
list.rows();       // signal: what is shown
list.total();      // signal: number | null  ("Showing 10 of 23" or "Showing 10")
list.hasMore();    // signal
list.loadMore();   // appends 10, then navigates to ?n=20 (replaceUrl)
list.restore(n);   // fetch the first n, in requests of at most the api's maximum
list.refresh();    // live: refetch the first rows().length rows, keep them on screen, swallow errors
```

A tab supplies only `fetch` (and, for cursor paging, a variant that passes `after` instead of `offset`):

| Tab | Request for page 2 | Total | Max per request |
|---|---|---|---|
| Katas | `GET /api/v1/search/katas?…&offset=10&limit=10` | `total` | 50 |
| My katas | `GET /api/v1/katas?owner=alice&after=<id of 10th>&limit=10` | none | 100 |
| My attempts | `GET /api/v1/attempts?state=open&offset=10&limit=10` | `total` | 100 |

The footer is the existing `kt-more` (`shared/src/kit/data/more.ts`), which already renders both
"Showing 10" (cursor pager) and "Showing 10 of 23" (offset pager). The catalogue's existing "narrow the
search" notice (when `nextOffset` is `null` below `total`) stays a catalogue concern.

`n` is handled the same way on all three tabs: `/katas/attempts?n=30` restores 30 rows; any value that is not a
multiple of 10 of at least 20 is ignored and 10 rows are shown. Changing the filter or order navigates
without `n`, which starts over. The catalogue's existing upper bound stays as the search's reach: offset
500 + 10 = `n` at most 510.

*Rejected: a generic `kt-paged-list` component in the kit.* The kit (`frontend/projects/shared/src/kit/`)
is shared with the admin app and knows nothing of katas; a signals helper in `www` is the smaller step and
can move to the kit if the admin app ever needs it.
*Rejected: adding `total` to `GET /api/v1/katas`* so that My katas could say "Showing 10 of 12". It needs
a second `count(*)` per request for a list that rarely exceeds one page; `kt-more` already handles a
missing total.

### 4. Ten per page, sent explicitly; api defaults untouched

The owner's decision (2026-11-28): every tab loads 10 and "Load more" fetches 10. The web app always sends
`limit=10`. The api defaults stay: `GET /api/v1/katas` 50, `GET /api/v1/search/katas` 20, and
`GET /api/v1/attempts` everything. So `katalog search` (default 20), `katalog attempts` (all) and the MCP
tools `search_katas` / `list_my_attempts` answer exactly as before.

A worked example on the catalogue:

```
open /katas?language=go               → GET /api/v1/search/katas?language=go&limit=10
                                        ← 10 results, total 61, nextOffset 10      "Showing 10 of 61"
Load more                             → GET …&offset=10&limit=10, address becomes /katas?language=go&n=20
reload /katas?language=go&n=120       → offset=0&limit=50, offset=50&limit=50, offset=100&limit=20
```

*Rejected: changing the api defaults to 10.* It would silently change what the CLI and MCP agents see;
an agent calling `search_katas` without `limit` would get half the results it gets today.

### 5. Attempts listing: offset paging like the search, unpaged without `limit`

`GET /api/v1/attempts` orders by last activity (`GREATEST(a.updated_at, ar.pushed_at) DESC, a.id DESC`).
Cursor paging by `after=<id>` does not work for an order whose key changes: an attempt the learner pushes
to jumps to the top, and a cursor pointing at it would skip or repeat rows. Offset paging has the same
weakness only between pages while data changes, which the live refresh already covers by refetching from
offset 0. So the endpoint takes `offset` and `limit` like the search and answers like it:

```
GET /api/v1/attempts?state=open&limit=10
{ "attempts": [ …10… ], "total": 23, "nextOffset": 10 }

GET /api/v1/attempts?state=open&offset=20&limit=10
{ "attempts": [ …3… ], "total": 23, "nextOffset": null }

GET /api/v1/attempts                       (the CLI, the MCP tool, the dashboard today)
{ "attempts": [ …23… ], "total": 23, "nextOffset": null }
```

`total` is one `count(*)` with the same `WHERE`. `limit` is 1 to 100 like `GET /api/v1/katas`; there is
no upper bound on `offset` (unlike the search's 500, which exists because semantic candidates are
capped). The dashboard's Continue strip, which shows three attempts, switches to `limit=3`.

*Rejected: `after`/`limit` like `GET /api/v1/katas`.* Unstable under the activity order, as above.
*Rejected: making `limit` default to 50.* It would truncate `katalog attempts` for a learner with many
attempts; the owner asked for the api defaults to stay.

### 6. Counts in the listing, in the same query

`summarySelect` gains three correlated subqueries:

```sql
(SELECT count(*) FROM attempts a WHERE a.kata_id = k.id)                            AS attempts_started,
(SELECT count(*) FROM attempts a WHERE a.kata_id = k.id AND a.passed_at IS NOT NULL) AS attempts_passed,
(SELECT count(*) FROM review_requests rr WHERE rr.kata_id = k.id AND rr.state = 'open') AS open_review_requests
```

The third line only once `review-requests` has landed (its table exists). `attempts_kata_id_idx` exists
(`backend/migrations/00007_attempts.sql`), so each subquery is an index range scan, and a page has at most
100 katas. `Summary` gains `Stats Stats \`json:"stats"\``; the detail keeps embedding `Summary`, so its
`stats` now comes from the same query and the separate query in `handlers.go` goes. Because the search
builds its results with `Service.Summaries`, which also uses `summarySelect`, search results get `stats`
for free; the katas delta says so in "Kata stats".

The result for the example kata:

```json
{ "owner": "alice", "name": "go-worker-pool", …, "stars": 12,
  "stats": { "attemptsStarted": 47, "attemptsPassed": 19, "openReviewRequests": 3 } }
```

On `/katas/mine` this replaces ten `GET …/attempts?limit=1` requests per page with nothing.

*Rejected: counter columns* (`katas.attempts_started`, like `katas.star_count` from `kata-stars`). Stars
change through one handler; attempts are started, passed and (with deleted users or katas) removed along
several paths, and every one would have to keep a counter in step. Worth it only if the subqueries show up
as slow.
*Rejected: a batch endpoint* `GET /api/v1/katas/stats?ids=…`. Still a second request per page, and one
more endpoint to secure for private katas.

### 7. Attempt rows show the attempted version's kata data

`KataRef` gains `summary`, `topics`, `difficulty` and `estimatedMinutes`, read from the manifest of the
**attempted** version, which `h.items` already loads. So an attempt at `v1.1.0` shows what the learner
started, even if `v1.2.0` changed the summary; this matches how `languages` and `tools` already behave
("Languages of the attempted version").

The attempt row shows neither the kata's latest version line nor its stars and counts: the row's subject
is the learner's attempt, and the space goes to the attempt's version, status, progress and last
activity. That also avoids answering for a kata that became private (`available: false`), whose stars
and stats the learner may no longer see.

*Rejected: embedding the full `katas.Summary` in each attempt.* It would need the kata's latest version
and counts per attempt (a join into `summarySelect`) and a visibility check per row, for data the row does
not show.

### 8. One row component, in `www`, with a stretched title link

`kt-kata-row` and `kt-attempt-row` live in `frontend/projects/www/src/app/lists/`, next to `PagedList`.
Both render the same `kt-kata-head` (title, owner, version line, summary, tags) and differ in the last
line. They are `li` elements so that `kt-list` keeps working (empty state, busy state, focus hand-over).

Desktop (list about 900 px wide; the `[Private]` badge appears on My katas only):

```
┌────────────────────────────────────────────────────────────────────────────────────────────┐
│ ┌──┐  Worker pool with channels                                   ★ 12 · 47 started · 19 passed │
│ │🐹│  (A) @alice · v1.2.0 · published 3 days ago                                  [Private] │
│ └──┘  Fan work out to N goroutines and collect results without leaking them; covers    │
│       buffered channels, sync.WaitGroup and context cancellation…                      │
│       🐹 Go   🐳 Docker   #concurrency  #channels   intermediate   45 min               │
└────────────────────────────────────────────────────────────────────────────────────────────┘
```

Attempt row (desktop):

```
┌────────────────────────────────────────────────────────────────────────────────────────────┐
│ ┌──┐  Worker pool with channels                                        In progress  v1.1.0 │
│ │🐹│  (A) @alice                                                  ▓▓▓▓░░░░░░  2/5   2 h ago │
│ └──┘  Fan work out to N goroutines and collect results without leaking them…            │
│       🐹 Go   #concurrency   intermediate   45 min                                       │
└────────────────────────────────────────────────────────────────────────────────────────────┘
```

Phone (390 px): the end column moves below the text, every part on its own line, nothing scrolls
sideways (the kit's row already does this under a 36rem container width):

```
┌──────────────────────────────────┐
│ ┌──┐ Worker pool with channels   │
│ │🐹│ (A) @alice                   │
│ └──┘ v1.2.0 · published 3 days ago│
│ Fan work out to N goroutines and │
│ collect results without leaking… │
│ 🐹 Go  #concurrency               │
│ intermediate · 45 min            │
│ ★ 12 · 47 started · 19 passed    │
└──────────────────────────────────┘
```

**Stretched link.** The row is no longer one `<a>`: the title is the link (to `/katas/alice/go-worker-pool`
or `/attempts/<id>`), and a CSS `::after` on it covers the whole row so a click anywhere still opens it.
The owner link (`@alice` → `/alice`) and, on My katas, the review requests link sit above that overlay
(`position: relative; z-index: 1`). Keyboard users tab to the title link, then to the owner link. This is
why the kit's `ktRow [link]` (one anchor around everything) cannot be reused as is; the new rows use
`ktRow` without `link` and bring their own anchor.

*Rejected: the whole row as one `<a>` and the owner as text.* The owner asked for a linked `@handle`.
*Rejected: putting the row in the kit (`frontend/projects/shared/src/kit`).* The kit is domain-free and
shared with the admin app, which lists no katas.

**Details settled here:**
- Version line: `v1.2.0 · published 3 days ago` (relative time from `latestVersion.publishedAt`, the
  kit's `kt-time`, full date as tooltip); a draft shows `Draft · not published`.
- Summary: clamped to two lines at every width (`line-clamp: 2`); the full text is on the kata page.
- Tags: languages then tools, icon and display name, then topics as `#topic`; at most four tags, the rest
  as `+2` with the full list as its accessible name.
- Counts: `★ 12` with text alternative "12 stars", "47 started", "19 passed"; shown for every published
  kata, zeros included, so rows align. Drafts show no counts.
- Owner: avatar plus `@alice` linked to `/alice`; the platform owner (`katalog`, which has no profile)
  as `@katalog` without a link; omitted on the profile page, where the heading already names the owner.
  It stays on My katas, where it is always the user, so that switching tabs does not change the row's
  shape.
- The leading media icon keeps the existing rule ("Technology icons": first language, else first tool,
  else the generic kata glyph).

### 9. Filters and orders: only what the api offers

| Tab | Filter band | Order |
|---|---|---|
| Katas | the existing filter bar (text, language, tool, topic, difficulty, max minutes, owner, not passed yet) | newest / title / popular / stars without text, relevance with text |
| My katas | none | newest first (fixed) |
| My attempts | All / Open / Completed (`?state=`) | most recent activity (fixed) |

*Rejected: a filter bar and orders on My katas.* `GET /api/v1/katas` filters exactly but has no text
search and no order parameter; an author typically has a handful of katas; nobody asked. A Drafts /
Published toggle would be the first candidate if that changes.
*Rejected: orders on Attempts.* "Most recent activity" is what "continue where I left off" needs.

### 10. Live refresh on the All tab: only rows the user can hear about

My katas and Attempts keep their existing subscriptions. The catalogue gains one, but events are only
sent to the users concerned (spec `live-events`, "Event types and recipients": attempt events go to the
learner and the kata's writers, `kata.version.published` to the writers). So the All tab refetches its
shown rows when `kata.version.published`, `attempt.updated` or `review.posted` names a kata it shows, and
on every `hello` after the first (as every live page does). Worked example: `alice` browses `/katas` and
sees her own `go-worker-pool` with "47 started"; `bob` starts an attempt; `alice` receives
`attempt.updated` (she writes the kata), the tab refetches its 10 rows and shows "48 started".

*Rejected: broadcasting catalogue changes to every stream.* Every publish would wake every open
catalogue for a count change on one row; the catalogue is a browsing page where a count that is a few
minutes stale is harmless.

### 11. The open review request count on My katas

The count is `stats.openReviewRequests` from Decision 6, shown as `3 review requests` linking to
`/katas/alice/go-worker-pool/reviews` (the tab `review-requests` added), only when non-zero.
`review-requests` is archived, so the count is unconditional.

## Risks / Trade-offs

- [Correlated subqueries slow the catalogue on large instances] → They run per listed kata (≤100), on an
  index. If a browse page ever takes noticeably longer, switch to counter columns (Decision 6, rejected
  for now) without changing the api.
- [Offset paging on attempts can skip or repeat a row when activity reorders the list between "Load more"
  clicks] → The same trade-off the catalogue accepted; the live refresh refetches from offset 0 on the
  event that caused the reorder, and the helper drops duplicates by `key`.
- [Ten rows per page means more "Load more" clicks for heavy users] → `n` in the URL keeps the expanded
  list across reloads and back navigation.
- [The stretched link pattern hides text selection inside the row] → Owner and review links stay
  selectable and clickable above the overlay; the summary is fully readable on the kata page.
- [Two addresses for one list once `profile-hub` lands (`/katas/attempts` and `/<handle>/attempts`)] →
  Deliberate (owner's site map); both render the same component, so they cannot drift.

## Migration Plan

No database migration. The api changes are additive (new fields, new optional parameters); old clients
ignore them. Deploy the api before or with the web app; the web app needs `stats` in the listing and
`total` from `/api/v1/attempts`. Rollback is redeploying the previous images.

## Open Questions

None blocking. Candidates for later: a Drafts / Published filter on My katas; a "Starred" tab.
