## 1. Api

- [x] 1.1 `backend/internal/config`: `API.ExtraOrigins` from `KATALOG_EXTRA_ORIGINS` (comma separated http(s) origins, no path/query/fragment/userinfo; lowercased, no trailing slash); test valid and invalid values
- [x] 1.2 `backend/internal/identity`: `Config.ExtraOrigins`; the session cookie's `Domain` is the cookie domain only when the request host is within it (sign-in and sliding refresh); test hosts inside, outside, with port, look-alike
- [x] 1.3 `safeReturnTo` accepts the admin URL and the extra origins; test the Decision 2 table
- [x] 1.4 `backend/cmd/api/main.go` passes the setting and logs it

## 2. Development stack

- [x] 2.1 `development/docker-compose.yml`: every www/admin router also matches `www.katalog.localhost` / `admin.katalog.localhost`; Angular `--allowed-hosts`; `KATALOG_EXTRA_ORIGINS` on the api only
- [x] 2.2 `docs/development.md`: reaching the stack on `katalog.localhost` (working tree only; the owner stages it)

## 3. Verification

- [x] 3.1 `development/dev check` and `development/dev test` green; `npx openspec validate dev-extra-origins --strict`
- [x] 3.2 After `development/dev up`: `https://www.katalog.localhost/` serves the web app, a sign-in there yields a host-only cookie and `/api/v1/me` answers signed in
