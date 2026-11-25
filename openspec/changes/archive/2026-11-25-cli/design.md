## Context

This change builds the `katalog` command-line client. It writes no server code. Everything it calls
is specified elsewhere; this section names those pieces with the exact paths and fields the CLI
depends on, so an implementer does not have to read six other changes.

- **OAuth (archived spec `openspec/specs/oauth/spec.md`).** The api is an OAuth 2.1 *authorization
  server* (AS): the service that asks the user "may this program act as you?" in the browser and
  then hands that program tokens. Its metadata document (RFC 8414) is at
  `https://www.katalog.acmealias.org/.well-known/oauth-authorization-server` and names the
  `authorization_endpoint` (`/oauth/authorize`), `token_endpoint` (`/oauth/token`) and
  `revocation_endpoint` (`/oauth/revoke`). Every client is a *public client*: it has no secret,
  because a secret shipped inside a binary everybody can download is not secret. Public clients
  prove themselves with **PKCE** (RFC 7636, "proof key for code exchange"): before opening the
  browser the CLI invents a random string, the *verifier*, and sends only its SHA-256 hash, the
  *challenge*; when it later trades the one-time authorization code for tokens it must present the
  verifier, so a program that intercepted the code cannot use it. There is a **built-in client**
  `katalog-cli` (no registration needed) whose registered redirect URI is
  `http://127.0.0.1/callback`, and for loopback URIs the port is ignored: the CLI may listen on
  `http://127.0.0.1:49731/callback` today and `:51022` tomorrow. This is RFC 8252's *loopback
  redirect* for native apps. Access tokens (`katalog_at_…`) live 1 hour, refresh tokens
  (`katalog_rt_…`) 720 hours; a refresh token is single-use (*rotation*: each refresh returns a new
  pair) and **presenting a used one revokes the whole grant**. Scopes: `katalog` (the api),
  `git:read`, `git:write` (implies read). An authorization request may name a *resource* (RFC 8707),
  `<public URL>/api` or `<public URL>/mcp`, which the token then carries. `GET /api/v1/auth/token`
  describes the presented token (`kind`, `user.handle`, `scopes`, `resource`, `expiresAt`, and the
  `name` of a personal access token). Personal access tokens (`katalog_pat_…`, PATs) are created in
  the web UI under `/api/v1/me/tokens` and never through a bearer token.
- **Git hosting (archived spec `git-hosting`).** Repositories are served by the separate `git`
  binary at `https://www.katalog.acmealias.org/git/<owner>/<name>.git`. Every request needs HTTP
  Basic auth whose **password** is a PAT or OAuth access token (the username is ignored); clone
  needs `git:read`, push `git:write`. There is no anonymous access. The git binary validates tokens
  through the api's token description and does **not** check a token's resource.
- **Kata manifest (archived spec `kata-manifest`, code `backend/internal/manifest`).**
  `manifest.Load(fsys fs.FS) (*manifest.Manifest, error)` finds exactly one of
  `katalog.yaml|yml|json`, decodes strictly and returns either the manifest or `manifest.Errors`,
  each `manifest.Error{File, Line, Path, Message}` printing as `katalog.yaml:10: license: …`. The
  example kata is `examples/katas/go-worker-pool/`.
- **L2 `kata-catalogue`** (draft, `openspec/changes/kata-catalogue/`). `POST /api/v1/katas`
  `{"name":"go-channels"}` (admins may add `"owner":"katalog"`) answers 201 with `draft: true` and
  `cloneUrl`. Publishing a version is pushing a tag `vMAJOR.MINOR.PATCH`; the push is rejected with
  one `remote: katalog: refs/tags/v1.0.0: katalog.yaml:10: license: …` line per manifest error.
- **L3 `attempts-and-reviews`** (draft). `POST /api/v1/attempts` `{"kata":"alice/go-worker-pool",
  "version":"v1.0.0"}` answers 201 with the attempt: `id`, `learner`, `kata{owner,name,title}`,
  `version`, `name` (the attempt repository, `go-worker-pool-1`), `branch` (`main`), `cloneUrl`,
  `status` (`in_progress|submitted|needs_corrections|passed`), `progress{met,total}`,
  `startedAt`, `lastActivityAt`, `passedAt`, `submissionCount`, `objectives[{id,title,met}]`,
  `submissions[]`. `GET /api/v1/attempts?state=open|completed` lists the caller's attempts (no
  objectives/submissions); `GET /api/v1/attempts/{id}` is the detail. `POST
  /api/v1/attempts/{id}/submissions` `{"commit":"<40 hex>"}` → 201 `{"id","number","tag":
  "submission/1","commit","submittedAt","reviews":[]}`; errors 422 `unknown_commit` (not pushed),
  422 `commit_not_on_branch`, 409 `already_submitted`, 400 `bad_request` (abbreviated id). `POST
  /api/v1/submissions/{id}/reviews` `{"reviewerKind":"ai","verdict":"needs_work","objectives":
  [{"id","met","comment"}],"summary"}` → 201; 400 `invalid_review`, 403 `forbidden`.
- **L4 `kata-search`** (draft). `GET /api/v1/search/katas?q=…&language=&tool=&topic=&difficulty=
  &maxMinutes=&owner=&forMe=true&limit=` (anonymous allowed except `forMe`) →
  `{"results":[{"kata":{owner,name,title,summary,difficulty,estimatedMinutes,languages,tools,
  topics,latestVersion{version}},"score","matchedBy","ranks"}],"semantic":"used|off|unavailable"}`.
- **L5 `workspaces`** (draft). A workspace is the learner's private, server-generated repository:
  `AGENTS.md`, agent config, skills, `.gitignore` with `/attempts/`, and
  `.katalog/workspace.json`:
  ```json
  {"formatVersion":1,"instanceUrl":"https://www.katalog.acmealias.org","workspace":"alice/my-go-workspace"}
  ```
  Its `AGENTS.md` and skills (`katalog-find-kata`, `katalog-start`, `katalog-submit`,
  `katalog-review`, `katalog-resume`) tell the AI to run `katalog login --instance <url>`,
  `katalog search <words>`, `katalog start <owner>/<kata>`, `katalog attempts`, `katalog resume
  <attempt>`, `katalog submit`, `katalog review post`, and say attempts live in `attempts/<name>/`.
  L5 left a placeholder install hint, `KATALOG_CLI_INSTALL` defaulting to
  `go install gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest`.
- **F4 `mcp-server`** (draft). Offers the same operations as MCP tools (`search_katas`, `get_kata`,
  `start_attempt`, `list_my_attempts`, `get_attempt`, `submit`, `post_review`, `whoami`) and accepts
  only tokens for `/mcp`, no resource, or PATs. Its design already states that the CLI's token has
  resource `…/api` and is refused at `/mcp`. The CLI and the MCP server are siblings; neither calls
  the other.
