All paths are relative to the repository root. Read `design.md` first: it fixes the cookie-domain
rules and their table (Decision 1), the admin-URL return rule and its shared test table (2), the
`urls` field (3), every new endpoint's parameters, JSON and error codes (4), the admin app's routes,
guard and pages with wireframes (5), the shared code it touches (6) and the test list (7). Requires
F5 `web-app` implemented and archived (`frontend/` with `www`, `admin` shell and
`projects/shared`), and L4/L5 for the reindex, personas and agents endpoints. Each group ends green:
`development/dev check` (includes `ui-check`) and `development/dev test` pass. No migration, no new
Go or npm dependency.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 config: KATALOG_COOKIE_DOMAIN, KATALOG_ADMIN_URL (sonnet)
         2 identity: domain cookie, multi-cookie lookup, admin return rule (opus)
         3 identity: admin endpoints (user search/detail, OIDC overview, instance settings) (sonnet)
         4 instance: urls in the public information (sonnet)
         5 repos: admin repository listing (sonnet)
wave 2:  6 wiring, dev stack, docs (sonnet; needs 1–5)
         7 frontend: shared changes, admin shell and guard, www admin link (opus)
wave 3:  8 users, user detail, approvals, invite (sonnet; needs 7)
         9 settings with reindex, OIDC providers (sonnet; needs 7)
        10 personas, agents, repositories (sonnet; needs 7)
wave 4: 11 verification on the stack (sonnet; needs all)
```

## 1. Config: `KATALOG_COOKIE_DOMAIN`, `KATALOG_ADMIN_URL` (sonnet) — `backend/internal/config/config.go`, `config_test.go`

- [x] 1.1 `config.API` gains `CookieDomain string` (lowercased, one leading dot stripped; must contain a dot, no scheme, no port, no slash; the public URL's host equals it or ends with `.`+it) and `AdminURL string` (http/https, no path other than `/`, no query/fragment, same scheme as the public URL, host covered by `CookieDomain`, which must be set; stored without trailing slash); errors name the variable as in design.md Decisions 1–2, collected with the existing loader so several problems are reported at once
- [x] 1.2 A comment on `CookieDomain` stating the sibling-host trust rule (Decision 1 "Trade-off")
- [x] 1.3 `config_test.go`: the cookie-domain table of Decision 1; admin URL without cookie domain (names `KATALOG_COOKIE_DOMAIN`), outside it, with a path, with `http` while the public URL is `https` (each names `KATALOG_ADMIN_URL`); both unset → empty values

## 2. Identity: domain cookie, multi-cookie lookup, admin return rule (opus) — `backend/internal/identity/service.go`, `session.go`, `session_test.go`, `oidc.go`, `oidc_test.go`, `routes_test.go`

- [x] 2.1 `service.go`: `Config` gains `CookieDomain`, `AdminURL`
- [x] 2.2 `session.go`: `setSessionCookie` sets `Domain` when configured; `clearSessionCookie` writes the domain deletion and the host-only deletion; `Authenticate` iterates `r.CookiesNamed(sessionCookie)` and uses the first live session, clearing as today when none is live
- [x] 2.3 `oidc.go`: `safeReturnTo` becomes a method (or takes the admin URL) and also keeps URLs whose scheme and host (with port) equal the admin URL's and which carry no userinfo; the callback redirects to `PublicURL+path` for local paths and to the URL as-is for admin-origin URLs; `katalog_oidc` stays host-only
- [x] 2.4 `session_test.go`: domain attribute present/absent; sign-out emits two deletions with a cookie domain and one without; stale + live cookies in both orders authenticate
- [x] 2.5 `oidc_test.go`: design.md Decision 2 table (copy it as a Go table with a comment naming the TypeScript twin in `frontend/projects/shared/src/return-to.spec.ts`); a callback with an admin-URL destination answers `Location: https://admin…/approvals`
- [x] 2.6 `routes_test.go`: `POST /api/v1/admin/users/{id}/approve` with `Sec-Fetch-Site: same-site` → 403 `cross_origin`; with `same-origin` → reaches the handler

## 3. Identity: admin endpoints (sonnet) — `backend/internal/identity/admin.go`, `admin_test.go`, `admin_oidc.go`, `admin_oidc_test.go`, `admin_instance.go`, `admin_instance_test.go`, `routes.go`

