## Why

The development stack is served at `https://www.katalog.acmealias.org` (the public site) and
`https://admin.katalog.acmealias.org` (the admin app), behind Traefik, the reverse proxy in
`development/docker-compose.yml` that terminates HTTPS on port 443 and routes each request to a
container by its host name and path. `katalog.acmealias.org` is a real DNS name whose records answer
`127.0.0.1`, so it only works on the owner's machine, but to a browser it looks like any public site.

The owner decided on 2026-11-28 that automated browser sessions (the Playwright end-to-end suite added
next to this change, and agents driving a browser) must run on `*.localhost` hosts only.
`*.localhost` is a name space reserved by RFC 6761: Chromium resolves every `something.localhost` to
`127.0.0.1` without asking DNS, so it can never point anywhere but the developer's own machine. That
is a hard guarantee that an automated sign-in with generated test passwords never reaches a real
site, whatever DNS says.

Two things stand in the way of simply opening `https://www.katalog.localhost`:

1. **Traefik does not route it.** Every router rule names `www.${BASE_DOMAIN}` or
   `admin.${BASE_DOMAIN}` (`BASE_DOMAIN=katalog.acmealias.org` in `development/.env`), so a request
   for `www.katalog.localhost` matches nothing and answers 404.
2. **The browser would drop the session cookie.** The api sets the session cookie `katalog_session`
   with `Domain=katalog.acmealias.org` (`KATALOG_COOKIE_DOMAIN`), so that one sign-in on www also
   counts on admin. A *domain cookie* is a cookie whose `Domain` attribute names a parent domain; the
   browser then sends it to that domain and every subdomain. But a browser only accepts a domain
   cookie from a host inside that domain: a sign-in answered on `www.katalog.localhost` with
   `Set-Cookie: katalog_session=…; Domain=katalog.acmealias.org` is silently rejected, and the user
   appears signed out right after signing in.

## What Changes

- **Traefik routes `www.katalog.localhost` and `admin.katalog.localhost`** exactly like their
  `katalog.acmealias.org` twins: `/api`, `/mcp`, `/git/`, the OAuth paths, `/install.sh` and
  `/downloads/`, the short links `/k/…`, and everything else to the www or admin Angular dev server.
  The routers keep `tls=true`; for `*.localhost` Traefik has no matching certificate and serves its
  default one, which the browser flags as untrusted. Playwright is told to ignore that
  (`ignoreHTTPSErrors`). The Angular dev servers accept the two extra host names (`--allowed-hosts`).
- **One new api setting, `KATALOG_EXTRA_ORIGINS`**: a comma separated list of further origins the site
  is served on. An *origin* is scheme, host and port, nothing else: `https://www.katalog.localhost`.
  In the dev stack it is
  `KATALOG_EXTRA_ORIGINS=https://www.katalog.localhost,https://admin.katalog.localhost`, set on the
  `api` service only (the only service that reads it).
- **The session cookie follows the request's host.** When the request's host is the cookie domain or a
  subdomain of it, the cookie carries `Domain=<cookie domain>` as before; otherwise it is *host-only*
  (no `Domain` attribute: the browser sends it back only to the exact host that set it). A sign-in on
  `www.katalog.localhost` therefore gets a cookie the browser keeps, and a sign-in on
  `www.katalog.acmealias.org` behaves exactly as today.
- **Sign-in may return to an extra origin.** The post-login destination (`returnTo`) of the OIDC flow
  accepts absolute URLs on the admin URL (as today) and on each extra origin, with the same exact
  scheme/host/port comparison.
- **`KATALOG_PUBLIC_URL` stays canonical.** Links in emails (verification, password reset, approval),
  clone URLs, short URLs, the OAuth issuer and the MCP resource keep using
  `https://www.katalog.acmealias.org`. A test that follows a verification email rewrites the link's
  origin to the one it runs on.

What is deliberately *not* changed:

- No cross-host session on `*.katalog.localhost`: because the cookie there is host-only, a sign-in on
  `www.katalog.localhost` does not sign the browser in on `admin.katalog.localhost`, and the admin
  app's own sign-in redirect still points at the canonical public URL. The admin host is routed so the
  admin app can be loaded, not so it can be used signed in. Nothing in the e2e suite needs that today.
- Cross-origin protection is unchanged: a request from `https://www.katalog.localhost` to its own
  `/api` is same-origin, so Go's `http.CrossOriginProtection` lets it through without a list of
  trusted origins.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `identity`: requirement "Browser sessions" (cookie domain only for hosts within it) and requirement
  "OIDC sign-in" (destinations on extra origins).

## Impact

- `backend/internal/config`: `API.ExtraOrigins` from `KATALOG_EXTRA_ORIGINS`, validated at start.
- `backend/internal/identity`: `Config.ExtraOrigins`; the cookie's `Domain` decided per request;
  `safeReturnTo` takes a list of allowed origins.
- `backend/cmd/api/main.go`: passes the setting through and logs it.
- `development/docker-compose.yml`: router rules, Angular `--allowed-hosts`, the api's environment.
- `docs/development.md`: how to reach the stack on `katalog.localhost`.
- No migration, no frontend change, no change for production unless the operator sets the variable.
