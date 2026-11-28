## Context

### The three tabs today

The Katas page is one layout route (`frontend/projects/www/src/app/pages/katas-layout/katas-layout.ts`)
with the heading "Katas", a row of link tabs and a `router-outlet`. Each tab is its own component:

| Tab | Address | Component | Request for the first page | Controls |
|---|---|---|---|---|
| All | `/katas` | `pages/katas/katas.ts` | `GET /api/v1/search/katas?limit=10` | filter bar, sort |
| My katas | `/katas/mine` | `pages/my-katas/my-katas.ts` | `GET /api/v1/katas?owner=alice&limit=10` | none |
| My attempts | `/katas/attempts` | `pages/attempts/attempts.ts` | `GET /api/v1/attempts?limit=10` | All / Open / Completed |

All three page with the shared helper `PagedList` (`frontend/projects/www/src/app/lists/paged-list.ts`):
10 rows at first, "Load more" appends 10 and writes the number shown into the address as `n`
(`/katas/attempts?n=20`), and a live event refetches the rows on screen without dropping the ones loaded
with "Load more".

The **filter bar** on All is the kit component `kt-filter-bar` holding a `kt-search-input` and one
`kt-combobox` per filter. A *combobox* here is a text input with a suggestion popup (the WAI-ARIA
combobox pattern, web-app requirement "Autocomplete control"): typing `g` into Language asks the api for
matching values and shows `go 61`, `gleam 2`; choosing one *commits* it, which navigates to the new
address. The suggestions come from the *facets endpoint* `GET /api/v1/search/katas/facets`: given a
`field` (language, tool, topic, difficulty, owner), a `term` and the other active filters, it answers the
values of that field among the katas a search could return, each with a count. A worked request from the
web-app spec: on `/katas?q=pool&topic=concurrency`, typing `g` into Language sends
`/api/v1/search/katas/facets?field=language&term=g&topic=concurrency&limit=10` (no `q`, no `language`).

### Why the own tabs have no filters

`kata-lists` (archived as `openspec/changes/archive/2026-11-28-kata-lists/`) decided in its Decision 9
to offer "only what the api offers": `GET /api/v1/katas` filters by exact owner, language, tool, topic,
difficulty and licence but has neither text search nor an order; `GET /api/v1/attempts` has only `state`.
The owner reversed that on 2026-11-28 (proposal.md). This design says how each tab gets the same
controls, and what the api must add for that.

### What the existing apis can and cannot do

- `GET /api/v1/search/katas` (spec `search`, "Kata search") **never returns drafts or private katas,
  also for their owner**. Its WHERE clause starts with `k.latest_version_id IS NOT NULL AND
  r.visibility = 'signed_in'` (`backend/internal/search/fulltext.go`, `filterSQL`). A *draft* is a kata
  without any published version (spec `katas`, "Drafts"): it has a name and a git repository but no row
  in `kata_versions`, hence no manifest (no title, summary, languages, …) and no `search_tsv` (the
  PostgreSQL full-text vector the search matches against).
- `GET /api/v1/katas` (spec `katas`, "Catalogue listing") **does** return the requester's drafts and
  private katas (`backend/internal/katas/handlers.go`, `List`: `r.visibility = 'signed_in' OR
  r.owner_id = <me>`). It LEFT JOINs the latest version, so a draft's classification columns are NULL
  and an exact filter such as `language=go` already excludes it. It pages by *cursor*: `after=<id of the
  last kata shown>`, ordered by `k.id DESC` (newest first, ids are time-ordered UUIDs), and has no
  `total`.
- `GET /api/v1/attempts` (spec `attempts`, "Listing own attempts") pages by offset with `total` and
  `nextOffset`, filters by `state=open|completed`, and orders by last activity
  (`GREATEST(a.updated_at, ar.pushed_at) DESC`). Each attempt joins the **attempted** version
  (`a.kata_version_id`), whose manifest supplies the row's title, summary, languages, tools, topics,
  difficulty and minutes.

## Goals / Non-Goals

**Goals:**

- My katas and My attempts offer the search box, the comboboxes with counted suggestions, a sort control
  and keep everything in the address, like All.
