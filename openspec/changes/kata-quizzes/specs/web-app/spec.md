## ADDED Requirements

### Requirement: Kata quizzes in the web app
The questionnaire page of a questionnaire created from a kata quiz SHALL say, in place of the notice that the agent wrote the questions, that the questions come from the kata, naming it, and that the kata's writers can read the answers once submitted, keeping the notice never to enter secrets. A user who may write the kata SHALL see such a questionnaire read-only, with its answers once submitted, and no controls to answer, decline, cancel or delete it. The attempt page SHALL list the attempt's quizzes with their title, when they are due and their state, each with an available questionnaire id linking to its page, for every reader who may read the attempt.

#### Scenario: Quiz page for the learner
- **WHEN** `bob` opens the questionnaire created from the quiz `prediction` of `alice/go-map-copies`
- **THEN** the page says the questions come from `alice/go-map-copies` and that its writers can read his answers once submitted

#### Scenario: Author reads answers
- **WHEN** `alice` opens that questionnaire after `bob` submitted it
- **THEN** she sees the questions and answers read-only without answer, decline or delete controls

#### Scenario: Quizzes on the attempt page
- **WHEN** `alice` opens `bob`'s attempt whose quiz `prediction` is submitted and whose quiz `reflection` has no questionnaire
- **THEN** the page lists `prediction` as submitted with a link to its page and `reflection` as not answered, due after the pass
