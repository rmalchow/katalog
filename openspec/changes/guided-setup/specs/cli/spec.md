## ADDED Requirements

### Requirement: Coding agent harnesses
The client SHALL hold its own table of the harnesses it can start, one per platform agent definition (`katalog/claude-code`, `katalog/codex`, `katalog/opencode`), with how to detect it, its install hint and how to start it in a workspace with a first message. It SHALL never take a command to execute from the instance. A harness SHALL be started only when standard input and standard output are terminals, by replacing the client's process, with the workspace as working directory. The first message SHALL be a fixed text of the client: continuing the open attempt with the most recent activity when there is one, else finding a first kata. Before starting the harness the client SHALL start the chosen editor on the workspace when it is a graphical editor, without waiting for it, and SHALL only name a terminal editor. For a workspace whose agent is not in the table the client SHALL start nothing and name the folder.

#### Scenario: Start Claude Code
- **WHEN** setup finishes on a terminal for a workspace of agent `katalog/claude-code` with `claude` on `PATH` and editor `code`
- **THEN** `code <workspace>` is started and the client process is replaced by `claude` in the workspace with the first message

#### Scenario: No terminal
- **WHEN** standard output is not a terminal
- **THEN** no editor and no harness is started and the last line names `katalog learn`

#### Scenario: Unknown agent
- **WHEN** the workspace was generated for an agent the table does not contain
- **THEN** nothing is started and the output names the workspace folder

### Requirement: Agent permission entries
After the user's confirmation, or with `--yes` or `--grant`, the client SHALL write for the chosen harness a fixed list of permission entries into files outside the workspace repository that regeneration does not overwrite: allowing the `katalog` CLI, `git status`, `git diff`, `git log`, `git show`, `git add`, `git commit`, `git pull --ff-only` and exactly `git push origin main`, and access to the instance's folder of the local layout. It SHALL show the full list before asking. It SHALL add missing entries and keep every existing entry and setting. It SHALL NOT grant other commands, and SHALL NOT write command entries that would apply outside the workspace. It SHALL mark the workspace folder as trusted for the harness when the harness keeps such a mark: for Claude Code by setting only the workspace's `hasTrustDialogAccepted` in its user configuration file, keeping every other key unchanged and writing atomically with the file's mode, and leaving an unreadable or invalid file untouched with a warning; for Codex by appending a marked trusted project entry to its user configuration when the project has none.

#### Scenario: Claude Code entries
- **WHEN** `bob` confirms the grant for his Claude Code workspace `/home/bob/Katalog/ktlg.dev/bob/workspaces/go-practice`
- **THEN** its `.claude/settings.local.json` allows `Bash(git commit:*)` and `Bash(git push origin main)`, lists `/home/bob/Katalog/ktlg.dev` as an additional directory, and its committed `.claude/settings.json` is unchanged

#### Scenario: Existing entries kept
- **WHEN** `.claude/settings.local.json` already allows `Bash(go test:*)`
- **THEN** after the grant it still allows `Bash(go test:*)`

#### Scenario: Folder trust
- **WHEN** `~/.claude.json` holds other projects and keys and the grant is confirmed
- **THEN** the workspace's project entry has `hasTrustDialogAccepted` `true` and every other key of the file is unchanged

#### Scenario: Grant declined
- **WHEN** `bob` answers no to the grant question
- **THEN** no permission file and no trust entry is written, and the harness is started

#### Scenario: Tag push not granted
- **WHEN** the agent runs `git push origin v1.0.0` in a granted Claude Code workspace
- **THEN** no written entry allows it

### Requirement: Learn command
`katalog learn [<workspace>]`, also available as `katalog work`, SHALL take the workspace from its argument, else from the current directory, else as remembered for the instance, else fail with code `needs_answer`. It SHALL, each step only if needed and without asking, clone the workspace into the local layout, create its links, write the permission entries and trust when the grant is remembered, then start the editor and the harness as setup does. It SHALL NOT log in.

#### Scenario: Next morning
- **WHEN** `bob` runs `katalog learn` in his home directory with `go-practice` remembered and already set up
- **THEN** nothing is cloned or written, the editor opens on the workspace and the harness starts in it

#### Scenario: Synonym
- **WHEN** `bob` runs `katalog work go-practice`
- **THEN** it behaves as `katalog learn go-practice`

## MODIFIED Requirements

