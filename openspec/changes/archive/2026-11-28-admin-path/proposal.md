## Why

The owner asked on 2026-11-28: "I need a way in the admin backend (`/admin` on the same host, link from
the avatar menu for admins) to see users."

Today the admin application (the second Angular app, `frontend/projects/admin`) lives on a host of
its own: `https://admin.katalog.acmealias.org` locally, plus `https://admin.katalog.localhost` for browser
automation. That has three costs:

- **It needs a shared cookie.** A browser only sends a cookie to the host that set it, unless the
  cookie carries a `Domain` attribute. So signing in on `www.` and then opening `admin.` only works
  because the api sets `KATALOG_COOKIE_DOMAIN=katalog.acmealias.org`, which makes the session cookie go to
  *every* subdomain (`mail.`, `dex.`, anything added later). In production that is a trust decision
  about every sibling host.
- **It needs a second "allowed return address".** After signing in, the browser is sent back to
  where it came from (`returnTo`). To stop open redirects, only local paths are accepted, plus the
  one absolute origin named by `KATALOG_ADMIN_URL`. Two settings that must agree, validated at
  startup (`backend/internal/config/config.go`, `adminHosts`).
- **It cannot be used signed in on `*.katalog.localhost`.** The automation hosts are outside the
  cookie domain, so the cookie there is host-only (it goes to `www.katalog.localhost` only) and the
  admin app on `admin.katalog.localhost` is always signed out. The e2e suite has never been able to
  open the admin app as a signed-in admin.

Serving the admin app at the path `/admin` of the public host makes all three go away: the
ordinary host-only session cookie reaches it, the return address after sign-in is a local path
(`/admin/approvals`), and `https://www.katalog.localhost/admin` works signed in.

The owner also wants admins to reach it from the avatar menu, and the users page to be a useful
overview.

## What Changes

- **The admin app moves to `/admin` of the public site.** `https://www.katalog.acmealias.org/admin/users`
  instead of `https://admin.katalog.acmealias.org/users`. The Angular build gets `baseHref: "/admin/"`, so
  every router path (`/users`, `/approvals`, …) is below it, and the dev server serves it there.
- **The former admin host redirects.** `https://admin.katalog.acmealias.org/approvals?x=1` answers 302 to
  `https://www.katalog.acmealias.org/admin/approvals?x=1` (Traefik in the dev stack; production does the
  same, see design.md Decision 2). Bookmarks keep working.
- **`KATALOG_ADMIN_URL` goes.** The api no longer reads it (a warning is logged if it is still set);
  `urls.admin` in `GET /api/v1/instance` is always `<public URL>/admin`. The "admin app not configured"
  page goes with it, since there is nothing left to configure.
- **`KATALOG_COOKIE_DOMAIN` stays as an option** but the dev stack no longer sets it.
- **Sign-in from the admin app is a local round trip.** Signed out at `/admin/approvals`, the browser
  goes to `/signin?returnTo=%2Fadmin%2Fapprovals` and comes back to `/admin/approvals`. The api and the
  www sign-in page accept local paths and the extra origins only.
- **An "Admin" entry in the avatar menu, for admins only**, after Account and before the theme
  choice, linking to `/admin`. The settings tab Administration stays and links to `/admin` too.
- **The users page shows more per user** and filters by role: handle with display name, email with a
  verified/not-verified mark, role, status, number of katas, number of attempts, last seen, joined.
  The admin users api returns `katas`, `attempts` and `lastSeenAt` and accepts `role=admin|user`.
- **Dev stack:** Traefik routes `/admin` and `/admin/…` on `www.<BASE_DOMAIN>` and
  `www.katalog.localhost` to the `admin-ui` dev server; hot reload works over the same path. The api
  router drops the admin hosts.
- **e2e:** a new spec signs in a suite-created admin on `https://www.katalog.localhost`, opens the
  avatar menu, follows Admin and finds a freshly invited user in the list; a normal user sees no Admin
  entry and gets the "Not an admin" page at `/admin`.

Not in this change: user deletion, sorting the user list by column, an audit log, moving the
production deployment (`deployment/`, owned by a parallel change; the needed steps are listed in
design.md Decision 2).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `admin-app`: served at `/admin`; sign-in round trip by local path; no not-configured page; richer
  user list with a role filter; Admin entry in the public app's user menu.
- `web-app`: the user menu offers Admin to admins.
- `identity`: sign-in destinations are local paths or extra origins (no admin URL); the admin user
  list carries counts and last-seen and filters by role; the cookie-domain scenario no longer names an
  admin host.
- `platform`: `urls.admin` is always `<public URL>/admin`.
- `live-events`: the "admin host" scenario goes (the admin app is on the public host).

## Impact

- Backend: `internal/config` (drop `KATALOG_ADMIN_URL`), `internal/identity` (`oidc.go` return
  destinations, `admin.go` list fields and role filter), `internal/instance` (`urls.admin`),
  `cmd/api/main.go`.
- Frontend: `angular.json` (admin `baseHref`), admin guard/routes/shell/users page, www user menu,
  settings Administration tab, sign-in page, shared `safeReturnTo` and models.
- Dev stack: `development/docker-compose.yml` (routers, api env), `development/dev status`.
- e2e: `e2e/tests/admin.spec.ts` (new), `e2e/tests/top-bar.spec.ts` (Administration tab link).
- Production (`deployment/`, not edited here): route `/admin` to the admin build, redirect the old
  host, stop setting `KATALOG_ADMIN_URL`/`KATALOG_COOKIE_DOMAIN` for the admin's sake.
- `docs/development.md` still describes the admin host; it is the owner's file to update.
