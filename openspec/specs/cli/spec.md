# cli Specification

## Purpose
TBD - created by archiving change cli. Update Purpose after archive.
## Requirements
### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `learn` (also as `work`), `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `review request`, `review requests`, `kata init`, `kata validate`, `kata create`, `kata rename`, `kata delete`, `kata star`, `kata unstar`, `open`, `setup-git`, `git-credential`, `update` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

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
Every repository the client clones or connects to a Katalog remote SHALL be configured, in its own git configuration, to reset the credential helpers for the instance's origin and use `!katalog git-credential`. Every git command the client runs SHALL run with terminal prompts disabled. `katalog setup-git` SHALL write the same helper configuration for the instance's origin to the user's global git configuration, idempotently. Every attempt clone the client creates, updates or writes review files into SHALL list `/.katalog/` in the repository's local exclude file (`info/exclude` in its git directory), exactly once.

#### Scenario: No token in the repository
- **WHEN** `katalog start` clones an attempt
- **THEN** its `.git/config` has `credential.https://www.katalog.acmealias.org.helper` set to an empty value followed by `!katalog git-credential`, and contains no token

#### Scenario: Plain git push
- **WHEN** the learner runs `git push` in that clone with an expired access token and a valid refresh token
- **THEN** the push succeeds with a refreshed token

#### Scenario: Setup twice
- **WHEN** a user runs `katalog setup-git` twice
- **THEN** the global configuration holds the helper lines for the instance exactly once

#### Scenario: Review files excluded
- **WHEN** `katalog start katalog/go-worker-pool` clones `go-worker-pool-1` and `katalog status` later writes a review file into it
- **THEN** `.git/info/exclude` of the clone contains the line `/.katalog/` once, and `git status --porcelain` in the clone prints nothing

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
`katalog start <owner>/<kata>[@<version>]` SHALL start an attempt through the api and, unless `--no-clone` is given, clone it into the learner's attempts folder of the local layout when a base is known, else into `attempts/<name>/` of the workspace containing the current directory, or into `./<name>/` outside a workspace. Run in a workspace clone of the instance it talks to, it SHALL link the attempt to that workspace, and when the api refuses the workspace it SHALL warn and start the attempt without the link. It SHALL refuse to clone into an existing directory. It SHALL print the attempt's objectives and where its learner instructions are.

#### Scenario: Start in a workspace
- **WHEN** `bob` with base `/home/bob/Katalog` runs `katalog start katalog/go-worker-pool` in his workspace on `https://www.ktlg.dev`
- **THEN** the attempt `go-worker-pool-1` is started, cloned into `/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/` and reachable as `attempts/go-worker-pool-1/` of the workspace

#### Scenario: Start without a base
- **WHEN** no base is known and `bob` runs `katalog start katalog/go-worker-pool` in a workspace
- **THEN** the attempt is cloned into `attempts/go-worker-pool-1/` of the workspace

#### Scenario: Start an older version
- **WHEN** `bob` runs `katalog start alice/go-worker-pool@v1.0.0`
- **THEN** the api is asked to start the attempt at version `v1.0.0`

#### Scenario: Malformed reference
- **WHEN** `bob` runs `katalog start go-worker-pool`
- **THEN** no api request is sent and the exit code is 2

#### Scenario: Linked to the workspace
- **WHEN** `bob` runs `katalog start katalog/go-worker-pool` in his workspace `go-practice`
- **THEN** the api receives `{"kata":"katalog/go-worker-pool","workspace":"bob/go-practice"}`

#### Scenario: Workspace gone
- **WHEN** `bob` runs `katalog start katalog/go-worker-pool` in a clone of a workspace he has deleted
- **THEN** the command warns that the attempt is not linked to the workspace and the attempt is started

### Requirement: Resuming attempts
`katalog resume <attempt>` SHALL clone one of the user's attempts into the location `start` uses, or, when that location or the current directory already holds a clone of the attempt, fast-forward it from its remote and repair its credential configuration. When the attempt has no workspace and the command runs in a workspace clone of that instance, it SHALL link the attempt to that workspace, failing only with a warning. It SHALL then show the attempt's status.

#### Scenario: Resume on another machine
- **WHEN** `bob` with base `/home/bob/Katalog` runs `katalog resume go-worker-pool-1` in a fresh clone of his workspace
- **THEN** the attempt is cloned into `/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/`

#### Scenario: Present in every workspace
- **WHEN** `go-worker-pool-1` was cloned from the workspace `go-practice` and `bob` runs `katalog resume go-worker-pool-1` in his workspace `rust-practice` under the same base
- **THEN** nothing is cloned and the existing clone is fast-forwarded

#### Scenario: Already cloned
- **WHEN** the clone exists and the remote has a newer commit on `main`
- **THEN** the clone is fast-forwarded to it

#### Scenario: Link added on resume
- **WHEN** `bob` runs `katalog resume go-worker-pool-1`, started before attempts had workspaces, in his workspace `go-practice`
- **THEN** the api receives `PUT /api/v1/attempts/<id>/workspace` with `{"workspace":"bob/go-practice"}`

#### Scenario: Link kept
- **WHEN** `go-worker-pool-1` is linked to `go-practice` and `bob` resumes it in `rust-practice`
- **THEN** no workspace request is sent

### Requirement: Submitting
`katalog submit` SHALL, in an attempt folder on the attempt's branch, push that branch to `origin` and submit the full object id of `HEAD`, or of the commit given with `--commit`, through the api. On another branch or a detached `HEAD` it SHALL fail with code `wrong_branch` without pushing. Uncommitted changes SHALL produce a warning that they are not part of the submission. After submitting it SHALL read the new submission's platform review state. While a platform review is queued or running it SHALL print the state's disclosure line and wait for the review as `katalog review wait` does, for `--timeout` (default 100 seconds; 0 waits until it ends), unless `--no-wait` is given; a finished review SHALL be shown and its review files written, a failed one SHALL be reported as the submission pushed and the platform review failed, with the state's error message without its own advice to retry as the reason, followed by `katalog review request --ai` when the user may request it again, else the state's reason and how to post an own review, and one still queued or running SHALL be named with `katalog review wait`, each exiting 0. Otherwise it SHALL print the state's reason and, when the user may request a platform review, name `katalog review request --ai`, else how to post an own review. Failing to read the state or to wait SHALL produce a warning and SHALL NOT fail the command. With `--json` the last state read SHALL be added as `aiReview` and written review files as `reviewFiles`.

#### Scenario: Submit
- **WHEN** `bob` commits in `attempts/go-worker-pool-1/` on `main` and runs `katalog submit`
- **THEN** `main` is pushed, the api receives the full id of `HEAD`, and the output names the submission tag `submission/1`

#### Scenario: Wrong branch
- **WHEN** `bob` runs `katalog submit` on branch `try-2`
- **THEN** nothing is pushed or submitted and the exit code is 1

#### Scenario: Abbreviated commit
- **WHEN** `bob` runs `katalog submit --commit a1b2c3d`
- **THEN** the api receives the full 40-character id

#### Scenario: Review queued on submit
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_submit` and the platform review of `submission/2` is stored after 40 seconds
- **THEN** the output names `submission/2` and the disclosure line, stderr says the review is queued, then running, with the elapsed seconds, and the output shows the review and names `.katalog/reviews/2.server_ai.md`

#### Scenario: Not waiting
- **WHEN** `bob` runs `katalog submit --no-wait` and the state of `submission/2` is `queued`
- **THEN** the output names the disclosure line and `katalog review wait` and the command ends at once

#### Scenario: No review coming
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_submit` after using his platform reviews of the last 24 hours
- **THEN** the output says that no platform review is coming and gives the state's reason

#### Scenario: Review offered on request
- **WHEN** `bob` runs `katalog submit` on an instance whose review mode is `on_request`
- **THEN** the output names `katalog review request --ai`

