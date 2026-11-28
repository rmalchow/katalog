## Why

The owner decided on 2026-11-28 (shaping proposal `docs/proposals/site-structure/`): "We can lose the left
nav, and we should have a 'search' in the top nav". The same day the owner refined what the top bar
holds: **only** the logo, the search box, the messages (inbox) icon with its unread bubble, and the avatar
with a dropdown. Signed-out visitors see the logo, search and "Sign in". On phones only the search
collapses; nothing else needs a menu.

This is the last change of the split. The side navigation can go only once every page it links to can be
reached another way:
- the Katas tabs (`kata-lists`);
- the profile tabs, which hold Inbox, Attempts, Workspaces and Settings (`profile-hub`);
- the search box (`global-search`);
- the avatar menu (this change).

## What Changes

- **No side navigation in `www`.** The left column and the drawer button go. `shell/nav.ts` keeps only the
  user menu.
- **The top bar holds four things** when signed in:
  - the logo and instance name, linking to `/dashboard` (signed-in users land there from `/` anyway);
  - the search box (from `global-search`);
  - the inbox icon with its gray-0 / red-n bubble, linking to `/<handle>/inbox`;
  - the avatar menu.
- **Signed out**, the bar holds the logo linking to `/`, the search box and **Sign in**. Sign-up is
  offered on the sign-in page, which already links it. The bar's "Katas" and "Sign up" buttons go.
- **The avatar menu has exactly these entries** (owner, 2026-11-28): **Profile** (`/<handle>`),
  **Account** (the settings page `/<handle>/settings`), the **theme choice** (System / Light / Dark, added
  by a later owner instruction the same day) and **Sign out** (the owner said "logout"; the app
  already says "Sign out" everywhere, so that label stays). The menu button shows the avatar and
  `@handle`. The unread count leaves the menu button: the inbox icon beside it already shows it.
- **What leaves the menu, and where it goes:**
  - **Katas**: the dashboard gets a prominent "Browse katas" link to `/katas` above its sections, and
    search leads there ("Search all katas for …"; Enter in the empty box opens `/katas`, added to
    `global-search`).
  - **Admin** (admins only): an **Administration** section on the settings page linking to the admin
    app.
  - **Theme**: stays in the menu, as a System / Light / Dark radio group. Signed-out visitors, who have no
    avatar menu, keep the small theme button in the top bar. (An earlier draft moved the theme to the
    footer; the owner reversed that, design.md Decision 3.) This is shell code shared with the admin
    app, so the admin app's user menu gets the same theme entry.
- **Phones**: only the search box collapses, to an icon (built by `global-search`). The handle beside the
  avatar is hidden visually; nothing else changes.
- **The admin app keeps its side navigation** (People, Content, Instance). It shares the shell code
  (`frontend/projects/shared/src/kit/shell/`), so the shell keeps its side-navigation support for it.
  Only the theme moves, from its bar into its user menu.
- **Nothing of the side navigation remains in `www`**: no empty column, no toggle button, no phone drawer.
- **The search box shows just "Search"**; its accessible name stays "Search katas and people".

Not in this change: a Dashboard or Katas link in the bar (the owner removed them), a notifications
popover (the icon links to the inbox tab).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `web-app`: "Application layout" is rewritten (top bar only, no side navigation, an avatar menu of
  Profile, Account, the theme and Sign out). "Theme and accessibility" puts the theme choice in the user
  menu, and in the top bar for signed-out visitors. "Dashboard" gains a link to
  `/katas`.
- `admin-app`: "Admin layout" (same shell, own side navigation, theme in the user menu) and "Admin link in
  the public app" (an Administration section on the settings page).

## Impact

- **Shared kit**: `frontend/projects/shared/src/kit/shell/`:
  - `shell.ts`, `shell.html`, `shell.scss`: `brandLink` per session, theme button only while
    signed out, no side-navigation markup when `nav` is empty;
  - `user-menu.ts`: avatar, no count, theme group and Sign out appended;
  - `menu.ts` / `nav.ts`: radio items in a named group (`MenuItem.group`, `checked`);
  - the `Theme` service is unchanged.
- **www**: `app.ts` (top bar slot: search, inbox; signed out: Sign in), `shell/nav.ts` (sections removed,
  user menu links Profile, Account), `shell/global-search.ts` (visible text "Search"), `pages/dashboard/`
  ("Browse katas"), the settings page (`pages/settings/`, from `profile-hub`: Administration section).
- **admin**: `shell/nav.ts` passes only "Public profile" (the shared user menu adds the theme and Sign
  out); side navigation unchanged.
- **Tests**: ui-check unit tests of the shell, user menu and both apps' navs; Playwright e2e in
  `e2e/tests/` (`inbox-nav.spec.ts` rewritten, `phone.spec.ts`).
- **Depends on:** `kata-lists`, `profile-hub`, `global-search` (archived first).
