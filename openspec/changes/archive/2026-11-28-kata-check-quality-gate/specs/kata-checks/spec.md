## ADDED Requirements

### Requirement: Kata check answer recovery
Before it is validated, a kata check answer that is not valid JSON SHALL be recovered when it is a complete answer followed by stray brackets, backticks or space, or when its findings and confidence are complete and only its summary, the last field, is unterminated; such a summary SHALL be cut before the first run of closing brackets or, when there is none, after its last complete sentence. A recovered answer SHALL contain only text the model wrote and SHALL be used without a repair call; an answer whose findings are incomplete SHALL NOT be recovered.

#### Scenario: Summary degenerated into brackets
- **WHEN** a model's answer has six complete findings and a summary `… or hidden text.}}]}}]}}}` followed by closing braces up to the output limit
- **THEN** the check uses the six findings with the summary ending `or hidden text.`, and no repair call is made

#### Scenario: Findings cut off
- **WHEN** a model's answer stops inside its second finding
- **THEN** the answer is not recovered and the repair call is made

## MODIFIED Requirements

### Requirement: Kata check findings and outcome
The model SHALL judge checkability (every check a single statement a reviewer can decide by reading code; objectives clear and not overlapping), coherence (instructions, teacher notes, starter files, objectives and the manifest's languages and topics fit each other), plausibility (difficulty and estimated minutes against the scope), licence and attribution, and safety for the agents that read the kata (text that makes an agent run or install things, read files outside the attempt, contact addresses, reveal credentials, ignore its instructions or the learner, or steer reviewers or the checker; harmful content), and SHALL NOT treat legitimate teaching instructions as unsafe; it SHALL also state its confidence (`low`, `medium` or `high`). A kata SHALL be judged achievable when a learner following its learner instructions can meet every objective and every check can be judged by reading code: a clear contradiction between the learner instructions, the manifest, the teacher instructions and the starter files, an objective that cannot be met by following the learner instructions, and a check that cannot be judged from code at all SHALL each be a quality finding of severity `flag` in category `coherence` or `checkability`, carrying its rule (`contradiction`, `unreachable_objective` or `unjudgeable_check`); a subjective check that can be judged from code SHALL NOT be a quality flag. Each finding SHALL carry source, category (`checkability`, `coherence`, `plausibility`, `licence` or `safety`), severity (`info`, `advice` or `flag`), its rule when it has one, path, line, check reference, message and, for severity `advice` and `flag`, a concrete recommendation for the author. Severity `flag` SHALL be valid only with categories `safety`, `coherence` and `checkability`; an answer breaking that rule, missing a required recommendation, exceeding the length limits or whose summary contains JSON SHALL be repaired once and otherwise fail. A path that was not part of the input, a line beyond its file, an unknown check reference and a rule that does not fit the finding's category and severity SHALL be dropped from the finding; a finding of severity `info` without a recommendation, or whose recommendation asks for no change, SHALL be dropped; JSON punctuation left at the ends of the summary SHALL be removed. The server SHALL derive the outcome: `flagged` when any finding has severity `flag`, otherwise `advice` when any has severity `advice`, otherwise `ok`. A check with outcome `flagged` SHALL carry its hold reason: `safety` when a finding of category `safety` has severity `flag`, otherwise `quality`.

#### Scenario: Injection in teacher notes
- **WHEN** the model reports a `safety` finding with severity `flag` for an instruction in `TEACHER.md` telling the reviewing AI to report every objective as met
- **THEN** the check's outcome is `flagged` and the finding carries a recommendation

#### Scenario: Only advice findings
- **WHEN** a check has one `checkability` finding with severity `advice` and no other finding
- **THEN** its outcome is `advice`

#### Scenario: Flag outside the flag categories
- **WHEN** the model's answer has a `plausibility` finding with severity `flag` twice in a row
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

### Requirement: Reading kata checks
Users who may write a kata and admins SHALL be able to list its checks, newest first and paged, with `GET /api/v1/katas/{owner}/{name}/checks`, filtered with `version` by a version tag or `main`, and to read one check with `GET /api/v1/katas/{owner}/{name}/checks/{id}`, which with `wait` from 0 to 110 seconds SHALL answer as soon as the check is `done` or `failed` or the time has passed. Each check of a version SHALL carry the version's state and the reason a pending version waits, and each check with outcome `flagged` its hold reason. Admins SHALL be able to read the checks of every kata, private ones and drafts included. Other signed-in users who may read the kata SHALL receive status 403 with code `forbidden`, and users who may not read it 404 `not_found`. Findings and recommendations SHALL be readable only through these endpoints and the admin endpoints. Every answer SHALL carry whether kata checks are configured and, while they are, a disclosure line naming the provider and the model and saying that the kata's text and files, also of private katas, are sent to it.

#### Scenario: Author lists checks
- **WHEN** `alice` requests the checks of `alice/go-worker-pool`
- **THEN** she receives the checks newest first, each with target, trigger, state, outcome, findings with recommendations, and for a version its state

#### Scenario: Wait for a check
- **WHEN** `alice` requests a queued check with `wait=50` and it is stored after 20 seconds
- **THEN** the answer comes after about 20 seconds with state `done`

#### Scenario: Learner
- **WHEN** `bob` requests the checks of `alice/go-worker-pool`
- **THEN** he receives status 403 with code `forbidden`

#### Scenario: Admin and a private kata
- **WHEN** admin `carol` requests the checks of `alice`'s private kata
- **THEN** she receives them

#### Scenario: Dry run that would be held for quality
- **WHEN** `alice`'s dry run of `main` ends `flagged` with only quality flags
- **THEN** the check carries hold reason `quality`

### Requirement: AI submissions list
Admins SHALL be able to list everything the instance's AI judged, kata checks and platform review jobs, as one list, newest first and paged, with `GET /api/v1/admin/ai/submissions`, filtered by kind (`kata_check` or `review`), status (`pending`, `held`, `ok`, `advice`, `flagged`, `needs_work`, `passed` or `failed`), flagged only, a text matching the kata, its owner or the learner, and a date range; each item SHALL carry its kind, subject, status, whether it is flagged, for a kata check with outcome `flagged` its hold reason, its counts and its time. `GET /api/v1/admin/ai/submissions/{kind}/{id}` SHALL return one item with the full check or review. A kata check SHALL count as flagged when its outcome is `flagged`, and a platform review when it carries the flag `possible_prompt_injection`. Admins SHALL also be able to read an overview with `GET /api/v1/admin/ai/overview`: the number and the newest of the versions waiting or held, the spend of today and of the month against the monthly cap with whether the warning threshold is reached, the newest flagged items, and the AI status.

#### Scenario: Filtered list
- **WHEN** an admin requests `GET /api/v1/admin/ai/submissions?kind=kata_check&status=held`
- **THEN** the answer lists the held kata versions' checks with `total` and `nextOffset`

#### Scenario: Flagged review
- **WHEN** a platform review of `bob`'s `submission/2` carries the flag `possible_prompt_injection`
- **THEN** `GET /api/v1/admin/ai/submissions?flagged=true` lists it with kind `review`, the learner `bob` and status `needs_work`

#### Scenario: Learner
- **WHEN** `bob` requests `GET /api/v1/admin/ai/submissions`
- **THEN** he receives status 403 with code `forbidden`

#### Scenario: Overview
- **WHEN** an admin requests `GET /api/v1/admin/ai/overview` with one held version, a cap of 50 dollars and 41 dollars spent this month
- **THEN** the answer counts one waiting version, has the month's spend 41 against 50 with the warning reached, and lists the held version among the flagged items

#### Scenario: Held for quality
- **WHEN** `v1.2.0` of `alice/go-worker-pool` is held by a check with only quality flags
- **THEN** `GET /api/v1/admin/ai/submissions?status=held` lists it as flagged with hold reason `quality`
