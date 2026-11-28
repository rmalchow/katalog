## Why

A visitor to the catalogue `/katas` cannot tell a kata that dozens of people liked from one nobody has
tried. "Popular" (`sort=popular`, distinct learners who started an attempt in the last 90 days) measures
use, not approval: a kata that everybody starts and abandons ranks high. A **star** is the cheapest
explicit "this is good" signal, familiar from code forges: one click, one per user, counted publicly.

The owner settled (proposal `docs/proposals/kata-sections/`, Settled, 2026-11-28): "Stars, plus attempts
made and passed, in a sidebar card. The catalogue can sort by stars." The attempts half landed with
`kata-page-layout` (S1); this change (S2 of `changes.html`) adds the stars.

## What Changes

- **Table `kata_stars`** (`user_id`, `kata_id`, `created_at`; one row per user and kata) in migration
  `backend/migrations/00013_kata_stars.sql`, plus a counter column `katas.star_count` kept in step in the
  same transaction.
- **Endpoints** `PUT /api/v1/katas/{owner}/{name}/star` and `DELETE /api/v1/katas/{owner}/{name}/star`,
  both idempotent, answering `{"stars": 13, "starred": true}`. Anyone signed in who may read the kata may
  star it, the owner included.
- **`stars` on every kata response**: the detail, the catalogue list `GET /api/v1/katas` and the results
  of `GET /api/v1/search/katas` (they all embed `katas.Summary`); **`starred`** on the detail for a
  signed-in requester.
- **Search order `sort=stars`** (browse without query text), and the web catalogue's fourth order
  "Most starred"; catalogue rows show the star count when it is not zero. The MCP tool `search_katas` and
  `katalog search --sort` pass `sort` through and need no change.
- **Web**: a star toggle with the count in the kata page's Stats card (the card `kata-page-layout`
  introduced).
- **CLI**: `katalog kata star <owner>/<name>` and `katalog kata unstar <owner>/<name>`.

Private katas: stars stay when a kata becomes private; nobody who cannot read the kata can see or change
them (the kata answers 404 to them, as every kata endpoint does).

Not in this change: a list of "my starred katas", an MCP tool for starring, and the notification
"someone starred your kata" (`kata_starred`, carried by the `notifications` change, which comes next).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `katas`: ADDED "Stars" (endpoints, `stars`/`starred` on kata responses, private katas).
- `search`: MODIFIED "Browse order" (adds `sort=stars`).
- `web-app`: ADDED "Kata star control"; MODIFIED "Catalogue paging and order" (stars order, star count on
  rows).
- `cli`: ADDED "Kata stars"; MODIFIED "Command-line client" (command list gains `kata star`, `kata unstar`).

## Impact

- Backend: `backend/migrations/00013_kata_stars.sql`; `backend/internal/katas/` (`stars.go` with the two
  handlers, `routes.go`, `views.go` `Summary.Stars` and `Detail.Starred`, list/detail queries read
  `star_count`); `backend/internal/search/` (`params.go` accepts `stars`, `fulltext.go` `browseOrder`).
- CLI: `backend/internal/cli/cmd_kata.go` (two subcommands), usage text.
- Frontend: `pages/kata/sidebar.ts` (toggle), `pages/katas/` (order choice, count on rows), shared kit
  icon `star` if missing.
- Specs: `katas`, `search`, `web-app`, `cli`. The `cli` "Command-line client" list is also MODIFIED by the
  drafts `cli-self-update` and `kata-export` and by `review-requests`; archive in order and rebase.
