## Context

Today every long list ends in the kit component `kt-more`
(`frontend/projects/shared/src/kit/data/more.ts`): a line "Showing 20 of 61" and a "Load more"
button. Behind it, the www list pages share `PagedList` (`www/src/app/lists/paged-list.ts`), which
*appends*: page 1 fetches `offset=0&limit=10`, "Load more" fetches `offset=10&limit=10` and adds
those rows under the first ten, and the address records the number of rows on screen as `n`
(`/katas?language=go&n=20`). Reopening `/katas?language=go&n=120` re-fetches all 120 rows in
requests of at most 50 (`parseShown` and `restore` do this).

The admin app's Users and Repositories pages, and the profile Inbox, do the same by hand with
**cursor paging**: instead of "skip 10 rows" (`offset`) they send "the rows after this id"
(`after=<uuid>`). A cursor is cheap and stable under inserts, but it cannot say how many rows
there are in total, and it cannot jump to page 7 — you only ever know the *next* page. That is why
those three lists show "Showing 50" without "of …".

The owner asked (2026-11-28) for numbered pages `[<] [1] [2] [3] [>]`, a "5 / 10 / 20" per-page
choice beside them, and controls that do not shift sideways when the numbers change, as long as the
numbers have at most three digits.

Where this change touches code:

```
frontend/projects/shared/src/
  kit/data/pager.ts          NEW   kt-pager: range text, per-page choice, page buttons
  kit/data/more.ts           GONE  kt-more ("Load more")
  paging.ts                  NEW   PagedList, page-based (moved here from www/src/app/lists/)
frontend/projects/www/src/app/
  lists/paged-list.ts        GONE
  lists/list-filters.ts            `reload` optional; filter navigation keeps `size`
  pages/katas/…, my-katas/…, attempts/…            the three tabs of /katas
  pages/profile/katas.ts, workspaces/…, questionnaires/…, inbox/…
  pages/katas-layout/katas-layout.ts               tab memory drops `page` (was `n`)
  pages/kit/kit.html                               demo shows kt-pager
frontend/projects/admin/src/app/pages/users/users.ts, repositories/repositories.ts
backend/internal/identity/admin.go       GET /api/v1/admin/users         + offset/total/nextOffset
backend/internal/repos/admin.go          GET /api/v1/admin/repositories  + offset/total/nextOffset
backend/internal/notifications/handlers.go GET /api/v1/me/notifications  + offset/total/nextOffset
e2e/tests/paging.spec.ts                 NEW   the width-stability measurement
```

## Goals / Non-Goals

**Goals**

- One pager for every paged list in both apps, with the page and page size in the address.
- No horizontal movement of any pager element while page numbers and counts stay ≤ 999.
- Keyboard and screen-reader users land on the new rows after a page change and hear where they are.
- The three cursor-only api listings can report a total, without breaking the CLI and MCP.

**Non-Goals**

- Infinite scroll, "jump to page" input fields, or page sizes other than 5, 10 and 20.
- Converting the kata page's Reviews tab (Decision 9).
- Changing the CLI or MCP paging flags (`--offset`, `search_katas offset`); they are untouched.

## Decisions

### Decision 1: The pager has seven positions between the arrows, always

The control is `[<]`, then **seven positions**, then `[>]`. A position holds a page number, a gap
marker "…", or nothing (an invisible placeholder). The rule, with `p` the current page and `N` the
number of pages:

- `N ≤ 7`: the pages 1…N, preceded by `7 − N` empty placeholders.
- `p ≤ 4`: `1 2 3 4 5 … N`
- `p ≥ N − 3`: `1 … N−4 N−3 N−2 N−1 N`
- otherwise: `1 … p−1 p p+1 … N`

Worked examples (`·` is an empty placeholder, `[x]` the current page):

