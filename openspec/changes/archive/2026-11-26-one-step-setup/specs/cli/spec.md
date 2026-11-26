## ADDED Requirements

### Requirement: Device login
`katalog login --device` SHALL obtain tokens with the device authorization grant as the client `katalog-cli`, requesting the scopes `katalog` and `git:write` and the resource `<instance>/api` after the same issuer check as the browser login. It SHALL print the verification URI and the user code to stderr, open the complete verification URI in the browser unless `--no-browser` is given, and poll the token endpoint at the announced interval, slowing down when asked. Denial or expiry SHALL fail the login with exit code 3 and store nothing; an instance whose metadata names no device authorization endpoint SHALL fail it with code `device_unsupported` and exit code 1. Success SHALL be handled as for the browser login. `--device` and `--with-token` SHALL exclude each other.

#### Scenario: Login with a code
- **WHEN** a user runs `katalog login --device --instance https://www.katalog.acmealias.org` and approves the shown code in a browser
- **THEN** stderr showed `https://www.katalog.acmealias.org/device` and the code, the tokens are stored, and the output is `Logged in to https://www.katalog.acmealias.org as bob.`

#### Scenario: Code expired
- **WHEN** nobody approves the code before it expires
- **THEN** the login fails with exit code 3 and no credentials are stored

#### Scenario: Instance without device support
- **WHEN** the instance's metadata has no `device_authorization_endpoint` and a user runs `katalog login --device`
- **THEN** the exit code is 1 and the message names `device_unsupported`

### Requirement: Setup
`katalog setup [<owner>/<workspace> [<dir>]]` SHALL, idempotently: keep a stored login for the instance that the api accepts, or else log in with the device grant; refuse with code `wrong_account` and exit code 1, before changing anything else, when `<owner>` differs from the logged-in handle; configure git as `setup-git` does; find the user's workspace by name through the api, failing with code `not_found` when there is none; and clone it, configured as every clone, into `<dir>` or `./<name>`. An existing clone of the workspace at that place SHALL be left as it is; any other existing non-empty path SHALL fail with code `dir_exists` and stay untouched. Each step already done SHALL be reported as skipped. It SHALL end by naming the clone's absolute path and the workspace's agent, and SHALL warn when `katalog` is not on `PATH` or when the instance serves a different CLI version. It SHALL NOT read standard input.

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

### Requirement: Git preflight
Before running git, and first of all in `setup`, `setup-git` and `start`, the client SHALL check that `git` is on `PATH` and at least the version the client requires, and otherwise SHALL fail with code `git_missing` or `git_too_old` and exit code 1, with a platform-specific hint how to install or upgrade git, before changing anything.

#### Scenario: Git missing
- **WHEN** a user runs `katalog setup bob/my-go-workspace` without `git` on `PATH`
- **THEN** the exit code is 1, the message names `git_missing` and how to install git, and no login, configuration or directory is created

#### Scenario: Git too old
- **WHEN** `git --version` reports `git version 2.10.0` and a user runs `katalog setup-git`
- **THEN** the exit code is 1 and the message names `git_too_old` and the required version

## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `kata init`, `kata validate`, `kata create`, `setup-git`, `git-credential` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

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

### Requirement: Browser login
`katalog login` SHALL obtain tokens with the OAuth authorization code flow as the client `katalog-cli`: it SHALL read the instance's authorization server metadata and require its issuer to equal the instance URL, listen on a random port of `127.0.0.1` for `http://127.0.0.1:<port>/callback`, use PKCE with method `S256` and a random `state`, request the scopes `katalog` and `git:write` and the resource `<instance>/api`, open the authorization URL in the browser unless `--no-browser` is given, and always print it to stderr. A callback with a different `state` SHALL be ignored. A callback whose `iss` differs from the issuer, a callback carrying an error, or no callback within 5 minutes SHALL fail the login with exit code 3 and store nothing. On success the client SHALL store the tokens and the user's handle and make the instance the most recent login. A new login to the same instance SHALL replace the stored tokens and revoke the replaced refresh token. Without `--device` or `--with-token`, the client SHALL instead use the device login, saying why, when the instance supports it and a local browser cannot complete the flow: in an SSH session, under WSL, on Linux or BSD without a graphical display, or when no loopback port can be opened.

#### Scenario: Successful login
- **WHEN** a user runs `katalog login --instance https://www.katalog.acmealias.org` and approves the consent page
- **THEN** the client exchanges the code with its PKCE verifier, stores the access and refresh tokens and prints `Logged in to https://www.katalog.acmealias.org as bob.`

#### Scenario: Issuer mismatch
- **WHEN** the metadata of `https://katalog.acmealias.org` names the issuer `https://www.katalog.acmealias.org`
- **THEN** the login fails with exit code 1, names the issuer, and opens no browser

#### Scenario: Denied
- **WHEN** the user denies the consent page
- **THEN** the login fails with exit code 3 and no credentials are stored

#### Scenario: Stray callback
- **WHEN** a request with a wrong `state` reaches the callback before the real redirect
- **THEN** it is answered with an error page and the login completes with the real redirect

#### Scenario: Over SSH
- **WHEN** a user runs `katalog login` with `SSH_CONNECTION` set against an instance that supports the device grant
- **THEN** the device login is used and no loopback port is opened

### Requirement: Distribution
The client SHALL be installable from every instance with that instance's install script, without a Go toolchain; no message of the client SHALL suggest installing it with Go. It SHALL be buildable and runnable on the development stack with `development/dev cli`. `katalog version` SHALL print, without network access, the version stamped at build time, else the module version, else `dev`. `katalog version --check` SHALL additionally name the CLI version the resolved instance serves and its install command when it differs.

#### Scenario: Development build
- **WHEN** a developer runs `development/dev cli version`
- **THEN** the binary is built into `development/data/bin/katalog` and prints its version

#### Scenario: Stamped version
- **WHEN** the binary was built with the version `dev-20261125T101200-a1b2c3d` stamped
- **THEN** `katalog version` prints `katalog dev-20261125T101200-a1b2c3d`

#### Scenario: Newer version served
- **WHEN** a `v0.3.0` binary runs `katalog version --check` against an instance serving `v0.4.0`
- **THEN** the output names `v0.4.0` and `curl -fsSL <instance>/install.sh | sh`
