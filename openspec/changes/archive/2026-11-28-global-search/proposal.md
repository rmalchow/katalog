## Why

The owner is removing the side navigation (shaping proposal `docs/proposals/site-structure/`, change
`top-bar`) and asked for "a 'search' in the top nav that finds katas and users". Today the only search is the
catalogue page `/katas` with its filter bar. Its api `GET /api/v1/search/katas` searches katas only. Users
can only be found by admins (`GET /api/v1/admin/users?q=`, which also matches email addresses and is
therefore admin-only). Without the side navigation, a search box in the top bar becomes the fastest way to
any kata or person, from any page.

## What Changes

- **Api: `GET /api/v1/search?q=chan&limit=5`**, a *quick search* (a small, fast search meant for
  suggestions while typing, as opposed to the full catalogue search). It answers two groups:
  ```json
  { "katas": [ { "owner": "alice", "name": "go-worker-pool", "title": "Worker pool with channels", … } ],
    "users": [ { "handle": "chandra", "displayName": "Chandra Rao" } ] }
  ```
  - Katas are catalogue listing items of published, non-private katas, matched by full text with the last
    word as a prefix ("chan" finds "channels"). Semantic matching is never used here.
  - Users are active users whose profile the requester may see, matched by the start of the handle or of a
    word of the display name.
  - Anyone may call it, signed in or not; the profile visibility rule decides which users appear.
- **Web: a search box in the top bar** of every `www` page, built on the kit's autocomplete control
  (`kt-combobox`).
  - Suggestions are grouped under **Katas** and **People**, followed by "Search all katas for “chan”".
  - Choosing a kata opens it, choosing a person opens `/<handle>`, and Enter without a choice opens
    `/katas?q=chan`, the full catalogue search with semantic matching.
  - `/` focuses the box. On phones the box collapses to a Search button.
- **Kit: option groups in `kt-combobox`**: labelled, non-selectable group headings, arrow keys moving
  across groups.

Not in this change: a CLI command or MCP tool for user search (agents look for katas, and `search_katas`
already does that); arranging the rest of the top bar (`top-bar`).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `search`: adds "Quick search".
- `web-app`: adds "Top bar search"; "Autocomplete control" gains option groups.

## Impact

- **Backend:** `backend/internal/search/` (new handler `quick` in `routes.go`, a prefix variant of the full-text query in
  `fulltext.go`, a users query); no migration (handles and display names are already in `users`; an index on
  `lower(display_name)` is optional, see design.md).
- **Frontend:** `frontend/projects/shared/src/kit/data/combobox.ts` (groups);
  new `frontend/projects/www/src/app/shell/global-search.ts`, mounted in the `[topbar]` slot of `app.ts`;
  shared models (`QuickSearch`).
- **CLI / MCP:** none.
- **Tests:** Go handler tests, ui-check unit tests, Playwright e2e in `e2e/tests/`.
- **Depends on:** nothing in the site-structure split. User results link to `/<handle>`, which exists
  today and stays with `profile-hub`. `top-bar` places the box in its final position.
