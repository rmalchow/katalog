## ADDED Requirements

### Requirement: Kata files
The kata page SHALL offer the tabs "Overview" and "Files" as links. `/katas/<owner>/<name>/files` and `/katas/<owner>/<name>/files/<path>` SHALL show, for signed-in users, the repository's files at the ref named by the parameter `version` (a version or `main`, defaulting as the api does) beside the selected file; the version control SHALL offer `main` in addition to the published versions. The files SHALL be shown as a tree of folders and files with sizes, collapsed except for the folders on the way to the selected file, operable by keyboard as a tree. Without a path the page SHALL select `README.md` when present. A text file SHALL be shown in full with line numbers, highlighting and the controls of a code block, its language derived from its name; a Markdown file SHALL be rendered, with a control switching to its source; a binary or too large file SHALL be shown by name and size with a note and the clone command. Selecting a file SHALL change the address so that it can be linked. Signed-out visitors SHALL be offered sign-in in place of the files. The tree and the file SHALL refresh on `kata.version.published` and, at `main`, on `kata.updated`.

#### Scenario: Browse to a file
- **WHEN** a signed-in user opens the Files tab of `alice/go-worker-pool` and selects `pool.go`
- **THEN** the address is `/katas/alice/go-worker-pool/files/pool.go?version=v1.1.0` and `pool.go` is shown highlighted as Go with line numbers

#### Scenario: Linked file in a folder
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool/files/internal/queue/queue.go`
- **THEN** the folders `internal` and `internal/queue` are expanded and `queue.go` is selected and shown

#### Scenario: Markdown file
- **WHEN** the selected file is `TEACHER.md`
- **THEN** it is shown rendered, and the source control shows its Markdown text

#### Scenario: Binary file
- **WHEN** the selected file is `docs/diagram.png`
- **THEN** the page shows its name and size, says it cannot be shown and offers the clone command

#### Scenario: Work in progress
- **WHEN** `alice` selects `main` in the version control on the Files tab
- **THEN** the tree and the file are shown as on `main`

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool/files`
- **THEN** the page offers sign-in and requests no tree

#### Scenario: Agent pushes to the draft
- **WHEN** `alice` has the Files tab of her draft open and her agent pushes a new file to `main`
- **THEN** the new file appears in the tree without a reload

## MODIFIED Requirements

### Requirement: Kata page
`/katas/<owner>/<name>` SHALL show the kata's public metadata, its versions and the objectives' titles and descriptions to everyone. For signed-in users it SHALL also show the selected version's instructions, teacher instructions, objectives' checks, the number of attempts started and passed, the user's own attempts at the kata, and a control that starts an attempt at the selected version and opens it. Signed-out visitors SHALL be offered sign-in in place of the content, and no content SHALL be requested for them. A suggested persona SHALL be shown as a hint, linking to workspace creation with that persona preselected when the persona exists. For a draft, the page SHALL be marked as a draft, SHALL show the clone command and how to publish the first version, and SHALL open on the Files tab at `main`.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the page shows title, licence and objective titles, offers sign-in for the instructions, and makes no request for version content

#### Scenario: Signed in, latest version
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the latest version's rendered instructions and the checks of each objective

#### Scenario: Older version selected
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool?version=v1.0.0`
- **THEN** the content of `v1.0.0` is shown and starting an attempt sends version `v1.0.0`

#### Scenario: Start attempt
- **WHEN** a signed-in user starts an attempt and the api answers 201 with id `0193d1`
- **THEN** the browser shows `/attempts/0193d1`

#### Scenario: Suggested persona
- **WHEN** the version suggests `socratic-questioner` and the persona `katalog/socratic-questioner` exists
- **THEN** the page names its title and links to `/workspaces/new?persona=katalog/socratic-questioner`

#### Scenario: Unknown kata
- **WHEN** the api answers 404 for the kata
- **THEN** the not-found page is shown

#### Scenario: Owner opens a draft
- **WHEN** `alice` opens `/katas/alice/rust-lifetimes`, a draft with files on `main`
- **THEN** the page is marked as a draft, shows the clone command and how to publish `v1.0.0`, offers no attempt, and shows the files of `main`

#### Scenario: Empty draft
- **WHEN** `alice` opens her draft whose repository has no commits
- **THEN** the page says that nothing has been pushed yet and shows the clone command

### Requirement: Own katas page
`/katas/mine` SHALL list the signed-in user's katas including drafts, each linking to its kata page, with each kata's latest version and, for published katas, the number of attempts started and passed, and SHALL load further katas on request. The list SHALL refresh on `kata.version.published` without dropping katas loaded on request, and a kata's counts on attempt events at that kata.

#### Scenario: Draft listed
- **WHEN** `alice` owns the published kata `go-worker-pool` and the draft `rust-lifetimes`
- **THEN** `/katas/mine` lists both, marks `rust-lifetimes` as a draft and links each to its kata page

#### Scenario: Draft published live
- **WHEN** `alice` has `/katas/mine` open and pushes the tag `v1.0.0` of `rust-lifetimes`
- **THEN** `rust-lifetimes` is shown as published with version `v1.0.0` without a reload