- [x] 3.1 `admin.go` `ListUsers`: `q` (≤ 100 chars) with escaped `ILIKE` over handle, email, display name, AND with `status`, paging unchanged; a `ponytail:` comment on the unindexed scan and the `pg_trgm` upgrade path; new `GetUser` (`GET /api/v1/admin/users/{id}`, malformed or unknown id → 404 `not_found`) returning `adminItem`
- [x] 3.2 `admin_oidc.go`: `(*OIDC) AdminProviders` → `{"providers":[{id,name,issuer,clientId,provisioning,redirectUri}]}` from the configured providers (no discovery call, no secret)
- [x] 3.3 `admin_instance.go`: `GetInstance` and `PatchInstance` per design.md Decision 4 (JSON shape; validation rows; transaction with `FOR UPDATE` on the settings row; `invalid_settings` on the resulting state; `last_sign_in_method` when password sign-in ends up off and no active admin has a row in `oidc_identities`); answers the full settings
- [x] 3.4 `routes.go`: mount `GET /api/v1/admin/users/{id}`, `GET /api/v1/admin/oidc-providers`, `GET` and `PATCH /api/v1/admin/instance` with `RequireAdmin`; `Mount` gains nothing else (the `OIDC` value is already passed)
- [x] 3.5 Tests: `admin_test.go` (q over the three columns, case, literal `%`, q+status, detail 200/404, non-admin 403); `admin_oidc_test.go` (fields present, configured secret string absent from the body); `admin_instance_test.go` (every PATCH table row; GET shape; change visible via `instance.Get`); one bearer-token request to `/api/v1/admin/instance` → 403 `session_required` (wherever the existing bearer tests set up a token)

## 4. Instance: `urls` in the public information (sonnet) — `backend/internal/instance/instance.go`, `instance_test.go`

