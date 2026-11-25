## Why

Katalog's learners take *katas* (small coding lessons) with an AI coding tool at their side. The
foundation proposal (`docs/proposals/foundation/index.html`, section "MCP and CLI") calls the CLI
**the backbone**: it handles login, it handles git, and it works in every coding agent that can run
a shell command (Claude Code, Codex, opencode, Cursor's agent, Gemini CLI, a plain terminal). The
MCP server (F4 `mcp-server`) reaches tools without a shell, but it does no git; an attempt is a git
repository, so in the end somebody has to clone, push and hand in commits. That somebody is the
`katalog` command.

When this change is implemented, everything the CLI talks to already exists:

- the OAuth authorization server (archived F3 `oauth-authorization-server`, spec `oauth`) with a
  built-in public client `katalog-cli` whose redirect URI is `http://127.0.0.1/callback` on **any
  port** (RFC 8252 "loopback redirect": the CLI listens on a random local port and the browser is
  sent back to it), PKCE, refresh-token rotation and revocation;
- git hosting (archived L1 `git-hosting`): `https://www.katalog.acmealias.org/git/<owner>/<name>.git`,
  HTTP Basic auth whose password is an access token with scope `git:read`/`git:write`;
- the kata manifest validator `backend/internal/manifest` (archived K1 `kata-manifest`);
- the kata catalogue (L2 `kata-catalogue`: `POST /api/v1/katas`, version tags), attempts and reviews
  (L3 `attempts-and-reviews`: `POST /api/v1/attempts`, `GET /api/v1/attempts[/{id}]`,
  `POST /api/v1/attempts/{id}/submissions`, `POST /api/v1/submissions/{id}/reviews`), search (L4
  `kata-search`: `GET /api/v1/search/katas`);
- workspaces (L5 `workspaces`): a learner's generated home repository with an `AGENTS.md`, agent
  skills and `.katalog/workspace.json`. Its templates **already tell the AI to run** `katalog login
  --instance …`, `katalog search`, `katalog start <owner>/<kata>`, `katalog attempts`, `katalog
  resume <attempt>`, `katalog submit` and `katalog review post`, and promise that attempts are cloned
  into `attempts/<name>/`.

Today none of these commands exist. A learner who clones a workspace and says "start a kata about
Go channels" gets an AI that tries `katalog search` and finds no such program, and cloning an
attempt needs a hand-made personal access token pasted into a git prompt. This is change L6 of the
kata-library split (`docs/proposals/kata-library/changes.html`), the last one of that proposal.

## What Changes

- **New binary `katalog`** at `backend/cmd/katalog`, in the existing Go module, with its logic in
  `backend/internal/cli`. Subcommands are parsed with the standard library's `flag` package plus a
  ten-line helper that lets flags and arguments mix (`katalog search go channels --language go`).
  No new dependency: `golang.org/x/oauth2`, already used for OIDC sign-in, does the OAuth client
  side. Cobra and friends were considered and rejected (design.md, Decision 1).
- **Commands** (names fixed by the workspace templates of L5):

  | Command | What it does |
  |---|---|
  | `katalog login [--instance URL] [--no-browser] [--with-token]` | browser login (OAuth authorization code + PKCE through a loopback redirect); prints the URL when no browser opens; `--with-token` reads a personal access token from stdin for headless machines |
  | `katalog logout` | revokes the CLI's grant on the server and forgets the tokens |
  | `katalog whoami` | handle, instance, token kind, scopes, expiry |
  | `katalog search [words…] [--language --tool --topic --difficulty --max-minutes --owner --for-me --limit]` | kata search |
  | `katalog attempts [--all \| --completed]` | the learner's attempts (open ones by default) |
  | `katalog start <owner>/<kata>[@<version>]` | starts an attempt and clones it into `attempts/<name>/` of the workspace (or `./<name>` outside one) |
  | `katalog resume <attempt>` | clones an existing attempt, or fast-forwards it if it is already there |
  | `katalog submit [--commit <rev>]` | in an attempt folder: pushes the current branch, then submits `HEAD` (or `<rev>`) |
  | `katalog status [--attempt <attempt>]` | the attempt's status, progress, objectives, reviews, and the local git state |
  | `katalog review post [--submission N] (--file review.json \| --verdict … --summary … --met … --unmet …)` | posts an AI review |
  | `katalog kata init [dir]` / `kata validate [dir]` / `kata create <name>` | author tooling: scaffold a manifest, validate it offline with `internal/manifest`, create the kata on the server |
  | `katalog setup-git` | opt-in: lets plain `git clone` of this instance use the CLI's login |
  | `katalog git-credential get\|store\|erase` | the git credential helper (git calls it, people do not) |
  | `katalog version` | build version |

- **Tokens in one file**, `<user config dir>/katalog/credentials.json` (`~/.config/katalog/` on
  Linux), mode `0600`, one entry per instance. A keyring was considered and deferred (Decision 8).
  Access tokens are refreshed automatically; refreshes are serialised across processes by a lock
  file, because the server revokes the whole login when a rotated refresh token is used twice.
- **Git without tokens in `.git/config`.** Every clone the CLI makes is configured with
  `credential.https://www.katalog.acmealias.org.helper = !katalog git-credential`; git asks the CLI
  for a password on every clone, fetch and push and gets a fresh access token. Plain `git push` in an
  attempt folder works the same way. Nothing secret is written into the repository.
- **Two output modes.** Human-readable text by default; `--json` prints exactly one JSON value on
  stdout (the api's object, or an error envelope `{"error":{"code","message"}}`) so agents can parse
  it. Diagnostics and git's progress go to stderr.
- **Documented exit codes**: `0` success, `1` the operation failed or was refused, `2` usage error,
  `3` login needed, `4` the instance could not be reached or failed (worth retrying).
- **Distribution**: `go install gitlab.rand0m.me/share/katalog/backend/cmd/katalog@latest`, the
  install hint L5 already renders into `AGENTS.md` (`KATALOG_CLI_INSTALL`'s default stays). A new
  `development/dev cli [args]` builds the binary into `development/data/bin/katalog` and runs it.
  Packaging (release binaries, Homebrew, a package index) is a later change.
- **Tests**: flag parsing tables; the loopback login against an `httptest` fake authorization
  server; refresh and its cross-process lock; the credential helper protocol; and an end-to-end test
  of `start → commit → submit → status → review post` against an `httptest` fake api whose `/git/`
  path is served by the real `git http-backend` (through the standard library's `net/http/cgi`).

## Capabilities

### New Capabilities

- `cli`: the `katalog` command-line client: invocation, output and exit codes, instance resolution,
  browser and token login, credential storage and refresh, git credential helper and clone
  configuration, search, attempts (list, start, resume, submit, status), AI reviews, kata authoring
  (init, validate, create), distribution.

### Modified Capabilities

None. The CLI is a client of existing and drafted api surfaces; it changes no server behaviour.

## Impact

- **New code**: `backend/cmd/katalog/main.go`, `backend/internal/cli/` (≈ 12 files plus tests).
- **Dependencies**: none new. `golang.org/x/oauth2` (direct already) and the standard library.
  The integration test needs `git` with `git http-backend`, which the `go-dev` image already has.
- **Development stack**: `development/dev` gains `cli`; `docs/development.md` gains a CLI section
  (build, log in against the local stack, the self-signed certificate note).
- **Server**: no change. The CLI requests the OAuth resource `https://www.katalog.acmealias.org/api`
  with scopes `katalog git:write`, exactly what `mcp-server`'s design already assumes ("a token the
  CLI got for `…/api` is refused at `/mcp`"); git hosting does not check the resource, so the same
  token clones and pushes.
- **Other changes**: none edited. L5's templates already use these command names; one coordination
  note for L5's `katalog-review` skill (show `katalog review post --file -` with a heredoc) is in
  design.md, Decision 14.
- **Outside the repo**: `go install` needs the GitLab project to be public (Go fetches the module
  through GitLab's `?go-get=1` support) and Go 1.26 on the learner's machine; both are accepted for
  the MVP and solved properly by the packaging change.
