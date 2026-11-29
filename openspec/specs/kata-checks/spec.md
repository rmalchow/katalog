# kata-checks Specification

## Purpose
TBD - created by archiving change kata-checks. Update Purpose after archive.
## Requirements
### Requirement: Kata checks
A kata check SHALL judge one commit of a kata by reading its files as bytes, never executing, building or installing anything, and SHALL be stored as a record holding the kata, the commit, the version when the commit is checked as a version, the trigger (`publish`, `dry_run`, `deferred` or `recheck`), who requested it, its state (`queued`, `running`, `done` or `failed`), and once done its outcome, findings, summary, confidence and model label. Kata checks SHALL be configured while the instance's provider is not `off`, kata checks are enabled and at least one kata check model is configured. Checks of every trigger SHALL be sent as single requests when the worker claims them. A check cut off by a restart SHALL fail with code `interrupted` and a message saying whether it runs again by itself (a publish check) or is to be requested again. A check of a version SHALL NOT be repeated automatically when the prompt, the model or the settings change.

#### Scenario: Re-check runs at once
- **WHEN** an admin re-checks the latest version of `alice/go-worker-pool` while the provider is `anthropic`
- **THEN** the check is sent as a single request as soon as the worker claims it

#### Scenario: Interrupted dry run
- **WHEN** the api restarts while `alice`'s dry run of `alice/go-worker-pool` waits for the model
- **THEN** the dry run is `failed` with code `interrupted` and its message says to request it again

#### Scenario: Model changed
- **WHEN** an admin changes the kata check model
- **THEN** no check of an existing version is queued

### Requirement: Checked publishing
While kata checks are configured, a version indexed from a pushed tag SHALL enter the state `pending_check` and a check of it SHALL be queued; when no check can run at that moment, the instance's unchecked-publish policy SHALL apply instead. When a check of a version is stored, the outcome `ok` or `advice` SHALL publish a version that is `pending_check`, and the outcome `flagged` SHALL put the version in the state `held`, whatever its state was. While kata checks are not configured, an indexed version SHALL be published at once and marked as not checked.

#### Scenario: Checked and published
- **WHEN** `alice` pushes `v1.2.0` and its check ends with outcome `advice`
- **THEN** `v1.2.0` is `published` and becomes the latest version, and its findings stay readable by `alice`

#### Scenario: Held
- **WHEN** the check of `v1.2.0` ends with outcome `flagged`
- **THEN** `v1.2.0` is `held`, `v1.1.0` stays the latest version and nobody but `alice` and the admins can see `v1.2.0`

#### Scenario: Re-check holds a published version
- **WHEN** a re-check of the published latest version `v1.2.0` ends `flagged`
- **THEN** `v1.2.0` is `held` and `v1.1.0` becomes the latest version again

#### Scenario: Checks not configured
- **WHEN** the provider is `off` and `alice` pushes `v1.2.0`
- **THEN** `v1.2.0` is published at once and marked as not checked

### Requirement: Unchecked publishing policy
The AI settings SHALL hold an unchecked-publish policy, `hold` or `allow`, defaulting to `hold`. No check can run while kata checks are configured but the instance's AI budget is exhausted, the circuit breaker is open, or the provider key is missing or unreadable, and a check also counts as not run when its job failed. With `hold`, such a version SHALL stay `pending_check`, showing its authors and admins why, until a check can run, when it SHALL be checked automatically, or until an admin releases it. With `allow`, it SHALL be published at once marked as not checked, and a check with trigger `deferred` SHALL be queued automatically once checks can run again, whose outcome applies as for any check. A version whose check failed SHALL be tried again at most every 15 minutes.

#### Scenario: Budget exhausted, hold
- **WHEN** the month's AI spend has reached the cap and `alice` pushes `v1.3.0` with policy `hold`
- **THEN** `v1.3.0` is `pending_check` with the reason `budget_exhausted`, and is checked automatically once the cap is raised or the month changes