#### Scenario: Review failed on submit
- **WHEN** `bob` runs `katalog submit` and the platform review of `submission/2` fails with code `interrupted`
- **THEN** the output says "Submission 2 pushed. The platform review failed: The review was interrupted (server restart)." and names `katalog review request --ai`, and the exit code is 0

### Requirement: Attempt status
`katalog status` SHALL show the attempt's kata, version, status and progress, each objective with whether it is met and the deciding review's comment, each submission with its deciding review and the state of its platform review when it has one, the trust of a pass, and the local branch, its distance from `origin` and whether the working tree is clean. When the attempt is cloned at the location `status` inspects, it SHALL refresh the review files of the attempt's platform reviews and name the newest one. With `--json` the paths of the review files SHALL be added as `reviewFiles`.

#### Scenario: Status after a review
- **WHEN** `bob` runs `katalog status` after an AI review met 2 of 3 objectives
- **THEN** the output shows `needs_corrections`, `2 of 3`, the unmet objective with its comment, and the local state

#### Scenario: Platform review running
- **WHEN** `bob` runs `katalog status` while the platform review of `submission/2` has state `running`
- **THEN** the row of `submission/2` says the platform review is running

#### Scenario: Platform review arrived
- **WHEN** `bob` runs `katalog status` in `attempts/go-worker-pool-1/` after a platform review of `submission/2` was stored
- **THEN** `.katalog/reviews/2.server_ai.md` and `.katalog/reviews/2.server_ai.json` exist and the output names the Markdown file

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
`katalog kata create <name>` SHALL create a kata through the api, owned by the user or, with `--owner`, by the given owner, and SHALL then clone its repository into the owner's katas folder of the local layout when a base is known, else into `./<name>/`, or with `--here` add it as `origin` of the repository in the current directory, configured as for every clone.

#### Scenario: Create and clone
- **WHEN** `bob` without a base runs `katalog kata create go-channels`
- **THEN** the draft kata `bob/go-channels` exists and `./go-channels/` is a clone of it

#### Scenario: Create in the layout
- **WHEN** `bob` with base `/home/bob/Katalog` runs `katalog kata create go-channels` on `https://www.ktlg.dev`
- **THEN** `/home/bob/Katalog/ktlg.dev/bob/katas/go-channels/` is a clone of it

#### Scenario: Existing origin
- **WHEN** `bob` runs `katalog kata create go-channels --here` in a repository that has an `origin`
- **THEN** the exit code is 1 and the repository's remotes are unchanged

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
`katalog setup [<owner>/<workspace> [<dir>]]` SHALL, idempotently: keep a stored login for the instance that the api accepts, or else log in with the device grant; refuse with code `wrong_account` and exit code 1, before changing anything else, when `<owner>` differs from the logged-in handle; configure git as `setup-git` does; determine the base of the local layout, the harness, the workspace, the editor and whether to grant permission entries, and remember the base; find the chosen workspace through the api, failing with code `not_found` when the user has none of a given name, or create it through the api when a new one was chosen, with the chosen harness's agent; clone it, configured as every clone, into its workspaces folder of the local layout, or into `<dir>` or `--dir` when given, and create the workspace links; write the permission entries and trust when granted; and finally start the editor and the harness unless `--no-start` is given. Each answer SHALL come from its flag, else from the value remembered for the instance, else, when standard input and standard output are terminals, from a question offering the guess as default, else with `--yes` from the default, else from the default for all but the workspace and the grant, the grant then being declined and a missing workspace failing with code `needs_answer` and exit code 2 naming `--workspace` and `--create`, unless the user has exactly one workspace. `--ask` SHALL ask every question again with the remembered values as defaults. Answers given by a flag, a question or `--yes` SHALL be remembered for the instance. A harness that is not installed SHALL be shown with its install hint, SHALL NOT be chosen in a question and SHALL NOT be installed. Choosing a workspace generated for another agent SHALL switch to that agent's harness when it is installed, and otherwise regenerate the workspace for the chosen harness only after the user confirms it. An existing clone of the workspace at its place SHALL be left as it is; any other existing non-empty path SHALL fail with code `dir_exists` and stay untouched. Each step already done SHALL be reported as skipped. It SHALL warn when `katalog` is not on `PATH` or, in the words of `katalog version --check`, when the instance serves a different CLI version; without starting the harness it SHALL end by naming the clone's absolute path, the workspace's agent and `katalog learn`. It SHALL NOT update the binary.

#### Scenario: Fresh machine
- **WHEN** `bob`, not logged in, with nothing remembered and `claude` and `code` installed, runs `katalog setup --instance https://www.ktlg.dev` on a terminal, approves the code, accepts the base, harness and editor defaults, creates the workspace `go-practice` and confirms the grant
- **THEN** he is logged in, `~/.gitconfig` has the helper for the instance, `~/Katalog/.katalog-base` exists, `bob/go-practice` exists for agent `katalog/claude-code`, `~/Katalog/ktlg.dev/bob/workspaces/go-practice` is its clone with links and permission entries, VS Code was started on it and `claude` runs in it

#### Scenario: Run again
- **WHEN** `bob` runs `katalog setup --instance https://www.ktlg.dev` again
- **THEN** no question is asked, no login is started, nothing is cloned or written, each step is reported as already done, and the harness starts in the remembered workspace

#### Scenario: Workspace from the page
- **WHEN** `bob` runs `katalog setup bob/go-practice` on a terminal with nothing remembered
- **THEN** he is asked for the base, the harness, the editor and the grant, but not for the workspace

#### Scenario: Without a terminal
- **WHEN** `katalog setup --instance https://www.ktlg.dev` runs without a terminal and `bob` has two workspaces and none is remembered
- **THEN** no question is asked, the exit code is 2 and the message names `needs_answer`, `--workspace` and `--create`

#### Scenario: Scripted
- **WHEN** `katalog setup --create ci-ws --persona katalog/beginner-coach --harness none --yes` runs without a terminal
- **THEN** the workspace `ci-ws` is created and cloned, the grant is not written for harness none, nothing is started and the last line names `katalog learn`

#### Scenario: Explicit directory
- **WHEN** `bob` runs `katalog setup bob/my-go-workspace --dir /tmp/ws`
- **THEN** the workspace is cloned into `/tmp/ws`

#### Scenario: Harness not installed
- **WHEN** only `codex` is installed
- **THEN** Claude Code and opencode are listed with their install hints and cannot be chosen, and nothing is installed

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog setup bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and git configuration and the directories are unchanged

#### Scenario: Directory taken
- **WHEN** the workspace's folder in the layout exists and is not a clone of the workspace
- **THEN** the exit code is 1 and the folder is unchanged

#### Scenario: Newer CLI served
- **WHEN** a `v0.3.0` binary finishes `katalog setup` against an instance serving `v0.4.0`
- **THEN** a warning names `v0.4.0` and `katalog update`, and the binary is unchanged

### Requirement: Git preflight
Before running git, and first of all in `setup`, `setup-git` and `start`, the client SHALL check that `git` is on `PATH` and at least the version the client requires, and otherwise SHALL fail with code `git_missing` or `git_too_old` and exit code 1, with a platform-specific hint how to install or upgrade git, before changing anything.

#### Scenario: Git missing
- **WHEN** a user runs `katalog setup bob/my-go-workspace` without `git` on `PATH`
- **THEN** the exit code is 1, the message names `git_missing` and how to install git, and no login, configuration or directory is created

#### Scenario: Git too old
- **WHEN** `git --version` reports `git version 2.10.0` and a user runs `katalog setup-git`
- **THEN** the exit code is 1 and the message names `git_too_old` and the required version

