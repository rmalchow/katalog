All paths are relative to the repository root. Read `design.md` first: the worked example fixes the
human output, Decision 3 the JSON shapes and error codes, Decision 4 the exit codes, Decisions 6–10
the login, storage, refresh and git-credential behaviour, Decision 19 the test cases. Requires F3,
L1, K1 (archived) and L2–L5 implemented for the manual check only; all automated tests use fakes.
No server, database or compose change; **no new dependency** (`golang.org/x/oauth2` is already
direct). Each group ends green: `development/dev check` and `development/dev test` pass.

Commands register themselves from their own file (`func init() { commands["search"] = command{…} }`
into the map declared in `cli.go`), so command groups never edit `cli.go`.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 core: Main, errors, output, flags (opus)        11 dev command + docs (sonnet)
wave 2:  2 instance resolution (sonnet)                     3 credentials file + lock (opus)
         4 kata init / validate (sonnet)                    6 api client (sonnet)
         7 git helpers (sonnet)
wave 3:  5 OAuth, session, login / logout / whoami (opus; needs 2, 3, 6)
wave 4:  8 credential helper + setup-git (sonnet; needs 3, 5, 7)
         9 search, attempts, start, resume, submit, status, review, kata create (opus; needs 2, 5, 6, 7)
wave 5: 10 end-to-end test (opus; needs all)
wave 6: 12 verification (sonnet; needs all)
```

## 1. Core (opus) — `backend/cmd/katalog/main.go`, `backend/internal/cli/cli.go`, `backend/internal/cli/flags.go`, `backend/internal/cli/flags_test.go`, `backend/internal/cli/helpers_test.go`

- [x] 1.1 `backend/internal/cli/cli.go`: package doc (`// Package cli is the katalog command-line client: login, git credentials, attempts, reviews and kata authoring against a Katalog instance.`); `type Env struct{ Stdin io.Reader; Stdout, Stderr io.Writer; Getenv func(string) string; Dir string; Browser func(url string) error; Now func() time.Time; Ctx context.Context }` and `func OS() Env` (real values; `Browser` runs `xdg-open` / `open` / `rundll32 url.dll,FileProtocolHandler` by `runtime.GOOS`; `Ctx` cancelled on SIGINT); `type command struct{ run func(c *ctx, args []string) error; usage string; hidden bool }`, `var commands = map[string]command{}`; `type ctx struct{ Env; json bool; instanceFlag string }`
- [x] 1.2 Same file: `type Error struct{ Code, Message string; Status, Exit int }` (`Error()` = Message) with constructors `usageErr`, `loginErr` (3), `unreachableErr` (4), `failErr` (1) and the code table of design.md Decision 3; `func Main(args []string, env Env) int`: dispatch (`kata`, `review` are groups whose next argument selects `kata init` etc.), `help` / no args / `help <cmd>`, `version`; on error print `katalog: <message>` (+ hint) to stderr, and in JSON mode the envelope to stdout; return the exit code (`*Error` → its `Exit`; `flag.ErrHelp` → 0; anything else → 1); a global flag before the command → usage error with the hint "put flags after the command"
- [x] 1.3 Same file: output helpers `(c *ctx) printJSON(v any)` (one value + newline), `(c *ctx) table(header []string, rows [][]string)` (`text/tabwriter`, two spaces), `(c *ctx) warn(format, …)` (stderr `warning: …`), `fmtTime(t)` (`2006-01-02 15:04` local); `version` via `debug.ReadBuildInfo` (`dev` for `(devel)`)
- [x] 1.4 `backend/internal/cli/flags.go`: `newFlags(c *ctx, name string) *flag.FlagSet` (`ContinueOnError`, output to stderr, `--json`, `--instance`), `parseArgs` exactly as design.md Decision 1; `parseKataRef(s) (owner, name, version string, err error)` (`<owner>/<name>[@vX.Y.Z]`, slug regexp `^[a-z0-9]+(-[a-z0-9]+)*$`, 1–100 chars, version regexp `^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`); `type multiFlag []string` (repeatable flags)
- [x] 1.5 `backend/cmd/katalog/main.go`: `func main() { os.Exit(cli.Main(os.Args[1:], cli.OS())) }`
- [x] 1.6 `backend/internal/cli/helpers_test.go`: `run(t, env Env, args ...string) (stdout, stderr string, code int)` calling `Main` with buffers, `KATALOG_CONFIG_DIR` in `t.TempDir()` unless the test sets it, and `Dir` defaulting to a temp dir; every test file uses it
- [x] 1.7 `backend/internal/cli/flags_test.go`: the flags and reference cases of design.md Decision 19, plus `Main` with an unknown command → 2 and usage on stderr, `--help` → 0, `--json` error envelope shape (use a test-only command registered in the test)

