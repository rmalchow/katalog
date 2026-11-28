## Context

Katalog has two Angular applications in one workspace (`frontend/angular.json`): `www`, the public
site, and `admin`, the administration pages (users, approvals, personas, agents, repositories,
instance settings, OIDC providers). Until this change `admin` was served on a host of its own:

```
https://www.katalog.acmealias.org/...        → ui dev server (www)       + /api → api
https://admin.katalog.acmealias.org/...      → admin-ui dev server       + /api → api
```

The browser session is a cookie named `katalog_session`. By default a cookie is **host-only**: the
browser sends it back only to the exact host that set it. Signing in happens on `www.` (the sign-in
page is part of `www`), so for `admin.` to see the same session the api had to issue a **domain
cookie** (`Domain=katalog.acmealias.org`, configured by `KATALOG_COOKIE_DOMAIN`), which the browser sends
to every `*.katalog.acmealias.org` host. And because the admin app sends signed-out visitors to
`www./signin?returnTo=https://admin.…/approvals`, the api had to accept that absolute URL as a
post-sign-in destination; it did so for exactly one origin, `KATALOG_ADMIN_URL`, which in turn had to lie
inside the cookie domain (checked at startup by `adminHosts` in `backend/internal/config/config.go`).

For browser automation the same site is also served on `www.katalog.localhost` (an **extra origin**,
`KATALOG_EXTRA_ORIGINS`: Chromium resolves `*.localhost` to 127.0.0.1 without DNS, so Playwright needs no
hosts file). `katalog.localhost` is outside the cookie domain, so the cookie there is host-only, and
`admin.katalog.localhost` was never signed in. The e2e suite could not test the admin app.

The owner asked for the admin app at `/admin` on the same host, linked from the avatar menu for
admins, and for a users overview.

## Goals / Non-Goals

**Goals:**
- Admin app at `https://www.<domain>/admin/…`, working signed in on every origin the site is served on.
- The former admin host keeps working for bookmarks (redirect).
- An "Admin" entry in the www avatar menu, admins only.
- A users list with the columns an admin actually needs, filterable and pageable.
- Dev stack with hot reload at the new path; e2e coverage signed in.

**Non-Goals:**
- Editing `deployment/` (a parallel change owns the production build). Decision 2 lists what it must do.
- Removing `KATALOG_COOKIE_DOMAIN` altogether (it stays an option; see Decision 4).
- Sorting the user list by column, deleting users, an audit trail.

## Decisions

### Decision 1: Serve the admin build below base href `/admin/`

Angular's `baseHref` sets `<base href="/admin/">` in the built `index.html`. Everything relative
resolves below it: the router's paths (`/users` in `app.routes.ts` becomes the address
`/admin/users`), the lazy chunks (`/admin/chunk-XYZ.js`), `favicon.svg`. Absolute paths do not:
`ApiClient` calls `/api/v1/admin/users`, which stays at the site root, exactly where the api is
routed. So the code of the app barely changes; the only places that must think about the prefix are
the ones that leave the app:

| Place | Before | After |
|---|---|---|
| Signed-out redirect (`admin-guard.ts`) | `https://www.…/signin?returnTo=https://admin.…/users` | `/signin?returnTo=%2Fadmin%2Fusers` (prefix from `LocationStrategy.prepareExternalUrl`) |
| "Public site" link in the top bar | `urls.public` (absolute) | `/` |
| "Public profile" in the user menu / user page | `${urls.public}/<handle>` | `/<handle>` |

Using local paths instead of `urls.public` matters on `www.katalog.localhost`: `urls.public` is the
canonical `https://www.katalog.acmealias.org`, so the old absolute links jumped to another origin (and
another, signed-out, cookie jar).

The Angular dev server (`@angular/build:dev-server`, Vite underneath) uses `baseHref` as its serve
path when `servePath` is not given (`vite/index.js`: "servePath === undefined && htmlBaseHref"), so
`ng serve admin` answers at `http://127.0.0.1:4401/admin/` with no extra flag, and its hot-reload
client (`/admin/@vite/client`) connects over the same prefix through Traefik.

Rejected:
- **Strip `/admin` in Traefik and keep `baseHref: "/"`.** The HTML would then reference `/main.js`,
  which on the public host is the *www* app's bundle. Path stripping only works when the app knows its
  own prefix, which is what `baseHref` is.
