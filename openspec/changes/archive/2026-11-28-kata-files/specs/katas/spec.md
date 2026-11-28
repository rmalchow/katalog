## ADDED Requirements

### Requirement: Repository files
Signed-in users SHALL be able to read a kata repository's files at a ref with `GET /api/v1/katas/{owner}/{name}/tree` and `GET /api/v1/katas/{owner}/{name}/files/{path}`, where the parameter `ref` is a published version tag or `main` and defaults to the latest version, or to `main` for a draft. Access SHALL follow the repository's read permission; a kata whose repository the user may not read SHALL be answered with status 404, as SHALL an unknown version, a path that is not a file at the ref and any other ref. The tree SHALL list the ref, the commit and the entries at that commit with their path, size and kind (`file`, `symlink` or `submodule`), ordered by path, at most 5000 of them and saying when the list was cut; a `main` without commits SHALL be answered with an empty tree and no commit. A file SHALL be answered with its path, ref, commit, size and kind, and with its content as text when it is valid UTF-8 without NUL bytes and at most 1 MiB; otherwise the response SHALL say whether the file is binary or too large and carry no content. A symlink's content SHALL be its target. Contents SHALL be returned inside a JSON document and never with the file's own media type. Anonymous requests SHALL receive status 401.

#### Scenario: Tree of a version
- **WHEN** `bob` requests `GET /api/v1/katas/alice/go-worker-pool/tree?ref=v1.0.0`
- **THEN** he receives the commit of `v1.0.0` and the entries `README.md`, `TEACHER.md`, `go.mod`, `katalog.yaml` and `pool.go`, each with its size and kind `file`

#### Scenario: Default ref
- **WHEN** `bob` requests the tree of `alice/go-worker-pool` without `ref` while `v1.1.0` is the latest version
- **THEN** the response names the ref `v1.1.0`

#### Scenario: Work in progress on main
- **WHEN** `alice` pushed a new file `worker_test.go` to `main` after publishing `v1.1.0` and `bob` requests the tree with `ref=main`
- **THEN** the tree contains `worker_test.go`, and the tree at `v1.1.0` does not

#### Scenario: Owner reads a draft
- **WHEN** `alice` requests the tree of her draft `rust-lifetimes` without `ref`
- **THEN** she receives the tree of `main`

#### Scenario: Other user and a draft
- **WHEN** `bob` requests the tree or a file of `alice`'s draft `rust-lifetimes`
- **THEN** he receives status 404

#### Scenario: Nothing pushed yet
- **WHEN** `alice` requests the tree of a draft whose repository has no commits
- **THEN** she receives the ref `main`, no commit and no entries

#### Scenario: Text file
- **WHEN** `bob` requests `GET /api/v1/katas/alice/go-worker-pool/files/pool.go?ref=v1.0.0`
- **THEN** he receives its size, kind `file` and its content as text

#### Scenario: Binary file
- **WHEN** a kata contains `docs/diagram.png` and `bob` requests it
- **THEN** the response says the file is binary, with its size and no content

#### Scenario: Large file
- **WHEN** a kata contains a 3 MiB `testdata/words.txt` and `bob` requests it
- **THEN** the response says the file is too large, with its size and no content

#### Scenario: Directory path
- **WHEN** `bob` requests `files/internal` and `internal` is a directory
- **THEN** he receives status 404

#### Scenario: Unknown ref
- **WHEN** `bob` requests the tree with `ref=feature-x`
- **THEN** he receives status 404 with code `not_found`

#### Scenario: Anonymous
- **WHEN** an anonymous client requests the tree of `alice/go-worker-pool`
- **THEN** it receives status 401