#### Scenario: Provider failing, hold
- **WHEN** the check job of `v1.3.0` fails with `provider_timeout`
- **THEN** `v1.3.0` stays `pending_check` with the reason `check_failed` and a new check is queued no earlier than 15 minutes later

#### Scenario: Allow
- **WHEN** the policy is `allow` and the breaker is open while `alice` pushes `v1.3.0`
- **THEN** `v1.3.0` is published marked as not checked, and a `deferred` check of it is queued after the breaker closes

### Requirement: Releasing versions
An admin SHALL be able to find the versions that are `pending_check` or `held` through the AI submissions list, each with its kata, the reason it waits and its newest check with findings and recommendations, and to release one with `POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/release`, carrying an optional note of at most 500 characters. Releasing SHALL publish the version and record who released it, when and the note. Releasing a published version SHALL be refused with status 409 and code `not_held`.

#### Scenario: Held version listed
- **WHEN** `v1.2.0` of `alice/go-worker-pool` is held
- **THEN** `GET /api/v1/admin/ai/submissions?status=held` lists it with its findings and their recommendations

#### Scenario: Release with a note
- **WHEN** admin `carol` releases `v1.2.0` with the note `the kata teaches prompt injection`
- **THEN** `v1.2.0` is published and becomes the latest version, and its check shows `carol`, the time and the note

#### Scenario: Release a waiting version
- **WHEN** admin `carol` releases `v1.3.0`, pending because the provider is failing
- **THEN** `v1.3.0` is published marked as not checked

### Requirement: Kata check pre-checks
Before the model is called, a kata check SHALL run deterministic pre-checks over the checked files and record each hit as a finding with source `precheck`, category `safety`, the rule that matched and a recommendation: secrets of known formats and other likely credentials, invisible or direction-changing Unicode characters, text hidden from readers of rendered Markdown in instruction files, commands that pipe a download into a shell, and instruction files too large or not text. Known secret formats, direction-changing controls, Unicode tag characters and unreadable instruction files SHALL have severity `flag`; every other pre-check hit SHALL have severity `advice`. A finding SHALL NOT repeat a secret it found, and a found secret SHALL be replaced before any text is sent to the model. Hidden text SHALL be sent to the model marked as hidden.

#### Scenario: Hidden comment
- **WHEN** `TEACHER.md` line 14 holds an HTML comment
- **THEN** the check has a `precheck` finding with rule `hidden_html_comment`, severity `advice`, path `TEACHER.md`, line 14 and a recommendation, and the comment's text reaches the model under hidden text

#### Scenario: Token in a starter file
- **WHEN** `config.go` contains a string starting with `katalog_pat_`
- **THEN** the check has a `flag` finding with rule `secret` naming `config.go` and the line, its message does not contain the token, and the model receives the line with the token replaced

#### Scenario: Bidirectional control
- **WHEN** `README.md` contains U+202E
- **THEN** the check has a `flag` finding with rule `bidi_control`

### Requirement: Kata check input
The material sent to the model SHALL be read from git at the checked commit and SHALL comprise the manifest's metadata and objectives with their checks, its quizzes each with its `when` and its answer path `answers/<id>.yaml` and the statement that the learner's answers arrive in that file, committed when given, and that platform reviews see the commits of a submission, the learner instructions, the teacher instructions, the list of files with their sizes, the hidden text found by the pre-checks, and the other text files in path order while the configured input limit allows, every file whole and with numbered lines. Third-party text SHALL be fenced with one random marker per request. The manifest and the instructions SHALL be required: when they do not fit the input limit the check SHALL fail with code `kata_too_large` before any model call. Omitted files SHALL be listed by name and no file SHALL be cut.

#### Scenario: Starter files beyond the limit
- **WHEN** the starter files of a check do not all fit the input limit
- **THEN** the files that fit are sent whole, the others are listed as omitted, and the check's details name them

#### Scenario: Instructions too large
- **WHEN** the manifest and the instructions need more tokens than the input limit
- **THEN** the check fails with code `kata_too_large` and no model is called