| N   | p   | positions                          |
|-----|-----|------------------------------------|
| 1   | 1   | `· · · · · · [1]`                  |
| 2   | 2   | `· · · · · 1 [2]`                  |
| 7   | 4   | `1 2 3 [4] 5 6 7`                  |
| 19  | 1   | `[1] 2 3 4 5 … 19`                 |
| 19  | 4   | `1 2 3 [4] 5 … 19`                 |
| 19  | 10  | `1 … 9 [10] 11 … 19`               |
| 19  | 17  | `1 … 15 16 [17] 18 19`             |
| 150 | 100 | `1 … 99 [100] 101 … 150`           |

This is the owner's `[<] [ ] [1] [2] [>]`: with two pages there is an empty slot, and when a third
page appears it fills the slot instead of widening the control. The first and the last page are
always reachable in one step; the neighbours of the current page give "previous/next by number";
the gaps say "there is more here".

The function is `pagerSlots(page, pages)` in `pager.ts`, exported so the Vitest spec can check the
rule (always seven entries, current page present, first and last present) without rendering.

*Rejected:* **a variable number of buttons** (show only what exists). It is what most libraries do
and exactly what nudges: 2 pages → 4 controls, 3 pages → 5 controls, and `[>]` moves right by one
button width. **Five positions** (`1 … p … N`): too few to show neighbours, so "next by number"
would always need the arrow. **Nine positions**: wider than a section card on a tablet for little
gain.

### Decision 2: Fixed widths sized for three digits, with tabular figures

Three things can change width when the numbers change; each is pinned:

1. **Page buttons and gap markers** get `min-inline-size: calc(3ch + 2 × padding)` and
   `font-variant-numeric: tabular-nums`. `ch` is the width of the digit "0", and tabular figures
   make every digit exactly that wide, so "9", "10" and "100" sit in boxes of the same width. A
   four-digit page ("1000") is wider than `3ch` and widens its own box — allowed by the request.
2. **The empty placeholders** have the same box as a button (`visibility: hidden`, `aria-hidden`),
   so the seven positions are always seven equal boxes.
3. **The range text** "Showing 11–20 of 189" sits in a box with `min-inline-size: 23ch` (the length
   of "Showing 999–999 of 999" plus slack for the proportional letters), tabular figures again. The
   text changes inside the box; the box does not.

Walkthrough, page 9 → 10 of 19, before and after this change:

```
before (naive):  [<] [1] […] [8] [9] [10] […] [19] [>]
                  →  [<] [1] [… ] [9] [10] [11] […] [19] [>]     "11" is wider than "8": [>] moves right
after:           [<] [ 1 ] [ … ] [ 8 ] [ 9 ] [ 10] [ … ] [ 19] [>]
                  →  [<] [ 1 ] [ … ] [ 9 ] [ 10] [ 11] [ … ] [ 19] [>]  every box 3ch wide: nothing moves
```

The footer is a flex row with the range text on the left and the controls on the right
(`justify-content: space-between`), so even if the text *were* to change width it could not push
the controls; the min-width also keeps it from collapsing when the row wraps.

The e2e spec (`e2e/tests/paging.spec.ts`) measures it: it records the bounding boxes of `[<]`,
`[>]` and every position on pages 1, 2, 9, 10, 99 and 100 (where the test data has that many pages,
using `size=5`) and asserts they are equal.

*Rejected:* **a fixed `width` in px** — breaks with the user's font size; `ch` scales with it.
**Monospace font for the numbers** — tabular figures in the UI font give the same guarantee
without a visual style break.

### Decision 3: On a narrow list the pager becomes `[<] 3 / 19 [>]`

`kt-list` is already a CSS size container (`container-type: inline-size`). Below `34rem` of list
width, the pager hides the seven positions and shows `[<] 3 / 19 [>]` instead; the "3 / 19" box is
`7ch` wide with tabular figures, centred, so it does not change width either. The per-page choice
stays beside it; the range text wraps onto its own line above. At 390 px (a phone) that is about
`2 × 2.75rem + 7ch + 7.5rem` ≈ 16rem, well within the 358 px of content width — no horizontal
scrolling. The Inbox's list card is a quarter of the page wide on desktop, so it shows the compact
form there too, which is the point of a container (not viewport) query.

