## ADDED Requirements

### Requirement: Kata export
`katalog kata export <owner>/<kata>` SHALL download an export of the kata, as a git bundle or with `--format zip` as a zip of the version given by `--version` or the api's default. `katalog kata export --all` SHALL download the archive of all the user's katas. The file SHALL be written under the name the api gives, or `-o`, and SHALL NOT replace an existing file without `--force`; `-o -` SHALL write to stdout. A file SHALL appear under its final name only when complete, and an incomplete download SHALL leave no file and exit with 4. Progress SHALL be shown on stderr while it is a terminal. With `--json` the client SHALL print the file, its size and SHA-256, and for `--all` each kata's bundle or skip reason from the archive's index. A reference without owner, `--version` without `--format zip`, `--all` with a reference, `--format` or `--version`, and `-o -` with `--json` SHALL be usage errors.

#### Scenario: Bundle of one kata
- **WHEN** `alice` runs `katalog kata export alice/go-worker-pool`
- **THEN** `./alice-go-worker-pool.bundle` exists and `git clone` of it succeeds

#### Scenario: Zip of a version
- **WHEN** `alice` runs `katalog kata export alice/go-worker-pool --format zip --version v1.0.0 -o v1.zip`
- **THEN** `./v1.zip` holds the files of `v1.0.0`

#### Scenario: Existing file
- **WHEN** `./alice-go-worker-pool.bundle` exists and `alice` runs the export without `--force`
- **THEN** the file is unchanged and the exit code is 1

#### Scenario: Interrupted download
- **WHEN** the connection ends before the announced length was received
- **THEN** neither the file nor a partial file remains and the exit code is 4

#### Scenario: All katas as JSON
- **WHEN** `alice` runs `katalog kata export --all --json` and her draft `sql-joins` has no commits
- **THEN** stdout is one JSON value naming the written `.tar.gz`, its size and SHA-256, and listing `sql-joins` with `skipped` `empty_repository`

#### Scenario: Malformed reference
- **WHEN** a user runs `katalog kata export go-worker-pool`
- **THEN** no api request is sent and the exit code is 2

## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `kata init`, `kata validate`, `kata create`, `kata export`, `setup-git`, `git-credential`, `update` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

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