- Suggestions on the own tabs come from the user's own katas or attempts, so `rust` is not suggested to
  an author who has no Rust kata.
- Every new api parameter is optional; without it, every existing client (CLI, MCP, dashboard, profile)
  gets the same answer as today.
- Each tab keeps its own query when the user switches tabs.

**Non-Goals:**

- Changing the All tab, the search api or the search facets.
- Semantic (embedding) search on the own lists.
- A Drafts / Published / Private filter on My katas (see Decision 8).
- A licence filter on any tab (see Decision 8).
- New CLI flags or MCP tool parameters (Decision 9).
- The profile's Katas tab (`/<handle>/katas`, from `profile-hub`): it lists another user's katas and stays
  as `profile-hub` defines it.

## Decisions

### 1. My katas filters through `GET /api/v1/katas`, not through the search

The obvious idea is "My katas is the catalogue query with `owner=<me>`":
`/api/v1/search/katas?owner=alice&language=go`. It fails on exactly the rows that make My katas worth
having. Take `alice` with three katas:

| Kata | State | Search with `owner=alice` | Listing with `owner=alice` |
|---|---|---|---|
| `alice/go-worker-pool` | published, readable | returned | returned |
| `alice/sql-joins` | published, **private** | **missing** | returned, `visibility` `private` |
| `alice/rust-lifetimes` | **draft** | **missing** | returned, `draft` true |

The search excludes drafts and private katas by requirement ("also for `alice`"), and for good reason:
its semantic half reads vectors from Qdrant, its full-text half reads `kata_versions.search_tsv`, and a
draft has neither. Letting the owner see them would mean a second visibility rule inside the search,
in both halves, and a draft could still never match text.

So My katas stays on the listing it already uses, and the listing learns what the filter bar needs:
`q`, `maxMinutes`, `sort` and offset paging (Decisions 2 and 4). The listing's existing exact filters
(`language`, `tool`, `topic`, `difficulty`, `license`, `owner`) already match the search's semantics for
the classification fields: "the latest version lists the value".

The request for `/katas/mine?q=pool&language=go&sort=title&n=20` becomes, for its first chunk,

```
GET /api/v1/katas?owner=alice&q=pool&language=go&sort=title&offset=0&limit=20
```

*Rejected: the search with `owner=<me>` and a new "include my drafts and private katas" switch.* It would
break the search's simplest promise (never drafts, never private), leak private katas into a code path
that also feeds Qdrant payload filters, and still not match a draft by text.
*Rejected: filtering My katas in the browser.* Only the first 10 rows are loaded; a filter must not
depend on how far the user scrolled, and suggestions need counts over all katas.

### 2. Text on the own lists is a word filter, not a ranked search

`q` on the listing and on the attempts means: **every word of `q` occurs, case-insensitively, as part of
the kata's name, title or summary.** A word is a run of letters and digits, as in the search's
`anyWordQuery` (`backend/internal/search/fulltext.go`), at most 32 words, `q` at most 500 characters.
For attempts, title and summary are those of the attempted version, as shown in the attempt row.

Worked example, `alice`'s katas:

| Kata | name | title | summary |
|---|---|---|---|
| A | `go-worker-pool` | Worker pool with channels | Fan out jobs to goroutines |
| B | `rust-lifetimes` | (draft: none) | (draft: none) |
| C | `sql-joins` | Joins by example | Inner, outer and lateral joins in PostgreSQL |

- `q=pool` → A (name and title).
- `q=worker channels` → A (both words occur).
- `q=pool joins` → nothing (no kata has both words).
- `q=lifetimes` → B: a draft is found by its name.
- `q=Pool` → A: case does not matter.

The order stays the one the user chose (Decision 5); text does not rank.

Implementation sketch: split `q` with the search's word regexp, and for each word add
`AND (r.name ILIKE ? OR v.manifest->>'title' ILIKE ? OR v.manifest->>'summary' ILIKE ?)` with
`%word%`; words contain only letters and digits, so `%` and `_` cannot appear and no escaping is
needed. A personal list is small (tens of rows), so a sequential scan is fine.

