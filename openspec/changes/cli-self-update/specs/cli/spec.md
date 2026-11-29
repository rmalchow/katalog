## ADDED Requirements

### Requirement: Trusted release keys
The client SHALL carry a fixed list of trusted Ed25519 public keys, each with a key id, decided at build time. An official build SHALL trust exactly the public keys committed in `backend/internal/cli/trustedkeys/live/`; a development build, selected by the build tag `katalogdev`, SHALL trust exactly the development public key injected when it is built. No build SHALL trust keys of the other set, and no key list SHALL be taken from the network, a file or the environment at run time. The repository SHALL contain no private key.

#### Scenario: Official build
- **WHEN** the official `katalog` binary is built, even with a development key passed through the linker flags
- **THEN** it trusts only the keys in `trustedkeys/live/` and contains no development key

#### Scenario: Development build
- **WHEN** `katalog` is built with `-tags katalogdev` and the development key `dev-3f9a1c2e`
- **THEN** it trusts only `dev-3f9a1c2e`

### Requirement: Version order
The client SHALL order versions of the form `v<major>.<minor>.<patch>[-<pre-release>]` by Semantic Versioning and versions of the form `dev-<yyyymmddTHHMMSS>-<commit>[-dirty]` by their timestamp. An official build SHALL accept only the first form and a development build only the second form as update targets. A running version of neither form SHALL rank below every target of its build's kind.

#### Scenario: Pre-release
- **WHEN** `v0.4.0-rc.2` and `v0.4.0` are compared
- **THEN** `v0.4.0` is newer

#### Scenario: Unstamped development binary
- **WHEN** a development build reporting `dev` compares itself with `dev-20261201T140512-a1b2c3d`
- **THEN** `dev-20261201T140512-a1b2c3d` is newer

### Requirement: Self-update
`katalog update` SHALL replace the running binary with the CLI version the resolved instance serves, only after verifying that version's release manifest: at least one line of its signature file SHALL verify over the exact bytes of the manifest with a trusted key; its product, format and version SHALL be as expected and its version SHALL equal the version the instance serves; the version SHALL be strictly newer than the running one; and the downloaded binary for the running platform SHALL have the size and SHA-256 the manifest states and report the manifest's version when run. The binary SHALL be replaced atomically in its own directory, keeping its permission bits, and SHALL be left unchanged on any failure. The same version SHALL end with exit code 0 and nothing downloaded. Failures SHALL use the codes `no_cli_build`, `release_unsigned`, `signature_invalid`, `manifest_invalid`, `downgrade_refused`, `download_mismatch`, `not_writable` and `update_unsupported` with exit code 1, and the common codes otherwise. There SHALL be no option to skip a check or allow a downgrade. `katalog update --check` SHALL perform the same steps up to and including the version comparison, download no binary, and exit 0 when no check failed. No command other than `katalog update` SHALL download or replace the binary. `katalog update` SHALL NOT require a login.

#### Scenario: Update to a newer version
- **WHEN** a `v0.3.0` binary trusting `katalog-release-1` runs `katalog update` against an instance serving `v0.4.0` signed by `katalog-release-1`
- **THEN** the installed file is the verified `v0.4.0` binary for the platform with its previous permission bits, and the output names `v0.4.0` and the path

#### Scenario: Up to date
- **WHEN** a `v0.4.0` binary runs `katalog update` against an instance serving `v0.4.0`
- **THEN** the exit code is 0, the output says it is up to date, and no manifest or binary is requested

#### Scenario: Downgrade
- **WHEN** a `v0.4.0` binary runs `katalog update` against an instance serving `v0.3.0` with a valid signature
- **THEN** the exit code is 1, the message names `downgrade_refused`, `v0.3.0` and `v0.4.0`, and the binary is unchanged

#### Scenario: Untrusted signer
- **WHEN** the manifest's only signature line is by a key the binary does not trust
- **THEN** the exit code is 1, the message names `signature_invalid` and the key ids involved, and no binary is downloaded

#### Scenario: Manifest altered after signing
- **WHEN** the served manifest differs in any byte from the signed one
- **THEN** the exit code is 1 with `signature_invalid` and the binary is unchanged

#### Scenario: Binary swapped
- **WHEN** the served binary's SHA-256 differs from the signed manifest
- **THEN** the exit code is 1 with `download_mismatch`, the binary is unchanged and no temporary file remains

#### Scenario: No signed manifest
- **WHEN** the served version's directory has no `manifest.json.sig`
- **THEN** the exit code is 1 with `release_unsigned` and the hint names the instance's install script

#### Scenario: Not writable
- **WHEN** the binary's directory cannot be written by the user
- **THEN** the exit code is 1 with `not_writable` and the hint names `sudo katalog update --instance <instance>` and the install script

#### Scenario: Development binary against an official release
- **WHEN** a development build runs `katalog update` against an instance serving `v0.4.0` signed only by a live key
- **THEN** the exit code is 1 with `signature_invalid` and the binary is unchanged

#### Scenario: Check only
- **WHEN** a `v0.3.0` binary runs `katalog update --check --json` against an instance serving a valid `v0.4.0`
- **THEN** stdout is one JSON value with `version` `v0.3.0`, `available` `v0.4.0`, the signing key id and `updated` false, the exit code is 0, and no binary is requested

