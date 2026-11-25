## Context

F5 `web-app` built `frontend/` with the public app `www` and an empty `admin` application, plus the
shared code in `frontend/projects/shared/src/` (`ApiClient`, `ApiError`, `Session`, `InstanceInfo`,
`safeReturnTo`, the stylesheet tokens). The dev stack serves `admin` with `ng serve admin` on port
4401 behind Traefik at `https://admin.<domain>`, and routes `admin.<domain>/api` to the api
(`development/docker-compose.yml`, router `katalog-api`). This change fills the admin app and closes
the backend gaps it needs.

### Terms used below

- **Host-only cookie**: a cookie set without a `Domain` attribute. The browser returns it only to
  the exact host that set it. `katalog_session` is host-only today
  (`backend/internal/identity/session.go`, `setSessionCookie`), so a browser signed in at
  `www.katalog.acmealias.org` sends nothing to `admin.katalog.acmealias.org`.
- **Domain cookie**: a cookie set with `Domain=katalog.acmealias.org`. The browser returns it to that
  host and every subdomain (`www.`, `admin.`, `mail.`, …).
- **Same-site vs same-origin**: an *origin* is scheme + host + port (`https://admin.katalog.acmealias.org`).
  A *site* is the registrable domain (`katalog.acmealias.org`'s site is `acmealias.org`, the part a
  registrar sells). `www.` and `admin.` are different origins but the same site. `SameSite=Lax` is
  about sites, so it does not stop the cookie between `www.` and `admin.`; it still stops it on
  requests started by other sites.
- **Cross-origin protection**: Go's `http.CrossOriginProtection`, wrapped by `identity.CrossOrigin`.
  It refuses unsafe methods (POST, PATCH, DELETE…) whose `Sec-Fetch-Site` header is anything other
  than `same-origin` or `none`, or, without that header, whose `Origin` host differs from the
  request's `Host`.
