# Local development

Everything runs through one script, `development/dev`. It works from any directory.

```sh
development/dev up        # start the stack; first start compiles, takes a while
development/dev status    # services, health, and where to reach them
development/dev logs api -f
development/dev test      # backend/scripts/test.sh, exactly as CI runs it
development/dev check     # backend/scripts/check.sh (gofmt, vet, mod tidy)
development/dev psql
development/dev down      # stop, keep data;  reset: also drop the database
```

On first `up` it copies `development/.env.example` to `development/.env` (git-ignored) and builds the
local Go dev image `katalog-go-dev` (`development/go-dev/Dockerfile`: golang + air). Later `up`s
append any setting new in `.env.example` to your `.env`.

## Services

| Service | Port (127.0.0.1) | What |
|---|---|---|
| `api` | 8280 | `backend/cmd/api`, hot-reloaded by air |
| `mcp` | 8281 | `backend/cmd/mcp`, hot-reloaded by air; gets no DB credentials |
| `ui` | 4400 | `ng serve` of `frontend/`; joins automatically once `frontend/package.json` exists |
| `postgres` | 5452 | development database (named volume) |
| `postgres-test` | 5453 | tmpfs, no fsync; started by `dev test` only (`tools` profile) |
| `mailpit` | 8290 (UI), 8292 (SMTP) | catches all mail |
| `traefik` | :443, dashboard 127.0.0.1:8295 | https://katalog.portal-local.acmealias.org |

Ports avoid the selfservice (808x/809x, 1080, 4200, 4300) and spec-harness (8180–8186, 5442,
8035) stacks. Traefik's :443 is the same as theirs; the stacks are never run at the same time.

### How hot reload works

Each Go binary is its own compose service on the shared `x-go-service` anchor: runs as your user,
repository mounted at `/app`, working directory `/app/backend`, Go module and build caches in
`~/.cache/katalog/` (outside the repo, so neither committed nor watched).

Each binary has its own air config, `development/air/<name>.toml`, watching only `cmd/<name>`,
`internal` and `migrations`. Saving `cmd/api/main.go` restarts only `api`; saving something in
`internal/` restarts both. `stop_on_error = false` keeps the last good build running while a save
doesn't compile; `send_interrupt = true` with `kill_delay` lets the process drain like in production.

Healthchecks use `start_period: 300s` with `start_interval: 2s`: the first start compiles, and
probes during that window don't count as failures.

The Angular service keeps `node_modules`, the npm cache and the `.angular` cache in
`development/data/ui/`, pre-created as your user by `dev` (otherwise dockerd creates them as root and
npm can't write). `npm ci` runs only when `package-lock.json` is newer than the last install.

## Traefik and the certificate

`*.portal-local.acmealias.org` resolves to 127.0.0.1. Traefik (host networking) routes
`katalog.portal-local.acmealias.org`:

| Path | Backend |
|---|---|
| `/api…` | 127.0.0.1:8280 |
| `/mcp…` | 127.0.0.1:8281 |
| everything else | 127.0.0.1:4400 |

The certificate is a Let's Encrypt wildcard for `*.portal-local.acmealias.org`, via DNS-01 with
lego's `httpreq` provider. Only the wildcard (and apex) can be issued, because only
`_acme-challenge.portal-local.acmealias.org` is delegated. The reasoning is in
`development/traefik/traefik.yml`.

To enable it, copy `development/traefik/traefik.env.example` to `development/traefik/traefik.env`
(git-ignored) and fill in the `HTTPREQ_*` credentials. Without that file Traefik still routes, on a
self-signed certificate. The issued certificate is kept in `development/data/traefik/acme.json`, so
it is requested once, not on every start. Let's Encrypt allows 5 duplicates per identical name set
per week, and the selfservice stack uses the same set. While iterating on the ACME config, use the
staging CA (commented line in `traefik.yml`).

## Images

- Own images: `harbor.rand0m.me/public/`.
- Traefik: `harbor.rand0m.me/public/traefik:v3.6`.
- Upstream bases (`golang:1.26-alpine`, `postgres:17-alpine`, `node:24-bookworm-slim`,
  `axllent/mailpit:v1.27`) come from Docker Hub; harbor.rand0m.me has no Docker Hub proxy yet.

## Open

- Mirror the upstream base images into harbor.rand0m.me (or add a proxy-cache project), then switch
  the compose file over.
- `migrate` and `seed` commands arrive with the first migration and seed data.
