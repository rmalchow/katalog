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
The learner SHALL be able to submit a commit with `POST /api/v1/attempts/{id}/submissions` giving its full object id. The commit SHALL be present in the attempt repository and reachable from `main`. The server SHALL number submissions per attempt from 1, create the tag `submission/<number>` on the commit, and record the submission. Only the learner SHALL be able to submit. A commit SHALL be submitted at most once per attempt.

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
An attempt's status SHALL be `in_progress` while it has no submission; otherwise `passed` once the deciding review of any of its submissions has the verdict `passed`; otherwise `needs_corrections` when the deciding review of its latest submission has the verdict `needs_work`; otherwise `submitted`. Its progress SHALL be the number of objectives met in the deciding review of its latest reviewed submission, out of the number of objectives of its version, and SHALL be 0 before any review. The status and progress SHALL be updated whenever a submission or review is added.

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

### Requirement: Listing own attempts
A signed-in user SHALL be able to list their own attempts with `GET /api/v1/attempts`, most recent activity first, each with the kata's owner, name and title, the attempted version's languages and tools, version, repository name, branch, clone URL, status, progress, start time, last activity, time passed and number of submissions. The parameter `state` SHALL filter to `open` (not passed) or `completed` (passed) attempts; any other value SHALL be rejected with status 400 and code `bad_request`.

#### Scenario: Open attempts
- **WHEN** `bob` has one passed and one unpassed attempt and requests `GET /api/v1/attempts?state=open`
- **THEN** only the unpassed attempt is returned

#### Scenario: Resume information
- **WHEN** `bob` lists his attempts from a new workspace
- **THEN** each attempt carries the clone URL, repository name and branch needed to clone it

#### Scenario: Languages of the attempted version
- **WHEN** `bob` has an attempt at a kata version whose manifest lists the language `go` and no tools
- **THEN** the attempt's kata carries the languages `["go"]` and an empty list of tools

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `GET /api/v1/attempts`
- **THEN** it receives status 401

### Requirement: Attempt detail
Any signed-in user SHALL be able to read an attempt with `GET /api/v1/attempts/{id}`, including the version's objectives with their state in the latest reviewed submission, and every submission with its reviews. There SHALL be no spoiler protection. An unknown attempt SHALL be answered with status 404 and code `not_found`.

#### Scenario: Another learner reads an attempt
- **WHEN** `carol` requests `bob`'s attempt
- **THEN** she receives status 200 with its submissions and reviews

#### Scenario: Submissions in order
- **WHEN** an attempt has two submissions with reviews
- **THEN** the detail lists `submission/1` before `submission/2`, each with its reviews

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

