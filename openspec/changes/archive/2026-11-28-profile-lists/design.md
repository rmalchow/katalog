## Context

### The two tabs today

| Tab | Address | Component | Request for the first page | Controls |
|---|---|---|---|---|
| Katas | `/<handle>/katas` | `pages/profile/katas.ts` | `GET /api/v1/katas?owner=alice&limit=10` | none |
| Workspaces | `/<handle>/workspaces` | `pages/profile/workspaces/workspaces.ts` | `GET /api/v1/workspaces` (all) | none |

The Katas tab already uses `PagedList` (`frontend/projects/www/src/app/lists/paged-list.ts`), the helper
behind every list tab of the Katas page: it shows 10 rows, "Load more" fetches 10 more and writes the
number shown into the address as `n` (`/alice/katas?n=20`), and a live event refetches what is on screen
without dropping rows loaded with "Load more". It pages with the *cursor* `after=<id of the last kata>`:
the api answers the next 10 after that id. A cursor survives rows being inserted while you read, but it
cannot tell how many rows there are, so the tab cannot say "Showing 10 of 12". The Workspaces tab does not
page at all: one request, every workspace, and a plain `kt-list`.

### What the apis can do today

`GET /api/v1/katas` (requirement "Catalogue listing") was extended by `kata-list-filters` for
`/katas/mine` and already has everything a profile list needs:

```
GET /api/v1/katas?owner=alice&q=pool&language=go&sort=title&offset=0&limit=10
→ {"katas":[…10…], "total":12, "nextOffset":10}
```

It lists published, non-private katas to anyone, plus drafts and private katas the requester may write.
So the same request from `alice` returns her drafts, from `bob` only her public published katas: the
"drafts included on your own profile" rule is already the api's, not the page's. Its suggestion endpoint
`GET /api/v1/katas/facets?field=language&term=r&owner=alice&q=pool` answers the values of one filter
among exactly those katas, with counts (`rust 2`, `ruby 1`).

`GET /api/v1/workspaces` (requirement "Reading workspaces", `backend/internal/workspaces/handlers.go`)
had no parameter at all and answered `{"workspaces":[…]}`, newest first. Its readers outside the web app:
`katalog workspace status` and `katalog workspace regenerate` (`backend/internal/cli/cmd_workspace.go`) and `katalog setup`
(`backend/internal/cli/cmd_setup.go`) decode only `workspaces`; the MCP server does not call it.

`outdated` is not a column. `Service.view` (`backend/internal/workspaces/service.go`) computes it per
row: it renders the template data the workspace would be generated with now (instance name, handle,
persona text, agent …), hashes that together with the core template digest and the agent's commit
(`inputsDigest`), and compares the hash with `workspaces.inputs_digest` stored at the last generation.
A renamed handle, an edited persona or a new core template all flip it without touching the workspace
row.

## Goals / Non-Goals

**Goals**

- Both tabs look like the other pages: content in a `kt-section`.
- The Katas tab behaves like `/katas/mine`: search, filters, order, "Showing N of M", all in the address.
- The Workspaces tab can be searched and narrowed to outdated workspaces, and pages by 10.
- No change for the CLI and MCP.

**Non-Goals**

- A sort control for workspaces (Decision 4).
- Persona or agent comboboxes for workspaces (Decision 3).
- Filters on the Overview tab's three newest katas.

## Decisions

### 1. The Katas tab reuses My katas' api and helper unchanged

The tab sends what `/katas/mine` sends, with the profile's handle as `owner`:

```
/alice/katas?q=pool&language=go&sort=title
  → GET /api/v1/katas?owner=alice&q=pool&language=go&sort=title&offset=0&limit=10
  typing "r" into Language
  → GET /api/v1/katas/facets?field=language&term=r&owner=alice&q=pool&language=…(cleared)…
```

The filter code is the `list-filters.ts` helper `kata-list-filters` extracted from the catalogue page
(URL keys to form and back, submit, clear keeping the order, the default order left out of the address,
a facet source with a fixed context such as `owner=alice`). No backend change is needed for this tab.

The filter bar is offered to everyone who can see the tab, not only on the own profile: the listing is
public anyway, and a visitor looking at a prolific author's 40 katas wants "only the Rust ones" as much as
the author does. Owner is not a filter (it is fixed by the address), and the catalogue's "Not passed yet"
toggle is left out as on `/katas/mine`.

*Rejected:* a separate own-profile-only filter set. It would make the tab behave differently depending on
who looks at it, while the data difference (drafts, private katas) is already handled by the api.

*Rejected:* sending the tab through the search api (`GET /api/v1/search/katas`), as the All tab does. The
search never returns drafts or private katas (kata-list-filters, Decision 1), so the own profile would
lose them.

### 2. Workspaces: filter and page in memory in the handler

`GET /api/v1/workspaces` gains:

| Parameter | Values | Meaning |
|---|---|---|
| `q` | at most 500 characters | every word (run of letters and digits, at most 32, `listing.Words`) occurs case-insensitively in the workspace name, the persona's name or title, or the agent's name or title |
| `outdated` | `true` / `false` | only workspaces with that `outdated` |
| `offset` | 0 or more, default 0 | skip that many |
| `limit` | 1 to 100 | at most that many; absent means all from `offset` |

