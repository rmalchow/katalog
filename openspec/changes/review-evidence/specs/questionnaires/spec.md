## MODIFIED Requirements

### Requirement: Questionnaire links
A questionnaire MAY be linked to one attempt of its owner, given by id, or to one kata visible to its owner, given as `<owner>/<name>`, not both; a linked kata SHALL be answered with its current `<owner>/<name>`; an attempt of another user or an unknown attempt SHALL be refused with status 400 and code `unknown_attempt`, and an unknown or invisible kata with code `unknown_kata`. A link SHALL NOT give anyone else access to the questionnaire, and answers SHALL NOT be written into any repository. The platform reviews of a linked attempt's later submissions SHALL read a linked questionnaire's submission time, title and which questions were answered, and its answers only when it was created from a kata quiz; answers of other questionnaires SHALL NOT reach a platform review. The questionnaire page SHALL say what the reviews read before submitting.

#### Scenario: Linked to the attempt
- **WHEN** `bob`'s agent creates a questionnaire with `attempt` of his attempt at `alice/go-worker-pool`
- **THEN** it is listed for `bob` under that attempt, and `alice` cannot read it

#### Scenario: Renamed kata
- **WHEN** a questionnaire was linked to `alice/go-pool` and the kata was renamed to `alice/go-worker-pool`
- **THEN** the questionnaire answers `kata` `alice/go-worker-pool`

#### Scenario: Someone else's attempt
- **WHEN** `bob`'s agent links a questionnaire to an attempt of `carol`
- **THEN** it receives status 400 with code `unknown_attempt`

#### Scenario: Nothing committed
- **WHEN** `bob` submits a questionnaire linked to his attempt
- **THEN** the attempt's repository has no new commit

#### Scenario: Read by the platform reviewer
- **WHEN** `bob` submits a questionnaire his agent created and linked to his attempt, and then submits `submission/2`
- **THEN** the platform review of `submission/2` reads the questionnaire's title, submission time and answered question ids and not its answers, and `alice` still cannot read the questionnaire
