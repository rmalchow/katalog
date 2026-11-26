## ADDED Requirements

### Requirement: Export archives
The git service SHALL produce, on internal request, a zip of the files of a given commit under a given top directory, and a git bundle of all refs and `HEAD` of a repository. The caller SHALL state the largest acceptable size; a larger result SHALL be refused with status 413 and code `export_too_large` before any of it is sent. A successful answer SHALL state the exact length and the SHA-256 of the content. A bundle of a repository without refs SHALL be refused with status 409 and code `empty_repository`; a revision that is not a commit with status 422 and code `not_a_commit`. When the caller disconnects, the git service SHALL stop producing the result and keep none of it. The git service SHALL bound how many results it produces at once.

#### Scenario: Zip of a commit
- **WHEN** the api requests the zip of commit `8c1d…` with top directory `go-worker-pool-v1.2.0/`
- **THEN** every entry of the answer is under `go-worker-pool-v1.2.0/` and the files equal those of the commit

#### Scenario: Bundle with all refs
- **WHEN** the api requests the bundle of a repository with branches `main` and `solution-sketch` and tags `v1.0.0` and `before-refactor`
- **THEN** the bundle lists `HEAD` and all four refs

#### Scenario: Result too large
- **WHEN** the api requests a bundle with a largest size below the bundle's size
- **THEN** it receives status 413 with code `export_too_large` and no content

#### Scenario: Empty repository
- **WHEN** the api requests the bundle of a repository without refs
- **THEN** it receives status 409 with code `empty_repository`

#### Scenario: Caller disconnects
- **WHEN** the api cancels its request while the bundle is produced
- **THEN** the git process ends and no temporary file remains
