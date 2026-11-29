## Why

The install script (`backend/internal/downloads/install.sh.tmpl`, served as `GET /install.sh`) has
two endings today:

```
$ curl -fsSL https://www.ktlg.dev/install.sh | sh
…
Installed /home/bob/.local/bin/katalog.

Next: katalog login --instance https://www.ktlg.dev          # and then? the learner is on their own

$ curl -fsSL https://www.ktlg.dev/install.sh | sh -s -- bob/go-practice
…
exec katalog setup --instance https://www.ktlg.dev bob/go-practice </dev/null
```

The first stops after installing. The second runs `katalog setup`, but with standard input closed
(`</dev/null`): in `curl … | sh` the shell's standard input is the script itself, and `setup` was
specified never to read it. After `guided-setup`, `katalog setup` asks its questions on a terminal and
ends by starting the learner's coding agent, which needs a terminal too. With `</dev/null` neither can
happen.

The owner's request (2026-11-29): "the install script … should: download katalog cli, and call katalog
cli with the instance name". This change makes the script do exactly that, every time, with the
terminal attached; brings the uninstall script up to date with what `local-layout` and `guided-setup`
write; and changes the web texts that explain the one-line setup, including the dashboard's
Installation section (merged to `main` as `frontend/projects/www/src/app/pages/dashboard/dashboard.html`,
not yet in the spec).

## What Changes

- **The install script always hands over** to `katalog setup --instance <url>`, with or without a
  workspace argument, replacing itself (`exec`) so the CLI, and after it the coding agent, own the
  terminal. Standard input comes from `/dev/tty` (the controlling terminal, which a `curl | sh`
  pipeline still has; the script already asks its PATH question there) when it can be opened, else it
  is closed and `setup` runs without questions.
  - `sh -s -- bob/go-practice` passes the workspace on; `setup` then skips the workspace question.
  - the old second argument (a directory) is passed on as before; `setup` still accepts it.
  - `KATALOG_INSTALL_YES=1` (already: "yes to the PATH question") also passes `--yes`.
  - new `--no-setup` (or `KATALOG_INSTALL_SETUP=0`): only install, then print
    `katalog setup --instance https://www.ktlg.dev`. For Dockerfiles and machines being prepared for
    someone else.
- **The uninstall script** additionally removes the trusted-project entries the CLI appended to
  `~/.codex/config.toml` (recognised by their marker comment) and the CLI's new `config.json`; it reads
  `config.json` first so it can name the base folders it leaves alone ("Your work in /home/bob/Katalog
  was not touched."). It still never touches the learner's folders, and it does not edit
  `~/.claude.json`.
- **Web texts**:
  - workspace page: the one-line command stays `curl -fsSL …/install.sh | sh -s -- bob/go-practice`;
    its explanation says it installs the CLI, logs in, asks a few questions, sets the workspace up and
    starts the coding agent; the individual steps become "install the CLI" and
    `katalog setup bob/go-practice`.
  - dashboard Installation section: the three steps (install, `katalog login --instance …`,
    `katalog setup-git`) become the one line `curl -fsSL …/install.sh | sh` with the same explanation,
    plus the uninstall line; without an install script, the install hint and
    `katalog setup --instance …`.
- **`docs/development.md`**: the dev stack's installer now ends in the guided setup against
  `https://www.katalog.acmealias.org`; `--no-setup` for installing only.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `cli-distribution`: "Install script behaviour" always hands over to `setup` with the terminal,
  `--no-setup`, `KATALOG_INSTALL_YES` passes `--yes`; "Uninstall script behaviour" removes Codex trust
  entries and `config.json`, names the base folders.
- `web-app`: "Workspace pages" explanation and individual steps; "Dashboard" gains its Installation
  section (as built, with the new one-line form).

## Impact

- **Code**: `backend/internal/downloads/install.sh.tmpl`, `uninstall.sh.tmpl` and their tests
  (`install_test.go`, `uninstall_test.go`); `frontend/projects/www/src/app/pages/profile/workspaces/workspace.ts`
  and its spec; `frontend/projects/www/src/app/pages/dashboard/dashboard.{html,ts,spec.ts}`;
  `docs/development.md`.
- **No new endpoint, no environment variable on the server.** New installer options `--no-setup`,
  `KATALOG_INSTALL_SETUP`.
- **Depends on** `guided-setup` (a `setup` that asks on a terminal and accepts `--yes`).
- **Relationship to `cli-self-update`**: the owner decided (2026-11-29) to fold separate dev and prod
  binaries (`katalog-dev` for builds with the `katalogdev` tag) into `cli-self-update`. If that lands,
  that change also teaches both scripts the `katalog-dev` name; this change does not.
