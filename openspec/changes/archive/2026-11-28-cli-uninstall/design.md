## Context

Two programs leave state on a learner's machine:

- **`install.sh`**, rendered per instance from `backend/internal/downloads/install.sh.tmpl` and
  served at `GET /install.sh`. It writes the binary to `$KATALOG_INSTALL_DIR` or `~/.local/bin`
  and, after a "yes" read from the terminal (`ask`), appends one PATH line to one shell startup
  file. The line always ends in the constant `marker='# added by the Katalog installer'`, e.g. in
  `~/.bashrc`:

  ```
  export PATH="$HOME/.local/bin:$PATH" # added by the Katalog installer
  ```

  and for fish, in its own file `~/.config/fish/conf.d/katalog.fish`:

  ```
  fish_add_path "$HOME/.local/bin" # added by the Katalog installer
  ```

  Without a terminal (CI, `curl | sh` inside an agent sandbox) it writes nothing and prints the line.

- **The `katalog` CLI** (`backend/internal/cli`). Its only global writes are:
  - `credentials.json` in `configDir()` (`credentials.go`): `$KATALOG_CONFIG_DIR`, else Go's
    `os.UserConfigDir()` + `/katalog`. `os.UserConfigDir()` is `$XDG_CONFIG_HOME` when set (and an
    error when that is a relative path), else `$HOME/.config` on Linux, and
    `$HOME/Library/Application Support` on macOS. Next to it the CLI may leave
    `credentials.json.lock` (its lock file) and `credentials.json.<random>.tmp` (a write in
    progress). Nothing else is ever written there.
  - the global git config, through `globalHelper` (`credhelper.go`), called by `katalog setup` and
    `katalog setup-git`. For the instance `https://www.katalog.acmealias.org` it runs
    `git config --global --replace-all credential.https://www.katalog.acmealias.org.helper ""` and
    `git config --global --add … '!katalog git-credential'`, giving in `~/.gitconfig`:

    ```
    [credential "https://www.katalog.acmealias.org"]
    	helper =
    	helper = !katalog git-credential
    ```

    The empty `helper =` resets the list of helpers git collected so far (a system-wide
    `osxkeychain`, say), so only `katalog` answers for this origin.

  Clones (`katalog setup` workspaces, `katalog start`/`resume` attempts, `katalog kata create`)
  carry the same two helper lines in their *own* `.git/config` (`helperArgs`, `configureHelper` in
  `git.go`). Those live inside folders the learner owns and are out of scope.

## Goals / Non-Goals

**Goals:**
- One line that removes everything above, revoking logins on the server where possible.
- Never destroy anything the CLI did not create, even with unusual environment variables.
- Visible: every step printed; `--dry-run` to see them first.

**Non-Goals:**
- Deleting workspaces or attempt clones, or their git settings. They may hold the learner's work.
- Deleting server-side data (account, workspaces). That is the web app's job.
- Windows outside WSL (the installer refuses it too).

## Decisions

### Decision 1: A served script, not a `katalog uninstall` command

`GET /uninstall.sh`, rendered by `RenderUninstall(publicURL)` in `handler.go`, mirroring
`/install.sh`.

*Rejected: `katalog uninstall`.* It cannot help when the binary is broken (wrong architecture,
deleted half-way, a corrupted download), which is exactly when people go looking for an uninstaller.
It also would need to delete its own running executable. A shell script runs anywhere the installer
ran, and the instruction is symmetric with installing: same URL, `un` in front.

*Rejected: a static file in the web image.* The script names the instance in its usage text and
comments, like the install script; rendering it in the api keeps both in one place with one URL
validation (`instanceRe`).

The endpoint answers 200 **even without a current build** (where `/install.sh` answers 503): the
uninstaller downloads nothing and must keep working on an instance that stopped publishing builds.

### Decision 2: Order: logout, git, PATH, configuration, binary

Logout needs both the binary and `credentials.json`, so it goes first and the binary last. A worked
run on Linux with two logins:

```
$ curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh
Katalog uninstaller for https://www.katalog.acmealias.org

Logins:
Running katalog logout --instance http://localhost:8280 (revokes the login on the server).
Logged out of http://localhost:8280.
Running katalog logout --instance https://www.katalog.acmealias.org (revokes the login on the server).
Logged out of https://www.katalog.acmealias.org.

git:
Removing credential.http://localhost:8280.helper = !katalog git-credential from the global git config.
Removing credential.https://www.katalog.acmealias.org.helper = !katalog git-credential from the global git config.

PATH:
  /home/bob/.bashrc: export PATH="$HOME/.local/bin:$PATH" # added by the Katalog installer
Removing the line(s) above from /home/bob/.bashrc.

Configuration:
Removing /home/bob/.config/katalog/credentials.json.
Removed the directory /home/bob/.config/katalog.

Binary:
Removing /home/bob/.local/bin/katalog.
Removing /home/bob/go/bin/katalog.

Not touched: your workspaces and attempts. "katalog setup" clones a workspace into the folder it
ran in (./<workspace>, or the folder you gave it), and attempts are cloned into <workspace>/attempts/
(or the current folder outside a workspace). …
Done. The Katalog CLI is uninstalled.
```

