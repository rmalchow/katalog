## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `review request`, `review requests`, `kata init`, `kata validate`, `kata create`, `kata rename`, `kata delete`, `kata star`, `kata unstar`, `open`, `setup-git`, `git-credential` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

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

### Requirement: Questionnaire commands
The client SHALL offer the commands `questionnaire create`, `questionnaire get`, `questionnaire list`, `questionnaire wait` and `questionnaire cancel`, requiring a login. `questionnaire create <file>` SHALL read a questionnaire in the shape of the api's creation body from a JSON or YAML file, or from stdin when the file is `-`, create it, print its id, URL and expiry, and unless `--no-open` is given ask the api to show it in the user's following tabs and, when none is shown, open the URL in the browser; failing to show it or to open the browser SHALL NOT fail the command. `--attempt <attempt>` SHALL link it to that attempt, taking an attempt reference as other commands do, and SHALL take precedence over a link in the file. With `--wait` it SHALL then wait as `questionnaire wait` does. `questionnaire get <id>` SHALL show the questionnaire's status and, when submitted, its answers. `questionnaire list` SHALL list the user's questionnaires, filtered by `--status` and `--attempt` when given. `questionnaire wait <id>` SHALL wait for the questionnaire's result in rounds of at most 50 seconds until it is final or `--timeout` has passed (default 100 seconds; 0 waits until it ends), SHALL show the answers when submitted, and when it is still open SHALL say so and exit 0. `questionnaire cancel <id>` SHALL cancel it. The api request of a waiting round SHALL be allowed its wait plus 10 seconds. With `--json` each command SHALL print the api's object.

#### Scenario: Create from YAML
- **WHEN** `bob` runs `katalog questionnaire create concurrency.yaml --no-open` with a YAML file holding a title and four questions
- **THEN** the api receives the same questionnaire as JSON, the output names the URL `<public URL>/q/<id>`, and no browser is opened

#### Scenario: Following tab
- **WHEN** `bob` runs `katalog questionnaire create concurrency.yaml` while a tab of his follows
- **THEN** the api receives `POST /api/v1/navigate` with `{"target":"questionnaire","id":"<new id>"}` and no browser is opened

#### Scenario: Linked to an attempt by name
- **WHEN** `bob` runs `katalog questionnaire create reflection.yaml --attempt go-worker-pool-1 --no-open`
- **THEN** the api receives the questionnaire with `attempt` set to the id of his attempt `go-worker-pool-1`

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

## ADDED Requirements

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
