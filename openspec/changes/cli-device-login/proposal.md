## Why

`katalog login` currently has two ways of getting a token, and it picks one by guessing:

- The **loopback login**, also called the browser login: the CLI opens a tiny web server on a
  random port of `127.0.0.1` (the "loopback" address, which only the same computer can reach), opens
  the browser at the consent page, and waits for the browser to be redirected back to
  `http://127.0.0.1:<port>/callback` with an authorization code. It works only when the browser runs
  **on the same machine** as the CLI.
- The **device login** (the OAuth "device authorization grant", RFC 8628, the flow TVs and
  `gh auth login` use): the CLI prints a URL and a short code such as `WDJB-MJHT`, the user opens
  `https://www.katalog.acmealias.org/device` in *any* browser, on any device, compares the code and
  clicks Approve, and the CLI polls until the token arrives. Nothing has to reach the CLI's machine.

A plain `katalog login` uses the loopback login and switches to the device login only when it
detects a situation where the browser cannot come back: `SSH_CONNECTION` or `SSH_TTY` set, WSL
(`WSL_DISTRO_NAME`), Linux/BSD with neither `DISPLAY` nor `WAYLAND_DISPLAY`, or no free loopback
port. That guess misses cases: a dev container with `DISPLAY` forwarded, a remote VS Code terminal
that sets none of these variables, a sandboxed agent shell whose loopback is not the browser's
loopback. Then the learner stares at "Waiting for the browser" for five minutes. `katalog setup`
already uses only the device login, so the same learner sees two different login experiences
depending on which command they typed.

The owner's decision: **one login, the device login, everywhere.**

## What Changes

- `katalog login` (without `--with-token`) always uses the device login. It prints the verification
  URL and the code to stderr and opens `…/device?user_code=…` in the browser unless `--no-browser`
  is given.
- **BREAKING** (CLI behaviour only): the loopback login is removed from the CLI: no local callback
  server, no PKCE authorization-code exchange from the CLI, no environment sniffing. A user who used
  to click straight through the consent page now additionally sees the code on `/device` and clicks
  Approve there.
- `--device` stays accepted and does nothing, so existing docs, scripts and muscle memory
  (`katalog login --device`) keep working. `--device` together with `--with-token` is still a usage
  error.
- An instance whose metadata has no `device_authorization_endpoint` can no longer be logged into
  interactively: `katalog login` fails with `device_unsupported` and points to `--with-token`.
- The server is unchanged: the `katalog-cli` client keeps its loopback redirect URI, so CLIs built
  before this change keep logging in the old way.
- Texts that promise "log in through the browser" (command usage line, `AGENTS.md` template of
  workspaces, `docs/development.md`) are aligned with the new behaviour.

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `cli`: the requirement "Browser login" is removed; "Device login" becomes the requirement for a
  plain `katalog login` and takes over the parts that lived only in "Browser login" (storing the
  tokens and handle, making the instance the most recent login, replacing and revoking an earlier
  login).

## Impact

- `backend/internal/cli/cmd_auth.go`: `runLogin` loses the flow choice; `chooseFlow` is deleted.
- `backend/internal/cli/oauth.go`: `browserLogin`, `listenLoopback`, `callbackPage`, `loginTimeout`
  are deleted; `deviceLogin`'s `device_unsupported` hint changes.
- `backend/internal/cli/oauth_test.go`, `fakeas_test.go`, `e2e_test.go`: loopback tests removed,
  login tests go through the fake authorization server's device endpoints.
- `backend/internal/workspaces/core/files/AGENTS.md.tmpl`, `docs/development.md`: wording.
- No api, MCP, web-app or database change. The web `/device` page already exists.
