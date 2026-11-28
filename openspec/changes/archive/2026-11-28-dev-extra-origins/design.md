## Context

The api decides three things from configuration that a second host name breaks:

| What | Today | Where |
|------|-------|-------|
| Session cookie `Domain` | always `KATALOG_COOKIE_DOMAIN` when set | `backend/internal/identity/session.go`, `setSessionCookie` |
| Where sign-in may send the browser back to | a local path, or the admin URL's origin | `backend/internal/identity/oidc.go`, `safeReturnTo` |
| Which origin may POST to the api | same origin as the request (fetch metadata) | `identity.CrossOrigin`, Go's `http.CrossOriginProtection` |

Only the first two need changes. The third compares the browser's `Origin` / `Sec-Fetch-Site`
headers with the request's own host, so a page on `https://www.katalog.localhost` calling
`https://www.katalog.localhost/api/v1/…` is same-origin with no configuration at all.

## Goals / Non-Goals

**Goals:** the whole www site works signed in on `https://www.katalog.localhost` in Chromium, with no
change to how the canonical host behaves, through one opt-in setting.

**Non-goals:** a shared session between `www.katalog.localhost` and `admin.katalog.localhost`; trusted
certificates for `*.localhost`; links (emails, clone URLs) that follow the host a request came in on.

## Decisions

### Decision 1: the cookie `Domain` is decided per request, by the request's host

Walkthrough with `KATALOG_COOKIE_DOMAIN=katalog.acmealias.org`:

| Request host (`Host` header) | `Set-Cookie` after sign-in |
|------------------------------|----------------------------|
| `www.katalog.acmealias.org` | `katalog_session=…; Domain=katalog.acmealias.org; …` (unchanged) |
| `admin.katalog.acmealias.org` | `katalog_session=…; Domain=katalog.acmealias.org; …` (unchanged) |
| `www.katalog.localhost` | `katalog_session=…; …` (no `Domain`: host-only) |
| `127.0.0.1:8280` (direct to the api container) | host-only |

The rule is "the host is the cookie domain or ends in `.` + cookie domain", with the port stripped and
the host lowercased. `evilkatalog.acmealias.org` does not end in `.katalog.acmealias.org` and gets a
host-only cookie. The same decision is applied when an existing session's expiry slides forward and
the cookie is re-sent (`lookup`).

Clearing the cookie (sign-out, stale cookies) is unchanged: it always sends both a domain-scoped and a
host-only deletion when a cookie domain is configured. On `www.katalog.localhost` the browser ignores
the domain-scoped deletion (wrong domain) and applies the host-only one, which is exactly right.

The decision does **not** depend on `KATALOG_EXTRA_ORIGINS`. Any host outside the cookie domain gets a
host-only cookie, because a domain cookie there would be dropped by every browser anyway.

*Rejected: `Domain=katalog.localhost` for the `.localhost` hosts* (a second cookie domain, so www and
admin on `katalog.localhost` would share a session). It would need a mapping from host to cookie
domain in configuration, browsers treat cookie domains under `localhost` inconsistently, and the owner
asked for host-only. The admin app on `*.localhost` is therefore not usable signed in (proposal, "not
changed").

*Rejected: deriving the cookie domain from the extra origins.* It ties the cookie to a list whose
purpose is redirects, and still needs the host check above for hosts that are in neither.

### Decision 2: one setting, a list of origins, for redirect targets only

`KATALOG_EXTRA_ORIGINS=https://www.katalog.localhost,https://admin.katalog.localhost`. Each entry must
parse as an absolute `http`/`https` URL with a host, no user information, and no path, query or
fragment (a trailing `/` is tolerated); otherwise the api refuses to start, naming the variable, like
every other configuration error. Entries are lowercased and stored without a trailing slash.

`safeReturnTo(s, origins...)` keeps a local path as before, and keeps an absolute URL only when its
`scheme://host[:port]` equals one of the origins, case-insensitively, and it has no user information.
The origins are the admin URL (when configured) followed by the extra origins.

| `returnTo` | Result |
|------------|--------|
| `/katas/mine` | `/katas/mine` |
| `https://www.katalog.localhost/katas/mine` | kept |
| `http://www.katalog.localhost/` (wrong scheme) | `/` |
| `https://www.katalog.localhost.evil.example/` | `/` |
| `https://x@www.katalog.localhost/` | `/` |

The web app's mirror of this rule (`frontend/projects/shared/src/return-to.ts`) is not extended:
the instance info it reads publishes only the canonical public and admin URLs, and publishing the
dev-only list there would leak it to every visitor for no use. On `www.katalog.localhost` the web
app's own sign-in form only ever returns to local paths, which it already accepts.

*Rejected: making `KATALOG_PUBLIC_URL` a list, or deriving the public URL from the request's host.*
Emails, clone URLs, the OAuth issuer and the MCP resource identifier must be one stable value; an
email sent while a test runs on `katalog.localhost` must still be a working link for a person reading
it later. The e2e suite rewrites the origin of the verification link it reads from Mailpit instead.

*Rejected: no setting at all, accept any `returnTo` on the request's own host.* It would work for the
www host but turns the request's `Host` header, which a proxy may forward unchecked, into a source of
trusted redirect targets.

### Decision 3: dev stack wiring

Every Traefik router that names `www.${BASE_DOMAIN}` also matches `www.katalog.localhost`, and every
one naming `admin.${BASE_DOMAIN}` also matches `admin.katalog.localhost`, e.g.

```
katalog-git.rule=(Host(`www.${BASE_DOMAIN}`) || Host(`www.katalog.localhost`)) && PathPrefix(`/git/`)
```

The host names are written out, not derived from `BASE_DOMAIN`: `katalog.localhost` is the same on
every machine. The Angular dev servers get a second `--allowed-hosts`. `KATALOG_EXTRA_ORIGINS` is in
the `api` service's environment only; mcp and git never set cookies or redirect after sign-in.

*Rejected: a separate Traefik entry point or a second compose file.* Both duplicate every router for
the sake of one extra `Host(…)` alternative.

## Risks / Trade-offs

- [Traefik's default certificate on `*.localhost` is self-signed] → browsers warn; Playwright runs
  with `ignoreHTTPSErrors`. Not a risk for the canonical host, whose routers keep the Let's Encrypt
  certificate.
- [An operator sets an extra origin that is not theirs] → it only widens where the browser may be
  sent back to after an OIDC sign-in; the setting is validated and documented as dev/test use.
- [Hosts outside the cookie domain now get a host-only cookie where they previously got a rejected
  domain cookie] → strictly an improvement; no browser accepted the old cookie there.