*Rejected:* **a viewport media query** — the Inbox card is narrow on a wide screen; only the
container knows. **Hiding the pager on phones** behind "Load more" — two models of the same list.

### Decision 4: `?page` and `?size` in the address; `n` is ignored; page changes are history entries

- `page` (1-based) and `size` (5, 10 or 20) are query parameters, each omitted at its default (1
  and 10). `/katas?language=go&page=3&size=20` fetches `offset=40&limit=20`.
- Anything else in them (`page=0`, `page=abc`, `size=50`) means the default. A `page` beyond the
  last page is replaced, without a history entry, by the last page once the total is known:
  `/katas/attempts?page=9` with 23 attempts becomes `?page=3`.
- **Old addresses with `n`** (bookmarks, the CLI never wrote them) show the first page. Mapping
  `n=30` to "page 3" was considered and rejected: `n` meant "rows 1–30 on screen", so no single page
  is "the same view"; landing on page 1 is honest and costs nothing.
- **A page change adds a history entry** (`router.navigate` without `replaceUrl`), so Back returns to
  the previous page. "Load more" used `replaceUrl` because growing a list is not a place to go
  back to; a page is.
- **The tab links of `/katas`** remember each tab's last query (katas-layout.ts). They used to drop
  `n`; they now drop `page`, so switching tabs lands on page 1 with the tab's filters and size.
- **Changing a filter, the query text, a choice or the order** drops `page` but keeps `size`:
  `ListFilters.go` copies the current `size` into the new query. Changing the size drops `page`.

*Rejected:* **page in the path** (`/katas/page/3`) — clashes with the profile's handle routes and
the existing query-parameter state model. **Keeping `n` and adding `page`** — two ways to say
where you are.

### Decision 5: The per-page size is `kt-segmented` "5 / 10 / 20", remembered per list

The choice is a `kt-segmented` labelled "Per page" (one exclusive choice among a few, the kit's
existing radio group with arrow-key support). Precedence for the size of a list:

1. `size` in the address, when valid;
2. else the size last *chosen* on this list in this browser, from `localStorage` under
   `katalog.pageSize.<list>` (e.g. `katalog.pageSize.katas.mine`, `katalog.pageSize.admin.users`);
3. else 10.

Choosing writes `localStorage` (inside `try/catch`: private windows throw) and navigates to the
list with `size` (omitted for 10) and without `page`. A size that only arrived through a link is
not written, so following a colleague's `?size=5` link does not change your own default. While the
effective size is not 10, page changes write it into the address (`?page=2&size=20`), so the address
of any page you look at reproduces it for someone without your storage.

*Rejected:* **a `<select>`** — three options fit as buttons and are one click instead of two.
**A single global size for all lists** — the owner's admin users list and the catalogue have
different reading patterns; per list costs nothing.

### Decision 6: `PagedList` fetches one page, owns its loading effect, and lives in the shared kit

`PagedList<T>` (now `frontend/projects/shared/src/paging.ts`, exported from `@katalog/shared` so
the admin app can use it) keeps the rows of **one page**. Its options:

```ts
new PagedList<KataSummary>({
  id: 'katas.mine',                       // localStorage key suffix (Decision 5)
  page: this.page, size: this.size,       // the router-bound query inputs
  watch: () => [this.filters.params(), this.filters.order()], // reload when these change
  fetch: async (offset, limit) => { …; return { rows: r.katas, total: r.total }; },
  url: () => ({ commands: ['/katas/mine'], queryParams: this.filters.query() }), // without page/size
});
```

It runs one `effect` reading `watch()`, `page` and `size`, and loads `offset = (page − 1) × size`,
`limit = size`. `ListFilters` no longer needs a `reload` callback for these pages (the option stays,
optional): before, `ListFilters` reloaded on filter changes and `n` was read untracked; now page,
size and filters are all inputs of the one effect, so no change triggers two requests. The other
members: `rows`, `total`, `page`, `size`, `pages`, `last` (the last reachable page), `capped`,
`state`/`busy`/`error` as before, `goTo(page)`, `setSize(size)`, `reload()` (retry) and `refresh()`
(live; Decision 7). Rows no longer need de-duplication (`key`): a page is one answer.

