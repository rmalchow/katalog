## Context

- `install.sh.tmpl` is a POSIX shell script rendered by the api with the instance URL, the current CLI
  version and the four SHA-256 digests. Everything is in functions and the last line calls `main`, so a
  download cut off half way runs nothing. It asks one question (add the install directory to `PATH`?)
  through `ask()`, which reads from `/dev/tty`, never from standard input, because in `curl … | sh`
  standard input is the script. With `<owner>/<workspace>` it ends with
  `exec "$bin" setup --instance "$instance" "$workspace" ${dir:+"$dir"} </dev/null`; without, it prints
  `Next: katalog login --instance …`.
- `uninstall.sh.tmpl` undoes logins, the git helper, the PATH line, the config directory's files and
  the binary, never the learner's folders.
- After `local-layout` and `guided-setup`, `katalog setup` is the whole onboarding: login, git, base,
  harness, workspace, editor, grants, start. It asks only when standard input and output are
  terminals.
- The web shows the installer in three places: the workspace page (`workspace.ts`, a one-line command
  with the workspace argument and two disclosures), the dashboard's Installation section
  (`dashboard.html`, merged after the specs were last archived, so not yet specified), and the landing
  page's closing section (`cliInstall`, unchanged here).

## Goals / Non-Goals

**Goals**: `curl -fsSL https://www.ktlg.dev/install.sh | sh` ends in a running coding agent in a
workspace, with the questions of `guided-setup` asked on the terminal. Unattended installs stay
possible. Uninstall stays complete for what lies outside the learner's folders.

**Non-Goals**: signature checks in the shell script (`cli-self-update` Decision 14: trust on first
use stays); `katalog-dev` (folded into `cli-self-update` by the owner); landing page texts.

## Worked example: three ways to run it

**Bob on his laptop** runs the one line from the dashboard. The script installs, then:

```sh
exec "$bin" setup --instance 'https://www.ktlg.dev' </dev/tty
```

`setup` sees terminals on standard input and output, asks its questions, and finally replaces itself
with `claude` in `~/Katalog/ktlg.dev/bob/workspaces/go-practice`. The process chain was
`sh` → `katalog` → `claude`, each replacing the previous one, all on Bob's terminal.

**Bob from the workspace page** runs `curl -fsSL https://www.ktlg.dev/install.sh | sh -s --
bob/go-practice`. Same, with `bob/go-practice` appended: `setup` skips the workspace question.

**A Dockerfile** prepares an image:

```dockerfile
RUN curl -fsSL https://www.ktlg.dev/install.sh | sh -s -- --no-setup
```

There is no terminal and no login is wanted; the script installs and prints
`Next: katalog setup --instance https://www.ktlg.dev`. With `KATALOG_INSTALL_YES=1` instead of
`--no-setup` it would run `katalog setup --instance … --yes </dev/null`, which logs in by device code
(URL and code printed; someone must approve it) and then needs `--workspace` or `--create`: that is
for CI that knows what it does, not the default.

## Decisions

### 1. Always `exec katalog setup`

One ending instead of two. The no-workspace path used to print `katalog login`, after which the
learner still had to configure git and find a workspace; `setup` does all of it and is idempotent, so
running it on a machine that is already set up costs one "already done" line per step and then starts
the agent (`guided-setup` Decision 3).

`exec` (not a child process) so that the terminal's signals (Ctrl-C) and the exit status belong to
the CLI and then the harness, and no shell lingers.

### 2. Standard input from `/dev/tty`, tested first

```sh
if (exec </dev/tty) 2>/dev/null; then exec "$bin" setup … </dev/tty; else exec "$bin" setup … </dev/null; fi
```

The subshell test is the one `ask()` already uses. `/dev/tty` opens whenever the process has a
controlling terminal, which is the case for `curl … | sh` typed in a terminal, and not in CI,
`docker build` or `ssh host 'curl … | sh'` without `-t`. The spec sentence "It SHALL never read prompts
from standard input" stays true: the script itself still reads only from `/dev/tty`; it hands the
terminal to the CLI as the CLI's standard input.

