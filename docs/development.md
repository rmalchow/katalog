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
| `mcp` | 8281 | `backend/cmd/mcp`, hot-reloaded by air; serves MCP at `/mcp`, reaches data only through the api, gets no DB credentials |
| `git` | 8282 | `backend/cmd/git`, hot-reloaded by air; smart-HTTP git server, repositories in `development/data/git/`; reaches data only through the api |
| `relay` | 8285 | `backend/cmd/relay`, hot-reloaded by air; the browser workbench's network relay at `/relay/` (Wisp tunnels, egress allowlist, auth bridge for `katalog.internal`); reaches Katalog only through the api with the learner's session, gets no DB credentials and no internal secret |
| `ui` | 4400 | `ng serve www` (public app) of `frontend/`; joins automatically once `frontend/package.json` exists |
| `admin-ui` | 4401 | `ng serve admin` (admin app) of the same workspace; shares `node_modules`, waits for `ui`'s install |
| `docs` | 4402 | `astro dev` of the documentation site (`docs/site/`, pages in `docs/learn`, `docs/write`, `docs/about`) at `/docs/` with live reload; every path of it below `/docs/` (openspec change `docs-site`, design.md Decision 6) |
| `qdrant` | 8283 | vector database for semantic search, data in `development/data/qdrant/`; dashboard at `/dashboard` |
| `ollama` | 8284 | embedding model server (`/v1/embeddings`), models in `development/data/ollama/` |
| `ollama-pull` | none | one-shot: downloads `nomic-embed-text`, then exits 0 |
| `postgres` | 5452 | development database (named volume) |
| `postgres-test` | 5453 | tmpfs, no fsync; started by `dev test` only (`tools` profile) |
| `mailpit` | 8290 (UI), 8292 (SMTP) | catches all mail |
| `dex` | via traefik only | local OIDC provider (`ghcr.io/dexidp/dex`, in-memory), config `development/dex/config.yaml`; test users `admin@example.com` and `alice@example.com`, password `password` |
| `traefik` | :443, dashboard 127.0.0.1:8295 | `https://www.$BASE_DOMAIN`, `https://admin.$BASE_DOMAIN` |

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

### The frontend

`frontend/` is one Angular workspace with two apps, `www` (public) and `admin`, and shared source in
`frontend/projects/shared` (imported as `@katalog/shared`). `ui` and `admin-ui` run `ng serve`; saving
a file rebuilds and the browser reloads.

- **Allowed hosts.** The dev server (Vite) answers "Blocked request" to any `Host` header that is not
  `localhost` or an IP (DNS-rebinding protection). Through Traefik the host is `www.$BASE_DOMAIN`, so
  the compose commands pass `--allowed-hosts www.$BASE_DOMAIN` (`ui`) and
  `--allowed-hosts admin.$BASE_DOMAIN` (`admin-ui`); compose fills `$BASE_DOMAIN` from
  `development/.env`. A foreign `Host` sent straight to port 4400 is still refused.
- **Live reload** needs no `--public-host`: Vite's client opens its WebSocket on the page's own host
  and port (443 through Traefik), falling back to `localhost:4400` only if that fails.
- **`development/dev ui-check`** runs `frontend/scripts/check.sh` (production builds of both apps,
  then the unit tests, Vitest on jsdom) in a one-off `ui` container, then `docs/site/check.sh` (the
  documentation site's build with its link and CSP checks) in a one-off `docs` container. `dev check`
  runs it after the backend check; CI runs the same scripts.

#### The ui kit

Both apps render through one kit in `frontend/projects/shared/src/kit`, exported from the
`@katalog/shared` barrel. An app supplies only its navigation (`<app>/src/app/shell/nav.ts`), its
routes (`app.routes.ts`, `data.layout` for sign-in style pages) and its pages; anything rendered the
same way in both apps (lists, dates, statuses, notices, the 404 body, the shell) belongs in the kit.

- `kit/shell/`: `kt-shell` (top bar, side navigation and drawer, user menu, theme button, footer,
  toasts), `kt-menu`, `Toasts`, `routeLayout()`.
- `kit/core/`: page head (`kt-page`), `kt-section`, `kt-card`, `ktAction` buttons, `kt-confirm`,
  `kt-state`, `kt-notice`, `kt-badge`/`kt-status`, `kt-time`, `kt-props`, `kt-not-found`, …
- `kit/data/`: `kt-list` with `li[ktRow]`, `kt-filter-bar`, `ktToggle` (independent on/off filter),
  `kt-segmented` (one choice of several), `kt-more`, `kt-field`, `kt-dialog`, `kt-danger-zone`,
  `kt-subnav`.
- Markdown is imported as `@katalog/shared/markdown`, never from the barrel: `marked` is large.
  `frontend/projects/shared/package.json` declares `"sideEffects": false` so that the build drops
  every kit component a bundle does not use; keep shared modules free of top-level side effects.
- Global styles are the three partials in `shared/src/styles` (`_tokens`, `_base`, `_forms`); both
  apps' `src/styles.scss` are just their `@use` lines. Use semantic tokens (`--color-*`, `--tone-*`,
  `--space-*`, `--radius-*`, `--shadow-*`); literal colours live only in `_tokens.scss`.
