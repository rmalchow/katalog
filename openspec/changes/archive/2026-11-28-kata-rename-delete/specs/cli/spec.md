## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `kata init`, `kata validate`, `kata create`, `kata rename`, `kata delete`, `setup-git`, `git-credential` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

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
