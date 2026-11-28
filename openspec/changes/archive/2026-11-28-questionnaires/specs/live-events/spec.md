## ADDED Requirements

### Requirement: Questionnaire events
The api SHALL publish, to a questionnaire's owner only and whatever client made the change, `questionnaire.created` when it is created, `questionnaire.answered` when an answer to it is saved or removed, and `questionnaire.submitted`, `questionnaire.declined`, `questionnaire.cancelled` and `questionnaire.expired` when it reaches that state. The data SHALL name the questionnaire, its linked attempt when it has one, and for `questionnaire.answered` the question.

#### Scenario: Questionnaire submitted
- **WHEN** `bob` submits questionnaire `9a3f0c…` linked to his attempt `0b6f2c1e-…` at `alice/go-worker-pool`
- **THEN** `bob`'s streams carry `questionnaire.submitted` with data `{"questionnaire":"9a3f0c…","attempt":"0b6f2c1e-…"}`, and streams of `alice` carry nothing about it

#### Scenario: Draft saved
- **WHEN** `bob` saves an answer to question `notes` of questionnaire `9a3f0c…`
- **THEN** `bob`'s streams carry `questionnaire.answered` with data `{"questionnaire":"9a3f0c…","question":"notes"}`

#### Scenario: Created by the agent
- **WHEN** `bob`'s agent creates a questionnaire with a bearer token
- **THEN** `bob`'s browser streams carry `questionnaire.created` with the questionnaire's id