- **Code today.** `backend/cmd/{api,git,mcp}` are servers; there is no client binary. The module is
  `gitlab.rand0m.me/share/katalog/backend`, Go 1.26, with `golang.org/x/oauth2 v0.38.0` as a direct
  dependency (identity's OIDC sign-in). `development/dev` runs Go in the `go-dev` container
  (`/app/backend` working directory, `git` installed); `backend/scripts/test.sh` and `check.sh` are
  what CI runs.

## Goals / Non-Goals

**Goals:**

- One `katalog` binary that a learner installs once and that every AI tool with a shell can drive.
- Log in through the browser with no copy-pasting of tokens; stay logged in for 30 days of use.
- Make git "just work" for Katalog repositories, including the learner's own `git push`, without a
  token in any repository file.
- Command names and behaviour exactly as the workspace templates (L5) describe them.
- Output an agent can parse (`--json`, stable exit codes) and a human can read.
- Author tooling good enough to write and publish a kata: scaffold, validate offline, create.

**Non-Goals:**

- Packaging: release binaries, checksums, Homebrew, Scoop, a package index, self-update. A later
  change; this one uses `go install`.
- Workspace commands (`katalog workspace create|clone|regenerate`). The web UI creates workspaces;
  `katalog setup-git` makes the plain `git clone` of a workspace work. Can be added when wanted.
- Human reviews (`reviewerKind` `human`) from the CLI: L3 allows them to kata writers, but the MVP
  flow is AI reviews only; `review post` always sends `ai`.
- `katalog kata publish`: publishing is `git tag v1.0.0 && git push origin v1.0.0`; the server
  validates. Recorded in Decision 15.
- An OS keyring for tokens (Decision 8), shell completion, colours, a TUI, Windows-specific polish
  beyond "it builds and the file is written".
- Any change to server behaviour or to other changes' artifacts.

## Worked example: Bob, a workspace, and one kata

Bob created the workspace `bob/my-go-workspace` in the web UI and cloned it (Step 0 below). He works
in Claude Code; the commands are the ones Claude Code runs for him, and the output is what both of
them see. Instance: `https://www.katalog.acmealias.org`.

**0. Install, log in, clone the workspace.**

```
$ go install gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest
$ katalog login --instance https://www.katalog.acmealias.org
Opening your browser to log in to https://www.katalog.acmealias.org.
If it does not open, visit this URL on this computer:

  https://www.katalog.acmealias.org/oauth/authorize?client_id=katalog-cli&code_challenge=Vq3T9mB4…&code_challenge_method=S256&redirect_uri=http%3A%2F%2F127.0.0.1%3A49731%2Fcallback&resource=https%3A%2F%2Fwww.katalog.acmealias.org%2Fapi&response_type=code&scope=katalog+git%3Awrite&state=0b9fd2c7…

Waiting for the browser (Ctrl-C to cancel)...
Logged in to https://www.katalog.acmealias.org as bob.
To use plain git clone with this instance, run: katalog setup-git
```

What happened, step by step:

1. `GET https://www.katalog.acmealias.org/.well-known/oauth-authorization-server`. The CLI checks
   that `issuer` equals the instance URL exactly and reads the three endpoints.
2. It listens on `127.0.0.1:0`; the OS picks port `49731`. It creates a 32-byte random verifier,
   its S256 challenge `Vq3T9mB4…`, and a 16-byte random `state`.
3. It runs `xdg-open <url>` (Linux; `open` on macOS, `rundll32 url.dll,FileProtocolHandler` on
   Windows) and prints the URL to stderr regardless.
4. In the browser: sign in if needed, then the consent page: "**Katalog CLI** wants to use your
   account `bob` with scopes katalog, git:write for https://www.katalog.acmealias.org/api and will
   return to 127.0.0.1". Bob approves.
5. The browser is redirected to
   `http://127.0.0.1:49731/callback?code=…&state=0b9fd2c7…&iss=https%3A%2F%2Fwww.katalog.acmealias.org`.
   The CLI's one-handler server checks `state` and `iss` (RFC 9207: the `iss` parameter proves the
   answer came from the AS the CLI talked to), shows "Logged in to Katalog. You can close this tab."
   and stops listening.
6. `POST /oauth/token` with `grant_type=authorization_code`, `code`, `redirect_uri`,
   `client_id=katalog-cli`, `code_verifier`. Answer: `access_token katalog_at_…`, `refresh_token
   katalog_rt_…`, `expires_in 3600`, `scope "katalog git:write"`.
7. `GET /api/v1/me` with the new token gives the handle `bob`. The CLI writes
   `~/.config/katalog/credentials.json` (mode `0600`):

```json
{
  "formatVersion": 1,
  "current": "https://www.katalog.acmealias.org",
  "instances": {
    "https://www.katalog.acmealias.org": {
      "handle": "bob",
      "kind": "oauth",
      "accessToken": "katalog_at_q8Xr…",
      "refreshToken": "katalog_rt_m2Lw…",
      "expiresAt": "2026-11-26T09:00:00Z",
      "scopes": ["katalog", "git:write"]
    }
  }
}
```

Then the workspace:

```
$ katalog setup-git
Configured git to use katalog for https://www.katalog.acmealias.org (in ~/.gitconfig).
$ git clone https://www.katalog.acmealias.org/git/bob/my-go-workspace.git ~/katas/my-go-workspace
Cloning into '/home/bob/katas/my-go-workspace'...
```

`setup-git` added two lines to `~/.gitconfig` (Decision 11); git asked `katalog git-credential get`
for a password and got the access token. Bob opens `~/katas/my-go-workspace` in Claude Code.

**1. Find a kata.** Claude Code follows the `katalog-find-kata` skill:

```
$ katalog search go channels --difficulty intermediate --for-me
KATA                     VERSION  DIFFICULTY    TIME    TITLE
katalog/go-worker-pool   v1.0.0   intermediate  60 min  Worker pool with channels
alice/go-pipelines       v2.1.0   intermediate  45 min  Pipelines and fan-out
2 katas (semantic search: used)
```

The instance came from `.katalog/workspace.json` (Decision 5); no `--instance` was needed. With
`--json` the output is the api's answer verbatim (`{"results":[…],"semantic":"used"}`).

**2. Start.** Bob picks the first one. `katalog-start` skill:

```
$ katalog start katalog/go-worker-pool
Started attempt go-worker-pool-1 at katalog/go-worker-pool v1.0.0.
Cloning into '/home/bob/katas/my-go-workspace/attempts/go-worker-pool-1'...

Worker pool with channels: 3 objectives
  bounded-concurrency  At most N jobs run at the same time
  all-results          Every job produces exactly one result
  clean-cancellation   Cancellation stops the pool without leaks
Learner instructions: attempts/go-worker-pool-1/README.md

Next: cd attempts/go-worker-pool-1
```

Behind it: `POST /api/v1/attempts {"kata":"katalog/go-worker-pool"}` → 201 with `name`
`go-worker-pool-1`, `cloneUrl` `https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git`.
The CLI found the workspace root by walking up from the current directory to the folder holding
`.katalog/workspace.json`, then ran

```
git clone \
  -c credential.https://www.katalog.acmealias.org.helper= \
  -c 'credential.https://www.katalog.acmealias.org.helper=!katalog git-credential' \
  https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git \
  /home/bob/katas/my-go-workspace/attempts/go-worker-pool-1
```

with `GIT_TERMINAL_PROMPT=0` (git must never wait for typed input under an agent). The resulting
`attempts/go-worker-pool-1/.git/config` contains:

```ini
[remote "origin"]
	url = https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[credential "https://www.katalog.acmealias.org"]
	helper =
	helper = !katalog git-credential
```

No token. The "Learner instructions" line comes from `manifest.Load` on the fresh clone
(`instructions.learner.file`); for inline instructions it says `inline in katalog.yaml`.

**3. Work, save, submit.** Claude Code and Bob write `pool.go`. Bob commits. The `katalog-submit`
skill:

```
$ cd attempts/go-worker-pool-1
$ git commit -am "Workers, results in order"
$ katalog submit
Pushing main to origin...
To https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git
   7d1e04b..a1b2c3d  main -> main
Submitted a1b2c3d as submission/1 of go-worker-pool-1 (katalog/go-worker-pool v1.0.0).
Next: review it against the kata's checks (katalog review post), or wait for a review.
```

Behind it (Decision 13): the CLI read `git remote get-url origin`, saw it starts with
`https://www.katalog.acmealias.org/git/` and parsed `bob/go-worker-pool-1`; `GET /api/v1/attempts`
found Bob's attempt named `go-worker-pool-1` with `branch` `main`; the current branch is `main`, so
it ran `git push origin main` (git asked the helper for a password); `git rev-parse --verify
HEAD^{commit}` gave the full id; `POST /api/v1/attempts/0193d1…/submissions
{"commit":"a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"}` → 201 `number 1`.

Had Bob left `notes.txt` modified, the output would start with
`warning: uncommitted changes are not part of this submission`. Had he been on a branch `try-2`:

```
$ katalog submit
katalog: submissions must be on the attempt's branch main; you are on try-2 (git switch main)
$ echo $?
1
```

**4. AI review.** The `katalog-review` skill has the AI check out the commit, judge every check of
`katalog.yaml`, and post:

```
$ katalog review post --file - <<'EOF'
{"verdict":"needs_work",
 "summary":"Workers and result ordering are right; cancellation leaks the feeder goroutine.",
 "objectives":[
   {"id":"bounded-concurrency","met":true},
   {"id":"all-results","met":true},
   {"id":"clean-cancellation","met":false,
    "comment":"After ctx is cancelled the feeder goroutine blocks on the jobs channel forever."}]}
EOF
Posted AI review of submission/1: needs_work, 2 of 3 objectives met (self-reported).
```

