## Context

The CLI (`backend/internal/cli`, binary `katalog`) has two interactive login implementations today,
both as the built-in OAuth client `katalog-cli`:

| | Loopback ("browser") login | Device login |
|---|---|---|
| Code | `browserLogin`, `listenLoopback`, `callbackPage` in `oauth.go` | `deviceLogin` in `oauth.go` |
| What the user does | browser opens the consent page, they click Allow, the tab says "you can close this" | they see `WDJB-MJHT` in the terminal, open `https://www.katalog.acmealias.org/device?user_code=WDJB-MJHT`, compare, click Approve |
| What must be true | the browser runs on the same machine and can reach `127.0.0.1:<random port>` | the user has *some* browser, anywhere |
| Used by | plain `katalog login` | `katalog login --device`, `katalog setup`, and `katalog login` when `chooseFlow` (in `cmd_auth.go`) guesses there is no local browser |

`chooseFlow` is that guess: it looks at `SSH_CONNECTION`/`SSH_TTY`, `WSL_DISTRO_NAME`, and on Linux
or BSD at `DISPLAY`/`WAYLAND_DISPLAY`. When the guess says "local browser" but the browser is in fact
on another network namespace (a dev container, a remote VS Code terminal, an agent sandbox), the
loopback login waits 5 minutes (`loginTimeout`) and fails.

The server side (`backend/internal/oauth`) already serves both: the device authorization endpoint
`/oauth/device_authorization`, and `katalog-cli`'s registered redirect URI `http://127.0.0.1/callback`
(port ignored when matching). The web app already has the `/device` approval page.

## Goals / Non-Goals

**Goals:**
- One interactive login for the CLI: the device login, for `login` and `setup` alike.
- Delete the loopback code path and the environment guessing, with their tests.
- Keep every existing invocation working (`--device`, `--no-browser`, `--with-token`).

**Non-Goals:**
- No server change. The OAuth spec still lists `katalog-cli` with its loopback redirect URI and
  still allows only `katalog-cli` to use the device grant (letting other clients such as MCP clients
  use it was considered and explicitly not chosen by the owner).
- No change to the `/device` page.

## Decisions

### Decision 1: Remove the loopback login rather than hide it behind a flag

`katalog login` calls `deviceLogin` directly. `browserLogin`, `listenLoopback`, `callbackPage`,
`loginTimeout` and `chooseFlow` are deleted.

*Rejected: keep it as `katalog login --browser`.* That keeps ~150 lines plus a fake loopback test
harness alive for a flow nobody is steered to; its only advantage is one fewer click (no code
comparison). If it is ever wanted back, it is in git history.

*Rejected: keep the loopback login as default and only change the guess.* Any guess based on
environment variables misses some setup; that is the problem being solved.

### Decision 2: `--device` stays as an accepted no-op

`katalog login --device` appears in the `/device` page's comment, in earlier instructions people
copied, and possibly in scripts. Removing the flag would make those fail with a usage error for no
gain. It keeps its help text, reworded to say it is the default. The `--device` + `--with-token`
usage error stays, so the flag still means "interactive", and a script that combined them by
mistake still hears about it.

*Rejected: print a deprecation warning.* Nothing is deprecated from the user's point of view; the
flag simply describes what now always happens.

### Decision 3: The server keeps the loopback redirect URI

A learner with a CLI installed before this change runs `katalog login` and gets the loopback
login. If the server dropped `http://127.0.0.1/callback` from `katalog-cli`, that learner's login
would fail with `invalid_redirect_uri` until they reinstall. The URI costs nothing to keep. Removing
it can be its own oauth change later, once the CLI self-update exists and old CLIs are gone.

### Decision 4: No device endpoint means no interactive login

Before, an instance without `device_authorization_endpoint` still got the loopback login. Every
Katalog instance serves the device endpoint (it is in the oauth spec's metadata requirement), so
this matters only for a broken or foreign instance. The error stays `device_unsupported`, exit code
1, and its hint changes from "run katalog login without --device on a computer with a browser" (no
longer possible) to "log in with a personal access token: katalog login --with-token".

## Risks / Trade-offs

- [One extra step for desktop users: compare a code and click Approve] → The `/device` page is
  opened with the code pre-filled (`?user_code=`), so it is one click instead of zero, and the
  comparison is what protects against someone else's code being phished onto them.
- [Old CLIs keep using the loopback login] → Intentional (Decision 3); behaviour converges as
  learners update.

## Migration Plan

Nothing to migrate: stored credentials are unchanged (device and loopback tokens are the same kind
of OAuth token, `kind: "oauth"` in `credentials.json`). Rollback is reverting the commit.
