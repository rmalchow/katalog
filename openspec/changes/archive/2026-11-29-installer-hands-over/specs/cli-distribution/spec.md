## MODIFIED Requirements

### Requirement: Install script behaviour
The install script SHALL run nothing before it has been received completely. It SHALL accept an optional `<owner>/<workspace>` and an optional directory as arguments and the option `--no-setup`, support Linux and macOS on `amd64` and `arm64` and refuse other systems naming them, and install without elevated privileges into `$KATALOG_INSTALL_DIR` or else `~/.local/bin`, under the client name of the served build: `katalog-dev` for a development version, else `katalog`. It SHALL leave a client of the other name untouched. It SHALL skip the download when that directory already holds the same version, and otherwise download the binary for the machine, refuse it unless its SHA-256 digest equals the embedded one, and replace the installed file atomically. When the directory is not on `PATH` it SHALL offer to add it to the shell's startup file only after a confirmation read from the terminal, and SHALL add it to its own `PATH` in any case. It SHALL never read prompts from standard input. Unless `--no-setup` is given or `KATALOG_INSTALL_SETUP` is `0`, it SHALL finish by replacing itself with the installed client's `setup` for the instance, passing the workspace and directory when given and `--yes` when `KATALOG_INSTALL_YES` is `1`, with standard input connected to the terminal when one can be opened and closed otherwise; with `--no-setup` it SHALL print the setup command instead. It SHALL never take, print or pass on a token.

Before downloading or writing anything, the script SHALL check every tool it relies on and SHALL assume nothing beyond a POSIX shell: `curl` or else `wget`, `sha256sum` or else `shasum`, the file utilities it calls, and `git` at the minimum version the CLI requires, with or without a workspace. A missing or too old tool SHALL end the script with a non-zero exit status and a message naming it, with a platform-specific install hint for git, and with nothing downloaded or written. Without a SHA-256 tool the script SHALL stop rather than skip verification.

#### Scenario: Fresh install
- **WHEN** a user on Linux x86-64 with a terminal runs `curl -fsSL https://www.ktlg.dev/install.sh | sh`
- **THEN** `~/.local/bin/katalog` is the verified `linux-amd64` binary and `katalog setup --instance https://www.ktlg.dev` runs with its standard input on the terminal

#### Scenario: Fresh install with workspace
- **WHEN** a user on Linux x86-64 runs `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace`
- **THEN** `~/.local/bin/katalog` is the verified `linux-amd64` binary and `katalog setup --instance https://www.katalog.acmealias.org bob/my-go-workspace` runs with its standard input on the terminal when there is one

#### Scenario: Install only
- **WHEN** a user runs `curl -fsSL https://www.ktlg.dev/install.sh | sh -s -- --no-setup`
- **THEN** the CLI is installed, `katalog setup` does not run, and the output names `katalog setup --instance https://www.ktlg.dev`

#### Scenario: Development build served
- **WHEN** the instance serves `dev-20261201T140512-a1b2c3d` and `~/.local/bin/katalog` holds the official client
- **THEN** the script installs `~/.local/bin/katalog-dev`, `~/.local/bin/katalog` is unchanged, and `katalog-dev setup` runs

#### Scenario: Unattended
- **WHEN** the script runs with `KATALOG_INSTALL_YES=1` and without a terminal
- **THEN** `katalog setup --instance <url> --yes` runs with standard input closed

#### Scenario: Same version installed
- **WHEN** the script runs and the install directory holds `katalog` reporting the served version
- **THEN** nothing is downloaded, the output says it is already installed, and `katalog setup` runs

#### Scenario: Checksum mismatch
- **WHEN** the downloaded binary's digest differs from the embedded one
- **THEN** the script fails, names both digests, leaves no new file in the install directory and runs no setup

#### Scenario: No terminal
- **WHEN** the script runs without a controlling terminal and the install directory is not on `PATH`
- **THEN** no shell startup file is changed and the line to add is printed

#### Scenario: Truncated download
- **WHEN** the script is cut off before its last line
- **THEN** no command of it runs

#### Scenario: Git missing
- **WHEN** the script runs on Debian without `git` on `PATH`
- **THEN** it exits non-zero, says git is required, suggests `sudo apt install git`, downloads nothing and writes no file