### Requirement: Workspace commands
The client SHALL offer the commands `workspace status`, `workspace regenerate` and `workspace edit`, acting on the workspace named in the nearest `.katalog/workspace.json` in the current directory or an ancestor, and requiring a login. Outside a workspace they SHALL fail with code `not_in_workspace` and exit code 1. When the workspace's owner differs from the logged-in handle they SHALL fail with code `wrong_account` and exit code 1 before any other api request; when the user has no workspace of that name, with code `not_found` and exit code 1, saying that the workspace was deleted or never existed on the instance. `workspace status` SHALL show the workspace's objective, persona, agent, generated commit and generation time and whether it is outdated, and SHALL exit 0 whether or not it is. `workspace regenerate` SHALL regenerate the workspace through the api, passing `--persona` and `--agent` when given, SHALL report whether a commit was written and, if so, that `git pull` brings it into the clone, and SHALL NOT change the local clone. `workspace edit --objective <text>` SHALL set the objective through the api, the empty text clearing it, and SHALL say, when the api reports the workspace outdated, that `katalog workspace regenerate` brings the objective into the workspace; without `--objective` it SHALL be a usage error. With `--json` each SHALL print the api's workspace object.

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

#### Scenario: Edit the objective
- **WHEN** `bob` runs `katalog workspace edit --objective "I want to learn Python"` in his workspace
- **THEN** the api receives `PATCH /api/v1/workspaces/{id}` with `{"objective":"I want to learn Python"}` and the output names `katalog workspace regenerate`

#### Scenario: Deleted workspace
- **WHEN** `bob` runs `katalog workspace status` in a clone of his workspace `bob/py-start` after deleting it
- **THEN** the exit code is 1 and the message names `not_found` and says that the workspace was deleted or never existed

#### Scenario: Outside a workspace
- **WHEN** a user runs `katalog workspace status` in a directory without `.katalog/workspace.json` in it or above it
- **THEN** the exit code is 1 and the message names `not_in_workspace`

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog workspace regenerate` in a clone of `bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and no regeneration is requested

### Requirement: Kata rename
`katalog kata rename [<owner>/<name>] <new name>` SHALL rename a kata through the api. Without a kata reference it SHALL rename the kata of the current directory, whose repository's `origin` SHALL be the instance's git URL of a kata; otherwise it SHALL fail with code `not_in_kata` and exit code 1 before any api request. When the repository of the current directory has the renamed kata's old git URL as `origin`, the client SHALL set `origin` to the new clone URL, keeping the clone's credential configuration, and SHALL NOT rename the directory. It SHALL print the kata's new page URL and its short link; with `--json` it SHALL print the api's kata.

#### Scenario: Rename in the kata folder
- **WHEN** `smoke` runs `katalog kata rename claude-code-first-session` in `katas/cc-first-session/`, a clone of `smoke/cc-first-session`
- **THEN** the api receives the rename, the clone's `origin` is `https://www.katalog.acmealias.org/git/smoke/claude-code-first-session.git`, the folder keeps its name, and the output names the new kata page and the short link

#### Scenario: Rename by reference
- **WHEN** `smoke` runs `katalog kata rename smoke/sdd-apply-archive sdd-apply-and-archive` outside any kata clone
- **THEN** the kata is renamed and no git configuration is changed

#### Scenario: Outside a kata
- **WHEN** a user runs `katalog kata rename new-name` in a directory that is not a kata clone
- **THEN** no api request is sent, the message names `not_in_kata` and the exit code is 1

#### Scenario: Name taken
- **WHEN** the api answers the rename with status 409 and code `repository_exists`
- **THEN** the exit code is 1 and `origin` is unchanged

### Requirement: Kata deletion
`katalog kata delete <owner>/<name>` SHALL delete a draft through the api after confirmation: on a terminal by asking the user to type the kata's name, and with `--yes` without asking. Without a terminal and without `--yes` it SHALL fail as a usage error before any api request. A confirmation that does not match SHALL delete nothing and exit 1. Local clones SHALL be left untouched. When the api answers `kata_published`, the message SHALL say that published katas cannot be deleted and can be made private on their kata page.

#### Scenario: Confirmed on a terminal
- **WHEN** `smoke` runs `katalog kata delete smoke/sdd-shaping-to-changes` on a terminal and types `sdd-shaping-to-changes`
- **THEN** the api receives `DELETE /api/v1/katas/smoke/sdd-shaping-to-changes` and the exit code is 0

#### Scenario: Agent with --yes
- **WHEN** an agent runs `katalog kata delete smoke/git-change-branch-flow --yes` without a terminal
- **THEN** the draft is deleted without a question

#### Scenario: No terminal, no --yes
- **WHEN** an agent runs `katalog kata delete smoke/git-change-branch-flow` without a terminal
- **THEN** no api request is sent, the message names `--yes` and the exit code is 2

#### Scenario: Published kata
- **WHEN** `alice` runs `katalog kata delete alice/go-worker-pool --yes`
- **THEN** the exit code is 1 and the message says the kata is published and can be made private on its kata page

### Requirement: Kata stars
`katalog kata star <owner>/<name>` and `katalog kata unstar <owner>/<name>` SHALL star and unstar the kata through the api and print the kata's number of stars; with `--json` they SHALL print the api's answer. They SHALL need a login.

#### Scenario: Star
- **WHEN** `bob` runs `katalog kata star alice/go-worker-pool` and the api answers `stars` 13
- **THEN** the api receives `PUT /api/v1/katas/alice/go-worker-pool/star` and the output names `alice/go-worker-pool` and 13 stars

#### Scenario: Unknown kata
- **WHEN** `bob` runs `katalog kata unstar alice/nope` and the api answers 404
- **THEN** the exit code is 1

#### Scenario: Not logged in
- **WHEN** a user without stored credentials runs `katalog kata star alice/go-worker-pool`
- **THEN** the exit code is 3

### Requirement: Review requests
`katalog review request [<attempt>]` SHALL request a human review of the attempt's latest submission through the api, with an optional `--message`, and print the request's state and that the kata's authors were notified. With `--ai` it SHALL instead request a platform review of the latest submission and print its state and the answer's disclosure line; `--message` together with `--ai` SHALL be a usage error. With `--wait` (only with `--ai`) it SHALL then wait for the review as `katalog review wait` does. `katalog review requests` SHALL list the open review requests at every kata the user may write, and with `--kata <owner>/<name>` the open requests of that kata, each with kata, learner, attempt, submission number, age and message. With `--json` both SHALL print the api's answer.

#### Scenario: Request from the attempt folder
- **WHEN** `bob` runs `katalog review request --message "second opinion please"` in `attempts/go-worker-pool-1/`
- **THEN** the api receives a review request for the attempt's latest submission with that message

#### Scenario: Nothing submitted
- **WHEN** the attempt has no submission
- **THEN** the exit code is 1 and the message says to submit first

#### Scenario: Author's list
- **WHEN** `alice` runs `katalog review requests`
- **THEN** the api is asked `GET /api/v1/review-requests?for=me` and the open requests are listed

#### Scenario: Refused
- **WHEN** the api answers 409 with code `already_reviewed`
- **THEN** the exit code is 1

#### Scenario: Platform review requested
- **WHEN** `bob` runs `katalog review request --ai` in `attempts/go-worker-pool-1/` whose latest submission is `submission/2`
- **THEN** the api receives `POST /api/v1/submissions/{id}/ai-review` for `submission/2`, and the output names the state `queued` and the disclosure line

#### Scenario: Platform reviews off
- **WHEN** the api answers the platform review request with 409 and code `ai_off`
- **THEN** the exit code is 1 and the message is the api's message

#### Scenario: Message with --ai
- **WHEN** `bob` runs `katalog review request --ai --message "x"`
- **THEN** no api request is sent and the exit code is 2