- **`/_kit`** on the www app (https://www.katalog.acmealias.org/_kit, not linked anywhere) shows every
  kit component and state with static data; add a demo there when you add a component.
- **Adding an icon.** Icons are [lucide](https://lucide.dev) icons behind our own names. Import the
  lucide icon by name in `kit/icons.ts` and add an entry to `ICONS` (`'my-name': LucideName`); the
  type `IconName` and `/_kit`'s icon grid pick it up. Use it as `<kt-icon name="my-name" />` (or the
  `icon` input of `ktAction`, `kt-section`, …). Only named imports, so unused icons stay out of the
  bundle.
- **Fonts.** Roboto Condensed (all text) and JetBrains Mono (code, ids) come from the
  `@fontsource-variable/*` packages, listed under `styles` in `angular.json`, so they are bundled,
  not loaded from a CDN. Mono text has ligatures off (`--font-mono-features`): code shows exactly the
  characters typed.

## Traefik and the certificate

`BASE_DOMAIN` in `development/.env` (default `katalog.acmealias.org`) is the only place the domain
is written down. Its apex and wildcard resolve to 127.0.0.1, so no `/etc/hosts` entries are needed.
`dev status` prints the real URLs.

Routing is on docker labels in `development/docker-compose.yml`: Traefik reads them through the
docker socket and reaches the containers on the compose network. Labels, not a dynamic file,
because the file provider does not interpolate `${BASE_DOMAIN}` and labels do.

| Host | Path | Service |
|---|---|---|
| `www.$BASE_DOMAIN` | `/api…` | api |
| `www.$BASE_DOMAIN` | `/oauth/…`, `/.well-known/oauth-authorization-server`, `/.well-known/oauth-protected-resource/…` | api (OAuth; `www.` only, the issuer) |
| `www.$BASE_DOMAIN` | `/k/…` | api (short kata links, redirect to the kata page) |
| `www.$BASE_DOMAIN` | `/mcp…` | mcp |
| `www.$BASE_DOMAIN` | `/git/…` | git |
| `www.$BASE_DOMAIN` | `/docs`, `/docs/…` | docs |
| `www.$BASE_DOMAIN` | everything else | ui |
| `admin.$BASE_DOMAIN` | `/api…` | api (admin endpoints check the role) |
| `admin.$BASE_DOMAIN` | everything else | admin-ui |
| `www.katalog.localhost`, `admin.katalog.localhost` | as `www.`/`admin.` above | the same (browser automation, below) |
| `mail.$BASE_DOMAIN` | | mailpit |
| `dex.$BASE_DOMAIN` | | dex |
| `$BASE_DOMAIN` | | redirect to `www.` |

The certificate is one Let's Encrypt certificate for `$BASE_DOMAIN` plus `*.$BASE_DOMAIN`, via
DNS-01 with lego's `httpreq` provider, requested once by the default TLS store on the traefik
container's labels. Routers only say `tls=true`. `_acme-challenge.$BASE_DOMAIN` must be delegated
to the httpreq endpoint. The reasoning is in `development/traefik/traefik.yml`.

To enable it, copy `development/traefik.env.example` to `development/traefik.env`
(git-ignored) and fill in the `HTTPREQ_*` credentials. Without that file Traefik still routes, on a
self-signed certificate. The issued certificate is kept in `development/data/traefik/acme.json`, so
it is requested once, not on every start. Let's Encrypt allows 5 duplicates per identical name set
per week. While iterating on the ACME config, use the
staging CA (commented line in `traefik.yml`).

## Signing in locally

Password account:

1. Sign up (`POST /api/v1/auth/signup`, or the UI once it exists). The api sends the verification
   email to Mailpit, `https://mail.$BASE_DOMAIN`.
2. Take the token from the link in that email and `curl` the verify endpoint with it.
3. Log in with the same email and password.

Dex: open `https://www.$BASE_DOMAIN/api/v1/auth/oidc/dex/start` in the browser and sign in as
`admin@example.com` or `alice@example.com` (password `password`).

Bootstrap admin: `KATALOG_BOOTSTRAP_ADMINS` defaults to `admin@example.com`, so on a fresh database
the first sign-in with that address (by password or Dex) becomes admin. Override it in
`development/.env`.

Admin app: `https://admin.$BASE_DOMAIN`. It has no sign-in page of its own: signed out, it sends
the browser to `https://www.$BASE_DOMAIN/signin?returnTo=<admin URL>`, and after a password or Dex
sign-in the browser comes back to the admin page it asked for. This works because compose sets two
api variables:

- `KATALOG_COOKIE_DOMAIN=$BASE_DOMAIN`: the session cookie carries `Domain=$BASE_DOMAIN`, so the
  browser sends it to `www.` and `admin.` alike. It also reaches every other subdomain (`mail.`,
  `dex.`, here local). In production set it only when every sibling host is trusted; otherwise leave
  it unset (the admin app then shows a configuration page instead of signing in).
- `KATALOG_ADMIN_URL=https://admin.$BASE_DOMAIN`: the one absolute origin accepted as `returnTo`
  after sign-in; it needs the cookie domain to cover its host.

A user without the admin role sees "not an admin" and no admin request is made. The admin api it
uses: `GET /api/v1/admin/users?q=&status=&after=&limit=`, `GET /api/v1/admin/users/{id}`,
`GET /api/v1/admin/oidc-providers`, `GET`/`PATCH /api/v1/admin/instance`,
`GET /api/v1/admin/repositories?kind=&owner=&q=&after=&limit=`, plus the older user actions,
`POST /api/v1/admin/repositories` and `POST /api/v1/admin/search/reindex`. All are session-only
(bearer tokens get `session_required`).

OIDC needs the real certificate: the api reaches Dex through Traefik under the same
`https://dex.$BASE_DOMAIN` URL as the browser (Traefik has that name as a network alias) and
verifies its TLS certificate. Without `development/traefik.env` Traefik serves a self-signed one,
and Dex login ends in `idp_unavailable`; password login is unaffected.

Dex has no `${VAR}` expansion of its own: the image entrypoint renders `dex/config.yaml` as a
gomplate template (`{{ getenv "BASE_DOMAIN" }}`), which is why compose mounts it as `config.yaml.tpl`.

### The stack on `katalog.localhost` (browser automation)

Automated browser sessions (Playwright, agents driving a browser) run on `*.localhost` only. Every
www/admin router above also matches `www.katalog.localhost` and `admin.katalog.localhost`; Chromium
resolves those to 127.0.0.1 without DNS. Traefik serves its default self-signed certificate there,
so the browser must ignore certificate errors (Playwright: `ignoreHTTPSErrors`).

- `KATALOG_EXTRA_ORIGINS=https://www.katalog.localhost,https://admin.katalog.localhost` (api only):
  further origins sign-in may return to. A request on a host outside `KATALOG_COOKIE_DOMAIN` gets a
  host-only session cookie, so signing in on `www.katalog.localhost` works; it does not sign the
  browser in on `admin.katalog.localhost` (the admin app loads there, signed out).
- Links keep `KATALOG_PUBLIC_URL`: emails, clone and short URLs point at `https://www.$BASE_DOMAIN`.
  Follow a mail link on `katalog.localhost` by keeping its path and query.

## Backend tests

`development/dev test` starts `postgres-test` and runs `backend/scripts/test.sh` in the `tools`
container with `KATALOG_TEST_DATABASE_URL` pointing at it; CI runs the same script against a
`postgres:17-alpine` service. Without that variable the database tests skip.

- **A database per test.** `dbtest.New(t)` (`backend/internal/db/dbtest`) migrates once into a
  template database, `katalog_tmpl_<hash of migrations/*.sql>`, and gives each test a copy of it
  (`CREATE DATABASE … TEMPLATE …`, milliseconds), dropped when the test ends. The template is built
  under an advisory lock, so the test processes of all packages, which start at once, build it once;
  a changed migration gets a new template. Templates of older migration sets stay on a long-running
  `postgres-test` until it restarts (`dev down`); they are small. A test that opens connections of its
  own (an `events.Hub` listening, say) takes the URL from `dbtest.URL(t, gdb)`, not from the
  environment: LISTEN/NOTIFY is per database.
- **Parallel.** Tests call `t.Parallel()` unless they cannot: they use `t.Setenv` (the CLI's git
  tests), replace a package variable (`version`, `newShortID`, …), or wire process-wide AI
  dependencies (`UseAI` in attempts and katas). Many packages run their tests in parallel at once,
  so both test servers allow 500 connections (`max_connections`).
- **Password hashing.** `internal/identity`'s `TestMain` lowers the argon2id parameters for its
  tests; `TestPasswordRoundTrip` still hashes with and checks the production (OWASP) parameters.
  Nothing outside that package's tests can change them.
- **katalog-dev.** `test.sh` also runs `internal/cli` under `-tags katalogdev`, the only package the
  tag changes, alongside the main run.
- **CI caches.** `backend:test` and `backend:check` keep the Go module cache (shared) and a build
  cache each (`go-build-test` with `-race`, `go-build-check` without) between pipelines, under
  `deployment/out/.gocache/`.

## End-to-end tests

`development/dev e2e [playwright args]` runs the Playwright suite in `e2e/` against
`https://www.katalog.localhost` (the stack must be up; `npm ci` in `e2e/` on first use; Chromium
from `~/.cache/ms-playwright`, else `npx playwright install chromium` in `e2e/`). It creates its
own users per run (`e2e-<hex>`, random passwords kept in memory): `dev e2e` gives the dev-only admin
`katalog-e2e` a two-hour session in the database, the suite invites each user through the admin api
and sets the password from the invite mail in Mailpit, deleting the mails it read. The sign-up test
opens self sign-up for its duration and restores the setting. Report: `e2e/playwright-report/`;
dashboard screenshots (light and dark): `e2e/screenshots/`. Examples:
`development/dev e2e tests/delete-draft.spec.ts`, `development/dev e2e -g "rename"`.

## OAuth and tokens locally

The api is an OAuth authorization server. Its metadata (RFC 8414) is at
`https://www.$BASE_DOMAIN/.well-known/oauth-authorization-server`; the OAuth paths are routed to
the api on `www.` only.

A personal access token (PAT) by hand: log in with `curl -c jar ...` (see above), then create one
with the session cookie. The token is shown once in the response.

```
curl -b jar -X POST https://www.$BASE_DOMAIN/api/v1/me/tokens \
  -H 'Content-Type: application/json' \
  -d '{"name":"laptop","scopes":["git:write"],"expiresInDays":90}'
```

`katalog login` uses the built-in OAuth client `katalog-cli` and shows up as a connected
application ("Katalog CLI") until `katalog logout`.

Test any token (PAT or OAuth access token):

```
curl -H "Authorization: Bearer <token>" https://www.$BASE_DOMAIN/api/v1/auth/token
```

### MCP server

```
claude mcp add --transport http katalog https://www.$BASE_DOMAIN/mcp
```

The first use opens the browser for login. The token is issued for the resource
`https://www.$BASE_DOMAIN/mcp`; CLI tokens (resource `/api`) are refused there. With a PAT instead
(it needs scope `katalog`):

```
claude mcp add --transport http katalog https://www.$BASE_DOMAIN/mcp --header "Authorization: Bearer katalog_pat_…"
```

Without a token the server answers 401 and says where to log in:

```
curl -i -X POST https://www.$BASE_DOMAIN/mcp
# HTTP/2 401
# WWW-Authenticate: Bearer resource_metadata="https://www.$BASE_DOMAIN/.well-known/oauth-protected-resource/mcp", scope="katalog"
```

Routing on `www.$BASE_DOMAIN`:

| Path | Router | Service |
|---|---|---|
| `/mcp` | `katalog-mcp` | mcp |
| `/.well-known/oauth-protected-resource/mcp` | `katalog-oauth` | api |
| `/.well-known/oauth-authorization-server`, `/oauth/*` | `katalog-oauth` | api |
| `/api/*` | `katalog-api` | api |
| `/k/*` | `katalog-shortlinks` | api |

## Workbench relay

`relay` carries the network of the Linux machine the browser workbench boots in the tab
(openspec change `workbench-relay`). The page opens one WebSocket per tab:

```
wss://www.$BASE_DOMAIN/relay/wisp?tunnel=<fresh UUID>     (or www.katalog.localhost)
```

- **Admission**: `Origin` must be `https://www.$BASE_DOMAIN` or `https://www.katalog.localhost`
  (else 403), the tunnel id a fresh UUID (400), the request must carry a session cookie for which
  the api issues a workbench token (401; 503 when the api is down), at most 2 tunnels per user (429).
- **Protocol**: Wisp v1, TCP only. The relay sends `CONTINUE(128)` on stream 0 right after the
  upgrade; a `CONNECT` names a host and port.
- **Egress**: port 443 of allowlisted hosts with public addresses only (default list in
  `backend/internal/relay/policy.go`; override with `KATALOG_RELAY_EGRESS=a.example,*.b.example`
  in `development/.env`, then `development/dev up`). Everything else is closed with reason `0x48`.
- **Bridge**: `katalog.internal:80` is answered by the relay itself: `/api/…`, `/git/…` and `/mcp`
  are forwarded to api, git and mcp with the learner's workbench token (OAuth client
  `katalog-workbench`, listed as "Browser workbench" under connected applications); other paths 404.
