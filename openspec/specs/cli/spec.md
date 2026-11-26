# cli Specification

## Purpose
TBD - created by archiving change cli. Update Purpose after archive.
## Requirements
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

### Requirement: Output modes
By default the client SHALL print human-readable text. With `--json` it SHALL print exactly one JSON value to stdout: for a command wrapping one api operation the api's object, extended only by fields the client adds; for a failure an envelope `{"error":{"code","message"}}` carrying the api's error code, or a client error code, and the HTTP status when there was one. Diagnostics, warnings and the output of git SHALL go to stderr in both modes. Tokens SHALL never be printed.

#### Scenario: JSON search
- **WHEN** a user runs `katalog search worker pool --json`
- **THEN** stdout is the api's search answer as one JSON value and nothing else

#### Scenario: JSON error
- **WHEN** `katalog submit --json` is refused by the api with status 409 and code `already_submitted`
- **THEN** stdout is `{"error":{"code":"already_submitted","message":…,"status":409}}`

#### Scenario: Git output kept off stdout
- **WHEN** `katalog start katalog/go-worker-pool --json` clones the attempt
- **THEN** git's progress appears on stderr and stdout holds only the attempt JSON

### Requirement: Exit codes
The client SHALL exit with 0 on success, 1 when the operation failed or was refused, 2 on a usage error, 3 when a login is needed, and 4 when the instance could not be reached or failed. An api answer with status 401 SHALL yield 3, a status of 500 or above or a transport error SHALL yield 4, and any other unsuccessful status SHALL yield 1.

#### Scenario: Not logged in
- **WHEN** a user without stored credentials runs `katalog attempts`
- **THEN** the exit code is 3 and the message tells them to run `katalog login`

#### Scenario: Instance down
- **WHEN** the instance answers 503
- **THEN** the exit code is 4

#### Scenario: Forbidden
- **WHEN** the api answers 403 with code `forbidden`
- **THEN** the exit code is 1

### Requirement: Instance resolution
Commands that need an instance SHALL use, in this order, the `--instance` flag, the environment variable `KATALOG_INSTANCE`, the `instanceUrl` of the nearest `.katalog/workspace.json` in the current directory or an ancestor, and the instance of the most recent login. Without any of them the command SHALL fail with a usage error. A workspace file that cannot be read as format version 1 SHALL be an error naming the file. Instance URLs SHALL be normalised to scheme and host without trailing slash, defaulting to `https`, and SHALL use `https` unless the host is a loopback host.

#### Scenario: Instance from the workspace
- **WHEN** a user runs `katalog search go` in `attempts/go-worker-pool-1/` of a workspace whose `.katalog/workspace.json` names `https://www.katalog.acmealias.org`
- **THEN** the search is sent to `https://www.katalog.acmealias.org`

#### Scenario: Flag wins
- **WHEN** `--instance https://katalog.example.org` is given inside that workspace
- **THEN** `https://katalog.example.org` is used

#### Scenario: Scheme added
- **WHEN** a user runs `katalog login --instance www.katalog.acmealias.org/`
- **THEN** the instance is `https://www.katalog.acmealias.org`

#### Scenario: Plain http refused
- **WHEN** a user gives `--instance http://katalog.example.org`
- **THEN** the command fails with a usage error

#### Scenario: No instance known
- **WHEN** a user who never logged in runs `katalog search go` outside a workspace without flag or environment variable
- **THEN** the command fails with exit code 2 and tells them to run `katalog login --instance <url>`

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

### Requirement: Token login
`katalog login --with-token` SHALL read a personal access token from stdin, validate it with the api's token description and store it with its handle and expiry, warning when it lacks the scope `katalog` or `git:write`. The client SHALL NOT accept a token as a command-line argument and SHALL NOT refresh personal access tokens.

#### Scenario: Headless login
- **WHEN** a user pipes a valid personal access token into `katalog login --instance https://www.katalog.acmealias.org --with-token`
- **THEN** the token is stored and the output names the handle and the token's name

#### Scenario: Not a token
- **WHEN** the input does not start with `katalog_pat_`
- **THEN** the login fails and nothing is stored

### Requirement: Credential storage
The client SHALL store credentials only in the file `credentials.json` in `$KATALOG_CONFIG_DIR`, or else in the `katalog` directory of the user's configuration directory, with one entry per instance. The file SHALL be readable and writable only by its owner and SHALL be replaced atomically on every write. The client SHALL NOT write tokens to any other file, including git configuration and workspace files.

#### Scenario: File permissions
- **WHEN** a login succeeds on Linux
- **THEN** `~/.config/katalog/credentials.json` exists with mode `0600` in a directory with mode `0700`

#### Scenario: Two instances
- **WHEN** a user logs in to two instances
- **THEN** the file holds an entry for each and the most recent login is the default