With `sh -s -- --dry-run` every "Running"/"Removing" line reads "Would run"/"Would remove" and
nothing happens; not even `katalog logout` runs.

### Decision 3: Logout through the CLI, one instance at a time

Revoking needs the OAuth server's revocation endpoint from its metadata, the refresh token and the
client id: all already implemented in `runLogout` (`cmd_auth.go`). The script runs
`KATALOG_CONFIG_DIR=<dir> katalog logout --instance <url> </dev/null` for each instance. Passing the
directory it resolved itself makes the CLI and the script agree on which `credentials.json` they
mean, and `--instance` beats a `KATALOG_INSTANCE` variable or a workspace in the current folder.

The instances come from `credentials.json` itself. The CLI writes it with
`json.MarshalIndent(c, "", "  ")`, so every instance is a line of the form
`    "https://www.katalog.acmealias.org": {`. The script matches lines that start (after spaces) with
`"http://` or `"https://` and end in `": {`; the `"current": "https://…"` line ends without `{` and
is not matched, entry fields like `"accessToken"` do not start with `"http`.

*Rejected: `katalog logout` in a loop until "Not logged in".* `logout` without `--instance` uses
`current`, which it does not move to another instance after deleting one; the second call would
report "Not logged in" while another login remains.

*Rejected: a `katalog logout --all` flag.* It would make the uninstaller depend on a CLI version
that has it; older installed binaries would fail. The per-instance flag exists in every release.

*Rejected: parsing with `jq` or `python`.* Neither can be assumed on a learner's machine
(`install.sh` assumes nothing beyond POSIX tools and git).

A failed logout (offline, instance gone) is a warning and the script carries on: the CLI's
`runLogout` deletes the local entry *before* it tries to revoke, and step 4 deletes the file anyway.
When no working binary is found, the script says the login stays valid on the server and points to
"connected applications" in the account settings, the same hint the CLI gives on a failed revocation.

### Decision 4: git: remove exactly what `globalHelper` wrote

The script lists `git config --global --get-regexp '^credential\..*\.helper$'` and picks every key
with a value exactly `!katalog git-credential`. For each it runs
`git config --global --unset-all <key> '^!katalog git-credential$'` (only that value), then, if the
values left are all empty (`helper =`, the reset line `katalog setup` wrote), `--unset-all <key>`.
If something else remains, say a `helper = store` the learner added later, it stays with the reset
line. A section left with no keys is removed (newer git does that by itself; older git leaves the
empty `[credential "…"]` header). Example with an unrelated entry in `~/.gitconfig`:

```
before                                         after
[user]                                         [user]
	name = Bob                                    	name = Bob
[credential "https://github.com"]              [credential "https://github.com"]
	helper = store                                	helper = store
[credential "https://www.katalog.acmealias.org"]
	helper =
	helper = !katalog git-credential
```

`git config --global` honours `GIT_CONFIG_GLOBAL` and the XDG location, so the script edits the
same file the CLI edited. Without git installed there is nothing to undo (`katalog setup` refuses
to run without git).

*Rejected: deriving the origins from `credentials.json`.* An instance the learner logged out of
earlier still has its helper lines; scanning the git config finds those too.

### Decision 5: PATH lines: by marker, in the files install.sh can write

Candidate files are exactly those `fix_path` chooses from: `~/.profile`, `~/.bashrc`,
`~/.bash_profile`, `${ZDOTDIR:-$HOME}/.zshrc` (and `~/.zshrc`), `~/.config/fish/conf.d/katalog.fish`.
Only lines ending in ` # added by the Katalog installer` are removed; the script prints each one
before removing it. The filtered content is written back with `cat tmp > file`, which keeps the
file's owner, mode and a symlink pointing at it (dotfile managers often symlink `~/.bashrc`). The
fish file, which only the installer creates, is deleted when it ends up empty.

*Rejected: removing any line mentioning `.local/bin`.* Many tools add the same directory; only the
marker proves the line is ours.

### Decision 6: Configuration: the CLI's files, not `rm -rf`

The script resolves the directory as `configDir()` does (Context) and removes `credentials.json`,
`credentials.json.lock` and `credentials.json.*.tmp`, then `rmdir`s the directory, which only works
when it is empty. Otherwise it prints `Kept <dir>: it holds other files.`

