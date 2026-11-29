## ADDED Requirements

### Requirement: Kata quizzes in the CLI
`katalog questionnaire create --from-kata <quiz id>` SHALL create the questionnaire of that quiz for the attempt given with `--attempt` or cloned at the current directory, without a file, and otherwise behave as `questionnaire create`; an answer of 200 SHALL be shown as the existing open questionnaire. `katalog start` and `katalog resume` SHALL name the quizzes due `before_work` that have no open or submitted questionnaire with the command creating each; `katalog submit` SHALL, before the attempt's first submission, warn about quizzes due `before_submit` that have no submitted questionnaire, naming the command, and SHALL submit regardless; after a submission whose review passed the attempt, it SHALL name the quizzes due `after_pass` the same way. `katalog status` SHALL list the attempt's quizzes with their `when` and state.

#### Scenario: Create from the kata
- **WHEN** `bob` runs `katalog questionnaire create --from-kata prediction --no-open` in `attempts/go-map-copies-1/`
- **THEN** the api receives `{"attempt":"<id of go-map-copies-1>","quiz":"prediction"}` and the output names the questionnaire's URL

#### Scenario: Due at start
- **WHEN** `bob` runs `katalog start alice/go-map-copies` and the version has the quiz `prediction` due `before_work`
- **THEN** the output names `katalog questionnaire create --from-kata prediction`

#### Scenario: Not answered before submitting
- **WHEN** `bob` runs `katalog submit` for his first submission and the quiz `explain` due `before_submit` has no submitted questionnaire
- **THEN** stderr warns that `explain` is not answered and names `katalog questionnaire create --from-kata explain`, and the submission is made

#### Scenario: Invalid quiz file when validating
- **WHEN** `alice` runs `katalog kata validate` and `quiz/prediction.yaml` has a question without a prompt
- **THEN** the output names `quizzes[0].file`, `quiz/prediction.yaml`, the line and the question, and the exit code is 1
