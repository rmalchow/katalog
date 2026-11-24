All paths are relative to the repository root. Each group ends green: `development/dev check` and
`development/dev test` pass. Groups 1–4 touch disjoint files and can run in parallel; 5 needs 1, 3
and 4; 6 needs all.

## 1. Configuration (`backend/internal/config/`)

- [x] 1.1 `backend/internal/config/config.go`: unexported error-collecting loader (`str`, `required`, `boolean`, `duration`, `oneOf`, absolute-http(s)-URL check), empty value = unset; `Profile` type with `ProfileSaaS`/`ProfileSelfhosted`
- [x] 1.2 Same file: `Common` (listen addr, shutdown grace, log format, `slog.Level`), `InstanceSeed`, `API`, `MCP`; `LoadAPI()` (listen default `:8080`) and `LoadMCP()` (`:8081`) returning `errors.Join` of `config: …` messages
- [x] 1.3 Profile resolution in `LoadAPI`: self-signup default = profile default (`saas` true, `selfhosted` false) AND password auth; explicit `KATALOG_SELF_SIGNUP=true` with password auth off is an error naming `KATALOG_SELF_SIGNUP`
- [x] 1.4 `backend/internal/config/config_test.go` (`t.Setenv`): missing `KATALOG_DATABASE_URL`; `KATALOG_PROFILE=sass` + `KATALOG_MIGRATE=maybe` names both; defaults with only the DB URL; `saas` default self-signup; explicit override under `selfhosted`; `saas` + password off gives self-signup off; explicit conflict errors; bad log level and bad imprint URL error

## 2. Server options (`backend/internal/server/`, call sites in `backend/cmd/`)

- [x] 2.1 `backend/internal/server/server.go`: `Options{Name, Addr, Grace, Ready}`, `Run(o Options, mux)`; no env reads, no `slog.SetDefault`; delete `Env`; `Logger(format string, level slog.Level)`
- [x] 2.2 `/readyz`: call `Ready` (if non-nil) with the request context bounded to 2s; error → 503 `not ready\n`, else 200 `ok\n`; `/livez` unchanged
- [x] 2.3 `backend/internal/server/server_test.go`: drop `TestEnv`; readyz 200 with nil and passing `Ready`, 503 with failing `Ready`; livez 200 regardless (test the handler, not `Run`)
- [x] 2.4 `backend/cmd/api/main.go`, `backend/cmd/mcp/main.go`: mechanical update to the new signature (hard-coded defaults are fine here; group 6 wires config)

## 3. API helpers (`backend/internal/httpx/`)

- [x] 3.1 `backend/internal/httpx/httpx.go`: `WriteJSON`, `Error` (envelope `{"error":{"code","message"}}`), `NotFound`, `Internal(w, err)` (logs err via slog, writes 500 `internal` / `internal error`)
- [x] 3.2 Same file: `ReadJSON(w, r, v)` with `http.MaxBytesReader` 1 MiB, `DisallowUnknownFields`, reject trailing data; returns a client-safe error
- [x] 3.3 `backend/internal/httpx/httpx_test.go`: envelope shape and Content-Type; unknown field, trailing value, oversized body each rejected; valid body decodes; `Internal` does not leak the error text

## 4. Persistence (`backend/go.mod`, `backend/go.sum`, `backend/internal/db/`, `backend/migrations/`)

- [x] 4.1 `backend/go.mod`/`go.sum`: add `gorm.io/gorm`, `gorm.io/driver/postgres`, `github.com/pressly/goose/v3`, `github.com/google/uuid` (`go get`, then `go mod tidy` once code imports them)
- [x] 4.2 `backend/internal/db/db.go`: `Open(url string, level slog.Level) (*gorm.DB, error)` with `logger.NewSlogLogger(slog.Default(), …)` (slow 200ms, warn level, ignore record-not-found; info level when `level` is debug)
- [x] 4.3 `backend/internal/db/model.go`: `Model{ID uuid.UUID; CreatedAt; UpdatedAt}` with `BeforeCreate` assigning `uuid.NewV7()` when `ID` is nil
- [x] 4.4 `backend/migrations/migrations.go` (`//go:embed *.sql`, `var FS embed.FS`) and `backend/migrations/00001_instance_settings.sql` exactly as in design.md; delete `backend/migrations/.gitkeep`
- [x] 4.5 `backend/internal/db/migrate.go`: `Migrate(ctx, *sql.DB) error` via `goose.NewProvider(goose.DialectPostgres, …, migrations.FS, goose.WithSessionLocker(lock.NewPostgresSessionLocker()))` and `Up`
- [x] 4.6 `backend/internal/db/dbtest/dbtest.go`: `New(t) *gorm.DB` per design.md (skip without `KATALOG_TEST_DATABASE_URL`, per-test schema ≤63 chars with random suffix, `search_path` URL param, migrate, drop on cleanup)
- [x] 4.7 `backend/internal/db/db_test.go`: with `dbtest.New`, a throwaway struct embedding `Model` (table created with raw SQL in the test schema) gets a v7 ID on create and keeps a preset ID; `Migrate` twice is a no-op; `instance_settings` exists after `dbtest.New`

## 5. Instance settings (`backend/internal/instance/`)

- [x] 5.1 `backend/internal/instance/instance.go`: `Settings` model (embeds `db.Model`; `Name`, `PasswordAuth`, `SelfSignup`, `ImprintURL`, `PrivacyURL`; `TableName() "instance_settings"`); `EnsureSeeded(ctx, *gorm.DB, config.InstanceSeed) error` with `ON CONFLICT (singleton) DO NOTHING`; `Get(ctx, *gorm.DB) (Settings, error)`
- [x] 5.2 Same file: `Handler(*gorm.DB) http.Handler` for `GET /api/v1/instance` writing `{name, passwordAuth, selfSignup, legal{imprint, privacy}}` via `httpx.WriteJSON`; DB error → `httpx.Internal`
- [x] 5.3 `backend/internal/instance/instance_test.go` (`dbtest.New`): first seed creates the row from the seed; second seed with different values keeps the first; two concurrent `EnsureSeeded` calls leave one row; inserting `self_signup=true, password_auth=false` violates the check; handler returns 200 with the exact JSON shape

## 6. Wiring (`backend/cmd/`, `development/docker-compose.yml`)

- [x] 6.1 `backend/cmd/api/main.go`: `config.LoadAPI()` (on error print to stderr, exit 1) → `slog.SetDefault(server.Logger(…).With("service","api"))` → `db.Open` → `db.Migrate` if `cfg.Migrate` → `instance.EnsureSeeded` → log stored settings once (`msg="instance settings"`, name, passwordAuth, selfSignup, profile, note that seeds apply only on first start) → mount `GET /api/v1/instance` and catch-all `/api/v1/` → `httpx.NotFound` → `server.Run` with `Ready` pinging the DB
- [x] 6.2 `backend/cmd/mcp/main.go`: `config.LoadMCP()`, logger, `server.Run` with nil `Ready`
- [x] 6.3 `development/docker-compose.yml` api environment: `KATALOG_PROFILE: ${KATALOG_PROFILE:-saas}`, `KATALOG_INSTANCE_NAME: ${KATALOG_INSTANCE_NAME:-Katalog (dev)}`
- [x] 6.4 Verify: `development/dev check` and `development/dev test` pass; `development/dev up` shows api healthy; `curl https://www.${BASE_DOMAIN}/api/v1/instance` returns the instance JSON; `/api/v1/nope` returns the 404 envelope; stopping postgres turns `/readyz` (port 8280) to 503 while `/livez` stays 200
