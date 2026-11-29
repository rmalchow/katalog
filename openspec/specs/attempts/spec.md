# attempts Specification

## Purpose
TBD - created by archiving change attempts-and-reviews. Update Purpose after archive.
## Requirements
### Requirement: Starting an attempt
A signed-in user SHALL be able to start an attempt at a published kata with `POST /api/v1/attempts`, naming the kata as `<owner>/<name>` and optionally a published version, defaulting to the kata's latest version. Starting SHALL create a repository of kind `attempt`, owned by the learner, with visibility `signed_in`, whose branch `main` points at the version's commit and contains that commit's history and no other refs of the kata repository. The response SHALL contain the attempt with its clone URL. A kata that does not exist, is a draft, or a version that is not published SHALL be answered with status 404 and code `not_found`.

#### Scenario: Start at the latest version
- **WHEN** `bob` posts `{"kata":"alice/go-worker-pool"}` while `v1.0.0` is its latest version
- **THEN** the response has status 201, `version` `v1.0.0`, `status` `in_progress` and a `cloneUrl` under `/git/bob/`, and a clone of it has `main` at the commit of `v1.0.0`

#### Scenario: Start at an older version
- **WHEN** `bob` posts `{"kata":"alice/go-worker-pool","version":"v1.0.0"}` while `v1.1.0` is the latest
- **THEN** the attempt's version is `v1.0.0`

#### Scenario: Later kata commits not copied
- **WHEN** `alice` has pushed commits and tags after `v1.0.0` and `bob` starts an attempt at `v1.0.0`
- **THEN** the attempt repository contains none of those commits or tags

#### Scenario: Draft kata
- **WHEN** `bob` starts an attempt at a kata without a published version
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Git hosting unavailable
- **WHEN** an attempt is started while the git service cannot be reached
- **THEN** the request fails with status 503 and code `git_unavailable` and no attempt or repository record exists

### Requirement: Attempt repository names
An attempt repository SHALL be named after the kata followed by a hyphen and the lowest number greater than every number already used in that form among the learner's repositories, shortening the kata name when the result would exceed the repository name length. A learner SHALL be able to have several attempts at the same kata.

#### Scenario: Second attempt at the same kata
- **WHEN** `bob` already has the attempt `go-worker-pool-1` and starts another attempt at `alice/go-worker-pool`
- **THEN** the new attempt's repository is named `go-worker-pool-2`

#### Scenario: Name taken by another repository
- **WHEN** `bob` owns a kata named `go-worker-pool-1` and starts his first attempt at `alice/go-worker-pool`
- **THEN** the attempt's repository is named `go-worker-pool-2`

### Requirement: Saving work
Pushing to an attempt repository SHALL only save work: it SHALL NOT create a submission or change the attempt's status. Only the learner SHALL be able to push to their attempt. The attempt's last activity SHALL be the latest of its last push, last submission, last review and start.

#### Scenario: Push is not a submission
- **WHEN** `bob` pushes a commit to `main` of his attempt
- **THEN** the attempt has no new submission, its status is unchanged and its last activity is the time of the push

#### Scenario: Push by another user
- **WHEN** `carol` pushes to `bob`'s attempt repository
- **THEN** she receives status 403

### Requirement: Submissions
The learner SHALL be able to submit a commit with `POST /api/v1/attempts/{id}/submissions` giving its full object id. The commit SHALL be present in the attempt repository and reachable from `main`. The server SHALL number submissions per attempt from 1, create the tag `submission/<number>` on the commit, and record the submission. Only the learner SHALL be able to submit. A commit SHALL be submitted at most once per attempt. While the instance's review mode is `on_submit`, recording a submission SHALL also queue a platform review of it within the review quotas; a submission SHALL be recorded whether or not the review can be queued.

#### Scenario: Submit a pushed commit
- **WHEN** `bob` has pushed `a1b2c3…` to `main` and submits it as his first submission
- **THEN** the response has status 201, `number` 1 and `tag` `submission/1`, and the attempt repository has `refs/tags/submission/1` pointing at `a1b2c3…`

#### Scenario: Commit not pushed
- **WHEN** `bob` submits a commit id the attempt repository does not contain
- **THEN** he receives status 422 with code `unknown_commit`