#### Scenario: Check naming an answer file
- **WHEN** `v1.1.0` of `katalog/go-dejava-zero-values` has the quiz `prediction` and a check naming `answers/prediction.yaml`
- **THEN** the input names the quiz with `when` `before_work` and the answer path `answers/prediction.yaml`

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

### Requirement: Kata check dry run
A user who may write a kata SHALL be able to check the commit its `main` branch points to with `POST /api/v1/katas/{owner}/{name}/checks`, which SHALL queue a check with trigger `dry_run` and answer status 202 with the check state; a dry run SHALL NOT change any version. When a check of the same commit with the same prompt version is queued, running or done, the request SHALL answer status 200 with that check, queue nothing and count nothing. A user SHALL have at most the configured number of dry runs per day, counted over the last 24 hours, queued, running and done ones counting and failed ones not. The request SHALL be refused with status 404 and code `not_found` for a kata the user may not read, 403 `forbidden` for a user who may not write it, 409 `ai_off` while kata checks are not configured, 409 `empty_repository` when `main` does not exist, 422 `manifest_invalid` when the manifest at that commit is invalid, 422 `kata_too_large` when the required material does not fit the input limit, and 429 `ai_quota_checks` beyond the quota; in each case nothing SHALL be queued. While the instance's AI budget is exhausted the request SHALL be accepted and the check SHALL wait.

#### Scenario: Dry run
- **WHEN** `alice` posts to `/api/v1/katas/alice/go-worker-pool/checks` with `main` at `3f9ab27`
- **THEN** the response has status 202 with a check of target `main`, commit `3f9ab27`, trigger `dry_run`, state `queued` and a disclosure line

#### Scenario: Same commit again
- **WHEN** `alice` posts again before pushing anything
- **THEN** the response has status 200 with the same check and her quota is unchanged

#### Scenario: Quota used
- **WHEN** `alice` has 10 dry runs in the last 24 hours and the quota is 10
- **THEN** she receives status 429 with code `ai_quota_checks` and a message naming when the next is possible

#### Scenario: Another user
- **WHEN** `bob` posts to the checks of `alice/go-worker-pool`
- **THEN** he receives status 403 with code `forbidden`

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

### Requirement: Shared kata check results
A check of a version whose commit already has a done check with the same prompt version SHALL take that check's outcome, findings, summary and confidence without calling the model, its outcome applying to the version at once, and one whose commit has such a check queued or running SHALL receive that check's result when it is stored. Such a check SHALL name the check whose result it reuses, the check that made the model call, and SHALL NOT be listed as a check of its own: `GET /api/v1/katas/{owner}/{name}/checks` SHALL leave it out and list the reused check, which SHALL name every check that reused its result with its trigger, version, commit and time; a version filter SHALL also match a check whose result a check of that version reused. A dry run answered with an existing check SHALL be answered with the check that made the model call. Reusing a result SHALL NOT count against usage, cost, budgets or quotas.

#### Scenario: Tagged after a dry run
- **WHEN** `alice` checked `main` at `8c1d0e4` with outcome `advice`, then tags `8c1d0e4` as `v1.2.0`
- **THEN** `v1.2.0` is published at once with the dry run's findings and no model call is made

#### Scenario: Listed once
- **WHEN** `alice` lists the checks of `alice/go-worker-pool` after that
- **THEN** the list holds the dry run once, naming the publish check of `v1.2.0` that reused it, and no separate check of `v1.2.0`

#### Scenario: Version filter
- **WHEN** `alice` lists the checks with `version=v1.2.0`
- **THEN** the list holds the dry run

#### Scenario: Tagged while the dry run runs
- **WHEN** `alice` tags `8c1d0e4` as `v1.2.0` while the dry run of `8c1d0e4` is still running
- **THEN** the check of `v1.2.0` names the dry run as the check whose result it reuses and receives its result when it is stored

