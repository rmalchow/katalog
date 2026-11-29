## ADDED Requirements

### Requirement: Version quizzes
Indexing a version SHALL store its quizzes parsed from their files, each with id, `when`, file path and questionnaire body. A version read with `GET /api/v1/katas/{owner}/{name}/versions/{version}` SHALL carry `quizzes`, the empty list for a version without quizzes, each with id, `when`, `file`, `answerPath` `answers/<id>.yaml` and the body. Versions indexed before quizzes existed SHALL carry the empty list.

#### Scenario: Quizzes of a version
- **WHEN** `bob` requests `GET /api/v1/katas/katalog/go-dejava-zero-values/versions/v1.1.0`
- **THEN** the response carries `quizzes` with `prediction` (`when` `before_work`, `file` `quizzes/prediction.yaml`, `answerPath` `answers/prediction.yaml`) and `reflection`, each with its title and questions

#### Scenario: Format version 1
- **WHEN** `bob` requests version `v1.0.0` of the same kata
- **THEN** the response carries `quizzes` `[]`