- **Merge the admin pages into `www` as a lazy route.** One build, one router; but it undoes the
  deliberate split (separate bundle budgets, an admin bundle that ordinary users never download, the
  admin shell with a side navigation), and is far more churn than this request needs.
- **`deployUrl`.** Deprecated in the application builder and only affects asset URLs, not the router.

### Decision 2: The former admin host answers with a redirect

`https://admin.<domain>/<path>?<query>` → `302` → `https://www.<domain>/admin/<path>?<query>`.
Worked example: `https://admin.katalog.acmealias.org/users?status=pending` →
`https://www.katalog.acmealias.org/admin/users?status=pending`. The same for `admin.katalog.localhost`.
In the dev stack this is a Traefik `redirectregex` middleware on a router for the old hosts, served by
`noop@internal`; the api router no longer matches the admin hosts, so `admin.…/api/…` redirects too.

302 (temporary) in the dev stack, so that browsers cache nothing while things may still move.

**What the production deployment must do** (for the `deployment/` change; not edited here):
1. Build the admin app with the production configuration; it now carries `<base href="/admin/">`
   (from `angular.json`), so its files must be served under `/admin/` of the public host, with
   `/admin` and every unknown path below `/admin/` falling back to the admin app's `index.html`
   (client-side routing), e.g. `try_files $uri /admin/index.html` in nginx terms.
2. Route `/admin` and `/admin/…` on the public host to those files, ahead of the www app's catch-all;
   `/api` stays routed to the api for both apps. Do not strip the prefix.
3. If an `admin.` host was ever published, redirect it to `/admin/…` of the public host (keep path and
   query); a permanent 301/308 is fine there once verified. Otherwise publish no admin host.
4. Do not set `KATALOG_ADMIN_URL` (the api ignores it with a warning). `KATALOG_COOKIE_DOMAIN` is no
   longer needed for the admin app; leave it unset unless a sibling host needs the session.

Rejected: **keep serving the app on both** (host and path). Two copies of the same app with
different cookie behaviour is exactly the confusion this change removes.

### Decision 3: `KATALOG_ADMIN_URL` goes; `urls.admin` is derived

With the admin app on the public host, its URL is not configuration any more: it is always
`<KATALOG_PUBLIC_URL>/admin`. The api stops reading `KATALOG_ADMIN_URL` and logs a warning when it is
still set (a stale value must not stop the api from starting during the switch-over). `GET
/api/v1/instance` keeps `urls.admin`, now never `null`:

```json
"urls": { "public": "https://www.katalog.acmealias.org", "admin": "https://www.katalog.acmealias.org/admin" }
```

The frontends do not use it for navigation (they link to the local `/admin`, see Decision 1); it is
there for non-browser clients that want to print the address.

The admin app's "not configured" page (`/not-configured`, shown when `urls.admin` was `null`) is
removed: there is nothing left to configure.

Sign-in destinations (`safeReturnTo`, Go in `backend/internal/identity/oidc.go`, TypeScript twin in
`frontend/projects/shared/src/return-to.ts`) now accept a local path or, in the api, a URL on one of
the extra origins. Before: `/katas`, `https://admin.katalog.acmealias.org/approvals`. After: `/katas`,
`/admin/approvals`; the former admin URL becomes `/`, like any other foreign URL.

Rejected: **keep `urls.admin` nullable and optional** ("admin app not deployed"). The admin build is
part of every deployment; an instance without it is not a configuration we support.

### Decision 4: The dev stack drops `KATALOG_COOKIE_DOMAIN`

Its only reason was the admin host. Without it the dev session cookie is host-only on
`www.katalog.acmealias.org`, which also stops it from reaching `mail.` and `dex.`. The setting itself
stays in the api (and its spec) for a deployment that wants a shared session across sibling hosts.

