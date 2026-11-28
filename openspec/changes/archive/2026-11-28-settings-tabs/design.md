## Context

**What the page is today.** `profile-hub` (archived 2026-11-28) turned the user's own profile
`/<handle>` into a **layout route**: an Angular route whose component (`ProfileLayout` in
`frontend/projects/www/src/app/pages/profile/profile.ts`) draws the header (avatar, the name as the page's
`h1`) and the **profile tab row**, and renders the active tab's page below it in a `<router-outlet>`. The
tab row is `kt-subnav` (`frontend/projects/shared/src/kit/data/subnav.ts`): a `<nav>` with a list of
router links, the current one underlined and marked `aria-current="page"` by Angular's
`routerLinkActive`.

The Settings tab, `/<handle>/settings`, is `SettingsPage` in `pages/settings/settings.ts`. For
`ada` (an admin) it renders today:

```
<h2>Settings</h2>
<nav aria-label="Settings sections">  Profile  Security  Tokens  Applications  Notifications  Administration
<section id="profile">       <kt-settings-profile />        h2 "Profile"                     [Save]
<section id="security">      <kt-settings-security />       h2 "Email", "Password", "Linked sign-in methods"
<section id="tokens">        <kt-settings-tokens />         h2 "Tokens"
<section id="applications">  <kt-settings-applications />   h2 "Applications"
<section id="notifications"> <kt-settings-notifications />  h2 "Notifications"
<section id="administration"> h2 "Administration", link to the admin app
```

The links in the `<nav>` are `routerLink="." fragment="tokens"`: they change only the URL's **anchor**
(the part after `#`), and a hand-written `scrollIntoView` in the constructor brings the section into view on
a direct load of `/ada/settings#tokens` (the router's own anchor scrolling runs before the layout has
rendered its outlet).

**What profile-hub decided and why.** Its design.md Decision 4, "Settings: one page, stacked sections,
anchors", records the owner's choice of 2026-11-28: one page, "sub-tabs only later if it gets too long",
and under *Rejected for now: sub-tabs* (`/bob/settings/tokens`): "The owner prefers one scrolling page while
it is short; five sections of modest length fit. If it grows, sub-tabs can be added later and the anchors
redirect to them." This change is that "later", settled by the owner on the same day after using the
page.

**Who links into the settings today** (grep for `settings#`, `fragment=` and the anchors over
`frontend/`, `backend/`, `e2e/`):

| Where | Link today |
|---|---|
| `app.routes.ts`, `/account`, `/account/profile` … `/account/notifications` (profile-hub Decision 8) | `/<me>/settings#profile` … `#notifications` |
| `pages/profile/overview.ts`, the note "Only you can see this. Change in settings" | `/<handle>/settings#profile` |
| `pages/profile/inbox/inbox.ts`, "Notification settings" in the empty inbox | `/<handle>/settings#notifications` |
| `pages/settings/notifications-section.ts`, "Until you verify one, no email is sent" | `/<handle>/settings#security` |
| `pages/settings/security-section.ts`, OIDC link button `returnTo` | `/<handle>/settings#security` |
| `pages/settings/profile-section.ts`, after a handle change (`replaceUrl`) | `/<new>/settings#profile` |
| `shell/nav.ts`, avatar menu "Account" | `/<handle>/settings` (no anchor) |
| backend (`notifications/sender.go` email footer) | `/account/notifications` (handle-free, no anchor) |

The backend names no settings anchor at all; it prints the handle-free `/account/notifications`, which
keeps redirecting (Decision 5), so no backend code changes.

## Goals / Non-Goals

**Goals:**
- One section per tab, each with its own address, shown with the profile's tab component.
- No second page title under the profile tab row.
- Every existing address that reached a section (anchors, `/account/*`, in-app links) still reaches it.

**Non-Goals:**
- Changing what a section contains or how it saves (each keeps its own Save, as today).
- Per-tab document titles: the profile layout sets the title to the user's name once the profile is
  loaded, overriding any route title; nothing asks for "Tokens · Katalog".
- The admin app's own `/settings` page (`frontend/projects/admin/`).

## Decisions

### 1. Child routes of `settings`, one per section

The `settings` route under `:handle` keeps its guards (`ownTab`, `authGuard`, profile-hub Decision 3) and
gets children:

```
:handle                       ProfileLayout        h1, profile tabs, <router-outlet>
  settings                    SettingsPage         settings tabs, <router-outlet>
    ''                        guard → redirect      (Decision 2)
    profile                   ProfileSection
    security                  SecuritySection
    tokens                    TokensSection
    applications              ApplicationsSection
    notifications             NotificationsSection
    administration            AdministrationSection, canMatch: admin with admin URL
    **                        redirectTo 'profile'  (Decision 4)
```