### Requirement: Token refresh
The client SHALL refresh an OAuth access token that expires within 2 minutes before using it, and SHALL retry an api request once after a refresh when the api answers 401. Refreshes of one credentials file SHALL be serialised across processes, and a process SHALL re-read the stored tokens after acquiring the lock before refreshing. A refresh answered with `invalid_grant` SHALL remove the instance's entry and fail with exit code 3; a refresh that cannot reach the instance SHALL keep the entry.

#### Scenario: Silent refresh
- **WHEN** the stored access token has expired and the refresh token is valid
- **THEN** the command succeeds and the file holds the new token pair

#### Scenario: Concurrent refresh
- **WHEN** two processes need a refresh of the same near-expired token at the same time
- **THEN** exactly one refresh request is sent and both processes use its result

#### Scenario: Expired login
- **WHEN** the refresh is answered with `invalid_grant`
- **THEN** the entry is removed, the message tells the user to run `katalog login`, and the exit code is 3

### Requirement: Logout
`katalog logout` SHALL revoke the stored refresh token of an OAuth login at the revocation endpoint and remove the instance's entry, removing it even when revocation fails. For a personal access token it SHALL remove the entry without revoking the token.

#### Scenario: Logout
- **WHEN** a logged-in user runs `katalog logout`
- **THEN** the grant is revoked on the server and the entry is gone from the credentials file

#### Scenario: Instance unreachable
- **WHEN** revocation fails because the instance cannot be reached
- **THEN** the entry is removed and a warning says the server-side login could not be revoked

### Requirement: Who am I
`katalog whoami` SHALL show the instance, the user's handle, display name and role, and the token's kind, scopes and expiry, and SHALL NOT show the email address.

#### Scenario: Whoami
- **WHEN** `bob` runs `katalog whoami --json`
- **THEN** the output contains `instance`, `user.handle` `bob` and `token.scopes`, and no `email`

### Requirement: Git credential helper
`katalog git-credential get` SHALL implement git's credential helper protocol: for a request whose protocol and host match a logged-in instance it SHALL answer username `katalog` and a valid access token as password, refreshing as needed; otherwise it SHALL answer `quit=1` and print a login hint to stderr. `store` SHALL do nothing. `erase` of the stored access token SHALL force a refresh on the next `get`.

#### Scenario: Password for the instance
- **WHEN** git asks `get` with `protocol=https` and `host=www.katalog.acmealias.org` while the user is logged in there
- **THEN** the helper answers `username=katalog` and `password=katalog_at_…`

#### Scenario: Unknown host
- **WHEN** git asks `get` for `host=github.com`
- **THEN** the helper answers `quit=1`

### Requirement: Git configuration of clones
Every repository the client clones or connects to a Katalog remote SHALL be configured, in its own git configuration, to reset the credential helpers for the instance's origin and use `!katalog git-credential`. Every git command the client runs SHALL run with terminal prompts disabled. `katalog setup-git` SHALL write the same helper configuration for the instance's origin to the user's global git configuration, idempotently.

#### Scenario: No token in the repository
- **WHEN** `katalog start` clones an attempt
- **THEN** its `.git/config` has `credential.https://www.katalog.acmealias.org.helper` set to an empty value followed by `!katalog git-credential`, and contains no token

#### Scenario: Plain git push
- **WHEN** the learner runs `git push` in that clone with an expired access token and a valid refresh token
- **THEN** the push succeeds with a refreshed token

#### Scenario: Setup twice
- **WHEN** a user runs `katalog setup-git` twice
- **THEN** the global configuration holds the helper lines for the instance exactly once

### Requirement: Search
`katalog search [words…]` SHALL search katas through the api with the words as query text and the flags `--language`, `--tool`, `--topic`, `--difficulty`, `--max-minutes`, `--owner`, `--for-me`, `--limit`, `--offset` and `--sort` as parameters, sending the user's token when logged in. It SHALL work without login except with `--for-me`. Human output SHALL state the positions shown and the total, and, when the answer has a `nextOffset`, the `--offset` that shows the next results.

#### Scenario: Anonymous search
- **WHEN** a user who is not logged in runs `katalog search worker pool --instance https://www.katalog.acmealias.org`
- **THEN** the results are listed with kata, version, difficulty, time and title

#### Scenario: For me needs login
- **WHEN** a user who is not logged in runs `katalog search --for-me`
- **THEN** the exit code is 3

#### Scenario: More results hint
- **WHEN** a user runs `katalog search --language go` and the api answers 20 results with `total` 61 and `nextOffset` 20
- **THEN** the output states results 1 to 20 of 61 and names `--offset 20`

#### Scenario: Next page
- **WHEN** a user runs `katalog search --language go --offset 20 --sort title`
- **THEN** the api is asked with `language=go`, `offset=20` and `sort=title`

