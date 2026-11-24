## Context

The backend is a Go module (`backend/`, module path `gitlab.rand0m.me/share/katalog/backend`, Go
1.26) with one binary per `cmd/<name>`. Right now `cmd/api` and `cmd/mcp` are stubs built on
`internal/server`, which gives every binary the same skeleton: `/livez`, `/readyz`, structured logs
and a graceful drain on SIGTERM. `server.Run(name, defaultAddr, mux)` reads `KATALOG_LISTEN_ADDR` and
`KATALOG_SHUTDOWN_GRACE` itself, and `server.Logger()` reads `KATALOG_LOG_FORMAT` and
`KATALOG_LOG_LEVEL`, falling back to `info` on an unparsable level without saying so.

The local stack (`development/docker-compose.yml`) already runs PostgreSQL 17 and passes the api
`KATALOG_DATABASE_URL`, plus `KATALOG_PUBLIC_URL` and `KATALOG_SMTP_*` that nothing reads yet. A
second, in-memory PostgreSQL (`postgres-test`, started by `development/dev test`) is reachable as
`KATALOG_TEST_DATABASE_URL` inside the `tools` container that runs `backend/scripts/test.sh`
(`go test -race -count=1 ./...`). `backend/scripts/check.sh` runs `gofmt -l`, `go vet` and
`go mod tidy -diff`. Air (the hot-reloader in the dev stack, `development/air/api.toml`) already
watches `migrations/` and `.sql` files, so a new migration restarts the api.

The foundation proposal fixed a few things this change builds on:

- **Modular monolith.** The api binary holds all domain logic, split into packages with clear
  boundaries (`internal/instance` now, `internal/identity` next). Other binaries (`mcp`, later `git`)
  exist only where something *runs* differently, and they reach data only through the api.
- **One code base, two profiles.** The public SaaS and self-hosted instances run the same binaries;
  what differs is configuration.
