All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).

## 1. Backend

- [x] 1.1 `backend/internal/config/config.go`: drop `KATALOG_ADMIN_URL` and `AdminURL`; `adminHosts` becomes `cookieDomain` (validation of `KATALOG_COOKIE_DOMAIN` unchanged); tests in `config_test.go` (Decision 3)
- [x] 1.2 `backend/cmd/api/main.go`: warn when `KATALOG_ADMIN_URL` is still set; `instance.Handler` without an admin URL
- [x] 1.3 `backend/internal/instance/instance.go`: `urls.admin` = `<public URL>/admin`, never null; `instance_test.go`
- [x] 1.4 `backend/internal/identity/oidc.go`, `service.go`: sign-in destinations are local paths or extra origins; `TestOIDCReturnToAdminPath` (local `/admin/…` kept, former admin host → `/`)
- [x] 1.5 `backend/internal/identity/admin.go`: `katas`, `attempts`, `lastSeenAt` per entry (one grouped query per page) and `role=admin|user` filter; `TestAdminListRoleAndStats` (Decision 5)

## 2. Admin app

- [x] 2.1 `frontend/angular.json`: admin `baseHref: "/admin/"` (also the dev server's serve path, Decision 1)
- [x] 2.2 `admin-guard.ts`: signed out → `/signin?returnTo=<prefixed router URL>` on the same origin; remove `/not-configured` (page, route); `admin-guard.spec.ts` with `APP_BASE_HREF` `/admin/`
- [x] 2.3 `shell/nav.ts`, `app.ts`, `pages/user/user.ts`: public site `/`, public profile `/<handle>` (local hrefs); `nav.spec.ts`
- [x] 2.4 `pages/users/users.ts`: columns User (handle + display name), Email with verified mark, Role, Status, Katas, Attempts, Last seen, Joined; Role filter in the URL; user page gains Katas, Attempts, Last seen; `users.spec.ts`
- [x] 2.5 `frontend/projects/shared/src/models.ts`: `AdminUser` fields, `urls.admin: string`; `return-to.ts` local paths only, spec updated

## 3. www

- [x] 3.1 `shell/nav.ts`: Admin (`href: /admin`, icon shield) after Account for admins (Decision 6); `nav.spec.ts` for user and admin
- [x] 3.2 `app.routes.ts` `adminTab`, `pages/settings/settings.ts`: Administration for every admin, linking to `/admin`; `settings.spec.ts`
- [x] 3.3 `pages/signin/signin.ts`: `safeReturnTo` without admin URL; `signin.spec.ts` returns to `/admin/approvals`; other specs' instance fixtures get a string `urls.admin`

## 4. Dev stack

- [x] 4.1 `development/docker-compose.yml`: `admin-ui` router `Path(/admin) || PathPrefix(/admin/)` on `www.${BASE_DOMAIN}` and `www.katalog.localhost`, `--allowed-hosts` for those hosts; former admin hosts redirect (302, `redirectregex`, `noop@internal`); api router without admin hosts; api env without `KATALOG_COOKIE_DOMAIN`, `KATALOG_ADMIN_URL`, `admin.katalog.localhost` (Decisions 2, 4)
- [x] 4.2 `development/dev status`: admin at `https://www.$domain/admin`
- [x] 4.3 Verify: `/admin`, `/admin/`, `/admin/users` answer the admin `index.html` with `<base href="/admin/">`; `admin.<host>/users?status=pending` → 302 `www.<host>/admin/users?status=pending`; `/administrator` stays with www

## 5. End-to-end (`e2e/`, `development/dev e2e`, suite-created users on `https://www.katalog.localhost`)

- [x] 5.1 `e2e/tests/admin.spec.ts`: admin's avatar menu is Profile, Account, Admin, System, Light, Dark, Sign out; Admin → `/admin/users`; search finds a freshly invited user with counts; row link stays below `/admin/`
- [x] 5.2 Role filter lists admins only
- [x] 5.3 Regular user: no Admin entry; `/admin/users` → `/admin/forbidden` "Not an admin", no `/api/v1/admin/` request
- [x] 5.4 Signed out at `/admin/approvals` → `/signin?returnTo=%2Fadmin%2Fapprovals` → back on `/admin/approvals` after password sign-in
- [x] 5.5 Former admin host redirects (request, no redirect following)
- [x] 5.6 `e2e/tests/top-bar.spec.ts`: Administration tab links to `/admin`

## 6. Screenshots and checks

- [x] 6.1 Screenshots (light/dark, 1440/390 px) of the users page and of the avatar menu with Admin (`admin.spec.ts`, `KATALOG_E2E_SHOTS`)
- [x] 6.2 `development/dev check` exits 0; `development/dev test` exits 0; targeted e2e files pass