#### Scenario: Paging in JSON
- **WHEN** a user runs `katalog search go --json`
- **THEN** stdout is the api's search answer including `total` and `nextOffset`

### Requirement: Listing attempts
`katalog attempts` SHALL list the user's open attempts, `--completed` the passed ones and `--all` both, each with name, kata, version, status, progress and last activity.

#### Scenario: Open attempts
- **WHEN** `bob` has one passed and one open attempt and runs `katalog attempts`
- **THEN** only the open attempt is listed

### Requirement: Attempt references
Commands taking an attempt SHALL accept its repository name or its id. Commands acting on an attempt without such an argument SHALL identify it from the current directory: the repository's `origin` SHALL be the instance's git URL of a repository whose owner and name are those of one of the user's attempts. Otherwise they SHALL fail with code `not_in_attempt` and exit code 1.

#### Scenario: Attempt from the folder
- **WHEN** `bob` runs `katalog status` in a clone whose origin is `https://www.katalog.acmealias.org/git/bob/go-worker-pool-1.git`
- **THEN** the status of his attempt `go-worker-pool-1` is shown

#### Scenario: Outside an attempt
- **WHEN** a user runs `katalog submit` in a directory that is not an attempt clone
- **THEN** the exit code is 1 and the message names `attempts/<name>/` and `--attempt`

### Requirement: Starting attempts
`katalog start <owner>/<kata>[@<version>]` SHALL start an attempt through the api and, unless `--no-clone` is given, clone it into `attempts/<name>/` of the workspace containing the current directory, or into `./<name>/` outside a workspace. It SHALL refuse to clone into an existing directory. It SHALL print the attempt's objectives and where its learner instructions are.

#### Scenario: Start in a workspace
- **WHEN** `bob` runs `katalog start katalog/go-worker-pool` in his workspace
- **THEN** the attempt `go-worker-pool-1` is started and cloned into `attempts/go-worker-pool-1/` of the workspace

#### Scenario: Start an older version
- **WHEN** `bob` runs `katalog start alice/go-worker-pool@v1.0.0`
- **THEN** the api is asked to start the attempt at version `v1.0.0`

#### Scenario: Malformed reference
- **WHEN** `bob` runs `katalog start go-worker-pool`
- **THEN** no api request is sent and the exit code is 2

### Requirement: Resuming attempts
`katalog resume <attempt>` SHALL clone one of the user's attempts into the location `start` uses, or, when that location already holds a clone of the attempt, fast-forward it from its remote and repair its credential configuration. It SHALL then show the attempt's status.

#### Scenario: Resume on another machine
- **WHEN** `bob` runs `katalog resume go-worker-pool-1` in a fresh clone of his workspace
- **THEN** the attempt is cloned into `attempts/go-worker-pool-1/`

#### Scenario: Already cloned
- **WHEN** the clone exists and the remote has a newer commit on `main`
- **THEN** the clone is fast-forwarded to it

### Requirement: Submitting
`katalog submit` SHALL, in an attempt folder on the attempt's branch, push that branch to `origin` and submit the full object id of `HEAD`, or of the commit given with `--commit`, through the api. On another branch or a detached `HEAD` it SHALL fail with code `wrong_branch` without pushing. Uncommitted changes SHALL produce a warning that they are not part of the submission.

#### Scenario: Submit
- **WHEN** `bob` commits in `attempts/go-worker-pool-1/` on `main` and runs `katalog submit`
- **THEN** `main` is pushed, the api receives the full id of `HEAD`, and the output names the submission tag `submission/1`

#### Scenario: Wrong branch
- **WHEN** `bob` runs `katalog submit` on branch `try-2`
- **THEN** nothing is pushed or submitted and the exit code is 1

#### Scenario: Abbreviated commit
- **WHEN** `bob` runs `katalog submit --commit a1b2c3d`
- **THEN** the api receives the full 40-character id

### Requirement: Attempt status
`katalog status` SHALL show the attempt's kata, version, status and progress, each objective with whether it is met and the deciding review's comment, each submission with its deciding review, and the local branch, its distance from `origin` and whether the working tree is clean.

#### Scenario: Status after a review
- **WHEN** `bob` runs `katalog status` after an AI review met 2 of 3 objectives
- **THEN** the output shows `needs_corrections`, `2 of 3`, the unmet objective with its comment, and the local state

### Requirement: Posting AI reviews
`katalog review post` SHALL post a review with reviewer kind `ai` on a submission of the attempt, by default its latest submission, taking verdict, summary and objective results either from a JSON file or stdin given with `--file`, or from the flags `--verdict`, `--summary`, `--met` and `--unmet`, but not both. A file naming any other reviewer kind SHALL be a usage error. Validation of the review SHALL be left to the api.

