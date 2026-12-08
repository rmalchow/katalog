## Context

The workbench machine (changes `workbench-images`, `workbench-machine`) runs the `katalog` CLI built for
linux/arm64. Its only way to Katalog is the relay's **auth bridge**: any HTTP request to `http://katalog.internal`
with a path below `/api/`, `/git/` or `/mcp` reaches the api, git or MCP server with the learner's short-lived
workbench token added (change `workbench-relay`, design Decision 5). The page starts every program in the machine
with this environment (change `workbench-machine`):

```
KATALOG_INSTANCE=https://www.katalog.localhost      # the instance's public URL, from GET /api/v1/instance urls.public
KATALOG_BRIDGE=http://katalog.internal
KATALOG_BASE_DIR=/work
KATALOG_MCP_URL=http://katalog.internal/mcp
```

Today's relevant CLI rules (spec `cli`): instance resolution (`--instance`, `KATALOG_INSTANCE`, workspace file,
last login; https unless loopback), credentials only in `credentials.json`, the git credential helper configured in
every clone (`credential.<origin>.helper=!katalog git-credential`), `setup` logging in with the device grant.

## Goals / Non-Goals

**Goals:** every existing command the agent or the page uses (`setup`, `start`, `resume`, `status`, `submit`,
`questionnaire *`, `review post`, `kata check`, `workspace *`, `open`, `whoami`, `search`, `attempts`) works in the
machine unchanged in its arguments; no token in the machine; clones identical to a laptop's except one git setting.

**Non-Goals:** bridged mode for Codex or opencode workspaces (their agents do not run in the browser yet); a way
for the CLI to discover the bridge by itself.

## Decisions

### Decision 1: Instance stays public, transport goes to the bridge

The CLI keeps `KATALOG_INSTANCE` as *the* instance: it names layout folders
(`/work/katalog.localhost/bob/workspaces/go-practice`), is compared with `instanceUrl` in
`.katalog/workspace.json`, and builds page links (`https://www.katalog.localhost/attempts/…`). Only the
api client's base URL changes: `newAPIClient(bridge, nil)` instead of `newAPIClient(instance, token)`.

Rejected: `KATALOG_INSTANCE=http://katalog.internal`. It would put `katalog.internal` into the layout and into
`workspace.json`, make the workspace clone look like one of a different instance (so `start` would not link the
attempt to it), print links the learner's browser cannot open, and need an exception to the https rule.

### Decision 2: Bridged mode is a login of its own kind

`session()` returns, in bridged mode, a session whose entry is synthetic (`Kind: "bridged"`, no tokens), so every
"requires login" check passes, `whoami` shows `kind bridged` with the handle from `GET /api/v1/me`, and nothing
touches `credentials.json`. A 401 from the bridge becomes error code `session_expired`, exit code 3, message
"your Katalog session in the browser ended; sign in again in the workbench".

Commands that manage credentials or the binary refuse with code `bridged`, exit 1, before doing anything:

```
$ katalog login
error: this machine is signed in to https://www.katalog.localhost through your browser (bridged); there is nothing to log in to
```

`login`, `logout`, `setup-git`, `update` (the image ships the CLI; updating it inside a machine that forgets its
root at the next boot would be pointless). `git-credential get` answers `quit=1` silently.

`setup` in bridged mode skips the login step and `setup-git`, takes the editor `none` unless `--editor` says
otherwise, and otherwise behaves as specified (base from `KATALOG_BASE_DIR`, harness, workspace, grant). The page
runs it as:

```
katalog setup bob/go-practice --harness claude-code --editor none --grant --yes --no-start
```

### Decision 3: git through the bridge with `insteadOf`, per clone

Before and after, `.git/config` of `/work/katalog.localhost/bob/attempts/go-worker-pool-1`:

```
# laptop (unchanged)                                   # machine (bridged)
[remote "origin"]                                       [remote "origin"]
  url = https://www.katalog.localhost/git/bob/…           url = https://www.katalog.localhost/git/bob/…
[credential "https://www.katalog.localhost"]            [url "http://katalog.internal/git/"]
  helper =                                                insteadOf = https://www.katalog.localhost/git/
  helper = !katalog git-credential
```

git rewrites the URL before connecting, so `git push origin main` typed by the agent (granted in
`.claude/settings.json`) reaches the bridge, which adds the token. The CLI's own clone runs as
`git -c url.http://katalog.internal/git/.insteadOf=https://www.katalog.localhost/git/ clone https://…` and then
writes the same entry into the clone. Wherever the CLI "configures a clone" or "repairs its credential
configuration" today (`start`, `resume`, `setup`, `learn`, `kata create`, reference clones), bridged mode writes the
`insteadOf` entry instead of the helper entries and removes helper entries for the instance's origin, so a clone
is configured one way only, whichever CLI touched it last.

Rejected: a system-wide `insteadOf` in `/etc/gitconfig` written by the page at boot (it would work, but then a clone
copied out of the machine and the CLI's own view of "a configured clone" would differ from the spec's rule); a
credential helper answering an empty password (the bridge would still need to add the token; one more moving part).

### Decision 4: MCP through `${KATALOG_MCP_URL:-…}` in `.mcp.json`

Claude Code expands `${VAR}` and `${VAR:-default}` in `.mcp.json` (`url`, `headers`, `command`, `args`, `env`).
The template `templates/mcp.json.tmpl` becomes:

```
{
  "mcpServers": {
    "katalog": {
      "type": "http",
      "url": {{json (printf "${KATALOG_MCP_URL:-%s}" .MCPURL)}}
    }
  }
}
```