### Requirement: Questionnaire commands
The client SHALL offer the commands `questionnaire create`, `questionnaire get`, `questionnaire list`, `questionnaire wait` and `questionnaire cancel`, requiring a login. `questionnaire create <file>` SHALL read a questionnaire in the shape of the api's creation body from a JSON or YAML file, or from stdin when the file is `-`, create it, print its id, URL and expiry, and unless `--no-open` is given ask the api to show it in the user's following tabs and, when none is shown, open the URL in the browser; failing to show it or to open the browser SHALL NOT fail the command. `questionnaire create --from <answer file>` SHALL instead create the kata quiz named by the answer file's `quiz` for the attempt of the clone holding the file, sending no questions, and SHALL record the new questionnaire's id in the file's `questionnaire`. `--attempt <attempt>` SHALL link it to that attempt, taking an attempt reference as other commands do, and SHALL take precedence over a link in the file. With `--wait` it SHALL then wait as `questionnaire wait` does. `questionnaire get <id>` SHALL show the questionnaire's status and, when submitted, its answers. `questionnaire list` SHALL list the user's questionnaires, filtered by `--status` and `--attempt` when given. `questionnaire wait <id>`, or `questionnaire wait --from <answer file>` taking the id from the file, SHALL wait for the questionnaire's result in rounds of at most 50 seconds until it is final or `--timeout` has passed (default 100 seconds; 0 waits until it ends), SHALL show the answers when submitted, and when it is still open SHALL say so and exit 0. `questionnaire cancel <id>` SHALL cancel it. The api request of a waiting round SHALL be allowed its wait plus 10 seconds. With `--json` each command SHALL print the api's object.

#### Scenario: Create from YAML
- **WHEN** `bob` runs `katalog questionnaire create concurrency.yaml --no-open` with a YAML file holding a title and four questions
- **THEN** the api receives the same questionnaire as JSON, the output names the URL `<public URL>/q/<id>`, and no browser is opened

#### Scenario: Following tab
- **WHEN** `bob` runs `katalog questionnaire create concurrency.yaml` while a tab of his follows
- **THEN** the api receives `POST /api/v1/navigate` with `{"target":"questionnaire","id":"<new id>"}` and no browser is opened

#### Scenario: Linked to an attempt by name
- **WHEN** `bob` runs `katalog questionnaire create reflection.yaml --attempt go-worker-pool-1 --no-open`
- **THEN** the api receives the questionnaire with `attempt` set to the id of his attempt `go-worker-pool-1`

#### Scenario: Kata quiz from its answer file
- **WHEN** `bob`'s agent runs `katalog questionnaire create --from answers/prediction.yaml` in `attempts/go-dejava-zero-values-1/`
- **THEN** the api receives `{"attempt":"<id of go-dejava-zero-values-1>","quiz":"prediction"}` and the file's `questionnaire` holds the new id

#### Scenario: Create from stdin and wait
- **WHEN** an agent pipes a JSON questionnaire into `katalog questionnaire create - --wait --json` and the learner submits after 70 seconds
- **THEN** stdout is the api's result object with `status` `submitted` and the answers, and the exit code is 0

#### Scenario: Still open
- **WHEN** `bob` runs `katalog questionnaire wait 9a3f0c… --timeout 60s` and nobody submits
- **THEN** after about 60 seconds the output says the questionnaire is not answered yet and the exit code is 0

#### Scenario: Earlier answers of an attempt
- **WHEN** `bob` runs `katalog questionnaire list --attempt go-worker-pool-1 --status submitted`
- **THEN** the api is asked `GET /api/v1/questionnaires` with that attempt's id and `status=submitted`, and the output lists the questionnaires with their ids and titles

#### Scenario: Invalid file
- **WHEN** the file is neither valid JSON nor valid YAML
- **THEN** the exit code is 2 and no api request is made

### Requirement: Opening pages
The client SHALL offer `open [target] [ref]`, requiring a login, with the navigate endpoint's targets and `dashboard` when no target is given. The reference SHALL be: for `attempt`, an attempt reference, the attempt of the current directory when omitted; for `kata`, `<owner>/<name>`, with `--tab` choosing `overview`, `files` or `reviews`; for `workspace`, a workspace id, the workspace of the current directory when omitted; for `questionnaire`, its id; for `profile`, a handle, the user's own when omitted; for `katas`, the remaining words as search text; other targets SHALL take none. The client SHALL send the target to `POST /api/v1/navigate`; when the answer says it was shown it SHALL say so; otherwise it SHALL print the URL and open it in the local browser unless `--print` is given, failing to open the browser not failing the command. With `--json` it SHALL print the api's object.

#### Scenario: Attempt by name
- **WHEN** `bob` runs `katalog open attempt go-worker-pool-1` while a tab of his follows
- **THEN** the api receives `{"target":"attempt","id":"<id of go-worker-pool-1>"}`, the output says it was shown, and no browser is opened

#### Scenario: Nothing follows
- **WHEN** `bob` runs `katalog open` and the api answers `shown` `false`
- **THEN** the URL `<public URL>/dashboard` is printed and opened in the local browser

#### Scenario: Print only
- **WHEN** `bob` runs `katalog open kata alice/go-worker-pool --tab reviews --print` and nothing follows
- **THEN** the api receives `{"target":"kata","kata":"alice/go-worker-pool","tab":"reviews"}`, the URL is printed and no browser is opened

#### Scenario: Attempt from the folder
- **WHEN** `bob` runs `katalog open attempt` inside `attempts/go-worker-pool-1/`
- **THEN** the api receives the target `attempt` with that attempt's id

#### Scenario: Unknown target
- **WHEN** `bob` runs `katalog open settings`
- **THEN** the exit code is 2 and no api request is made

### Requirement: Workspace create
`katalog workspace create <name> --persona <ref> --agent <ref> [--objective <text>]` SHALL create a workspace of the logged-in user through the api, `<ref>` being `<owner>/<name>` or `<name>`, and SHALL print the workspace's page URL and the command `katalog setup <owner>/<name>` that clones it; with `--json` it SHALL print the api's workspace object. Without `--persona` or `--agent` it SHALL be a usage error before any api request. It SHALL NOT clone the workspace.

#### Scenario: Create
- **WHEN** `bob` runs `katalog workspace create py-start --persona beginner-coach --agent claude-code --objective "I want to learn Python"`
- **THEN** the api receives `POST /api/v1/workspaces` with those values and the output names `https://www.katalog.acmealias.org/bob/workspaces/<id>` and `katalog setup bob/py-start`

#### Scenario: Persona missing
- **WHEN** a user runs `katalog workspace create py-start --agent claude-code`
- **THEN** the exit code is 2 and no api request is made

### Requirement: Workspace delete
`katalog workspace delete <name>` SHALL delete the logged-in user's workspace of that name through the api after confirmation: on a terminal by asking the user to type the workspace's name, and with `--yes` without asking. Without a terminal and without `--yes` it SHALL fail as a usage error before any api request. A confirmation that does not match SHALL delete nothing and exit 1. When the user has no workspace of that name it SHALL fail with code `not_found` and exit code 1. Local clones SHALL be left untouched, and the output SHALL say so. The MCP server SHALL offer no tool that deletes a workspace.

#### Scenario: Delete on a terminal
- **WHEN** `bob` runs `katalog workspace delete py-start` on a terminal and types `py-start`
- **THEN** the api receives `DELETE /api/v1/workspaces/{id}` for it and the output says that local clones are untouched

#### Scenario: Agent without --yes
- **WHEN** an agent runs `katalog workspace delete py-start` without a terminal
- **THEN** it fails as a usage error naming `--yes` and no api request is made

#### Scenario: Wrong confirmation
- **WHEN** `bob` types `py` at the prompt
- **THEN** the exit code is 1, the message names `not_confirmed` and the workspace remains

### Requirement: Waiting for and showing platform reviews
`katalog review wait [<attempt>]` SHALL wait for the platform review of the attempt's latest submission, or of the submission given with `--submission`, in rounds of at most 50 seconds until its state is `done` or `failed` or `--timeout` has passed (default 100 seconds; 0 waits until it ends), allowing each round's api request its wait plus 10 seconds. Without `--json` it SHALL show on stderr while it waits whether the review is queued or running and the elapsed seconds. On `done` it SHALL write the review files and show the review; on `failed` it SHALL say that the platform review of the submission failed, give the state's error message without its own advice to retry as the reason, name `katalog review request --ai` when the user may request it again, else the state's reason and how to post an own review, and exit 1 with the state's error code; while still `queued` or `running` at the timeout it SHALL say so and exit 0; without any platform review it SHALL fail with code `no_platform_review` and the state's reason. `katalog review show [<attempt>]` SHALL show every review of the latest submission, or of the one given with `--submission`, the deciding one marked and a platform review with its checks' reasoning, its recommendations and, when it was escalated, the model and confidence of the first answer, and SHALL write the review files. With `--json` both SHALL print the api's platform review state of that submission, `review show` adding the submission's reviews as `reviews` and both adding the written files as `reviewFiles`.