- **Safe return destination** (`safeReturnTo` in `backend/internal/identity/oidc.go`, mirrored in
  the web app's `projects/shared/src/return-to.ts`): where the browser may be sent after sign-in.
  Today: a local path (`/katas`), never `//evil.example/` or `https://evil.example/`. This prevents
  an *open redirect*, where a link on our domain sends people to a phishing page after a genuine
  sign-in.

### Current admin api (identity spec "Roles and administration", git-hosting, kata-search)

| Endpoint | Exists | Used by page |
|---|---|---|
| `GET /api/v1/admin/users?status=&after=&limit=` | yes | users, approvals, nav badge |
| `POST /api/v1/admin/users` `{handle, email, role}` | yes | invite |
| `PATCH /api/v1/admin/users/{id}` `{role?, status?}` | yes | user detail |
| `POST /api/v1/admin/users/{id}/approve`, `/reject` | yes | approvals, user detail |
| `POST /api/v1/admin/repositories` `{owner, name, kind, visibility}` | yes (L1) | personas, agents |
| `POST /api/v1/admin/search/reindex` | yes (L4) | settings |
| `GET /api/v1/personas`, `GET /api/v1/agents` | yes (L5) | personas, agents |
| `GET /api/v1/admin/users?q=` | **no** | users search |
| `GET /api/v1/admin/users/{id}` | **no** | user detail (deep link, reload) |
| `GET /api/v1/admin/oidc-providers` | **no** | OIDC providers |
| `GET/PATCH /api/v1/admin/instance` | **no** | settings |
| `GET /api/v1/admin/repositories` | **no** | personas, agents (clone URLs), repositories |

The missing rows belong to archived capabilities (identity, platform, git-hosting) whose changes
are closed, so this change carries them, as small backend groups with their own tests.

## Goals / Non-Goals

**Goals:**

- An admin signed in on `www` is signed in on `admin` too, and an admin who opens `admin` signed out
  comes back to the page they asked for after signing in.
- Every page the foundation proposal lists for the admin interface that has an api, plus the
  missing reads above.
- No weakening of cross-origin or open-redirect protection.

**Non-Goals:**

- Reports, takedowns, hiding katas (no spec or api exists; kata-library "Integration tasks" lists a
  report flow for later).
- Editing OIDC providers (configured only through the environment, with secrets; identity spec
  "OIDC providers"). The page is read-only and says so.
- Viewing workspaces (private to their owner, admins included; workspaces spec).
- Editing persona or agent content in the browser: they are git repositories; the page gives the
  clone URL and the push is the edit.
- Audit log of admin actions.

## Worked example: Ops approves Carol

The dev stack runs with `KATALOG_COOKIE_DOMAIN=katalog.acmealias.org` and
`KATALOG_ADMIN_URL=https://admin.katalog.acmealias.org`. Dex provisions with `approval`.

1. Carol signs in with Dex at `www.`. The api creates her as pending and redirects to
   `https://www.katalog.acmealias.org/signin?error=account_pending`.
2. Ops opens `https://admin.katalog.acmealias.org/approvals`. The admin app loads
   `GET /api/v1/instance` (`urls.public` = `https://www.katalog.acmealias.org`, `urls.admin` =
   `https://admin.katalog.acmealias.org`) and `GET /api/v1/me` → 401. The guard sends the browser to
   `https://www.katalog.acmealias.org/signin?returnTo=https%3A%2F%2Fadmin.katalog.acmealias.org%2Fapprovals`.
3. Ops presses "Sign in with Dex (dev)": a link to
   `/api/v1/auth/oidc/dex/start?returnTo=https%3A%2F%2Fadmin.katalog.acmealias.org%2Fapprovals`. The
   api keeps that destination because its origin is exactly the admin URL. After Dex, the callback
   creates the session and answers with
   `Set-Cookie: katalog_session=…; Domain=katalog.acmealias.org; Path=/; HttpOnly; Secure; SameSite=Lax`
   and `Location: https://admin.katalog.acmealias.org/approvals`.
4. The admin app loads again; `GET https://admin.katalog.acmealias.org/api/v1/me` now carries the
   cookie and returns Ops with `role: admin`. `GET /api/v1/admin/users?status=pending` lists Carol.
5. Ops presses "Approve". The browser posts `/api/v1/admin/users/0193…/approve` to
   `admin.katalog.acmealias.org` with `Sec-Fetch-Site: same-origin`; cross-origin protection lets it
   through; the user becomes active and gets the approval email.

Had Ops used a password instead: the www sign-in page posts `/api/v1/auth/login`, receives the same
domain cookie, checks `returnTo` against `urls.admin` with the same rule, and loads the admin URL.

## Decisions

### 1. `KATALOG_COOKIE_DOMAIN`: one session for both hosts

**Decision.** Optional configuration `KATALOG_COOKIE_DOMAIN` (api only). When set:

- `setSessionCookie` adds `Domain: <cookie domain>`.
- `clearSessionCookie` writes two deletions: one with the domain, one host-only, so a cookie left
  from before the setting (or from an instance run without it) is removed too.
- `Authenticate` looks at every `katalog_session` cookie of the request (`r.CookiesNamed`, Go
  1.23+), not only the first, and uses the first one that names a live session. A browser holding an
  old host-only cookie and a new domain cookie sends both, in an order the server cannot rely on.
  Stale values are cleared as today.
- The OIDC flow cookie `katalog_oidc` stays host-only on the public host: the flow always starts
  and ends there.

Validation at startup (errors name the variable, platform spec "Validated configuration"):

| Value | Result |
|---|---|
| unset | host-only cookie, as today |
| `katalog.acmealias.org` with public URL `https://www.katalog.acmealias.org` | accepted |
| `.katalog.acmealias.org` | accepted, stored without the leading dot |
| `example.org` with public URL `https://www.katalog.acmealias.org` | error naming `KATALOG_COOKIE_DOMAIN` (the public host must equal it or end with `.` + it) |
| `localhost`, `org` (no dot), `https://x.org`, `x.org:443` | error naming `KATALOG_COOKIE_DOMAIN` |

**Why this and not something else:**

- **Rejected: a separate admin session via a token handoff** (www mints a one-time code, admin
  exchanges it for its own host-only cookie). Safer scoping, but a new flow with its own endpoint,
  storage, expiry and tests, for one operator screen.
- **Rejected: serving the admin app under `www.<domain>/admin/`.** One origin, no cookie change.
  But the foundation proposal chose a separate host, the dev stack and Traefik routes already do it,
  and a separate origin means a script injected into the public app cannot read admin pages
  (the same-origin policy separates them), which is worth keeping.
- **Rejected: trusting `www.` in the admin host's cross-origin protection (or vice versa).** Not
  needed: each app calls `/api` on its own origin, so every request is same-origin. Trusting
  sibling origins would let a page on one host post to the other with the shared cookie, which is
  exactly what the protection exists to stop. The test suite pins this: a POST to an admin endpoint
  with `Sec-Fetch-Site: same-site` is still refused with `cross_origin`.

**Trade-off.** A domain cookie goes to *every* subdomain. On the dev stack that is `mail.` (Mailpit)
and `dex.`, both local and ours. In production, an operator who also hosts untrusted content on a
sibling (`blog.katalog.example` run by a third party) would hand it the session cookie. The cookie
is `HttpOnly`, so scripts there cannot read it, but that server could log it. `docs/development.md`
and the config comment say: set the cookie domain only when every sibling host is trusted;
otherwise leave it unset and the admin app is unavailable across hosts.

### 2. `KATALOG_ADMIN_URL`: the second safe return origin

**Decision.** Optional `KATALOG_ADMIN_URL` (api only): an `http`/`https` URL with no path other
than `/`, no query, no fragment; same scheme as the public URL; its host covered by
`KATALOG_COOKIE_DOMAIN`, which must therefore be set. Each violation fails startup naming
`KATALOG_ADMIN_URL` (or `KATALOG_COOKIE_DOMAIN` when that is the missing piece). Stored without a
trailing slash.

- `safeReturnTo(s)` keeps its rules for local paths and additionally accepts an absolute URL whose
  scheme and host (with port) equal the admin URL's, with any path and query; the userinfo part
  (`https://user@admin…`) is refused. Everything else still becomes `/`.
- The OIDC callback redirects to `PublicURL + path` for a local path (as today) and to the URL
  itself for an admin-origin URL. Today line 224 of `oidc.go` always prefixes `PublicURL`; that
  becomes a small branch.
- The web app's `safeReturnTo` (shared `return-to.ts`) gains the same rule, taking the admin URL
  from `InstanceInfo` (`urls.admin`). The www sign-in page passes it. The web-app spec already says
  "safe destination under the rule the api applies to OIDC sign-in", so the www requirement does not
  change wording, only the rule it points to does.

Test table (shared by the Go and the TypeScript tests, admin URL `https://admin.katalog.acmealias.org`):

| `returnTo` | Result |
|---|---|
| `/katas` | `/katas` |
| `https://admin.katalog.acmealias.org/users?status=pending` | kept |
| `https://admin.katalog.acmealias.org` | kept |
| `https://admin.katalog.acmealias.org.evil.example/` | `/` |
| `http://admin.katalog.acmealias.org/` (scheme differs) | `/` |
| `https://ops@admin.katalog.acmealias.org/` | `/` |
| `https://www.katalog.acmealias.org/katas` (public origin, absolute) | `/` (use the path form) |
| `//admin.katalog.acmealias.org/` | `/` |
| any absolute URL while the admin URL is unset | `/` |

**Rejected:** accepting any URL under the cookie domain (too broad; `mail.` is under it);
deriving the admin host from the public host by replacing `www.` (works for the dev naming only).

### 3. Public instance information: `urls`

`GET /api/v1/instance` adds `"urls": {"public": "https://www.katalog.acmealias.org", "admin":
"https://admin.katalog.acmealias.org"}`, `admin` being `null` when unset. The admin app needs the
public URL to send people to sign in and to link a user's public profile; the www app needs the
admin URL for the return rule and the "Admin" link. Neither is secret: the public URL is the OAuth
issuer and appears in every clone URL; the admin host answers on the internet anyway.

**Rejected:** a separate config endpoint for the frontend, or build-time environment files in
Angular (`environment.ts`): the same build must run on any instance (foundation: "one code base,
profiles as configuration").

### 4. New admin endpoints

All under `/api/v1/admin/`, so they already require an admin (`identity.RequireAdmin`) and refuse
bearer tokens with `session_required` (`sessionOnly` prefix list in `backend/internal/oauth/bearer.go`).

**User search** — `GET /api/v1/admin/users?q=ali&status=active&after=&limit=`. `q` (at most 100
characters, else `400 bad_request`) matches case-insensitively as a substring of handle, email or
display name: `handle ILIKE ? OR email ILIKE ? OR display_name ILIKE ?` with `%`, `_` and `\`
escaped in the input and `ESCAPE '\'`. Combined with `status` by AND; paging by `id` as today.
*ponytail: unindexed `ILIKE` scan over users; fine to tens of thousands of users. Upgrade path:
a `pg_trgm` GIN index on the three columns.*

**User detail** — `GET /api/v1/admin/users/{id}` returns the same item shape as the list
(`adminItem`: id, handle, email, emailVerified, displayName, role, status, providers, hasPassword,
createdAt). Unknown or malformed id → `404 not_found`.

**OIDC providers** — `GET /api/v1/admin/oidc-providers`:

```json
{"providers":[{"id":"dex","name":"Dex (dev)","issuer":"https://dex.katalog.acmealias.org",
  "clientId":"katalog","provisioning":"on",
  "redirectUri":"https://www.katalog.acmealias.org/api/v1/auth/oidc/dex/callback"}]}
```

Never the client secret. `redirectUri` is what the operator registers at the IdP, which is the
single most useful thing on the page. Implemented in a new `backend/internal/identity/admin_oidc.go`
on the `OIDC` type, which already holds the provider configs and `redirectURI(id)`.

**Instance settings** — `GET /api/v1/admin/instance` and `PATCH /api/v1/admin/instance`:

```json
{"name":"Katalog (dev)","passwordAuth":true,"selfSignup":true,
 "legal":{"imprint":"","privacy":""},"profileVisibility":"public"}
```

PATCH takes any subset of these fields (unknown fields rejected by the api conventions) and answers
200 with the full settings after the change. Rules, checked inside one transaction that locks the
settings row (`SELECT … FOR UPDATE`):

| Request | Result |
|---|---|
| `{"name":""}` or a name over 100 characters or with a line break | `400 bad_request` |
| `{"legal":{"imprint":"ftp://x"}}` | `400 bad_request` (empty or an `http`/`https` URL) |
| `{"profileVisibility":"friends"}` | `400 bad_request` |
| `{"selfSignup":true}` while password sign-in is off, or `{"passwordAuth":false}` while self-signup stays on | `400 invalid_settings` (platform rule: self-signup needs password sign-in) |
| `{"passwordAuth":false}` while no active admin has an OIDC identity | `409 last_sign_in_method` |
| `{"passwordAuth":false,"selfSignup":false}` while an active admin has a Dex identity | 200 |

The lock-out rule mirrors "no change shall leave the instance without an active admin": turning off
password sign-in when every admin only has a password would leave nobody able to administer the
instance. It lives in `backend/internal/identity/admin_instance.go` (the identity package can see
users and identities and already imports `instance`; the `instance` package cannot import
`identity` without a cycle). The settings change takes effect on the next request: every reader
calls `instance.Get`, nothing caches it.

**Rejected:** making legal links' or name's validation stricter than this; making the
configuration-seeded values win again after an admin change (the platform spec already says the
stored record wins).

**Repositories** — `GET /api/v1/admin/repositories?kind=persona&owner=katalog&q=&after=&limit=`,
answering `{"repositories":[{id, owner, name, kind, visibility, cloneUrl, createdAt}]}` (the shape
`AdminCreate` already returns), ordered by id, paged like users (`limit` 1–100, default 50). `kind`
one of `kata`, `attempt`, `persona`, `agent`; `kind=workspace` → `400 bad_request`, and workspaces
are never listed. `owner` is a handle or `katalog`; an unknown handle gives an empty list. `q` is a
substring of the name. Lives next to `AdminCreate` in `backend/internal/repos/admin.go`.

### 5. The admin app

**Routes** (`frontend/projects/admin/src/app/app.routes.ts`, all behind `adminGuard` except
`/forbidden`):

| Path | Page | Data |
|---|---|---|
| `/` | redirect to `/users` | – |
| `/users` | users (`?q=&status=`) | admin users |
| `/users/new` | invite user | instance (password sign-in on?) |
| `/users/:id` | user detail | admin user |
| `/approvals` | pending users | admin users `status=pending` |
| `/settings` | instance settings, search reindex | admin instance |
| `/oidc` | OIDC providers | admin oidc-providers |
| `/personas` | personas | personas, admin repositories `kind=persona` |
| `/agents` | agent definitions | agents, admin repositories `kind=agent` |
| `/repositories` | repositories (`?kind=&owner=&q=`) | admin repositories |
| `/forbidden` | signed in but not admin | me |
| `**` | not found | – |

**`adminGuard`** (`projects/admin/src/app/admin-guard.ts`), after the session and instance are
loaded at start:

- `me` is `null` and `urls.admin` is set → `location.assign(urls.public + '/signin?returnTo=' +
  encodeURIComponent(urls.admin + state.url))`, return `false`.
- `me` is `null` and `urls.admin` is `null` → the page "The admin app needs `KATALOG_ADMIN_URL`
  and `KATALOG_COOKIE_DOMAIN` on the api; see the docs." (Without them the session cannot reach this
  host, so a sign-in link would loop.)
- `me.role !== 'admin'` → `/forbidden`: "Signed in as @bob, who is not an admin." with "Sign out"
  and a link to the public site. No admin endpoint is called.
- otherwise → allow.

**Shell**: header "Katalog admin · <instance name>", navigation "Users · Approvals (3) · Settings ·
OIDC · Personas · Agents · Repositories", the signed-in handle, "Public site" (`urls.public`),
"Sign out", the theme choice. The approvals count comes from
`GET /api/v1/admin/users?status=pending&limit=100` at start and after each approve/reject, shown as
"99+" above 99. Same shared tokens and native-element styling as `www` (web-app Decision 3); tables
get a denser layout.

**Users `/users`**:

```
┌─────────────────────────────────────────────────────────────────────────────┐
│ Users                                                    [ Invite user ]    │
│ Search [ali_________]  Status [all ▾]                                       │
│ Handle   Name           Email                 Role   Status   Sign-in  Joined│
│ alice    Alice Example  alice@example.com ✓   user   active   dex, pw  11-24 │
│ alicia   —              —                     user   pending  dex      11-25 │
│                              [ Load more ]                                  │
└─────────────────────────────────────────────────────────────────────────────┘
```

Search and status live in the URL query; typing debounces 300 ms before navigating. Rows link to
`/users/:id`. "Load more" appends the next page (`after` = last id) while a full page came back.

**User detail `/users/:id`**:

```
┌───────────────────────────────────────────────────────────────┐
│ @alice · Alice Example                  Public profile ↗       │
│ alice@example.com (verified) · joined 2026-11-24               │
│ Sign-in methods: password, Dex (dev)                           │
│ Status: active                                                 │
│ Role  [user ▾]  [ Save role ]                                  │
│ [ Disable account ]   Signs the user out everywhere.           │
│ ─ when pending ─  [ Approve ]  [ Reject ]  Reject deletes the  │
│                                           account.             │
└───────────────────────────────────────────────────────────────┘
```

Role → `PATCH {role}`; Disable/Enable → `PATCH {status: "disabled" | "active"}` behind a confirm
dialog; Approve/Reject → the existing endpoints, Reject behind a confirm dialog and then back to
`/approvals`. `last_admin` is shown as "This is the only active admin. Make someone else admin
first."; `not_pending` reloads the user. Editing one's own role is allowed (the api protects the last
admin); the page warns "You will lose access to this app" before demoting oneself.