A browser that still holds an old domain cookie from before the switch keeps working: a request with
several `katalog_session` cookies is authenticated by any live one (identity spec, "Stale host-only
cookie next to a valid one").

### Decision 5: The users list

The admin users api already returned handle, display name, email, `emailVerified`, role, status,
linked providers, `hasPassword` and `createdAt`. Added per entry:

| Field | Meaning | Source |
|---|---|---|
| `katas` | katas the user owns, drafts included | `katas` joined to `repositories` on `owner_id` |
| `attempts` | the user's attempts | `attempts` joined to `repositories` on `owner_id` |
| `lastSeenAt` | latest use of a live session, OAuth grant or access token, or `null` | `max(sessions.updated_at)` of unexpired sessions, `oauth_grants.last_used_at`, `personal_access_tokens.last_used_at`, via `GREATEST` |

All three come from one grouped query per page (at most 100 users), using the existing indexes on
`user_id`/`owner_id`. "Last seen" is approximate by construction: a session's `updated_at` moves only
when its expiry slides (at most hourly, `refreshAfter` in `session.go`), a token's `last_used_at` at
most daily; and once a user's sessions expire (30 days of inactivity by default) and no token was
used, it is `null`, shown as "—". That is the honest meaning: "not seen recently".

And a filter `role=admin|user`, next to the existing `q` and `status`, kept in the page URL like them
(`/admin/users?role=admin`).

The page (`frontend/projects/admin/src/app/pages/users/users.ts`) shows, per row:

```
User              Email                         Role   Status   Katas  Attempts  Last seen    Joined
@alice            alice@example.com  ✓          user   Active       1         2  2 days ago   2026-11-25
alice
@ws-smoke         —                             user   Active       3         0  —            2026-11-25
WS Smoke
```

The handle and display name share one cell (handle above, name muted below) to keep the row to eight
columns at a desktop width beside the side navigation. The verified mark is an icon with the
accessible name "verified" / "not verified". On narrow screens the list's existing behaviour applies:
one column, each cell prefixed by its label ("Katas: 3"). The user detail page gains Katas, Attempts and
Last seen in its properties.

Rejected:
- **A `last_seen_at` column on `users`**, written on every authenticated request (or throttled). More
  accurate and survives session expiry, but adds a write path to every request and a migration for a
  nice-to-have; the derived value answers "is this account in use".
- **Sorting by column.** Paging is keyset by id (`after=<id>`); sorting by other columns needs a
  different cursor. Not asked for.
- **Separate columns for handle and display name.** Nine columns get cramped next to the side
  navigation at 1280 px.

### Decision 6: "Admin" in the avatar menu, after Account

The www user menu becomes: Profile, Account, **Admin** (admins only), the theme choice, Sign out.
Admin sits with the other navigation entries, before the theme group and the sign-out, and after
Account because it is the less frequent destination. It is a plain `href="/admin"`, not a router link:
`/admin` belongs to the other application, so the browser must load it.

The settings tab Administration (from `settings-tabs`) stays, linking to `/admin` and shown to every
admin (no longer conditional on an admin URL). Rejected: removing it now. It is harmless, and
dropping it means rewriting the long settings requirement (its anchor list names `#administration`);
that can be a later clean-up if the owner wants one way only.

Who is an admin: the www app already loads `GET /api/v1/me` into `Session.me()`, whose `role` is
`admin` or `user`; the menu reads it. The admin api checks the role itself, so the menu entry is
convenience, not protection.

### Decision 7: Non-admins at `/admin`

Unchanged behaviour from the admin-app spec, now testable end to end: a signed-in user without the
admin role who opens `/admin/users` is sent to `/admin/forbidden`, which says "Signed in as @bob, who is
not an admin." with a Sign out button, shows no side navigation, and the app makes no
`/api/v1/admin/` request (the guard decides from `Session.me()` before any page loads). Signed out, the
browser goes to `/signin?returnTo=%2Fadmin%2F…` on the same origin.

## Risks / Trade-offs

- **A www route named `admin`** would be shadowed by Traefik's `/admin` router. `admin` is already a
  reserved handle (`backend/internal/identity/handle.go`), so `/<handle>` can never be `/admin`.
- **`/administrator`** must not reach the admin app: the router rule is `Path(/admin) ||
  PathPrefix(/admin/)`, so it stays with www (its not-found page).
- **Existing sessions on the old admin host** end: after the redirect the browser is on `www.`, where
  it has (or gets) its own cookie. Admins sign in once more at most.
- **`docs/development.md`** still describes the admin host and `KATALOG_ADMIN_URL`; it is outside this
  change's edit scope (owner's file) and needs updating by the owner.

## Migration Plan

Dev: `development/dev up` recreates `api` (environment) and `admin-ui` (command, labels). Production:
the four steps in Decision 2, in one deploy; rollback is the previous deploy (the old host routing and
`KATALOG_ADMIN_URL` come back with it).
