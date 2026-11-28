## ADDED Requirements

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

## MODIFIED Requirements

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