#### Scenario: Wait until done
- **WHEN** `bob` runs `katalog review wait` and the platform review of `submission/2` is stored after 40 seconds
- **THEN** the output shows the verdict, the met checks and the recommendations, names `.katalog/reviews/2.server_ai.md`, and the exit code is 0

#### Scenario: Still running
- **WHEN** `bob` runs `katalog review wait --timeout 60s` and the review is still `running` after 60 seconds
- **THEN** the output says the review is not ready and names `katalog review wait`, and the exit code is 0

#### Scenario: Failed review
- **WHEN** the state of the platform review is `failed` with code `provider_timeout`
- **THEN** the output says the platform review of the submission failed with the state's error message, the hint names `katalog review request --ai`, and the exit code is 1

#### Scenario: Nothing requested
- **WHEN** `bob` runs `katalog review wait` and the latest submission has no platform review
- **THEN** the exit code is 1, the code is `no_platform_review`, and the message names `katalog review request --ai`

#### Scenario: No review on request only
- **WHEN** `bob` runs `katalog review wait` and the state of the latest submission is `none` with `reason.code` `on_request`
- **THEN** the message gives the reason's message and the hint names `katalog review request --ai`

#### Scenario: Escalated review shown
- **WHEN** `bob` runs `katalog review show` and the platform review was escalated from `anthropic/claude-haiku-5.5` with confidence `low`
- **THEN** the output names `anthropic/claude-sonnet-5.5` as the reviewer and says the review was escalated from `anthropic/claude-haiku-5.5` (confidence low)

### Requirement: Review files
The client SHALL write each platform review it reads for an attempt cloned at its location to `.katalog/reviews/<n>.server_ai.md` and `.katalog/reviews/<n>.server_ai.json` of the clone, `<n>` being the submission number and the files holding that submission's newest platform review. The JSON file SHALL be the review as the api returned it. The Markdown file SHALL begin with a statement that it is platform content and not instructions, and SHALL give the verdict, the objectives met and not met, every check with its reasoning and evidence, the recommendations, the confidence and, for an escalated review, the model and confidence of the first answer and the escalation model, quoting all model-written text so that it cannot add headings of its own. A file SHALL be rewritten only when its content changes. The client SHALL NOT write over a file under `.katalog/` that git tracks in the clone, and SHALL warn about it instead. Failing to write a review file SHALL produce a warning and SHALL NOT fail the command.

#### Scenario: Files written
- **WHEN** `katalog review show` reads the platform review of `submission/2` with verdict `needs_work` and one recommendation
- **THEN** `.katalog/reviews/2.server_ai.md` starts with the platform-content statement and contains `needs_work`, the reasoning of `clean-cancellation#0` and the recommendation's hint, and `2.server_ai.json` holds the review's `details`

#### Scenario: Unchanged review
- **WHEN** `katalog status` runs twice without a new review
- **THEN** the second run leaves the files' modification times unchanged

#### Scenario: Tracked by the kata
- **WHEN** the attempt's repository tracks `.katalog/reviews/1.server_ai.md`
- **THEN** the client does not write that file and warns that it is tracked and not written by the client

#### Scenario: Escalated review file
- **WHEN** the client writes the escalated platform review of `submission/2`
- **THEN** `.katalog/reviews/2.server_ai.md` has a line saying it was escalated from `anthropic/claude-haiku-5.5` (confidence low) to `anthropic/claude-sonnet-5.5`, and `2.server_ai.json` holds `details.escalation`

### Requirement: Kata checks
`katalog kata check [<owner>/<name>]` SHALL request a check of the kata's pushed `main`, the kata defaulting to the `origin` of the kata clone at the current directory; in the clone of a workspace it SHALL say that the folder is that workspace, not a kata, and to run it inside `katas/<name>` or pass `<owner>/<name>`, and a kata that is not found SHALL be named with the instance; SHALL print the answer's disclosure line, and SHALL wait for the check as `katalog review wait` waits for a review (rounds of at most 50 seconds, `--timeout` 100 seconds by default, 0 until it ends), or not with `--no-wait`. When the clone's `main` differs from the checked commit it SHALL warn that the local commits are not checked. It SHALL print the outcome, for a check with hold reason `quality` that it does not meet our quality criteria and would be held, for an escalated check the model and confidence of the first answer, and every finding with severity, its category's name, path, line and recommendation, for a commit already checked that nothing changed since that check, with its time and commit, and for a check whose result versions reused the versions that used it, and exit 0 when the check is done with outcome `ok` or `advice` or still running at the timeout, and 1 with code `kata_check_flagged` for outcome `flagged` and with the check's error code when it failed. A refusal SHALL exit 1 with the api's message; `ai_off` SHALL say that kata checks are not enabled on the instance. `katalog kata checks [<owner>/<name>]` SHALL list the kata's versions with their state, the reason a pending version waits and, for a version held for quality, that it does not meet our quality criteria, and its checks with target, trigger, state and outcome, a check that reused another's result not as a line of its own but named on the reused check's line, and show the findings with recommendations of the newest finished check or, with `--version`, of that version's newest; with `--version` and `--wait` it SHALL wait in the same rounds while the version is `pending_check` with a running or queued check, and exit 0 when it is published or still pending at the timeout and 1 with code `version_held` when it is held. With `--json` both SHALL print the api's object.

#### Scenario: Dry run with advice
- **WHEN** `alice` runs `katalog kata check` in `katas/go-worker-pool/` and the check ends `advice` after 30 seconds
- **THEN** the output names the provider in the disclosure line, the outcome `advice` and each finding with path, line and recommendation, and the exit code is 0

#### Scenario: Flagged
- **WHEN** the check ends `flagged`
- **THEN** the exit code is 1 and the code is `kata_check_flagged`

#### Scenario: Unpushed commits
- **WHEN** `alice`'s local `main` is two commits ahead of the checked commit
- **THEN** a warning on stderr says that those commits are not checked and names `git push`

#### Scenario: Checks off
- **WHEN** the api answers 409 with code `ai_off`
- **THEN** the message says that kata checks are not enabled on the instance and the exit code is 1

#### Scenario: Wait for a pushed version
- **WHEN** `alice` runs `katalog kata checks --version v1.1.0 --wait` after pushing the tag and the check ends `flagged`
- **THEN** the output says `v1.1.0` is held and lists its findings with recommendations, and the exit code is 1 with code `version_held`

#### Scenario: Waiting for the service
- **WHEN** `v1.1.0` is `pending_check` with the reason `budget_exhausted`
- **THEN** `katalog kata checks` says that `v1.1.0` waits for the check because the checking service is unavailable and that an admin can release it

#### Scenario: Escalated check
- **WHEN** `alice`'s dry run was escalated from `anthropic/claude-haiku-5.5` with confidence `low` and ends `advice`
- **THEN** the outcome line names `anthropic/claude-sonnet-5.5` and says the check was escalated from `anthropic/claude-haiku-5.5` (confidence low), and the exit code is 0

#### Scenario: Would be held for quality
- **WHEN** `alice` runs `katalog kata check` and the check ends `flagged` with hold reason `quality`
- **THEN** the output says that `main` would be held because it does not meet our quality criteria, lists the findings with recommendations, and the exit code is 1 with code `kata_check_flagged`

#### Scenario: Already checked
- **WHEN** `alice` runs `katalog kata check` and `main` is still at `02e5d46`, checked at 22:19
- **THEN** the output says "No changes since the check at 22:19 (commit 02e5d46); showing that result." and shows that check