- `GET /relay/v1/ping` answers 204 (health); `POST /relay/v1/tunnels/<id>/session` re-attaches a
  tunnel to a new session of the same user after sign-in (204, 409 for another user).

Watch it:

```sh
development/dev logs relay          # "tunnel opened/closed", one "stream closed" line per connection
                                    # (host, port, bytes, close reason), one "bridge request" line per
                                    # katalog.internal request; never contents, cookies or tokens
curl -s -o /dev/null -w '%{http_code}\n' https://www.katalog.localhost/relay/v1/ping -k   # 204
```

The scenario test against the running stack (a real e2e user, a real tunnel through Traefik:
`GET /api/v1/me`, an allowed and a refused host, a clone and a push through the bridge):

```sh
KATALOG_RELAY_E2E_SESSION=<session cookie of a *.localhost e2e user> \
  go test -tags relaye2e -run E2E -v ./internal/relay/      # from backend/, on the host
```

## The katalog CLI

`development/dev cli <args>` builds the CLI (a static binary, no cgo) into
`development/data/bin/katalog-dev` and runs it with your arguments: `development/dev cli version`
prints `katalog-dev dev`.

Everything built from the stack is a **dev build** (`-tags katalogdev`) and calls itself
`katalog-dev`, so it lives next to a production `katalog` instead of replacing it:

