## MODIFIED Requirements

### Requirement: Kata check input
The material sent to the model SHALL be read from git at the checked commit and SHALL comprise the manifest's metadata and objectives with their checks, its quizzes each with its `when` and its answer path `answers/<id>.yaml` and the statement that the learner's answers arrive in that file, committed when given, and that platform reviews see the commits of a submission, the learner instructions, the teacher instructions, the list of files with their sizes, the hidden text found by the pre-checks, and the other text files in path order while the configured input limit allows, every file whole and with numbered lines. Third-party text SHALL be fenced with one random marker per request. The manifest and the instructions SHALL be required: when they do not fit the input limit the check SHALL fail with code `kata_too_large` before any model call. Omitted files SHALL be listed by name and no file SHALL be cut.

#### Scenario: Starter files beyond the limit
- **WHEN** the starter files of a check do not all fit the input limit
- **THEN** the files that fit are sent whole, the others are listed as omitted, and the check's details name them

#### Scenario: Instructions too large
- **WHEN** the manifest and the instructions need more tokens than the input limit
- **THEN** the check fails with code `kata_too_large` and no model is called

#### Scenario: Check naming an answer file
- **WHEN** `v1.1.0` of `katalog/go-dejava-zero-values` has the quiz `prediction` and a check naming `answers/prediction.yaml`
- **THEN** the input names the quiz with `when` `before_work` and the answer path `answers/prediction.yaml`
