## MODIFIED Requirements

### Requirement: Platform review input
A platform review SHALL read its input from the attempt repository at the commits of the submission and of the attempted version, as bytes, and SHALL NOT check out, build or execute any of it. Its input SHALL consist of the version's objectives with their checks, each check identified as `<objective id>#<index>`, and the full text of every file the submission adds or modifies relative to the version, with numbered lines; then, while the input limit allows and in this order, the diff against the version, the commits from the version to the submission, oldest first and at most the newest 100, each with short id, author time, subject line and changed paths, the learner instructions, the teacher instructions, the summary and unmet checks of the previous submission's deciding review, and the unchanged files of the version. Files the untrusted-input rules exclude, deleted files and material left out for the limit SHALL be listed by path with the reason. When the required part does not fit the input limit the review SHALL fail before any model call with code `submission_too_large`; nothing SHALL be cut within a file. The model SHALL be told that this is all it sees: that the commit list carries subject lines only and cannot be evidence, and that questionnaires, the learner's conversations with an agent, terminal sessions, CI runs, the rest of a commit message and anything else outside the repository and the commit list are not part of the input.

#### Scenario: Changed files and starter files
- **WHEN** `submission/2` modifies `pool.go` and adds `pool_test.go`, and the version also has `go.mod` and `README.md`
- **THEN** the input carries `pool.go` and `pool_test.go` in full with numbered lines, the diff, the instructions and `go.mod` while they fit

#### Scenario: Optional material left out
- **WHEN** the unchanged files do not fit after the required part
- **THEN** they are listed by path and the review carries the flag `input_truncated`

#### Scenario: Not executed
- **WHEN** a submission contains a `Makefile` and a test file
- **THEN** neither is run, and both are only read as text

#### Scenario: Answer file and commit list
- **WHEN** `submission/1` of `bob`'s attempt at `katalog/go-dejava-zero-values` v1.1.0 adds `answers/prediction.yaml` and `answers/reflection.yaml` and modifies `zero/zero.go`, in the commits `a7d01b3`, `3e1f0a2` and `c44e24d`
- **THEN** the input carries the three files in full with numbered lines, and the three commits in that order with their times, subjects and changed paths

#### Scenario: What the reviewer is told it does not see
- **WHEN** a platform review of `bob`'s attempt at `katalog/go-dejava-zero-values` v2.0.0 is requested
- **THEN** the system text says the commit list carries subject lines only and that questionnaires, the chat with an agent, terminal sessions and CI runs are not part of the input, and the commit list's heading says `subject lines only`

### Requirement: Platform review output
The model SHALL answer one JSON object matching the platform review schema: per objective its id, a comment and per check its index, whether it is satisfied, a reasoning and evidence as paths with line ranges; a summary; at most 8 recommendations, each naming an objective, a priority and a hint and optionally a path and lines; a confidence of `low`, `medium` or `high`; and flags. Before validation the server SHALL normalise the answer: every text beyond its length limit SHALL be shortened and a fenced code block beyond 3 lines cut; line references SHALL be read leniently (`L41-L52`, `52-41`, the first item of `18,32`); evidence beyond 5 per check, flags beyond 10 (flags of kind `possible_prompt_injection` kept first) and recommendations beyond 8 (the lowest priorities first) SHALL be dropped; a recommendation naming an unknown objective or without a hint SHALL be dropped, an unknown priority stored as `medium`, unreadable recommendation and flag lines and paths removed; an unknown confidence SHALL be stored as `low`; a recommendation whose hint mentions a questionnaire and names no file under `answers/`, in its hint or its path, SHALL be dropped, and so SHALL a sentence of the summary that mentions a questionnaire without naming a file under `answers/`; an empty summary SHALL be derived from the checks and comments; brackets, braces and line-break tags trailing a prose text SHALL be removed. An answer that violates the schema or a rule no normalisation can resolve (exactly one result per objective of the version and per check of each objective, a reasoning for every check, evidence with a path and readable lines, flags of a known kind) SHALL be repaired once and otherwise fail the job with `invalid_output`. Hints SHALL be questions or pointers, never the fix. Hints and the summary SHALL ask only for what the learner can put into the repository, such as a change to a file, an answer file of the kata's quizzes or command output pasted into a file a quiz or check names, and SHALL NOT ask for anything in questionnaires, commit messages or conversations with an agent.

#### Scenario: Missing check
- **WHEN** the model's answer has no result for `clean-cancellation#2`, and the repair answer still lacks it
- **THEN** the job fails with code `invalid_output` and no review is stored

#### Scenario: Code in a hint
- **WHEN** a hint contains a fenced code block of 12 lines
- **THEN** the stored hint keeps the first 3 lines of the block followed by an ellipsis line, and no repair call is made

#### Scenario: JSON leaking into the summary
- **WHEN** the summary ends in `…the review should pass.}]}]}</br>{`
- **THEN** the stored summary ends in `…the review should pass.`, and no repair call is made

#### Scenario: Lines as a list
- **WHEN** a recommendation names lines `18,32`
- **THEN** the stored recommendation names line `18`, and no repair call is made

#### Scenario: Hint sending the learner to the questionnaires
- **WHEN** the answer for `bob`'s submission of `katalog/go-dejava-zero-values` v2.0.0 has the hint "Put those in the questionnaires or the commit messages so they can be reviewed." for `no-ceremony`
- **THEN** the stored review does not contain that hint, and no repair call is made

#### Scenario: Hint naming the answer file
- **WHEN** a hint reads "Your prediction questionnaire answer in `answers/prediction.yaml` skips question 2."
- **THEN** the stored review keeps the hint

#### Scenario: Questionnaire sentence in the summary
- **WHEN** the summary is "Two checks are unmet. Answer them in the questionnaire. The code is clean."
- **THEN** the stored summary is "Two checks are unmet. The code is clean."