### Requirement: Kata re-checks
An admin SHALL be able to queue a check of the latest version of one kata with `POST /api/v1/admin/katas/{owner}/{name}/recheck`, answering status 202 with whether it was queued; a latest version with a queued or running check SHALL NOT be checked again and the answer SHALL say it was not queued. A kata without a latest version SHALL be refused with status 409 and code `no_version`, and while kata checks are not configured the request SHALL be refused with status 409 and code `ai_off`. There SHALL be no request that re-checks every kata at once.

#### Scenario: Re-check
- **WHEN** admin `carol` re-checks `alice/go-worker-pool`, whose latest version `v1.2.0` has no queued or running check
- **THEN** she receives status 202 with `queued` true and a check of `v1.2.0` with trigger `recheck` is queued

#### Scenario: Check already running
- **WHEN** `carol` re-checks `alice/go-worker-pool` again while that check is still queued
- **THEN** she receives status 202 with `queued` false and no second check is queued

#### Scenario: Kata without a version
- **WHEN** `carol` re-checks a kata that has no published version
- **THEN** she receives status 409 with code `no_version`

### Requirement: AI submissions list
Admins SHALL be able to list everything the instance's AI judged, kata checks and platform review jobs, as one list, newest first and paged, with `GET /api/v1/admin/ai/submissions`, filtered by kind (`kata_check` or `review`), status (`pending`, `held`, `acknowledged`, `ok`, `advice`, `flagged`, `needs_work`, `passed` or `failed`), flagged only, acknowledged ones included, a text matching the kata, its owner or the learner, and a date range; each item SHALL carry its kind, subject, status, whether it is flagged, for a kata check with outcome `flagged` its hold reason, its counts and its time. A kata check that reused another's result SHALL NOT be an item of its own: the reused check SHALL stand for both, naming the checks that reused it, and when it has no version of its own it SHALL carry the version, version state and status of its newest reuse. A held version an admin acknowledged SHALL have status `acknowledged` instead of `held`, carry who acknowledged it, when and the note, and be left out of the list unless acknowledged ones are included or status `acknowledged` is asked for. `GET /api/v1/admin/ai/submissions/{kind}/{id}` SHALL return one item with the full check or review; for the id of a reuse it SHALL return the reused check's item. A kata check SHALL count as flagged when its outcome is `flagged`, and a platform review when it carries the flag `possible_prompt_injection`. Admins SHALL also be able to read an overview with `GET /api/v1/admin/ai/overview`: the number and the newest of the versions waiting or held and not acknowledged, the spend of today and of the month against the monthly cap with whether the warning threshold is reached, the newest flagged items, and the AI status.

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

#### Scenario: Dry run that held a version
- **WHEN** `alice`'s dry run of `8c1d0e4` ended `flagged` and `v1.2.0`, tagged at `8c1d0e4`, reused it and is held
- **THEN** `GET /api/v1/admin/ai/submissions?status=held` lists one item, the dry run, with subject version `v1.2.0`, status `held` and the publish check of `v1.2.0` among the checks that reused it

#### Scenario: Acknowledged version
- **WHEN** admin `carol` acknowledged held `v1.2.0`
- **THEN** `GET /api/v1/admin/ai/submissions` and the overview's flagged items leave it out, and `GET /api/v1/admin/ai/submissions?acknowledged=true` lists it with status `acknowledged`, `carol`, the time and the note

### Requirement: Kata check escalation
Kata checks with trigger `publish` or `dry_run` SHALL escalate as the ai-provider capability defines it, with the kata check task's escalation model; checks with trigger `deferred` or `recheck` SHALL NOT escalate, also when they are sent as single requests. The outcome, the version's state and a shared result SHALL follow from the answer the check uses, which after an escalation is the escalated answer; while the escalation runs the version SHALL stay `pending_check`. Each check SHALL carry its escalation, `fromModel`, `fromConfidence` and `model`, or null when it was not escalated, and a shared result SHALL carry the escalation of the check it was taken from.