*Rejected:* **keeping `PagedList` in www and hand-writing the admin pages again** — that is how
Users and Repositories diverged in the first place. **A component that also renders the list** —
the pages' list markup (rows, filter bars, empty texts) differs too much; the list stays the page's,
the paging logic and the footer are shared.

### Decision 7: Live refresh refetches the page shown; a vanished page falls back

The Live updates requirement asks a refetch to keep content on screen and show no error. With
pages that means: `refresh()` re-requests the same `offset`/`limit` quietly, replaces the rows and
the total, and if the total shrank so that the current page no longer exists (e.g. the only
workspace on page 2 was deleted elsewhere) it replaces the address with the last page. Two worked
cases on `/bob/workspaces?page=2` (11 workspaces, size 10, page 2 shows one):

- `bob` regenerates that workspace with the CLI → `workspace.updated` → refetch `offset=10&limit=10`
  → the row shows its new generation time; still page 2.
- `bob` deletes it with the CLI → `workspace.deleted` → refetch answers 0 rows, `total` 10 → the
  address becomes `/bob/workspaces` (page 1) without a history entry, rows 1–10 are shown.

### Decision 8: The catalogue offers only pages within the search's reach

`GET /api/v1/search/katas` accepts `offset` 0 to 500 (search design: deeper pages re-read every
skipped row). The last page the pager offers is `min(⌈total / size⌉, ⌊500 / size⌋ + 1)`:
for 1234 results at size 10 that is page 51 (offset 500); at size 20 page 26 (offset 500). On that
page, when `total` is larger than what it reaches, the footer adds "Narrow the search to see more"
(the existing "Results beyond reach" behaviour, now attached to the last reachable page instead of
to a missing "Load more"). `PagedList` takes `maxOffset: 500` for this; no other list has a cap.

### Decision 9: The Inbox pages; the kata Reviews tab does not (yet)

- **Inbox** (`/<me>/inbox`) is a list with a filter and "Load more" today, so it pages like the
  others, in the compact form because its card is narrow (Decision 3). "Mark all read" keeps its
  meaning — everything up to the newest notification *shown* — which on page 1 is everything and
  on page 3 is everything from that page's newest downward. Selecting a notification keeps `page`
  and `state` in the address (`/alice/inbox/<id>?state=unread&page=2`), as the links already
  preserve the query.
- **The kata Reviews tab** (`/katas/<owner>/<name>/reviews`) holds *two* lists in one tab (open
  requests, then answered ones), each with its own "Load more", over the cursor-only
  `GET /api/v1/katas/{owner}/{name}/review-requests`. Numbered pages there need two independent
  `page` parameters and an offset form of that endpoint — a design of its own, and the open list is
  short in practice. Left as is and listed for the owner as a follow-up; its buttons are plain
  `ktAction` buttons, not `kt-more`, so deleting `kt-more` does not affect it.
- **Admin Approvals and Definitions** request up to 100 rows once and do not page; unchanged.

### Decision 10: api — three listings gain the offset form of `GET /api/v1/katas`

`GET /api/v1/katas` already has two paging forms: `after=<id>` (cursor, no total) and `offset=<n>`
(answers `total` and `nextOffset`), mutually exclusive. The same form is added, with the same
words in the spec, to:

| endpoint | today | added |
|---|---|---|
| `GET /api/v1/admin/users` | `after`, `limit`; `{"users"}` | `offset` → `{"users","total","nextOffset"}` |
| `GET /api/v1/admin/repositories` | `after`, `limit`; `{"repositories"}` | `offset` → `{…,"total","nextOffset"}` |
| `GET /api/v1/me/notifications` | `after`, `limit`; `{"items","unread","next"}` | `offset` → `{…,"total","nextOffset"}` |

