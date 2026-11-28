## Why

Installing the Katalog CLI is one line, and it changes more than one file. After

```
curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace
```

a learner's machine has, outside the cloned workspace folder:

| What | Where | Written by |
|---|---|---|
| the `katalog` binary | `~/.local/bin/katalog` (or `$KATALOG_INSTALL_DIR/katalog`) | `install.sh` (`install_bin` in `backend/internal/downloads/install.sh.tmpl`) |
| a PATH line, only when the learner said yes | `~/.bashrc`, `~/.zshrc`, `~/.bash_profile` (macOS bash), `~/.profile`, or `~/.config/fish/conf.d/katalog.fish`, ending in `# added by the Katalog installer` | `install.sh` (`fix_path`) |
| the login: an OAuth access and refresh token per instance | `~/.config/katalog/credentials.json` (Linux; `$XDG_CONFIG_HOME/katalog` when set), `~/Library/Application Support/katalog/credentials.json` (macOS), or `$KATALOG_CONFIG_DIR` | `katalog login` / `katalog setup` (`saveCredentials` in `backend/internal/cli/credentials.go`) |
| git's *credential helper* for the instance: the setting that makes plain `git clone`/`git push` ask `katalog` for the password | `~/.gitconfig`: `[credential "https://www.katalog.acmealias.org"]` with `helper =` and `helper = !katalog git-credential` | `katalog setup` / `katalog setup-git` (`globalHelper` in `backend/internal/cli/credhelper.go`) |

Removing the CLI today means knowing all four. Deleting just the binary leaves a valid login token
on disk *and on the server* (a refresh token stays usable until revoked), and leaves git calling a
`katalog` that no longer exists for every push to the instance. The owner's request (2026-11-28):

> an uninstall script served like install.sh — `/uninstall.sh` … should find the installed katalog
> the same way install.sh decides where to put it, run `katalog logout` for every instance, remove
> the binary, remove the config dir, undo anything install.sh or `katalog setup` changed globally,
> NOT touch workspaces/attempt clones (say so). Flags `--keep-config`, `--dry-run`. Non-interactive
> by default but print every step.

## What Changes

- **`GET /uninstall.sh`** on the api, next to `GET /install.sh` (`backend/internal/downloads/handler.go`).
  It is rendered from a new template `backend/internal/downloads/uninstall.sh.tmpl` with only the
  instance URL in it, validated by the same `instanceRe` as the install script. Unlike `/install.sh`
  it is served even when no CLI build is published: removing a CLI needs no download.
- **The script**, run as `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh`, prints
  and does, in order:
  1. `katalog logout --instance <url>` for every instance in `credentials.json` — this *revokes*
     the login on the server (the token stops working there, not only on this machine). A failure,
     for example being offline, is a warning; the local login is removed in step 4 anyway.
  2. removes every `credential.<origin>.helper` key whose value is `!katalog git-credential` from the
     global git config, with the empty `helper =` line `katalog setup` writes before it.
  3. removes the installer's PATH line from shell startup files (only lines ending in the marker
     `# added by the Katalog installer`; everything else in the file stays).
  4. removes `credentials.json` and the CLI's lock and temporary files from the configuration
     directory, and the directory only if it is then empty.
  5. removes `katalog` from the install directory and whatever `command -v katalog` finds (for
     instance an old `go install` copy in `~/go/bin`), each only if it answers `katalog version`
     like the CLI.

  It never touches workspace or attempt folders, and says so with where they usually are
  (`./<workspace>` where `katalog setup` ran, `<workspace>/attempts/<name>` for attempts).
  `--dry-run` prints every step as "Would …" and changes nothing; `--keep-config` removes only the
  binary. Through a pipe, flags go after `sh -s --`:
  `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh -s -- --dry-run`.
- **Routing:** `/uninstall.sh` goes to the api like `/install.sh`, in the development stack
  (`development/docker-compose.yml`, Traefik router `katalog-downloads`) and in the deployment
  example (`deployment/traefik-katalog.example.yml`, `deployment/README.md`, comment in
  `deployment/web/nginx.conf`).
- **Where it is mentioned:** the install script's header comment; `katalog help` ends with
  `To uninstall (logins, git settings and this binary): curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh`;
  the workspace page (`/<handle>/workspaces/<id>`) shows the uninstall command under the one-line
  setup; `development/dev downloads` prints it after the install command.
- **Tests:** `backend/internal/downloads/uninstall_test.go` runs the rendered script with `sh` in a
  temporary HOME against a stub `katalog` that records its calls and a temporary global git config
  with exactly the lines `katalog setup` writes. It is a Go test, so `development/dev test`
  (`backend/scripts/test.sh` → `go test ./...`) runs it, as CI does.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli-distribution`: adds the uninstall script endpoint and its behaviour.
- `cli`: adds the uninstall hint at the end of the command listing.
- `web-app`: the workspace page shows the uninstall command next to the one-line setup.

## Impact

- Code: `backend/internal/downloads/` (handler, new template, new test), `install.sh.tmpl` (comment),
  `backend/internal/cli/cli.go` (help footer) and `flags_test.go`,
  `frontend/projects/www/src/app/pages/profile/workspaces/workspace.ts` and its spec.
- Routing: `development/docker-compose.yml`, `deployment/traefik-katalog.example.yml`. **The
  production Traefik file on the host is a copy of the example and must get `Path(`/uninstall.sh`)`
  too**, or the URL lands on the web container and returns the Angular app.
- No database, API JSON or MCP change. `GET /api/v1/instance` is unchanged: the web page derives the
  uninstall URL from `urls.public`.
- `docs/development.md` describes `/install.sh` for developers and should name `/uninstall.sh` too;
  it was being edited in parallel and is left for a follow-up edit (see tasks).
