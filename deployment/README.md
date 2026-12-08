# Production deployment

Two pieces: `build.sh` turns the repository into images, `docker-compose.yml` runs them.
Secrets live only in untracked files next to the compose file (`.env`, `smtp.env`,
`smtp-password.env`), each with a committed `*.example`.

The live instance is https://www.ktlg.dev on `vps-euc` (`ssh root@192.168.72.2`), stack in
`/docker/katalog`, routed by `/docker/traefik/dynamic/katalog.yml`
(from `traefik-katalog.example.yml`).

## Build

Production runs images that CI built from a pushed commit (see [CI](#ci)); building by hand is for
trying an image locally.

```sh
deployment/build.sh                 # api mcp git relay web, tagged :<TAG> and :latest
deployment/build.sh api             # a subset
DRY_RUN=1 deployment/build.sh       # print the tag and the image refs, build nothing
PUSH=1 deployment/build.sh          # push to $REGISTRY: refused on a dirty working tree
```

Knobs: `REGISTRY` (default `harbor.rand0m.me/public`), `TAG` (default `CI_COMMIT_SHORT_SHA` in
CI, else the git short sha, with `-dirty-<UTC time>` appended when the working tree has
uncommitted or untracked changes), `PUSH` (default 0), `LATEST` (default 1), `EXTRA_TAGS`
(further tags, space-separated), `DRY_RUN`, `ALLOW_DIRTY_PUSH`.

`PUSH=1` on a dirty tree (or where git cannot tell) stops before building, lists the changes and
exits 1, even with an explicit `TAG`. `ALLOW_DIRTY_PUSH=1` overrides it for a deliberate one-off
and prints a warning; such an image keeps its `-dirty-` tag unless `TAG` says otherwise.

| Image | What |
|---|---|
| `katalog-api` | `cmd/api` plus the CLI build of the same commit (four platforms, `SHA256SUMS`, `current`) as `KATALOG_DOWNLOADS_DIR`, so `/install.sh` works with no volume |
| `katalog-mcp` | `cmd/mcp` |
| `katalog-git` | `cmd/git` plus `git` and `git-daemon` (`git http-backend`) |
| `katalog-relay` | `cmd/relay`, the browser workbench's network relay |
| `katalog-web` | nginx serving the `www` app at `/` and the `admin` app at `/admin/` (its base href `/admin/` comes from `angular.json`) |

All five are targets of `deployment/Dockerfile`, built with the repository root as context
(narrowed by `Dockerfile.dockerignore` to `backend/`, `frontend/` and `deployment/web/`). Its
`gobuild` stage compiles the Go binaries once (static, `CGO_ENABLED=0`) for the four Go targets;
`webbuild` builds both Angular apps. So building needs only docker with BuildKit and git, no
Go or Node toolchain; CI runs it on the `harbor.rand0m.me/public/ci-tools` image.

## Run

```sh
cd /docker/katalog
cp .env.example .env && chmod 600 .env          # fill POSTGRES_PASSWORD, KATALOG_INTERNAL_SECRET:
                                                # openssl rand -hex 32, each
cp smtp.env.example smtp.env                    # mail relay settings (api only)
cp smtp-password.env.example smtp-password.env  # SMTP_PASSWORD=... (api only), chmod 600
mkdir -p data/postgres data/git && chown 1000:1000 data/git
docker compose pull && docker compose up -d
```

The api migrates the database on start (`KATALOG_MIGRATE`, default true) and seeds the platform
personas and agents. Every port is published on `${KATALOG_BIND}` (`127.0.0.1` by default; api 3020, mcp 3021, git 3022,
web 3023, relay 3024, vm 3025). On vps-euc it is `KATALOG_BIND=10.254.0.1`, the host-only interface `proxy0` that only Traefik's
bridge (and the host) can reach; Traefik routes to `http://10.254.0.1:3020`–`3025`. Anything on the host uses
those addresses too, not `127.0.0.1`. Traefik routes `www.ktlg.dev` by path:

| Path | Service |
|---|---|
| `/api…`, `/oauth/…`, `/.well-known/oauth-*`, `/k/…`, `/install.sh`, `/uninstall.sh`, `/downloads/…` | api |
| `/mcp` | mcp |
| `/git/…` | git |
| `/relay/…` | relay |
| everything else, including `/admin/` | web |

`/admin`, `/admin/` and every unknown path below it get the admin app's `index.html`; the prefix
is not stripped, and the admin app calls `/api` on the same host. `ktlg.dev` redirects to
`www.ktlg.dev`. There is no `admin.` host: the api derives the admin URL itself
(`/api/v1/instance` → `urls.admin = https://www.ktlg.dev/admin`). Do not set `KATALOG_ADMIN_URL`
(removed; the api warns when it is set) or `KATALOG_COOKIE_DOMAIN` (one host needs no domain cookie). The certificate (ktlg.dev +
www.ktlg.dev) comes from Traefik's `letsEncrypt` resolver, DNS-01 at IONOS where the zone lives.

What production leaves out, on purpose:

- **Semantic search** (Qdrant + Ollama): without `KATALOG_EMBEDDINGS_URL`/`KATALOG_QDRANT_URL` the
  api uses keyword search only. To add it, run both services and set the four `KATALOG_EMBEDDINGS_*`
  and `KATALOG_QDRANT_URL` as in `development/docker-compose.yml`.
- **OIDC**: `KATALOG_OIDC_PROVIDERS` is unset, so only password sign-up and sign-in exist.

Instance settings (`KATALOG_SELF_SIGNUP=true`, `KATALOG_PASSWORD_AUTH=true`, name, profile
visibility) are seeds: they apply on the first start only, after that they live in the database and
change in the admin app. Email confirmation is always required for password accounts.

## Workbench relay

The relay (`cmd/relay`) carries the network of the Linux machine that "Open in browser" runs in the
learner's tab: one WebSocket per tab at `wss://www.ktlg.dev/relay/wisp`, and inside it the TCP
connections of the machine. It reaches Katalog only through the api with the learner's session,
so it gets neither the database password nor `KATALOG_INTERNAL_SECRET`.

Outside Katalog the machine reaches only port 443 of the hosts on an allowlist, and only when they
resolve to public addresses. Without `KATALOG_RELAY_EGRESS` the list is Claude Code's
(`api.anthropic.com`, `console.anthropic.com`, `platform.claude.com`, `claude.ai`, `*.claude.ai`,
`claude.com`), the Go module proxy (`proxy.golang.org`, `sum.golang.org`, `storage.googleapis.com`),
Alpine's mirror (`dl-cdn.alpinelinux.org`) and the package registries katas install from (`pypi.org`,
`files.pythonhosted.org`, `repo.maven.apache.org`, `repo1.maven.org`, `registry.npmjs.org`, `crates.io`, `index.crates.io`, `static.crates.io`). To change it, set the whole list in `.env`, comma
separated, `*.` for subdomains:

```sh
KATALOG_RELAY_EGRESS=api.anthropic.com,*.claude.ai,proxy.golang.org,sum.golang.org,registry.npmjs.org
```

and recreate the relay (`docker compose up -d relay`). It logs the effective list at start, and
one line per closed connection (user, host, port, bytes, close reason; never contents or tokens):
`docker compose logs relay | grep 'stream closed'`.

## Workbench VM images

`katalog-vm` serves the disk images of the in-browser workbench at `https://www.ktlg.dev/vm/`
(`vm/README.md`): `/vm/index.json` (`no-cache`) names the current build, `/vm/katalog-*-<version>.erofs`
are its images and those of the build before (`immutable`, Range requests), so tabs that loaded the
previous index keep working after an update. The image has no state; `deployment/build.sh` builds it
(target `vm`: `vm/build.sh`, `vm/test.sh`, then nginx with the files, about 450 MB per build) and
takes the previous build's files from the last `katalog-vm:latest`. Check after an update:

```sh
curl -sI https://www.ktlg.dev/vm/index.json | grep -i cache-control        # no-cache
curl -s -o /dev/null -w '%{http_code} %{size_download}\n' -r 0-1023 \
  "https://www.ktlg.dev/vm/$(curl -s https://www.ktlg.dev/vm/index.json | sed -n 's/.*"file":"\(katalog-base-[^"]*\)".*/\1/p')"   # 206 1024
```

## Mail

The api is the only service that sends mail. `smtp.env` holds `KATALOG_SMTP_HOST`, `_PORT`, `_TLS`,
`_USERNAME`, `_FROM`; the password is `SMTP_PASSWORD` in `smtp-password.env`, and the api's
entrypoint copies it to `KATALOG_SMTP_PASSWORD`, which is what the code reads. After changing either
file, recreate the api (a plain `restart` does not re-read env files):

```sh
cd /docker/katalog && docker compose up -d --force-recreate api
```

Without `KATALOG_SMTP_HOST` the api writes each email (including the confirmation link) to its log:
`docker compose logs api | grep 'no SMTP'`.

## First admin

The first admin comes from `KATALOG_BOOTSTRAP_ADMINS` (api only): an address listed there
becomes admin when it signs in with a confirmed address, as long as no active admin exists.

1. In `/docker/katalog/.env` set `KATALOG_BOOTSTRAP_ADMINS=<owner address>` and run
   `docker compose up -d api` (on ktlg.dev this is already set).
2. Sign up at https://www.ktlg.dev/signup with exactly that address.
3. Confirm it through the link in the email.
4. Sign in: the account is now admin.

Once an admin exists the setting does nothing more; further admins are promoted in the admin app.
Fallback without a restart:

```sh
cd /docker/katalog
docker compose exec postgres psql -U katalog -d katalog \
  -c "update users set role = 'admin' where handle = '<handle>'"
```

## AI

AI is **off** until an admin configures a provider; nothing is sent to a language model before that.
The api is the only service that talks to the provider and the only one that gets the files below.

1. **Choose a provider.** Two protocols cover them: `openai` (any OpenAI-compatible
   `/chat/completions`: OpenRouter, OpenAI, a self-hosted Ollama or vLLM) and `anthropic` (the
   Anthropic Messages API). There is no default provider or model; the ids below are examples.
2. **Set a spend limit at the provider** too. The instance's monthly budget is soft by the jobs already
   running when it is reached; the provider's own limit is the outer guard.
3. **Secrets key.** `cp secrets-key.env.example secrets-key.env`, fill `KATALOG_SECRETS_KEY` with the
   output of `openssl rand -base64 32`, then `docker compose up -d --force-recreate api`. It encrypts the
   provider key stored in the database (AES-256-GCM). There is no rotation: if it is lost or changed, the
   stored key becomes unreadable (the AI page says so, jobs wait) and the admin enters the provider key
   again. Without the file the key field in the admin app is disabled; a key from `ai.env` still works.
   Never reuse the development stack's `KATALOG_SECRETS_KEY` (a public, dev-only placeholder in
   `development/docker-compose.yml`): production always uses the operator's own key.