| | official `katalog` | dev build `katalog-dev` |
|---|---|---|
| installed as | `~/.local/bin/katalog` | `~/.local/bin/katalog-dev` |
| logins | `~/.config/katalog/credentials.json` | `~/.config/katalog-dev/credentials.json` |
| git helper | `!katalog git-credential` | `!katalog-dev git-credential` |
| trusts updates signed by | the live release keys | only your local dev key |

Git runs the credential helper as `!katalog-dev git-credential` for the stack's origin, so the
binary must be on `PATH`:

```
ln -s "$PWD/development/data/bin/katalog-dev" ~/.local/bin/katalog-dev
```

Rebuild it with `development/dev cli version` after changing the code. Then log in:

```
katalog-dev login --instance https://www.$BASE_DOMAIN
```

Other messages of the CLI and the workspace texts still say `katalog …`; with the dev build, type
`katalog-dev …` instead. A CLI installed from the stack before dev builds were renamed sits at
`~/.local/bin/katalog`: remove it (or reinstall the production CLI over it) and log in again with
`katalog-dev`.

It prints a code and opens `https://www.$BASE_DOMAIN/device?user_code=…`: check the code there and
approve. The CLI only ever logs in this way (the device grant); it opens no local port, so it works
the same over SSH, in containers and in agent sandboxes. `--no-browser` only prints the URL.