### Requirement: Command-line client
The system SHALL provide a command-line client `katalog`, built from `backend/cmd/katalog`, offering the commands `login`, `logout`, `whoami`, `setup`, `learn` (also as `work`), `search`, `attempts`, `start`, `resume`, `submit`, `status`, `review post`, `review request`, `review requests`, `kata init`, `kata validate`, `kata create`, `kata rename`, `kata delete`, `kata star`, `kata unstar`, `open`, `setup-git`, `git-credential`, `update` and `version`. Each command SHALL accept its flags before, between or after its positional arguments, SHALL treat `--` as the end of flags, and SHALL accept the common flags `--json` and `--instance`. `--help` on any command SHALL print its usage to stdout and exit 0. An unknown command, unknown flag or invalid argument SHALL be a usage error.

#### Scenario: Flags after arguments
- **WHEN** a user runs `katalog search go channels --language go`
- **THEN** the search is for the words `go channels` filtered by language `go`

#### Scenario: End of flags
- **WHEN** a user runs `katalog search -- --weird`
- **THEN** the search is for the word `--weird`

#### Scenario: Unknown command
- **WHEN** a user runs `katalog frobnicate`
- **THEN** the usage is printed to stderr and the exit code is 2

#### Scenario: Help
- **WHEN** a user runs `katalog submit --help`
- **THEN** the usage of `submit` is printed to stdout and the exit code is 0

### Requirement: Setup
`katalog setup [<owner>/<workspace> [<dir>]]` SHALL, idempotently: keep a stored login for the instance that the api accepts, or else log in with the device grant; refuse with code `wrong_account` and exit code 1, before changing anything else, when `<owner>` differs from the logged-in handle; configure git as `setup-git` does; determine the base of the local layout, the harness, the workspace, the editor and whether to grant permission entries, and remember the base; find the chosen workspace through the api, failing with code `not_found` when the user has none of a given name, or create it through the api when a new one was chosen, with the chosen harness's agent; clone it, configured as every clone, into its workspaces folder of the local layout, or into `<dir>` or `--dir` when given, and create the workspace links; write the permission entries and trust when granted; and finally start the editor and the harness unless `--no-start` is given. Each answer SHALL come from its flag, else from the value remembered for the instance, else, when standard input and standard output are terminals, from a question offering the guess as default, else with `--yes` from the default, else from the default for all but the workspace and the grant, the grant then being declined and a missing workspace failing with code `needs_answer` and exit code 2 naming `--workspace` and `--create`, unless the user has exactly one workspace. `--ask` SHALL ask every question again with the remembered values as defaults. Answers given by a flag, a question or `--yes` SHALL be remembered for the instance. A harness that is not installed SHALL be shown with its install hint, SHALL NOT be chosen in a question and SHALL NOT be installed. Choosing a workspace generated for another agent SHALL switch to that agent's harness when it is installed, and otherwise regenerate the workspace for the chosen harness only after the user confirms it. An existing clone of the workspace at its place SHALL be left as it is; any other existing non-empty path SHALL fail with code `dir_exists` and stay untouched. Each step already done SHALL be reported as skipped. It SHALL warn when `katalog` is not on `PATH` or, in the words of `katalog version --check`, when the instance serves a different CLI version; without starting the harness it SHALL end by naming the clone's absolute path, the workspace's agent and `katalog learn`. It SHALL NOT update the binary.

#### Scenario: Fresh machine
- **WHEN** `bob`, not logged in, with nothing remembered and `claude` and `code` installed, runs `katalog setup --instance https://www.ktlg.dev` on a terminal, approves the code, accepts the base, harness and editor defaults, creates the workspace `go-practice` and confirms the grant
- **THEN** he is logged in, `~/.gitconfig` has the helper for the instance, `~/Katalog/.katalog-base` exists, `bob/go-practice` exists for agent `katalog/claude-code`, `~/Katalog/ktlg.dev/bob/workspaces/go-practice` is its clone with links and permission entries, VS Code was started on it and `claude` runs in it

#### Scenario: Run again
- **WHEN** `bob` runs `katalog setup --instance https://www.ktlg.dev` again
- **THEN** no question is asked, no login is started, nothing is cloned or written, each step is reported as already done, and the harness starts in the remembered workspace

#### Scenario: Workspace from the page
- **WHEN** `bob` runs `katalog setup bob/go-practice` on a terminal with nothing remembered
- **THEN** he is asked for the base, the harness, the editor and the grant, but not for the workspace

