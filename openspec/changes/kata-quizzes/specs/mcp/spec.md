## ADDED Requirements

### Requirement: Kata quizzes through MCP
`create_questionnaire` SHALL accept `quiz` together with `attempt` and create the questionnaire of that kata quiz, showing it as for any questionnaire. `get_attempt` SHALL return the attempt's quizzes. The description of `create_questionnaire` SHALL say that a kata's quizzes are created at their `when` (`before_work` right after starting, `before_submit` before the first submission, `after_pass` after the pass), that their answers are never to be written into files or commits, and that the kata's writers can read the answers of kata quizzes.

#### Scenario: Create a kata quiz
- **WHEN** a client calls `create_questionnaire` with `attempt` `0b6f2c1e-…` and `quiz` `prediction`
- **THEN** the api receives `POST /api/v1/questionnaires` with `{"attempt":"0b6f2c1e-…","quiz":"prediction"}` and the result carries the questionnaire's `url` and `quiz` `prediction`

#### Scenario: Quizzes in the attempt
- **WHEN** a client calls `get_attempt` for an attempt at a version with the quiz `prediction`
- **THEN** the result carries `quizzes` with `prediction`
