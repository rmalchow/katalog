## Why

A signed-in user today finds "their katas" in three unrelated places, each built differently:

| Page | File | Row shows | Paging | Live |
|---|---|---|---|---|
| `/katas` (catalogue, "Learn") | `frontend/projects/www/src/app/pages/katas/` | lead icon, title, `owner · v1.2.0`, summary, difficulty, minutes, ★ when > 0 | offset paging, 20 per page, `n` in the URL | no |
| `/katas/mine` ("Build") | `pages/my-katas/my-katas.ts` | lead icon, title, `owner/name · version`, Draft/Private badge, "3 started · 1 passed" | cursor paging, 50 per page | yes |
| `/attempts` ("Learn") | `pages/attempts/attempts.ts` | lead icon, title, `owner/name · version`, status, progress bar, age | none (the api returns all attempts) | yes |

The side navigation splits these across two groups (Learn: Katas, Dashboard, Attempts; Build: My katas,
Workspaces), so "my katas" and "my attempts" feel like separate products rather than views of one list.
The rows are thin: a visitor cannot see who wrote a kata, how fresh its latest version is, what its topics
are, or whether anybody has passed it, without opening it. And `/katas/mine` fetches its "started /
passed" counts with **one extra request per kata** (`GET /api/v1/katas/{owner}/{name}/attempts?limit=1`
for each row: an *N+1*, i.e. one request for the list plus N requests for the N rows), because the
listing does not carry the counts.

The owner settled the direction on 2026-11-28: one Katas page with three tabs, one shared rich row, and
10 entries per page everywhere. Later the same day the owner also decided to drop the side navigation
altogether (shaping proposal `docs/proposals/site-structure/`, carried by the changes `profile-hub`,
`global-search` and `top-bar`). This change was therefore **revised before any work started**: it no
longer touches the side navigation at all, and the attempts list moves under the Katas page as
`/katas/attempts`, so that every tab of the page shares the `/katas` prefix. The navigation is the
business of `top-bar`, which removes it once every destination has a home.

## What Changes

- **One Katas page with tabs**: heading "Katas" and a row of three link tabs, **All** (`/katas`, the
  public catalogue), **My katas** (`/katas/mine`, own katas including drafts and private ones) and
  **My attempts** (`/katas/attempts`, own attempts). A tab is a link, so each tab can be bookmarked,
  opened in a new browser tab and reached with the back button. Signed-out visitors see the catalogue
  without tabs (the other two need an account).
- **`/attempts` moves to `/katas/attempts`.** The old address keeps working as a redirect that keeps the
  query (`/attempts?state=open` → `/katas/attempts?state=open`), because it is printed in places this
  change does not own: the weekly reminder notification of `attempt-reminders` links "Your open
  attempts" to `/attempts?state=open`, and bookmarks exist. The attempt page `/attempts/<id>` does **not**
  move: notifications, emails and review requests link to it, and it is a page of its own, not a tab.
- **The side navigation is left as it is** apart from the link target of its Attempts entry
  (`/katas/attempts`). Its groups are not reshuffled any more: `top-bar` removes the whole side
  navigation later, and reshuffling it first would be work thrown away.
- **One list function** for all three tabs: the same filter band where the api offers filters (the
  catalogue's filter bar with search and sort; the My attempts tab's All / Open / Completed choice; none on
  My katas), the same "Showing 10 of 23" footer with **Load more**, the number of rows shown kept in the
  URL as `n`, and the same live refresh that refetches the rows on screen without dropping rows loaded
  with "Load more".
- **10 entries per page** on all three tabs (owner decision, 2026-11-28), "Load more" fetches 10 more. The
  web app sends `limit=10` explicitly; the api defaults (`GET /api/v1/katas` 50, search 20, attempts: all)
  stay, so the CLI and the MCP server behave as before. The catalogue changes from 20 to 10.
- **A rich kata row**, one component used by all three tabs and by the dashboard's Continue strip and the
  profile page's kata list. It shows the title (the name when the title is empty), the owner with avatar
  and linked `@handle`, `v1.2.0 · published 3 days ago`, the summary clamped to two lines, the languages
  and tools with their technology icons, topic badges, difficulty, estimated minutes, and stars, attempts
  started and passed. **My katas** rows add Draft / Private badges and, once `review-requests` has
  landed, the number of open review requests. **Attempts** rows show the same kata header plus the
  attempt's status, progress, version and last activity. On a phone the row wraps into stacked lines and
  never scrolls sideways.
- **Api: counts in the listing** (no per-row requests). Every item of `GET /api/v1/katas`, and therefore
  every result of `GET /api/v1/search/katas` (which embeds the same item), gains `stats`
  (`attemptsStarted`, `attemptsPassed`, and `openReviewRequests` once `review-requests` has landed),
  computed in the same SQL query. The N+1 in `/katas/mine` goes.
- **Api: attempts listing** `GET /api/v1/attempts` gains optional offset paging (`offset`, `limit` 1 to
  100) with `total` and `nextOffset`, like the search; without `limit` it still returns every attempt, so
  `katalog attempts` and the MCP tool `list_my_attempts` are unchanged. Each attempt's `kata` gains
  `summary`, `topics`, `difficulty` and `estimatedMinutes` from the attempted version's manifest, so the
  attempt row can show the kata header without another request.

Not in this change: new filters or orders for My katas and Attempts (the api offers none and the owner
did not ask), a "starred katas" tab, rich rows on the workspace page, and the admin application.

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `web-app`: the new tabbed "Katas page" (with the `/attempts` redirect) and shared "Kata rows" (added),
  10 per page in "Catalogue paging and order", the rewritten "Own katas page" and "Attempts page" (now at
  `/katas/attempts`), and the Continue strip's link in "Dashboard". "Application layout" is **not**
  modified (it was in the first draft of this change).
- `katas`: "Catalogue listing" and "Kata stats": listing items carry `stats`.
- `attempts`: "Listing own attempts": offset paging with `total` and `nextOffset`; more of the kata's
  metadata on each attempt.

## Impact

- **Backend**: `backend/internal/katas/views.go` (`Summary.Stats`, the `summarySelect` query),
  `backend/internal/katas/handlers.go` (detail reuses the listing's counts),
  `backend/internal/attempts/handlers.go` (`List` paging), `backend/internal/attempts/views.go`
  (`KataRef` fields). No migration: `attempts_kata_id_idx` already exists. Search results change only
  through the shared `Summary`.
- **Frontend (www)**: `app.routes.ts` (a layout route holding the heading and tabs, the `/attempts`
  redirect), `shell/nav.ts` (only the Attempts entry's link), `pages/katas/`, `pages/my-katas/`,
  `pages/attempts/`, `pages/attempt/attempt.html` (breadcrumb), `pages/dashboard/` (Continue strip),
  `pages/profile/`; new `frontend/projects/www/src/app/lists/` with `kt-kata-row`, `kt-attempt-row` and
  the paged-list helper; `frontend/projects/shared/src/models.ts` (`KataSummary.stats`, `Attempt.kata`
  fields, the attempts page answer).
- **CLI / MCP**: no change in behaviour; they receive the extra fields.
- **Tests**: Go handler tests, ui-check unit tests, Playwright e2e in `e2e/tests/`.
- **Coordination**: `review-requests` and `notifications` are archived; `attempt-reminders` links to
  `/attempts?state=open`; `profile-hub` later shows the same attempts list on the profile. See design.md,
  "Relation to other changes".
