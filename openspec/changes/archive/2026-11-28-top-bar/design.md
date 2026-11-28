## Context

### The shell today

Both Angular apps wrap every page in `<kt-shell>` from the shared kit
(`frontend/projects/shared/src/kit/shell/shell.ts`, `shell.html`). From left to right, its top bar holds:
- a drawer **toggle** (only below 52rem and only when there is a side navigation);
- the **brand** (logo and name, `brandLink` input, default `/`);
- a connection hint;
- a **`[topbar]` content slot** that each app fills;
- the **user menu** (`kt-user-menu`: account icon, `@handle`, unread count, chevron);
- the **theme button** (`kt-theme-button`, cycling System → Light → Dark).

Below the bar, the **side navigation** (`kt-side-nav`) is drawn from the `nav` input (`NavSection[]`).

What each app passes:

```
www   (frontend/projects/www/src/app/app.ts, shell/nav.ts)
  nav:      Learn: Katas, Dashboard, Attempts · Build: My katas, Workspaces · Account: Profile, Account, Admin
            (after kata-lists and profile-hub: Attempts → /katas/attempts, Workspaces → /bob/workspaces,
             Account → Settings /bob/settings)
  topbar:   signed in:  [global-search] [✉ inbox icon + bubble → /bob/inbox]
            signed out: [global-search] Katas · Sign in · Sign up
  userMenu: Profile, Inbox, Settings, Sign out

admin (frontend/projects/admin/src/app/app.ts, shell/nav.ts)
  brand "Katalog admin", brandSub = instance name
  nav:      People: Users, Approvals (n) · Content: Personas, Agent definitions, Repositories · Instance: Settings, OIDC providers
  topbar:   ↗ Public site
  userMenu: Sign out
```

The spec "Admin layout" today says the admin app uses "the same application shell as the public
application … differing only in their entries". That stops being true for the side navigation once `www`
has none.

### The owner's decision

- 2026-11-28: "We can lose the left nav, and we should have a 'search' in the top nav that finds katas and
  users."
- Refined the same day (overrides the coordinator's earlier recommendation of Dashboard and Katas links in
  the bar): the top bar has **only** the logo (`/dashboard` signed in, `/` signed out), search, the
  messages icon with its unread bubble, and the avatar with a dropdown. Signed out: logo, search, "Sign
  in". On phones only search collapses.