*Rejected: the search's full-text matching* (`v.search_tsv @@ to_tsquery('simple', 'pool | joins')`).
It is "any word" with ranking: `pool joins` would *widen* the list to A and C, which is what a ranked
catalogue search wants and the opposite of what a filter on a short own list wants. It also matches the
instructions body, so a kata appears for a word the user cannot see in the row, and drafts have no
`search_tsv` at all.
*Rejected: relevance order when `q` is given* (as on All). Without ranking there is no relevance; the
sort control therefore stays visible with text on the own tabs (on All it hides, because the search
requires relevance order with `q`).
*Rejected: matching languages, tools and topics too.* They have their own comboboxes; mixing them into
the text match makes `q=go` match every Go kata, not the ones about "go".

### 3. Drafts under filters

A draft has no classification. Rules, all of which fall out of the existing LEFT JOIN and need no special
case:

- any of `language`, `tool`, `topic`, `difficulty`, `license`, `maxMinutes` excludes drafts
  (`/katas/mine?language=rust` does **not** show the draft `rust-lifetimes`, even if its name says rust);
- `q` matches a draft by its name (Decision 2);
- `sort=title` orders a draft by its name (the search's title order already uses
  `lower(coalesce(nullif(v.manifest->>'title', ''), r.name))`);
- `sort=popular` and `sort=stars` count 0 for a draft, so drafts end up among the unpopular katas,
  newest first;
- drafts contribute no facet values (Decision 6), so a draft never makes `rust` a suggestion.

*Rejected: drafts pass every classification filter* ("a draft might become a Rust kata"). The row then
contradicts the chip above it: the user filters by Rust and sees a row without the Rust badge.
*Rejected: reading a draft's `kata.yaml` from `main` for its classification.* That is the git server's
working tree, can be invalid, and would need a read per draft per request.

### 4. Paging of the listing: offset beside the cursor

The listing pages by cursor (`after`): "katas with an id smaller than the last one shown". That works for
newest-first only; under `sort=title` the next page is not "ids below X". Two ways out:

| Option | Page 2 of `sort=title` | Cost |
|---|---|---|
| keyset on `(title, id)` | `after=<title>,<id>` | a composite cursor per order, four orders |
| **offset** | `offset=10&limit=10` | rows skipped are re-read; trivial at tens of rows |

The listing gains `offset` (0 or more). `after` stays for newest-first cursor clients; `after` together
with `offset`, or `after` with a `sort` other than `newest`, is rejected with 400 `bad_request`.
When `offset` is given, the answer also carries `total` (the number of katas the request would yield
without `offset` and `limit`) and `nextOffset` (`offset + limit` when that is below `total`, else `null`),
the same contract as `GET /api/v1/attempts`. The web app always sends `offset`, also `offset=0`, so My
katas can say "Showing 10 of 12" like the other tabs.

```
GET /api/v1/katas?owner=alice&offset=0&limit=10
→ {"katas":[…10…], "total":12, "nextOffset":10}
GET /api/v1/katas?owner=alice&limit=10          (cursor client, unchanged)
→ {"katas":[…10…]}
```

*Rejected: `total` on every answer.* `kata-lists` rejected a count on cursor requests (its Decision 3)
and nothing changed for cursor clients; tying the count to `offset` keeps their answers as they are.
*Rejected: dropping `after`.* Nothing in the repo uses it after this change except the My katas page,
but it is a published api parameter, and keeping it costs one branch.

### 5. Orders

| Tab | Orders (first is default) | Api value | SQL |
|---|---|---|---|
| My katas | Newest, Title, Popular, Most starred | `sort=newest\|title\|popular\|stars` | the search's `browseOrder` (`backend/internal/search/fulltext.go`) |
| My attempts | Last activity, Started, Title | `sort=activity\|started\|title` | `GREATEST(a.updated_at, ar.pushed_at) DESC`; `a.created_at DESC`; `lower(coalesce(nullif(v.manifest->>'title',''), kr.name))` |

Ties always break by newer first (`k.id DESC`, `a.id DESC`), as in "Browse order". My katas reuses the
four orders of All, labels included, so the control looks the same; `browseOrder` moves to a place both
packages can import (or `katas` exports an equivalent the search then uses), so "popular" means the same
thing on both tabs (distinct learners in the last 90 days).