The same with flags, for an agent that prefers them:

```
$ katalog review post --verdict needs_work \
    --summary "Workers and result ordering are right; cancellation leaks the feeder goroutine." \
    --met bounded-concurrency --met all-results \
    --unmet "clean-cancellation=After ctx is cancelled the feeder goroutine blocks forever."
```

Both send `POST /api/v1/submissions/0193d4…/reviews` with `"reviewerKind":"ai"` added by the CLI.
The submission defaulted to the attempt's latest one.

**5. Status.**

```
$ katalog status
go-worker-pool-1: katalog/go-worker-pool v1.0.0, needs_corrections, 2 of 3 objectives
  [x] bounded-concurrency  At most N jobs run at the same time
  [x] all-results          Every job produces exactly one result
  [ ] clean-cancellation   Cancellation stops the pool without leaks
      After ctx is cancelled the feeder goroutine blocks on the jobs channel forever.
submission/1  a1b2c3d  2026-11-26 09:12  ai needs_work (deciding)
local: branch main, up to date with origin, clean
```

**6. Next day, other laptop.** Bob clones his workspace there and says "continue the worker pool":

```
$ katalog attempts
NAME              KATA                    VERSION  STATUS             PROGRESS  LAST ACTIVITY
go-worker-pool-1  katalog/go-worker-pool  v1.0.0   needs_corrections  2/3       2026-11-26 09:20
$ katalog resume go-worker-pool-1
Cloning into '/home/bob/work/my-go-workspace/attempts/go-worker-pool-1'...
go-worker-pool-1: katalog/go-worker-pool v1.0.0, needs_corrections, 2 of 3 objectives
...
```

Run again in the same place, `resume` fast-forwards instead (`git pull --ff-only`).

**7. A month later.** The refresh token has expired:

```
$ katalog attempts
katalog: your login to https://www.katalog.acmealias.org has expired; run: katalog login
$ echo $?
3
```

and the entry is gone from `credentials.json`. Exit code 3 tells the agent to ask Bob to log in
rather than to retry.

## Decisions

### 1. One binary, standard-library `flag`, logic in `internal/cli`

`backend/cmd/katalog/main.go` is three lines: `os.Exit(cli.Main(os.Args[1:], cli.OS()))`.
Everything else is in `backend/internal/cli`, so tests call `cli.Main` in-process with fake stdin,
stdout, stderr, environment, working directory, browser opener and HTTP base, and assert on output
and exit code.

Commands are a `map[string]command` (`command{run func(*ctx, []string) error, usage string}`); `kata`
and `review` are groups whose first argument picks the subcommand. Each command builds its own
`flag.FlagSet` with `ContinueOnError`, adds the common flags (`--json`, `--instance`), and parses
with one helper:

```go
// parseArgs lets flags and positional arguments mix: "search go channels --language go".
// "--" ends flag parsing. ponytail: a flag value starting with "-" needs the --flag=value form.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if n := len(args) - len(rest); n > 0 && args[n-1] == "--" { // Parse consumed a "--"
			return append(pos, rest...), nil
		}
		if len(rest) == 0 {
			return pos, nil
		}
		pos, args = append(pos, rest[0]), rest[1:]
	}
}
```

`katalog search -- --weird` therefore searches for `--weird`; the unit-test table covers it.

Why mixing matters: Go's `flag` stops at the first non-flag argument, so `katalog search go channels
--language go` would search for the words `go channels --language go`. Agents put flags anywhere.

Global flags go **after** the command (`katalog search --json …`), and every command accepts them.
`katalog --json search` is a usage error with a hint. One position is simpler to document and to
parse than two.

`--help` / `-h` on any command prints its usage to stdout and exits 0; an unknown command or flag
prints the error and the short usage to stderr and exits 2. `katalog`, `katalog help` and
`katalog help <command>` print usage.

**Rejected:**
- **`spf13/cobra`** (+ `spf13/pflag`): the de-facto standard, POSIX flags, generated completion.
  Two dependencies and a code-generation-shaped style for 15 commands that the 20-line helper and a
  map cover. Completion is a non-goal. If the command tree grows (workspaces, packaging,
  `kata publish`), switching is mechanical because commands are already functions over parsed args.
- **`urfave/cli`, `alecthomas/kong`**: same trade-off; kong's struct tags are elegant but another
  dependency to audit for a binary learners run with their tokens.
- **A single global `FlagSet`**: flags of different commands would collide (`--all` means nothing
  to `search`), and `--help` per command would be impossible.

### 2. The command surface

Names are fixed by L5's templates; the table is the full surface. "API" is what each command calls.

| Command | API | Needs login | Notes |
|---|---|---|---|
| `login` | metadata, `/oauth/authorize`, `/oauth/token`, `GET /api/v1/me` | no | Decision 6, 7 |
| `logout` | `POST /oauth/revoke` | no | forgets locally even when revocation fails |
| `whoami` | `GET /api/v1/me`, `GET /api/v1/auth/token` | yes | never prints the email |
| `search` | `GET /api/v1/search/katas` | only for `--for-me` | sends the token when logged in |
| `attempts` | `GET /api/v1/attempts?state=open` (`--all`: no state, `--completed`) | yes | |
| `start` | `POST /api/v1/attempts`, git clone | yes | `--no-clone` |
| `resume` | `GET /api/v1/attempts`, git clone or pull | yes | |
| `submit` | `GET /api/v1/attempts`, git push, `POST …/submissions` | yes | `--commit <rev>` |
| `status` | `GET /api/v1/attempts`, `GET /api/v1/attempts/{id}`, local git | yes | `--attempt` |
| `review post` | `GET /api/v1/attempts[/{id}]`, `POST /api/v1/submissions/{id}/reviews` | yes | `--submission`, `--attempt` |
| `kata init` | none | no | offline |
| `kata validate` | none | no | offline |
| `kata create` | `POST /api/v1/katas`, git clone or remote add | yes | `--owner`, `--here` |
| `setup-git` | none | yes (checks a login exists) | writes `~/.gitconfig` |
| `git-credential` | `/oauth/token` when refreshing | — | hidden from usage |
| `version` | none | no | `debug.ReadBuildInfo` main version, `dev` for `(devel)` |

An **attempt reference** (`resume <attempt>`, `--attempt`) is the attempt's repository name
(`go-worker-pool-1`) or its id (UUID). Names are what people and agents see in `katalog attempts`;
ids are what `--json` output carries. A **kata reference** is `<owner>/<name>` with an optional
`@<version>` (`katalog/go-worker-pool@v1.0.0`), validated locally with the same lowercase-slug rules
as repositories so a typo fails fast with exit 2.

### 3. Output: human by default, one JSON value with `--json`

**Human mode** is short, aligned text (`text/tabwriter` for tables), dates in local time as
`2006-01-02 15:04`, no colours. Each command that changes something ends with one `Next:` line
naming the natural next step, because the reader is often an AI that follows hints well.

**`--json` mode** writes **exactly one JSON value** to stdout, then a newline:

- commands that wrap one api call print the api's object unchanged (`search`, `attempts` as
  `{"attempts":[…]}`, `whoami` as `{"instance","user":{id,handle,displayName,role},"token":<token
  description>}`, `review post`, `kata create`);
- commands that add local facts add fields next to the api's: `start`/`resume` print the attempt
  plus `"path"` (absolute clone path, or `null` with `--no-clone`); `submit` prints the submission
  plus `"attempt":{"id","name"}` and `"pushed":true`; `status` prints
  `{"attempt":<detail>,"local":{"path","branch","ahead","behind","dirty"}}`;
- offline commands: `kata validate` prints `{"valid":true,"file":"katalog.yaml"}` or
  `{"valid":false,"errors":[{"file","line","path","message"}]}`; `kata init` prints
  `{"files":["katalog.yaml","README.md"]}`; `login` prints `{"instance","handle"}`; `logout`
  `{"instance","revoked":true|false}`; `version` `{"version"}`.
- **errors** print the envelope the api uses, plus the HTTP status when there was one:
  `{"error":{"code":"unknown_commit","message":"…","status":422}}`.

stderr carries everything else in both modes: warnings, the login URL, git's own progress. An agent
reading stdout never sees git noise; a human sees everything in the terminal.

CLI-side error codes (api codes pass through unchanged):

| Code | When | Exit |
|---|---|---|
| `usage` | bad flags, arguments, references | 2 |
| `no_instance` | no instance from flag, environment, workspace or a previous login | 2 |
| `not_logged_in` | no credentials for the instance | 3 |
| `session_expired` | refresh failed with `invalid_grant` | 3 |
| `login_failed` | browser flow denied, timed out, or `state`/`iss` mismatch | 3 |
| `unreachable` | network error, timeout, non-JSON answer, 5xx without envelope | 4 |
| `not_in_attempt` | `submit`/`status`/`review post` outside an attempt folder and without `--attempt` | 1 |
| `wrong_branch` | `submit` on another branch than the attempt's | 1 |
| `git_failed` | a git command exited non-zero (its stderr was already shown) | 1 |
| `git_missing` | `git` not on `PATH` | 1 |
| `invalid_manifest` | `kata validate` found errors | 1 |
| `exists` | the clone target or a scaffold file already exists | 1 |
| `bad_workspace` | `.katalog/workspace.json` is unreadable, has another `formatVersion` or no `instanceUrl` | 1 |
| `locked` | `credentials.json.lock` could not be taken within 10 seconds (Decision 9) | 1 |
| `invalid_token` | `login --with-token` read something that is not a `katalog_pat_` token | 1 |
| `not_found` | an attempt or submission reference matches nothing | 1 |
| `no_submission` | `review post` on an attempt without submissions | 1 |
| `not_a_repository` | `kata create --here` outside a git repository | 1 |
| `interrupted` | Ctrl-C cancelled the command | 130 |

Added during implementation: the codes from `bad_workspace` down were not named in the first draft;
each covers a case the draft described only by its exit code. `interrupted` keeps Decision 6's "exits
130": the first Ctrl-C cancels the command's context (so a pending login stops its listener), and
`Main` maps the cancellation to 130.

Rejected: **`--output json|yaml|table`**: one machine format is enough; YAML adds a dependency path
and nothing for agents. Rejected: **JSON Lines / streaming** for lists: lists are small (no paging
in L3's attempts list) and one value is easier to parse. Rejected: **errors only on stderr in JSON
mode**: an agent would have to parse two streams; the exit code tells it to look for `error`.

### 4. Exit codes

| Code | Meaning | What an agent should do |
|---|---|---|
| 0 | success | continue |
| 1 | the operation failed or was refused (api 4xx other than 401, git failure, invalid manifest, not in an attempt) | read the message; fix the input or the repository |
| 2 | usage error | fix the command line (see `--help`) |
| 3 | login needed (no credentials, expired, revoked, api 401, browser login failed) | ask the learner to run `katalog login` |
| 4 | the instance could not be reached or failed (transport error, 5xx, 503 `git_unavailable`) | retry later |

Mapping from api answers: 401 → 3, 5xx and transport errors → 4, every other non-2xx → 1. A 403 is
1, not 3: logging in again would not help (`forbidden`, `insufficient_scope`).

Rejected: **one code per error** (`sysexits.h`-style 64–78): too many for agents to learn; the error
code in `--json` output is the fine-grained channel. Rejected: **0/1 only**: "retry", "ask for login"
and "fix it" are genuinely different reactions.

### 5. Which instance

One CLI talks to several instances (the SaaS, a company's self-hosted one, the owner's local dev
stack). Every command that needs one resolves it in this order, first hit wins:

1. `--instance <url>`;
2. the environment variable `KATALOG_INSTANCE`;
3. `instanceUrl` of the nearest `.katalog/workspace.json`, found by walking up from the current
   directory to the filesystem root (an attempt folder `attempts/go-worker-pool-1/` inside a
   workspace therefore finds the workspace's file);
4. `current` in `credentials.json`: the instance of the most recent successful `login`.

None of them → `no_instance` (exit 2): "no Katalog instance known; run katalog login --instance
<url>". There is deliberately **no built-in default**: the public SaaS domain is not decided, and a
self-hosted learner must never send credentials to the wrong server by accident.

A `workspace.json` with a `formatVersion` other than `1` or without `instanceUrl` is an error naming
the file (exit 1), not silently skipped: a broken workspace file would otherwise route a learner to
a different instance.

**URL rules** (normalisation, before anything is sent): a missing scheme becomes `https://`; one
trailing `/` is removed; the URL must be `https` with no path, query or fragment, except that `http`
is allowed for the loopback hosts `localhost`, `127.0.0.1` and `[::1]` (tests, and a bare local
api). `katalog.acmealias.org` becomes `https://katalog.acmealias.org`. No `www.` is guessed.

