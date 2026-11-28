## Context

### Where personal things live today

The web app `www` (`frontend/projects/www/`) routes everything in one flat list,
`frontend/projects/www/src/app/app.routes.ts`. The personal pages are spread over three places:

```
/alice                       ProfilePage (pages/profile/profile.ts)
                             avatar, "@alice" as h1, display name as lede, "Joined 2026-11-28",
                             a plain kt-list of GET /api/v1/katas?owner=alice (no paging)
/account                     AccountPage (pages/account/account.ts): <kt-page heading="Account"> + kt-subnav
  /account/profile             handle, display name, visibility (tagline from profile-tagline)
  /account/security            password, OIDC link/unlink
  /account/tokens              personal access tokens
  /account/applications        connected OAuth applications
  /account/inbox[/<id>]        the notifications inbox (two cards: list and selected notification)
  /account/notifications       per-type inbox/email switches
/workspaces                  WorkspacesPage, WorkspaceNewPage (/workspaces/new), WorkspacePage (/workspaces/<id>)
```

The side navigation (`frontend/projects/www/src/app/shell/nav.ts`) links them from three groups:
Learn (Katas, Dashboard, Attempts), Build (My katas, Workspaces), Account (Profile `/${me.handle}`,
Account `/account`, Admin). The inbox is the envelope icon in the top bar (`app.ts`, link
`/account/inbox`, a bubble gray with 0 or red with the unread count) and an entry of the user menu.

A few terms used below:

- **Link tab**: a tab that is an ordinary link with its own address, drawn by the kit's `kt-subnav`
  (`frontend/projects/shared/src/kit/data/subnav.ts`, "a tab-styled row of router links", marking the
  current one with `aria-current="page"`). The kata page and the account pages use it already. Unlike
  ARIA tabs (`role="tablist"`), switching changes the address, so every tab can be bookmarked.
- **Layout route**: an Angular route with a component and `children`; the component (here: the
  profile header and tabs) stays mounted while only the child changes, so the header does not
  re-render when you switch tabs.
- **Own-only tab**: a tab that exists only on your own profile (Inbox, Attempts, Workspaces, Settings).
- **Handle-free address**: an old address without a handle in it (`/account/tokens`,
  `/workspaces/new`); it redirects to the signed-in user's own `/<handle>/…` address.

### The owner's decision

Owner, 2026-11-28 (shaping proposal `docs/proposals/site-structure/`): "'my profile' and another user's
profile: always the same page, just with different tabs depending on the situation. My profile has
inbox / my katas / attempts / settings → notifications, applications, tokens, security, all on 'my
profile' > settings." Refined the same day: Settings is **one page with stacked sections**, not sub-tabs;
the profile stays at `/<handle>`.

### Relation to other changes

- **`kata-lists`** (lands first) builds `PagedList` (`frontend/projects/www/src/app/lists/paged-list.ts`),
  the rows `kt-kata-row` and `kt-attempt-row`, and the attempts list component at `/katas/attempts`.
  This change reuses all three; that is the whole dependency.
- **`profile-tagline`** (lands first) modifies "Public profile page", "Account pages" (web-app),
  "Public profile" (profiles) and "Account self-service" (identity). This change's MODIFIED blocks of the
  first three are written **on top of** `profile-tagline`'s text (tagline line, tagline field), and
  rename two of them.
- **`notifications`** (archived) wrote "Account inbox", "Notification settings page" and the inbox parts
  of "Application layout"; their text is the base here.
- **`attempt-reminders`** (in flight) links `/attempts?state=open` and `/attempts/<id>`; `kata-lists`
  keeps both working. Nothing here touches it.
- **`top-bar`** (after this) removes the side navigation and rewrites "Application layout" entirely.
  This change only re-points that requirement's links (Decision 9).
- **`global-search`** links user results to `/<handle>`, which exists before and after this change.

## Goals / Non-Goals

**Goals:**
- One profile page per user at `/<handle>`, the same for everyone, with extra tabs for its owner.
- Inbox, attempts, workspaces and every setting reachable from your own profile.
- No old address breaks; emails and CLI output keep working unchanged.
- No way to learn from the web app that a hidden account exists.

