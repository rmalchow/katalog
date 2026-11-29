## MODIFIED Requirements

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

## ADDED Requirements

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
`questionnaire create --from <file> --wait`, `questionnaire wait --from <file>` and `questionnaire get <id> --write <file>` SHALL, once the questionnaire is submitted, set every `answer` and `submittedAt` of the answer file from the api's result and commit only that file with the message `Answer quiz <quiz id>` and the trailer `Katalog-Questionnaire: <id>`, leaving every other change of the working tree and the index as it was, and SHALL NOT push; `--no-commit` SHALL write without committing. For a questionnaire that ended without answers they SHALL set the file's `questionnaire` to null and change nothing else. They SHALL refuse to write, with exit code 1 and the file left unchanged, when the file's `quiz` differs from the questionnaire's, when the file already holds an answer, or when the file is not in a git working tree. `questionnaire create <file> --journal`, `questionnaire wait <id> --journal` and `questionnaire get <id> --journal`, run in a workspace clone, SHALL write a submitted questionnaire as a journal entry `journal/<date>-<first 8 hex digits of the id>-<title slug>.yaml`, the date of submission in UTC and the slug of at most 40 lowercase letters, digits and hyphens, with its questions, answers and every `--topic` given, and SHALL commit only that file with the message `Journal: <title>`; outside a workspace clone they SHALL fail with code `not_in_workspace` before any api request.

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
