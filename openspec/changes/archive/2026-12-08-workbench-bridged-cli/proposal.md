## Why

Inside the browser workbench's Linux machine, the learner's agent works exactly as on a laptop: it runs
`katalog start`, `katalog submit`, `katalog questionnaire create --from answers/prediction.yaml --wait`, `git push`,
and calls Katalog's MCP tools. On a laptop all of that authenticates with tokens the CLI stores after
`katalog login` and with Claude Code's own OAuth login to the MCP server.

In the machine there must be **no Katalog token at all** (owner's goal: secrets stay in the browser; the relay's
**auth bridge** at `http://katalog.internal`, change `workbench-relay`, adds the learner's credentials on the way
out). Today's CLI cannot work that way: it insists on a stored login, talks to the instance URL directly (which the
machine cannot reach with TLS it can verify against a bridge), configures git with its credential helper, and
refuses plain `http` for anything but loopback. Claude Code, reading the workspace's generated `.mcp.json`, would
connect to `https://www.<domain>/mcp`, get a 401 and start an OAuth flow whose redirect to `127.0.0.1` inside the
machine no browser can complete.

## What Changes

- **Bridged mode** of the CLI, on when `KATALOG_BRIDGE` names the bridge (`http://katalog.internal` in the
  machine):
  - the instance stays the public URL (`KATALOG_INSTANCE=https://www.katalog.localhost`), so the local layout,
    workspace files, clone URLs and printed links are the same as on a laptop;
  - every api request for that instance goes to the bridge, without credentials; no credentials file is read or
    written;
  - clones get `url.<bridge>/git/.insteadOf=<instance>/git/` in their own git configuration instead of the
    credential helper, so plain `git push` by the agent goes through the bridge too;
  - `login`, `logout`, `setup-git` and `update` refuse with code `bridged`; `setup` skips logging in and global git
    configuration; `whoami` reports the login as `bridged`;
  - a 401 from the bridge reads "your Katalog session in the browser ended; sign in again in the workbench".
- The shipped **Claude Code agent definition** renders `.mcp.json` with the URL
  `${KATALOG_MCP_URL:-<MCP URL>}`: Claude Code expands environment variables in `.mcp.json`, so on a laptop nothing
  changes and in the machine (`KATALOG_MCP_URL=http://katalog.internal/mcp`) the MCP server is reached through the
  bridge, which adds the bearer token, so no OAuth flow starts.

## Capabilities

### New Capabilities
(none)

### Modified Capabilities
- `cli`: new requirement "Bridged mode".
- `workspaces`: "Shipped agent definitions": Claude Code's MCP URL can be overridden by `KATALOG_MCP_URL`.

## Impact

- `backend/internal/cli/` (`session.go`, `instance.go`, `git.go`, `cmd_auth.go`, `cmd_setup.go`, `cmd_update.go`,
  `credhelper.go`, new `bridged.go` and tests).
- `backend/internal/workspaces/defaults/agents/claude-code/templates/mcp.json.tmpl`; existing workspaces get the
  change on their next regeneration (they are reported outdated as for any agent definition change).
- No new dependency, no migration. Depends on `workbench-relay` only for the end-to-end check.
