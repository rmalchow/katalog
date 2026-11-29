# cli-distribution Specification

## Purpose
TBD - created by archiving change one-step-setup. Update Purpose after archive.
## Requirements
### Requirement: CLI downloads
The api SHALL require `KATALOG_DOWNLOADS_DIR` to name an existing directory at startup and SHALL serve from its `katalog/` subdirectory `GET /downloads/katalog/{version}/{file}`, where `{file}` is `katalog-<os>-<arch>` for `linux` and `darwin` with `amd64` and `arm64`, `SHA256SUMS`, `manifest.json` or `manifest.json.sig`, for every version directory present, as immutable cacheable responses. Any other version or file name, or a named file that does not exist, SHALL be answered with status 404 and no file outside those named SHALL be read. A build SHALL be current when `katalog/current` names a version whose directory holds all four binaries and a `SHA256SUMS` listing each of them.

#### Scenario: Binary download
- **WHEN** `katalog/current` names `dev-20261125T101200-a1b2c3d` and a client requests `GET /downloads/katalog/dev-20261125T101200-a1b2c3d/katalog-linux-amd64`
- **THEN** it receives status 200 with the file and `Cache-Control: public, max-age=31536000, immutable`

#### Scenario: Manifest download
- **WHEN** a client requests `GET /downloads/katalog/v0.4.0/manifest.json` and the file exists
- **THEN** it receives status 200 with `Content-Type: application/json` and the file's exact bytes

#### Scenario: Path traversal
- **WHEN** a client requests `GET /downloads/katalog/..%2F..%2Fetc/passwd`
- **THEN** it receives status 404

#### Scenario: Directory missing
- **WHEN** the api starts with `KATALOG_DOWNLOADS_DIR` naming a path that does not exist
- **THEN** it refuses to start with an error naming `KATALOG_DOWNLOADS_DIR`

#### Scenario: Variable unset
- **WHEN** the api starts without `KATALOG_DOWNLOADS_DIR`
- **THEN** it refuses to start with an error naming `KATALOG_DOWNLOADS_DIR`

### Requirement: Install script endpoint
`GET /install.sh` SHALL return, as uncached plain text, a POSIX shell script rendered with the public URL, the current build's version and the SHA-256 digest of each of its binaries, each value validated and quoted so it cannot alter the script. Without a current build it SHALL answer status 503 with a plain-text message saying that no CLI build is published on the instance, and SHALL suggest no other way to install.

#### Scenario: Rendered script
- **WHEN** a client requests `GET /install.sh` on `https://www.katalog.acmealias.org` with a current build
- **THEN** it receives status 200 with `Content-Type: text/plain; charset=utf-8` and a script naming `https://www.katalog.acmealias.org`, the version and four digests

#### Scenario: No build
- **WHEN** `katalog/current` does not exist
- **THEN** `GET /install.sh` answers 503 with a message that no CLI build is published, and the body does not mention `go`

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

### Requirement: Install hint
`KATALOG_CLI_INSTALL` SHALL default to `curl -fsSL <public URL>/install.sh | sh`; an explicit value SHALL take precedence. No default or learner-facing install instruction SHALL require a Go toolchain.

#### Scenario: Default
- **WHEN** the api runs with `KATALOG_PUBLIC_URL=https://www.katalog.acmealias.org` and no `KATALOG_CLI_INSTALL`
- **THEN** `GET /api/v1/instance` has `cliInstall` `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh`

### Requirement: Development downloads
`development/dev downloads` SHALL cross-compile the CLI for the four platforms as development builds trusting the local development key, with a version naming the build time and commit stamped in, write them with their `SHA256SUMS`, `manifest.json` and a `manifest.json.sig` signed with the development key into `development/data/downloads/katalog/<version>/`, switch `current` to that version atomically and keep only the three newest versions. The development key pair SHALL be created on first use under `development/data/keys/`, untracked, the private key readable only by its owner. `development/dev up` SHALL run it when no build is current, and the development stack SHALL serve `/install.sh` and `/downloads/` of `https://www.<domain>` from the api.

#### Scenario: Fresh stack
- **WHEN** a developer runs `development/dev up` without `development/data/downloads/katalog/current`
- **THEN** afterwards `curl -fsSL https://www.<domain>/install.sh` returns the script naming the new version

#### Scenario: First signed build
- **WHEN** a developer runs `development/dev downloads` without `development/data/keys/`
- **THEN** a development key pair is created there, the private key with mode `0600`, and the new build's signature verifies with its public key

#### Scenario: Update on the stack
- **WHEN** a development binary installed from the stack runs `katalog update` after a newer `development/dev downloads`
- **THEN** it is replaced by the newer build

### Requirement: Uninstall script endpoint
`GET /uninstall.sh` SHALL return, as uncached plain text, a POSIX shell script rendered with the public URL, validated and quoted as for the install script. It SHALL be served whether or not a CLI build is current. The development stack and the deployment's routing SHALL send `/uninstall.sh` on the www host to the api, as they do `/install.sh`.

#### Scenario: Rendered uninstall script
- **WHEN** a client requests `GET /uninstall.sh` on `https://www.katalog.acmealias.org`
- **THEN** it receives status 200 with `Content-Type: text/plain; charset=utf-8` and a script naming `https://www.katalog.acmealias.org`

#### Scenario: No build
- **WHEN** `katalog/current` does not exist and a client requests `GET /uninstall.sh`
- **THEN** it receives status 200 with the script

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

### Requirement: Signed release manifest
A published CLI build SHALL carry, in its version directory, `manifest.json` and `manifest.json.sig`. The manifest SHALL be a JSON object with `format` 1, `product` `katalog-cli`, the build's `version`, the `published` time in RFC 3339 UTC, and in `files` for each platform binary its `os`, `arch`, `name`, `size` in bytes and lowercase hex `sha256`. The signature file SHALL hold one or more lines `<key id> <base64 signature>`, each an Ed25519 signature over the exact bytes of `manifest.json`; verifiers SHALL verify those bytes before parsing them and SHALL ignore lines with unknown key ids. A build without these files SHALL still be current.

#### Scenario: Two signatures
- **WHEN** `manifest.json.sig` holds a line by `katalog-release-2` and a line by `katalog-release-1`
- **THEN** a client trusting only `katalog-release-1` accepts the manifest

#### Scenario: Build without manifest
- **WHEN** `katalog/current` names a complete build without `manifest.json`
- **THEN** `GET /install.sh` still answers 200

### Requirement: Release signing
The private key of a live release key SHALL never be present in the development environment: not in the repository, not in any file or variable the development tooling reads, and not in a development container. The development tooling SHALL sign only with the development key at its fixed place under `development/data/keys/`, SHALL accept no other signing key, and SHALL refuse a development key whose public half equals a live key. Live release keys SHALL be used only by the release process, outside the development environment.

#### Scenario: Development signing
- **WHEN** `development/dev downloads` signs a build
- **THEN** the only signature line names the local development key id