#### Scenario: Review from stdin
- **WHEN** the AI runs `katalog review post --file -` with a `needs_work` review on stdin in `attempts/go-worker-pool-1/`
- **THEN** the api receives the review for the latest submission with `reviewerKind` `ai`

#### Scenario: Review from flags
- **WHEN** the AI runs `katalog review post --verdict needs_work --summary "…" --met bounded-concurrency --met all-results --unmet "clean-cancellation=leaks the feeder"`
- **THEN** the api receives three objective results, the last one unmet with the comment `leaks the feeder`

#### Scenario: Human kind refused
- **WHEN** the file contains `"reviewerKind":"human"`
- **THEN** nothing is posted and the exit code is 2

#### Scenario: Nothing submitted
- **WHEN** the attempt has no submission
- **THEN** the exit code is 1 and the message says to submit first

### Requirement: Kata scaffolding
`katalog kata init [dir]` SHALL write a kata manifest `katalog.yaml` and, if missing, a learner instructions file, and SHALL refuse when the directory already contains a manifest. The scaffold SHALL NOT choose a licence unless `--license` is given.

#### Scenario: Scaffold without licence
- **WHEN** an author runs `katalog kata init` and then `katalog kata validate` in an empty directory
- **THEN** validation reports exactly one error, at path `license`

#### Scenario: Existing manifest
- **WHEN** the directory contains `katalog.json`
- **THEN** nothing is written and the exit code is 1

### Requirement: Kata validation
`katalog kata validate [dir]` SHALL validate the directory with the kata manifest rules without contacting an instance, printing every error with file, line and path, and SHALL exit 0 when valid and 1 otherwise.

#### Scenario: Example kata
- **WHEN** an author runs `katalog kata validate examples/katas/go-worker-pool`
- **THEN** the exit code is 0

#### Scenario: Invalid manifest
- **WHEN** the manifest has `license: mit`
- **THEN** the output contains `katalog.yaml:` with the line and `license:`, and the exit code is 1

### Requirement: Kata creation
`katalog kata create <name>` SHALL create a kata through the api, owned by the user or, with `--owner`, by the given owner, and SHALL then clone its repository into `./<name>/`, or with `--here` add it as `origin` of the repository in the current directory, configured as for every clone.

#### Scenario: Create and clone
- **WHEN** `bob` runs `katalog kata create go-channels`
- **THEN** the draft kata `bob/go-channels` exists and `./go-channels/` is a clone of it

#### Scenario: Existing origin
- **WHEN** `bob` runs `katalog kata create go-channels --here` in a repository that has an `origin`
- **THEN** the exit code is 1 and the repository's remotes are unchanged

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

### Requirement: Workspace commands
The client SHALL offer the commands `workspace status` and `workspace regenerate`, acting on the workspace named in the nearest `.katalog/workspace.json` in the current directory or an ancestor, and requiring a login. Outside a workspace they SHALL fail with code `not_in_workspace` and exit code 1. When the workspace's owner differs from the logged-in handle they SHALL fail with code `wrong_account` and exit code 1 before any other api request; when the user has no workspace of that name, with code `not_found` and exit code 1. `workspace status` SHALL show the workspace's persona, agent, generated commit and generation time and whether it is outdated, and SHALL exit 0 whether or not it is. `workspace regenerate` SHALL regenerate the workspace through the api, passing `--persona` and `--agent` when given, SHALL report whether a commit was written and, if so, that `git pull` brings it into the clone, and SHALL NOT change the local clone. With `--json` each SHALL print the api's workspace object.

#### Scenario: Outdated workspace
- **WHEN** `bob` runs `katalog workspace status` in `~/my-go-workspace/attempts/go-worker-pool-1/` and the api reports his workspace `bob/my-go-workspace` with `outdated` `true`
- **THEN** the output names the persona and agent and says the workspace is outdated, and the exit code is 0

#### Scenario: Regenerate
- **WHEN** `bob` runs `katalog workspace regenerate` in his outdated workspace
- **THEN** the api receives `POST /api/v1/workspaces/{id}/regenerate` for it, the output names the new commit and `git pull --ff-only`, and the clone's files and `HEAD` are unchanged

#### Scenario: Already current
- **WHEN** the regeneration answers `changed` `false`
- **THEN** the output says the workspace is already up to date and the exit code is 0

#### Scenario: Switch persona
- **WHEN** `bob` runs `katalog workspace regenerate --persona beginner-coach --json`
- **THEN** the api receives `{"persona":"beginner-coach"}` and stdout is the api's workspace object with `changed`

#### Scenario: Outside a workspace
- **WHEN** a user runs `katalog workspace status` in a directory without `.katalog/workspace.json` in it or above it
- **THEN** the exit code is 1 and the message names `not_in_workspace`

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog workspace regenerate` in a clone of `bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and no regeneration is requested