**Issuer check.** `login` fetches the metadata and requires `issuer` to equal the normalised URL. If
a learner types `katalog login --instance katalog.acmealias.org` and the server's issuer is
`https://www.katalog.acmealias.org` (the metadata request may even have been redirected there), the
CLI stops: "this instance calls itself https://www.katalog.acmealias.org; run: katalog login
--instance https://www.katalog.acmealias.org" (exit 1). Following the redirect silently would mean
trusting whatever the first host redirects to with the learner's login.

Rejected: **matching an attempt's `origin` URL against stored instances** as a fifth source: a
three-line convenience for attempts cloned outside workspaces after logging into a second instance.
`ponytail:` not built; the workspace file or `--instance` covers it.

### 6. Browser login: authorization code + PKCE over a loopback redirect

The flow is the worked example's steps 1–7. Details that matter:

- **OAuth library**: `golang.org/x/oauth2`, already a direct dependency. `oauth2.Config{ClientID:
  "katalog-cli", Endpoint: {AuthURL, TokenURL, AuthStyle: oauth2.AuthStyleInParams}, RedirectURL,
  Scopes: ["katalog", "git:write"]}`; `oauth2.GenerateVerifier()`, `AuthCodeURL(state,
  oauth2.S256ChallengeOption(v), oauth2.SetAuthURLParam("resource", instance+"/api"))`,
  `Exchange(ctx, code, oauth2.VerifierOption(v))`. `AuthStyleInParams` because public clients send
  `client_id` in the form body, not as Basic auth. Refresh (Decision 9) uses the same `Config`'s
  `TokenSource`. Revocation is a plain form POST (x/oauth2 has none).
- **Scopes `katalog git:write`**: the CLI needs the api and pushes. `git:write` implies `git:read`.
- **Resource `<instance>/api`**: an *audience binding*: the token is valid at the api and, because
  git hosting checks no resource, at git, but the MCP server refuses it (its design, Decision 5).
  A token copied out of `credentials.json` into an MCP config therefore fails closed. Requesting no
  resource would make the token valid everywhere for no benefit.
- **Listener**: `net.Listen("tcp", "127.0.0.1:0")`, an `http.Server` with one handler for
  `GET /callback`; other paths 404. `127.0.0.1` exactly, never `localhost`: the built-in client's
  registered URI is `http://127.0.0.1/callback`, the AS compares the host exactly, and `localhost`
  may resolve to `::1` first.
- **Callback checks**: `state` must equal ours, otherwise the request is answered 400 and
  **ignored** (the CLI keeps waiting: a stray request from another local process must not abort a
  login it cannot complete). With our `state`: `iss` must equal the issuer when present, and must
  be present when the metadata says `authorization_response_iss_parameter_supported: true` (the
  Katalog AS does), or the login fails; an `error` parameter fails the login with its
  `error_description` (`access_denied` → "the login was denied in the browser"); otherwise the code
  is exchanged.
- **Callback page**: tiny inline HTML, `Content-Type: text/html; charset=utf-8`,
  `Content-Security-Policy: default-src 'none'`, `Cache-Control: no-store`; it says success or the
  error and "you can close this tab". No redirect to the instance (the referrer would leak the code
  in some browsers; the page has no links).
- **Timeout**: 5 minutes, then `login_failed` (exit 3). Ctrl-C (SIGINT) cancels the context and
  exits 130 by Go's default signal behaviour; nothing is written.
- **Browser**: opened with the platform command, its errors ignored; `--no-browser` skips it. The URL
  is always printed to stderr, so a learner on a machine where `xdg-open` does nothing can copy it.
  The browser must run **on the same machine** as the CLI (the redirect goes to its `127.0.0.1`);
  the printed text says so. Over SSH use `--with-token` (Decision 7).
