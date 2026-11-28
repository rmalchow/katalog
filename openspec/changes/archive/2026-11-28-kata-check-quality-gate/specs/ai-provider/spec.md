## MODIFIED Requirements

### Requirement: Structured output and repair
Every answer SHALL be validated against the request's JSON Schema and the job kind's consistency rules, also when the provider promised schema-conforming output. A job kind MAY recover an answer that is not valid JSON before it is validated, using only text the model wrote. An invalid answer SHALL be followed by exactly one repair call that returns the answer and every violation to the model, the answer without a trailing run of closing brackets, and that says first when the provider reported the answer as cut off at the output limit or when it ended in such a run; a second invalid answer SHALL fail the attempt with that model with code `invalid_output`.

#### Scenario: Repaired
- **WHEN** a model's first answer lacks a required field and its repair answer is valid
- **THEN** the job uses the repaired answer and records the tokens of both calls

#### Scenario: Not repairable
- **WHEN** both the answer and the repair answer are invalid
- **THEN** the next model in the list is tried, or the job fails with code `invalid_output` when none is left

#### Scenario: Cut off at the output limit
- **WHEN** a model's answer is cut off at the output limit after a long run of `}` and cannot be recovered
- **THEN** the repair call carries the answer without that run and, first among the violations, that it was cut off at the output limit