- **GORM on PostgreSQL, UUID keys** (owner's decision).

## Goals / Non-Goals

**Goals:**

- A typed, validated configuration per binary, so a typo in an environment variable fails at startup,
  not on the first request that needs it, and not silently.
- One way to touch the database (GORM), one way to change the schema (reviewed SQL files).
- One shape for every API response and error, so the Angular app, the CLI and the MCP server can share
  a tiny client.
- Database-backed tests that are isolated from each other and from development data.

**Non-Goals:**

- Users, sessions, auth of any kind (F2 `identity`).
- The profile-visibility default from the foundation proposal. It only means something once profiles
  exist, so F2 adds it as a column with its own migration.
- An admin UI for instance settings (F6 `admin-app`); here they are only stored and read.
- Production images and the self-host compose file (after the MVP).
- Panic recovery middleware, request logging, metrics. Go's `http.Server` already recovers a panicking
  handler (it logs and closes the connection); nicer handling can come when there are real handlers.

## Decisions

### Configuration: plain environment variables into one struct, no library

`internal/config` declares, per binary, every variable it reads. Fields shared by every binary sit in
an embedded `Common`:

```go
type Common struct {
    ListenAddr    string        // KATALOG_LISTEN_ADDR, default ":8080" (api) / ":8081" (mcp)
    ShutdownGrace time.Duration // KATALOG_SHUTDOWN_GRACE, default 5s, parsed by time.ParseDuration
    LogFormat     string        // KATALOG_LOG_FORMAT, "json" | "text", default "json"
    LogLevel      slog.Level    // KATALOG_LOG_LEVEL, "debug" | "info" | "warn" | "error", default "info"
}

type API struct {
    Common
    DatabaseURL string       // KATALOG_DATABASE_URL, required
    Migrate     bool         // KATALOG_MIGRATE, default true, parsed by strconv.ParseBool
    Profile     Profile      // KATALOG_PROFILE, "saas" | "selfhosted", default "selfhosted"
    Instance    InstanceSeed // first-start seeds, see "Instance settings" below
}

type MCP struct {
    Common
}
```

`config.LoadAPI()` and `config.LoadMCP()` collect *all* problems before failing, joined with
`errors.Join`, so one start tells you every bad variable:

```
config: KATALOG_DATABASE_URL is required
config: KATALOG_PROFILE must be "saas" or "selfhosted", got "sass"
config: KATALOG_MIGRATE must be a boolean, got "maybe"
```

`main` prints that to stderr and exits 1 before creating a logger or listening. An empty value counts
as unset, the same rule `server.Env` uses today, so `KATALOG_PROFILE=` in a compose file means "use
the default".

The implementation is a small unexported collector, roughly `type loader struct{ errs []error }` with
`str`, `required`, `boolean`, `duration`, `oneOf` methods that append to `errs` instead of returning.
Tests use `t.Setenv`; no injectable `getenv` function, because `t.Setenv` already isolates them.

**Only what this change reads.** The compose file already passes the api `KATALOG_PUBLIC_URL` and
`KATALOG_SMTP_HOST/PORT`, and mcp `KATALOG_PUBLIC_URL` and `KATALOG_API_INTERNAL_URL`. None of these
is read by any code in this change, so none is in the struct yet; F2 (public URL, SMTP) and F4 (api
internal URL) add the fields when they add the code that uses them. Declaring them now would mean a
required variable that does nothing, and a validation rule nobody exercises.

**`internal/server` stops reading the environment.** Today `server.Run` reads the listen address and
the grace period, and `server.Logger` the log settings. After this change they are fields of
`config.Common`, and `server` takes them as arguments:

```go
type Options struct {
    Name  string                          // "api", "mcp": the "service" attribute on every log line
    Addr  string
    Grace time.Duration
    Ready func(context.Context) error     // nil: always ready
}
func Run(o Options, mux *http.ServeMux) error
func Logger(format string, level slog.Level) *slog.Logger
```

`server.Env` is deleted (its only callers are inside `server`). `main` now sets the default logger
itself, right after config loads, because the api logs while opening the database and migrating,
before `Run` is called. Before/after for `cmd/api/main.go`:

```go
// before
server.Run("api", ":8080", mux)

// after
cfg, err := config.LoadAPI()
if err != nil { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
slog.SetDefault(server.Logger(cfg.LogFormat, cfg.LogLevel).With("service", "api"))
// … open db, migrate, seed, mount routes …
server.Run(server.Options{Name: "api", Addr: cfg.ListenAddr, Grace: cfg.ShutdownGrace, Ready: sqlDB.PingContext}, mux)
```

This matches the repo rule "each service gets only the environment variables it reads": the struct is
the list. Rejected: `envconfig`/`viper`-style libraries. They add struct tags and file formats we do
not need, and viper in particular merges sources in ways that make "where did this value come from"
hard to answer. Rejected: leaving `server` reading its own variables. Then there would be two places
reading the environment, and an invalid `KATALOG_LOG_LEVEL` would keep being swallowed.

### Profiles choose defaults, nothing else

`KATALOG_PROFILE` is a shortcut, not a mode. In this change it decides exactly one default:

| Setting (env var)                        | `saas` default | `selfhosted` default |
|------------------------------------------|----------------|----------------------|
| self-signup (`KATALOG_SELF_SIGNUP`)      | `true`         | `false`              |

Every other default in this change is the same under both profiles. More rows arrive with the
features that need them (email required, profile visibility default, …).

`KATALOG_SELF_SIGNUP=true` wins over either default. The profile is resolved into plain values inside
`config.LoadAPI()`; `cfg.Profile` is kept only for the startup log line. No code path anywhere asks
"are we the SaaS?"; it asks "is self-signup on?". Rejected: an `if profile == saas` branch in feature
code, which is exactly the fork-by-flag the proposal rules out.

### Self-signup needs password authentication

The foundation proposal says users who sign up themselves get a password account, so self-signup
without password login is meaningless. This change stores both switches, so it is where the rule is
enforced:

- in config: if `KATALOG_PASSWORD_AUTH` resolves to false, the self-signup *default* is false (so
  `KATALOG_PROFILE=saas KATALOG_PASSWORD_AUTH=false` starts fine, with self-signup off); an
  *explicit* `KATALOG_SELF_SIGNUP=true` together with it is an error naming `KATALOG_SELF_SIGNUP`;
- in the schema: `CHECK (password_auth OR NOT self_signup)` on `instance_settings`, so the admin app
  (F6) cannot store the contradiction either.

Rejected: leaving the rule to F2. F2 would then have to cope with rows that already violate it.

### GORM for queries, goose SQL files for the schema

GORM is the data access layer (owner's decision). The schema, however, is written as SQL migration
files in `backend/migrations/`. The directory becomes a Go package:

```go
// backend/migrations/migrations.go
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
```

and `db.Migrate(ctx, sqlDB *sql.DB) error` applies them with goose's provider API:

```go
locker, _ := lock.NewPostgresSessionLocker()
p, _ := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS, goose.WithSessionLocker(locker))
_, err := p.Up(ctx)
```

`lock.NewPostgresSessionLocker` takes a PostgreSQL *session advisory lock* (`pg_advisory_lock`, a
named mutex held by one connection until it releases it or disconnects), so of two api replicas
starting together one migrates and the other waits, then finds nothing to do. Goose records applied
versions in a `goose_db_version` table and runs each SQL file in its own transaction. `cmd/api` calls
`Migrate` before `server.Run`, so the api never answers a request against an unmigrated schema.
`KATALOG_MIGRATE=false` skips the call for operators who want to run migrations as a separate step; if
they then forget, seeding fails on the missing table and the api exits with that error.

Rejected: GORM `AutoMigrate`. It derives DDL from Go structs at runtime, which means the schema change
is never reviewed as a diff, it cannot drop or rename columns, and it silently diverges between
environments. Rejected: golang-migrate. It works, but goose supports embedded files and Go-coded
migrations (useful for data backfills later) with less ceremony. Rejected: a separate `migrate`
binary. One more image for self-hosters, for no gain while the lock makes startup migration safe.

`db.Open(url string, level slog.Level) (*gorm.DB, error)` opens with `gorm.io/driver/postgres` (which
uses pgx underneath) and GORM's built-in `logger.NewSlogLogger(slog.Default(), …)`: slow queries
(over 200 ms) and errors log as warnings, `record not found` is not logged (it is a normal answer),
and at `KATALOG_LOG_LEVEL=debug` every statement is logged. `gorm.Open` pings, so an unreachable
database at startup makes the api exit; compose restarts it (`restart: unless-stopped`) and already
waits for postgres to be healthy first.

### UUIDv7 primary keys, generated in Go

Every table's key is a `uuid`. Values are UUIDv7 (time-ordered: the first 48 bits are a millisecond
timestamp, the rest random), generated in Go by a shared base embedded in every model:

```go
// backend/internal/db/model.go
type Model struct {
    ID        uuid.UUID `gorm:"type:uuid;primaryKey"`
    CreatedAt time.Time
    UpdatedAt time.Time
}

func (m *Model) BeforeCreate(*gorm.DB) error {
    if m.ID == uuid.Nil {
        m.ID = uuid.Must(uuid.NewV7())
    }
    return nil
}
```

Example: `0193a6f2-5c1e-7b3a-9f4d-2e8c1a7b6d05`. The `7` opening the third group is the version;
the first twelve hex digits are the creation time.

Why v7 over random v4: inserts land at the end of the primary-key index instead of at random pages,
and IDs sort by creation time, which is handy for cursors later. Why in Go rather than a database
default: the object knows its ID before the insert, so related rows can be built in one transaction
without a round trip. Rejected: `gorm.Model`. It uses a `uint` auto-increment ID and adds a
`DeletedAt` column that turns every delete into a hidden soft delete, which conflicts with "make
deletion real" from the foundation proposal.

### Instance settings: one database row, seeded from configuration

Settings an admin should be able to change at runtime live in a single-row table. The first
migration, `backend/migrations/00001_instance_settings.sql`:

```sql
-- +goose Up
CREATE TABLE instance_settings (
    id            uuid        PRIMARY KEY,
    singleton     boolean     NOT NULL DEFAULT true UNIQUE CHECK (singleton),
    name          text        NOT NULL,
    password_auth boolean     NOT NULL,
    self_signup   boolean     NOT NULL,
    imprint_url   text        NOT NULL DEFAULT '',
    privacy_url   text        NOT NULL DEFAULT '',
    created_at    timestamptz NOT NULL,
    updated_at    timestamptz NOT NULL,
    CHECK (password_auth OR NOT self_signup)
);

-- +goose Down
DROP TABLE instance_settings;
```

`singleton` is the usual trick for "at most one row": it can only be `true` and must be unique, so a
second row cannot exist. The Go struct does not have the field; the database default fills it. The
table keeps a UUID `id` like every other table, so the convention has no exception.

The seeds, in `config.InstanceSeed`:

| Field          | Env var                  | Default                         | Validation              |
|----------------|--------------------------|---------------------------------|-------------------------|
| `Name`         | `KATALOG_INSTANCE_NAME`  | `Katalog`                       | —                       |
| `PasswordAuth` | `KATALOG_PASSWORD_AUTH`  | `true`                          | boolean                 |
| `SelfSignup`   | `KATALOG_SELF_SIGNUP`    | profile (table above), see rule | boolean; needs password |
| `ImprintURL`   | `KATALOG_IMPRINT_URL`    | empty                           | absolute http(s) URL    |
| `PrivacyURL`   | `KATALOG_PRIVACY_URL`    | empty                           | absolute http(s) URL    |

`instance.EnsureSeeded(ctx, gdb, seed)` inserts a row built from the seed with
`INSERT … ON CONFLICT (singleton) DO NOTHING` (GORM: `clause.OnConflict{Columns: singleton,
DoNothing: true}`). If a row exists, nothing changes. Two replicas seeding at once cannot create two
rows: the second insert hits the unique `singleton` and does nothing. After that the database is the
truth; the env values are only first-start seeds. `instance.Get(ctx, gdb)` reads the row.

Worked example, two starts of the dev stack:

1. Fresh volume, compose sets `KATALOG_PROFILE=saas`, `KATALOG_INSTANCE_NAME=Katalog (dev)`. Startup
   migrates, then seeds `name='Katalog (dev)', password_auth=true, self_signup=true`.
2. The owner edits compose to `KATALOG_INSTANCE_NAME=Kata Dojo` and restarts. The row exists, so the
   name stays `Katalog (dev)`. The startup log line says so:
   `msg="instance settings" name="Katalog (dev)" passwordAuth=true selfSignup=true note="stored in the database; KATALOG_* seeds apply only on first start"`.
   `development/dev reset` (fresh volume) or, later, the admin app changes it.

Secrets never go in this table. OIDC provider client secrets (F2) stay in configuration.

`GET /api/v1/instance` returns the public part, which the sign-in page needs to decide which buttons
to show:

```json
{ "name": "Katalog", "passwordAuth": true, "selfSignup": false, "legal": { "imprint": "", "privacy": "" } }
```

It reads the row on every request; there is no cache, because one primary-key read per page load is
nothing, and a cache would need invalidation once F6 edits the row.

Rejected: all settings in env only. Then every change needs a restart and a redeploy, and the admin
app could only display, never edit. Rejected: warning at startup for every seed that differs from the
stored value (the earlier draft). Once an admin changes a setting in F6, that warning fires on every
restart for a value nobody set in env, and telling "explicitly set" from "default" needs extra
bookkeeping in config. Logging the effective stored values once, with the note above, answers the
operator's question ("why didn't my env change apply?") without either problem.

### API conventions

- Everything under `/api/v1`. A breaking change gets `/api/v2` beside it.
- JSON bodies, `camelCase` fields.
- One error envelope for every non-2xx response:

  ```json
  { "error": { "code": "not_found", "message": "not found" } }
  ```

  `code` is a stable, machine-readable string; `message` is for humans and may change. Codes in this
  change: `bad_request` (400), `not_found` (404), `internal` (500). Later changes add their own
  (`unauthorized`, `forbidden`, `conflict`, …). A 500 always carries the fixed message
  `internal error`; the real error goes to the log, never to the client.
- Routing with the standard library `http.ServeMux` method patterns (`"GET /api/v1/instance"`).
  Rejected: chi/echo/gin. Go 1.22's mux covers methods and path parameters, and middleware is a plain
  `func(http.Handler) http.Handler`.
- A catch-all `mux.HandleFunc("/api/v1/", httpx.NotFound)` turns every unknown path into the envelope
  instead of the mux's plain-text `404 page not found`. Side effect, checked against the Go 1.26 mux:
  a known path with the wrong method (`POST /api/v1/instance`) also lands in the catch-all and answers
  `404 not_found`, not `405`, because the more general `/api/v1/` pattern matches any method.
  Accepted for now: clients never send wrong methods on purpose, and producing a proper 405 envelope
  needs a method-aware lookup we would have to write ourselves.

`internal/httpx` holds the helpers:

```go
func WriteJSON(w http.ResponseWriter, status int, v any)                   // Content-Type: application/json
func ReadJSON(w http.ResponseWriter, r *http.Request, v any) error         // strict, see below
func Error(w http.ResponseWriter, status int, code, message string)        // the envelope
func NotFound(w http.ResponseWriter, r *http.Request)                      // Error(w, 404, "not_found", "not found")
func Internal(w http.ResponseWriter, err error)                            // logs err, Error(w, 500, "internal", "internal error")
```

`ReadJSON` is the trust boundary for every request body: it wraps the body in `http.MaxBytesReader`
(1 MiB), decodes with `DisallowUnknownFields`, and rejects trailing data after the first JSON value
(`{"a":1}{"b":2}`). On any of these it returns an error whose message is safe to show; the handler
answers `Error(w, 400, "bad_request", err.Error())`. No endpoint in this change reads a body, so
`ReadJSON` is covered by its unit tests until F2 uses it.

### Readiness depends on the database

`server.Options.Ready` is called by `/readyz` with the request context bounded to 2 seconds; an error
answers 503 `not ready`, nil answers 200 `ok`. The api passes a function that pings the database
(`sqlDB.PingContext`), so `/readyz` returns 503 while PostgreSQL is down and the compose health check
(`wget http://127.0.0.1:8080/readyz`) and Traefik see it. mcp passes nil and is always ready. `/livez`
stays unconditional: a down database is not a reason to restart the process. Probes stay plain text
and outside `/api/v1`; they are for orchestrators, not API clients.

### Isolated test databases

`dbtest.New(t) *gorm.DB` (package `internal/db/dbtest`):

1. reads `KATALOG_TEST_DATABASE_URL`; if empty, `t.Skip("KATALOG_TEST_DATABASE_URL not set")`;
2. creates a schema named from the test, e.g. `TestEnsureSeeded/keeps_stored` becomes
   `t_testensureseeded_keeps_stored_3f9a2c` (lowercased, non-`[a-z0-9_]` replaced by `_`, cut so the
   whole name stays within PostgreSQL's 63-character identifier limit, plus a random hex suffix);
3. opens a GORM connection whose URL carries `search_path=<schema>` (pgx passes unknown URL query
   parameters to the server as session settings, so every table, including `goose_db_version`, lands
   in that schema);
4. runs `db.Migrate` into it;
5. registers `t.Cleanup` to close the connection and `DROP SCHEMA … CASCADE`.

Tests in different packages run in parallel processes without seeing each other's rows. The goose
advisory lock is database-wide, so concurrent `dbtest.New` calls migrate one after another; with one
tiny migration that costs milliseconds. Skipping without the variable means `go test ./...` on a
laptop without the stack still runs the pure unit tests; `development/dev test` always sets it.

Rejected: one database per test (`CREATE DATABASE`). Slower, and needs the `CREATEDB` privilege.
Rejected: transactions rolled back per test. They break as soon as code under test opens its own
transaction, and they hide the concurrent-seed case, which needs two real connections.

## Risks / Trade-offs

- [Migrations run at startup; a bad migration blocks the api from starting] → migrations are reviewed
  SQL, each file in its own transaction; `KATALOG_MIGRATE=false` lets an operator run them separately.
- [GORM hides SQL, which makes slow queries less visible] → GORM's logger is wired to slog with
  slow-query warnings; complex queries (search) may use raw SQL through GORM.
- [Settings in two places (env seeds, database truth) can confuse an operator who changes an env var
  later and sees no effect] → the api logs the effective stored settings at startup with a note that
  seeds apply only on first start.
- [A CI job without `KATALOG_TEST_DATABASE_URL` would silently skip every database test] → there is no
  CI file yet; when it is added it must provide the variable (noted for the packaging work).
- [`POST /api/v1/instance` answers 404 instead of 405] → accepted, see API conventions.

## Migration Plan

Nothing to migrate: no data exists yet. The first migration creates `instance_settings`. Existing dev
databases are empty apart from that; the first `dev up` after this change migrates and seeds.

## Open Questions

None blocking. Decided here in the owner's absence (each recorded above):
`server` stops reading the environment; config declares only variables read in this change;
self-signup rule enforced in config and schema; startup logs stored settings instead of diff
warnings; wrong method answers 404; dev compose uses `KATALOG_PROFILE=saas`.