rendered for `https://www.katalog.acmealias.org`:

```
"url": "${KATALOG_MCP_URL:-https://www.katalog.acmealias.org/mcp}"
```

On a laptop the variable is unset and the URL is the public one, so the OAuth discovery through the 401 still
works. In the machine the bridge adds the bearer token, the MCP server never answers 401, and Claude Code never
starts an OAuth flow. The MCP server accepts the workbench token because it has no resource.

Rejected: `claude mcp add --scope local …` run by the page at boot (it writes into `~/.claude.json`, the learner's
own file on the persistent disk, and overrides silently per project path); a different `.mcp.json` per device (the
workspace is one repository for both places).

### Implementation notes (decisions made while building)

Small decisions taken during implementation, each with the reason.

- **`KATALOG_BRIDGE` is validated once, before any command runs** (in `dispatch`, after the command
  is known): `KATALOG_BRIDGE=katalog.internal katalog whoami` exits 2 with a usage error naming the
  variable, whatever the command. A path is kept (`https://relay.example/b/` → `https://relay.example/b`),
  so a bridge behind a prefix works; user info, query and fragment are refused.
- **The synthetic entry's handle comes from `GET /api/v1/me` when the session is made.** Commands
  compare `s.entry.Handle` with owners (`setup bob/go-practice` against the bridge's user, `kata
  create`'s default owner, `start`'s own-kata check), so bridged mode needs it up front: one extra
  request per command through the bridge. A 401 there is already `session_expired`, so even
  anonymous commands (`search`) fail with exit 3 once the browser session ended; the bridge would
  refuse them anyway.
- **`whoami` does not call `GET /api/v1/auth/token` in bridged mode.** The token is the bridge's, not
  the CLI's; describing it (scopes, expiry of a token renewed every hour) would only confuse.
  Output: `bob (Bob Example) on https://www.katalog.localhost` and `token: bridged (through your
  browser session)`; `--json` has `"token": {"kind": "bridged"}`.
- **Every git command the CLI runs carries the rewrite as `-c`, not only the clone.** `gitTo` puts
  `-c url.<bridge>/git/.insteadOf=<origin>/git/` in front of every git invocation once a bridged
  session resolved the instance. So `submit`'s push, `resume`'s pull and the kata reference's fetch
  work even in a clone that some other tool configured, and the per-clone entry is what plain `git`
  (the agent) needs.
- **The clone's origin is read with `git config --get remote.origin.url`, not `git remote get-url`.**
  `get-url` applies `insteadOf`, so in a bridged clone it answers `http://katalog.internal/git/…`
  and `status` no longer recognised the attempt. The configured URL is the instance's on a laptop too.
- **A laptop CLI removes the bridge rewrite again.** `configureClone` outside bridged mode deletes the
  clone's `url.*.insteadOf` entries whose value is `<origin>/git/` before writing the helper lines
  (it cannot know the bridge's URL, so it matches on the value). A clone copied out of the machine
  is repaired by the next `katalog resume` on the laptop. Other `insteadOf` entries are left alone.
- **`setup` on an existing clone writes the rewrite in bridged mode** (it skips the clone otherwise),
  so a workspace cloned before the machine existed, or by an older CLI, is fixed by the page's
  `setup` run. `setup`'s JSON reports `"login": "bridged"` and `"git": "bridged"`; the
  "katalog not on PATH" and "instance serves another version" notes are left out (git never runs the
  helper; `update` is refused).
- **`git-credential get` reads git's request before answering `quit=1`**, so git never writes into a
  closed pipe; `erase` and `store` answer nothing.
- **`version --check` asks the bridge** (`GET /api/v1/instance` through it): the public URL is not
  reachable from the machine.
- **The stack test is its own file under a build tag** (`internal/cli/bridged_e2e_test.go`, tag
  `bridgede2e`), not part of `e2e_real_test.go`: that file is a database test that runs in `dev test`,
  while this one needs the running stack and an e2e user's session, like the relay's `relaye2e`
  test. Run it from `backend/` on the host:
  `KATALOG_BRIDGED_E2E_SESSION=<katalog_session of a *.localhost e2e user> go test -tags bridgede2e -run BridgedE2E -v ./internal/cli/`.
  Its proxy adds a real workbench token (`POST /api/v1/me/workbench/token`) the way the bridge does;
  besides the task's steps it checks `questionnaire list`, the rendered `.mcp.json` and an MCP
  `initialize` through the proxy. The same flow was also run once with the host-built `katalog-dev`
  through a real Wisp tunnel and the relay's own bridge (2026-12-07): clone, plain `git push origin
  main`, `status`, `questionnaire list`, MCP `initialize` 200, `login` refused.
- **Re-seeding (task 3.2) needs no code**: the template change alters the shipped default's digest,
  so the api's start commits "Update agent claude-code from Katalog" (unless an admin pushed to
  `katalog/claude-code` since the last seed) and existing workspaces report `outdated: true`.
  Verified on the dev stack after an api restart.

## Risks / Trade-offs

- [A Claude Code release drops env expansion in `.mcp.json`] → the e2e check of `workbench-katas-and-questions`
  calls an MCP tool from the machine; the Claude Code version is pinned in `vm/pins.sh`.
- [Existing workspaces keep the old `.mcp.json` until regenerated] → the workbench page offers regeneration when the
  workspace is outdated before launching (change `workbench-machine`).

## Migration Plan

Regenerating a workspace picks the new template up; nothing else changes for laptop users.

## Open Questions

None.