#### Scenario: Commit not on main
- **WHEN** `bob` submits a commit that is only on another branch
- **THEN** he receives status 422 with code `commit_not_on_branch`

#### Scenario: Abbreviated commit id
- **WHEN** `bob` submits `{"commit":"a1b2c3"}`
- **THEN** he receives status 400 with code `bad_request`

#### Scenario: Same commit twice
- **WHEN** `bob` submits a commit that is already a submission of the attempt
- **THEN** he receives status 409 with code `already_submitted`

#### Scenario: Another user submits
- **WHEN** `carol` posts a submission to `bob`'s attempt
- **THEN** she receives status 403 with code `forbidden`

#### Scenario: Review queued on submit
- **WHEN** the review mode is `on_submit` and `bob` submits his attempt
- **THEN** the submission is recorded and a platform review of it is queued

#### Scenario: Quota used up on submit
- **WHEN** the review mode is `on_submit` and `bob` has used his daily platform reviews
- **THEN** the submission is recorded with status 201 and no platform review is queued

### Requirement: Protected submission tags
In attempt repositories, a push SHALL NOT create, move or delete the ref `refs/tags/submission` or any ref under `refs/tags/submission/`. Tags the server creates for submissions SHALL NOT be subject to this restriction.

#### Scenario: Learner creates a submission tag
- **WHEN** `bob` pushes the tag `submission/1` to his attempt
- **THEN** the push is rejected and his git output contains `remote: katalog: refs/tags/submission/1:` followed by the reason

#### Scenario: Learner moves a submission tag
- **WHEN** `bob` force-pushes `submission/1` to another commit
- **THEN** the push is rejected with a reason for `refs/tags/submission/1`

#### Scenario: Blocking tag name
- **WHEN** `bob` pushes the tag `submission`
- **THEN** the push is rejected

#### Scenario: Kata repository unaffected
- **WHEN** `alice` pushes the tag `submission/1` to her kata repository
- **THEN** the push is not rejected by this requirement

### Requirement: Attempt status and progress
An attempt's status SHALL be `in_progress` while it has no submission; otherwise `passed` once the deciding review of any of its submissions has the verdict `passed`; otherwise `needs_corrections` when the deciding review of its latest submission has the verdict `needs_work`; otherwise `submitted`. Its progress SHALL be the number of objectives met in the deciding review of its latest reviewed submission, out of the number of objectives of its version, and SHALL be 0 before any review. A passed attempt SHALL carry `passedTrust`, the trust of the highest-ranked deciding review with verdict `passed` among its submissions (`self_reported`, `trusted` or `reviewer`); an attempt that is not passed SHALL carry `passedTrust` `null`. The status, progress and `passedTrust` SHALL be updated whenever a submission or review is added.

#### Scenario: Needs corrections
- **WHEN** the only submission's deciding review has verdict `needs_work` with 2 of 3 objectives met
- **THEN** the attempt's status is `needs_corrections` and its progress is 2 of 3

#### Scenario: Resubmitted
- **WHEN** a second submission is added after a `needs_work` review of the first
- **THEN** the status is `submitted` and the progress is still that of the first submission

#### Scenario: Passed
- **WHEN** the deciding review of the latest submission has verdict `passed`
- **THEN** the status is `passed`, the progress is 3 of 3 and the attempt records when it was passed

#### Scenario: Passed stays passed after a later submission
- **WHEN** a submission after a passed one receives a `needs_work` review
- **THEN** the status stays `passed` and the progress is that of the later submission

#### Scenario: Trust of a self-reported pass
- **WHEN** the attempt was passed by the deciding `ai` review of its only submission
- **THEN** its `passedTrust` is `self_reported`

#### Scenario: Platform pass after a self-reported pass
- **WHEN** `submission/1` was passed by an `ai` review and `submission/2` is passed by a `server_ai` review
- **THEN** the attempt's `passedTrust` is `trusted` and it keeps the time it was first passed