**Non-Goals:**
- The top bar, the avatar menu and removing the side navigation (`top-bar`).
- Search (`global-search`).
- Settings sub-tabs (Decision 4, rejected for now).
- Redirecting a renamed handle's old profile address (`/bob` after `bob` became `bobby`): there is no
  handle history table today, and nothing in this change needs one.
- Changes to the admin app (`frontend/projects/admin/`).

## Decisions

### 1. The profile stays at `/<handle>`: why handles can never shadow an app path

The owner asked to check whether `/<handle>` can collide with the app's own first path segments, with
`/u/<handle>` as a fallback. It cannot, for two independent reasons:

1. **Handle syntax** (identity spec, "Users and handles"): 2 to 39 characters, lowercase letters and
   digits with single hyphens between them. So a one-character segment (`/k/…`, the kata short links),
   anything with a dot (`/install.sh`, `/.well-known/…`) and anything with an underscore (`/_kit`) is
   impossible as a handle.
2. **Reserved handles**: `backend/internal/identity/handle.go` rejects a list of words at sign-up,
   invitation and handle change with `invalid_handle`, and OIDC provisioning skips them
   (`oidc.go`: "reserved, e.g. "admin" -> "admin-2"").

Every first segment in use, checked on 2026-11-28:

| Segment | Served by | Why it is no handle |
|---|---|---|
| `signin`, `signup`, `verify-email`, `reset-password`, `katas`, `attempts`, `workspaces`, `dashboard`, `account`, `device`, `legal` | `www` routes | reserved |
| `_kit` | `www` | `_` not allowed |
| `api`, `oauth`, `mcp`, `git`, `downloads` | Traefik (`development/docker-compose.yml`) → api / git server | reserved |
| `k` | Traefik → api short links | one character |
| `install.sh`, `.well-known` | Traefik → api | `.` not allowed |

This change adds **no** new first segment: everything new is below `/<handle>/…`. The second segments
(`katas`, `inbox`, `attempts`, `workspaces`, `settings`) live under a handle and cannot collide with
anything.

To keep it that way, a Go test (`backend/internal/identity/routes_reserved_test.go`) reads the first
segments of `path: '…'` entries in `frontend/projects/www/src/app/app.routes.ts` and of the
`PathPrefix`/`Path` rules in `development/docker-compose.yml`, and fails when one of them passes
`ValidHandle`. Worked example: someone adds `{ path: 'explore', … }` to the routes; `explore` is
reserved, the test passes. Someone adds `{ path: 'learn', … }`; `learn` is a valid handle, the test
fails with "route segment "learn" could be a handle; add it to reserved in handle.go".

*Rejected: `/u/<handle>`.* It is only needed if a collision were possible, and it would break every
existing profile link (`/alice` is linked from kata rows, the kata sidebar's About card, the nav).
*Rejected: reading the reserved list from the frontend at runtime.* The rule is a server rule; a test
across both is enough.

### 2. Route tree: one layout route under `:handle`

```ts
{
  path: ':handle',
  loadComponent: () => import('./pages/profile/profile').then((m) => m.ProfileLayout),
  children: [
    { path: '', pathMatch: 'full', loadComponent: …ProfileOverview },
    { path: 'katas', loadComponent: …ProfileKatas },
    { path: 'inbox', data: { own: true }, canActivate: [authGuard], loadComponent: …InboxPage,
      children: [{ path: '', …InboxNone }, { path: ':id', …InboxDetail }] },
    { path: 'attempts', data: { own: true }, canActivate: [authGuard], loadComponent: …AttemptsPage },  // kata-lists' component
    { path: 'workspaces', data: { own: true }, canActivate: [authGuard], loadComponent: …WorkspacesPage },
    { path: 'workspaces/new', data: { own: true }, canActivate: [authGuard], loadComponent: …WorkspaceNewPage },
    { path: 'workspaces/:id', data: { own: true }, canActivate: [authGuard], loadComponent: …WorkspacePage },
    { path: 'settings', data: { own: true }, canActivate: [authGuard], loadComponent: …SettingsPage },
    { path: '**', loadComponent: …NotFoundMarker },
  ],
},
```

`ProfileLayout` loads the profile (`GET /api/v1/users/{handle}`) and renders the header and the tab row
with a `<router-outlet>`. `authGuard` (already in `@katalog/shared`) sends a signed-out visitor to
`/signin?returnTo=<address>`; it runs before anything is loaded and does not look at the handle, so
`/alice/inbox` and `/nobody/inbox` behave the same when signed out.

### 3. Another user's own-only tab is a missing page, decided before any request

When the active child has `data.own` and the handle is not the signed-in user's (compared after
lowercasing), `ProfileLayout` renders `<kt-not-found-page>` **instead of the whole page**, header
included, and the child is never created, so it requests nothing. Walkthrough:

