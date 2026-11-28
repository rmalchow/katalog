## Why

Katalog has run only as the development stack (`development/dev up`): Go binaries compiled and
hot-reloaded by air from the mounted source, Angular dev servers (`ng serve`), a local Dex, Mailpit
catching every email, Traefik with a certificate for `katalog.acmealias.org` whose names resolve to
127.0.0.1. None of that can serve real users. The owner bought `ktlg.dev` and wants the service
live at `https://www.ktlg.dev` on his VPS (`vps-euc`, reached as `ssh root@192.168.72.2`, every
stack in `/docker/<name>`, one shared Traefik in `/docker/traefik`), with the real katas from his
local stack available there too.

## What Changes

- **New directory `deployment/`** in the repository, modelled on the sibling project
  `harness/deployment/`:
  - `build.sh`: the one build definition. Compiles `cmd/api`, `cmd/mcp`, `cmd/git` once as static
    binaries, cross-compiles the CLI (`cmd/katalog`) for the four installer platforms, and builds
    four images `katalog-api`, `katalog-mcp`, `katalog-git`, `katalog-web` into
    `harbor.rand0m.me/public/`, tagged `:<git short sha>` (plus `-dirty-<time>` for an uncommitted
    tree) and `:latest`. Knobs `REGISTRY`, `TAG`, `PUSH`, `LATEST`, exactly as harness has them.
  - One Dockerfile per image. The web image builds both Angular apps in a node stage and serves
    them with nginx: `www` at `/`, `admin` at `/admin/`.
  - `docker-compose.yml` for production: postgres, api, mcp, git, web; no source mounts, no
    watchers; each service receives only the variables it reads; ports bound to loopback for the
    host's reverse proxy.
  - `.env.example`, `smtp.env.example`, `smtp-password.env.example`: the committed shapes of the
    three untracked files that hold the server's settings and secrets.
  - `traefik-katalog.example.yml`: the Traefik dynamic file routing `www.ktlg.dev` by path.
  - `import-katas.sh`: copies katas from the development stack to an instance through the
    product's own create-and-push paths.
  - `README.md`: build, run, mail, first admin, import, backup, update.
- **The production instance** at `https://www.ktlg.dev`: `/docker/katalog` on `vps-euc`, routed by
  a new `/docker/traefik/config/config/katalog.yml`, certificate from the existing `letsEncrypt`
  resolver.
- **New capability `deployment`** (spec delta): how production images are built and what the
  production stack guarantees.

## Capabilities

### New Capabilities

- `deployment`: production images (one build script, static binaries, the CLI build of the same
  commit inside the api image, both apps in one web image) and the production stack (services,
  per-service environment, loopback ports, path routing on one host, migrations on start).

### Modified Capabilities

None. `cli-distribution` already requires the api to serve whatever `KATALOG_DOWNLOADS_DIR` holds;
the production image merely fills that directory at build time.

## Affected components

- **Backend binaries**: unchanged code. Packaged as images.
- **Frontend**: unchanged code. Both apps built for production; `admin` with `--base-href /admin/`.
  The app side of serving admin on `www.ktlg.dev/admin` is the change `admin-path`; production
  routes `/admin` to the admin build and sets no `KATALOG_ADMIN_URL`/`KATALOG_COOKIE_DOMAIN`.
- **CLI / MCP**: unchanged; the instance serves `/install.sh`, `/downloads/` and `/mcp`.
- **Outside the repo**:
  - DNS for `ktlg.dev` at IONOS: apex and `www` already point at the VPS (`173.212.234.240`);
    no `admin.` record is needed.
  - Registry `harbor.rand0m.me/public/`: four new repositories `katalog-*`.
  - Traefik on `vps-euc`: one new dynamic file, no static change, no restart.
  - SMTP relay: IONOS (`smtp.ionos.de:587`, STARTTLS, `info@ktlg.dev`).

## New entities and API surfaces

None. No tables, endpoints, MCP tools or CLI commands are added.

## Additional deployments

- Compose project `katalog` in `/docker/katalog`: `postgres` (17-alpine), `api`, `mcp`, `git`, `web`.
- Not deployed: Qdrant and Ollama (semantic search). The api degrades to keyword search without
  them, by design (`search` spec). Dex: production has no OIDC providers at all.

## Integration tasks

- Routes: `traefik-katalog.example.yml` installed as `/docker/traefik/config/config/katalog.yml`.
- Secrets: `POSTGRES_PASSWORD` and `KATALOG_INTERNAL_SECRET` generated on the server into `.env`
  (mode 600); the SMTP password provided by the owner in `smtp-password.env`.
- DNS: none beyond what exists. The certificate uses DNS-01 through the IONOS API key Traefik
  already holds.
- Publishing: `PUSH=1 deployment/build.sh`.
- CI: none yet; `build.sh` is written so a future pipeline calls it unchanged.

## Impact

- New files only, plus three lines in `.gitignore` (`deployment/out/`, `deployment/.env`,
  `deployment/smtp*.env`).
- One new file in the shared Traefik configuration; nothing else on the server outside
  `/docker/katalog`.