### Requirement: Development client
A development build SHALL be the client `katalog-dev`, distinct from the official client `katalog`: it SHALL report its version as `katalog-dev <version>`, name itself so in its usage, keep its logins in its own configuration directory `katalog-dev` under the user's configuration directory unless `KATALOG_CONFIG_DIR` is set, and register and configure `katalog-dev git-credential` as git's credential helper. The official client SHALL never read the development client's configuration directory, and neither client SHALL change the other's binary, logins or helper entries.

#### Scenario: Both clients installed
- **WHEN** a user has the official `katalog` logged in to `https://www.ktlg.dev` and `katalog-dev` logged in to `https://www.katalog.acmealias.org`
- **THEN** `katalog whoami` answers for `https://www.ktlg.dev`, `katalog-dev whoami` for `https://www.katalog.acmealias.org`, and the global git config names `katalog git-credential` for the first origin and `katalog-dev git-credential` for the second

#### Scenario: Development version line
- **WHEN** a development build stamped `dev-20261201T140512-a1b2c3d` runs `katalog-dev version`
- **THEN** it prints `katalog-dev dev-20261201T140512-a1b2c3d`

## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `review request`, `review requests`, `kata init`, `kata validate`, `kata create`, `kata rename`, `kata delete`, `kata star`, `kata unstar`, `open`, `setup-git`, `git-credential`, `update` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

#### Scenario: Flags after arguments
- **WHEN** a user runs `katalog search go channels --language go`
- **THEN** the search is for the words `go channels` filtered by language `go`

#### Scenario: End of flags
- **WHEN** a user runs `katalog search -- --weird`
- **THEN** the search is for the word `--weird`

#### Scenario: Unknown command
- **WHEN** a user runs `katalog frobnicate`
- **THEN** the usage is printed to stderr and the exit code is 2

#### Scenario: Help
- **WHEN** a user runs `katalog submit --help`
- **THEN** the usage of `submit` is printed to stdout and the exit code is 0

### Requirement: Distribution
The client SHALL be installable from every instance with that instance's install script, without a Go toolchain; no message of the client SHALL suggest installing it with Go. It SHALL be buildable and runnable on the development stack with `development/dev cli`, as a development build trusting the local development key. `katalog version` SHALL print, without network access, the version stamped at build time, else the module version, else `dev`. `katalog version --check` SHALL additionally name the CLI version the resolved instance serves when it differs, and then `katalog update` when that version is newer and of the build's kind, that it is older when it is older, or the instance's install script when it is of the other kind.

#### Scenario: Development build
- **WHEN** a developer runs `development/dev cli version`
- **THEN** the binary is built into `development/data/bin/katalog-dev` and prints `katalog-dev dev`

#### Scenario: Stamped version
- **WHEN** the binary was built with the version `dev-20261125T101200-a1b2c3d` stamped
- **THEN** `katalog version` prints `katalog dev-20261125T101200-a1b2c3d`

#### Scenario: Newer version served
- **WHEN** a `v0.3.0` binary runs `katalog version --check` against an instance serving `v0.4.0`
- **THEN** the output names `v0.4.0` and `katalog update`

#### Scenario: Other kind served
- **WHEN** a development build runs `katalog version --check` against an instance serving `v0.4.0`
- **THEN** the output names `v0.4.0` and `curl -fsSL <instance>/install.sh | sh`

### Requirement: Setup
`katalog setup [<owner>/<workspace> [<dir>]]` SHALL, idempotently: keep a stored login for the instance that the api accepts, or else log in with the device grant; refuse with code `wrong_account` and exit code 1, before changing anything else, when `<owner>` differs from the logged-in handle; configure git as `setup-git` does; find the user's workspace by name through the api, failing with code `not_found` when there is none; and clone it, configured as every clone, into `<dir>` or `./<name>`. An existing clone of the workspace at that place SHALL be left as it is; any other existing non-empty path SHALL fail with code `dir_exists` and stay untouched. Each step already done SHALL be reported as skipped. It SHALL end by naming the clone's absolute path and the workspace's agent, and SHALL warn when `katalog` is not on `PATH` or, in the words of `katalog version --check`, when the instance serves a different CLI version. It SHALL NOT read standard input and SHALL NOT update the binary.

#### Scenario: Fresh machine
- **WHEN** `bob`, not logged in, runs `katalog setup bob/my-go-workspace --instance https://www.katalog.acmealias.org` and approves the code
- **THEN** he is logged in, `~/.gitconfig` has the helper for the instance, `./my-go-workspace` is a clone of his workspace, and the last line names that folder and `Claude Code`

#### Scenario: Run again
- **WHEN** `bob` runs the same command again in the same directory
- **THEN** no login is started, nothing is cloned, each step is reported as already done, and the exit code is 0

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog setup bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and git configuration and the directory are unchanged

#### Scenario: Directory taken
- **WHEN** `./my-go-workspace` exists and is not a clone of the workspace
- **THEN** the exit code is 1 and the directory is unchanged

#### Scenario: Newer CLI served
- **WHEN** a `v0.3.0` binary finishes `katalog setup` against an instance serving `v0.4.0`
- **THEN** a warning names `v0.4.0` and `katalog update`, and the binary is unchanged