The default order is not written to the address: `/katas/attempts` means Last activity,
`/katas/attempts?sort=title` means Title, exactly as `/katas` omits `sort=newest`.

*Rejected: orders by progress or difficulty on My attempts.* Nobody asked; "what needs me" is better
served by the status choice (Decision 7).
*Rejected: no order on My katas* (the `kata-lists` position). The owner asked for the same sort control
"where it makes sense", and every order of All makes sense for one's own katas.

### 6. Facets: two new endpoints with the search's contract, scoped to the list

The comboboxes need counted suggestions from the user's own data:

```
GET /api/v1/katas/facets?field=language&term=r&owner=alice&limit=10
→ {"values":[{"value":"rust","count":2}]}

GET /api/v1/attempts/facets?field=owner&term=a&state=open&limit=10
→ {"values":[{"value":"alice","count":3},{"value":"katalog","count":1}]}
```

Both follow "Facet value suggestions" in the search spec: `field` one of `language`, `tool`, `topic`,
`difficulty`, `owner`; `term` matched anywhere, values starting with it first, then by count, then
alphabetically; `limit` 1 to 50, default 10; the other filters of the list narrow the counted rows, the
field's own filter does not. They differ in **what is counted**:

- `GET /api/v1/katas/facets`: the latest versions of the katas `GET /api/v1/katas` would return to the
  requester with the same filters, counted per kata. So `alice` gets values from her private
  `alice/sql-joins`, `bob` does not; drafts have no version and contribute nothing.
- `GET /api/v1/attempts/facets`: the attempted versions of the requester's attempts that
  `GET /api/v1/attempts` would return with the same filters, counted per attempt; `owner` values are the
  attempted katas' owners. Signed-in only (401 otherwise), like the listing.

One more difference from the search facets: **`q` narrows the counts.** The search facets ignore `q`
because a semantic match cannot be counted exactly; the own lists match text exactly (Decision 2), so
counting with `q` keeps the promise that "filtering by a value yields as many rows as its count". On
`/katas/mine?q=pool`, typing `g` into Language therefore sends
`/api/v1/katas/facets?field=language&term=g&owner=alice&q=pool&limit=10`.

The SQL that turns a manifest into values (`facetValueSet` in `backend/internal/search/facets.go`)
becomes shared, so all three facet endpoints produce the same values from the same manifest.

*Rejected: extending `/api/v1/search/katas/facets` with an owner scope that includes private katas.*
Same objection as Decision 1: it would break "never from drafts or private repositories".
*Rejected: one generic endpoint* (`/api/v1/facets?list=katas|attempts|search`). The three lists have
different filters, visibility and auth; one handler would just switch over three implementations behind
a less obvious address.
*Rejected: suggestions from the loaded rows only.* With 10 rows loaded the user would never be offered
a value from row 11, and counts would be wrong.

### 7. Attempt status: `status` in the api, "Needs corrections" in the tab

An attempt's status (spec `attempts`, "Attempt status and progress") is one of `in_progress`,
`submitted`, `needs_corrections`, `passed`. Today the list filters only by `state`: `open` (not passed)
and `completed` (passed). The owner asked for status filtering, "maybe needs_corrections".

- The api gains `status`, one of the four values, combined with everything else by AND. `state` keeps
  its meaning; `state=completed&status=submitted` is valid and simply empty.
- The tab's segmented control becomes **All / Open / Needs corrections / Completed**, written to the
  address as `state=open`, `state=needs_corrections`, `state=completed`. The page maps
  `state=needs_corrections` to the api's `status=needs_corrections`; the other two pass through.

```
/katas/attempts?state=needs_corrections&language=go
→ GET /api/v1/attempts?status=needs_corrections&language=go&limit=10
```

*Rejected: replacing `state` by `status` everywhere.* `state=open` is printed in places this change does
not own: the `attempt-reminders` notification links to `/attempts?state=open`, `katalog attempts` sends
`state=open` by default, and `profile-hub`'s scenario uses `/bob/attempts?state=open`.
*Rejected: a Status combobox with four values beside the segmented control.* Two controls for one
property, and the combination "Open + Passed" would be offered.
*Rejected: In progress and Submitted in the segmented control.* Six options do not fit a phone row, and
"waiting for review" is not something the learner can act on. The api offers them for later.

