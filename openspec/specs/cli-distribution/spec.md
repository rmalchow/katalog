# cli-distribution Specification

## Purpose
TBD - created by archiving change one-step-setup. Update Purpose after archive.
## Requirements
### Requirement: CLI downloads
The api SHALL require `KATALOG_DOWNLOADS_DIR` to name an existing directory at startup and SHALL serve from its `katalog/` subdirectory `GET /downloads/katalog/{version}/{file}`, where `{file}` is `katalog-<os>-<arch>` for `linux` and `darwin` with `amd64` and `arm64`, or `SHA256SUMS`, for every version directory present, as immutable cacheable responses. Any other version or file name SHALL be answered with status 404 and no file outside those named SHALL be read. A build SHALL be current when `katalog/current` names a version whose directory holds all four binaries and a `SHA256SUMS` listing each of them.

#### Scenario: Binary download
- **WHEN** `katalog/current` names `dev-20261125T101200-a1b2c3d` and a client requests `GET /downloads/katalog/dev-20261125T101200-a1b2c3d/katalog-linux-amd64`
- **THEN** it receives status 200 with the file and `Cache-Control: public, max-age=31536000, immutable`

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
The install script SHALL run nothing before it has been received completely. It SHALL accept an optional `<owner>/<workspace>` and an optional directory as arguments, support Linux and macOS on `amd64` and `arm64` and refuse other systems naming them, and install without elevated privileges into `$KATALOG_INSTALL_DIR` or else `~/.local/bin`. It SHALL skip the download when that directory already holds the same version, and otherwise download the binary for the machine, refuse it unless its SHA-256 digest equals the embedded one, and replace the installed file atomically. When the directory is not on `PATH` it SHALL offer to add it to the shell's startup file only after a confirmation read from the terminal, and SHALL add it to its own `PATH` in any case. It SHALL never read prompts from standard input. With a workspace it SHALL finish by running `katalog setup` for the instance with the workspace and directory, with standard input closed; without one it SHALL print the login command. It SHALL never take, print or pass on a token.

Before downloading or writing anything, the script SHALL check every tool it relies on and SHALL assume nothing beyond a POSIX shell: `curl` or else `wget`, `sha256sum` or else `shasum`, the file utilities it calls, and `git` at the minimum version the CLI requires, with or without a workspace. A missing or too old tool SHALL end the script with a non-zero exit status and a message naming it, with a platform-specific install hint for git, and with nothing downloaded or written. Without a SHA-256 tool the script SHALL stop rather than skip verification.

#### Scenario: Fresh install with workspace
- **WHEN** a user on Linux x86-64 runs `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace`
- **THEN** `~/.local/bin/katalog` is the verified `linux-amd64` binary and `katalog setup --instance https://www.katalog.acmealias.org bob/my-go-workspace` runs

#### Scenario: Same version installed
- **WHEN** the script runs and the install directory holds `katalog` reporting the served version
- **THEN** nothing is downloaded and the output says it is already installed

#### Scenario: Checksum mismatch
- **WHEN** the downloaded binary's digest differs from the embedded one
- **THEN** the script fails, names both digests, and leaves no new file in the install directory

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
`development/dev downloads` SHALL cross-compile the CLI for the four platforms with a version naming the build time and commit stamped in, write them with their `SHA256SUMS` into `development/data/downloads/katalog/<version>/`, switch `current` to that version atomically and keep only the three newest versions. `development/dev up` SHALL run it when no build is current, and the development stack SHALL serve `/install.sh` and `/downloads/` of `https://www.<domain>` from the api.

#### Scenario: Fresh stack
- **WHEN** a developer runs `development/dev up` without `development/data/downloads/katalog/current`
- **THEN** afterwards `curl -fsSL https://www.<domain>/install.sh` returns the script naming the new version