### Requirement: Listing own attempts
A signed-in user SHALL be able to list their own attempts with `GET /api/v1/attempts`, each with the kata's owner, name and title, the attempted version's summary, languages, tools, topics, difficulty and estimated minutes, version, repository name, branch, clone URL, status, progress, start time, last activity, time passed and number of submissions. The parameter `state` SHALL filter to `open` (not passed) or `completed` (passed) attempts, and `status` to attempts with that status. The parameters `language`, `tool` and `topic` SHALL match when the attempted version lists the value, `difficulty` exactly, `maxMinutes` (1 to 10000) estimated minutes up to the value, and `owner` the kata's owner's handle case-insensitively or `katalog` for platform katas. `q` (at most 500 characters) SHALL match an attempt when each of its words, as runs of letters and digits, occurs case-insensitively in the kata's name or the attempted version's title or summary. All filters SHALL be combined with AND. `sort` SHALL order by `activity` (most recent activity first, the default), `started` (most recently started first) or `title` (the attempted version's title, or the kata's name when it is empty, case-insensitively), ties broken by the more recently started attempt. The parameters `offset` (0 or more, default 0) and `limit` (1 to 100) SHALL select the positions `offset + 1` to `offset + limit` of that order; without `limit` every attempt from `offset` on SHALL be returned. Every answer SHALL contain `total`, the number of attempts the same request would yield without `offset` and `limit`, and `nextOffset`, which SHALL be `offset + limit` when `limit` is given and that is less than `total`, and `null` otherwise. Invalid parameters SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Open attempts
- **WHEN** `bob` has one passed and one unpassed attempt and requests `GET /api/v1/attempts?state=open`
- **THEN** only the unpassed attempt is returned

#### Scenario: Needs corrections
- **WHEN** `bob` has attempts with the statuses `in_progress`, `needs_corrections` and `passed` and requests `status=needs_corrections`
- **THEN** only the attempt with status `needs_corrections` is returned

#### Scenario: Filters of the attempted version
- **WHEN** `bob` attempted `v1.0.0` of `alice/go-worker-pool`, which lists the topic `concurrency`, and its latest version `v2.0.0` no longer does, and he requests `topic=concurrency&owner=alice`
- **THEN** that attempt is returned

#### Scenario: Words
- **WHEN** `bob` has attempts at `alice/go-worker-pool` titled `Worker pool with channels` and `katalog/sql-joins` titled `Joins by example`, and requests `q=pool%20channels`
- **THEN** only the attempt at `alice/go-worker-pool` is returned

#### Scenario: Order by title
- **WHEN** `bob` has those two attempts and requests `sort=title`
- **THEN** the attempt at `katalog/sql-joins` comes first

#### Scenario: Resume information
- **WHEN** `bob` lists his attempts from a new workspace
- **THEN** each attempt carries the clone URL, repository name and branch needed to clone it

#### Scenario: Languages of the attempted version
- **WHEN** `bob` has an attempt at a kata version whose manifest lists the language `go` and no tools
- **THEN** the attempt's kata carries the languages `["go"]` and an empty list of tools

#### Scenario: Pages of attempts
- **WHEN** `bob` has 23 attempts and requests `limit=10`, then `offset=10&limit=10`, then `offset=20&limit=10`
- **THEN** the answers hold 10, 10 and 3 attempts, each attempt exactly once, with `total` 23 and `nextOffset` 10, 20 and `null`

#### Scenario: Unpaged by default
- **WHEN** `bob` has 23 attempts and requests `GET /api/v1/attempts`
- **THEN** all 23 are returned, most recent activity first, with `total` 23 and `nextOffset` `null`