`total` is a `count(*)` over the same `WHERE` (one extra query, only with `offset`);
`nextOffset` is `offset + limit` when that is below `total`, else `null`. `offset` with `after` is
400 `bad_request`. The orders stay as they are (users and repositories by id, notifications newest
first), so offset pages are consistent with cursor pages. Without `offset` the answers are
byte-for-byte as before, so the CLI (`katalog …`) and the MCP tools, which never page these three
endpoints by offset, need no change.

*Rejected:* **replacing `after` by `offset`** — breaks the approvals page's and any script's cursor
use for nothing. **Estimating totals** — exact counts over these tables are cheap at this scale.

### Decision 11: Focus, scroll and announcement after a page change

`kt-pager` remembers that *it* asked for a page. When the new page has rendered (its `page` input
equals the requested page and `busy` is false) it: scrolls the enclosing `kt-list` into view
(`block: 'start'`; `behavior: 'auto'`), resets the list's own scroll position (the Inbox list
scrolls inside its card), gives the list's `<ul>` `tabindex="-1"` and focuses it
(`preventScroll`), and writes "Page 3 of 19" into a visually hidden `aria-live="polite"` region.
Without this, a keyboard user who pressed "Next page" at the bottom would stay at the bottom with
focus on a button whose surroundings changed, and a screen-reader user would hear nothing. The
range text itself is not live: it changes on every filter change too, and would chatter.

Page controls are `<button>`s with accessible names "Previous page", "Next page", "Page 3"; the
current page has `aria-current="page"`; the gap marker is `aria-hidden` text; the whole is
`<nav aria-label="Pagination">`. *Rejected:* **links (`<a href>`)** for the page numbers — they
would let a user open page 3 in a new tab, but the kit component would have to know each page's
route and query, and a disabled link is not a thing in HTML (it needs `aria-disabled` and click
suppression). The address still changes on every page, so any page can be bookmarked or shared.

### Decision 12: Tests are written in this change and run in the next consolidated pass

The owner asked for no test runs today. Written, not run:

- `shared/src/kit/data/pager.spec.ts`: `pagerSlots` (always 7, first/last/current present, gaps,
  placeholders), rendering (`aria-current`, disabled arrows, accessible names, range text, compact
  text, the size choice emitting), and the CSS contract that keeps widths stable (every position
  carries the fixed-width class).
- `shared/src/paging.spec.ts` (replacing `www/src/app/lists/paged-list.spec.ts`): offset/limit per
  page, size precedence URL > storage > 10, `goTo`/`setSize` navigation, clamping beyond the last
  page, `maxOffset`, refresh.
- Page specs that mentioned "Load more" or `n` (katas, my-katas, attempts, profile, workspaces,
  inbox, katas-layout, admin users) are updated to pages.
- `e2e/tests/paging.spec.ts`: the bounding-box measurement of Decision 2.
- Go: offset/total/nextOffset and the `after`+`offset` rejection for the three endpoints.

## Risks / Trade-offs

- **Offset pages shift under inserts**: if a kata is published while you read page 2, page 3 may
  repeat the last row of page 2. Accepted — it is how the catalogue already paged by offset; the
  live refresh shows the current state of the page you are on.
- **Deep offsets are slower** (`OFFSET 5000` reads 5000 rows). The search caps at 500; the other
  listings are per user or admin-only and small.
- **Seven positions plus arrows need ~26rem**; lists narrower than 34rem get the compact form, so
  there is no overflow, but medium-width cards lose direct access to page numbers. Accepted.

## Migration Plan

No data migration. Old `?n=` links show page 1. An old backend ignores the unknown `offset`
parameter on the three listings and answers the first page without `total`; a new frontend against
it would show one page only. Deploy backend and frontend together, as the stack always does.

## Open Questions

- Should the kata Reviews tab get numbered pages too (Decision 9)? Needs an offset form of the
  review-request listing and two page parameters.