Without `development/traefik.env` Traefik serves a self-signed certificate and the CLI will not
trust it: either create `traefik.env` (see "Traefik and the certificate") or export
`SSL_CERT_FILE` pointing at that certificate.

Credentials are stored in `~/.config/katalog-dev/credentials.json` (the official CLI:
`~/.config/katalog/`). Set `KATALOG_CONFIG_DIR` to another directory for a throwaway login that
leaves your real one alone; it overrides the directory of either CLI.

Next to it, `config.json` remembers per instance the *base folder* under which the CLI clones
(`setup` picks `~/Katalog` unless told otherwise, `--base-dir` changes it):
`<base>/<host>/<owner>/{workspaces,attempts,katas}/<name>`, the host folder without `www.`, so the
dev stack's clones land in `~/Katalog/katalog.acmealias.org/` and never mix with production's
`~/Katalog/ktlg.dev/`. For a throwaway run set `KATALOG_BASE_DIR` (or `HOME`) to a temp dir too.

Bridged mode (the CLI inside the workbench machine, `KATALOG_BRIDGE`) has a scenario test against
the running stack: a local proxy adds a real workbench token as the relay's bridge does, and the
CLI, without a credentials file, sets up a workspace, starts an attempt and pushes. Not part of
`dev test`; the user must be a `*.localhost` e2e user, never a real account:

```sh
KATALOG_BRIDGED_E2E_SESSION=<katalog_session of a *.localhost e2e user> \
  go test -tags bridgede2e -run BridgedE2E -v ./internal/cli/      # from backend/, on the host
```

## CLI downloads and the installer

The api serves the CLI to learners: `/install.sh` (a shell script rendered with this instance's URL
and checksums) and `/downloads/katalog/<version>/<file>`. It reads them from `KATALOG_DOWNLOADS_DIR`,
which the api requires; in the stack that is `development/data/downloads/`, mounted read-only:

```
development/data/downloads/katalog/
  current                       one line: the version served, e.g. dev-20261125T101200-a1b2c3d
  dev-20261125T101200-a1b2c3d/
    katalog-linux-amd64  katalog-linux-arm64  katalog-darwin-amd64  katalog-darwin-arm64
    SHA256SUMS                  sha256sum format
    manifest.json               the release manifest: version, and per binary its size and SHA-256
    manifest.json.sig           "<key id> <base64 Ed25519 signature>" per line, over manifest.json's exact bytes
development/data/keys/
  katalog-dev.key               your private dev signing key (base64 seed, mode 0600); never commit it
  katalog-dev.pub               "dev-3f9a1c2e <base64 public key>"
```

`development/dev downloads` cross-builds the four binaries as dev builds (static, `-tags katalogdev`,
stamped with the version `dev-<UTC time>-<short commit>[-dirty]` and your dev public key), writes
`SHA256SUMS`, writes and signs `manifest.json` with `backend/cmd/katalog-dist` (`manifest`, `devsign`),
switches `current` atomically and keeps the three newest builds. The dev key is created on first use
(`katalog-dist devkey`; the script says so) and is yours alone: it is per developer, never committed,
and if you lose it (`rm -rf development/data`) the next build makes a new one; installed dev binaries
then refuse newer builds with `signature_invalid`, so reinstall them once with the one-liner. `dev up` runs it when there is no `current` yet. The api reads the directory on
each request, so a rebuild needs no restart. Traefik sends `/install.sh` and `/downloads/` on the www
host to the api (router `katalog-downloads`).

Try the learner's one-liner against the local stack:

```sh
curl -fsSL https://www.$BASE_DOMAIN/install.sh | head -20     # read it first
curl -fsSL https://www.$BASE_DOMAIN/install.sh | sh
```

The script ends in the guided setup: it replaces itself with `katalog-dev setup --instance
https://www.$BASE_DOMAIN` on your terminal, which logs in through the browser, asks for the base
folder, coding agent, editor and grant, sets a workspace up and starts the agent in it. To try it
without touching your own settings, run it with a throwaway `HOME` (and `KATALOG_INSTALL_DIR`). Other
forms:

```sh
curl -fsSL https://www.$BASE_DOMAIN/install.sh | sh -s -- bob/go-practice      # that workspace, no workspace question
curl -fsSL https://www.$BASE_DOMAIN/install.sh | sh -s -- --no-setup           # only install (also KATALOG_INSTALL_SETUP=0)
curl -fsSL https://www.$BASE_DOMAIN/install.sh | KATALOG_INSTALL_YES=1 sh      # take every default, grant included
```

Without a terminal (CI, `docker build`) setup runs with standard input closed and asks nothing.

Because the stack serves a dev build, its `install.sh` installs `katalog-dev` (next to a production
`katalog`, which it leaves alone) and its `uninstall.sh` removes only `katalog-dev`, its logins, its
`config.json`, its git helper entries and the Codex project entries it marked (`# added by katalog-dev
for …`); the installer's `PATH` line stays while `katalog` is still installed there. It names the
base folders from `config.json` as not touched; `--dry-run` shows all of it first.

Self-update against the stack: install with the one-liner, change some CLI code, run
`development/dev downloads` again, then

```sh
katalog-dev version --check      # names the new version and "katalog-dev update"
katalog-dev update --check       # verifies the signed manifest, downloads nothing
katalog-dev update               # verifies, downloads, checks size and SHA-256, replaces the binary
```

Dev and official binaries never accept each other: a dev build trusts only your dev key and only
`dev-…` versions, an official build only the committed live keys (`backend/internal/cli/trustedkeys/live/`)
and only `v…` versions. `katalog update` from an official binary against the stack fails with
`signature_invalid` naming your dev key id. `backend/scripts/check.sh` fails if an official build
contains the dev-key variable; `test.sh` also runs the CLI tests under `-tags katalogdev` (see
"Backend tests").

`development/dev cli <args>` builds an unstamped `katalog-dev` (version `dev`, trusting your dev
key) for quick runs while you work on the CLI. `go install` works for Katalog developers only;
learners always use the installer.

## Release keys

Official releases are signed by the Katalog project with a **live release key**; instances only host
them. `katalog update` in an official binary accepts a release only if a line of its
`manifest.json.sig` verifies with one of the public keys in `backend/internal/cli/trustedkeys/live/`
(see the `README.md` there).

**The live private key never exists in the development environment**: not in the repository, not in
`development/.env` or any file `development/dev` reads, not in a dev container, and never on a
machine that runs `development/dev`. Nothing in this repository signs with it or asks for it;
`katalog-dist` signs only with the dev key and refuses a dev key equal to a live one.