Every answer carries `total` (matches before `offset`/`limit`) and `nextOffset` (`offset + limit` when
more follow, else `null`). Worked example with `bob`'s three workspaces, newest first:

| name | persona | agent | outdated |
|---|---|---|---|
| `sql-notes` | Beginner coach | Claude Code | false |
| `rust-practice` | Beginner coach | OpenCode | false |
| `go-practice` | Socratic questioner | Claude Code | true |

```
GET /api/v1/workspaces                 → sql-notes, rust-practice, go-practice  total 3  nextOffset null
GET /api/v1/workspaces?q=PRACTICE      → rust-practice, go-practice             total 2
GET /api/v1/workspaces?q=coach%20claude → sql-notes                              total 1
GET /api/v1/workspaces?outdated=true   → go-practice                            total 1
GET /api/v1/workspaces?limit=2         → sql-notes, rust-practice               total 3  nextOffset 2
GET /api/v1/workspaces?outdated=yes    → 400 bad_request
```

The handler asks `Service.List` for all of the caller's workspaces (as before), keeps those matching
`q` and `outdated`, counts them, and slices `offset`/`limit`. This is the only place `outdated` exists
(see Context), and a user owns a handful of workspaces, so reading all of them per request costs one
query and a few hashes. The shortcut is marked with a `ponytail:` comment naming the upgrade.

*Rejected:* filtering in SQL. `q` could be SQL (`ILIKE` over the joined names and titles, as
`listing.WordFilter` does for katas), but `outdated` cannot without storing it, and mixing a SQL `q`
with a Go `outdated` makes `total` and `offset` wrong unless the Go pass sees every row anyway.

*Rejected:* storing `outdated` in a column. It would have to be recomputed for every workspace whenever a
persona or agent repository is pushed, a core template ships or a user renames themselves; a missed path
shows a stale flag. Computing it on read is what made it correct in the first place.

*Rejected:* answering the old shape (no `total`/`nextOffset`) when no parameter is given. The extra keys
break nothing (Go's JSON decoder in the CLI ignores unknown fields), and one shape is simpler for the web
app and for the next reader. This matches `GET /api/v1/attempts`, which answers `total`/`nextOffset`
always and is unpaged without `limit`.

### 3. Workspace facets: only "outdated"

The owner asked for "simple facets that fit (e.g. outdated)". `outdated` is the one that answers a real
question ("which of my workspaces should I regenerate?"); it becomes a segmented choice All / Outdated /
Up to date (`?outdated=true` / `?outdated=false`, All omitted).

*Rejected:* Persona and Agent comboboxes with a facet endpoint like `GET /api/v1/katas/facets`. The
platform ships two personas and a few agents, a user has a handful of workspaces, and the search box
already matches persona and agent names and titles (`q=coach` finds every Beginner coach workspace).
A new endpoint and two comboboxes would buy nothing the text does not.

*Rejected:* a "not generated" facet (`generatedCommit` `null`). That state only follows a git failure
during creation, and such a workspace already reports `outdated` `true`, so the Outdated choice finds it.

### 4. No order parameter for workspaces

Newest first stays the only order. With a handful of rows and a search box, a Title order is noise.
Adding `sort` later is backwards compatible.

### 5. Section cards and the empty states

Each tab's content goes into a `kt-section`: heading "Katas" (icon `my-katas`) and "Workspaces" with the
"New workspace" action in the card's heading row (its `[actions]` slot) and the explanatory line ("A
workspace is a repository with your persona and agent set up.") as the card's first paragraph. The filter
bar sits in the card above the list, as `kt-filter-bar band` does on `/katas/mine`; `kt-section` sets
`--kit-bleed` so the list runs edge to edge.

Empty states follow `/katas/mine`: without any rows "No katas yet." / "No workspaces yet."; with an
active filter and no rows "No katas match." / "No workspaces match." with Clear, which navigates to the
bare tab address.

### 6. Paging on the client

Both tabs use `PagedList` with offset paging (`offset`, `limit=10`, `total`), as `/katas/mine` does
since `kata-list-filters`. The Katas tab therefore drops `after`. Live events (`workspace.updated`,
`kata.version.published` …) call `list.refresh()`, which refetches the rows on screen without dropping
those loaded with "Load more".

## Risks / Trade-offs

- **In-memory paging reads every workspace per page.** Fine at tens of workspaces per user; the
  `ponytail:` comment in `handlers.go` names SQL filtering of the stored columns as the upgrade.
- **Offset paging can repeat or skip a row** when a workspace is created between "Load more" clicks.
  `PagedList` de-duplicates by id; a skipped row reappears on the next refresh.

## Relation to other changes

- `kata-list-filters` (archived): source of the filter helper, the listing parameters and the facets
  endpoint this change reuses.
- `settings-tabs` (in progress): touches `pages/settings/` and the profile routes. This change's frontend
  work waits until it lands, to avoid editing the same route file at once.
