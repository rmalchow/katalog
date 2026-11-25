All paths are relative to the repository root. Read `design.md` first; it fixes the manifest formats,
the template data, the core set's layout and wording, the commit endpoint's contract, the seeding
rules, the SQL, the JSON shapes and the error codes. Each group ends green: `development/dev check`
and `development/dev test` pass. Requires L1 `git-hosting`, L2 `kata-catalogue` and L3
`attempts-and-reviews` implemented (`backend/internal/{repos,gitserver,katas,attempts}`).
**Migration number**: `00009_workspaces.sql`; if L3/L4 took other numbers, take the next free one
and adjust design.md. No new Go dependencies; `git` (≥ 2.31) on `PATH` where tests run.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 git binary: commits endpoint (opus)
         2 manifest: persona and agent formats (opus)
         4 core templates and shipped defaults (content) (opus)
         5 config: KATALOG_CLI_INSTALL (sonnet)
         6 repos: Commit client (sonnet)
wave 2:  3 migration, models, service skeleton, test helpers (sonnet; needs 6)
         7 render (opus; needs 2, 4, 6)
wave 3:  8 catalog: push rule, sync, seeding (opus; needs 3, 7)
         9 workspace service (opus; needs 3, 7)
wave 4: 10 HTTP handlers (sonnet; needs 8, 9)
wave 5: 11 end-to-end test with real git (opus; needs 1, 10)
        12 wiring, compose, docs, verification (sonnet; needs 5, 10; 12.4 after 11)