Creating a key (once per key, offline or with the CI secret store's tooling):

```sh
openssl genpkey -algorithm ed25519 -out katalog-release-1.pem          # private: offline storage or protected CI secret
openssl pkey -in katalog-release-1.pem -pubout -outform DER | tail -c 32 | base64
# → commit as backend/internal/cli/trustedkeys/live/katalog-release-1.pub:
#   a "# Katalog release key 1, created <date> by <who>" line, then the base64 line
```

(The DER form of an Ed25519 public key is a fixed 12-byte header plus the 32 key bytes, hence
`tail -c 32`.) Until the first key is committed, official builds trust no key and `katalog update`
says so.

Signing a release (the future release pipeline, per tag `vX.Y.Z`): build the four binaries without
`katalogdev` and with `-X …/internal/cli.version=vX.Y.Z`, write `SHA256SUMS`, run
`go run ./cmd/katalog-dist manifest <dir>` (keyless), then

```sh
sig=$(openssl pkeyutl -sign -rawin -inkey "$SIG" -in manifest.json | base64 -w0)
printf 'katalog-release-1 %s\n' "$sig" > manifest.json.sig
# check it against the committed public key before publishing:
printf '%s' "$sig" | base64 -d > sig.bin
{ printf '302a300506032b6570032100' | xxd -r -p; grep -v '^#' backend/internal/cli/trustedkeys/live/katalog-release-1.pub | base64 -d; } > pub.der
openssl pkeyutl -verify -rawin -pubin -keyform DER -inkey pub.der -in manifest.json -sigfile sig.bin
```

(`302a…2100` is that 12-byte DER header, put back in front of the committed key.) The private
key of `katalog-release-1` is the GitLab CI/CD variable `SIG`, of type *File* (so `$SIG` is the path
to a temporary file holding the PEM). It must stay *protected*, so that only pipelines on protected
refs (the default branch and `v*` tags) can read it, and *hidden*.
The alternative is signing by hand offline and uploading only `manifest.json.sig`.

**Rotation** is two ordinary releases, so no installed CLI is stranded:

1. Create `katalog-release-2` as above, commit `katalog-release-2.pub`, and sign every release with
   both keys (two lines in `manifest.json.sig`). CLIs trusting either key accept it.
2. After a generous overlap (say six months), delete `katalog-release-1.pub`; keep signing with
   `-1` as well for that release so old CLIs can jump straight to it; then drop the `-1` line.

A CLI that skipped the whole overlap gets `signature_invalid` and reinstalls with `install.sh` once.

**A stolen key**: release at once a version that no longer embeds it (signed with both keys, so every
CLI accepts it), and publish a notice. Whoever holds the stolen key can sign anything for CLIs that
still trust it, but only reaches them through an instance the learner uses (or broken TLS) and only
when the learner runs `katalog update`. There is no online revocation; a learner who installed a
malicious build reinstalls with `install.sh`.

## Git locally

The git service serves repositories over HTTPS at `https://www.$BASE_DOMAIN/git/<handle>/<name>.git`,
authenticated with a PAT. Pushing needs the `git:write` scope, and only the repository owner (or an
admin, for `katalog`-owned ones) may push.

1. Log in as the admin (see above) and create a PAT with the `git:write` scope (see the PAT example
   under "OAuth and tokens locally").
2. Create a repository as the admin. `owner` is a user handle or `katalog`:

   ```
   curl -b jar -X POST https://www.$BASE_DOMAIN/api/v1/admin/repositories \
     -H 'Content-Type: application/json' \
     -d '{"owner":"<handle>","name":"demo","kind":"kata","visibility":"signed_in"}'
   ```

3. Clone and push:

   ```
   git clone https://x:<pat>@www.$BASE_DOMAIN/git/<handle>/demo.git
   cd demo && git commit --allow-empty -m first && git push
   ```

A push by anyone else (for example `alice@example.com` through Dex) is refused with 403.

The repositories live in `development/data/git/`. `dev reset` drops the database but not that
directory, so after a reset delete `development/data/git/` too, or the stale repositories stay on
disk with no row pointing at them.

## Workspaces locally

A workspace is a private repository (kind `workspace`) generated from a persona and an agent
definition. The defaults are the platform repositories `katalog/beginner-coach`,
`katalog/senior-reviewer`, `katalog/socratic-questioner` (personas) and `katalog/claude-code`,
`katalog/codex`, `katalog/opencode` (agents). The api seeds them in the background once it starts
(git hosting must be enabled): `dev logs api` shows `seeded platform default` per repository it
committed to and `platform defaults seeded` once a pass succeeded; failures show as `seeding platform
defaults failed, retrying` (retried every 30 s), and `shipped default invalid, skipped` for a broken
shipped file.

1. Take a PAT with the `katalog` scope for the API and `git:read` for the clone (or `git:write`,
   which implies it; see "OAuth and tokens locally"), as `$PAT`. List the defaults with
   `GET /api/v1/personas` and `GET /api/v1/agents`.
2. Create the workspace:

   ```
   curl -X POST https://www.$BASE_DOMAIN/api/v1/workspaces \
     -H "Authorization: Bearer $PAT" -H 'Content-Type: application/json' \
     -d '{"name":"my-workspace","persona":"beginner-coach","agent":"claude-code"}'
   ```

   The response carries `cloneUrl`.
3. Clone it with the PAT as the password and open it in Claude Code:

   ```
   git clone https://x:$PAT@www.$BASE_DOMAIN/git/<handle>/my-workspace.git
   cd my-workspace && claude
   ```

To change a default persona, clone it as the dev admin (PAT with `git:write`), edit, and push:

```
git clone https://x:$PAT@www.$BASE_DOMAIN/git/katalog/beginner-coach.git
```

From then on shipped updates to that repository are no longer applied (the api logs `shipped update
for katalog/beginner-coach not applied: repository changed since the last seed`); your version stays.

## Seeding the example kata

With the stack up:

```
development/dev seed
```

This publishes `examples/katas/go-worker-pool/` as the platform kata `katalog/go-worker-pool`, tag
`v1.0.0`, through the real flow (create via the api, push to the git service). It talks to the api
and git ports on `127.0.0.1` directly, so there is no certificate to trust. Output on success:

```
title    <the kata's title>
version  v1.0.0
```

A second run prints `already seeded` first. A rejected push prints the hook's `remote: katalog:`
lines, so seed doubles as a check of the publish rules.

No token is needed: seed creates the dev admin `katalog-dev` (role admin, no password) and a fresh
one-day token for it (scopes `katalog git:write`) directly in the dev database, replacing its
earlier `dev seed` token. To use your own admin's token instead, set `DEV_ADMIN_PAT` in
`development/.env` (never commit that file).

## Publishing a kata locally

With a token `$PAT` that has `katalog` and `git:write` (see "OAuth and tokens locally"):

```
curl -X POST https://www.$BASE_DOMAIN/api/v1/katas \
  -H "Authorization: Bearer $PAT" -H 'Content-Type: application/json' \
  -d '{"name":"my-kata"}'
git clone https://x:$PAT@www.$BASE_DOMAIN/git/<handle>/my-kata.git
cd my-kata    # add katalog.yaml, LEARNER.md, ... and commit
git push origin main
git tag v1.0.0 && git push origin v1.0.0
```

The tag push is checked against the kata manifest; a rejection explains why. The kata stays a draft
until its first version is accepted.

## Kata manifest

The kata manifest (`katalog.yaml` or `katalog.json`) is decoded and validated by
`backend/internal/manifest/`; its JSON Schema is `kata-manifest-v1.schema.json` in that package. The
api serves it, anonymously, at `https://www.$BASE_DOMAIN/api/v1/schemas/kata-manifest/v1.json`.

The example kata is `examples/katas/go-worker-pool/`; the manifest tests load it. The schema is
written by hand next to `rules.go`, and the sync test in `schema_test.go` fails when the two
disagree, so change both together.

## Search

`GET /api/v1/search/katas` combines keyword search (PostgreSQL) with semantic search. The semantic
half needs two more services, which only the api talks to:

- `qdrant` stores the vectors (`development/data/qdrant/`).
- `ollama` serves the embedding model `nomic-embed-text` (768 dimensions, OpenAI-compatible
  `/v1/embeddings`; models in `development/data/ollama/`).
- `ollama-pull` is a one-shot service that downloads the model on the first `up` (about 274 MB, once)
  and exits. Until it finishes, embedding calls fail with "model not found" and the api's indexing
  worker backs off and retries.

Both data directories are created by `dev` as you, so nothing in the working tree is root-owned.

Watch indexing:

```sh
development/dev logs api -f
development/dev psql -c 'select * from kata_embeddings'
# Qdrant dashboard: http://127.0.0.1:8283/dashboard
```

Try it (after `development/dev seed`):

```sh
curl 'https://www.katalog.acmealias.org/api/v1/search/katas?q=worker%20pool'
```

To run without semantic search, comment out `KATALOG_EMBEDDINGS_URL` and `KATALOG_QDRANT_URL` in the
api's environment in `development/docker-compose.yml`; search then uses keywords only. The api never
waits for qdrant or ollama, so it also starts with them stopped.

Reindexing everything: admin call `POST /api/v1/admin/search/reindex` (admin only, no body).

## Live events

`GET /api/v1/events` is a server-sent events stream the web UIs listen to. It takes the session
cookie only: anonymous gets 401, a bearer token gets 403 `session_required`. Watch it with the
`katalog_session` cookie value from the browser's developer tools:

```
curl -N --cookie 'katalog_session=…' https://www.$BASE_DOMAIN/api/v1/events
```

You should see `retry: 5000` and `event: hello` at once, then `: ping` every 25 s. Traefik passes
the stream unbuffered; no middleware on the api router touches it.

To trigger an event, `katalog submit` an attempt, or notify by hand (use your user id):

```
development/dev psql -c "NOTIFY katalog_events, '{\"type\":\"attempt.updated\",\"users\":[\"<your user id>\"],\"data\":{\"attempt\":\"<attempt id>\"}}'"
```

Self-hosting notes:

- Turn off response buffering for `/api/v1/events`. nginx honours the `X-Accel-Buffering: no` header
  the api sends; other proxies need configuring.
- Keep idle timeouts above 30 s (the heartbeat is 25 s).
- Do not compress `text/event-stream`.
- Each api process holds one extra database connection for `LISTEN`.

## Workbench VM images

The browser workbench boots disk images built from `vm/` (details: `vm/README.md`).

```sh
development/dev vm-build      # vm/out/<UTC date>-<git sha>/ and vm/out/latest (about 3 min from scratch)
development/dev vm-test       # pins, index and guest contract: boots them twice with unkernel's CLI
```

- Rebuild after changing `vm/` (pins, Dockerfile, guest scripts), the CLI (`backend/`, the image
  carries `katalog` of the same source) or `examples/katas/go-worker-pool` (it warms the go cache).
- The go layer's cache is warmed by running aarch64 binaries under QEMU: the host needs QEMU user
  emulation registered with binfmt_misc (Fedora: `qemu-user-static`; elsewhere once
  `docker run --privileged --rm tonistiigi/binfmt --install arm64`). Without it,
  `WARM=0 development/dev vm-build` builds a cold go layer (the first `go vet` in the browser then
  compiles the standard library: minutes).
- `vm-test` needs no QEMU (unkernel is wasm) and no network in the guest; it pulls `node:26-alpine`
  and the pinned `unkernel` from npm.
- The stack serves the images at `https://www.$BASE_DOMAIN/vm/` (service `vm`, nginx, also on
  `127.0.0.1:${DEV_VM_PORT:-8286}`): `/vm/index.json` of the last build (`no-cache`) and the images
  of the last and the previous build (`immutable`, Range). A new `vm-build` is picked up within 5 s,
  no restart. Check:

  ```sh
  curl -sk https://www.katalog.localhost/vm/index.json
  curl -sk -o /dev/null -w '%{http_code} %{size_download}\n' -r 0-1023 \
    https://www.katalog.localhost/vm/katalog-base-<version>.erofs        # 206 1024
  ```

## Images

- Own images: `harbor.rand0m.me/public/`.
- Traefik: `harbor.rand0m.me/public/traefik:v3.6`.
- Dex: `ghcr.io/dexidp/dex:v2.46.0`.
- Upstream bases (`golang:1.26-alpine`, `postgres:17-alpine`, `node:24-bookworm-slim`,
  `axllent/mailpit:v1.27`, `qdrant/qdrant:v1.20.2`, `ollama/ollama:0.40.18`) come from Docker Hub; harbor.rand0m.me has no Docker Hub proxy yet.

## Open

- Mirror the upstream base images into harbor.rand0m.me (or add a proxy-cache project), then switch
  the compose file over.