#### Scenario: Git too old
- **WHEN** `git --version` reports `git version 2.10.0`
- **THEN** the script exits non-zero naming the installed and the required version, and writes no file

#### Scenario: No checksum tool
- **WHEN** neither `sha256sum` nor `shasum` is on `PATH`
- **THEN** the script exits non-zero naming them and downloads nothing

#### Scenario: Unsupported system
- **WHEN** the script runs under Git Bash on Windows
- **THEN** it fails with a message suggesting WSL

### Requirement: Uninstall script behaviour
The uninstall script SHALL run nothing before it has been received completely, SHALL never read from the terminal or standard input, never use elevated privileges, and SHALL print every step it takes. It SHALL act on the client of the name the instance's install script installs (`katalog-dev` for a development build, else `katalog`) and SHALL undo, in this order, what the install script and that client changed outside workspaces and the local layout:

1. run `<client> logout --instance <url>` for every instance in the client's credentials file, continuing when a logout fails;
2. remove the global git config's credential helper entries naming `<client> git-credential`, keeping other values of the same key;
3. remove from shell startup files the lines the install script added, recognised by its marker, unless a client of the other name remains in the install directory;
4. remove from the Codex user configuration the trusted project entries the client added, recognised by a marker naming the client, keeping every other line and reporting a marked entry of another shape instead of removing it;
5. remove the client's own files from its configuration directory, resolved as the client resolves it, among them the credentials and the client configuration, and the directory only when nothing else is left in it;
6. remove the `<client>` binary in the install script's install directory and the one found on `PATH`, each only when it answers `version` as the client does.

It SHALL never touch workspace, attempt or kata folders, the base directories of the local layout, files inside them, or the coding agents' own configuration beyond step 4, and SHALL say so, naming the base directories the client configuration names, read before step 5, or where they usually are. `--keep-config` SHALL limit it to step 6 and name what was kept; `--dry-run` SHALL print every step it would take and change nothing. Any other argument SHALL end it with exit status 2 and the usage. A step that cannot be done SHALL make the exit status non-zero after all other steps ran.

#### Scenario: Full uninstall
- **WHEN** a user logged in to two instances, with `katalog setup` run for both, base `/home/bob/Katalog` remembered and the installer's PATH line in `~/.bashrc`, runs `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh`
- **THEN** `katalog logout` ran for both instances, the global git config names `katalog` nowhere and keeps its other entries, `~/.bashrc` keeps every other line, `~/.config/katalog` and `~/.local/bin/katalog` are gone, `/home/bob/Katalog` is unchanged, and the output names `/home/bob/Katalog` as not touched

#### Scenario: Development client only
- **WHEN** a user with both `katalog` and `katalog-dev` in `~/.local/bin` runs the uninstall script of an instance serving a development build
- **THEN** `katalog-dev`, its configuration directory, its git helper entries and its Codex entries are removed, and `katalog`, its logins, its helper entries, its Codex entries and the installer's PATH line remain

#### Scenario: Codex trust entries
- **WHEN** `~/.codex/config.toml` holds two project entries the client added and one the user wrote
- **THEN** afterwards only the user's entry and the file's other lines remain

#### Scenario: Claude Code files untouched
- **WHEN** the client had set a workspace's trust flag in `~/.claude.json`
- **THEN** the uninstall script does not change `~/.claude.json`

#### Scenario: Dry run
- **WHEN** the user runs it with `sh -s -- --dry-run`
- **THEN** every step is printed with "Would" and no file, git setting or login changes

#### Scenario: Keep configuration
- **WHEN** the user runs it with `sh -s -- --keep-config`
- **THEN** only the binaries are removed and no logout runs

#### Scenario: Shared configuration directory
- **WHEN** `KATALOG_CONFIG_DIR` names a directory that also holds other files
- **THEN** only `credentials.json`, `config.json` and the client's lock and temporary files are removed and the directory is kept

#### Scenario: Offline
- **WHEN** the instance cannot be reached during `katalog logout`
- **THEN** the script continues and removes the login locally

#### Scenario: Truncated uninstall download
- **WHEN** the script is cut off before its last line
- **THEN** no command of it runs