#### Scenario: Invalid limit
- **WHEN** a client requests `GET /api/v1/attempts?limit=101`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Invalid status
- **WHEN** a client requests `GET /api/v1/attempts?status=done`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Invalid order
- **WHEN** a client requests `GET /api/v1/attempts?sort=newest`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/attempts`
- **THEN** it receives status 401

### Requirement: Attempt detail
Any signed-in user SHALL be able to read an attempt with `GET /api/v1/attempts/{id}`, including the version's objectives with their state in the latest reviewed submission, and every submission with its reviews, each review with its `details`, the state of the submission's most recent platform review job with when it was queued and started, or `null` when it has none, and `aiReviewAvailability`, the `canRequest` and `reason` of the submission's platform review state for the reader. There SHALL be no spoiler protection. An unknown attempt SHALL be answered with status 404 and code `not_found`.

#### Scenario: Another learner reads an attempt
- **WHEN** `carol` requests `bob`'s attempt
- **THEN** she receives status 200 with its submissions and reviews

#### Scenario: Submissions in order
- **WHEN** an attempt has two submissions with reviews
- **THEN** the detail lists `submission/1` before `submission/2`, each with its reviews

#### Scenario: Platform review in progress
- **WHEN** a platform review of `submission/2` is running
- **THEN** the detail's `submission/2` carries `aiReview` with state `running`

#### Scenario: Platform review already stored
- **WHEN** `bob` reads his attempt whose `submission/1`, the latest, has its one platform review
- **THEN** `submission/1` carries `aiReviewAvailability` with `canRequest` false and `reason.code` `ai_quota_submission`

### Requirement: Attempts of a kata
Any signed-in user SHALL be able to read the attempts of a kata with `GET /api/v1/katas/{owner}/{name}/attempts`: the number of attempts started and passed at any version of the kata, and a page of its attempts, newest first, paged by `after` and `limit` as the kata catalogue. A kata the requester may not see SHALL be answered with status 404.

#### Scenario: Author's counts
- **WHEN** two attempts at `alice/go-worker-pool` exist and one of them is passed
- **THEN** the response has `started` 2 and `passed` 1

#### Scenario: Draft of another user
- **WHEN** `bob` requests the attempts of `alice`'s draft kata
- **THEN** he receives status 404

### Requirement: Kata updates during an attempt
An attempt SHALL keep the version it was started at, and its objectives and reviews SHALL refer to that version, regardless of later versions of the kata. Bringing a later version into an attempt SHALL be left to the learner's git operations; pushing a merge of a later version tag SHALL be accepted like any other push.

#### Scenario: Learner merges a new version
- **WHEN** `alice` publishes `v1.1.0` and `bob` fetches it from the kata repository, merges it into his attempt and pushes
- **THEN** the push is accepted and the attempt's version remains `v1.0.0`

### Requirement: Attempts at private katas
Attempts at a kata that became private SHALL remain readable, listable, submittable and reviewable as before, with the kata's owner, name and title and the attempted version's objectives. In attempt responses the kata SHALL carry `available`, false when the requester may not read the kata. Starting an attempt at a private kata SHALL be answered with status 404 and code `not_found`, also for users who may write it.

#### Scenario: Learner keeps working
- **WHEN** `alice` makes `go-worker-pool` private while `bob` has the attempt `go-worker-pool-1`
- **THEN** `bob` can read, push to and submit his attempt, its detail names `alice/go-worker-pool` with `available` false, and an AI review can be posted on his submission

#### Scenario: Author still reviews
- **WHEN** `alice` reads `bob`'s attempt at her private kata
- **THEN** its kata carries `available` true and she can post a human review

#### Scenario: Kata repository not fetchable
- **WHEN** `bob` fetches from `/git/alice/go-worker-pool.git` after the kata became private
- **THEN** he receives status 404

#### Scenario: Start at a private kata
- **WHEN** `alice` starts an attempt at her own private kata
- **THEN** she receives status 404 with code `not_found`

### Requirement: Attempt facets
A signed-in user SHALL be able to list the values of one attempt filter with `GET /api/v1/attempts/facets`, taking `field` as one of `language`, `tool`, `topic`, `difficulty` and `owner`, `term` of at most 100 characters, `limit` from 1 to 50 (default 10) and the attempt listing's filters with its validation. The values SHALL be taken from the attempted versions of the attempts `GET /api/v1/attempts` would return to the user with the same filters, the requested field's own filter cleared, owner values being the attempted katas' owners, and each SHALL carry the number of such attempts that list it. Term matching, value order and owner values SHALL be as for the search's facet value suggestions. Filtering the attempt listing by a returned value together with the same other filters SHALL yield as many attempts as its count. Invalid parameters SHALL be rejected with status 400 and code `bad_request`; anonymous requests SHALL receive status 401.

#### Scenario: Owners of open attempts
- **WHEN** `bob` has three open attempts at katas of `alice`, one at a platform kata and one passed attempt at a kata of `carol`, and requests `field=owner&term=a&state=open`
- **THEN** he receives `{"values":[{"value":"alice","count":3},{"value":"katalog","count":1}]}`

#### Scenario: Only own attempts
- **WHEN** only `dave` has an attempt at a kata listing `wasm` and `bob` requests `field=topic&term=wasm`
- **THEN** `bob` receives no values

#### Scenario: Not a facet
- **WHEN** `bob` requests `field=status`
- **THEN** he receives status 400 with code `bad_request`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/attempts/facets?field=topic`
- **THEN** it receives status 401