**Approvals `/approvals`**: the pending users as cards (handle, email, provider, requested at) with
"Approve" and "Reject" (confirm) buttons; empty state "No one is waiting." Hidden link to user detail.

**Invite `/users/new`**: handle, email, role (user/admin). 201 → "Invitation sent to
bob@example.com. The link is valid for 7 days." and the user's detail link. When the instance has
password sign-in off, the page explains that invitations set a password and are therefore
unavailable, and shows no form (the api answers `409 password_auth_disabled` anyway).
`invalid_handle`, `handle_taken`, `bad_request` (email) under their fields.

**Settings `/settings`**:

```
┌────────────────────────────────────────────────────────────────┐
│ Instance                                                       │
│  Name                [Katalog (dev)____________]               │
│  [x] Password sign-in                                          │
│  [x] Self-signup (needs password sign-in)                      │
│  Default profile visibility  [public ▾]                        │
│     Users who did not choose follow this, also after a change. │
│  Imprint URL [__________]   Privacy URL [__________]           │
│  [ Save ]                                                      │
│ Search index                                                   │
│  Rebuild the semantic search index from the published katas.   │
│  [ Rebuild index ]   → "12 katas queued."                      │
└────────────────────────────────────────────────────────────────┘
```

The form sends only changed fields. Unticking password sign-in unticks and disables self-signup in
the form, so `invalid_settings` cannot be produced from the page; `last_sign_in_method` is shown as
"No admin could sign in afterwards: link an OIDC identity to an admin account first." Reindex →
`POST /api/v1/admin/search/reindex`: 202 `{queued}` → "N katas queued."; `409 semantic_search_off`
→ "Semantic search is not configured on this instance."; `503 search_unavailable` → "The vector
database is not reachable."