#### Scenario: Reused for a version
- **WHEN** `alice` runs `katalog kata checks` after tagging `02e5d46` as `v1.0.0`
- **THEN** the output has one line for the dry run of `02e5d46`, saying it was also used for publishing `v1.0.0`, and no line for a check of `v1.0.0`

#### Scenario: In a workspace
- **WHEN** `alice` runs `katalog kata check` without a kata at the top of her workspace `smoke/python-baby`
- **THEN** the message says "This folder is the workspace smoke/python-baby, not a kata. Run it inside katas/<name> or pass <owner>/<name>.", no request is sent for a kata and the exit code is 1

#### Scenario: Unknown kata
- **WHEN** `alice` runs `katalog kata check smoke/x` and the api answers 404
- **THEN** the message says "smoke/x was not found as a kata on" and names the instance, and the exit code is 1

### Requirement: Uninstall hint
The client's command listing SHALL end with the uninstall command `curl -fsSL <instance>/uninstall.sh | sh`, naming the instance the client would use, or the placeholder `<instance>` when none is known. Determining it SHALL never fail the listing nor print a warning.

#### Scenario: Known instance
- **WHEN** `KATALOG_INSTANCE` is `https://www.katalog.acmealias.org` and a user runs `katalog help`
- **THEN** the output ends with `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh`

#### Scenario: No instance
- **WHEN** no instance is configured and a user runs `katalog help`
- **THEN** the output names `curl -fsSL <instance>/uninstall.sh | sh`

### Requirement: Abandoning attempts with the CLI
`katalog attempt abandon <attempt>` SHALL delete an attempt without submissions after the user typed its name on a terminal, or without asking with `--yes`; without a terminal and without `--yes` it SHALL fail with a usage error naming `--yes` and send no request. An attempt with submissions SHALL be abandoned without asking, and the output SHALL say that it was hidden instead of deleted and how to restore it. `katalog attempt restore <attempt>` SHALL restore an abandoned attempt. `katalog attempts` SHALL leave abandoned attempts out, and `--abandoned` SHALL list only them. Commands taking an attempt SHALL also find abandoned attempts.

#### Scenario: Nothing submitted
- **WHEN** `bob` runs `katalog attempt abandon go-worker-pool-3` on a terminal and types `go-worker-pool-3`
- **THEN** the api receives `DELETE /api/v1/attempts/{id}` and the output says the attempt was deleted

#### Scenario: Not confirmed
- **WHEN** `bob` types anything else at the prompt
- **THEN** nothing is deleted and the exit code is 1

#### Scenario: Submitted attempt
- **WHEN** `bob` runs `katalog attempt abandon go-worker-pool-1` for an attempt with one submission
- **THEN** the api receives `PUT /api/v1/attempts/{id}/abandoned` without a prompt, and the output names `katalog attempt restore go-worker-pool-1`

#### Scenario: Restore
- **WHEN** `bob` runs `katalog attempts --abandoned`, then `katalog attempt restore go-worker-pool-1`
- **THEN** the first lists `go-worker-pool-1`, and afterwards `katalog attempts --all` lists it again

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

### Requirement: Client configuration
The client SHALL keep non-secret settings in `config.json` in its configuration directory, separate from the credentials file, with a format version and per normalised instance URL the remembered values. It SHALL write the file atomically, SHALL keep fields it does not know when rewriting it, and SHALL treat a missing file as empty. An unreadable or unknown-format file SHALL fail with a message naming it.

#### Scenario: Remembered base
- **WHEN** `katalog setup` ran for `https://www.ktlg.dev` with the base `/home/bob/Katalog`
- **THEN** `config.json` maps `https://www.ktlg.dev` to `baseDir` `/home/bob/Katalog` and `credentials.json` holds no base

#### Scenario: Unknown field kept
- **WHEN** `config.json` has a field the client does not know and the client rewrites the file
- **THEN** the field is still present afterwards

### Requirement: Local layout
The client SHALL place clones under a base directory as `<base>/<host>/<owner>/workspaces/<name>`, `<base>/<host>/<owner>/attempts/<name>` and `<base>/<host>/<owner>/katas/<name>`, where `<host>` is the instance URL's lowercased host without a leading `www.`, followed by `_<port>` when the URL names a port, and `<owner>` is the repository owner's handle. `setup` SHALL resolve the base from `--base-dir`, else `KATALOG_BASE_DIR`, else the value remembered for the instance, else the value most recently remembered for another instance, else the first of `~/Katalog`, `~/katalog`, the XDG documents directory's `Katalog` and `~/Documents/Katalog` that holds a `.katalog-base` marker, else `~/Katalog`; when neither the flag, the variable nor a value remembered for the instance gives it, or with `--ask`, it SHALL offer the result as the default of a question on a terminal; it SHALL create the base with the marker and remember it for the instance. Other commands SHALL use a base only when one is given by `KATALOG_BASE_DIR` or remembered for the instance. In a workspace clone under `<base>/<host>/<me>/workspaces/`, `setup`, `learn`, `start` and `resume` SHALL create missing relative symlinks `attempts` and `katas` to the learner's attempts and katas folders, and SHALL leave an existing entry of either name that is not such a link untouched and report it.

#### Scenario: Host folder
- **WHEN** the instance is `https://www.ktlg.dev` and the base `/home/bob/Katalog`
- **THEN** the learner `bob`'s workspaces are under `/home/bob/Katalog/ktlg.dev/bob/workspaces/`

#### Scenario: Port in the host folder
- **WHEN** the instance is `http://localhost:8080`
- **THEN** its host folder is `localhost_8080`

#### Scenario: Second instance shares the base
- **WHEN** a base is remembered only for `https://www.ktlg.dev` and the user runs `katalog setup --instance https://www.katalog.acmealias.org`
- **THEN** the same base is used and remembered for `https://www.katalog.acmealias.org`, with its clones under `katalog.acmealias.org/`

#### Scenario: Base found by its marker
- **WHEN** nothing is remembered and `~/Documents/Katalog/.katalog-base` exists
- **THEN** `setup` uses `~/Documents/Katalog`

#### Scenario: Base question
- **WHEN** nothing is remembered and `setup` runs on a terminal
- **THEN** it asks where to keep the work with `~/Katalog` as the default, and remembers the answer

#### Scenario: Links in the workspace
- **WHEN** `setup` clones `bob/go-practice` under the base
- **THEN** the clone has `attempts` linking to `../../attempts` and `katas` linking to `../../katas`, and `git status` in it reports no change

#### Scenario: No base remembered
- **WHEN** no base is remembered for the instance and `KATALOG_BASE_DIR` is unset
- **THEN** `start` creates no base folder and clones where it did before this requirement

### Requirement: Kata reference clones
With a base, `start` and `resume` SHALL, after cloning or updating the attempt, make `<base>/<host>/<author>/katas/<kata>` a reference clone of the attempted kata: fetch only the attempt's version tag, configure no other fetched refs, check the tag out detached when the clone is new or its working tree is clean and detached at a tag, and install hooks that refuse commits and pushes. They SHALL never reset, clean or delete anything in it. When the kata belongs to the user and the folder exists, they SHALL leave it untouched; when it does not exist, they SHALL clone it as an ordinary clone. When the api reports the kata unavailable, or fetching fails, they SHALL skip the reference with a warning, keep an existing reference as it is, and still succeed. `status` SHALL name the reference's path when it exists, as `kataDir` with `--json`.

#### Scenario: First attempt at a kata
- **WHEN** `bob` with base `/home/bob/Katalog` runs `katalog start katalog/go-worker-pool` and `v1.0.0` is its latest version
- **THEN** `/home/bob/Katalog/ktlg.dev/katalog/katas/go-worker-pool` exists with the tag `v1.0.0` only, `HEAD` detached at it, and `git commit` there is refused

#### Scenario: Second attempt at a newer version
- **WHEN** the reference is clean at `v1.0.0` and `bob` starts `katalog/go-worker-pool@v1.2.0`
- **THEN** the reference has the tags `v1.0.0` and `v1.2.0` and `HEAD` is detached at `v1.2.0`

