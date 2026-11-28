## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `kata init`, `kata validate`, `kata create`, `kata rename`, `kata delete`, `kata star`, `kata unstar`, `setup-git`, `git-credential` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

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
