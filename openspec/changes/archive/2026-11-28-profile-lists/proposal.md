## Why

The profile (`/<handle>`, `frontend/projects/www/src/app/pages/profile/`) has a header and a row of
*link tabs* (router links styled as tabs, so every tab has its own address): Overview and Katas for
everyone, plus Inbox, Attempts, Workspaces and Settings on your own profile. Two of those tabs are plain
lists that do not look or behave like the other lists of the site:

- **Katas** (`/<handle>/katas`, `pages/profile/katas.ts`) lists the owner's katas, 10 at a time with
  "Load more", but it has no search box, no filters and no order, and it pages with a *cursor* (`after`,
  the id of the last kata shown), so it cannot say "Showing 10 of 23". On your own profile it lists your
  drafts and private katas too, which is exactly the list `/katas/mine` (the My katas tab of the Katas
  page) shows, and that one has had the full *filter bar* since `kata-list-filters` (archived
  2026-11-28): a search box, a Language / Tool / Topic / Difficulty / Max minutes *combobox* each (a text
  box with a suggestion popup; choosing a suggestion adds it as a removable chip), an order control, all
  kept in the address.
- **Workspaces** (`/<handle>/workspaces`, `pages/profile/workspaces/workspaces.ts`, own profile only)
  loads every workspace at once with `GET /api/v1/workspaces`, has no way to narrow it and no paging.
  A *workspace* is a private repository generated for one persona and one agent (for example
  `bob/go-practice`, persona `katalog/socratic-questioner`, agent `katalog/claude-code`); it is
  *outdated* when generating it again would produce different files, because the persona, the agent
  definition, the core templates or a template variable such as the handle changed since.

Both also sit directly on the page background, while every other page puts its content into a *section
card* (`kt-section`, the kit's bordered surface with a heading row, as on the attempt page or the
workspace page).

The owner settled on 2026-11-28: the Katas and Workspaces tabs each get their content inside a section
card, a filter box, and paging of 10 with "Load more" through the same `PagedList` helper the Katas page
tabs use.

## What Changes

- **Katas tab gets My katas' filter bar.** `/alice/katas?q=pool&language=go&sort=title` lists `alice`'s
  katas whose name, title or summary contain "pool", that declare Go, by title. Same controls as
  `/katas/mine` (search box, Language, Tool, Topic, Difficulty, Max minutes, order Newest / Title /
  Popular / Most starred), the same helper (`frontend/projects/www/src/app/lists/list-filters.ts`), and
  suggestions from `GET /api/v1/katas/facets?owner=alice`. On your own profile drafts and private katas
  are listed and filterable as on `/katas/mine`; on someone else's only what the api lists to you.
- **Katas tab pages by offset.** It switches from the cursor to `offset`/`limit`, so it shows "Showing 10
  of 12"; `n` in the address stays as it is.
- **Workspaces tab gets a search box and an Outdated choice.** `/bob/workspaces?q=coach&outdated=true`
  lists `bob`'s outdated workspaces whose name, persona or agent mentions "coach". The choice is a
  segmented control All / Outdated / Up to date.
- **Workspaces tab pages** 10 at a time with "Load more" and `n` in the address.
- **Both tabs sit inside a section card** headed "Katas" and "Workspaces"; the "New workspace" action
  moves into the card's heading row.
- **Api: `GET /api/v1/workspaces` gains** `q`, `outdated`, `offset` and `limit`, and every answer carries
  `total` and `nextOffset`, the way `GET /api/v1/attempts` does. Without parameters it answers every
  workspace, newest first, exactly as before (plus the two counters), so `katalog workspace status` and `katalog workspace regenerate`,
  `katalog setup` and the MCP server are unaffected.
- **Not changed**: `GET /api/v1/katas` and its facets (they already do everything the Katas tab needs),
  the CLI, the MCP server, the Overview tab.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `web-app`: "Profile page" (the Katas tab: section card, filter bar, offset paging, nothing-matches
  state) and "Workspace pages" (the list: section card, paging, search box and outdated choice).
- `workspaces`: "Reading workspaces" (the listing's `q`, `outdated`, `offset`, `limit`, `total`,
  `nextOffset`).

## Impact

- **Backend**: `backend/internal/workspaces/handlers.go` (`List` parses and applies the new parameters),
  `backend/internal/workspaces/handlers_test.go`. No migration, no new route, no new package (the word
  splitter comes from `backend/internal/listing/`).
- **Frontend (www)**: `pages/profile/katas.ts`, `pages/profile/workspaces/workspaces.ts` and their specs;
  `frontend/projects/shared/src/models.ts` (the workspace page type with `total`/`nextOffset`).
- **Kit**: no new component; `kt-section`, `kt-filter-bar`, `kt-search-input`, `kt-combobox`,
  `kt-segmented`, `kt-list`, `kt-more` are reused.
- **CLI / MCP**: no change.
- **Tests**: Go handler test for the listing; ui-check unit tests for both tabs; one Playwright e2e.
- **Coordination with `settings-tabs`** (in progress): it reworks `pages/settings/` and the profile's
  routes for the Settings tab. This change touches neither, and modifies none of the requirements it
  modifies ("Profile settings", "Handle-free addresses"); the frontend part of this change follows after
  it lands.
