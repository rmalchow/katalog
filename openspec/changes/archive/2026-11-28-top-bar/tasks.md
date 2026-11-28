All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).
Start only after `kata-lists`, `profile-hub` and `global-search` are archived. Each group ends green
with `development/dev check`.

## 1. Shared shell

- [x] 1.1 `frontend/projects/shared/src/kit/shell/user-menu.ts`: `kt-avatar` + `@handle` (hidden visually below 30rem, kept in the accessible name), drop the `count` input and its badge; append the Theme group (System, Light, Dark) and Sign out after the app's items (Decision 2)
- [x] 1.1a `menu.ts` / `nav.ts`: `MenuItem.group` + `checked`: items sharing a group render as `cdkMenuItemRadio` in a `cdkMenuGroup` named by the group, current one checked; groups set off by a divider
- [x] 1.2 `shell.ts` / `shell.html` / `shell.scss`: `kt-theme-button` in the bar only while signed out (signed in, the user menu holds the theme); drop the `unread` input; `[topbar]` slot takes the flexible middle (search up to about 36rem); no toggle, no `<nav>`, no side column and no drawer when `nav` is empty (Decisions 3, 5)
- [x] 1.3 Unit tests (`shell.spec.ts`, `theme-button.spec.ts`, `menu.spec.ts`): no side nav, no toggle and no `has-nav` class without sections; with sections (admin) both remain and the toggle reports `aria-expanded`; theme button in the bar only signed out; signed in the user menu offers System/Light/Dark as `menuitemradio` with the current one checked, picking one sets the theme; user menu has no count

## 2. www

- [x] 2.1 `frontend/projects/www/src/app/shell/nav.ts`: delete `sections`; `userMenu` = Profile `/<me>`, Account `/<me>/settings` (the shared user menu adds the theme and Sign out; label stays "Sign out", design.md Decision 2)
- [x] 2.2 `app.ts`: `brandLink` `/dashboard` signed in, `/` signed out; `[topbar]` = `kt-global-search` and the inbox link (signed in) or `kt-global-search` and Sign in (signed out, hidden on `/signin`); remove Katas and Sign up from the bar; no `nav` input
- [x] 2.3 `pages/dashboard/`: "Browse katas" link to `/katas` in the header actions (Decision 6)
- [x] 2.4 `pages/settings/`: Administration section (`#administration`) for admins when the instance reports an admin URL, linking to it (Decision 6)
- [x] 2.4a `shell/global-search.ts`: visible text "Search" (placeholder), label "Search katas and people" kept as the accessible name and hidden visually (Decision 8)
- [x] 2.5 `pages/signin/signin.ts`: keep the "Sign up" link, shown only while sign-up is open (assert it)
- [x] 2.6 Unit tests: `nav.spec.ts` (the rendered menu is exactly Profile, Account, System, Light, Dark, Sign out for users and admins); `app.spec.ts` (bar content signed in/out incl. the theme button signed out, logo link, no side nav, toggle or drawer); `global-search.spec.ts` (placeholder "Search", accessible name kept); dashboard shows "Browse katas" before the activity sections; settings shows Administration only for admins with an admin URL; sign-in page sign-up link open/closed

## 3. admin

- [x] 3.1 `frontend/projects/admin/src/app/`: `userMenu` passes only "Public profile" (theme group and Sign out come from the shared user menu); side navigation and pending count unchanged
- [x] 3.2 Unit tests: admin side nav still rendered and current entry marked; theme group in the user menu; forbidden page has no side nav

## 4. End-to-end tests (`e2e/`, `development/dev e2e`, signed in on `https://www.katalog.localhost` with suite-created users)

- [x] 4.1 Rewrite `e2e/tests/inbox-nav.spec.ts` as `top-bar.spec.ts`: no side navigation on dashboard, katas, profile, attempt pages; logo → `/dashboard`; inbox bubble gray 0 then red 1 after another suite user starts an attempt at the user's kata, link → `/<me>/inbox`; avatar menu has exactly Profile, Account, System/Light/Dark, Sign out with their destinations; picking Dark by keyboard in the avatar menu switches the theme and persists across reload; no side column, toggle or drawer
- [x] 4.2 Signed out: bar shows logo → `/`, search ("Search" visible), Sign in and the theme button only; the theme button cycles; `/signin` links to `/signup` while sign-up is open (the suite opens it)
- [x] 4.3 Every former side-nav destination reached as in design.md's Goals table (one test walking them: dashboard "Browse katas" → `/katas`; Enter in the empty search box → `/katas`)
- [x] 4.4 Administration: an admin suite user (via the e2e admin) sees the Administration section on their settings page linking to the admin URL; a regular user does not
- [x] 4.5 `e2e/tests/phone.spec.ts`: at 390 px signed in and out the bar shows its items without horizontal scroll and without a navigation button; the handle is hidden beside the avatar
- [x] 4.6 Remove or update any remaining assertion about the side navigation, the signed-in bar theme button or the visible search label in other specs

## 5. Close-out

- [ ] 5.1 Run `development/dev check`, `development/dev e2e`; screenshots of the bar and open avatar menu at 1440 and 390 px, light and dark, signed in and out, and of the admin app's layout with its open user menu, in `e2e/screenshots/`
- [x] 5.2 Before archiving, re-check that the MODIFIED blocks hold the then-current text of "Application layout", "Theme and accessibility" (web-app, after `profile-hub`) and "Dashboard" (after `kata-lists`) and "Admin layout", "Admin link in the public app" (admin-app); `npx openspec validate top-bar --strict`