```
bob opens /alice/inbox        → authGuard: signed in, pass
                              → ProfileLayout: child is own-only, "alice" ≠ "bob"
                              → not-found page; no GET /api/v1/users/alice, no notifications request
bob opens /nobody/inbox       → identical outcome
bob opens /alice              → GET /api/v1/users/alice → header, tabs Overview | Katas
bob opens /carol (hidden)     → GET /api/v1/users/carol → 404 → not-found page
anonymous opens /alice/inbox  → /signin?returnTo=%2Falice%2Finbox
  … signs in as bob           → /alice/inbox → not-found page
```

Skipping the profile request on an own-only tab of another user matters: if the layout loaded the profile
first and then showed "not found" only for the tab, the header of a visible profile would appear and
reveal the account; a hidden one would not, and the difference would leak visibility.

*Rejected: 403 "This is not your inbox".* It confirms that `alice` exists even when her profile is
private. The owner asked for "answers like a missing page".
*Rejected: redirecting `/alice/inbox` to `/bob/inbox`.* Silent, surprising, and still reveals nothing
useful; a wrong link should look wrong.

Admins get no exception: they manage users in the admin app, not by opening someone's inbox.

### 4. Settings: one page, stacked sections, anchors

Owner, refined 2026-11-28: one page `/<handle>/settings`, sections stacked, sub-tabs only later if it gets
too long. The page:

```
Settings                                         ← h2 under the profile header (the h1 stays the name)
Profile · Security · Tokens · Applications · Notifications     ← plain in-page links (#profile …)

Profile                       #profile          handle, display name, tagline, visibility   [Save]
Security                      #security         password; linked providers
Tokens                        #tokens           create, list, delete
Applications                  #applications     connected OAuth clients
Notifications                 #notifications    type × {inbox, email} switches
```

Each existing account page component becomes a section component (`pages/settings/profile-section.ts`
etc.) with its forms and api calls unchanged; only the wrapper changes from a routed child to a
`<section id="tokens" aria-labelledby=…>`. Angular's router scrolls to an anchor when
`withInMemoryScrolling({ anchorScrolling: 'enabled' })` is set, so `/bob/settings#tokens` lands on Tokens.
Because the sections load their data independently, one failing (for example `GET
/api/v1/me/applications`) shows its error in its own section only.

The OIDC "link" button in Security passes `returnTo=/bob/settings#security`. The api's rule for safe
return paths (`safeReturnTo` in `backend/internal/identity/oidc.go`) keeps any local path starting with a
single `/`, fragment included, so the browser comes back to the Security section after the provider.

A handle change in the Profile section answers with the new account; the page then replaces the address
with `/<new>/settings#profile` (`replaceUrl`), because `/<old>/settings` would now be another user's
own-only tab, i.e. a not-found page.

*Rejected for now: sub-tabs* (`/bob/settings/tokens`), which is what the coordinator first suggested and
what `/account/*` does today. The owner prefers one scrolling page while it is short; five sections of
modest length fit. If it grows, sub-tabs can be added later and the anchors redirect to them.
*Rejected: putting the inbox under Settings.* The inbox is something you read daily; settings you visit
rarely. The owner lists it as its own tab.

### 5. Tabs, order and labels