**OIDC `/oidc`**: a table of the providers (name, id, issuer, client id, provisioning with an
explanation — `off`: only existing users; `on`: new users are created; `approval`: new users wait
on the Approvals page — and the redirect URI with a copy button). A note: "Providers are configured
with `KATALOG_OIDC_*` environment variables; changes need an api restart." Empty: "No providers
configured."

**Personas `/personas`** and **Agents `/agents`** (same component, parameterised by kind):

```
┌───────────────────────────────────────────────────────────────────────┐
│ Personas: teacher personalities offered for workspaces                │
│ Socratic questioner   katalog/socratic-questioner                     │
│   Asks instead of telling …                                           │
│   git clone https://www.…/git/katalog/socratic-questioner.git [Copy]  │
│ strict-mentor         katalog/strict-mentor     ⚠ not indexed yet:    │
│   git clone …                                   push a valid          │
│                                                 persona.yaml to main  │
│ New persona repository  Name [__________]  [ Create ]                 │
│ Then: clone it, add persona.yaml and PERSONA.md, push main.           │
└───────────────────────────────────────────────────────────────────────┘
```

The list joins `GET /api/v1/personas` (indexed personas with title and summary) with
`GET /api/v1/admin/repositories?kind=persona&owner=katalog` (all platform persona repositories with
clone URLs) by name; a repository without an indexed persona is flagged "not indexed yet". Create →
`POST /api/v1/admin/repositories {owner:"katalog", name, kind:"persona", visibility:"signed_in"}`,
then the new row with its clone command. For agents the same with `kind:"agent"`, the note
mentions `agent.yaml`, and the page adds: "Agent definitions write configuration the learner's AI
tool executes. Review every change." (kata-library: agent definitions are platform-only for this
reason.)