- **After the exchange**: `GET /api/v1/me` for the handle; then the credentials are saved (Decision
  8) and `current` is set. A previous login to the same instance is replaced, and its refresh token
  is revoked best-effort (so connected applications in the web UI do not pile up).
- **The printed hint** `To use plain git clone with this instance, run: katalog setup-git` appears
  only when the global git config does not already have the helper for this instance.

**Rejected:**
- **Device authorization grant** (RFC 8628, "enter code ABCD-EFGH at …/device"): perfect for SSH
  sessions and containers, but the AS does not implement it; adding it is a server change (new
  endpoint, polling, a code-entry page) for a case `--with-token` covers. Candidate for the packaging
  or a later auth change.
- **Paste-the-redirect-URL** (the browser shows the failed `127.0.0.1` page; the user copies its URL
  into the terminal): works over SSH without server changes, but it is fiddly for beginners and
  invites pasting codes into chats. `--with-token` is the honest headless path.
- **A fixed port** (`127.0.0.1:8765`): collides with whatever else uses it; the AS ignores loopback
  ports precisely so native apps can take any free one.
- **A private-use URI scheme** (`katalog://callback`): needs OS-level handler registration per
  platform; impossible with `go install`.
- **Dynamic client registration per install**: the built-in `katalog-cli` exists so the CLI needs
  no registration and the consent page shows a verified name.

### 7. Headless login: `--with-token`

```
$ katalog login --instance https://www.katalog.acmealias.org --with-token < ~/pat.txt
Logged in to https://www.katalog.acmealias.org as bob (personal access token "build box", expires 2027-02-24).
```

Reads one line from stdin (whitespace trimmed), requires the `katalog_pat_` prefix, calls `GET
/api/v1/auth/token` with it (which validates it and gives handle, scopes, name, expiry), and saves
`{"kind":"pat","accessToken":…,"expiresAt":…}` with no refresh token. It warns (stderr) when the
scopes lack `katalog` (api commands will fail with 403) or `git:write` (`submit` will fail). The
token is never accepted as a command-line argument: argv is visible to every local user in `ps`
and lands in shell history.

PAT logins are never refreshed. When a PAT expires or is deleted, the api answers 401 and the CLI
says "your personal access token for … is no longer valid; run katalog login" (exit 3) and forgets
it. `logout` of a PAT login forgets it locally and does **not** revoke it (revoking a PAT deletes
it; the learner may use it elsewhere): it prints "the token itself still exists; delete it in your
account settings if you no longer need it".

Rejected: **`KATALOG_TOKEN` environment variable** overriding stored credentials: the obvious CI
switch, but there is no CI use of the CLI yet, and it adds a precedence rule to every command and to
the credential helper. Easy to add later (`ponytail:` noted in `credentials.go`).

### 8. Storing tokens: one JSON file, not the OS keyring (MVP)

**Where:** `$KATALOG_CONFIG_DIR/credentials.json` when that variable is set (tests, unusual setups),
otherwise `os.UserConfigDir()/katalog/credentials.json`: `~/.config/katalog/` on Linux (or
`$XDG_CONFIG_HOME/katalog/`), `~/Library/Application Support/katalog/` on macOS,
`%AppData%\katalog\` on Windows.

**How:** the directory is created `0700`, the file is written `0600` by writing a temporary file in
the same directory (`os.CreateTemp`, `Chmod 0600` before any byte is written), `Sync`, and
`os.Rename` over the old file, so a crash never leaves half a file and a reader never sees one.
Reading a file whose mode allows group or other access prints a warning naming the file (not an
error: some file systems cannot express the mode). On Windows the mode bits mean little; the file
lives in the user's profile, which is the usual protection there.

**Format:** shown in the worked example. `formatVersion` 1; `current`; `instances` keyed by the
normalised instance URL; each entry `handle`, `kind` (`oauth`|`pat`), `accessToken`,
`refreshToken` (oauth only), `expiresAt` (RFC 3339; for a PAT its expiry), `scopes`. Unknown
`formatVersion` → error naming the file and "log in again" (the CLI never rewrites a file it does
not understand).

**Why a file:** the CLI's main consumers are agents and `git` running the credential helper in
non-interactive processes, often on headless machines, in containers, over SSH, or in WSL. A keyring
there is frequently absent or locked (Linux Secret Service needs a D-Bus session and an unlocked
collection; macOS Keychain may pop a GUI prompt the agent cannot answer). A file always works, and
it is what `gh` falls back to, what `gcloud`, `kubectl`, `docker` (without `credsStore`) and `npm`
use. The protection is the same as for `~/.ssh/id_ed25519`: file permissions. The damage of a
stolen file is bounded: access tokens live an hour, the refresh token is single-use with reuse
detection (a thief and the learner both refreshing revokes the grant), and the learner can
disconnect "Katalog CLI" under connected applications in the web UI.

**Rejected for the MVP: OS keyring** (`zalando/go-keyring` or `99designs/keyring`): a new
dependency with platform-specific code (and cgo on macOS for some), and a fallback to a file would be
needed anyway for the headless cases above, so the file code exists regardless. Upgrade path: a
`credentialStore` interface with the file as the only implementation today is **not** built
(`ponytail:` no abstraction until a second store exists); when the keyring arrives, the two
functions `loadCredentials` / `saveCredentials` become the seam.

Rejected: **tokens in `.katalog/workspace.json` or the workspace**: workspaces are git repositories;
L5 forbids secrets in them. Rejected: **one file per instance**: the `current` pointer and atomic
updates are simpler in one file; the file stays tiny.

### 9. Refreshing tokens, safely across processes

Before each api call and in the credential helper, the CLI takes the instance's entry and, if it is
an OAuth entry whose `expiresAt` is less than **2 minutes** away, refreshes it with the refresh
token (`grant_type=refresh_token`, `client_id=katalog-cli`) and saves the new pair.

The danger: rotation plus reuse detection. `katalog submit` runs `git push`, git runs `katalog
git-credential get` as a **child process**, and an agent may run two `katalog` commands at once. If
two processes refresh with the same refresh token, the second presentation is a *reuse*, and the AS
revokes the grant: both processes, and every later command, are logged out. So refreshes are
serialised with a lock file:

1. Create `credentials.json.lock` with `O_CREATE|O_EXCL` (atomic on every OS and on NFS v3+),
   writing the PID. If it exists, retry every 50 ms; if it is older than 30 seconds (mtime), it is
   stale (a killed process): remove it and retry; give up after 10 seconds with the error "could not lock
   …/credentials.json.lock; delete it if no katalog command is running" (exit 1).
2. Under the lock, **re-read** the file. If another process already refreshed (the entry's access
   token differs and is fresh), use it and stop.
3. Otherwise refresh (HTTP timeout 15 s, below the 30 s stale threshold), save atomically, release
   (remove the lock file).

Additionally the CLI refreshes *before* starting git when the token is near expiry, so the helper
child normally finds a fresh token and never needs the lock while its parent holds it. (The parent
never holds the lock while waiting for git, so there is no deadlock either way.)

A refresh answered `invalid_grant` (expired, revoked, reused, user disabled) removes the entry,
saves, and fails with `session_expired` (exit 3). Network errors keep the entry and fail with
`unreachable` (exit 4). An api call answered 401 even though the token looked fresh (revoked in the
web UI) triggers **one** refresh-and-retry; a second 401 is `session_expired`.

Rejected: **`flock(2)` / `LockFileEx`** through `golang.org/x/sys`: correct and auto-released on
crash, but two OS-specific implementations behind build tags for a lock held for one HTTP request;
the stale-after-30-s rule covers crashes. Rejected: **no lock** ("races are rare"): the failure mode
is a silent logout of every terminal plus an agent stuck on exit 3, and the trigger (`submit` →
`git push` → helper) is the main flow, not an edge case.

### 10. Git credentials: the CLI is git's credential helper

A **git credential helper** is a program git runs whenever it needs a username and password for a
URL. git writes `protocol=https`, `host=www.katalog.acmealias.org` (and more) to its stdin, the
helper answers `username=…` and `password=…`. git calls it with `get` before a request, `store`
after a success and `erase` after the server rejected the answer.

`katalog git-credential <get|store|erase>` implements it:

- `get`: read `key=value` lines up to a blank line or EOF. Find the stored instance whose scheme and
  host (with port) equal `protocol` and `host`. If found and logged in: refresh if needed (Decision
  9), answer `username=katalog` and `password=<access token>`, exit 0. If not found or not logged
  in: write `katalog: not logged in to https://…; run: katalog login --instance https://…` to
  stderr (git shows it) and answer `quit=1`, which tells git to stop asking further helpers and
  not to prompt. A refresh that fails with `session_expired` behaves the same.
