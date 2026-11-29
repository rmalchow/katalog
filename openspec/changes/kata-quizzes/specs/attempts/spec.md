## ADDED Requirements

### Requirement: Kata quizzes of an attempt
The attempt detail SHALL carry `quizzes`: every quiz of the attempted version with its id, title and `when`, and the attempt's questionnaire from that quiz, preferring an open or submitted one over an ended one, with its status and submission time, its id only for the learner and users who may write the kata, or `null` when none exists.

#### Scenario: Quiz not yet created
- **WHEN** `bob` reads his new attempt at a version with the quiz `prediction` due `before_work`
- **THEN** the detail's `quizzes` holds `prediction` with its title, `when` `before_work` and `questionnaire` `null`

#### Scenario: Quiz submitted
- **WHEN** `alice`, the kata's owner, reads `bob`'s attempt after he submitted `prediction`
- **THEN** `prediction` carries the questionnaire's id, status `submitted` and submission time

#### Scenario: Another learner reads
- **WHEN** `carol` reads `bob`'s attempt
- **THEN** `prediction` carries status `submitted` and the submission time and no questionnaire id