### 8. Which controls on which tab

| Control | All | My katas | My attempts |
|---|---|---|---|
| Search box (`q`) | ranked search | word filter | word filter |
| Language, Tool, Topic, Difficulty | ✓ | ✓ | ✓ (attempted version) |
| Max minutes | ✓ | ✓ | ✓ (attempted version) |
| Owner | ✓ | – (always the user) | ✓ (the kata's owner) |
| Not passed yet (`forMe`) | ✓ (signed in) | – | – (the status choice covers it) |
| Status (`state`) | – | – | All / Open / Needs corrections / Completed |
| Sort | Newest, Title, Popular, Most starred; hidden with text | same four, also with text | Last activity, Started, Title, also with text |
| Clear | ✓ | ✓ | ✓ |

"Clear" removes text and filters and keeps the order, as on All. With an active filter and no rows the
list says "No katas match." / "No attempts match." with Clear, instead of the first-time empty texts
("You have no katas yet…", "No attempts yet. Find a kata").

The owner's request names "licence" among the filters. All has no licence combobox today (the search api
has no licence filter, only the listing does), so there is nothing to copy; adding licence would mean
changing the search, which this change leaves alone. It is listed under Open Questions.

*Rejected: a Drafts / Published / Private filter on My katas* (`kata-lists` named it as the first
candidate). Not asked for; the rows already mark drafts and private katas, and `q`/sort cover "find my
draft". Easy to add later as a segmented control like the attempt status.
*Rejected: exactly the All filter set on every tab.* Owner on My katas is always the user; `forMe` on
My attempts duplicates "Open".

### 9. CLI and MCP: no change

`katalog attempts` (`backend/internal/cli/cmd_attempt.go`) and the MCP tool `list_my_attempts`
(`backend/internal/mcpserver/tools.go`) send only `state`. Neither uses `GET /api/v1/katas` for listing. Every new parameter is
optional, so both keep working byte for byte. Exposing the filters there (`katalog attempts
--language go --status needs_corrections`) is trivial on the api side but adds flags, help text, tests
and MCP schema; nobody asked, and an agent can already filter the JSON it gets.

*Rejected: adding the flags now "because it is trivial".* Each flag is a public interface to keep; wait
for a request.

### 10. Switching tabs: each tab keeps its own query

`kata-lists` made the tabs plain links to `/katas`, `/katas/mine`, `/katas/attempts`, so switching
drops every filter. With filters on all tabs that loses work:

1. `bob` on `/katas/attempts?state=needs_corrections&language=go` opens All to look something up;
2. comes back with the My attempts tab → today he lands on `/katas/attempts`, filters gone.

Decision: `KatasLayout` remembers, in memory, the last query string of each tab (taken from the router
on every navigation inside the layout) and builds each tab's link from it. Step 2 then lands on
`/katas/attempts?state=needs_corrections&language=go`. The link is a real `href`, so "open in new tab"
carries the query too. `n` is not remembered (the list starts at 10 when returning through a tab; the
back button still restores `n` from history). The memory lives as long as the app is loaded; a reload or
a new browser tab starts with bare tabs except the current one, which is in the address.

