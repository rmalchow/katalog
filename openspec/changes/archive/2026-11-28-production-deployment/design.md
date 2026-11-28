## Context

The development stack (`development/docker-compose.yml`) runs every Go binary from the mounted
source under air (a file watcher that recompiles and restarts on save), the two Angular apps under
`ng serve` (a dev server that rebuilds in memory), and brings its own Traefik, Dex (a local OpenID
Connect provider) and Mailpit (a fake mail server with a web inbox). Production needs the opposite
on every axis: fixed images, no watchers, real mail, a real certificate, and a shared reverse
proxy that already serves a dozen other sites on the same machine.

The server, `vps-euc` (`ssh root@192.168.72.2`, public address `173.212.234.240`, 12 cores,
47 GiB RAM, 253 GB free), keeps each stack in `/docker/<name>` with its own compose file. One
Traefik (v2.11) in `/docker/traefik` serves them all. Three facts about that Traefik shaped this
design:

1. **It runs with `network_mode: host`.** It has no docker network of its own and cannot resolve
   container names. Every other stack publishes its port on `127.0.0.1` and Traefik points at
   `http://127.0.0.1:<port>`. Example, `/docker/traefik/config/config/xpng.yml`:
   `url: "http://127.0.0.1:3010"`, with `/docker/xpng/docker-compose.yml` publishing
   `127.0.0.1:3010:8080`.
2. **Routing comes from a file provider with `watch: true`** on `/docker/traefik/config/config/`.
   A new file there is loaded within seconds, no restart, no effect on other routers. There is no
   docker provider, so docker labels (what the dev stack uses) would be ignored.
3. **Certificates come from two DNS-01 resolvers and nothing else.** DNS-01 means Let's Encrypt
   asks us to publish a TXT record `_acme-challenge.<name>`, proving we control the zone, instead
   of fetching a file over HTTP (HTTP-01). `letsEncrypt` writes that record with an IONOS API key;
   `acmealias` asks the owner's own service to answer it, which needs a one-time CNAME
   `_acme-challenge.ktlg.dev → …` that does not exist yet. There is no HTTP-01 resolver, and adding
   one would change the static config and restart Traefik for every site.

## Goals / Non-Goals

**Goals:** `https://www.ktlg.dev` serving the site, api, MCP and git; images built by one script
and stored in `harbor.rand0m.me/public/`; a repeatable way to copy real katas over.