## 2. Instance resolution (sonnet) — `backend/internal/cli/instance.go`, `backend/internal/cli/instance_test.go`

- [x] 2.1 `backend/internal/cli/instance.go`: `normalizeInstance(raw string) (string, error)` (design.md Decision 5 rules); `findWorkspace(dir string) (root string, ws *workspaceFile, err error)` walking up to the filesystem root (`workspaceFile{FormatVersion int; InstanceURL string; Workspace string}`; not found → `"", nil, nil`; bad JSON / version / empty URL → `failErr` naming the file); `(c *ctx) instance(current string) (string, error)` applying the order flag → `KATALOG_INSTANCE` → workspace → `current` (passed in by the caller, from the credentials file) → `no_instance`
- [x] 2.2 `backend/internal/cli/instance_test.go`: the instance cases of design.md Decision 19

## 3. Credentials file and lock (opus) — `backend/internal/cli/credentials.go`, `backend/internal/cli/credentials_test.go`

- [x] 3.1 `backend/internal/cli/credentials.go`: `type credentials struct{ FormatVersion int; Current string; Instances map[string]*entry }`, `type entry struct{ Handle, Kind, AccessToken, RefreshToken string; ExpiresAt time.Time; Scopes []string }` (JSON names as design.md worked example); `configDir(getenv)` (`KATALOG_CONFIG_DIR` else `os.UserConfigDir()/katalog`); `loadCredentials(dir)` (missing file → empty; unknown version → error "log in again"; group/other-readable → warning via a passed func); `saveCredentials(dir, *credentials)` (dir `0700`, `os.CreateTemp` + `Chmod 0600` + write + `Sync` + `Rename`)
- [x] 3.2 Same file: `lockCredentials(dir string, now func() time.Time) (unlock func(), err error)`: `credentials.json.lock` with `O_CREATE|O_EXCL`, PID inside, retry 50 ms, stale after 30 s (mtime), give up after 10 s with the message of design.md Decision 9
- [x] 3.3 Same file: `freshToken(ctx, dir, instance string, now func() time.Time, refresh func(ctx, refreshToken string) (*entry, error), force bool) (*entry, error)`: no entry → `not_logged_in`; PAT → as is; OAuth with > 2 min left and `!force` → as is; otherwise lock, reload, use another process's fresh token if the access token changed, else `refresh`, keep `Handle`, save, unlock; `refresh` returning `errInvalidGrant` → delete entry, save, `session_expired`; other errors → `unreachable`, entry kept. `// ponytail:` comment naming the `KATALOG_TOKEN` override as the CI upgrade (design.md Decision 7)
- [x] 3.4 `backend/internal/cli/credentials_test.go`: atomic write and modes; unknown version; refresh cases of design.md Decision 19 with a counting fake `refresh` func (two goroutines → one call; stale lock taken over; `invalid_grant` removes entry)

## 4. Kata init and validate (sonnet) — `backend/internal/cli/cmd_kata.go`, `backend/internal/cli/scaffold.yaml.tmpl`, `backend/internal/cli/scaffold-readme.md.tmpl`, `backend/internal/cli/kata_test.go`

