## ADDED Requirements

### Requirement: Export permission
Only signed-in users who may write a kata SHALL be able to export it. A published kata SHALL be refused to other signed-in users with status 403 and code `forbidden`; a draft SHALL be answered to them like a kata that does not exist. Anonymous requests SHALL receive status 401. Bearer tokens SHALL need the `katalog` scope.

#### Scenario: Owner exports
- **WHEN** `alice` exports her kata `alice/go-worker-pool`
- **THEN** she receives status 200 and the file

#### Scenario: Reader of a published kata
- **WHEN** `bob` requests `GET /api/v1/katas/alice/go-worker-pool/export`
- **THEN** he receives status 403 with code `forbidden`

#### Scenario: Someone else's draft
- **WHEN** `bob` requests the export of `alice`'s draft `rust-lifetimes`
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Admin and platform kata
- **WHEN** an admin exports `katalog/go-worker-pool`
- **THEN** the export succeeds, while the same admin's export of `alice/go-worker-pool` receives status 403

### Requirement: Single kata export
`GET /api/v1/katas/{owner}/{name}/export` SHALL answer with a file download in one of two formats chosen by `format`. Format `bundle`, the default, SHALL be a git bundle of all branches, all tags and `HEAD`. Format `zip` SHALL be a zip of the files of one commit without history, every entry under a single top directory, selected by `version`: a published version, `latest` or `main`, defaulting to `latest` for a published kata and to `main` for a draft. The response SHALL name the file in `Content-Disposition`, state its length, and SHALL NOT be cached. Invalid parameters SHALL be rejected with status 400 and code `bad_request`; an unpublished version or a missing `main` branch with status 404; a kata without any commit with status 409 and code `empty_repository`.

#### Scenario: Bundle by default
- **WHEN** `alice` requests `GET /api/v1/katas/alice/go-worker-pool/export`
- **THEN** the download is named `alice-go-worker-pool.bundle` and `git clone` of it yields every branch and tag of the kata with `main` checked out

#### Scenario: Zip of the latest version
- **WHEN** `alice` requests `?format=zip` while `v1.2.0` is the latest version
- **THEN** the download is named `alice-go-worker-pool-v1.2.0.zip` and its entries are the files of `v1.2.0` under `go-worker-pool-v1.2.0/`

#### Scenario: Zip of an older version
- **WHEN** `alice` requests `?format=zip&version=v1.0.0`
- **THEN** the download is named `alice-go-worker-pool-v1.0.0.zip` and holds the files of `v1.0.0`

#### Scenario: Zip of a draft
- **WHEN** `alice` requests `?format=zip` for her draft `rust-lifetimes` whose `main` is at `3f9a2c1…`
- **THEN** the download is named `alice-rust-lifetimes-main-3f9a2c1.zip`

#### Scenario: Version with a bundle
- **WHEN** a request has `format=bundle&version=v1.0.0`
- **THEN** it receives status 400 with code `bad_request`

#### Scenario: Unknown version
- **WHEN** `alice` requests `?format=zip&version=v9.0.0` that was never published
- **THEN** she receives status 404 with code `not_found`

#### Scenario: Empty draft
- **WHEN** `alice` exports her draft `sql-joins` to which nothing was pushed
- **THEN** she receives status 409 with code `empty_repository`

### Requirement: Export of all own katas
`GET /api/v1/me/katas/export` SHALL answer with a gzip-compressed tar archive holding, under one top directory named like the file, a git bundle `<name>.bundle` of every kata owned by the signed-in user, drafts included, a `README.txt` explaining how to restore, and a last entry `index.json`. The index SHALL carry a format version, the export time, the instance's public URL, the user's handle, and per kata its owner, name, title, visibility, draft flag, creation time, clone URL, versions with tag, commit, publication time and licence, and either the bundle's file name, size and SHA-256 or the code of the reason it was skipped. Katas that cannot be exported for size or for having no commits SHALL be skipped and listed; other katas SHALL still be exported. Katas owned by the platform SHALL NOT be included.

#### Scenario: Everything of one author
- **WHEN** `alice` owns the published `go-worker-pool` and the draft `rust-lifetimes` and requests the export at 2026-11-26T10:15:00Z
- **THEN** the download is named `katalog-export-alice-20261126T101500Z.tar.gz` and holds `katalog-export-alice-20261126T101500Z/go-worker-pool.bundle`, `…/rust-lifetimes.bundle`, `…/README.txt` and `…/index.json`

#### Scenario: Empty draft listed
- **WHEN** `alice` also owns the draft `sql-joins` without commits
- **THEN** the archive has no bundle for it and its index entry has `file` null and `skipped` `empty_repository`

#### Scenario: Admin's own katas only
- **WHEN** an admin without own katas requests the export
- **THEN** the archive holds no bundle and an index with no katas

### Requirement: Export limits
A single kata export SHALL be refused with status 413 and code `export_too_large` when the file would exceed 200 MiB, before any of it is sent. In an export of all katas, a kata exceeding 200 MiB SHALL be skipped as `export_too_large`, and a kata that would take the archive beyond 1 GiB SHALL be skipped as `export_total_too_large`. A user SHALL run at most one export at a time; a further request SHALL receive status 429 and code `export_in_progress`. A client that disconnects SHALL end the export's work on the server, a client that accepts no data for 60 seconds SHALL be disconnected, and an export SHALL end after one hour. When an export fails after its first byte was sent, the connection SHALL be aborted so the client cannot take the partial file for a complete one.

#### Scenario: Kata too large
- **WHEN** `alice` exports a kata whose bundle would be 250 MiB
- **THEN** she receives status 413 with code `export_too_large` and no file

#### Scenario: Total reached
- **WHEN** the bundles exported so far add up to 900 MiB and the next kata's bundle is 150 MiB
- **THEN** that kata is listed with `skipped` `export_total_too_large` and a following kata of 50 MiB is still included

#### Scenario: Concurrent export
- **WHEN** `alice` starts an export while another of hers is still running
- **THEN** the second request receives status 429 with code `export_in_progress`

#### Scenario: Client gone
- **WHEN** the client closes the connection during a download
- **THEN** the git process producing the file is ended and no temporary data remains

### Requirement: Export audit
Every export SHALL produce one log entry when it ends, naming the user, the kata or katas, the format, the version and commit where applicable, the bytes sent, the duration and the outcome.

#### Scenario: Logged export
- **WHEN** `alice` downloads `alice-go-worker-pool-v1.2.0.zip`
- **THEN** the api logs an entry `kata export` with user `alice`, kata `alice/go-worker-pool`, format `zip`, version `v1.2.0`, the bytes sent and outcome `ok`

#### Scenario: Refused export logged
- **WHEN** an export is refused with `export_too_large`
- **THEN** the log entry has outcome `too_large`