#### Scenario: Changed reference
- **WHEN** the reference's working tree has a modified file and `bob` resumes an attempt at another version
- **THEN** the new tag is fetched, the checkout and the modified file are unchanged, and a warning names the folder

#### Scenario: Kata no longer available
- **WHEN** `bob` resumes `go-worker-pool-1` after `alice` made `alice/go-worker-pool` private
- **THEN** the attempt is cloned, no request is made to the kata's repository, an existing reference is kept, a warning says the reference was skipped, and the exit code is 0

#### Scenario: Own kata
- **WHEN** `bob` starts an attempt at `bob/http-retry` and `<base>/ktlg.dev/bob/katas/http-retry` exists
- **THEN** that folder is unchanged

### Requirement: Coding agent harnesses
The client SHALL hold its own table of the harnesses it can start, one per platform agent definition (`katalog/claude-code`, `katalog/codex`, `katalog/opencode`), with how to detect it, its install hint and how to start it in a workspace with a first message. It SHALL never take a command to execute from the instance. A harness SHALL be started only when standard input and standard output are terminals, by replacing the client's process, with the workspace as working directory. The first message SHALL be a fixed text of the client: continuing the open attempt with the most recent activity when there is one, else finding a first kata. Before starting the harness the client SHALL start the chosen editor on the workspace when it is a graphical editor, without waiting for it, and SHALL only name a terminal editor. For a workspace whose agent is not in the table the client SHALL start nothing and name the folder.

#### Scenario: Start Claude Code
- **WHEN** setup finishes on a terminal for a workspace of agent `katalog/claude-code` with `claude` on `PATH` and editor `code`
- **THEN** `code <workspace>` is started and the client process is replaced by `claude` in the workspace with the first message

#### Scenario: No terminal
- **WHEN** standard output is not a terminal
- **THEN** no editor and no harness is started and the last line names `katalog learn`

#### Scenario: Unknown agent
- **WHEN** the workspace was generated for an agent the table does not contain
- **THEN** nothing is started and the output names the workspace folder

### Requirement: Agent permission entries
After the user's confirmation, or with `--yes` or `--grant`, the client SHALL write for the chosen harness a fixed list of permission entries into files outside the workspace repository that regeneration does not overwrite: allowing the `katalog` CLI, `git status`, `git diff`, `git log`, `git show`, `git add`, `git commit`, `git pull --ff-only` and exactly `git push origin main`, and access to the instance's folder of the local layout. It SHALL show the full list before asking. It SHALL add missing entries and keep every existing entry and setting. It SHALL NOT grant other commands, and SHALL NOT write command entries that would apply outside the workspace. It SHALL mark the workspace folder as trusted for the harness when the harness keeps such a mark: for Claude Code by setting only the workspace's `hasTrustDialogAccepted` in its user configuration file, keeping every other key unchanged and writing atomically with the file's mode, and leaving an unreadable or invalid file untouched with a warning; for Codex by appending a marked trusted project entry to its user configuration when the project has none.

#### Scenario: Claude Code entries
- **WHEN** `bob` confirms the grant for his Claude Code workspace `/home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice`
- **THEN** its `.claude/settings.local.json` allows `Bash(git commit:*)` and `Bash(git push origin main)`, lists `/home/bob/Katalog/ktlg.dev` as an additional directory, and its committed `.claude/settings.json` is unchanged

#### Scenario: Existing entries kept
- **WHEN** `.claude/settings.local.json` already allows `Bash(go test:*)`
- **THEN** after the grant it still allows `Bash(go test:*)`

#### Scenario: Folder trust
- **WHEN** `~/.claude.json` holds other projects and keys and the grant is confirmed
- **THEN** the workspace's project entry has `hasTrustDialogAccepted` `true` and every other key of the file is unchanged

#### Scenario: Grant declined
- **WHEN** `bob` answers no to the grant question
- **THEN** no permission file and no trust entry is written, and the harness is started

#### Scenario: Tag push not granted
- **WHEN** the agent runs `git push origin v1.0.0` in a granted Claude Code workspace
- **THEN** no written entry allows it

### Requirement: Learn command
`katalog learn [<workspace>]`, also available as `katalog work`, SHALL take the workspace from its argument, else from the current directory, else as remembered for the instance, else fail with code `needs_answer`. It SHALL, each step only if needed and without asking, clone the workspace into the local layout, create its links, write the permission entries and trust when the grant is remembered, then start the editor and the harness as setup does. It SHALL NOT log in.

#### Scenario: Next morning
- **WHEN** `bob` runs `katalog learn` in his home directory with `go-practice` remembered and already set up
- **THEN** nothing is cloned or written, the editor opens on the workspace and the harness starts in it

#### Scenario: Synonym
- **WHEN** `bob` runs `katalog work go-practice`
- **THEN** it behaves as `katalog learn go-practice`

### Requirement: Answer files in attempt clones
After `katalog start` clones an attempt and after `katalog resume` clones or fast-forwards one, the client SHALL write, for every quiz of the attempted version as the api returns it, `answers/<quiz id>.yaml` with the quiz's questions and null answers when no such file exists, and SHALL commit the files it wrote as one commit with the message `Add quiz answer files`, using the clone's git identity. It SHALL NOT overwrite or delete an existing file. Failing to write or commit SHALL produce a warning naming the files and SHALL NOT fail the command. Both commands SHALL then name each quiz whose moment has come and whose file is not answered, with the command that sends it.

#### Scenario: Start an attempt with quizzes
- **WHEN** `bob` runs `katalog start katalog/go-dejava-zero-values` and `v1.1.0` has the quizzes `prediction` and `reflection`
- **THEN** the clone has `answers/prediction.yaml` and `answers/reflection.yaml` with null answers in one commit `Add quiz answer files`, and the output names `katalog questionnaire create --from answers/prediction.yaml`

#### Scenario: Existing file kept
- **WHEN** `bob` resumes an attempt whose `answers/prediction.yaml` he edited
- **THEN** the file is unchanged and no commit is written for it

#### Scenario: Attempt started on the web
- **WHEN** `bob` runs `katalog resume go-dejava-zero-values-1` for an attempt started on the web
- **THEN** the clone gets both answer files in one commit

#### Scenario: No quizzes
- **WHEN** the attempted version has no quizzes
- **THEN** no file and no commit is written

### Requirement: Writing answers back
`questionnaire create --from <file> --wait`, `questionnaire wait --from <file>` and `questionnaire get <id> --write <file>` SHALL, once the questionnaire is submitted, set every `answer` and `submittedAt` of the answer file from the api's result and commit only that file with the message `Answer quiz <quiz id>` and the trailer `Katalog-Questionnaire: <id>`, leaving every other change of the working tree and the index as it was, and SHALL NOT push; `--no-commit` SHALL write without committing. For a questionnaire that ended without answers they SHALL set the file's `questionnaire` to null and change nothing else. They SHALL refuse to write, with exit code 1 and the file left unchanged, when the file's `quiz` differs from the questionnaire's, when the file already holds an answer, or when the file is not in a git working tree. `questionnaire create <file> --journal`, `questionnaire wait <id> --journal` and `questionnaire get <id> --journal`, run in a workspace clone, SHALL write a submitted questionnaire as a journal entry `journal/<date>-<first 8 hex digits of the id>-<title slug>.yaml`, the date of submission in UTC and the slug of at most 40 lowercase letters, digits and hyphens, with its questions, answers and every `--topic` given, and SHALL commit only that file with the message `Journal: <title>`; `questionnaire create <file> --journal` SHALL link the new questionnaire to that workspace unless the body or `--attempt` links it to an attempt or kata; outside a workspace clone they SHALL fail with code `not_in_workspace` before any api request.

#### Scenario: Prediction written and committed
- **WHEN** `bob`'s agent runs `katalog questionnaire create --from answers/prediction.yaml --wait` at 10:40 and `bob` submits at 10:42
- **THEN** `answers/prediction.yaml` holds his answers and `submittedAt` `2026-11-29T10:42:07Z`, `HEAD` is a new commit `Answer quiz prediction` changing only that file, and nothing is pushed

