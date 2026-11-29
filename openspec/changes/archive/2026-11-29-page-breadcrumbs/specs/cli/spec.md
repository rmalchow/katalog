## MODIFIED Requirements

### Requirement: Starting attempts
`katalog start <owner>/<kata>[@<version>]` SHALL start an attempt through the api and, unless `--no-clone` is given, clone it into the learner's attempts folder of the local layout when a base is known, else into `attempts/<name>/` of the workspace containing the current directory, or into `./<name>/` outside a workspace. Run in a workspace clone of the instance it talks to, it SHALL link the attempt to that workspace, and when the api refuses the workspace it SHALL warn and start the attempt without the link. It SHALL refuse to clone into an existing directory. It SHALL print the attempt's objectives and where its learner instructions are.

#### Scenario: Start in a workspace
- **WHEN** `bob` with base `/home/bob/Katalog` runs `katalog start katalog/go-worker-pool` in his workspace on `https://www.ktlg.dev`
- **THEN** the attempt `go-worker-pool-1` is started, cloned into `/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/` and reachable as `attempts/go-worker-pool-1/` of the workspace

#### Scenario: Start without a base
- **WHEN** no base is known and `bob` runs `katalog start katalog/go-worker-pool` in a workspace
- **THEN** the attempt is cloned into `attempts/go-worker-pool-1/` of the workspace

#### Scenario: Start an older version
- **WHEN** `bob` runs `katalog start alice/go-worker-pool@v1.0.0`
- **THEN** the api is asked to start the attempt at version `v1.0.0`

#### Scenario: Malformed reference
- **WHEN** `bob` runs `katalog start go-worker-pool`
- **THEN** no api request is sent and the exit code is 2

#### Scenario: Linked to the workspace
- **WHEN** `bob` runs `katalog start katalog/go-worker-pool` in his workspace `go-practice`
- **THEN** the api receives `{"kata":"katalog/go-worker-pool","workspace":"bob/go-practice"}`

#### Scenario: Workspace gone
- **WHEN** `bob` runs `katalog start katalog/go-worker-pool` in a clone of a workspace he has deleted
- **THEN** the command warns that the attempt is not linked to the workspace and the attempt is started

### Requirement: Resuming attempts
`katalog resume <attempt>` SHALL clone one of the user's attempts into the location `start` uses, or, when that location or the current directory already holds a clone of the attempt, fast-forward it from its remote and repair its credential configuration. When the attempt has no workspace and the command runs in a workspace clone of that instance, it SHALL link the attempt to that workspace, failing only with a warning. It SHALL then show the attempt's status.

#### Scenario: Resume on another machine
- **WHEN** `bob` with base `/home/bob/Katalog` runs `katalog resume go-worker-pool-1` in a fresh clone of his workspace
- **THEN** the attempt is cloned into `/home/bob/Katalog/ktlg.dev/bob/attempts/go-worker-pool-1/`

#### Scenario: Present in every workspace
- **WHEN** `go-worker-pool-1` was cloned from the workspace `go-practice` and `bob` runs `katalog resume go-worker-pool-1` in his workspace `rust-practice` under the same base
- **THEN** nothing is cloned and the existing clone is fast-forwarded

#### Scenario: Already cloned
- **WHEN** the clone exists and the remote has a newer commit on `main`
- **THEN** the clone is fast-forwarded to it

#### Scenario: Link added on resume
- **WHEN** `bob` runs `katalog resume go-worker-pool-1`, started before attempts had workspaces, in his workspace `go-practice`
- **THEN** the api receives `PUT /api/v1/attempts/<id>/workspace` with `{"workspace":"bob/go-practice"}`

#### Scenario: Link kept
- **WHEN** `go-worker-pool-1` is linked to `go-practice` and `bob` resumes it in `rust-practice`
- **THEN** no workspace request is sent

### Requirement: Writing answers back
`questionnaire create --from <file> --wait`, `questionnaire wait --from <file>` and `questionnaire get <id> --write <file>` SHALL, once the questionnaire is submitted, set every `answer` and `submittedAt` of the answer file from the api's result and commit only that file with the message `Answer quiz <quiz id>` and the trailer `Katalog-Questionnaire: <id>`, leaving every other change of the working tree and the index as it was, and SHALL NOT push; `--no-commit` SHALL write without committing. For a questionnaire that ended without answers they SHALL set the file's `questionnaire` to null and change nothing else. They SHALL refuse to write, with exit code 1 and the file left unchanged, when the file's `quiz` differs from the questionnaire's, when the file already holds an answer, or when the file is not in a git working tree. `questionnaire create <file> --journal`, `questionnaire wait <id> --journal` and `questionnaire get <id> --journal`, run in a workspace clone, SHALL write a submitted questionnaire as a journal entry `journal/<date>-<first 8 hex digits of the id>-<title slug>.yaml`, the date of submission in UTC and the slug of at most 40 lowercase letters, digits and hyphens, with its questions, answers and every `--topic` given, and SHALL commit only that file with the message `Journal: <title>`; `questionnaire create <file> --journal` SHALL link the new questionnaire to that workspace unless the body or `--attempt` links it to an attempt or kata; outside a workspace clone they SHALL fail with code `not_in_workspace` before any api request.

#### Scenario: Prediction written and committed
- **WHEN** `bob`'s agent runs `katalog questionnaire create --from answers/prediction.yaml --wait` at 10:40 and `bob` submits at 10:42
- **THEN** `answers/prediction.yaml` holds his answers and `submittedAt` `2026-11-29T10:42:07Z`, `HEAD` is a new commit `Answer quiz prediction` changing only that file, and nothing is pushed

#### Scenario: Other work untouched
- **WHEN** `zero/zero.go` has uncommitted changes while the answers are written
- **THEN** the answer commit does not contain `zero/zero.go` and its changes stay uncommitted

#### Scenario: Answers typed meanwhile
- **WHEN** `bob` filled `answer` fields in the editor before the questionnaire was submitted
- **THEN** the command exits 1, shows both sets of answers and leaves the file unchanged

#### Scenario: Declined
- **WHEN** `bob` declines the prediction quiz
- **THEN** the file's `questionnaire` is null again, its answers are unchanged and nothing is committed

#### Scenario: Self-assessment journaled
- **WHEN** `bob`'s agent runs `katalog questionnaire create maps.yaml --journal --topic go-maps --wait` in his workspace `go-practice` and `bob` submits "Go maps: where am I?" on 2026-11-29
- **THEN** the workspace clone has a new commit `Journal: Go maps: where am I?` adding only `journal/2026-11-29-7c2d9e41-go-maps-where-am-i.yaml` with `topics` `[go-maps]`, the questions and the answers

#### Scenario: Journal outside a workspace
- **WHEN** `bob` runs `katalog questionnaire create maps.yaml --journal` in `/tmp`
- **THEN** the exit code is 1, the message names `not_in_workspace`, and no questionnaire is created

#### Scenario: Journaled questionnaire linked
- **WHEN** `bob`'s agent runs `katalog questionnaire create maps.yaml --journal` in his workspace `go-practice` and the file has no link
- **THEN** the api receives the questionnaire with `workspace` `bob/go-practice`
