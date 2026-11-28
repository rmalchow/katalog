## ADDED Requirements

### Requirement: Review requests
`katalog review request [<attempt>]` SHALL request a human review of the attempt's latest submission through the api, with an optional `--message`, and print the request's state and that the kata's authors were notified. `katalog review requests` SHALL list the open review requests at every kata the user may write, and with `--kata <owner>/<name>` the open requests of that kata, each with kata, learner, attempt, submission number, age and message. With `--json` both SHALL print the api's answer.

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

## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `review request`, `review requests`, `kata init`, `kata validate`, `kata create`, `kata rename`, `kata delete`, `kata star`, `kata unstar`, `setup-git`, `git-credential` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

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
