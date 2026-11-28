## Why

The Katas page (`frontend/projects/www/src/app/pages/katas-layout/`) has three tabs since `kata-lists`
(archived 2026-11-28): **All** (`/katas`), **My katas** (`/katas/mine`) and **My attempts**
(`/katas/attempts`). Only **All** can be searched and narrowed. It has the *filter bar* (the kit's
`kt-filter-bar`: a search box on a row of its own, then one autocomplete *combobox* per filter, each
showing its chosen value as a removable *chip*), the sort control (Newest / Title / Popular / Most
starred) and keeps all of it in the address, so `/katas?language=go&topic=concurrency&sort=title` is a
link anyone can open. **My katas** has no controls at all, and **My attempts** has a single segmented
choice All / Open / Completed (`?state=open`).

`kata-lists` decided this on purpose (its design.md, Decision 9: "Filters and orders: only what the api
offers"): `GET /api/v1/katas` has no text search and no order parameter, `GET /api/v1/attempts` only
`state`, and an author "typically has a handful of katas". The owner reversed that decision on
2026-11-28: the two own tabs are to work like **All**, the same search box, the same filter bar with the
same comboboxes, the same sort control where it makes sense, and the filter state in the URL. A learner
with forty attempts wants "my Go attempts that need corrections"; an author with a dozen katas and drafts
wants "my Rust katas, by title". The tabs already look alike (one row component, "Showing 10 of 23",
"Load more"); now they should behave alike.

## What Changes

- **My katas gets the filter bar** (`/katas/mine`): search box, Language, Tool, Topic, Difficulty and
  Max minutes comboboxes, and the order Newest / Title / Popular / Most starred. No Owner filter (the
  owner is always the signed-in user) and no "Not passed yet" toggle (it is about learning, not
  authoring). Example: `/katas/mine?q=pool&language=go&sort=title` lists `alice`'s katas whose name,
  title or summary contain "pool", that declare Go, ordered by title.
- **My attempts gets the filter bar** (`/katas/attempts`): search box, Language, Tool, Topic,
  Difficulty, Max minutes and Owner comboboxes; the existing All / Open / Completed choice gains
  **Needs corrections**; and an order **Last activity** (default) / **Started** / **Title**. Example:
  `/katas/attempts?state=needs_corrections&language=go` lists `bob`'s Go attempts whose latest review
  said "needs work".
- **Suggestions come from the user's own data.** The comboboxes on My katas suggest the languages,
  tools, topics and difficulties of the user's own katas (including private ones); on My attempts, those
  of the versions the user attempted and the owners of the attempted katas. Each suggestion shows its
  count, as on All.
- **Each tab remembers its own query.** Switching from `/katas/mine?language=rust` to My attempts and
  back returns to `/katas/mine?language=rust`; filters never leak from one tab into another.
- **Api: `GET /api/v1/katas` gains** `q` (every word must occur in the name, title or summary),
  `maxMinutes`, `sort` (`newest`, `title`, `popular`, `stars`) and `offset` paging that answers `total`
  and `nextOffset`. Without the new parameters it answers exactly as before.
- **Api: `GET /api/v1/attempts` gains** `q`, `language`, `tool`, `topic`, `difficulty`, `maxMinutes`,
  `owner`, `status` (`in_progress`, `submitted`, `needs_corrections`, `passed`) and `sort` (`activity`,
  `started`, `title`). Without them it answers exactly as before, so `katalog attempts` and the MCP tool
  `list_my_attempts` are unaffected.
- **Api: two new facet endpoints**, the counterparts of `GET /api/v1/search/katas/facets` (the endpoint
  the All tab's comboboxes ask for suggestions) for the two own lists: `GET /api/v1/katas/facets`
  (values from the katas the listing would return to the caller) and `GET /api/v1/attempts/facets`
  (values from the caller's attempts).
- **Not changed**: the All tab, the search api and its facets, the CLI and the MCP server.

This reverses `kata-lists` Decision 9 ("no new filters for My katas and My attempts").

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `web-app`: "Katas page" (each tab keeps its own query when switching), "Own katas page" (filter bar,
  order, own facets) and "Attempts page" (filter bar, Needs corrections, order, own facets).
- `katas`: "Catalogue listing" gains `q`, `maxMinutes`, `sort` and offset paging; new requirement
  "Listing facets" (`GET /api/v1/katas/facets`).
- `attempts`: "Listing own attempts" gains the filters, `status` and `sort`; new requirement "Attempt
  facets" (`GET /api/v1/attempts/facets`).

`search` is not modified: the search keeps excluding drafts and private katas (see design.md,
Decision 1, for why My katas does not go through it).

## Impact

- **Backend**: `backend/internal/katas/handlers.go` (`List`: new parameters, offset paging, a count
  query when `offset` is given), a new `backend/internal/katas/facets.go` and its route in
  `katas/routes.go`; `backend/internal/attempts/handlers.go` (`List`: new filters and orders), a new
  `attempts/facets.go` and its route in `attempts/routes.go`. Shared pieces (the word matcher, the
  per-field facet SQL `facetValueSet`, the browse orders) move from `backend/internal/search/` to a small
  shared package or are exported, so the three lists cannot drift. No migration.
- **Frontend (www)**: `pages/my-katas/`, `pages/attempts/`, `pages/katas-layout/`; the catalogue's
  filter-bar code in `pages/katas/katas.ts` (normalisers, facet source, URL ↔ form) is extracted into
  `frontend/projects/www/src/app/lists/` so that all three tabs share it;
  `frontend/projects/shared/src/models.ts` (the listing's `total` / `nextOffset`, attempt sort and status
  types).
- **Kit**: no new component; `kt-filter-bar`, `kt-combobox`, `kt-search-input` and `kt-segmented` are
  reused as they are.
- **CLI / MCP**: no change (design.md, Decision 9).
- **Tests**: Go handler tests for both listings and both facet endpoints, ui-check unit tests for the
  pages and the layout, Playwright e2e in `e2e/tests/` (`development/dev e2e`).
- **Coordination with `profile-hub`** (in implementation now): it mounts the My attempts list as the
  profile's Attempts tab (`/<handle>/attempts`) and adds the requirement "Own profile tabs", whose
  scenario uses `/bob/attempts?state=open` and the completed filter. This change modifies none of the
  requirements `profile-hub` modifies, keeps `state=open|completed` with its meaning, and the filter bar
  appears on the profile's Attempts tab too, with the tab's own address as base path. Details in
  design.md, "Relation to other changes".
