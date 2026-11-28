## Why

Every long list in Katalog ends in a "Load more" button today: `/katas` shows 10 katas, "Load more"
appends the next 10 underneath, and the address remembers how many rows are on screen
(`/katas?language=go&n=30`). The owner asked on 2026-11-28 for numbered pages instead:

> Pagination should not be 'Load more' but `[<] [ ] [1] [2] [>]` → `[<] [1] [2] [3] [>]` etc. instead,
> and a '5/10/20' per page next to it. All done so that changing numbers don't nudge the width of the
> elements. It's fine if 4 digits change width. Up to 3 should be possible without.

Two things in that request are worth spelling out for a reader new to the code:

- **"Load more" (append paging)** keeps every row fetched so far on screen and grows the page. It
  is easy to build but bad at "where was I?": the 47th kata has no address of its own, and a
  reload has to fetch all 47 rows again (`n=50` → requests of 50). **Numbered paging** shows
  exactly one slice (rows 41–50) whose position is the page number, so `?page=5` is a link anyone
  can share and a reload costs one request.
- **"Don't nudge the width"** means the controls must not jump sideways when the numbers change.
  With naive markup, going from page 9 to page 10 widens the "9" button into a "10" button, every
  button to its right moves by a few pixels, and the "Next" button the user was clicking escapes
  from under the pointer. The request is that this cannot happen while numbers have at most three
  digits (pages up to 999, totals up to 999); a four-digit number may widen its own element.

## What Changes

- **New kit component `kt-pager`** (`frontend/projects/shared/src/kit/data/pager.ts`), the footer of
  every paged list: on the left "Showing 11–20 of 189", on the right a "5 / 10 / 20" per-page choice
  and the page buttons `[<] [1] … [9] [10] [11] … [19] [>]` in a **constant number of positions**
  (seven between the arrows, empty placeholders when there are fewer pages). On a narrow list it
  shrinks to `[<] 3 / 19 [>]`. It replaces `kt-more`, which is deleted.
- **`PagedList` becomes page-based and moves to the shared kit** (`shared/src/paging.ts`) so the
  admin app can use it too. It fetches one page (`offset = (page − 1) × size`, `limit = size`),
  reads `page` and `size` from the address, remembers the chosen size per list in `localStorage`,
  and keeps a live refresh on the page shown.
- **Address:** `?page=3&size=20` replaces `?n=30`; the defaults (page 1, size 10) are omitted.
  An old `n` is ignored (first page).
- **Lists converted:** `/katas` (All, My katas, My attempts), the profile tabs Katas, Workspaces,
  Questionnaires and Inbox, and the admin Users and Repositories pages. Short previews (dashboard
  "Continue", profile Overview "Newest katas") keep their "Showing 3 of 7" line.
- **api:** three listings that only had cursor paging (`after`) and no total gain the offset form
  that `GET /api/v1/katas` already has: `GET /api/v1/admin/users`, `GET /api/v1/admin/repositories`
  and `GET /api/v1/me/notifications` accept `offset` (exclusive with `after`) and then answer with
  `total` and `nextOffset`. Without `offset` nothing changes, so the CLI and MCP are unaffected.
- **Not converted:** the kata page's Reviews tab keeps its two "Load more" buttons (open and
  answered requests); see design.md Decision 9.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: ADDED "List paging" (the general rule); MODIFIED "Catalogue paging and order",
  "Katas page", "Own katas page", "Attempts page", "Workspace pages", "Profile page",
  "Profile inbox", "Questionnaires tab" (each now pages as "List paging" defines instead of
  "loaded on request" with `n`).
- `admin-app`: MODIFIED "User administration pages", "Repositories page".
- `identity`: MODIFIED "Roles and administration" (user listing gains `offset`, `total`, `nextOffset`).
- `git-hosting`: MODIFIED "Admin repository listing" (same).
- `notifications`: MODIFIED "Reading notifications" (same).

## Impact

- Frontend: `shared/src/kit/data/{pager.ts,more.ts}`, `shared/src/paging.ts`, every list page named
  above, `www/src/app/lists/paged-list.ts` (removed), the `/_kit` demo, `katas-layout.ts` (tab
  memory drops `page` instead of `n`), the specs of those pages, a new e2e spec.
- Backend: `internal/identity/admin.go`, `internal/repos/admin.go`, `internal/notifications/handlers.go`
  and their tests. No migration, no new dependency, no new environment variable.
- CLI/MCP: unchanged (they never send `offset` to these three endpoints).