Own profile, left to right: **Overview, Katas, Inbox (3), Attempts, Workspaces, Settings**. Another
user's: **Overview, Katas**.

- Overview and Katas first, so the shared tabs stay in the same place whoever looks.
- Inbox next, labelled with the unread count when non-zero (the count comes from the existing
  `NotificationsService.unread` signal in `shell/notifications.ts`, the same one behind the top bar's
  bubble), because it is the tab with news.
- Settings last, by convention.

This order is settled by recommendation (the owner listed "inbox, attempts, settings, workspaces" without
stating an order). On a phone the row has six tabs; `kt-subnav` already scrolls sideways inside its own
row (`overflow-x: auto`), so the page itself does not scroll horizontally.

### 6. Overview: header, three public numbers, three newest katas

```
(A)  Alice Example
     @alice
     I like trains | Joined Dec 2019
Overview | Katas
─────────────────────────────────────────────
3 katas      41 stars      120 attempts
Newest katas
  [kt-kata-row without owner] Worker pool with channels …
  [kt-kata-row without owner] SQL joins …
  [kt-kata-row without owner] Rust threads …
All katas →  (/alice/katas)
```

The h1 becomes the display name (or `@alice` when empty), the handle a line below it, the tagline line
from `profile-tagline` below that. The numbers are **author** numbers, true for anyone to see: how many
katas she published, how many stars they have, how many attempts learners started at them. Learner
numbers (passed katas, streaks) are not shown: the dashboard spec says "Nothing of the dashboard SHALL
appear on the public profile", and a learner's progress is theirs. The own profile shows the same
Overview; "always the same page".

The numbers come from the api, not from summing rows in the browser, because the Katas tab pages 10 at
a time and a sum over one page would be wrong for prolific authors.

`GET /api/v1/users/alice` before and after:

```json
{ "handle": "alice", "displayName": "Alice Example", "tagline": "I like trains",
  "createdAt": "2019-12-03T09:00:00Z" }

{ "handle": "alice", "displayName": "Alice Example", "tagline": "I like trains",
  "createdAt": "2019-12-03T09:00:00Z",
  "stats": { "katas": 2, "stars": 41, "attemptsStarted": 120 } }
```

counted over her katas that are **published and not private** (drafts and private katas are excluded for
every requester, including `alice` herself, so one answer is right for everyone and nobody learns how
many private katas someone has). One query in `backend/internal/profiles/profiles.go`:

```sql
SELECT count(*), coalesce(sum(k.star_count), 0),
       coalesce(sum((SELECT count(*) FROM attempts a WHERE a.kata_id = k.id)), 0)
FROM katas k JOIN repositories r ON r.id = k.repository_id
WHERE r.owner_id = $1 AND r.visibility <> 'private' AND k.latest_version_id IS NOT NULL
```

(column names illustrative; the implementation uses the predicates the catalogue uses).

*Rejected: showing the learner's passed katas.* Contradicts the dashboard rule above.
*Rejected: counts from the listing.* Wrong beyond one page, and a request per page.

### 7. Katas tab: the rich rows of `kata-lists`, paged by 10

`/alice/katas` uses `PagedList` with the cursor fetcher over `GET /api/v1/katas?owner=alice&limit=10`
and `kt-kata-row` with the owner hidden. On your own profile the api already returns drafts and private
katas (the owner may see them), and the rows mark them, exactly as on `/katas/mine`. `n` in the address
(`/alice/katas?n=20`) restores the loaded count, as on every Katas tab.

*Rejected: dropping the Katas tab on your own profile because `/katas/mine` exists.* The owner wants
the same tabs for everyone; for a reader, "Alice's katas" belongs to Alice's profile.

### 8. Handle-free addresses: permanent redirects

| Old | New (for signed-in `bob`) |
|---|---|
| `/account`, `/account/profile` | `/bob/settings#profile` |
| `/account/security` | `/bob/settings#security` |
| `/account/tokens` | `/bob/settings#tokens` |
| `/account/applications` | `/bob/settings#applications` |
| `/account/notifications` | `/bob/settings#notifications` |
| `/account/inbox`, `/account/inbox/<id>` | `/bob/inbox`, `/bob/inbox/<id>` |
| `/workspaces`, `/workspaces/new`, `/workspaces/<id>` | `/bob/workspaces`, `…/new`, `…/<id>` |

