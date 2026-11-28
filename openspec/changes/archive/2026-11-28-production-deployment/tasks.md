All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).

## 1. Build

- [x] 1.1 `deployment/build.sh` with `REGISTRY`/`TAG`/`PUSH`/`LATEST`, dirty-tree tag, static Go binaries into `deployment/out/` (Decision 1)
- [x] 1.2 CLI cross-build with `SHA256SUMS` and `current` into `deployment/out/downloads/` (Decision 2)
- [x] 1.3 `deployment/{api,mcp,git}.Dockerfile` (COPY-only; git image with `git` and `git-daemon`)
- [x] 1.4 `deployment/web.Dockerfile`, `web.Dockerfile.dockerignore`, `web/nginx.conf`: www at `/`, admin at `/admin/` (Decision 3)
- [x] 1.5 `.gitignore`: `deployment/out/`, `deployment/.env`, `deployment/smtp.env`, `deployment/smtp-password.env`
- [x] 1.6 Images built: `harbor.rand0m.me/public/katalog-{api,mcp,git,web}:08aa192-dirty-202611281419` and `:latest`
- [x] 1.7 Push to `harbor.rand0m.me/public/` (Harbor was down at first; images transferred with `docker save | docker load`, pushed once Harbor was back on 2026-11-28)

## 2. Stack

- [x] 2.1 `deployment/docker-compose.yml`: postgres, api, mcp, git, web; per-service environment; loopback ports; subnet `192.168.235.144/28` (Decision 4)
- [x] 2.2 `deployment/.env.example`, `smtp.env.example`, `smtp-password.env.example`; api entrypoint maps `SMTP_PASSWORD` (Decision 5)
- [x] 2.3 `deployment/traefik-katalog.example.yml` (Decision 6)
- [x] 2.4 `deployment/README.md`: build, run, mail, first admin, import, backup, update

## 3. Deploy to vps-euc

- [x] 3.1 `/docker/katalog`: compose, `.env` with generated secrets (600), `smtp.env` (600), data directories
- [x] 3.2 `docker compose up -d`; migrations at 17; platform personas and agents seeded
- [x] 3.3 `/docker/traefik/config/config/katalog.yml` installed; certificate for ktlg.dev + www.ktlg.dev issued by Let's Encrypt
- [x] 3.4 Checks: `/` 200, `/admin/` 200 with base href `/admin/`, `/api/v1/instance` 200, `/install.sh` 200, apex 301 to www, http 301 to https, `/mcp` 401 with resource metadata, `/git/…/info/refs` 401 without a token, SMTP AUTH succeeds
- [x] 3.5 Redeploy after `admin-path`: images `08aa192-dirty-202611281436`; `/admin`, `/admin/`, `/admin/users`, `/admin/<unknown>` 200 with base href `/admin/` and the new bundle `main-HO7VV6OA.js` (was `main-OIWNRXBH.js`); `urls.admin = https://www.ktlg.dev/admin`; migrations at 17; all services healthy

## 4. Katas

- [x] 4.1 Inventory of the local katas without test owners (design Decision 8)
- [x] 4.2 `deployment/import-katas.sh` (dry run by default, re-runnable)
- [x] 4.3 Owner confirms the list and the production owner account; then `APPLY=1` run (2026-11-28: smoke's 61 published katas imported as `katalog/*`)