**Repositories `/repositories`**: table owner, name, kind, visibility, created, clone URL (copy),
filters kind/owner/name in the URL query, "Load more". A note that workspaces are private and not
listed.

**Link from `www`**: the web app's header shows "Admin" (to `urls.admin`) when `me.role` is
`admin` and `urls.admin` is set.

### 6. Shared code touched

- `models.ts`: `Instance.urls`, `AdminUser`, `AdminInstance`, `OidcProviderInfo`, `Repository`.
- `return-to.ts`: `safeReturnTo(value, adminUrl: string | null)` with Decision 2's table as the
  spec table; the www sign-in page passes `instance.urls.admin`.
- No new shared services: the admin pages use `ApiClient`, `Session`, `InstanceInfo` and the
  www-equivalent small UI pieces. `copy-command`, `error-alert` and `confirm-dialog` move from
  `projects/www/src/app/ui/` to `projects/shared/src/ui/` so both apps use them (a move with
  import updates, no behaviour change).

### 7. Tests

- Go, `config_test.go`: the cookie-domain table of Decision 1; admin URL without cookie domain,
  outside it, with a path, with another scheme → each error names the right variable.
- Go, `session_test.go`: with a cookie domain, sign-in sets `Domain=`; sign-out sends two deletions;
  a request with a stale host-only cookie *and* a valid domain cookie, in either order, is
  authenticated; without a cookie domain, behaviour and headers unchanged.