- [x] 4.1 `Handler` takes the public URL and the admin URL (after the web-app's `cliInstall`); JSON gains `"urls":{"public":…,"admin":…|null}`
- [x] 4.2 `instance_test.go`: both values; `admin` is JSON `null` when empty

## 5. Repos: admin repository listing (sonnet) — `backend/internal/repos/admin.go`, `admin_test.go`, `routes.go`

- [x] 5.1 `admin.go`: `AdminList` per design.md Decision 4 (kind ∈ kata/attempt/persona/agent else 400; never `workspace`; owner handle or `katalog`, unknown → empty; name substring escaped; `after`/`limit` like users); reuses the create response's item type
- [x] 5.2 `routes.go`: `GET /api/v1/admin/repositories` with `identity.RequireAdmin`
- [x] 5.3 `admin_test.go`: kind and owner filters; a workspace of the owner is not listed; `kind=workspace` 400; paging; non-admin 403

## 6. Wiring, dev stack, docs (sonnet) — `backend/cmd/api/main.go`, `development/docker-compose.yml`, `docs/development.md`

- [x] 6.1 `main.go`: pass `CookieDomain`, `AdminURL` into `identity.Config`; pass public and admin URL to `instance.Handler`; log both at startup next to the oauth issuer line
- [x] 6.2 `docker-compose.yml`: api gains `KATALOG_COOKIE_DOMAIN: ${BASE_DOMAIN}` and `KATALOG_ADMIN_URL: https://admin.${BASE_DOMAIN}`, with a comment that Mailpit and Dex are the only siblings and are local
- [x] 6.3 `docs/development.md`: the admin app (URL, sign-in round trip through www, the two variables and the sibling-host rule for production), the new admin endpoints in the api overview if one exists

## 7. Frontend: shared changes, admin shell and guard, www admin link (opus) — `frontend/projects/shared/src/` (models.ts, return-to.ts, return-to.spec.ts, ui/**), `frontend/projects/www/src/app/` (ui/ removal, shell/header, pages/signin call site, imports), `frontend/projects/admin/src/app/` (app.config.ts, app.routes.ts, app.ts, admin-guard.ts, admin-guard.spec.ts, shell/**, pages/{forbidden,not-configured,not-found}/**, page stubs)

- [x] 7.1 `models.ts`: `Instance.urls`, `AdminUser`, `AdminInstance`, `OidcProviderInfo`, `Repository`
- [x] 7.2 `return-to.ts`: `safeReturnTo(value, adminUrl)` with the admin-origin rule; `return-to.spec.ts` gains design.md Decision 2's table (comment naming the Go twin); the www sign-in page passes `instance.urls.admin`
- [x] 7.3 Move `copy-command`, `error-alert`, `confirm-dialog` from `projects/www/src/app/ui/` to `projects/shared/src/ui/`, export them, update www imports; no behaviour change, www specs stay green
- [x] 7.4 www `shell/header`: "Admin" link to `urls.admin` for admins only; spec for admin / user
- [x] 7.5 admin `app.config.ts` (same providers as www: zoneless, http, router with input binding, session, instance), `admin-guard.ts` per design.md Decision 5, `app.routes.ts` exactly as the route table with a stub per page under `pages/{users,user,user-new,approvals,settings,oidc,definitions,repositories}/` (`definitions` serves `/personas` and `/agents` via route `data: {kind}`), `pages/forbidden`, `pages/not-configured`, `pages/not-found`
- [x] 7.6 admin `shell/`: header, navigation with pending count (refreshable signal in a small `PendingCount` service in `shell/`), public-site link, sign out, theme choice, skip link, focus to `<h1>` on navigation
- [x] 7.7 `admin-guard.spec.ts`: signed out → `location.assign('https://www…/signin?returnTo=' + encoded admin URL + path)` via an injected location wrapper; user → `/forbidden` and no admin request; admin → allowed; `urls.admin` null → not-configured page

## 8. Users, user detail, approvals, invite (sonnet) — `frontend/projects/admin/src/app/pages/{users,user,user-new,approvals}/**`

- [x] 8.1 `users/`: URL-driven `q` (300 ms debounce) and `status`, table per wireframe, "Load more" with `after`
- [x] 8.2 `user/`: details, public profile link (`urls.public/<handle>`), role save (self-demotion warning), disable/enable with confirm, approve, reject with confirm → `/approvals`, `last_admin` and `not_pending` handling
- [x] 8.3 `approvals/`: pending cards, approve, reject with confirm, refresh `PendingCount`, empty state
- [x] 8.4 `user-new/`: unavailable state without password sign-in; form; 201 message with the 7-day note; field errors
- [x] 8.5 Specs: `users.spec.ts` (query params forwarded), `user.spec.ts` (`last_admin` message; reject sends nothing before confirm), `approvals.spec.ts` (approved row removed, count refreshed), `user-new.spec.ts` (no form when password sign-in off)

## 9. Settings with reindex, OIDC providers (sonnet) — `frontend/projects/admin/src/app/pages/{settings,oidc}/**`

- [x] 9.1 `settings/`: form per wireframe, only changed fields in the PATCH, password off → self-signup unticked and disabled, `last_sign_in_method` message, success refreshes `InstanceInfo`; reindex section with the three outcomes
- [x] 9.2 `oidc/`: read-only table, provisioning explanations, redirect URI copy, environment note, empty state
- [x] 9.3 Specs: `settings.spec.ts` (password toggle; changed-fields body; lock-out message; reindex 202 and 409 texts), `oidc.spec.ts` (approval explanation shown)

## 10. Personas, agents, repositories (sonnet) — `frontend/projects/admin/src/app/pages/{definitions,repositories}/**`

- [x] 10.1 `definitions/`: for `kind` persona or agent, join the public list with `GET /api/v1/admin/repositories?kind=<kind>&owner=katalog` by name, "not indexed yet" flag, clone commands, create form (`owner: katalog`, `visibility: signed_in`), next-step note, agent safety note
- [x] 10.2 `repositories/`: URL-driven filters, table, "Load more", workspace note
- [x] 10.3 Specs: `definitions.spec.ts` (unindexed repository flagged; create body for `cursor` agent), `repositories.spec.ts` (kind filter forwarded)

## 11. Verification on the stack (sonnet) — fixes only, plus notes in `docs/development.md`

- [x] 11.1 `development/dev up`; sign in on www with the Dex user `admin@example.com` (bootstrap admin) and open `https://admin.<domain>/` without signing in again; the cookie in the browser shows `Domain=<BASE_DOMAIN>`
- [x] 11.2 Signed out, open `https://admin.<domain>/approvals`: redirected to www sign-in, back on approvals after Dex and after password sign-in
- [ ] 11.3 (open for the owner: needs a development/.env change and a browser; covered by Go and frontend specs) With `KATALOG_OIDC_DEX_PROVISIONING=approval` in `development/.env`, sign in as `alice@example.com` (pending), approve her in the admin app, she can sign in; demote the only admin → `last_admin` message
- [x] 11.4 Settings: rename the instance and see it on www; untick password sign-in while the admin has the Dex identity → saved; tick it back. Reindex shows "not configured" without embeddings
- [x] 11.5 Personas and agents list the shipped defaults with clone URLs; create `katalog/strict-mentor`, see it flagged as not indexed; OIDC page shows Dex's redirect URI
- [x] 11.6 A user without admin role sees the forbidden page; www shows "Admin" only to the admin
- [x] 11.7 `development/dev check` and `development/dev test` green; `npx openspec validate admin-app --strict`