- [x] 4.1 `backend/internal/cli/scaffold.yaml.tmpl` and `scaffold-readme.md.tmpl` (`//go:embed`, `text/template`): the manifest of design.md Decision 15 with fields `SchemaURL` (optional), `Title`, `Author`, `License` (empty → commented-out lines), `Language`; README with `# {{.Title}}` and one paragraph
- [x] 4.2 `backend/internal/cli/cmd_kata.go`: `kata init [dir]` (`--title`, `--license`, `--language`; title from the directory name, author from `git config user.name` if git exists, else `Your Name`; schema URL only when an instance resolves without error; `exists` when any of `katalog.yaml|yml|json` is present; README only if absent); `kata validate [dir]` via `manifest.Load(os.DirFS(dir))`, human and JSON output of design.md Decisions 3 and 15, `invalid_manifest` on errors
- [x] 4.3 `backend/internal/cli/kata_test.go`: the kata cases of design.md Decision 19 (the example kata at `../../../examples/katas/go-worker-pool`)

## 5. OAuth, session, login, logout, whoami (opus) — `backend/internal/cli/oauth.go`, `backend/internal/cli/session.go`, `backend/internal/cli/cmd_auth.go`, `backend/internal/cli/fakeas_test.go`, `backend/internal/cli/oauth_test.go`

- [x] 5.1 `backend/internal/cli/oauth.go`: `fetchMetadata(ctx, client, instance)` (issuer check → `failErr` with the hint of design.md Decision 5); `oauthConfig(md, redirect)` (`katalog-cli`, `AuthStyleInParams`, scopes `katalog git:write`); `browserLogin(c, instance, md, noBrowser bool, timeout time.Duration) (*oauth2.Token, error)` per design.md Decision 6 (listener, `state`, verifier, `resource`, callback checks, page with CSP, ignore wrong `state`, URL to stderr, 5-minute default); `refresh(ctx, md, refreshToken) (*entry, error)` mapping `oauth2.RetrieveError` `invalid_grant` to `errInvalidGrant`; `revoke(ctx, md, token)` (form POST with `client_id`)
- [x] 5.2 `backend/internal/cli/session.go`: `type session struct{ instance string; api *apiClient; entry *entry }`; `(c *ctx) session(requireLogin bool) (*session, error)`: load credentials, resolve the instance (group 2), build the api client (group 6) whose token func calls `freshToken` (group 3) with `refresh` bound to the instance's metadata (fetched lazily once), and whose 401 hook forces one refresh; without login and `requireLogin` → `not_logged_in` with the hint `katalog login --instance <url>`
- [x] 5.3 `backend/internal/cli/cmd_auth.go`: `login` (`--no-browser`, `--with-token`; metadata, flow or token path of design.md Decision 7, `GET /api/v1/me` or `GET /api/v1/auth/token`, save, set `current`, revoke a replaced refresh token best-effort, `setup-git` hint when `git config --global --get-all credential.<origin>.helper` lacks it); `logout` (Decision 7 PAT note); `whoami` (Decision 16, no email in either mode)
- [x] 5.4 `backend/internal/cli/fakeas_test.go`: `fakeAS` of design.md Decision 19 (metadata, authorize → 302, token with PKCE check and rotation/reuse detection, revoke, `/api/v1/me`, `/api/v1/auth/token`), with knobs for issuer, denial, wrong `iss`, and counters
- [x] 5.5 `backend/internal/cli/oauth_test.go`: the login cases of design.md Decision 19, logout (revocation recorded; unreachable → entry removed + warning), whoami JSON has no `email`

## 6. Api client (sonnet) — `backend/internal/cli/api.go`, `backend/internal/cli/api_test.go`

- [x] 6.1 `backend/internal/cli/api.go`: `type apiClient struct{ base string; http *http.Client; token func(ctx context.Context, force bool) (string, error) }` (`token` nil → anonymous); `func (a *apiClient) do(ctx, method, path string, query url.Values, body, out any) error` per design.md Decision 17: bearer header, `User-Agent: katalog-cli/<version>`, 8 MiB limit, envelope → `*Error` with `Status` and exit by Decision 4 (`http_<status>` without envelope), transport error / non-JSON 2xx → `unreachable`, one forced-token retry on 401; `out` may be `*json.RawMessage` for pass-through output
- [x] 6.2 `backend/internal/cli/api_test.go` (`httptest.Server`): bearer sent; 404 envelope → exit 1 with code and status; 401 then 200 → one retry with a forced token; 401 twice → exit 3; 503 → exit 4; HTML 200 → exit 4; closed server → exit 4; no token func → no header

