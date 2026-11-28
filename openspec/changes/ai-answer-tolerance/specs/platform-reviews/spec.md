## MODIFIED Requirements

### Requirement: Platform review output
The model SHALL answer one JSON object matching the platform review schema: per objective its id, a comment and per check its index, whether it is satisfied, a reasoning and evidence as paths with line ranges; a summary; at most 8 recommendations, each naming an objective, a priority and a hint and optionally a path and lines; a confidence of `low`, `medium` or `high`; and flags. Before validation the server SHALL normalise the answer: every text beyond its length limit SHALL be shortened and a fenced code block beyond 3 lines cut; line references SHALL be read leniently (`L41-L52`, `52-41`, the first item of `18,32`); evidence beyond 5 per check, flags beyond 10 (flags of kind `possible_prompt_injection` kept first) and recommendations beyond 8 (the lowest priorities first) SHALL be dropped; a recommendation naming an unknown objective or without a hint SHALL be dropped, an unknown priority stored as `medium`, unreadable recommendation and flag lines and paths removed; an unknown confidence SHALL be stored as `low`; an empty summary SHALL be derived from the checks and comments. An answer that violates the schema or a rule no normalisation can resolve (exactly one result per objective of the version and per check of each objective, a reasoning for every check, evidence with a path and readable lines, flags of a known kind) SHALL be repaired once and otherwise fail the job with `invalid_output`. Hints SHALL be questions or pointers, never the fix.

#### Scenario: Missing check
- **WHEN** the model's answer has no result for `clean-cancellation#2`, and the repair answer still lacks it
- **THEN** the job fails with code `invalid_output` and no review is stored

#### Scenario: Code in a hint
- **WHEN** a hint contains a fenced code block of 12 lines
- **THEN** the stored hint keeps the first 3 lines of the block followed by an ellipsis line, and no repair call is made

#### Scenario: Lines as a list
- **WHEN** a recommendation names lines `18,32`
- **THEN** the stored recommendation names line `18`, and no repair call is made