- Go, `oidc_test.go`: Decision 2's table against `safeReturnTo`; a callback with an admin-URL
  destination redirects to exactly that URL.
- Go, `routes_test.go` (or the cross-origin test): `POST /api/v1/admin/users/{id}/approve` with
  `Sec-Fetch-Site: same-site` → 403 `cross_origin`; with `same-origin` → handled.
- Go, `admin_test.go`: `q` matches handle, email, display name case-insensitively; `%` in `q` is
  literal; `q` + `status`; detail 200 and 404; non-admin 403; bearer token 403 `session_required`.
- Go, `admin_oidc_test.go`: list has id, name, issuer, clientId, provisioning, redirectUri, and the
  JSON contains no secret value.
- Go, `admin_instance_test.go`: each row of the PATCH table; GET shape; a change is visible on
  `GET /api/v1/instance` immediately.
- Go, `instance_test.go`: `urls.public`, `urls.admin` (and `null`).
- Go, `repos/admin_test.go`: filters, workspace never listed, `kind=workspace` 400, paging,
  non-admin 403.
- TypeScript: `return-to.spec.ts` gains the admin table; `admin-guard.spec.ts` (signed out →
  `location.assign` with the encoded admin URL; user → `/forbidden`; admin → allowed; no admin URL
  → configuration page); `settings.spec.ts` (unticking password unticks self-signup; only changed
  fields sent; `last_sign_in_method` message); `user.spec.ts` (`last_admin` message; reject asks
  for confirmation); `personas.spec.ts` (unindexed repository flagged).