### Requirement: Deleting attempts
The learner SHALL be able to delete an attempt without submissions with `DELETE /api/v1/attempts/{id}`, answered with status 204. Deleting SHALL remove the attempt, its repository with its storage and every notification about the attempt, and SHALL unlink questionnaires linked to it. Afterwards the attempt SHALL be answered with status 404 and SHALL count in no listing, attempt count or activity. An attempt with a submission SHALL NOT be deleted: the request SHALL be answered with status 409 and code `attempt_submitted`. Another user SHALL receive status 403 with code `forbidden`; when the storage cannot be removed the request SHALL fail with status 503 and code `git_unavailable` and the attempt SHALL remain.

#### Scenario: Started by mistake
- **WHEN** `bob` deletes his attempt `go-worker-pool-3`, which has no submission
- **THEN** he receives status 204, `GET /api/v1/attempts/{id}` answers 404, `/git/bob/go-worker-pool-3.git` no longer exists and `alice`'s `attempt_started` notification about it is gone

#### Scenario: Kata counts
- **WHEN** `alice/go-worker-pool` had 2 attempts started and `bob` deletes one of them
- **THEN** `GET /api/v1/katas/alice/go-worker-pool/attempts` answers `started` 1

#### Scenario: Linked questionnaire
- **WHEN** `bob` deletes an attempt his agent linked a questionnaire to
- **THEN** the questionnaire remains, linked to no attempt

#### Scenario: Attempt with a submission
- **WHEN** `bob` deletes an attempt that has `submission/1`
- **THEN** he receives status 409 with code `attempt_submitted` and the attempt is unchanged

#### Scenario: Another user
- **WHEN** `carol` deletes `bob`'s attempt
- **THEN** she receives status 403 with code `forbidden`

### Requirement: Abandoning attempts
The learner SHALL be able to abandon any of their attempts with `PUT /api/v1/attempts/{id}/abandoned` and restore it with `DELETE /api/v1/attempts/{id}/abandoned`, each idempotent and answered with status 200 and the attempt's detail. Attempt responses SHALL carry `abandonedAt`, when the attempt was abandoned, or `null`. Abandoning and restoring SHALL change nothing else about the attempt, its kata's counts or the learner's activity, except that an abandoned attempt is not counted among the learner's open attempts; an abandoned attempt SHALL remain readable, pushable, submittable and reviewable. `GET /api/v1/attempts` and `GET /api/v1/attempts/facets` SHALL take `abandoned`: `exclude` (the default) leaves abandoned attempts out, `include` lists them with the others, `only` lists only them; any other value SHALL be rejected with status 400 and code `bad_request`. Another user SHALL receive status 403 with code `forbidden`.

#### Scenario: Abandon a submitted attempt
- **WHEN** `bob` abandons `go-worker-pool-1`, which has two submissions with reviews
- **THEN** he receives status 200 with `abandonedAt` set, and its submissions, reviews, status, progress and last activity are unchanged

#### Scenario: Left out by default
- **WHEN** `bob` has three attempts, one of them abandoned, and requests `GET /api/v1/attempts`
- **THEN** two attempts are returned with `total` 2

#### Scenario: Abandoned ones on request
- **WHEN** `bob` requests `GET /api/v1/attempts?abandoned=include`, then `?abandoned=only`
- **THEN** the first answer holds all three attempts, the second only the abandoned one

#### Scenario: Restore
- **WHEN** `bob` restores his abandoned attempt
- **THEN** its `abandonedAt` is `null` and `GET /api/v1/attempts` returns it again