- `store`: ignored (exit 0). The CLI is the store.
- `erase`: if the erased password equals the stored access token, mark it expired (set `expiresAt`
  to the zero time) so the next `get` refreshes. A PAT entry is left alone.
- Unknown operation: exit 0 with no output (git's convention for helpers).

**Per-clone configuration.** Every clone the CLI makes (`start`, `resume`, `kata create`) passes
`-c credential.<origin>.helper=` and `-c 'credential.<origin>.helper=!katalog git-credential'` to
`git clone`, where `<origin>` is the instance's `scheme://host[:port]`. `git clone -c` writes the
values into the new repository's `.git/config` *before* fetching, so the clone itself uses them.
The first, empty value **resets** the helper list git built from system and global config, so a
global `credential.helper=store` or `osxkeychain` neither answers for Katalog (wrong or stale
password) nor saves the hour-long access token in plain text in `~/.git-credentials`. The `!`
prefix makes git run the value as a shell command, finding `katalog` on `PATH`, so the
configuration survives reinstalling the binary somewhere else. `resume` in an existing clone
re-applies both values with `git config --replace-all` (cheap repair for clones made by hand).

**Every git command the CLI runs** has `GIT_TERMINAL_PROMPT=0` in its environment: if credentials
fail, git fails instead of waiting for a password an agent cannot type. git's stdout and stderr go
to the CLI's stderr.

**Rejected:**
- **Token in the remote URL** (`https://katalog:katalog_at_…@www…/git/…`): lands in
  `.git/config` in plain text, in `git remote -v`, in error messages and in agent transcripts; dies
  after an hour anyway.
- **`http.extraHeader = Authorization: Bearer …` in the repository config**: same leak, same
  expiry. (`development/dev seed` uses it through environment variables only, for one command.)
- **`GIT_ASKPASS` or `-c credential.helper` only on the CLI's own git invocations**: works for
  `katalog submit`, but the learner's (and the agent's) own `git push`/`git pull` in an attempt
  folder would then prompt for a password. Agents run plain git all the time (the skills say "git
  push origin main").
- **A separate `git-credential-katalog` binary** (git finds `credential.helper=katalog` as
  `git-credential-katalog` on `PATH`): a second binary to install for no gain; `!katalog
  git-credential` works with one.
- **An absolute path to the binary** (`credential.helper=/home/bob/go/bin/katalog git-credential`):
  survives a `PATH` without `katalog`, but breaks when the binary moves (switching from `go install`
  to a package later). The AI tools need `katalog` on `PATH` anyway.
- **Copying a PAT into git's own credential store at login**: long-lived secret in a second place,
  and the learner would have to rotate it by hand.

### 11. `setup-git`: opt-in global configuration

The workspace itself, and any Katalog repository cloned by hand (a kata's upstream to merge a new
version, L3), is cloned by plain `git`, before the CLI is involved. `katalog setup-git` writes the
same two values to the **global** config (`git config --global --replace-all … ''` then `--add …
'!katalog git-credential'`), scoped to the instance's origin, so it touches no other host. It
prints what it wrote. It is idempotent: running it twice leaves exactly the two lines.

Not done automatically by `login` because writing `~/.gitconfig` is a change outside the CLI's own
files that a learner should consent to (`gh` makes the same choice with `gh auth setup-git`).
`login` prints the hint (Decision 6). `logout` does not undo it: the helper simply answers `quit=1`
when logged out.

### 12. Attempt folders: where clones go and how a folder is recognised

**Where `start` and `resume` clone:** inside a workspace (Decision 5's walk found
`.katalog/workspace.json`) into `<workspace root>/attempts/<name>/`, creating `attempts/` if
needed (the workspace's `.gitignore` already ignores it); outside a workspace into `./<name>/`.
`start --no-clone` skips cloning (the attempt still exists and `resume` clones it later). A target
that exists and is not the same attempt's clone is `exists` (exit 1); for `start` the attempt is
already created at that point, and the message says `katalog resume <name>` after moving the
folder away.

**How a folder is recognised as an attempt** (`submit`, `status`, `review post`, and `resume` when
the target exists): `git rev-parse --show-toplevel` finds the repository; `git remote get-url
origin` must start with `<instance>/git/`; the rest, minus an optional `.git`, is `<owner>/<name>`.
The CLI then lists the learner's attempts (`GET /api/v1/attempts`) and takes the one whose
`learner` is `<owner>` and `name` is `<name>`. Not a repository, another remote, or no match →
`not_in_attempt` (exit 1) with "run this inside an attempt folder (attempts/<name>/) or pass
--attempt <name>". An origin whose owner is not the logged-in handle gives "this is <owner>'s
attempt; only the learner can submit" (exit 1). `status` and `review post` accept `--attempt
<name|id>` instead; `submit` does not, because it must push from the folder.

There is **no local state file**: the folder's `origin` plus one api call identify the attempt, so
an attempt cloned by hand works exactly like one cloned by `start`.

`ponytail:` if the learner renamed their handle after cloning, `origin` names the old handle; git
itself already fails then (the old path answers 404), and `resume` into a fresh folder fixes both.

Rejected: **`.katalog/attempt.json` written into the attempt folder**: the attempt is the kata's
repository; an untracked file shows up in every `git status`, and a committed one would be part of
the submission. Rejected: **`git config katalog.attempt <id>` in the clone**: not visible to the
learner, missing in hand-made clones, so the origin lookup would be needed anyway.

### 13. `submit`: push, then submit the commit

1. Recognise the attempt (Decision 12); require the current branch (`git symbolic-ref --short -q
   HEAD`) to be the attempt's `branch` (`main`), else `wrong_branch`. A detached `HEAD` counts as
   another branch. L3 accepts only commits reachable from `main`; checking locally gives a clear
   message instead of 422 `commit_not_on_branch` after a pointless push.
2. If `git status --porcelain` is non-empty, warn on stderr: uncommitted changes are not part of the
   submission. Not an error: generated files, editor droppings and notes are common.
3. Refresh the token if near expiry (Decision 9), then `git push origin <branch>`. A rejected push
   (someone pushed from the other laptop) is `git_failed` with git's own message above it and the
   hint `git pull --rebase` (exit 1).
4. `git rev-parse --verify <rev>^{commit}` with `<rev>` = `--commit` or `HEAD`: full object id (40
   hex, or 64 in a SHA-256 repository). Abbreviations are resolved locally; L3 rejects them.
5. `POST /api/v1/attempts/{id}/submissions {"commit":"<full id>"}`.

With `--commit <rev>`, step 3 still pushes the branch: the commit must be on the server and on
`main`, and pushing the branch is how it gets there. Api error hints in human mode:
`already_submitted` → "this commit is already a submission; commit your corrections first";
`unknown_commit` → "the commit is not on the server; is it on main and pushed?";
`commit_not_on_branch` → "the commit is not on main".

Rejected: **auto-commit** (`git add -A && git commit` inside `submit`): deciding what belongs to a
submission is the learner's call; the skill asks them. Rejected: **`--no-push`**: pushing an
up-to-date branch is a no-op, and a submission of an unpushed commit always fails; there is nothing
to opt out of. Rejected: **fetching the new `submission/N` tag afterwards**: the commit id is printed
and the review skill checks out by id; one more network round trip for nothing.

### 14. `review post`: always an AI review

**Input**, exactly one of:

- `--file <path>` (or `--file -` for stdin): a JSON object with `verdict`, `summary`, `objectives`
  (`[{"id","met","comment"?}]`). Decoded strictly (unknown fields are a usage error, like the api).
  A `reviewerKind` field is accepted only if it is `"ai"`; anything else is a usage error rather
  than being silently overwritten.
- flags: `--verdict passed|needs_work`, `--summary <text>`, `--met <id>` (repeatable), `--unmet
  <id>[=<comment>]` (repeatable; the comment is everything after the first `=`).

Mixing them is a usage error. The CLI adds `"reviewerKind":"ai"` and sends `POST
/api/v1/submissions/{id}/reviews`. It does **not** validate objective ids or the verdict/met
consistency itself: L3 does, with precise `invalid_review` messages that the CLI prints. One source
of truth, no drift.

**Which submission**: `--submission <n|id>` (a number is looked up in the attempt's submissions, an
UUID is used as is), else the attempt's latest submission (highest `number` in the detail). No
submission yet → "nothing to review: submit first (katalog submit)" (exit 1). The attempt comes from
the folder or `--attempt` (Decision 12).

**Coordination with L5** (not edited here): L5's `katalog-review` skill says "post with `katalog
review post`". When L5 is implemented, its skill body should show the heredoc form from the worked
example (`katalog review post --file - <<'EOF' … EOF`): it needs no temporary file, and JSON is
what models produce most reliably. L5's design already expects the CLI to settle the final syntax.

Rejected: **a `--kind human` flag**: human reviews come from the web UI in the MVP (L3 decision);
the CLI posting `human` would invite learners' agents to post "human" reviews in the author's name
if the author ran the agent. Rejected: **validating against the attempt's objectives locally**:
duplicate rules, and the api already answers with a list of what is missing.

### 15. Kata authoring: `kata init`, `kata validate`, `kata create`

**`kata init [dir]`** (default `.`) writes `katalog.yaml` and, if absent, `README.md`, and refuses
(`exists`, exit 1) when any manifest name (`katalog.yaml|yml|json`) already exists. The manifest is
the example kata's shape with placeholders, the `yaml-language-server` schema comment pointing at
`<instance>/api/v1/schemas/kata-manifest/v1.json` when an instance resolves (Decision 5; otherwise
the comment is left out, since there is no default instance), and a commented-out `license` line:

```yaml
# yaml-language-server: $schema=https://www.katalog.acmealias.org/api/v1/schemas/kata-manifest/v1.json
formatVersion: 1

title: Go channels
summary: One sentence that tells a learner what they will practise.
authors:
  - name: Bob Example
# Choose a licence (an SPDX identifier, e.g. MIT or CC-BY-SA-4.0); a kata cannot be published without one.
# license: MIT

languages: [go]
topics: [channels]
difficulty: beginner
estimatedMinutes: 30

instructions:
  learner:
    file: README.md

objectives:
  - id: first-objective
    title: What the learner can do when this objective is met
    checks:
      - One statement a reviewer can judge as true or false about the learner's code.
```

`title` comes from the directory name (`go-channels` → `Go channels`); the author name from `git
config user.name`, else `Your Name`; flags `--title`, `--license`, `--language` override. Without
`--license` the scaffold **does not validate**, on purpose: L2 has no default licence and the choice
belongs to the author; `kata validate` then says `katalog.yaml: license: required`, which is the
reminder. `README.md` gets a heading and one "Describe the task" paragraph.

**`kata validate [dir]`** runs `manifest.Load(os.DirFS(dir))` (the server's own validator, so
"valid here" means "valid on push", modulo the next sentence) and prints each error as
`katalog.yaml:10: license: …` (exit 1) or `katalog.yaml is valid: Go channels, 3 objectives`
(exit 0). It validates the **working tree**: an instruction file that exists locally but is
gitignored or uncommitted passes here and fails on push. The success line says "(working tree;
commit everything before tagging)". `ponytail:` validating `HEAD` instead would need reading a git
tree (`git archive` into a temp dir); add `--rev` if authors trip over it.

**`kata create <name> [--owner katalog] [--here]`** sends `POST /api/v1/katas {"name"[,"owner"]}`
and then either clones the empty repository into `./<name>/` with the credential configuration of
Decision 10 (default), or with `--here` adds `origin` = `cloneUrl` to the git repository in the
current directory (error if it has an `origin` already) and applies the credential configuration
with `git config`. Output ends with the publishing recipe:

```
Created draft kata bob/go-channels.
Cloning into 'go-channels'...
warning: You appear to have cloned an empty repository.
Next: cd go-channels && katalog kata init, then commit, git push origin main,
      git tag v1.0.0 && git push origin v1.0.0 to publish.
```

Rejected: **`kata publish <version>`** (validate, tag, push): three git commands an author or agent
runs anyway, and the server rejects invalid tags with per-error messages. Deferred until authors ask.
Rejected: **`kata init` writing a valid licence by default**: L2 deliberately has no default licence.

### 16. `search`, `attempts`, `status`, `whoami`: output details

- `search [words…]`: words are joined by spaces into `q`; flags map to `language`, `tool`, `topic`,
  `difficulty`, `maxMinutes` (`--max-minutes`), `owner`, `forMe` (`--for-me`), `limit`. Table
  columns KATA, VERSION, DIFFICULTY, TIME, TITLE, then a summary line with the count and
  `semantic`. No results: "no katas found". The api validates values; its 400 message is shown.
- `attempts`: `--all` (no `state`), `--completed` (`state=completed`), default `state=open`; both
  flags → usage error. Columns NAME, KATA, VERSION, STATUS, PROGRESS (`met/total`), LAST ACTIVITY;
  inside a workspace, a trailing `*` marks attempts present in `attempts/`, with a legend line.
- `status`: the worked example's layout: header line, one line per objective (`[x]`, `[ ]`, `[-]`
  before any review) with the deciding review's comment for unmet ones, one line per submission
  with its deciding review, and `local:` from `git status --porcelain=v2 --branch` (branch, ahead /
  behind `origin`, clean or "N files changed"). With `--attempt` and no local clone of it, the
  `local` line reads `not cloned here` and `--json` has `"local":null`.
- `whoami`: `bob (Bob Example) on https://www.katalog.acmealias.org` and `token: oauth, scopes
  katalog git:write, expires 2026-11-26 10:00` (for a PAT: its name). Email is never shown; MCP's
  `whoami` makes the same choice.

### 17. HTTP client conventions

One `http.Client` with a 30-second timeout (15 s for token requests), `User-Agent: katalog-cli/<version>`,
`Accept: application/json`. Responses over 8 MiB, or 2xx responses that are not JSON, are
`unreachable` (a proxy's HTML error page, a misconfigured instance). Error bodies are parsed as the
api envelope `{"error":{"code","message"}}`; without one, the code is `http_<status>`. Request
bodies are JSON. The bearer token is never logged, never printed, and never part of an error
message. `--verbose` is not offered (`ponytail:` add `KATALOG_DEBUG=1` request logging without
headers when debugging needs it).

TLS uses the system roots. Against the local dev stack without a real certificate, Go honours
`SSL_CERT_FILE` on Linux; `docs/development.md` says so. There is no `--insecure` flag.

### 18. Distribution and the development stack

- **`go install gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest`** is the install command.
  It is already L5's `KATALOG_CLI_INSTALL` default, so `AGENTS.md` of every workspace is right
  without a change. `@latest` resolves to the newest `backend/v*` tag of the repository (the module
  lives in the `backend/` subdirectory, so its tags carry that prefix) or, with no tag, to the
  default branch's newest commit. Requirements: Go 1.26 and the GitLab project being public.
  Importing `internal/manifest` pulls `go.yaml.in/yaml/v3` into the binary; the rest of the module
  (GORM, pgx) is not linked because the CLI does not import it.
- **`development/dev cli [args…]`** builds the binary in the tools container
  (`CGO_ENABLED=0 go build -o /app/development/data/bin/katalog ./cmd/katalog`; the result is a
  static Linux binary that runs on the host) and then runs it on the host with the given arguments.
  `development/data/` is already gitignored. For the credential helper to work, `katalog` must be on
  `PATH`; `docs/development.md` suggests `ln -s "$PWD/development/data/bin/katalog"
  ~/.local/bin/katalog`.
- Packaging (goreleaser-style release binaries, checksums, Homebrew/Scoop, a short
  `https://www.katalog.acmealias.org/install` page) is the later packaging change; it will replace the
  `KATALOG_CLI_INSTALL` default.

### 19. Testing

All tests are in `backend/internal/cli`, run by `backend/scripts/test.sh` like everything else, no
database. A test helper `run(t, env, args...) (stdout, stderr string, code int)` calls `cli.Main`
with an injected environment (`KATALOG_CONFIG_DIR` in `t.TempDir()`, working directory, a browser
func).

- **Flags** (`flags_test.go`): the `parseArgs` table (flags before, after and between words; `--`;
  `--flag=value`; unknown flag → exit 2; `--help` → exit 0 and usage on stdout); kata and attempt
  reference parsing (`alice/go-worker-pool@v1.0.0`, `Alice/x` → usage, `a/b@1.0` → usage);
  `review post` flag combinations (`--unmet id=comment with = inside`).
- **Instance** (`instance_test.go`): resolution order with all four sources; `workspace.json` found
  from `attempts/x/sub/dir`; bad `formatVersion` → exit 1; URL normalisation table (`katalog.acmealias.org`,
  trailing slash, `http://example.org` rejected, `http://127.0.0.1:8080` accepted, path rejected).
- **Login** (`oauth_test.go`) against `fakeAS`, an `httptest.Server` implementing metadata,
  `/oauth/authorize` (validates `client_id`, `redirect_uri` host `127.0.0.1` and path `/callback`,
  `code_challenge_method=S256`, `resource`, `scope`; then answers **302** to the redirect URI with
  `code`, `state` and `iss`), `/oauth/token` (checks `code_verifier` against the stored challenge;
  rotates refresh tokens; a reused refresh token → `invalid_grant` and marks the grant revoked),
  `/oauth/revoke`, and `/api/v1/me`. The injected browser func does `http.Get(url)` (following the
  302 into the CLI's listener). Cases: success writes the file with mode `0600` and the expected
  entry; issuer mismatch → exit 1 and no listener; `error=access_denied` → exit 3; a callback with
  a wrong `state` first is ignored and the real one completes; wrong `iss` → exit 3; timeout (shortened
  through the injected context) → exit 3; `--with-token` via stdin; re-login revokes the old refresh
  token.
- **Refresh** (`credentials_test.go`): expired entry refreshed before an api call; `invalid_grant`
  removes the entry → exit 3; **two goroutines** refreshing the same near-expired entry through the
  lock produce exactly one `/oauth/token` call and no revocation; a stale lock file (mtime 1 minute
  ago) is taken over; atomic write leaves no temp files; 401 on a fresh token → one refresh and
  retry.
- **Credential helper** (`credhelper_test.go`): `get` with matching host → `username`/`password`;
  other host → `quit=1` and the hint on stderr; `erase` of the current token forces a refresh on
  the next `get`; `store` is a no-op.
- **End to end** (`e2e_test.go`, skipped when `git` or `git http-backend` is unavailable): `fakeAPI`
  (an `httptest.Server`) answers the L2/L3/L4 endpoints the CLI calls from an in-memory attempt
  table and serves `/git/` through `net/http/cgi.Handler` running `git http-backend` with
  `GIT_PROJECT_ROOT` in a temp dir and `GIT_HTTP_EXPORT_ALL=1`, after checking that the Basic
  password equals the current access token (401 with `WWW-Authenticate: Basic` otherwise). The
  submission endpoint checks with `git merge-base --is-ancestor` that the commit is on `main` in the
  bare repo. The credential helper is the test binary itself: `TestMain` checks
  `filepath.Base(os.Args[0]) == "katalog"` and then runs `cli.Main`; the test puts a symlink
  `katalog` → `os.Args[0]` into a temp dir at the front of `PATH`. Flow: a temp workspace with
  `.katalog/workspace.json` → `start` clones into `attempts/go-worker-pool-1` and `.git/config`
  contains the helper lines and no `katalog_` string → commit a file → `submit` pushes and the fake
  api records the full commit id → `status --json` shows `submitted` → `review post` with flags →
  the fake api received `reviewerKind: ai`. Plus: `submit` on another branch → exit 1
  `wrong_branch`; `resume` in the existing folder fast-forwards a commit pushed directly to the bare
  repo.
- **Kata** (`kata_test.go`): `init` in an empty dir then `validate` → exactly one error at
  `license`; `init --license MIT` then `validate` → exit 0; `init` twice → `exists`; `validate` of
  `../../../examples/katas/go-worker-pool` → exit 0; `--json` error shape.

Rejected: **testing against the real api** (Postgres, the oauth package): the server side has its
own tests; the CLI's contract is the HTTP surface, which fakes pin down without a database, keeping
these tests fast and runnable in `check`-less environments. Rejected: **a mock git**: the real `git`
and `git http-backend` are in the dev image and are the point of the test (credential helper,
`clone -c`, push).

### 20. Code layout

```
backend/cmd/katalog/main.go            os.Exit(cli.Main(os.Args[1:], cli.OS()))
backend/internal/cli/
  cli.go          Main, env (stdin/out/err, getenv, cwd, browser, now), command table, usage,
                  error type (code, message, status, exit), output helpers (printJSON, table)
  flags.go        parseArgs, common flags, kata/attempt reference parsing
  instance.go     URL normalisation, workspace.json discovery, resolution order
  credentials.go  file load/save (atomic, 0600), lock file, current entry, refresh orchestration
  oauth.go        metadata, loopback login, token exchange, refresh, revoke (x/oauth2)
  api.go          api client: bearer, envelope → error, 401 retry, size limit
  git.go          run git (GIT_TERMINAL_PROMPT=0), clone with helper config, attempt detection,
                  local state
  credhelper.go   git-credential get/store/erase, setup-git
  cmd_auth.go     login, logout, whoami, version
  cmd_attempt.go  search, attempts, start, resume, submit, status
  cmd_review.go   review post
  cmd_kata.go     kata init / validate / create; scaffold.yaml.tmpl, scaffold-readme.md.tmpl (embed)
  *_test.go       Decision 19; fakeas_test.go, fakeapi_test.go hold the fakes
```

## Risks / Trade-offs

- [`go install` needs Go 1.26, which beginners do not have] → accepted for the MVP; the packaging
  change ships binaries. `AGENTS.md`'s install hint is configurable per instance already.
- [Tokens in a plain file] → `0600`, short access-token life, single-use refresh tokens with reuse
  detection, disconnect in the web UI; keyring is the named upgrade (Decision 8).
- [`!katalog git-credential` needs `katalog` on `PATH` for git] → the error is git's
  "katalog: not found" plus a failed auth; `docs` and the `AGENTS.md` install section say to put
  it on `PATH`; `go install` puts it in `~/go/bin`, usually on `PATH` for Go users.
- [Lock file left behind by a killed process] → stale after 30 seconds; the error message names the
  file.
- [Browser login impossible over SSH] → `--with-token`; device flow is the named server-side
  upgrade.
- [`kata validate` passes on the working tree, push fails on the commit] → said in the success
  line; `--rev` is the upgrade.
- [The CLI's commands drift from L5's templates] → names are taken from L5's spec and design; any
  later rename must touch both (templates are data in the api, regenerated workspaces pick it up).
- [Draft endpoints (L2–L5) change before implementation] → the CLI passes api objects through in
  `--json` and reads few fields (`id`, `name`, `learner`, `branch`, `cloneUrl`, `status`,
  `progress`, `objectives`, `submissions`, `kata`, `version`); tasks reference the drafts' designs.
- [A global `credential.helper` (e.g. `store`) on the learner's machine] → reset by the empty value
  in each clone and in `setup-git`; Katalog tokens never reach `~/.git-credentials`.

## Migration Plan

Additive: a new binary and package, a new `development/dev` command, documentation. No server,
schema or configuration change. Rollback is deleting the binary; learners' `credentials.json` and
the helper lines in clones are harmless without it (git reports the helper missing and falls back
to failing auth). `KATALOG_CLI_INSTALL`'s default already names this binary.

## Open Questions

None blocking. Recorded for later changes:

- Device authorization grant on the AS for SSH and container logins (would make `--with-token` the
  exception).
- Keyring storage once a learner or operator asks for it.
- `katalog workspace create|clone`, `katalog kata publish`, `KATALOG_TOKEN` for CI: each is small
  and waits for a user.
- Packaging and the final install command (replaces `KATALOG_CLI_INSTALL`'s default).