*Rejected: let the CLI open `/dev/tty` itself.* It would work for `setup`, but the harness started at
the end inherits standard input and needs the terminal there; redirecting once in the script is
simpler and keeps the CLI's rule "ask only when stdin and stdout are terminals".

### 3. `--no-setup` and `KATALOG_INSTALL_SETUP=0`

The script's only option so far was positional (`<owner>/<workspace> [dir]`). `--no-setup` is
recognised anywhere among the arguments; `KATALOG_INSTALL_SETUP=0` exists because some wrappers can
set environment variables but not script arguments. Other `--…` arguments remain a usage error.

### 4. `KATALOG_INSTALL_YES=1` also means `--yes`

The variable already answers the PATH question. Meaning "take every default" for `setup` too keeps
one switch for unattended installs. Note what it implies: with `--yes`, `setup` takes the grant
default (yes), i.e. writes the fixed "normal" permission set of `guided-setup` Decision 6. Whoever
sets the variable accepts that; the script header says so next to the variable. Without the
variable and without a terminal, `setup` declines the grant.

### 5. Uninstall: Codex entries, `config.json`, naming the bases

- **Codex**: `guided-setup` appends to `~/.codex/config.toml` (or `$CODEX_HOME/config.toml`)
  blocks of the form

  ```toml
  # added by katalog for /home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice
  [projects."/home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice"]
  trust_level = "trusted"
  ```

  The uninstall script removes each marker line and the following lines up to and including the
  `trust_level` line, reading line by line in shell, writing a temporary file and renaming it. Lines
  that do not follow the exact shape are left and reported.
- **`config.json`** joins the client's own files of step 5. It is read before, with a line-based scan
  for `"baseDir": "<path>"` values (no JSON parser in POSIX shell; the CLI writes it indented, one
  value per line), to name the bases at the end: "Your work in /home/bob/Katalog was not touched."
- **`~/.claude.json` is not edited.** The trust flag for a workspace folder is harmless once the CLI is
  gone (the folder and its settings remain the learner's), and editing that JSON file from shell
  safely is not possible. Workspace-local files (`.claude/settings.local.json`, the links,
  `.katalog/local/`) are inside the learner's folders and stay with them.

### 6. Web texts

- **Workspace page**: the one line keeps the workspace argument (it saves a question). The "what does
  this do" disclosure lists: install the CLI (checked download), log in in the browser, ask where to
  keep your work, which coding agent and editor, and whether to allow the routine commands, set the
  workspace up, start the agent. The "individual commands" disclosure shrinks to the install hint and
  `katalog setup bob/go-practice`.
- **Dashboard Installation section**: today three steps (install, `katalog login --instance …`,
  `katalog setup-git`) and a link "create a workspace" for the one-line form. Since the one line now
  creates a workspace itself, the section becomes the one line `curl -fsSL …/install.sh | sh`, the
  short explanation and the uninstall line it already has. Without an install script (an instance with
  a custom `KATALOG_CLI_INSTALL`): the hint and `katalog setup --instance <public URL>`. This change
  also writes the section into the "Dashboard" requirement, which it was missing from.

## Risks / Trade-offs

- **A script run in a terminal now ends in an interactive program** where it used to end at a prompt.
  Someone who only wanted the binary uses `--no-setup`; the script header and the dashboard text say
  so.
- **`/dev/tty` without a usable terminal** (some IDE task runners): `setup` sees no terminal on
  stdout and asks nothing; worst case a `needs_answer` failure naming the flags, after the CLI is
  installed.
- **Uninstall leaves `~/.claude.json` trust flags**: accepted (decision 5).

## Migration Plan

Old one-line commands copied before this change (`… | sh -s -- bob/go-practice`) keep working and now
end in the agent instead of after the clone. No data to migrate.

## Open Questions

None.
