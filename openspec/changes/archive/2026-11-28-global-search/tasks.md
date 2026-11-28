All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).
Each group ends green with `development/dev check` and, for backend groups, `development/dev test`.

## 1. Api: quick search

- [x] 1.1 `backend/internal/search/routes.go`: `GET /api/v1/search` → handler `quick`; validate `q` (trimmed, 1–100) and `limit` (1–10, default 5), 400 `bad_request` otherwise
- [x] 1.2 `backend/internal/search/fulltext.go`: a prefix variant of the full-text query (normalised words OR-ed, last word `:*`), over the same candidate set as the kata search (published, latest version, not private), ranked by the full-text weights then newest; results through `Service.Summaries`; no call to the embeddings client (Decision 2)
- [x] 1.3 Users query: active users, visibility per requester (reuse the profile visibility check, not a copy of it), handle prefix or display-name word prefix with `%`/`_` escaped, handle matches first then by handle, `limit` (Decision 3)
- [x] 1.4 Tests: spec scenarios (grouped answer, display-name word, hidden profile anonymous vs. signed in, own private profile found by its owner, admin finds a private profile, pending and disabled users never, draft/private katas never, limit per group, invalid `q`/`limit`); the embeddings fake records no call; `q=a%_` is literal

## 2. Kit: grouped combobox

- [x] 2.1 `frontend/projects/shared/src/kit/data/combobox.ts`: `ComboOption.group`, `icon`, `meta`; render groups as `role="group"` with a labelled heading; arrow keys and Home/End skip headings; ungrouped options after the groups
- [x] 2.2 `combobox.spec.ts`: groups rendered with accessible names; ArrowDown from the last option of one group to the first of the next; headings never active; existing filter comboboxes unchanged (their specs stay green)

## 3. Web: the search box

- [x] 3.1 `frontend/projects/shared/src/models.ts`: `QuickSearch { katas: KataSummary[]; users: { handle: string; displayName: string }[] }`
- [x] 3.2 `frontend/projects/www/src/app/shell/global-search.ts` (`kt-global-search`): source, option mapping and navigation of Decision 4; label "Search katas and people"; box emptied after navigating
- [x] 3.3 `/` shortcut with the exclusions of Decision 4
- [x] 3.4 Phone form below 40rem: Search icon button with `aria-expanded`, the box across the bar, Escape on empty collapses and returns focus
- [x] 3.5 Mount it in `app.ts`'s `[topbar]` slot for signed-in and signed-out visitors (Decision 5)
- [x] 3.6 ui-check unit tests: request on typing; groups and the last "Search all katas" option; choosing a kata/person/last option navigates and empties; Enter on typed text → `/katas?q=…` (URL-encoded); Enter on the empty box → `/katas`; `/` focuses only outside text fields and dialogs; phone button toggles and restores focus; superseded answers discarded

## 4. End-to-end tests (`e2e/`, `development/dev e2e`, signed in on `https://www.katalog.localhost` with suite-created users)

- [x] 4.1 New `e2e/tests/global-search.spec.ts`: a suite user publishes a kata with a unique title word; another suite user types its prefix and sees the kata under Katas, chooses it and lands on the kata page
- [x] 4.2 People: a suite user with a unique display name is found by a display-name prefix and by handle prefix; choosing opens `/<handle>`
- [x] 4.3 Visibility: a suite user sets profile visibility `signed_in`; signed out, typing their handle prefix shows no People entry; signed in, it does
- [x] 4.4 Enter on typed text opens `/katas?q=…` with the catalogue's results; Enter on the empty box opens `/katas`; `/` from the dashboard focuses the box
- [x] 4.5 `e2e/tests/phone.spec.ts`: at 390 px the Search button opens the box, suggestions fit without horizontal scroll

## 5. Close-out

- [x] 5.1 Run `development/dev check`, `development/dev test`, `development/dev e2e`; screenshots of the open popup at 1440 and 390 px, light and dark, in `e2e/screenshots/`
- [x] 5.2 Before archiving, re-check that the MODIFIED block holds the then-current text of "Autocomplete control"; `npx openspec validate global-search --strict`