The redirects are Angular routes with `canActivate: [authGuard]` and a `redirectTo` function that reads
`Session.me().handle`, copies the query parameters and sets the fragment. Signed out, `authGuard` sends
the visitor to `/signin?returnTo=/account/tokens` first; after sign-in the browser opens
`/account/tokens`, which then redirects. The old address is never replaced in history (Angular redirects
do not add an entry).

They are **permanent**, not a migration aid, because other code prints them and is better off that way:

- `backend/internal/notifications/sender.go`: every email ends with "Change it: <public URL>/account/notifications".
- `backend/internal/cli/cmd_setup.go`: "Create a workspace at <instance>/workspaces/new".
- An email is read days later; if `bob` renamed himself to `bobby` meanwhile, `/bob/settings` would be a
  not-found page, but `/account/notifications` still lands on `/bobby/settings#notifications`.

So the backend keeps printing the handle-free addresses, and this change does not touch it.

*Rejected: a `/me/…` alias* (`me` is reserved). It would be a third spelling of the same pages next to
`/<handle>/…` and `/account/…`; the old addresses already do the job.
*Rejected: Traefik redirects.* The handle is only known in the browser session.

### 9. Interim navigation until `top-bar`

The side navigation exists until `top-bar` removes it. Between the two changes its entries must lead to
the new homes, so this change modifies "Application layout" only where it names paths and words:

```
Account group: Profile → /bob        Account → /account   becomes   Profile → /bob   Settings → /bob/settings
Build group:   Workspaces → /workspaces                    becomes   Workspaces → /bob/workspaces
User menu:     Profile, Inbox (/account/inbox), Account, Sign out
                                                           becomes   Profile, Inbox (/bob/inbox), Settings, Sign out
Top bar:       inbox icon → /account/inbox                 becomes   → /bob/inbox
```

The requirement text also stops describing an "Inbox entry in the Account group": the code
(`shell/nav.ts`, `app.ts`) has the inbox as the top-bar icon, not as a side-nav entry, and this rewrite
describes that. `top-bar` replaces the whole requirement later.

### 10. Letter case and the kata page persona link

`/Alice` works today because the api matches handles case-insensitively. With own-only tabs compared
against `me.handle`, mixed case would be confusing (`/Bob/inbox` shown to `bob`?). The layout compares
lowercased, and replaces the address with the profile's canonical handle (`replaceUrl`) once the profile
(or, on an own-only tab, the session) is known, the same way the kata page canonicalises a renamed kata.

The kata page's persona hint ("Create a workspace with it", `pages/kata/overview.html`) links
`/workspaces/new?persona=…` today. It links `/<me>/workspaces/new?persona=…` now, since links inside the app
point at canonical addresses; a signed-out visitor sees no hint content anyway (signed-out visitors get
sign-in in place of the version content).

## Risks / Trade-offs

- [Two addresses show the same attempts list (`/katas/attempts`, `/bob/attempts`)] → One component; the
  owner's site map wants both.
- [A handle change breaks links to the old profile] → As today; out of scope. Handle-free addresses are
  used wherever the backend prints links.
- [Six tabs on a phone scroll inside their row] → The page itself does not scroll sideways; the current
  tab is scrolled into view on load (task 4.6).
- [The settings page loads five sections' data at once] → Five small requests in parallel; each section
  fails alone.
- [The reserved-segment test parses TypeScript and YAML with regular expressions] → It only needs
  `path: '…'` and `PathPrefix(`/…`)` literals; a missed form would make the test pass, not fail, so the
  test also asserts it found at least the known segments.

## Migration Plan

No database migration. The api change is one additive field (`stats`). Deploy api and web app together;
an old web app ignores `stats`. Old addresses keep working through the redirects. Rollback is redeploying
the previous images.

## Open Questions

None blocking. Later: settings sub-tabs if the page grows; remembering old handles for redirects.
