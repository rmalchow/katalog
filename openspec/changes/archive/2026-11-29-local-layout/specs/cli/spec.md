## ADDED Requirements

### Requirement: Client configuration
The client SHALL keep non-secret settings in `config.json` in its configuration directory, separate from the credentials file, with a format version and per normalised instance URL the remembered values. It SHALL write the file atomically, SHALL keep fields it does not know when rewriting it, and SHALL treat a missing file as empty. An unreadable or unknown-format file SHALL fail with a message naming it.

#### Scenario: Remembered base
- **WHEN** `katalog setup` ran for `https://www.ktlg.dev` with the base `/home/bob/Katalog`
- **THEN** `config.json` maps `https://www.ktlg.dev` to `baseDir` `/home/bob/Katalog` and `credentials.json` holds no base

#### Scenario: Unknown field kept
- **WHEN** `config.json` has a field the client does not know and the client rewrites the file
- **THEN** the field is still present afterwards

### Requirement: Local layout
The client SHALL place clones under a base directory as `<base>/<host>/<owner>/workspaces/<name>`, `<base>/<host>/<owner>/attempts/<name>` and `<base>/<host>/<owner>/katas/<name>`, where `<host>` is the instance URL's lowercased host without a leading `www.`, followed by `_<port>` when the URL names a port, and `<owner>` is the repository owner's handle. `setup` SHALL resolve the base from `--base-dir`, else `KATALOG_BASE_DIR`, else the value remembered for the instance, else the value most recently remembered for another instance, else the first of `~/Katalog`, `~/katalog`, the XDG documents directory's `Katalog` and `~/Documents/Katalog` that holds a `.katalog-base` marker, else `~/Katalog`; it SHALL create the base with the marker and remember it for the instance. Other commands SHALL use a base only when one is given by `KATALOG_BASE_DIR` or remembered for the instance. In a workspace clone under `<base>/<host>/<me>/workspaces/`, `setup`, `start` and `resume` SHALL create missing relative symlinks `attempts` and `katas` to the learner's attempts and katas folders, and SHALL leave an existing entry of either name that is not such a link untouched and report it.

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

## MODIFIED Requirements

### Requirement: Starting attempts
`katalog start <owner>/<kata>[@<version>]` SHALL start an attempt through the api and, unless `--no-clone` is given, clone it into the learner's attempts folder of the local layout when a base is known, else into `attempts/<name>/` of the workspace containing the current directory, or into `./<name>/` outside a workspace. It SHALL refuse to clone into an existing directory. It SHALL print the attempt's objectives and where its learner instructions are.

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

### Requirement: Resuming attempts
`katalog resume <attempt>` SHALL clone one of the user's attempts into the location `start` uses, or, when that location or the current directory already holds a clone of the attempt, fast-forward it from its remote and repair its credential configuration. It SHALL then show the attempt's status.

#### Scenario: Resume on another machine
- **WHEN** `bob` with base `/home/bob/Katalog` runs `katalog resume go-worker-pool-1` in a fresh clone of his workspace
- **THEN** the attempt is cloned into `/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/`

#### Scenario: Present in every workspace
- **WHEN** `go-worker-pool-1` was cloned from the workspace `go-practice` and `bob` runs `katalog resume go-worker-pool-1` in his workspace `rust-practice` under the same base
- **THEN** nothing is cloned and the existing clone is fast-forwarded

#### Scenario: Already cloned
- **WHEN** the clone exists and the remote has a newer commit on `main`
- **THEN** the clone is fast-forwarded to it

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

### Requirement: Setup
`katalog setup [<owner>/<workspace> [<dir>]]` SHALL, idempotently: keep a stored login for the instance that the api accepts, or else log in with the device grant; refuse with code `wrong_account` and exit code 1, before changing anything else, when `<owner>` differs from the logged-in handle; configure git as `setup-git` does; resolve and remember the base of the local layout; find the user's workspace by name through the api, failing with code `not_found` when there is none; and clone it, configured as every clone, into its workspaces folder of the local layout, or into `<dir>` or `--dir` when given, and create the workspace links. An existing clone of the workspace at that place SHALL be left as it is; any other existing non-empty path SHALL fail with code `dir_exists` and stay untouched. Each step already done SHALL be reported as skipped. It SHALL end by naming the clone's absolute path and the workspace's agent, and SHALL warn when `katalog` is not on `PATH` or, in the words of `katalog version --check`, when the instance serves a different CLI version. It SHALL NOT read standard input and SHALL NOT update the binary.

#### Scenario: Fresh machine
- **WHEN** `bob`, not logged in, with nothing remembered, runs `katalog setup bob/my-go-workspace --instance https://www.ktlg.dev` and approves the code
- **THEN** he is logged in, `~/.gitconfig` has the helper for the instance, `~/Katalog/.katalog-base` exists, `~/Katalog/ktlg.dev/bob/workspaces/my-go-workspace` is a clone of his workspace with its links, and the last line names that folder and `Claude Code`

#### Scenario: Run again
- **WHEN** `bob` runs the same command again
- **THEN** no login is started, nothing is cloned, each step is reported as already done, and the exit code is 0

#### Scenario: Explicit directory
- **WHEN** `bob` runs `katalog setup bob/my-go-workspace --dir /tmp/ws`
- **THEN** the workspace is cloned into `/tmp/ws`

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog setup bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and git configuration and the directories are unchanged

#### Scenario: Directory taken
- **WHEN** the workspace's folder in the layout exists and is not a clone of the workspace
- **THEN** the exit code is 1 and the folder is unchanged

#### Scenario: Newer CLI served
- **WHEN** a `v0.3.0` binary finishes `katalog setup` against an instance serving `v0.4.0`
- **THEN** a warning names `v0.4.0` and `katalog update`, and the binary is unchanged
