## Why

The foundation proposal promises operators "a separate, small Angular app on its own host
(admin.&lt;domain&gt;) using the same api; admin endpoints check the role". The pieces exist: F2
`identity` specified admin endpoints for users, approvals, invitations, roles and disabling; L1
`git-hosting` lets admins create repositories; L4 `kata-search` has a reindex endpoint; L5
`workspaces` lists personas and agent definitions; F5 `web-app` created the Angular workspace with an
empty `admin` application and the dev stack routes `https://admin.<domain>` to it. Today an operator
still approves a pending OIDC user with `curl`.

Two gaps stand between those pieces and a usable admin interface:

1. **The session does not reach the admin host.** The identity spec makes the session cookie
   host-only: a browser that signed in at `www.katalog.acmealias.org` sends `katalog_session` only to
   `www.…`, never to `admin.…`. The identity design deferred a `KATALOG_COOKIE_DOMAIN` for exactly
   this. And after signing in, the api only returns to local paths on `www`, so a sign-in started
   from the admin app cannot come back to it.
2. **Some admin reads do not exist yet.** There is no way to search users or read one user, read
   or change instance settings at runtime, see the configured OIDC providers' non-secret settings, or
   list repositories (needed for the clone URLs of personas and agent definitions).

## What Changes

- **Session across both hosts** (backend, identity): new optional `KATALOG_COOKIE_DOMAIN` (e.g.
  `katalog.acmealias.org`). When set, the session cookie is issued with that `Domain`, so
  `www.` and `admin.` both receive it; clearing removes both the domain and a stale host-only
  cookie, and a request carrying both is authenticated by whichever is valid. Unset, nothing
  changes. Cross-origin protection stays as it is: the admin app calls the api on its own origin
  (`admin.<domain>/api`, already routed by Traefik), which is same-origin.
- **Sign-in round trip** (backend, identity): new optional `KATALOG_ADMIN_URL` (e.g.
  `https://admin.katalog.acmealias.org`, requires the cookie domain to cover it). The post-sign-in
  destination may then also be a URL on that exact origin, besides local paths. The admin app sends
  signed-out visitors to `https://www.<domain>/signin?returnTo=https://admin.<domain>/users`, and
  the web app's sign-in page honours it through the same rule.
- **Public instance information** gains `urls: {public, admin}` so each app can link to the other.
- **New admin endpoints** (all admin-only and session-only like every `/api/v1/admin/` path):
  - `GET /api/v1/admin/users?q=` — search text over handle, email and display name, combined with
    the existing `status` filter and paging;
  - `GET /api/v1/admin/users/{id}` — one user;
  - `GET /api/v1/admin/oidc-providers` — id, name, issuer, client id, provisioning mode, redirect
    URI; never the secret;
  - `GET` and `PATCH /api/v1/admin/instance` — read all instance settings, change name, password
    sign-in, self-signup, legal links and the default profile visibility, refusing changes that would
    break the self-signup rule or lock every admin out;
  - `GET /api/v1/admin/repositories?kind=&owner=&q=` — repositories with clone URLs, excluding
    workspaces (which stay invisible to admins).
- **The `admin` application** at `https://admin.<domain>`: admin-only guard, users (search, status
  filter), pending approvals (approve, reject), user detail (role, disable/enable, approve/reject),
  invite user, instance settings with the search reindex button, OIDC providers (read-only),
  personas and agent definitions (list with clone URLs, create a platform repository), repositories
  (read-only list).
- **The web app** shows admins an "Admin" link to the admin URL.
- **Dev stack**: the api gets `KATALOG_COOKIE_DOMAIN=${BASE_DOMAIN}` and
  `KATALOG_ADMIN_URL=https://admin.${BASE_DOMAIN}`.

## Capabilities

### New Capabilities

- `admin-app`: the admin browser application: access rule, pages and what each does, the
  cross-host sign-in round trip, and the link from the public app.

### Modified Capabilities

- `identity`: "Browser sessions" (cookie may be scoped to a configured domain; stale host-only
  cookies), "OIDC sign-in" (the admin URL's origin is a valid destination), "Roles and
  administration" (user search, user detail, OIDC provider overview).
- `platform`: "Instance settings" (admins read and change settings at runtime with two guard
  rules; the public information carries the public and admin URLs).
- `git-hosting`: adds "Admin repository listing".

## Impact

- Backend: `backend/internal/config/config.go` (+ test), `backend/internal/identity/{service,session,oidc,admin,routes}.go`
  and new `admin_instance.go`, `admin_oidc.go` (+ tests), `backend/internal/instance/instance.go`
  (+ test), `backend/internal/repos/{admin,routes}.go` (+ test), `backend/cmd/api/main.go`.
- Frontend: `frontend/projects/admin/**` (the application), `frontend/projects/shared/src/`
  (`models.ts`, `return-to.ts`), `frontend/projects/www/src/app/shell/` (admin link) and the www
  sign-in page's `returnTo` call.
- Development: `development/docker-compose.yml` (two api variables), `docs/development.md`.
- No migration, no new dependency, no new service, no secret.
- Security: with a cookie domain, every host under it receives the session cookie. Operators must not
  serve untrusted content on sibling subdomains (design.md, Decision 1). In the dev stack the siblings
  are Mailpit and Dex, both local.