*Rejected: carrying the query across tabs* (`/katas?language=go` → My katas → `/katas/mine?language=go`).
The filter sets differ (Decision 8): `owner` and `forMe` mean nothing on My katas, `state` nothing on All,
and a user who filtered the catalogue by Go would find My katas mysteriously short.
*Rejected: dropping the query* (today's behaviour). Loses work, as in the example.
*Rejected: `sessionStorage` / `localStorage`.* Surviving a reload is not asked for, and a stored filter
that silently applies days later is confusing.

### 11. One filter-bar helper for three tabs

`pages/katas/katas.ts` holds the logic the other two tabs need: the URL keys, the form ↔ address
round-trip (`submit()`, `clear()`, `sortBy()`), the normalisers (`slug`, `level`, `minutes`,
`ownerName`), the chip display (`capitalised`, `atMost`) and the facet source. It is extracted into
`frontend/projects/www/src/app/lists/list-filters.ts`, parameterised by:

| | All | My katas | My attempts |
|---|---|---|---|
| base path | `/katas` | `/katas/mine` | `/katas/attempts` (or `/<handle>/attempts` on the profile) |
| keys | q, language, tool, topic, difficulty, maxMinutes, owner, forMe | q, language, tool, topic, difficulty, maxMinutes | q, language, tool, topic, difficulty, maxMinutes, owner, state |
| facets | `/api/v1/search/katas/facets`, without `q` | `/api/v1/katas/facets` with `owner=<me>` and `q` | `/api/v1/attempts/facets` with `q` |
| orders | newest, title, popular, stars | newest, title, popular, stars | activity, started, title |
| order hidden with text | yes | no | no |

Each tab keeps its own template (the rows and empty texts differ) and composes the helper, as it composes
`PagedList`.

*Rejected: one page component with a `tab` input.* `kata-lists` rejected that already (its Decision 2):
three templates behind one switch.
*Rejected: a `kt-list-filters` component in the kit.* The kit (`frontend/projects/shared/src/kit/`) is
domain-free and shared with the admin app; facet endpoints and kata keys are www's business.

## Risks / Trade-offs

- [The own lists' text filter behaves differently from All's search: `pool joins` narrows on My katas and
  widens on All] → The placeholder differs ("Filter your katas by name, title or summary"), and the
  behaviour is the one a short personal list needs; recorded in Decision 2.
- [Offset paging can repeat or skip a row when an attempt's activity changes between pages] → Already the
  case today for My attempts; `PagedList` de-duplicates by key, and live refresh refetches the shown rows.
- [Popular order on My katas runs the 90-day aggregate per request] → Bounded by the owner's own katas;
  the same "counter column" upgrade noted in the search applies.
- [`ILIKE '%word%'` cannot use an index] → Lists are per user (tens of rows); the attempts query already
  filters by `ar.owner_id` first.
- [`profile-hub` lands in parallel and mounts the attempts list on the profile] → The list keeps taking its
  base path as an input (`profile-hub` makes the hard-coded `PATH` an input); the filter helper takes the
  same base path. See below.

## Migration Plan

No data migration and no new index. Deploy backend and frontend together as usual; the old frontend
ignores the new fields, the new frontend needs the new parameters (deploying the frontend first would get
400s for `sort` on `/api/v1/katas` until the api is updated, which is the usual order of this repo's
single deploy anyway). Rollback: revert both.

## Relation to other changes

- **`kata-lists`** (archived): this change reverses its Decision 9 and builds on its `PagedList`, rows and
  layout.
- **`profile-hub`** (being implemented): its web-app delta renames and modifies "Public profile page",
  "Account pages", "Account inbox", "Notification settings page", "Workspace pages", "Kata page" and
  "Application layout", and adds "Own profile tabs" and "Handle-free addresses". This change modifies
  "Katas page", "Own katas page" and "Attempts page", none of which `profile-hub` touches, so the MODIFIED
  blocks here are written against the current text of `openspec/specs/web-app/spec.md` and stay valid
  whichever change is archived first. "Own profile tabs" says the profile's Attempts tab "SHALL show the
  list of the Katas page's My attempts tab, with its filter and paging kept in the tab's own address";
  after this change that list carries the whole filter bar, so the profile tab gets it too, at
  `/<handle>/attempts?…`. Its scenario (`/bob/attempts?state=open`, choosing the completed filter gives
  `/bob/attempts?state=completed`) stays true because `state` keeps its values. If `profile-hub` is
  archived first, re-read "Own profile tabs" before archiving this change; no edit is expected.
- **`attempt-reminders`** (archived): links to `/attempts?state=open`; unchanged meaning.
- **Other open changes** (`global-search`, `top-bar`, `cli-device-login`, `cli-self-update`,
  `kata-export`, `questionnaires`): none of their deltas modifies "Katas page", "Own katas page",
  "Attempts page", "Catalogue listing" or "Listing own attempts" (checked by their headings at the time
  of writing).

## Open Questions

- Licence filter: should All (and then the own tabs) get one? It needs a `license` filter on the search
  and its facets first. Not part of this change.
- Should `n` be remembered per tab too (Decision 10)? Left out for simplicity; trivial to add.