### 8. Settled during implementation

- **Configuration page route.** The guard needs somewhere to send a signed-out visitor when
  `urls.admin` is `null`, so the page lives at `/not-configured` (outside the guard, like
  `/forbidden`). All other pages, including the not-found page, sit under one parent route with
  `canActivateChild: [adminGuard]`.
- **Lock-out rule fires on the transition.** `409 last_sign_in_method` is answered when a PATCH turns
  password sign-in from on to off while no active admin has an OIDC identity, matching the platform
  spec's wording ("a change that disables password authentication"). It is not re-checked on
  unrelated edits (renaming an instance whose password sign-in is already off), which would
  otherwise fail for no reason the admin can act on.
- **Admin host compared case-insensitively.** Both the Go and the TypeScript `safeReturnTo` compare
  scheme and host without regard to case (browsers lowercase hosts). A port not in the configured
  admin URL (`https://admin…:443/`) is refused. The TypeScript side is a prefix test on the admin
  origin followed by end, `/` or `?`, not `new URL()`: the browser parser accepts forms such as
  `https:admin…` that Go refuses, and the two must agree.
- **Stale cookie next to a live one is left alone.** When a request carries a stale host-only
  `katalog_session` and a live domain one, `Authenticate` uses the live one and does not send a
  deletion: a `Set-Cookie` deleting the name could also hit the live cookie. The stale one expires
  on its own (see the Risks list).
- **Agent next-step note.** Agent repositories carry `agent.yaml` and a `templates/` folder (see
  `backend/internal/workspaces/defaults/agents/`), so the agents page says "add agent.yaml and
  templates/".
- **Admin error texts are page-local.** `last_admin`, `last_sign_in_method`, `semantic_search_off`
  and `search_unavailable` are worded in the pages that handle them, not in the shared
  `messages.ts`, which stays the public app's vocabulary.

## Risks / Trade-offs

- [Domain cookie reaches every sibling host] → Opt-in, validated, documented (Decision 1); dev
  siblings are local services.
- [An admin URL configured but the cookie domain is wrong for the browser (e.g. a public suffix the
  browser refuses)] → Startup rejects dot-less values; a public-suffix domain like `co.uk` is not
  detected; the docs give the rule.
- [`ILIKE` search without index] → `ponytail:` note with the `pg_trgm` upgrade path.
- [Stale host-only cookies after enabling the domain] → Both are read; sign-out clears both;
  they expire with the session lifetime.
- [Two admins edit settings at once] → Row lock serialises; the later write wins field by field
  (PATCH sends only changed fields).

## Migration Plan

- No schema change. Deploy order irrelevant: without the two new variables the api behaves as
  before and the admin app shows its configuration page.
- Dev stack: `development/docker-compose.yml` sets both variables for the api from `BASE_DOMAIN`.
  Existing browser sessions (host-only) keep working; the next sign-in issues the domain cookie.
- Rollback: unset the variables; new sign-ins get host-only cookies again. A leftover domain cookie
  is still read while its session lives; signing out deletes that session on the server, after which
  the cookie is dead and expires on its own (the host-only clearing cannot remove it, which is
  harmless).

## Open Questions

None blocking. Moderation (reports, hiding katas and personas) needs its own change once the
kata-library report flow is specified.