The existing section components become the routed pages as they are: they already load their own data
and carry their own `kt-section` headings and Save buttons. `SettingsPage` shrinks to the tab row and an
outlet. The Administration block, which was inline markup in `SettingsPage`, becomes a tiny component in
the same file so it can be routed.

Because the profile's "Settings" tab uses `kt-subnav`'s default "subset" matching (current on its own path
**and below it**), it stays underlined on `/ada/settings/tokens`.

*Rejected: keep one component and switch sections with `@switch` on a route parameter*
(`settings/:tab`). It needs the same route plus a hand-written list of valid tab names checked in two
places (the template and the redirect), and the router could no longer lazy-load or guard a single tab
(the Administration `canMatch`).

### 2. `/<handle>/settings` redirects to `/<handle>/settings/profile`, and an anchor picks the tab

`/ada/settings` **redirects** (the address bar ends on `/ada/settings/profile`), it does not render the
Profile section at the bare address.

- With a redirect every section has exactly one address, so the Profile tab in the settings row is
  underlined by plain `routerLinkActive`; with a **default child** (an empty-path child that renders
  `ProfileSection` at `/ada/settings`) the Profile tab's link would have to be `/ada/settings` and match
  exactly, while every other tab links to `/ada/settings/<tab>`: one tab spelled differently from the
  others, and two addresses (`/ada/settings`, and whatever a bookmark of the Profile tab holds) for one
  view.
- The redirect is needed anyway for the anchors: `/ada/settings#tokens` must become
  `/ada/settings/tokens`, so the bare address is already a place where a decision is taken.

The redirect is a `canActivate` guard on the empty child (the same pattern as profile-hub's `/account/*`
redirects, `toMe` in `app.routes.ts`), returning a `UrlTree` built from the handle in the route, the
anchor and the query:

| Opened | Lands on |
|---|---|
| `/ada/settings` | `/ada/settings/profile` |
| `/ada/settings#tokens` | `/ada/settings/tokens` |
| `/ada/settings?x=1#notifications` | `/ada/settings/notifications?x=1` |
| `/ada/settings#administration` (ada is admin) | `/ada/settings/administration` |
| `/bob/settings#administration` (bob is not) | `/bob/settings/administration` → `/bob/settings/profile` (Decision 4) |
| `/ada/settings#nonsense` | `/ada/settings/profile` |

The anchor is dropped from the result: `/ada/settings/tokens#tokens` would only be noise, and nothing on
the tab page has that id any more.

*Rejected: Angular's `redirectTo` with a string* (`redirectTo: 'profile'`). Angular keeps the original
anchor on a string redirect, so `/ada/settings#tokens` would end on `/ada/settings/profile#tokens`, the
wrong tab. A `redirectTo` **function** sees the anchor, but not the parent route's `:handle`, which an
absolute `UrlTree` needs; the guard sees both. Since Angular's redirects (and a guard's returned `UrlTree`)
replace the navigation that was underway, no history entry is left for `/ada/settings`, so Back skips it.

### 3. The settings tabs: `kt-subnav`, a second and smaller row

`SettingsPage` renders `<kt-subnav label="Settings" [links]="tabs()" class="secondary" />` directly
below the profile tab row, so the two rows read as tabs and sub-tabs:

```
Overview  Katas  Inbox  Attempts  Workspaces  [Settings]          ← profile tabs, --control-height
Profile  Security  [Tokens]  Applications  Notifications          ← settings tabs, smaller and lighter
```

It is the same component (and so the same keyboard behaviour, `aria-current`, the sideways scroll inside
the row on a phone and the "scroll the current tab into view on load" that profile-hub task 4.6 added), and
looks secondary only because the page overrides, from outside, two values the component reads:
`--control-height` (a smaller row) and the font size (`--font-size-s`). CSS custom properties and
`font-size` inherit into the component's encapsulated styles, so `kt-subnav` itself is untouched.

The two `<nav>`s are told apart by their labels: "Profile" and "Settings".

