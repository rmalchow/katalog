## ADDED Requirements

### Requirement: Kata page layout
The kata page SHALL show below its header one row of tabs and, beside the tab's content, a sidebar of cards. Each tab SHALL be a link with its own address and SHALL be either versioned, showing content of the version selected in the header, or not versioned. The header SHALL keep the same controls on every tab: the version control SHALL stay in place and SHALL be disabled, with a text saying the tab covers every version, on a tab that is not versioned; the control starting an attempt SHALL stay enabled. The sidebar SHALL be the same on every tab and SHALL show the latest version's data whatever version is selected. On narrow viewports the sidebar SHALL follow the tab's content, its cards in the same order.

#### Scenario: Tabs of a published kata
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the tabs Overview and Files in one row, with Overview current, and the sidebar beside the content

#### Scenario: Header unchanged between tabs
- **WHEN** a signed-in user switches from Overview to Files
- **THEN** the version control and "Start attempt" keep their place and stay enabled

#### Scenario: Phone width
- **WHEN** a visitor opens the kata page at a viewport 390 px wide
- **THEN** the tab's content comes first, followed by the Stats card and then the About card, and the page does not scroll horizontally

### Requirement: Kata sidebar
The kata page's sidebar SHALL hold a Stats card followed by an About card. The Stats card SHALL show the number of attempts started and passed from the kata's stats and, from 5 attempts started on, the pass rate as a whole percentage. The About card SHALL show the owner, the author names (linked when they have a URL), the licence, the languages and tools with their technology icons, the topics, the difficulty, the estimated minutes, the short URL with a copy control and, to signed-in users, the clone command with a copy control. These SHALL be shown to signed-out visitors too, except the clone command, and SHALL NOT also be shown as badges in the header; the draft and private markers SHALL stay in the header.

#### Scenario: Stats with a pass rate
- **WHEN** the kata's stats have `attemptsStarted` 47 and `attemptsPassed` 19
- **THEN** the Stats card shows "47 attempts", "19 passed" and "40 % pass rate"

#### Scenario: No pass rate for few attempts
- **WHEN** the kata's stats have `attemptsStarted` 1 and `attemptsPassed` 1
- **THEN** the Stats card shows "1 attempt" and "1 passed" and no pass rate

#### Scenario: About card
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`, a Go kata with topic `concurrency`, difficulty `intermediate`, ~45 min and licence MIT
- **THEN** the About card shows `@alice`, MIT, Go with its icon, `#concurrency`, intermediate, ~45 min, the short URL and `git clone https://www.katalog.acmealias.org/git/alice/go-worker-pool.git`, and the header shows none of these badges

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the sidebar shows the Stats card and the About card without the clone command

## MODIFIED Requirements

### Requirement: Kata page
`/katas/<owner>/<name>` SHALL show the kata's public metadata, its versions and the objectives' titles and descriptions to everyone. The Overview tab SHALL show the kata's summary above the instructions, and the header SHALL NOT repeat it. For signed-in users it SHALL also show the selected version's instructions, teacher instructions, objectives' checks, the user's own attempts at the kata, and a control that starts an attempt at the selected version and opens it. Signed-out visitors SHALL be offered sign-in in place of the content, and no content SHALL be requested for them. A suggested persona SHALL be shown as a hint, linking to workspace creation with that persona preselected when the persona exists. For a draft, the page SHALL be marked as a draft, SHALL show how to publish the first version, and SHALL open on the Files tab at `main`.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the page shows title, licence and objective titles, offers sign-in for the instructions, and makes no request for version content

#### Scenario: Signed in, latest version
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the latest version's rendered instructions and the checks of each objective

#### Scenario: Summary on the Overview
- **WHEN** anyone opens `/katas/alice/go-worker-pool`
- **THEN** the Overview tab shows the summary from the kata's manifest above the instructions, and the header shows the title without the summary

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

### Requirement: Kata files
The kata page SHALL offer the Files tab, a versioned tab, as a link. `/katas/<owner>/<name>/files` and `/katas/<owner>/<name>/files/<path>` SHALL show, for signed-in users, the repository's files at the ref named by the parameter `version` (a version or `main`, defaulting as the api does) beside the selected file; the version control SHALL offer `main` in addition to the published versions. The files SHALL be shown as a tree of folders and files with sizes, collapsed except for the folders on the way to the selected file, operable by keyboard as a tree. Without a path the page SHALL select `README.md` when present. A text file SHALL be shown in full with line numbers, highlighting and the controls of a code block, its language derived from its name; a Markdown file SHALL be rendered, with a control switching to its source; a binary or too large file SHALL be shown by name and size with a note and the clone command. Selecting a file SHALL change the address so that it can be linked. The tree and the file SHALL share the content column beside the sidebar at a fixed height, and the tree SHALL collapse behind a control when that column is too narrow for both. Signed-out visitors SHALL be offered sign-in in place of the files. The tree and the file SHALL refresh on `kata.version.published` and, at `main`, on `kata.updated`.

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

#### Scenario: Narrow content column
- **WHEN** the Files tab is shown at a viewport 1024 px wide with the sidebar beside it
- **THEN** the file uses the content column's width and the tree is reached through a control that states whether it is expanded

### Requirement: Kata short link
The kata page SHALL show the kata's short URL in the About card of its sidebar with a control that copies it, for drafts and published katas alike.

#### Scenario: Copy the short link
- **WHEN** a visitor opens `/katas/alice/go-worker-pool`, whose short URL is `https://www.katalog.acmealias.org/k/7m3q9xk2`, and activates the copy control
- **THEN** the clipboard holds `https://www.katalog.acmealias.org/k/7m3q9xk2` and the control confirms the copy

#### Scenario: Files tab
- **WHEN** a signed-in user has the Files tab of the kata open
- **THEN** the About card still shows the short URL
