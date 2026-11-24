## Why

Every feature in the MVP (identity, katas, attempts, search, workspaces) needs the same plumbing
first: configuration that is checked at startup, a database layer, schema migrations, and one
consistent shape for the HTTP API. Today `backend/cmd/api` is a stub that only answers `/livez` and
`/readyz`, and `backend/internal/server` reads `KATALOG_LISTEN_ADDR`, `KATALOG_SHUTDOWN_GRACE` and the
log variables ad hoc with `os.Getenv`, silently falling back to a default when a value is garbage
(`KATALOG_LOG_LEVEL=verbose` quietly becomes `info`). Building the plumbing once, before the first
domain feature, keeps every later change about its own domain.

This is change F1 of the foundation split (`docs/proposals/foundation/changes.html`). It depends on
nothing; F2 `identity` builds directly on it.

## What Changes

- **Validated configuration.** Each binary reads its `KATALOG_*` environment variables into one typed
  Go struct (`config.API`, `config.MCP`) at startup. A missing required value or an unparsable one
  stops the process before it listens, and the message names every bad variable at once, not just the
  first. The variables `internal/server` reads today move into that struct, so there is exactly one
  place that touches the environment.
- **Deployment profile.** `KATALOG_PROFILE=saas` or `selfhosted` (default `selfhosted`) only chooses
  default values; every setting it influences stays individually overridable. This is how one code
  base serves the public SaaS and self-hosted instances without forks or build flags. In this change
  the profile influences exactly one default: whether self-signup is on.
- **PostgreSQL through GORM** (the Go ORM the owner chose), every table keyed by a UUIDv7 generated in
  Go.
- **SQL migrations** in `backend/migrations/`, written by hand, embedded in the api binary and applied
  at startup by goose under a PostgreSQL advisory lock (a database-wide mutex, so two api replicas
  starting at once do not both migrate). `KATALOG_MIGRATE=false` turns this off.
- **Instance settings**: the instance's name, whether password login and self-signup are enabled, and
  the imprint/privacy links. Stored in a single database row, seeded from configuration on first
  start, readable without login via `GET /api/v1/instance`.
- **API conventions**: everything under `/api/v1`, JSON bodies with `camelCase` fields, strict request
  decoding (unknown fields are a 400), and one JSON error envelope for every non-2xx answer.
- **Readiness follows the database**: `/readyz` answers 503 while PostgreSQL is unreachable; `/livez`
  stays unconditional.
- **Test helper**: `dbtest.New(t)` gives a test its own freshly migrated PostgreSQL schema, dropped
  when the test ends.

Explicitly not in this change: users, sessions, any auth (F2 `identity`), the profile-visibility
default (F2 adds it as a column when it introduces profiles), an admin UI to edit settings (F6),
production images and the self-host compose file (after the MVP).

## Capabilities

### New Capabilities
- `platform`: configuration and profiles, persistence conventions, migrations, instance settings, API
  conventions (versioning, error envelope, strict decoding), health probes.

### Modified Capabilities

(none)

## Impact

- `backend/internal/config` (new): `Common`, `API`, `MCP`, `InstanceSeed`, `LoadAPI()`, `LoadMCP()`.
- `backend/internal/server`: `Run` takes its listen address, grace period and an optional readiness
  check as arguments instead of reading the environment; `Logger` takes format and level; `Env` is
  removed.
- `backend/internal/db` (new): `Open`, `Model` (UUIDv7 base), `Migrate`; `backend/internal/db/dbtest`
  (new).
- `backend/migrations/`: package `migrations` embedding `00001_instance_settings.sql`.
- `backend/internal/httpx` (new): `WriteJSON`, `ReadJSON`, `Error`, `NotFound`.
- `backend/internal/instance` (new): settings model, `EnsureSeeded`, `Get`, the `GET /api/v1/instance`
  handler.
- `backend/cmd/api`, `backend/cmd/mcp`: load config, and for the api open the database, migrate, seed,
  mount routes.
- New Go dependencies: `gorm.io/gorm`, `gorm.io/driver/postgres`, `github.com/pressly/goose/v3`,
  `github.com/google/uuid`.
- `development/docker-compose.yml`: the api service gets `KATALOG_PROFILE` and
  `KATALOG_INSTANCE_NAME`.