#### Scenario: Kata counts unchanged
- **WHEN** `bob` abandons his passed attempt at `alice/go-worker-pool`
- **THEN** the kata's `started` and `passed` counts are unchanged

#### Scenario: Invalid value
- **WHEN** a client requests `GET /api/v1/attempts?abandoned=yes`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Another user
- **WHEN** `carol` requests `PUT /api/v1/attempts/{id}/abandoned` for `bob`'s attempt
- **THEN** she receives status 403 with code `forbidden`

### Requirement: Quizzes of an attempt
The attempt detail SHALL carry `quizzes`, one entry per quiz of the attempted version, each with id, title, `when`, `path` `answers/<id>.yaml`, `state`, `submittedAt`, `answers` and `problems`, read from the answer file at the tip of the attempt's `main` and checked by the answer file rules. `state` SHALL be `missing` without a file, `unanswered` without any answer, `partial` when an answer is present but the file is not answered, `answered` when it is, and `unknown` when the files cannot be read, which SHALL NOT fail the request. `answers` SHALL map question ids to the answers present, null in states `missing`, `unanswered` and `unknown`. Every reader of the attempt SHALL receive `quizzes`.

#### Scenario: Prediction answered
- **WHEN** `carol` reads `bob`'s attempt at `katalog/go-dejava-zero-values` v1.1.0 whose `main` has an answered `answers/prediction.yaml` and an empty `answers/reflection.yaml`
- **THEN** `quizzes` holds `prediction` with `state` `answered`, its `submittedAt` and answers, and `reflection` with `state` `unanswered`

#### Scenario: Files not written yet
- **WHEN** `bob` started his attempt on the web and never ran the CLI
- **THEN** both quizzes have `state` `missing`

#### Scenario: Typed with a problem
- **WHEN** `answers/prediction.yaml` answers `panics` with `d`
- **THEN** `prediction` has `state` `partial` and a problem naming `panics`

#### Scenario: Git unavailable
- **WHEN** the git service cannot be reached while `bob` reads his attempt
- **THEN** he receives status 200 and every quiz has `state` `unknown`

#### Scenario: Version without quizzes
- **WHEN** an attempt is at a format version 1 version
- **THEN** `quizzes` is `[]`

### Requirement: Attempt workspace
An attempt MAY be linked to one workspace of its learner, the one it is worked in. `POST /api/v1/attempts` SHALL accept an optional `workspace` as `<owner>/<name>`, and `PUT /api/v1/attempts/{id}/workspace` with `{"workspace":"<owner>/<name>"}` SHALL set or replace the link of the caller's own attempt; for another user's attempt it SHALL answer status 403 with code `forbidden`, as abandoning does. A workspace that does not exist or is not the caller's SHALL be refused with status 400 and code `unknown_workspace`, and a refused start SHALL create nothing. Every read of an attempt SHALL carry `workspace`, the workspace's current `<owner>/<name>`, and `workspaceId`, both null without a link and null for every reader other than the learner. Deleting the workspace SHALL remove the link.

#### Scenario: Started in a workspace
- **WHEN** `bob` posts `{"kata":"katalog/go-worker-pool","workspace":"bob/go-practice"}`
- **THEN** the response has status 201, `workspace` `bob/go-practice` and `workspaceId` the workspace's id

#### Scenario: Linked later
- **WHEN** `bob` puts `{"workspace":"bob/go-practice"}` to `/api/v1/attempts/{id}/workspace` of his attempt without a link
- **THEN** his next read of the attempt carries `workspace` `bob/go-practice`

#### Scenario: Someone else's workspace
- **WHEN** `bob` starts an attempt with `workspace` `alice/go-practice`
- **THEN** he receives status 400 with code `unknown_workspace` and no attempt is created

#### Scenario: Private to the learner
- **WHEN** `alice`, the kata's owner, reads `bob`'s attempt linked to `bob/go-practice`
- **THEN** its `workspace` and `workspaceId` are null

#### Scenario: Workspace deleted
- **WHEN** `bob` deletes his workspace `go-practice`
- **THEN** his attempts linked to it are read with `workspace` null