4. **Configure** at https://www.ktlg.dev/admin/ai: protocol, base URL, ordered models per task (the first
   is used, the rest are fallbacks at the same provider), prices, data policy, features, quotas and the
   monthly budget (admins are notified at the warning threshold, 80 % by default, and at 100 %). The key
   is write-only: after saving, the page only shows "ends in …4f2a". **Test connection** calls each model
   once with the form's current values. Changes apply without a restart; every change is in the page's
   history.
5. **Environment overrides (optional).** Any setting can be pinned in `ai.env` (copy `ai.env.example`):
   a set `KATALOG_AI_*` variable wins over the admin app, which shows the field locked "Set by
   environment". Inconsistent variables (a model without `KATALOG_AI_PROVIDER`, `openai` without
   `KATALOG_AI_BASE_URL`, an unparsable value) stop the api at start-up naming each variable. Recreate the
   api after editing the file.

Example 1, OpenRouter (as `ai.env`, or the same values in the form):

```sh
KATALOG_AI_PROVIDER=openai
KATALOG_AI_PROVIDER_NAME=OpenRouter
KATALOG_AI_BASE_URL=https://openrouter.ai/api/v1
KATALOG_AI_MODEL_REVIEW=anthropic/claude-sonnet-5.5,anthropic/claude-opus-5.5   # tried in order
KATALOG_AI_MODEL_CHECK=anthropic/claude-haiku-5.5
KATALOG_AI_DATA_POLICY=zdr
KATALOG_AI_TIMEOUT=120s
KATALOG_AI_MAX_INPUT_TOKENS=60000
```