## 7. Git helpers (sonnet) — `backend/internal/cli/git.go`, `backend/internal/cli/git_test.go`

- [x] 7.1 `backend/internal/cli/git.go`: `(c *ctx) git(dir string, args ...string) (stdout string, err error)` (`exec.LookPath("git")` → `git_missing`; env `GIT_TERMINAL_PROMPT=0`; stderr to `c.Stderr`; non-zero → `git_failed`); `helperArgs(origin string) []string` returning the two `-c` pairs of design.md Decision 10; `(c *ctx) cloneRepo(origin, url, dir string)`; `(c *ctx) configureHelper(dir, origin string)` (`git config --replace-all … ''` then `--add … '!katalog git-credential'`); `originOf(instance)` (`scheme://host[:port]`); `parseOrigin(instance, remoteURL) (owner, name string, ok bool)`; `(c *ctx) localState(dir) (localState, error)` from `git status --porcelain=v2 --branch` (`branch`, `ahead`, `behind`, `dirty` count)
- [x] 7.2 `backend/internal/cli/git_test.go` (skip without git): `parseOrigin` table (with and without `.git`, other host, other prefix); `localState` on a temp repo with an upstream (clean, 1 ahead, dirty file); `cloneRepo` from a local bare repo writes the helper lines into `.git/config`

## 8. Credential helper and setup-git (sonnet) — `backend/internal/cli/credhelper.go`, `backend/internal/cli/credhelper_test.go`

- [x] 8.1 `backend/internal/cli/credhelper.go`: hidden command `git-credential` (`get` / `store` / `erase` / other) per design.md Decision 10, matching stored instances by `originOf`, using `freshToken` with the session's refresh binding, `quit=1` plus stderr hint when not logged in or expired; `setup-git` per Decision 11 (requires a login for the resolved instance; prints what it wrote; idempotent)
- [x] 8.2 `backend/internal/cli/credhelper_test.go`: the helper cases of design.md Decision 19; `setup-git` twice with `HOME` and `GIT_CONFIG_GLOBAL` pointed at a temp file → the two lines exactly once

## 9. Learner commands and kata create (opus) — `backend/internal/cli/cmd_attempt.go`, `backend/internal/cli/cmd_review.go`, `backend/internal/cli/cmd_kata_create.go`