*Rejected: `rm -rf "$cfg"`.* `KATALOG_CONFIG_DIR` is free-form. A learner who set
`KATALOG_CONFIG_DIR=$HOME/dotfiles` would lose their dotfiles. Deleting only named files makes the
worst case "a directory is left".

### Decision 7: Binaries: install location plus `command -v`, each checked

Candidates are `${KATALOG_INSTALL_DIR:-$HOME/.local/bin}/katalog` (what `install.sh` uses) and the
path `command -v katalog` prints, deduplicated. Each is removed only when it is an executable file
whose `version` output starts with `katalog ` (the CLI prints `katalog dev-20261125T101200-a1b2c3d`).
A file failing that check is kept with a warning and a non-zero exit, so nothing unrelated named
`katalog` is deleted. A file that cannot be removed (owned by root in `/usr/local/bin`) is reported,
never retried with `sudo`.

### Decision 8: `--keep-config` and `--dry-run`

`--keep-config` removes only the binaries (step 5) and names what it kept: logins, git helper,
PATH line. That suits "reinstall cleanly": `install.sh` puts a binary back and the old settings work
again. `--dry-run` runs the same code with every action replaced by a "Would …" line. Unknown
arguments exit 2 with the usage. There is no interactive confirmation: under `curl | sh` standard
input is the script itself, and a "yes" read from `/dev/tty` would fail in agent sandboxes; the
dry run is the preview instead.

### Decision 9: Exit status

0 when everything that was found was removed (a second run that finds nothing is also 0). Non-zero
when a binary, startup file or credentials file could not be changed, after all other steps ran.
Logout failures do not count (Decision 3).

### Decision 10: Where it is mentioned

- `install.sh` header comment: a third usage line.
- `katalog help` (the command listing, `printUsage` in `cli.go`) ends with the uninstall command
  for the instance the CLI would use: the same resolution as every command (`--instance`,
  `KATALOG_INSTANCE`, the workspace, the current login), else the placeholder `<instance>`. It never
  fails or warns: help must work with a broken `credentials.json`.
- The workspace page shows, under the one-line setup, "Uninstall the CLI, its login and git
  settings (your folders stay):" with `curl -fsSL <urls.public>/uninstall.sh | sh`. It is derived
  in the page from `urls.public` of `GET /api/v1/instance`.

  *Rejected: an `uninstallScript` field in `GET /api/v1/instance`.* It would always equal
  `<public URL>/uninstall.sh` (the script needs no build), so the field would carry no information
  and widen the platform spec's instance requirement.

  *Rejected: on the landing page next to the install command.* The landing page sells; an
  uninstall line there reads as a warning. The workspace page is where the install command is
  explained in detail.
- `development/dev downloads` prints the uninstall command after the install command.

### Decision 11: Test as a Go test running `sh`

`backend/internal/downloads/uninstall_test.go` follows `install_test.go`: the rendered script is fed
to `sh -s --` on stdin (as `curl | sh` does), in a new session without a terminal, with
`HOME`, `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_NOSYSTEM=1` pointing into temp directories, `PATH` made of
a shim directory (real `git`, `grep`, `mktemp`, `cat`, `rm`, `rmdir`, a fake `uname`) and a fake
`~/go/bin`. A stub `katalog` answers `version` and appends every other call with its
`KATALOG_CONFIG_DIR` to a log. Cases: full run (and a second, empty run), dry run, `--keep-config`,
a shared `KATALOG_CONFIG_DIR`, macOS and `XDG_CONFIG_HOME` directories, a failing logout, a
truncated script, an unknown flag.

*Rejected: a shell test file in `backend/scripts/`.* `development/dev test` runs
`backend/scripts/test.sh`, which is `go test ./...`; a Go test is picked up with no change to CI,
and it reuses the rendering, so the template is tested as served.

## Risks / Trade-offs

- [Production Traefik is configured outside the repo] → the deployment README and the example file
  name `/uninstall.sh`; the owner must copy the router rule to the host's file, else the URL serves
  the Angular app (an HTML page piped into `sh` fails at once with a syntax error, harmlessly).
- [credentials.json format change] → the instance-line match depends on `MarshalIndent` with two
  spaces. A future format change must update the script; the Go test writes the file with the same
  call, so a change in `saveCredentials` without one in the test would still pass. Accepted: the
  format is versioned (`formatVersion: 1`), and a new version would come with its own change.
- [Logout timeouts] → each `katalog logout` may wait up to the CLI's 15 s HTTP timeout when an
  instance does not answer. Offline machines fail fast on DNS; a hanging instance costs 15 s each.