#### Scenario: Without a terminal
- **WHEN** `katalog setup --instance https://www.ktlg.dev` runs without a terminal and `bob` has two workspaces and none is remembered
- **THEN** no question is asked, the exit code is 2 and the message names `needs_answer`, `--workspace` and `--create`

#### Scenario: Scripted
- **WHEN** `katalog setup --create ci-ws --persona katalog/beginner-coach --harness none --yes` runs without a terminal
- **THEN** the workspace `ci-ws` is created and cloned, the grant is not written for harness none, nothing is started and the last line names `katalog learn`

#### Scenario: Explicit directory
- **WHEN** `bob` runs `katalog setup bob/my-go-workspace --dir /tmp/ws`
- **THEN** the workspace is cloned into `/tmp/ws`

#### Scenario: Harness not installed
- **WHEN** only `codex` is installed
- **THEN** Claude Code and opencode are listed with their install hints and cannot be chosen, and nothing is installed

#### Scenario: Other account
- **WHEN** the CLI is logged in as `alice` and she runs `katalog setup bob/my-go-workspace`
- **THEN** the exit code is 1, the message names `bob`, `alice` and `katalog logout`, and git configuration and the directories are unchanged

#### Scenario: Directory taken
- **WHEN** the workspace's folder in the layout exists and is not a clone of the workspace
- **THEN** the exit code is 1 and the folder is unchanged

#### Scenario: Newer CLI served
- **WHEN** a `v0.3.0` binary finishes `katalog setup` against an instance serving `v0.4.0`
- **THEN** a warning names `v0.4.0` and `katalog update`, and the binary is unchanged

### Requirement: Local layout
The client SHALL place clones under a base directory as `<base>/<host>/<owner>/workspaces/<name>`, `<base>/<host>/<owner>/attempts/<name>` and `<base>/<host>/<owner>/katas/<name>`, where `<host>` is the instance URL's lowercased host without a leading `www.`, followed by `_<port>` when the URL names a port, and `<owner>` is the repository owner's handle. `setup` SHALL resolve the base from `--base-dir`, else `KATALOG_BASE_DIR`, else the value remembered for the instance, else the value most recently remembered for another instance, else the first of `~/Katalog`, `~/katalog`, the XDG documents directory's `Katalog` and `~/Documents/Katalog` that holds a `.katalog-base` marker, else `~/Katalog`; when neither the flag, the variable nor a value remembered for the instance gives it, or with `--ask`, it SHALL offer the result as the default of a question on a terminal; it SHALL create the base with the marker and remember it for the instance. Other commands SHALL use a base only when one is given by `KATALOG_BASE_DIR` or remembered for the instance. In a workspace clone under `<base>/<host>/<me>/workspaces/`, `setup`, `learn`, `start` and `resume` SHALL create missing relative symlinks `attempts` and `katas` to the learner's attempts and katas folders, and SHALL leave an existing entry of either name that is not such a link untouched and report it.

#### Scenario: Host folder
- **WHEN** the instance is `https://www.ktlg.dev` and the base `/home/bob/Katalog`
- **THEN** the learner `bob`'s workspaces are under `/home/bob/Katalog/ktlg.dev/bob/workspaces/`

#### Scenario: Port in the host folder
- **WHEN** the instance is `http://localhost:8080`
- **THEN** its host folder is `localhost_8080`

#### Scenario: Second instance shares the base
- **WHEN** a base is remembered only for `https://www.ktlg.dev` and the user runs `katalog setup --instance https://www.katalog.acmealias.org`
- **THEN** the same base is used and remembered for `https://www.katalog.acmealias.org`, with its clones under `katalog.acmealias.org/`

#### Scenario: Base found by its marker
- **WHEN** nothing is remembered and `~/Documents/Katalog/.katalog-base` exists
- **THEN** `setup` uses `~/Documents/Katalog`

#### Scenario: Base question
- **WHEN** nothing is remembered and `setup` runs on a terminal
- **THEN** it asks where to keep the work with `~/Katalog` as the default, and remembers the answer

#### Scenario: Links in the workspace
- **WHEN** `setup` clones `bob/go-practice` under the base
- **THEN** the clone has `attempts` linking to `../../attempts` and `katas` linking to `../../katas`, and `git status` in it reports no change

#### Scenario: No base remembered
- **WHEN** no base is remembered for the instance and `KATALOG_BASE_DIR` is unset
- **THEN** `start` creates no base folder and clones where it did before this requirement