**Non-Goals:** semantic search in production; OIDC sign-in; CI; serving the admin app *correctly*
under `/admin` (routing is ready, the app-side change is someone else's); running the kata import
(it waits for the owner's confirmation of the list).

## Decisions

### 1. One build script, binaries compiled outside the images

`deployment/build.sh` mirrors `harness/deployment/build.sh` line for line in its interface:
`REGISTRY` (default `harbor.rand0m.me/public`), `TAG` (default the git short sha), `PUSH`,
`LATEST`, targets as arguments (`api mcp git web`, default all). The Go binaries are compiled once
into `deployment/out/bin/` with `CGO_ENABLED=0` (static: no C library needed, so they run on plain
Alpine), and the Go images are three-line `COPY` wrappers whose build context is `deployment/out/`
alone. That keeps the build context tiny (no `development/data/` with its gigabytes of models and
repositories) without a repository-wide `.dockerignore`.

*Dirty trees.* On the day of the first deployment the committed `HEAD` (`08aa192`) carried
migrations only up to `00010`; `00011`–`00017` and a day of archived changes existed only in the
working tree. Building from `HEAD` would have deployed an older product than the one the owner
uses. So the build uses the working tree, and when `git status --porcelain` is non-empty the tag
becomes `08aa192-dirty-202611281419` instead of `08aa192`. A plain sha tag therefore always means
"exactly this commit".

*Rejected:* building inside multi-stage Dockerfiles per binary (three Go compiles with separate
module caches, slower, and harness deliberately moved away from it); `git archive HEAD` as the
source (would deploy the stale commit, see above).

### 2. The CLI build ships inside the api image

The api refuses to start without `KATALOG_DOWNLOADS_DIR` naming a directory (`cli-distribution`
spec), and `/install.sh` answers 503 until that directory holds a complete build. In development
`dev downloads` fills `development/data/downloads/`. In production the build script cross-compiles
the CLI for `linux|darwin × amd64|arm64` with the image tag stamped in as its version, writes
`SHA256SUMS` and `current`, and the api image copies that tree to `/usr/share/katalog/downloads`.
Result, from the live instance:

```
GET https://www.ktlg.dev/api/v1/instance
{"cliVersion":"08aa192-dirty-202611281419","installScript":"https://www.ktlg.dev/install.sh",…}
```

The CLI a learner installs is always the one built from the same source as the server.

*Rejected:* a host volume filled by a separate job (one more moving part, and the version could
drift from the server's).

### 3. One web image, nginx, both apps

harness bakes its SPA into its Go gateway. Katalog's api does not serve static files, and adding
that would be a code change for packaging's sake, so the web image is nginx
(`nginxinc/nginx-unprivileged`, runs as non-root on 8080) with the two builds side by side:

```
/usr/share/nginx/html/    www build      served at /
/usr/share/nginx/admin/   admin build    served at /admin/   (baseHref /admin/ in angular.json)
```

Unknown paths fall back to the right `index.html` (client-side routing: `/katas/smoke/java-optional`
is not a file, the Angular router renders it). Hashed bundles get a one-year immutable cache,
`index.html` gets `no-cache`. One nginx detail matters: a regex location (`~* \.js$`) normally wins
over a prefix location, which would have sent `/admin/main-OIWNRXBH.js` to the www root and a 404;
the admin prefix is therefore `location ^~ /admin/`.

The owner decided the admin app moves from `admin.<domain>` to `www.<domain>/admin`; the change
`admin-path` (archived 2026-11-28) did the app side: `baseHref: /admin/` in `angular.json`, the
api deriving the admin URL from the public URL, and `KATALOG_ADMIN_URL` removed. Production sets
neither `KATALOG_ADMIN_URL` nor `KATALOG_COOKIE_DOMAIN`. nginx answers `/admin` itself and every
unknown path below `/admin/` with the admin `index.html` (prefix kept), and runs with
`absolute_redirect off`: behind Traefik its own redirects would otherwise point at
`http://www.ktlg.dev:8080/…`.

*Rejected:* two web images (twice the node build for no isolation gain); Caddy or a Go static
server (nginx is what the owner's other static sites use, e.g. xpng).

### 4. Compose: per-service environment, loopback ports, own subnet

Following `AGENTS.md`, there is no shared `env_file`. Concretely:

| Variable | postgres | api | mcp | git | web |
|---|---|---|---|---|---|
| `POSTGRES_PASSWORD` (in `KATALOG_DATABASE_URL` for the api) | ✓ | ✓ | | | |
| `KATALOG_INTERNAL_SECRET` | | ✓ | | ✓ | |
| `KATALOG_SMTP_*`, `SMTP_PASSWORD` | | ✓ | | | |

Ports are published as `127.0.0.1:3020` (api), `3021` (mcp), `3022` (git), `3023` (web): free on
the server, next to the `3001`/`3009`/`3010` the other sites use. The compose network takes
`192.168.235.144/28`, the first free block in `/docker/networks.txt` (the owner's subnet register).

Instance settings are *seeds*: the api writes them to `instance_settings` on the very first start
and ignores them afterwards (the admin app edits them). Production seeds `KATALOG_PROFILE=saas`,
`KATALOG_PASSWORD_AUTH=true`, `KATALOG_SELF_SIGNUP=true` (owner: open sign-up). Password accounts
must confirm their address before signing in; that is unconditional in the code
(`identity/auth.go`, `email_unverified`).

### 5. Mail: two files, one variable mapped

The owner wanted the relay settings and the password in separate files: `smtp.env`
(`KATALOG_SMTP_HOST=smtp.ionos.de`, `_PORT=587`, `_TLS=starttls`, `_USERNAME=info@ktlg.dev`,
`_FROM=info@ktlg.dev`) and `smtp-password.env` (`SMTP_PASSWORD=…`). The code reads
`KATALOG_SMTP_PASSWORD`, and compose cannot interpolate a value from an `env_file` into
`environment:` (interpolation sees only the shell and the project `.env`). The api's entrypoint
therefore copies the one variable at exec time:

```
/bin/sh -c 'export KATALOG_SMTP_PASSWORD="${SMTP_PASSWORD:-}"; [ -n "$KATALOG_SMTP_PASSWORD" ] || unset KATALOG_SMTP_PASSWORD; exec /usr/local/bin/api'
```

Unset when empty matters: the config rejects a username without a password, so an empty password
must not count as "set". The sender name "Katalog" the owner asked for is not possible yet:
`KATALOG_SMTP_FROM` must be a bare address (`config.address` rejects `Katalog <info@ktlg.dev>`).

*Rejected:* changing the config to read `SMTP_PASSWORD` (a code change in a shared package for one
deployment's file naming); putting the password in `.env` (the owner explicitly separated it).

### 6. Traefik: one dynamic file, the IONOS resolver

`/docker/traefik/config/config/katalog.yml` (from `deployment/traefik-katalog.example.yml`) holds
five routers on `www.ktlg.dev`/`ktlg.dev` and four services on the loopback ports. Traefik v2
orders routers by rule length, so the long api/mcp/git rules win over the bare `Host()` of
`katalog-web`; `priority: 1` makes that explicit. The apex router redirects to `www.` with the
same `redirectRegex` the dev stack uses.

The certificate covers `ktlg.dev` and `www.ktlg.dev` (no wildcard: there is no other name to
serve) from `letsEncrypt`. The zone is hosted at IONOS (`ns10xx.ui-dns.*`) and the key Traefik
holds turned out to reach it: the first attempt published the TXT record, validated both names and
received the certificate (issuer `Let's Encrypt YR1`, valid to 2027-02-26). One attempt, so no
rate-limit concern, and no staging resolver was needed (adding one would have meant a static
change and a restart).

*Rejected:* `acmealias` (needs the `_acme-challenge` CNAME first; switch later by changing one
line); docker labels (Traefik here has no docker provider); an `admin.` router (owner decision 3).

### 7. Semantic search and OIDC stay off

The api starts and serves with `KATALOG_EMBEDDINGS_URL`/`KATALOG_QDRANT_URL` unset and logs
"semantic search disabled … full-text search still works". Qdrant plus Ollama with the
`nomic-embed-text` model would add two services and ~300 MB of model for a catalogue of about sixty
katas, which keyword search handles well. OIDC: with `KATALOG_OIDC_PROVIDERS` unset the api
configures no providers (`GET /api/v1/auth/providers` → `{"providers":[]}`), which is a clean off
switch, as the owner asked.

### 8. Katas reach production through the product, not the database

Locally there are 1409 katas; after excluding test owners (`e2e-*`, `katalog-e2e`, `star-a`,
`star-b`, `ws-smoke`, `gitbob`, `oauthsmoke`) and `e2e-*` names, 72 remain: 61 published katas by
`smoke` (the dev admin account the owner authored them with, commits by "ruben"), 9 drafts by
`smoke` created today, `alice/wg-check` (a template stub) and `katalog/go-worker-pool` (the
`examples/katas/go-worker-pool` seed).

Copying rows between databases would bypass everything that makes a version trustworthy: the
publish rule (manifest validation on tag push), the sync that derives `search_text`, the short id
draw, the visibility flip from draft to `signed_in`. `deployment/import-katas.sh` instead does what
an author would do, per kata `smoke/java-optional`:

```
POST https://www.ktlg.dev/api/v1/katas {"name":"java-optional","owner":"katalog"}   # 201, draft
git push https://www.ktlg.dev/git/katalog/java-optional.git refs/heads/main:refs/heads/main
git push … refs/tags/v1.0.0   # publish rule validates, sync creates version 1.0.0
git push … refs/tags/v1.0.1
git push … refs/tags/v1.0.2
```

The source is the dev git root (`development/data/git/<repository id>.git`, id looked up in the dev
database). Re-running skips katas that exist and tags already present; `main` is pushed without
force. It is a dry run unless `APPLY=1`. The token travels through a git credential helper and a
curl header file, never in a command line.

*Owner choice pending:* the production owner of these katas. Recommended: the platform account
`katalog` (it exists by default as the platform owner segment, needs an admin's token, and is how
`go-worker-pool` is already published); alternative: the owner's own handle once he has signed up.

## Risks / Trade-offs

- **Harbor was down on the day of the first deploy** (its core, db, portal and jobservice
  containers on the same VPS had exited). The images were built and then copied to the server with
  `docker save | ssh docker load`; pushing them is pending until Harbor runs again. Until then
  `docker compose pull` on the server fails and `up -d` uses the loaded images.
- **Dirty-tree images** are not reproducible from a commit. The tag says so; committing and
  rebuilding gives a clean one.
- **Open sign-up** is live while semantic search, imprint and privacy URLs are not set; the admin
  app can close sign-up.
- **No backup job yet**: README documents the order (dump, then git directory).
