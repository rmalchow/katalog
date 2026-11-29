## ADDED Requirements

### Requirement: Push record
The server SHALL record every accepted push to an attempt repository with the server time it arrived, the refs it updated with their old and new commits, and the commits that became reachable from a branch through it and were not reachable through an earlier recorded push. Commit dates SHALL NOT be used as push times. Commits that arrived before the record existed SHALL belong to no push. Recording SHALL NOT delay, refuse or undo a push; a push that could not be recorded SHALL be logged.

#### Scenario: Two pushes
- **WHEN** `bob` pushes commit `3f2a9c1` at 10:03 and later pushes `9be04d2` on top of it at 10:20
- **THEN** the record holds a push at 10:03 bringing `3f2a9c1` and a push at 10:20 bringing `9be04d2`

#### Scenario: Pushed together
- **WHEN** `bob` commits twice and pushes both commits at 10:20
- **THEN** one push at 10:20 brings both commits

#### Scenario: Commit pushed again
- **WHEN** `bob` pushes `3f2a9c1` to a second branch at 11:00
- **THEN** the push at 11:00 is recorded with its ref update and brings no commit, and `3f2a9c1` stays with the push at 10:03

#### Scenario: Back-dated commit
- **WHEN** `bob` pushes at 10:20 a commit whose committer date is 2026-01-01
- **THEN** the commit belongs to the push at 10:20

### Requirement: Submission run results
`POST /api/v1/attempts/{id}/submissions` SHALL accept an optional `verify` object with `source` (`cli` or `agent`) and `commands`, each naming the 1-based `index` of a verify command of the attempted version, its `exitCode`, `timedOut`, `durationMs`, `output` of at most 8 KiB of UTF-8 and `truncated`. The server SHALL store the run results with the submission, taking each command's text from the version's manifest. Run results for a version without verify commands, an index outside the version's list, an index given twice or an output over the limit SHALL be refused with status 400 and code `bad_request`, and nothing SHALL be submitted. Every read of a submission SHALL carry `verify`, the stored run results with each command's text, or `null`, and run results SHALL be presented as self-reported. The attempt detail SHALL carry `verify`, the attempted version's verify commands, empty when it has none.

#### Scenario: Submit with run results
- **WHEN** `bob` submits with `verify` `{"source":"cli","commands":[{"index":3,"exitCode":0,"timedOut":false,"durationMs":2140,"output":"ok  example.com/bins 0.01s\n","truncated":false}]}` on a version whose third verify command is `go test ./...`
- **THEN** the submission is recorded and its `verify.commands[0]` names `go test ./...` with exit code 0

#### Scenario: Unknown command
- **WHEN** `bob` submits run results with `index` 4 on a version with three verify commands
- **THEN** he receives status 400 with code `bad_request` and no submission is recorded

#### Scenario: No run results
- **WHEN** `bob` submits without `verify`
- **THEN** the submission is recorded with `verify` `null`

#### Scenario: Verify commands in the detail
- **WHEN** any user reads an attempt at a version with verify commands `go vet ./...` and `go test ./...`
- **THEN** the detail carries `verify` with those two commands in order