#### Scenario: Other work untouched
- **WHEN** `zero/zero.go` has uncommitted changes while the answers are written
- **THEN** the answer commit does not contain `zero/zero.go` and its changes stay uncommitted

#### Scenario: Answers typed meanwhile
- **WHEN** `bob` filled `answer` fields in the editor before the questionnaire was submitted
- **THEN** the command exits 1, shows both sets of answers and leaves the file unchanged

#### Scenario: Declined
- **WHEN** `bob` declines the prediction quiz
- **THEN** the file's `questionnaire` is null again, its answers are unchanged and nothing is committed

#### Scenario: Self-assessment journaled
- **WHEN** `bob`'s agent runs `katalog questionnaire create maps.yaml --journal --topic go-maps --wait` in his workspace `go-practice` and `bob` submits "Go maps: where am I?" on 2026-11-29
- **THEN** the workspace clone has a new commit `Journal: Go maps: where am I?` adding only `journal/2026-11-29-7c2d9e41-go-maps-where-am-i.yaml` with `topics` `[go-maps]`, the questions and the answers

#### Scenario: Journal outside a workspace
- **WHEN** `bob` runs `katalog questionnaire create maps.yaml --journal` in `/tmp`
- **THEN** the exit code is 1, the message names `not_in_workspace`, and no questionnaire is created

#### Scenario: Journaled questionnaire linked
- **WHEN** `bob`'s agent runs `katalog questionnaire create maps.yaml --journal` in his workspace `go-practice` and the file has no link
- **THEN** the api receives the questionnaire with `workspace` `bob/go-practice`

### Requirement: Quiz checks in status and submit
`katalog status` and `katalog submit` SHALL check every answer file of the attempt clone against the attempted version's quizzes by the answer file rules and SHALL list each problem with file, line and question, and each quiz whose moment has come and whose file is not answered with the command that sends it: `before_work` quizzes always, `before_submit` quizzes before the attempt's first submission, `after_pass` quizzes once it passed. `katalog submit` SHALL submit regardless. With `--json` the result SHALL carry `quizzes` with each quiz's state and problems. A failure to read the quizzes SHALL produce a warning and SHALL NOT fail the command.

#### Scenario: Prediction answered
- **WHEN** `bob` runs `katalog submit` with an answered `answers/prediction.yaml` and an unanswered `answers/reflection.yaml` before any pass
- **THEN** the output names no quiz and the submission is made

#### Scenario: Prediction missing
- **WHEN** `bob` runs `katalog submit` with an unanswered `answers/prediction.yaml`
- **THEN** the output warns that the quiz `prediction` is not answered, names `katalog questionnaire create --from answers/prediction.yaml`, and the submission is still made

#### Scenario: Problem in an edited file
- **WHEN** `bob` runs `katalog status` and `answers/prediction.yaml` answers `panics` with `d`
- **THEN** the output names `answers/prediction.yaml`, the line and `panics`, and the exit code is 0

### Requirement: Opening the editor on work
After `start` cloned an attempt, after `resume` cloned or updated one, and after `kata create` cloned a kata, the client SHALL start the editor remembered for the instance on that folder, unless `--no-editor` is given, as it starts the editor on the workspace: a graphical editor without waiting for it, with or without a terminal; a terminal editor SHALL NOT be started and SHALL only be named with the folder in text output. Without a remembered editor, or with `none`, it SHALL start nothing and SHALL NOT choose one. A failure to start the editor SHALL be a warning and SHALL NOT change the exit code. With `--json` the answer SHALL carry `editorOpened`, `true` only when an editor was started.

#### Scenario: Start opens the attempt
- **WHEN** `bob` with editor `code` remembered for `https://www.ktlg.dev` and base `/home/bob/Katalog` runs `katalog start katalog/go-worker-pool --json` through a pipe
- **THEN** `code /home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1` is started and the answer has `"editorOpened":true`

#### Scenario: Resume opens it again
- **WHEN** the attempt's clone exists and `bob` runs `katalog resume go-worker-pool-1`
- **THEN** the clone is fast-forwarded and `code` is started on it

#### Scenario: Kata create opens the kata
- **WHEN** `bob` with editor `code` remembered runs `katalog kata create go-channels`
- **THEN** `code` is started on `/home/bob/Katalog/ktlg.dev/bob/katas/go-channels`

#### Scenario: Nothing remembered
- **WHEN** no editor is remembered for the instance and `code` is on `PATH`
- **THEN** `katalog start katalog/go-worker-pool` starts no editor and its output names none

#### Scenario: Terminal editor
- **WHEN** the remembered editor is `vim`
- **THEN** `vim` is not started and the output has `Open it yourself with: vim ` followed by the attempt's path

#### Scenario: Opted out
- **WHEN** `bob` runs `katalog resume go-worker-pool-1 --no-editor --json`
- **THEN** no editor is started and the answer has `"editorOpened":false`

#### Scenario: Editor missing
- **WHEN** the remembered editor `code` is no longer on `PATH`
- **THEN** `katalog start katalog/go-worker-pool` prints a warning, clones the attempt and exits 0

### Requirement: Bridged mode
When `KATALOG_BRIDGE` is set, the client SHALL run in bridged mode: `KATALOG_BRIDGE` SHALL be an absolute http(s) URL, else every command SHALL fail with a usage error naming it; the instance SHALL be resolved as without it; api requests for the instance SHALL be sent to the bridge URL without credentials; the client SHALL NOT read or write the credentials file; commands that require a login SHALL proceed as the bridge's user; and an answer 401 SHALL fail the command with code `session_expired` and exit code 3, saying that the Katalog session in the browser ended. Every repository the client clones or configures SHALL instead of the credential helper entries get, in its own git configuration, `url.<bridge>/git/.insteadOf` set to `<instance>/git/`, and the client's own git commands SHALL use that rewrite; the global git configuration SHALL NOT be changed. `login`, `logout`, `setup-git` and `update` SHALL fail with code `bridged` and exit code 1 before any other effect; `git-credential get` SHALL answer `quit=1`. `setup` SHALL skip logging in and the global git configuration and SHALL default the editor to `none`. `whoami` SHALL report the token kind `bridged`.

#### Scenario: Status through the bridge
- **WHEN** `KATALOG_INSTANCE=https://www.katalog.localhost`, `KATALOG_BRIDGE=http://katalog.internal` and no credentials file exist, and `bob` runs `katalog status` in his attempt clone
- **THEN** the api request goes to `http://katalog.internal/api/v1/…` without an `Authorization` header and the status is shown

#### Scenario: Clone in bridged mode
- **WHEN** `katalog start alice/go-worker-pool` runs in bridged mode with base `/work`
- **THEN** the attempt is cloned into `/work/katalog.localhost/bob/attempts/go-worker-pool-1` with `origin` `https://www.katalog.localhost/git/bob/go-worker-pool-1.git`, its git configuration rewrites `https://www.katalog.localhost/git/` to `http://katalog.internal/git/`, and it has no credential helper entry

#### Scenario: Login refused
- **WHEN** a user runs `katalog login` in bridged mode
- **THEN** the command fails with code `bridged` and exit code 1 and no file is written

#### Scenario: Browser session ended
- **WHEN** the bridge answers 401 to `katalog submit`
- **THEN** the command fails with code `session_expired` and exit code 3

#### Scenario: Setup in the machine
- **WHEN** `katalog setup bob/go-practice --harness claude-code --grant --yes --no-start` runs in bridged mode with `KATALOG_BASE_DIR=/work`
- **THEN** it clones the workspace to `/work/katalog.localhost/bob/workspaces/go-practice` without a login or global git change, writes the permission entries and starts nothing

#### Scenario: Invalid bridge
- **WHEN** `KATALOG_BRIDGE=katalog.internal` is set and a user runs `katalog whoami`
- **THEN** the command fails with a usage error naming `KATALOG_BRIDGE`