Example 2, Anthropic direct (base URL defaults to `https://api.anthropic.com`):

```sh
KATALOG_AI_PROVIDER=anthropic
KATALOG_AI_MODEL_REVIEW=claude-sonnet-5-5
KATALOG_AI_MODEL_CHECK=claude-haiku-5-5
KATALOG_AI_DATA_POLICY=no_training
```

Further variables: `KATALOG_AI_PRICES` (JSON, US dollars per million tokens, e.g.
`{"claude-sonnet-5-5":{"input":2,"cachedInput":0.1,"output":10}}`), `KATALOG_AI_REVIEW_MODE`
(`off`, `on_request`, `on_submit`), `KATALOG_AI_KATA_CHECKS`, `KATALOG_AI_REVIEWS_PER_USER_DAY`,
`KATALOG_AI_REVIEWS_PER_SUBMISSION`, `KATALOG_AI_CHECKS_PER_AUTHOR_DAY`, `KATALOG_AI_BUDGET_USD` (a
decimal, or `none` for "no cap, locked"), `KATALOG_AI_BUDGET_DAILY_USD` (the same for a UTC day; with a
provider-side daily limit set it a little below that limit, so Katalog stops first with its own message),
`KATALOG_AI_BUDGET_WARN_PERCENT` (one threshold for both caps), `KATALOG_AI_CALLS_PER_MINUTE` (1–600, all api
processes together, default 20), `KATALOG_AI_CALLS_PER_JOB` (1–100, over a job's retries, repairs and fallback
models, default 12), `KATALOG_AI_ESCALATE_REVIEW` and `KATALOG_AI_ESCALATE_CHECK` (one model id that
re-runs a low-confidence review or publish check once, or `none` for "off, locked"; add its prices),
`KATALOG_AI_API_KEY`. The budget and call-limit variables, and an escalation
variable set to `none`, do not require `KATALOG_AI_PROVIDER`.