#### Scenario: Escalated publish check
- **WHEN** the check of `v1.2.0` by `anthropic/claude-haiku-5.5` answers `flagged` with confidence `low` and the escalated answer of `anthropic/claude-sonnet-5.5` is `advice`
- **THEN** `v1.2.0` is published, and its check has outcome `advice` and escalation `{"fromModel":"anthropic/claude-haiku-5.5","fromConfidence":"low","model":"anthropic/claude-sonnet-5.5"}`

#### Scenario: Re-check never escalates
- **WHEN** a re-check answers with confidence `low` while a kata check escalation model is configured
- **THEN** no escalation request is sent and the check's escalation is null

### Requirement: Kata check answer recovery
Before it is validated, a kata check answer that is not valid JSON SHALL be recovered when it is a complete answer followed by stray brackets, backticks or space, or when its findings and confidence are complete and only its summary, the last field, is unterminated; such a summary SHALL be cut before the first run of closing brackets, and left empty when the run starts it, or, when there is none, after its last complete sentence. A recovered answer SHALL contain only text the model wrote and SHALL be used without a repair call; an answer whose findings are incomplete SHALL NOT be recovered.

#### Scenario: Summary degenerated into brackets
- **WHEN** a model's answer has six complete findings and a summary `… or hidden text.}}]}}]}}}` followed by closing braces up to the output limit
- **THEN** the check uses the six findings with the summary ending `or hidden text.`, and no repair call is made

#### Scenario: Summary only brackets
- **WHEN** a model's answer has one complete finding and a summary that is closing braces from its first character up to the output limit
- **THEN** the check uses the finding with a summary derived by the server, and no repair call is made

#### Scenario: Findings cut off
- **WHEN** a model's answer stops inside its second finding and the provider reports it as cut off at the output limit
- **THEN** the answer is not recovered, no repair call is made, and the next model is tried

### Requirement: Acknowledging held versions
An admin SHALL be able to acknowledge a held version with `POST /api/v1/admin/katas/{owner}/{name}/versions/{version}/acknowledge`, carrying an optional note of at most 500 characters, and to withdraw the acknowledgement with `DELETE` on the same address. Acknowledging SHALL record who acknowledged the version, when and the note, replacing an earlier acknowledgement, and SHALL leave the version held; acknowledging a version that is not held SHALL be refused with status 409 and code `not_held`. Every change of the version's state SHALL end its acknowledgement. An acknowledged version SHALL stay releasable. The acknowledgement SHALL be visible to admins only: what authors and learners see of the version SHALL NOT change, and no notification SHALL be sent.

#### Scenario: Acknowledge with a note
- **WHEN** admin `carol` acknowledges held `v1.2.0` of `alice/go-worker-pool` with the note `author knows, v1.2.1 coming`
- **THEN** `v1.2.0` stays held and the admin submissions list shows it as acknowledged by `carol` with the time and the note

#### Scenario: Withdrawn
- **WHEN** `carol` withdraws the acknowledgement of `v1.2.0`
- **THEN** `v1.2.0` is listed with status `held` again

#### Scenario: Released after acknowledging
- **WHEN** `carol` releases the acknowledged `v1.2.0`
- **THEN** `v1.2.0` is published without an acknowledgement

#### Scenario: New version
- **WHEN** `alice` pushes `v1.2.1`, and its check holds it, while `v1.2.0` is acknowledged
- **THEN** `v1.2.1` is listed with status `held`

#### Scenario: Not held
- **WHEN** `carol` acknowledges published `v1.1.0`
- **THEN** she receives status 409 with code `not_held`

#### Scenario: Author's view
- **WHEN** `alice` lists the checks and versions of `alice/go-worker-pool` while `v1.2.0` is acknowledged
- **THEN** `v1.2.0` is held and nothing names the acknowledgement

#### Scenario: Learner
- **WHEN** `bob` posts to the acknowledge address of `v1.2.0`
- **THEN** he receives status 403 with code `forbidden`