*Rejected: a `size` input on `kt-subnav`.* One caller; inherited properties do the job without growing the
kit's API.
*Rejected: a vertical list of sections on the left (GitHub's settings layout).* The owner asked for the
profile's tab look; and a side column would cost a phone 390 px wide either the full width or a menu.

### 4. An unknown tab redirects to Profile; so does Administration for a non-admin

`/ada/settings/foo` and, for a user who is not an admin (or on an instance that reports no admin URL),
`/bob/settings/administration` go to `/<handle>/settings/profile`. The `administration` child has a
`canMatch` guard (role `admin` and `InstanceInfo.instance().urls.admin` set; the instance information is
loaded before the app starts, so the guard can read it synchronously); when it does not match, the
router falls through to the `**` child, `redirectTo: 'profile'`.

*Rejected: the not-found page.* The address is inside your own settings, which exist; a stale bookmark
(an admin who lost the role, a mistyped tab) is better served by the settings than by "not found". It would
also need new work: `ProfileLayout` detects not-found only on its own direct child (`childMissing`), so a
not-found two levels down would render inside the settings frame under the profile header.

### 5. Every link points at the tab, and the old redirects are re-aimed

| Where | Before | After |
|---|---|---|
| `/account`, `/account/profile` | `/<me>/settings#profile` | `/<me>/settings/profile` |
| `/account/security`, `/tokens`, `/applications`, `/notifications` | `/<me>/settings#<section>` | `/<me>/settings/<section>` |
| Overview, "Only you can see this. Change in settings" | `…/settings#profile` | `…/settings/profile` |
| Inbox empty, "Notification settings" | `…/settings#notifications` | `…/settings/notifications` |
| Notifications section, "verify one" | `…/settings#security` | `…/settings/security` |
| Security, OIDC link `returnTo` | `/ada/settings#security` | `/ada/settings/security` |
| Profile section, after a handle change | `/<new>/settings#profile` | `/<new>/settings/profile` |
| Avatar menu "Account" | `/<me>/settings` | unchanged; redirects to Profile |

The `/account/*` redirects lose the `fragment` argument of `toMe` (no caller needs it any more). The emails'
`/account/notifications` thus lands on `/alice/settings/notifications` in one step, not via the anchor
redirect.

The OIDC `returnTo` is checked by the api's `safeReturnTo` (`backend/internal/identity/oidc.go`), which
accepts any local path starting with a single `/`; `/ada/settings/security` is such a path, so nothing
changes in the backend.

The anchor redirect of Decision 2 also covers addresses we do not control: a user's bookmark of
`/ada/settings#tokens`, a link pasted into a chat, an OIDC round trip started before this change shipped.

### 6. Headings: `h1` the user, `h2` the shown section

The page's own `<h2>Settings</h2>` goes. The profile tab "Settings" (current, `aria-current="page"`) and
the browser's location already say where the user is; a second title under the tabs read as the page having
two names. What remains:

```
h1  Ada Lovelace                     (profile header)
nav "Profile"   … Settings (current)
nav "Settings"  … Tokens (current)
h2  Your new token                   (only right after creating one)
h2  Tokens
```

The shown tab's panel carries the section heading(s), as `kt-section` already renders them as `h2`. The
Security tab is the one panel with more than one: `h2` Email, `h2` Password, `h2` Linked sign-in methods.

*Rejected: a visually hidden `h2` per tab ("Security") with the cards below demoted to `h3`.* It would
announce "Security" right after the current tab "Security" in the nav, and for the four tabs whose card
heading equals the tab name it would read the name twice. The owner asked for the panel to carry the
section heading, which it does.

### 7. Tests

- ui-check (`settings.spec.ts`): the tab row lists the five tabs (six for an admin with an admin URL) and
  has no "Settings" heading; the empty-child guard maps each anchor, none and a nonsense anchor; the
  Administration `canMatch`; a handle change navigates to `['/', 'alicia', 'settings', 'profile']`; the OIDC
  link's `returnTo` is `%2Falice%2Fsettings%2Fsecurity`. Overview and inbox specs that assert the old
  anchor links follow.
- e2e: profile-hub's "#tokens in view" becomes "lands on the Tokens tab" (`/u/settings#tokens` →
  `/u/settings/tokens`, Tokens current, other sections absent); the `/account/notifications` redirect
  expects `/u/settings/notifications`; the avatar menu "Account" expects `/u/settings/profile`; the
  Administration tests look for the tab and its panel instead of `section#administration`; the phone test
  checks that the settings row scrolls inside itself and the page does not scroll sideways, instead of
  five stacked sections; the specs that open `settings#profile` / `#notifications` open the tab address.
- Screenshots of the Tokens tab at 1440 and 390 px in `e2e/screenshots/`.

## Risks / Trade-offs

- **One more click to reach another section** than scrolling did. Accepted by the owner: the tabs show
  where you are, and each tab is short.
- **External links to `…/settings#tokens`** rely on the guard forever. It is three lines; the same kind of
  permanent redirect as `/account/*` (profile-hub Decision 8).
- **A token's one-time value** is now lost when switching tabs (the component is destroyed). That is what
  the spec already demands on "leaving the page"; the spec text now says "leaving the tab".