```

## 1. Git binary: commits endpoint (opus) — `backend/internal/gitserver/commit.go`, `commit_test.go`, `server.go`

- [x] 1.1 `backend/internal/gitserver/commit.go`: `ValidGeneratedPath(p string) error` per design.md Decision 2 path rules (`fs.ValidPath`, not `.`, no `.git` element in any case, not `attempts` or below); request type `{Ref, Message string; Files []{Path string; Content []byte; Mode string}; Delete []string}`; handler `commit` with the validation list of Decision 7 (404/400 before any command; body capped at 24 MiB with `http.MaxBytesReader`)
- [x] 1.2 Same file: the algorithm of Decision 7 (temp `GIT_INDEX_FILE` dir removed with `defer`; env = `os.Environ()` + `s.gitConfigEnv()` + `GIT_DIR` + Katalog author/committer; 60 s context; `hash-object -w --stdin` per file; up to 3 iterations of `rev-parse` → `read-tree` → `update-index --index-info` (removing directory/file conflicts with the parent tree first) → `write-tree` → no-op check → `commit-tree -F -` → `update-ref --stdin` with `update`/`create`; 409 `ref_moved` after 3); answers 201/200 `{"ref","commit","parent","created"}` with `parent` null for a root commit; an unexported hook field `beforeUpdateRef func()` on `Server` for the race test, with a `ponytail:` comment that it exists for tests only
- [x] 1.3 `backend/internal/gitserver/server.go`: register `POST /internal/v1/repos/{id}/commits` in `Mux()` wrapped in `httpx.InternalOnly(s.o.Secret, …)`
- [x] 1.4 `backend/internal/gitserver/commit_test.go` (real git, fails without it): every gitserver case of design.md "Testing" (initial; later keeps unrelated file and parent; delete; no-op 200; `100755`; file replacing a parent-tree directory; path table → 400 and object count unchanged; bad ref; unknown repo; no secret; race via `beforeUpdateRef` pushing a commit, result's parent is the moved tip and the moved commit's file is kept)

## 2. Manifest: persona and agent formats (opus) — `backend/internal/manifest/` (decode, load, rules, validate, persona, agent, tests)

- [x] 2.1 `decode.go`, `validate.go`: `decoder` gains `rules map[string]rule`; all lookups use `d.rules`; behaviour for katas unchanged
- [x] 2.2 `rules.go`: rename `rules` to `kataRules`; add `personaRules` and `agentRules` per design.md Decision 2 table (reuse `singleLine`, `text`, `filePath` patterns and hints); `patterns` compiles patterns of all three tables; `schema_test.go` keeps comparing the schema with `kataRules` only
- [x] 2.3 `load.go`: `findManifest(fsys, names)` with a message built from `names`; `Load`'s body moved into `load(fsys, names, rules, v any, validate func(d *decoder, file string))`; `Load` keeps its signature; `FileNames` unchanged; add `PersonaFileNames`, `AgentFileNames`
- [x] 2.4 `persona.go`: `Persona` type per Decision 2; `LoadPersona(fsys) (*Persona, error)`; semantic check: exactly one of `text`/`file`, file via `readInstructionFile`, `Content` resolved
- [x] 2.5 `agent.go`: `Agent`, `AgentFile` types, `DefaultSkillsDir = ".agents/skills"`, `(*Agent) Skills() string`; `LoadAgent(fsys) (*Agent, error)`; semantic checks: path rules for `skillsDir` and each `files[].path` (same rules as `gitserver.ValidGeneratedPath`, duplicated here as an unexported func with a `ponytail:` comment naming the twin; packages must not import each other), duplicates and `a`/`a/b` collisions within `files`, each `template` read with `readInstructionFile` into `Content` (not the manifest itself)
- [x] 2.6 `persona_test.go`, `agent_test.go`: the manifest cases of design.md "Testing", plus a shared table of paths asserted against the unexported path check (the same table literal is copied into 1.4; a comment in both names the other)

## 3. Migration, models, service skeleton, test helpers (sonnet) — `backend/migrations/00009_workspaces.sql`, `backend/internal/workspaces/` (models, workspaces, helpers_test)

- [x] 3.1 `backend/migrations/00009_workspaces.sql`: exactly the SQL of design.md Decision 13
- [x] 3.2 `backend/internal/workspaces/models.go`: package doc (workspaces, personas and agent definitions: platform repositories indexed from `main`, rendering, generated commits); `Persona`, `Agent`, `AgentFile`, `Workspace`, `PlatformSeed` with `TableName()` (`personas`, `agents`, `workspaces`, `platform_seeds`) and serializers per Decision 13
- [x] 3.3 `backend/internal/workspaces/workspaces.go`: `Config{PublicURL, CLIInstall string}`; unexported interface `gitOps{Refs(…); Tree(…); Commit(…)}` with the `repos.Service` signatures; `Service{DB *gorm.DB; Repos *repos.Service; git gitOps; cfg Config; log *slog.Logger}`; `New(gdb, reposSvc, cfg) *Service` (sets `git = reposSvc`); errors `ErrNotFound`, `ErrUnknownPersona`, `ErrUnknownAgent`
- [x] 3.4 `backend/internal/workspaces/helpers_test.go`: `newTestService(t)` (`dbtest`; `repos.New` with an `httptest` fake git binary answering `PUT /internal/v1/repos/{id}`; `New`; replace `s.git` with `fakeGit`); `fakeGit`: per repo id a `map[path]string` and a tip counter, `Commit` applies files and deletes, returns `created:false` when nothing changes, records every call; `Refs` returns the tip as a fake 40-hex id; `Tree` returns an `fstest.MapFS` of the repo's files (or a preset tree for a given object id); an injectable error; `createUser(t, gdb, handle, role)`; `platformPersona(t, s, name)` and `platformAgent(t, s, name)` inserting a platform repository plus index row loaded from `os.DirFS("defaults/…/<name>")`

## 4. Core templates and shipped defaults (opus) — `backend/internal/workspaces/core/**`, `backend/internal/workspaces/defaults/**`

- [x] 4.1 `core/files/AGENTS.md.tmpl`: the outline of design.md Decision 5 in that order, the wording of the worked example's excerpt, framing (Decision 6) before the persona section, only `Data` fields of Decision 4
- [x] 4.2 `core/skills/{katalog-find-kata,katalog-start,katalog-submit,katalog-review,katalog-resume}/SKILL.md.tmpl`: Agent Skills front matter (`name` = folder, `description` ≤ 1024 characters saying when to use it) and the steps of the Decision 5 table; `katalog-submit` as the sample rendered there; CLI first, MCP alternative in one line
- [x] 4.3 `core/files/.gitignore.tmpl` (`/attempts/`) and `core/files/.katalog/workspace.json.tmpl` (Decision 5 JSON, values via `json`)
- [x] 4.4 `defaults/agents/claude-code/`, `codex/`, `opencode/`: `agent.yaml` and templates exactly as design.md Decision 11 (titles and summaries from the worked example), each uncertainty of Decision 11 as a YAML comment in `agent.yaml`
- [x] 4.5 `defaults/personas/{beginner-coach,senior-reviewer,socratic-questioner}/`: `persona.yaml` (titles and summaries of Decision 12) and `PERSONA.md` (20–40 lines each, covering the points listed in Decision 12)

## 5. Config: `KATALOG_CLI_INSTALL` (sonnet) — `backend/internal/config/config.go`, `config_test.go`

- [x] 5.1 `config.API` gains `CLIInstall string`, read from `KATALOG_CLI_INSTALL` with the default of design.md Decision 15; a value with a line break or longer than 500 characters fails naming the variable
- [x] 5.2 `config_test.go`: default applies; explicit value kept; multi-line value rejected with the variable's name

## 6. Repos: Commit client (sonnet) — `backend/internal/repos/commit.go`, `gitclient.go`, `commit_test.go`

- [x] 6.1 `backend/internal/repos/gitclient.go`: `commit(ctx, id, body) (CommitResult, error)` posting JSON to `/internal/v1/repos/{id}/commits` with the bearer secret and a 70 s timeout (own context deadline; the shared client's timeout must not cut it, `ponytail:` comment if a second client is used)
- [x] 6.2 `backend/internal/repos/commit.go`: `File`, `CommitResult`, `ErrRefMoved`, `(s *Service) Commit(…)` per design.md Decision 7 (disabled service → `ErrGitUnavailable`; 409 → `ErrRefMoved`; transport and 5xx → wrapped `ErrGitUnavailable`; 400/404 → plain error with the body's message)
- [x] 6.3 `backend/internal/repos/commit_test.go`: fake git binary asserting path, secret and JSON (base64 content, `delete` never `null`); 201 and 200 decode; 409, 503 and closed server map as above

## 7. Render (opus) — `backend/internal/workspaces/core.go`, `render.go`, `render_test.go`

- [x] 7.1 `core.go`: `//go:embed all:core`; `coreFiles(skillsDir) []TemplateFile` with the mapping of design.md Decision 5; `CorePaths(skillsDir) []string`; `CoreDigest() string` (sorted embedded paths and contents, computed once with `sync.OnceValue`)
- [x] 7.2 `render.go`: `Data` (Decision 4, exact field names), `SampleData()`, `TemplateFile`, `jsonString`, `Render(agentFiles, data)` (order core then agent; duplicate/colliding paths → error; `missingkey=error`; 256 KiB per file via a capped writer, 4 MiB total; mode `100644`), `CheckAgent(a *manifest.Agent) error`, `ponytail:` comments of Decision 4 (untaken branches; no time limit)
- [x] 7.3 `render_test.go`: the render cases of design.md "Testing" loading the shipped defaults from disk (`manifest.LoadAgent(os.DirFS("defaults/agents/claude-code"))`, same for the others; the test runs in the package directory)

## 8. Catalog: push rule, sync, seeding (opus) — `backend/internal/workspaces/catalog.go`, `seed.go`, `catalog_test.go`, `seed_test.go`

- [x] 8.1 `catalog.go`: `(s *Service) Register(p *repos.Policy)`; `catalogRule` and `onPushed` per design.md Decision 3 (platform-owned `persona`/`agent` only; `refs/heads/main` only; exact reason strings); `Sync(ctx, repo)` upserting `personas`/`agents` (`ON CONFLICT (id) DO UPDATE`), invalid tip logged and old row kept, empty repo skipped
- [x] 8.2 `seed.go`: `//go:embed all:defaults`; `Seed(ctx)` loop (pass, then every 30 s until a pass fully succeeds or `ctx` ends); per default the steps of Decision 10 (digest, create or lookup, kind mismatch warning, tip, seed row, the four cases, upsert `platform_seeds`, `Sync`, also `Sync` when the index row is missing); invalid default logged and skipped
- [x] 8.3 `catalog_test.go`: the catalog cases of design.md "Testing" (fake tree via `fakeGit`, a recorded quarantine value forwarded)
- [x] 8.4 `seed_test.go`: every embedded default passes `LoadPersona` / `LoadAgent` + `CheckAgent`; first pass creates six repositories and commits; second pass writes nothing; changed digest with untouched tip commits once with the right `delete`; moved tip commits nothing; git error makes the pass fail and a later pass succeed

## 9. Workspace service (opus) — `backend/internal/workspaces/service.go`, `service_test.go`

- [x] 9.1 `service.go`: reference parsing (`<owner>/<name>` or `<name>`, platform only); `Create`, `Regenerate`, `generate`, `inputsDigest`, `List(ctx, user)`, `Get(ctx, user, id)` per design.md Decision 9 (error mapping; commit message with persona and agent refs and short commits; row lock on regenerate; `generated_paths` diff as `delete`; `outdated` from the digest; instance name from `instance.Get`)
- [x] 9.2 `service_test.go`: the service cases of design.md "Testing" (create commits the rendered file set; unknown persona/agent; taken name; failure → null commit then regenerate; agent switch `delete` list; no-op `changed:false`; outdated after persona row update and after handle change; other user's and admin's access → `ErrNotFound`)

## 10. HTTP handlers (sonnet) — `backend/internal/workspaces/views.go`, `handlers.go`, `routes.go`, `handlers_test.go`

- [x] 10.1 `views.go`: JSON structs for persona item/detail, agent item, workspace (+ `changed`) exactly as design.md Decision 14 and the worked example; lists never `null`
- [x] 10.2 `handlers.go`: `type Handlers struct{ S *Service }` (L2's convention); the seven endpoints of Decision 14 with `httpx.ReadJSON` (empty regenerate body allowed), reference syntax check, error mapping (`repos.InvalidError` → 400 `invalid_repository`, `repos.ErrExists` → 409 `repository_exists`, `ErrUnknownPersona`/`ErrUnknownAgent` → 400, `repos.ErrGitUnavailable` → 503 `git_unavailable`, `ErrNotFound` and malformed ids → 404 `not_found`)
- [x] 10.3 `routes.go`: `Mount(api *http.ServeMux, s *Service)`, every route behind `identity.RequireUser`
- [x] 10.4 `handlers_test.go`: the handler cases of design.md "Testing" (status codes and bodies, anonymous 401, unknown body field 400)

## 11. End-to-end test with real git (opus) — `backend/internal/workspaces/main_test.go`, `e2e_test.go`

- [x] 11.1 `main_test.go`: `TestMain` running `gitserver.RunHook` when invoked as `hook` (as `backend/internal/katas/main_test.go`), else `m.Run()`
- [x] 11.2 `e2e_test.go`: fails without `git`; api and git servers as in L2's e2e test (tokens for an admin, `alice`, `bob`), `Register` on the policy, `Mount`; `Seed` once; then the scenario of design.md "Testing" (invalid agent push rejected with `remote: katalog: refs/heads/main:`; create; clone; tree of the worked example; push `notes.md`; regenerate with `opencode`; pull; assertions; bob's clone 404)

## 12. Wiring, compose, docs, verification (sonnet) — `backend/cmd/api/main.go`, `development/docker-compose.yml`, `docs/development.md`

- [x] 12.1 `backend/cmd/api/main.go`: `workspaces.New`, `Register`, `Mount` before the `/api/v1/` catch-all, and the seeding goroutine per design.md Decision 16 (only when `reposSvc.Enabled()`)
- [x] 12.2 `development/docker-compose.yml`: no change needed for the default; add `KATALOG_CLI_INSTALL: ${KATALOG_CLI_INSTALL:-}` to the api service only (empty means default), so the owner can try a hint locally
- [x] 12.3 `docs/development.md`: section "Workspaces locally": defaults appear after the api starts (log lines), create a workspace with `curl` or the API, clone it with a PAT, open it in Claude Code; how to edit a default persona (`git clone …/git/katalog/beginner-coach.git` as the dev admin, push) and that shipped updates then stop for that repository
- [x] 12.4 `npx openspec validate workspaces --strict`; `development/dev check` and `development/dev test` green; manual: `development/dev up`, wait for "seeded" logs, create a Claude Code workspace for a dev user, clone it, `claude` in it shows the `katalog` MCP server and the five skills
