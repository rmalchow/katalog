All paths are relative to the repository root. Read `design.md` first. Frontend only; no api, CLI or
MCP change, no migration, no new dependency.

## 1. Settings tab

- [x] 1.1 `frontend/projects/www/src/app/pages/kata/kata-writer.ts`: `canMatch` guard `kataWriter` and `mayWriteKata` (design.md Decision 2)
- [x] 1.2 `app.routes.ts`: child `settings` with `canMatch: [kataWriter]`, `canActivate: [authGuard]`
- [x] 1.3 `pages/kata/settings.ts` (replaces `danger.ts`): Publish this draft, General (Visibility with `kt-confirm`, Rename), Danger zone (drafts); rename lands on `…/settings`
- [x] 1.4 `kata.ts|html`: `settings` tab (not versioned, only when `mayWrite`); drop `kt-kata-danger` below the outlet

## 2. Overview: Clone, Summary, README

- [x] 2.1 `overview.html|ts`: the three sections always, in order, with empty texts; Instructions only when they differ from the README; no publish steps
- [x] 2.2 `kata.ts`: load `README.md` on the Overview for signed-in users (api default ref unless `?version=`), 404 → empty; refresh on `kata.updated` / `kata.version.published`
- [x] 2.3 `sidebar.ts`: remove the clone command and its input; `kata.html` stops passing it

## 3. Sidebar beside the content column

- [x] 3.1 `shared/src/styles/_tokens.scss`: `--page-aside-width`; `kit/shell/shell.ts|scss`: layout `aside`, `routeLayout` takes the deepest route that sets a layout
- [x] 3.2 `kit/core/page.ts`: `[tabs]` and `[aside]` slots, column capped at `--content-max-width`, aside beside the body from a 99-rem container
- [x] 3.3 Kata route `data: { layout: 'aside' }`; `kata.html` projects the tab row and the sidebar into the slots

## 4. Tests and verification

- [x] 4.1 `kata.spec.ts`, `sidebar.spec.ts`: tabs per user, settings content per kind, rename/visibility/delete on the tab, guard (other user → not found, admin → in, signed out → sign-in), Overview sections and empty states, README instead of duplicate instructions, no clone in the About card, page slots
- [x] 4.2 e2e: `delete-draft.spec.ts`, `lifecycle.spec.ts`, `kata-page.spec.ts` use the Settings tab and the new layout; new `kata-settings.spec.ts` (tab per user, not-found for others, sign-in redirect, Overview sections and empty texts, panel width equals tab bar width at 1920 px with the sidebar to its right, below at 1440 px)
- [x] 4.3 `development/dev check`; targeted e2e files; screenshots at 1920, 1440 and 390 px, light and dark