**Data policy** (`none`, `no_training`, `zdr`) is enforced per request only by OpenRouter (the request
then routes only to providers that do not collect data, or only to zero-data-retention endpoints). For
Anthropic and other OpenAI-compatible backends it is your statement about your account's terms: it is
disclosed, not sent.

**Disclosure.** The public page https://www.ktlg.dev/legal/ai ("AI on this instance", linked from every
page's footer) shows the provider, the models, the data policy and what is sent per feature, from the
`ai` block of `GET /api/v1/instance`. Name the provider in the instance's privacy page as well.

## Katas from the development stack

`import-katas.sh <list-file>` copies katas from the local dev stack to an instance through the
product's own paths: it creates each kata with `POST /api/v1/katas`, pushes `main`, then pushes each
version tag in ascending order, so the instance's publish rule validates every version and its sync
creates the rows. Dry run by default; `APPLY=1` changes the target. It needs `KATALOG_IMPORT_PAT`, a
token on the target with scopes `katalog git:write` (an admin's, for `TARGET_OWNER=katalog`).
Re-runnable: existing katas and tags are skipped. See the header of the script for every knob.

## State and backup

Everything persistent is under `data/`: `postgres/` and `git/` (bare repositories named by
repository id). Dump the database first, then copy `git/`: a repository only ever gains objects,
so a copy taken after the dump holds everything the dump references.

```sh
docker compose exec -T postgres pg_dump -U katalog katalog | gzip > katalog-$(date +%F).sql.gz
```

## CI

`.gitlab-ci.yml` runs for merge requests, on `main` after a merge, and for release tags `vX.Y.Z` (work happens on branches from `main`; pushing a branch alone starts no pipeline):

| Stage | Job | What | When |
|---|---|---|---|
| check | `backend:check` | `backend/scripts/check.sh` (gofmt, vet, `go mod tidy -diff`) | always |
| check | `backend:test` | `backend/scripts/test.sh` against a `postgres:17-alpine` service | always |
| check | `frontend:check` | `frontend/scripts/check.sh` (both apps: build, unit tests) | always |
| check | `openspec:validate` | `openspec validate --all --strict` | always |
| publish | `images` | `deployment/build.sh` (pushes only on main and tags; MRs build with `PUSH=0`) | MRs, `main`, tags `vX.Y.Z`; after every check passed |

Tags pushed for each of `katalog-api`, `-mcp`, `-git`, `-relay`, `-web`, `-vm`:

| Ref | Tags |
|---|---|
| merge request | nothing pushed (build only) |
| default branch | `:<short sha>`, `:latest` |
| tag `v1.2.0` | `:<short sha>`, `:v1.2.0` |

`<short sha>` is GitLab's `CI_COMMIT_SHORT_SHA` (8 characters, e.g. `08aa192c`), the same as the
commit column on the pipeline page. The CLI inside the api image is stamped with it too.

The `vm` target warms the Go layer's build cache by running aarch64 programs, which needs QEMU binfmt
on the runner's Docker host. The job sets `VM_BINFMT=1`: `deployment/build.sh` registers it with a
privileged `tonistiigi/binfmt --install arm64` when it is missing (until the host reboots). Merge
requests set `ALLOW_COLD=1` instead, which builds a cold go layer rather than fail; nothing is pushed
there. On `main` and tags a missing QEMU fails the job rather than publish a cold layer.

Requirements on the GitLab side: runners tagged `shared` with the host's Docker socket mounted,
and the file variable `CONFIG_JSON` (a Harbor robot account's `config.json` with push rights on
`public`). If `CONFIG_JSON` is protected, `main` must be a protected branch and `v*` protected tags,
or the `images` job fails at `cp "$CONFIG_JSON"`.

## Update

Production is never built on the laptop and never deployed by CI. To deploy:

1. Pick a commit whose pipeline is green and whose `images` job ran (pipeline page, or
   `katalog-api:<short sha>` exists in Harbor). Note its short sha, e.g. `08aa192c`.
2. On the server:

   ```sh
   cd /docker/katalog
   cp .env .env.bak-$(date +%F)                  # the previous TAG is the rollback
   sed -i 's/^TAG=.*/TAG=08aa192c/' .env
   docker compose pull && docker compose up -d
   ```

3. Verify:

   ```sh
   docker compose ps                              # every service running/healthy, images :08aa192c
   docker compose logs --since 5m api | grep -iE 'error|migrat'
   curl -fsS https://www.ktlg.dev/api/v1/instance >/dev/null && echo api ok
   curl -fsS https://www.ktlg.dev/install.sh | grep -m1 08aa192c   # CLI of this build
   curl -fsS https://www.ktlg.dev/uninstall.sh | head -1           # uninstaller: #!/bin/sh
   curl -fsSI https://www.ktlg.dev/ | head -1     # web: 200
   curl -fsSI https://www.ktlg.dev/admin/ | head -1
   ```

   Then sign in once in a browser.

Rollback: put the previous `TAG` back (from the `.env.bak-*` copy) and run the same
`docker compose pull && docker compose up -d`. Migrations only move forward, so rolling back past a
migration needs the database dump from before the update (see State and backup).

Avoid `TAG=latest` in production: it names no commit, and `docker compose pull` would move the
stack to whatever the default branch built last.

Later option, not set up: a manual `deploy` job in the pipeline that does step 2 over SSH. It needs
an SSH key and the host key as CI variables, which is why it is left out for now.
