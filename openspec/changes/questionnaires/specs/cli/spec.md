## ADDED Requirements

### Requirement: Questionnaire commands
The client SHALL offer the commands `questionnaire create`, `questionnaire get`, `questionnaire wait` and `questionnaire cancel`, requiring a login. `questionnaire create <file>` SHALL read a questionnaire in the shape of the api's creation body from a JSON or YAML file, or from stdin when the file is `-`, create it, print its id, URL and expiry, and open the URL in the browser unless `--no-open` is given; failing to open the browser SHALL NOT fail the command. With `--wait` it SHALL then wait as `questionnaire wait` does. `questionnaire get <id>` SHALL show the questionnaire's status and, when submitted, its answers. `questionnaire wait <id>` SHALL wait for the questionnaire's result in rounds of at most 50 seconds until it is final or `--timeout` has passed (default 100 seconds; 0 waits until it ends), SHALL show the answers when submitted, and when it is still open SHALL say so and exit 0. `questionnaire cancel <id>` SHALL cancel it. The api request of a waiting round SHALL be allowed its wait plus 10 seconds. With `--json` each command SHALL print the api's object.

#### Scenario: Create from YAML
- **WHEN** `bob` runs `katalog questionnaire create concurrency.yaml --no-open` with a YAML file holding a title and four questions
- **THEN** the api receives the same questionnaire as JSON, the output names the URL `https://www.katalog.acmealias.org/q/<id>`, and no browser is opened

#### Scenario: Create from stdin and wait
- **WHEN** an agent pipes a JSON questionnaire into `katalog questionnaire create - --wait --json` and the learner submits after 70 seconds
- **THEN** stdout is the api's result object with `status` `submitted` and the answers, and the exit code is 0

#### Scenario: Still open
- **WHEN** `bob` runs `katalog questionnaire wait 9a3f0c… --timeout 60s` and nobody submits
- **THEN** after about 60 seconds the output says the questionnaire is not answered yet and the exit code is 0

#### Scenario: Invalid file
- **WHEN** the file is neither valid JSON nor valid YAML
- **THEN** the exit code is 2 and no api request is made