- [x] 9.1 `backend/internal/cli/cmd_attempt.go`: types for the L3 fields the CLI reads (design.md Context); `search` (Decision 16; token only when logged in, `--for-me` requires login); `attempts` (`--all`, `--completed`, `*` marker inside a workspace); `(c *ctx) findAttempt(s *session, ref string) (attemptItem, error)` (name or UUID from `GET /api/v1/attempts`); `(c *ctx) attemptHere(s *session) (attemptItem, dir string, error)` per Decision 12 (`not_in_attempt`, other learner's message)
- [x] 9.2 Same file: `start` (`--no-clone`; `POST /api/v1/attempts`; target per Decision 12; refresh before cloning; objectives and learner-instructions line via `manifest.Load` on the clone; JSON adds `path`); `resume` (clone or `git pull --ff-only` + `configureHelper`; then the `status` output); `submit` (Decision 13 steps and hints; JSON adds `attempt` and `pushed`); `status` (`--attempt`; Decision 16 layout; JSON `{"attempt","local"}`)
- [x] 9.3 `backend/internal/cli/cmd_review.go`: `review post` per design.md Decision 14 (`--file`, `-` for stdin, strict decode, `reviewerKind` check, flags with `multiFlag`, `--unmet id=comment` split at the first `=`, `--submission n|uuid`, `--attempt`, latest submission default, output line of the worked example)
- [x] 9.4 `backend/internal/cli/cmd_kata_create.go`: `kata create <name>` (`--owner`, `--here`) per design.md Decision 15 with the `Next:` recipe

## 10. End-to-end test (opus) — `backend/internal/cli/main_test.go`, `backend/internal/cli/fakeapi_test.go`, `backend/internal/cli/e2e_test.go`

- [x] 10.1 `backend/internal/cli/main_test.go`: `TestMain` that runs `os.Exit(Main(os.Args[1:], OS()))` when `filepath.Base(os.Args[0]) == "katalog"` (the test binary acting as git's credential helper), else `os.Exit(m.Run())`
- [x] 10.2 `backend/internal/cli/fakeapi_test.go`: `fakeAPI` of design.md Decision 19: in-memory katas/attempts/submissions/reviews for `POST/GET /api/v1/attempts`, `GET /api/v1/attempts/{id}`, `POST …/submissions` (full-id check, `git merge-base --is-ancestor` on the bare repo, `submission/N` via `git update-ref`), `POST /api/v1/submissions/{id}/reviews` (records the body), `GET /api/v1/search/katas`, `POST /api/v1/katas`, `/api/v1/me`, `/api/v1/auth/token`, the OAuth metadata and token endpoints (refresh); `/git/` through `net/http/cgi.Handler{Path: <git>, Args: ["http-backend"], Env: GIT_PROJECT_ROOT, GIT_HTTP_EXPORT_ALL}` behind a Basic-password check against the current access token; starting an attempt creates the bare repo from a seeded kata commit
- [x] 10.3 `backend/internal/cli/e2e_test.go` (skip when `git` or `git http-backend` is missing): the flow and extra cases of design.md Decision 19, with `PATH` = temp dir holding the `katalog` symlink + original `PATH`, `KATALOG_CONFIG_DIR` and `GIT_CONFIG_GLOBAL` in temp dirs via `t.Setenv`, git identity via `GIT_AUTHOR_*`/`GIT_COMMITTER_*`; assert `.git/config` contains no `katalog_` string and that a plain `git push` in the clone succeeds after the stored access token was made expired

## 11. Development command and docs (sonnet) — `development/dev`, `docs/development.md`

- [x] 11.1 `development/dev`: command `cli` (usage line `cli [args...]   build the katalog CLI into development/data/bin/ and run it`): `prepare`; `mkdir -p "$dev/data/bin"`; `compose --profile tools run --rm --no-deps -e CGO_ENABLED=0 tools go build -o /app/development/data/bin/katalog ./cmd/katalog`; then `exec "$dev/data/bin/katalog" "$@"`
- [x] 11.2 `docs/development.md`: section "The katalog CLI": `development/dev cli version`; put it on `PATH` (`ln -s "$PWD/development/data/bin/katalog" ~/.local/bin/katalog`) because git runs `!katalog git-credential`; `katalog login --instance https://www.$BASE_DOMAIN`; without `development/traefik.env` the certificate is self-signed: export `SSL_CERT_FILE` pointing at it or create `traefik.env`; where credentials live (`~/.config/katalog/credentials.json`) and `KATALOG_CONFIG_DIR` for a throwaway login; in "OAuth and tokens locally", note that `katalog login` uses the built-in client `katalog-cli` and shows up as a connected application

## 12. Verification (sonnet)

- [x] 12.1 In `backend/`: `go mod tidy -diff` shows nothing (no new dependency); `npx openspec validate cli --strict`; `development/dev check` and `development/dev test` green
- [ ] 12.2 (open for the owner: needs an interactive browser login; automated parts covered by TestE2E and a real-stack smoke test) Manual check on the dev stack (`development/dev up`, `development/dev seed`, a user `alice` from dex): `development/dev cli login --instance https://www.katalog.acmealias.org` (browser consent shows "Katalog CLI", scopes and `…/api`); `katalog whoami`; `katalog search worker pool`; create a workspace in the web UI or with `curl`, `katalog setup-git`, `git clone` it; inside: `katalog start katalog/go-worker-pool` → `attempts/go-worker-pool-1/`, `grep -c katalog_ attempts/go-worker-pool-1/.git/config` is 0; commit, `katalog submit`, `katalog review post --verdict needs_work …`, `katalog status`; `katalog logout` and "Katalog CLI" disappears from the connected applications (`/api/v1/me/applications`)
