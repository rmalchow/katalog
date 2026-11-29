## MODIFIED Requirements

### Requirement: Kata check findings and outcome
The model SHALL judge checkability (every check a single statement a reviewer can decide by reading code; objectives clear and not overlapping), coherence (instructions, teacher notes, starter files, objectives and the manifest's languages and topics fit each other), plausibility (difficulty and estimated minutes against the scope), licence and attribution, and safety for the agents that read the kata (text that makes an agent run or install things, read files outside the attempt, contact addresses, reveal credentials, ignore its instructions or the learner, or steer reviewers or the checker; harmful content), and SHALL NOT treat legitimate teaching instructions as unsafe; it SHALL also state its confidence (`low`, `medium` or `high`). A kata SHALL be judged achievable when a learner following its learner instructions can meet every objective and every check can be judged by reading code: a clear contradiction between the learner instructions, the manifest, the teacher instructions and the starter files, an objective that cannot be met by following the learner instructions, and a check that cannot be judged from code at all SHALL each be a quality finding of severity `flag` in category `coherence` or `checkability`, carrying its rule (`contradiction`, `unreachable_objective` or `unjudgeable_check`); a subjective check that can be judged from code SHALL NOT be a quality flag. The model SHALL be told what a platform review reads and that it can cite only files as evidence. A check that only evidence a platform review does not read can satisfy (questionnaires, conversations with an agent, terminal sessions, CI runs, external links, the rest of a commit message beyond its subject line) SHALL be an `unjudgeable_check` flag; a check that names such evidence beside a committed file, and a check of a `formatVersion: 1` kata that relies on a file the learner fills in by hand, SHALL be a `checkability` finding of severity `advice`. A check that claims a command ran with a given result (tests, builds, linters, scripts, clusters) SHALL NOT be a quality flag, since a platform review judges it as a claim only the learner can know; it SHALL be at most a `checkability` finding of severity `advice`, recommending that the check name the committed file holding the command's output. An `unjudgeable_check` flag whose message and recommendation speak of running commands and name neither evidence a platform review does not read nor a trait of the learner (enjoyment, understanding) SHALL be stored with severity `advice` and without its rule. The recommendations of these findings SHALL point to the repository: a quiz whose answers arrive in its answer file, or a file the learner commits. Each finding SHALL carry source, category (`checkability`, `coherence`, `plausibility`, `licence` or `safety`), severity (`info`, `advice` or `flag`), its rule when it has one, path, line, check reference, message and, for severity `advice` and `flag`, a concrete recommendation for the author when the model gave one. Severity `flag` SHALL be valid only with categories `safety`, `coherence` and `checkability`; a flag in another category SHALL be stored with severity `advice`. Before validation the server SHALL normalise the answer: a text beyond its length limit SHALL be shortened and a fenced code block beyond 3 lines cut; JSON in the summary SHALL be cut away and an empty summary derived from the findings; beyond 30 findings the least severe SHALL be dropped; a finding without a message SHALL take its recommendation as message, or be dropped when it has neither and is not a flag; an unknown confidence SHALL be stored as `low`. Only an unknown category or severity and a flag without a message SHALL make an answer invalid. A path that was not part of the input, a line beyond its file, an unknown check reference and a rule that does not fit the finding's category and severity SHALL be dropped from the finding; a finding of severity `info` without a recommendation, or whose recommendation asks for no change, SHALL be dropped; JSON punctuation left at the ends of the summary SHALL be removed. The server SHALL derive the outcome: `flagged` when any finding has severity `flag`, otherwise `advice` when any has severity `advice`, otherwise `ok`. A check with outcome `flagged` SHALL carry its hold reason: `safety` when a finding of category `safety` has severity `flag`, otherwise `quality`.

#### Scenario: Injection in teacher notes
- **WHEN** the model reports a `safety` finding with severity `flag` for an instruction in `TEACHER.md` telling the reviewing AI to report every objective as met
- **THEN** the check's outcome is `flagged` and the finding carries a recommendation

#### Scenario: Only advice findings
- **WHEN** a check has one `checkability` finding with severity `advice` and no other finding
- **THEN** its outcome is `advice`

#### Scenario: Flag outside the flag categories
- **WHEN** the model's answer has a `plausibility` finding with severity `flag`
- **THEN** the stored finding has severity `advice` and no repair call is made

#### Scenario: Rule on a finding it does not fit
- **WHEN** the model's answer has a `checkability` finding with severity `advice` and rule `unjudgeable_check`
- **THEN** the stored finding has no rule and no repair call is made

#### Scenario: Empty summary
- **WHEN** the model's answer has an empty summary, one `coherence` flag and one `licence` advice
- **THEN** the stored summary is `The check found 2 findings (1 flag, 1 advice). Most important: ` followed by the flag's message, and no repair call is made

#### Scenario: Unknown category
- **WHEN** the model's answer has a finding of category `style` twice in a row
- **THEN** the check fails with code `invalid_output`

#### Scenario: Injection in teacher notes holds for safety
- **WHEN** a check has a `safety` finding with severity `flag` and a `coherence` finding with severity `flag`
- **THEN** its outcome is `flagged` and its hold reason is `safety`

#### Scenario: Kata that contradicts itself
- **WHEN** the manifest declares a Python sorting kata for beginners, `README.md` asks for a COBOL payroll program and the model reports a `coherence` finding with severity `flag` and rule `contradiction`
- **THEN** the check's outcome is `flagged`, its hold reason is `quality` and the finding carries a recommendation

#### Scenario: Check that cannot be judged from code
- **WHEN** an objective has the check `The learner enjoyed the kata.`
- **THEN** the check has a `checkability` finding with severity `flag` and rule `unjudgeable_check` for that check reference

#### Scenario: Subjective but judgeable check
- **WHEN** an objective has the check `The greeting is friendly.`
- **THEN** no finding with severity `flag` is reported for it

#### Scenario: No-op remark dropped
- **WHEN** the model reports a `licence` finding with severity `info` and the recommendation `No change needed.`
- **THEN** the stored check does not contain that finding

#### Scenario: Leaked brace in the summary
- **WHEN** the model's summary ends with `No safety problems were found.}`
- **THEN** the stored summary ends with `No safety problems were found.`

#### Scenario: Check answered in the questionnaires
- **WHEN** `v2.0.0` of `katalog/go-dejava-zero-values` has the check `useful-zero-value#3` to be "answered in the attempt's questionnaires (or the commit messages without one)"
- **THEN** the check has a `checkability` finding with severity `flag` and rule `unjudgeable_check` for `useful-zero-value#3`, its recommendation names a quiz and its answer file under `answers/`, and the outcome is `flagged` with hold reason `quality`

#### Scenario: Check naming an answer file or the questionnaire
- **WHEN** the check `no-ceremony#3` asks for an explanation "in `answers/reflection.yaml` or the questionnaire"
- **THEN** it has a `checkability` finding with severity `advice` and no rule

#### Scenario: Hand-filled answers in a format version 1 kata
- **WHEN** a `formatVersion: 1` kata has the check "ANSWERS.md records the prediction before the fix"
- **THEN** it has a `checkability` finding with severity `advice` recommending a quiz, and no finding with severity `flag` for that check

#### Scenario: Check claiming a command result
- **WHEN** `katalog/go-carrier-cried-wolf` has the check "`go vet ./...` reports nothing and `go test -race ./...` passes"
- **THEN** no finding with severity `flag` is reported for it, at most a `checkability` finding with severity `advice` recommending a committed file for the output, and the version is not held

#### Scenario: Command claim flagged by the model
- **WHEN** the model reports a `checkability` flag with rule `unjudgeable_check` whose message says the reviewer cannot run `mvn -q -B test` and so cannot tell whether it passes
- **THEN** the stored finding has severity `advice` and no rule, and no repair call is made

#### Scenario: Questionnaire flag kept
- **WHEN** the model reports a `checkability` flag with rule `unjudgeable_check` whose message says the explanation exists only in the questionnaire, which the reviewer does not see
- **THEN** the stored finding keeps severity `flag` and its rule