- The dropdown (owner, later the same day, overriding the coordinator's six-entry recommendation): exactly
  **Profile**, **Account** and **logout**. Katas is reached from the dashboard and search; Admin from the
  Account (settings) page; the theme control lives in the footer for everyone.
- **Revised by the owner on 2026-11-28 (later instructions, these win over the line above):**
  - the dark/light control goes into the **avatar menu**, not the footer. The menu is now **Profile,
    Account, theme choice, Sign out**. It must be keyboard-accessible;
  - signed-out visitors have no avatar menu, so they get a theme control of their own (the owner's
    recommendation: the existing small theme button in the top bar; chosen, Decision 3);
  - the admin app shares the shell, so its theme must stay reachable: its user menu gets the same entry;
  - **nothing** of the side navigation may remain in the public app: no empty side column, no toggle
    button, no phone drawer;
  - the search box shows just **"Search"** as its visible text; its accessible name stays
    "Search katas and people" (Decision 8).

## Goals / Non-Goals

**Goals:**
- The `www` side navigation and its drawer are gone. Every former destination is reachable:

  | Former side-nav entry | Now reached by |
  |---|---|
  | Katas | the dashboard's "Browse katas" link, search ("Search all katas for …", Enter in the empty box → `/katas`) |
  | Dashboard | the logo |
  | Attempts | Katas → My attempts tab, profile → Attempts tab |
  | My katas | Katas → My katas tab, profile → Katas tab |
  | Workspaces | profile → Workspaces tab |
  | Profile | avatar menu → Profile |
  | Account | avatar menu → Account (`/<handle>/settings`) |
  | Admin | Account page → Administration section |

- The top bar fits a 390 px phone without a menu button.
- The admin app looks and works as before, apart from the theme control moving from its bar into its user
  menu.

**Non-Goals:**
- A notifications popover on the inbox icon (it links to the Inbox tab, as today).
- Changing the admin app's navigation.

## Decisions

### 1. The bar, before and after

```
before (signed in, desktop)
┌──────────────────────────────────────────────────────────────────────────────────────┐
│ ◆ Katalog                    [🔍 Search…  /]   ✉ 3    👤 @bob 3 ▾    ◐ System        │
├────────────┬─────────────────────────────────────────────────────────────────────────┤
│ LEARN      │                                                                         │
│  Katas     │   page                                                                  │
│  Dashboard │                                                                         │
│  …         │                                                                         │

after (signed in, desktop)
┌──────────────────────────────────────────────────────────────────────────────────────┐
│ ◆ Katalog          [🔍 Search                               /]        ✉ 3   (B) @bob ▾│
├──────────────────────────────────────────────────────────────────────────────────────┤
│   page (full width, the content column centred by kt-page as today)                  │
```

- The theme button leaves the bar of signed-in users and moves into the avatar menu (Decisions 2, 3).
- The search box takes the flexible middle space, capped at about 36rem so that it does not stretch
  across wide screens.
- The logo links to `/dashboard` for signed-in users. Today the brand links to `/`, which redirects a
  signed-in user to `/dashboard` (`app.routes.ts`, the `''` route's guard). Linking `/dashboard` directly
  saves a redirect and makes the address the user sees match the link.

*Rejected (by the owner): Dashboard and Katas links in the bar.* The coordinator had recommended them.
The owner prefers a bar with as few items as possible. The logo covers Dashboard, and the avatar menu
plus search cover Katas.

### 2. The avatar menu: Profile, Account, the theme, Sign out

```
(B) @bob ▾
┌──────────────────────┐
│ 👤 Profile           │  /bob
│ ⚙  Account           │  /bob/settings
│ ──────────────────── │
│ THEME                │  role="group", aria-label="Theme"
│ 🖥  System         ✓ │  role="menuitemradio", aria-checked="true"
│ ☀  Light            │  role="menuitemradio", aria-checked="false"
│ ☾  Dark             │  role="menuitemradio", aria-checked="false"
│ ──────────────────── │
│ ⎋  Sign out          │
└──────────────────────┘
```

The owner first settled three entries, then (later on 2026-11-28) moved the theme choice into the menu
between Account and Sign out. Names and labels:

- **"Account"** names the settings page `/<handle>/settings` (the Settings tab of the profile, from
  `profile-hub`). The owner's word is kept in the menu because "Account" is what people look for to
  change passwords and tokens; the page itself keeps the heading "Settings".
- **"Sign out", not "Log out".** The owner wrote "logout"; the app says "Sign out" everywhere today: the
  user menus of both apps (`www/src/app/shell/nav.ts`, `admin/src/app/shell/nav.ts`), and it pairs with
  the existing "Sign in" and "Sign up" (`/signin`, `/signup`). Mixing "Log out" with "Sign in" reads
  inconsistently, so the label stays "Sign out". The owner asked for exactly this check.
- **No count on the button.** Today `kt-user-menu` shows the unread count and puts it into its accessible
  name, while the inbox icon next to it shows the same number. The icon keeps the bubble and the name
  "Inbox, 3 unread".
- **The avatar** is `kt-avatar` (the handle's first letter in a circle, as on profiles); `@bob` follows it
  on wide screens.

**The theme entry is a group of three radio items, not the cycling button.** A *menu item radio*
(`role="menuitemradio"`) is the WAI-ARIA menu pattern for "pick one of several": a screen reader announces
"Light, radio, not checked, 2 of 3" and the arrow keys move through the three like through any menu item.
The CDK menu the kit already uses (`@angular/cdk/menu`, wrapped by `kt-menu` in
`frontend/projects/shared/src/kit/shell/menu.ts`) provides it as `cdkMenuItemRadio` with
`cdkMenuItemChecked`, and `cdkMenuGroup` gives the three a `role="group"` named "Theme". Walkthrough with
the keyboard: Tab to the avatar button, Enter opens the menu, ↓ three times reaches "Light", Enter picks it;
the menu closes, the page turns light, and the next time the menu opens "Light" carries the check mark.
The choice still goes through the unchanged `Theme` service (`frontend/projects/shared/src/theme.ts`), so it
is remembered in `localStorage` (`katalog.theme`) exactly as before.

*Rejected: the existing cycling control rendered as one menu item* ("Theme: System. Switch to Light.").
A CDK menu closes when an item is triggered, so going from System to Dark would take opening the menu
twice, and the item's label would have to describe the next choice rather than offer it. Three radio items
show all choices at once and reach any of them in one step.

**Who builds the entry.** `kt-user-menu` (shared kit) appends the theme group and Sign out itself, after
the links the app passes. The apps pass only their own links: `www` passes Profile and Account, the admin
app passes "Public profile". Both apps' Sign out did the same thing (`Session.signOut()`, shared), so it
moves into the kit as well, and the admin app gets the theme entry without code of its own.
*Rejected: each app adding the theme items to its own `userMenu`.* Two copies, and the admin app could
lose the theme by forgetting it; the shell would no longer guarantee the theme is reachable.

What left the menu, and where it went:

| Entry | Where now | Why there |
|---|---|---|
| Katas | Dashboard: a "Browse katas" link to `/katas` above the activity sections; search: "Search all katas for …" and Enter in the empty box (`global-search`) | The dashboard is where a signed-in user lands (logo, `/`), so the catalogue is one click from the landing page |
| Admin | Settings page: an **Administration** section, admins only, linking to the admin URL | Rarely used, and only by admins; the settings page is "everything about my account and its powers" |
| Theme | Stays in the menu, as a System / Light / Dark group (above); signed out: the small theme button in the bar (Decision 3) | Owner, revised 2026-11-28 |
| Inbox | The inbox icon in the bar | Already there |

*Rejected (by the owner): the coordinator's six-entry menu* (My profile, Katas, Settings, Admin, theme,
Sign out). The owner wants the menu short; of those six only the theme came back in.
*Rejected: a "Browse katas" button in the bar instead of on the dashboard.* The owner listed what the
bar holds.

### 3. Signed out: logo, search, Sign in and the theme button

```
┌──────────────────────────────────────────────────────────────────────────────────────┐
│ ◆ Katalog          [🔍 Search                               /]           Sign in  🖥 │
└──────────────────────────────────────────────────────────────────────────────────────┘
…
footer (unchanged):  Logo credits  ·  Imprint  ·  Privacy
```

- **"Katas" goes from the bar.** The home page `/` links to the catalogue, and search leads there.
- **"Sign up" goes from the bar.** The sign-in page already says "No account? Sign up"
  (`pages/signin/signin.ts`), and only while sign-up is open. This is now a requirement ("Sign-up from
  sign-in").
- **The theme control for signed-out visitors** is the existing `kt-theme-button` (one small icon button
  that names the current choice and cycles System → Light → Dark, e.g. aria-label "Theme: System. Switch to
  Light."), kept where it is today, at the right end of the bar, but shown **only while signed out**. The
  shell renders either the user menu (signed in, theme inside it) or this button (signed out), never both,
  so every visitor has exactly one theme control. Its cycling is fine here: a button does not close
  anything, so three presses visit all three choices.
- **The footer** is unchanged: it appears when there are footer links or legal links (`www` always has
  "Logo credits").
- **The auth layout** (`/signin`, `/signup`, `/verify-email`, `/reset-password`, `/device`) keeps its
  centred form, with the same bar (theme button included) and footer.

**This reverses the earlier footer decision.** An earlier revision of this design (same day) moved the
theme control to the page footer for everyone and rejected theme items in the avatar menu, so that one
control served signed-in and signed-out visitors alike. The owner then put the theme into the avatar menu
(instructions of 2026-11-28). What was rejected now:
- *The footer for everyone.* Reversed by the owner (no reason recorded). It also had a practical flaw: the
  footer sits below long pages (the catalogue loads more rows on demand), so the control was far away.
- *The footer only for signed-out visitors.* Two places for one setting, depending on the session.
- *No theme control for signed-out visitors.* "Theme and accessibility" requires the choice for everyone,
  and the system default is not always what a visitor wants.
- *A signed-out "menu" holding only the theme.* A menu around a single button adds a click and nothing
  else.

### 4. Phones: only search collapses

```
390 px, signed in                       390 px, signed out
┌──────────────────────────────────┐    ┌──────────────────────────────────┐
│ ◆ Katalog          🔍   ✉ 3  (B)▾ │    │ ◆ Katalog          🔍  Sign in  🖥 │
└──────────────────────────────────┘    └──────────────────────────────────┘
```

- The Search button and its expansion are built by `global-search`.
- This change removes the drawer toggle, the phone drawer and the side column from `www` entirely, since
  there is nothing to toggle (Decision 5).
- It hides `@bob` beside the avatar visually under 30rem, as `user-menu.ts` already does. The handle stays
  in the button's accessible name ("Account menu, @bob").
- At 390 px the widest case (logo, search icon, inbox with "99+", avatar) fits with room to spare, so no
  overflow menu is needed.

### 5. The shell stays shared; the side navigation becomes admin-only by input

The shell keeps `nav: NavSection[]` and `kt-side-nav` exactly as they are. `www` passes no `nav` input
at all and `shell/nav.ts` loses its `sections`, so `hasNav()` is false and none of the side navigation's
parts is rendered: no toggle button, no `<nav id="kt-sidenav">`, no dark side column (the `::before`
stripe drawn only under `:host(.has-nav)`), no phone drawer. The owner asked explicitly that nothing of it
remain; the unit tests assert each part's absence.

The `[topbar]` slot keeps carrying app-specific items:
- www: search and inbox;
- admin: "Public site".

The shell changes are limited to:

| Shell part | Change |
|---|---|
| `brandLink` | the apps pass `/dashboard` or `/` by session; the input already exists |
| theme | `kt-theme-button` renders in the bar only while signed out; signed in, `kt-user-menu` holds the theme group |
| `kt-user-menu` | avatar instead of the account icon; `count` input removed; appends the theme group and Sign out |
| `kt-menu` / `MenuItem` | items with a `group` are rendered as radio items in a named group (`checked` marks the current one); groups are set off by a divider |
| `[topbar]` slot | takes the flexible middle, so the search box can grow (up to about 36rem) |

The admin app therefore gets the theme group in its user menu automatically, and its "Admin layout"
requirement is rewritten. It shares the shell (top bar, user menu with the theme, footer, skip link) and
adds its own side navigation.

*Rejected: a separate top bar component for `www`.* Two shells would drift: the skip link, the route
progress bar, focus handling after navigation and the connection hint all live in `kt-shell`.

*Rejected: removing the side navigation from the admin app too.* The owner's decision is about the
learner site. The admin app has eight destinations of equal weight, and a side navigation suits it.

### 6. Dashboard link and Administration section

- **Dashboard** (`pages/dashboard/dashboard.html`): a "Browse katas" link (`ktAction`, primary) to `/katas` in
  the page header's actions, so it is the first thing after the heading. The "Dashboard" requirement
  (as left by `kata-lists`) gains this sentence and a scenario.
- **Administration section** (`pages/settings/`, from `profile-hub`): last section, `#administration`,
  shown only when `me.role === 'admin'` and the instance reports `urls.admin`, holding "Open the admin
  application ↗". It is specified in admin-app "Admin link in the public app", the requirement that already
  owns where that link lives, so `profile-hub`'s "Profile settings" stays untouched.

### 7. Focus and landmarks

- With no side `<nav aria-label="Main">`, the top bar becomes the `<header>` landmark that holds the
  search (`role="search"` on its form) and the menu.
- The skip link stays first and jumps to `main h1`.
- Focus after navigation is unchanged (`focusHeading` in `shell.ts`).

The "Theme and accessibility" scenario that followed a link "from the dashboard to `/workspaces`" now
uses `/katas`, because `/workspaces` is a redirect since `profile-hub`.

### 8. The search box says just "Search"

The box from `global-search` (`frontend/projects/www/src/app/shell/global-search.ts`) is a `kt-combobox`
whose label is drawn inside the box, so today the bar reads "Search katas and people" before the caret.
The owner wants just **"Search"** visible. The component keeps `label="Search katas and people"`, so the
input's accessible name (what a screen reader says when focus lands on it) is unchanged, hides that label
visually (it stays in the accessibility tree), and sets the placeholder to "Search":

```
before:  [🔍 Search katas and people |            ]
after:   [🔍 Search                               ]   (placeholder; the name is still "Search katas and people")
```

The `global-search` requirement does not name the visible text, so no spec delta is needed.
*Rejected: `label="Search"`.* The accessible name would lose what the box finds.

## Risks / Trade-offs

- **Katas is not in the bar or the menu.** The owner's choice. From any page: logo, then "Browse katas" (two
  clicks), or focus search and press Enter (one key with `/`).
- **Admins reach the admin app through the settings page.** One more click than a menu entry; the admin
  app is a separate site admins usually keep open in its own tab.
- **Users who relied on the side navigation look for it.** Every former entry has a place (Goals table).
  e2e covers each path.
- **The theme control moves in the admin app too** (into its user menu). Intended: the apps keep one shell.
  Unit tests assert it in both.
- **Signed in, the theme is one click further away** (open the menu, pick). It is rarely changed.

## Migration Plan

Frontend only, no api change. Deploy after `kata-lists`, `profile-hub` and `global-search`. Rollback:
redeploy the previous web image.

## Open Questions

None. The menu's entries and the theme's place in it are owner decisions; the label "Sign out", the
radio-group form and the signed-out theme button (the owner's recommendation) are this design's
(Decisions 2, 3).
