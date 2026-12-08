# workbench Specification

## Purpose
TBD - created by archiving change workbench-machine. Update Purpose after archive.
## Requirements
### Requirement: Cross-origin isolation
Every document of the public app SHALL be served with `Cross-Origin-Opener-Policy: same-origin` and `Cross-Origin-Embedder-Policy: credentialless`, in development and in production.

#### Scenario: Isolated page
- **WHEN** a browser that supports both headers loads `https://www.katalog.localhost/katas`
- **THEN** `crossOriginIsolated` is true in the page

#### Scenario: External image in Markdown
- **WHEN** a kata's instructions show an image from another origin
- **THEN** the image is displayed

### Requirement: Browser setup on the workspace page
The workspace page's set-up section SHALL offer the tabs "In your browser" and "On your computer", the first selected on a capable device that has not set up this workspace on a computer. "In your browser" SHALL launch the workspace at `/workbench/<workspace>` and, the first time in a browser, SHALL first run a setup dialog that checks the browser (WebAssembly JSPI, cores, memory, storage quota, relay reachable), asks consent to store data in the browser showing the download sizes from the image index and the notice that the agent's login is stored only in this browser, and requests persistent storage. On a device that cannot run the machine the tab SHALL show the reason and a disabled control, and SHALL select "On your computer". A workspace whose agent has no browser build SHALL be explained in the tab before launch. A card "This browser" SHALL list, for the signed-in user, the agent login, the local copy of the workspace with its unpushed state and the downloads, each with a control to forget it after confirmation when work is not on Katalog.

#### Scenario: First launch
- **WHEN** `bob` chooses "Set up in this browser" on `/bob/workspaces/<id>` of `go-practice` for the first time in this browser
- **THEN** the dialog checks the browser, shows the sizes from `/vm/index.json`, and after consent opens `/workbench/go-practice`

#### Scenario: Unsupported browser
- **WHEN** a browser without WebAssembly JSPI opens the workspace page
- **THEN** "On your computer" is selected and "In your browser" names the missing feature with a disabled launch control

#### Scenario: Agent without browser build
- **WHEN** `bob` opens a workspace generated for `katalog/codex`
- **THEN** the browser tab says that Codex cannot run in the browser yet and offers no launch

### Requirement: Workbench route
`/workbench/<workspace>` SHALL be a signed-in page for the user's own workspace of that name; any other name SHALL show the not-found state. It SHALL show named boot steps (downloads with progress, start the machine, get the workspace from Katalog, start the agent) with the console behind a Details control, then the workbench frame: an activity bar switching the side bar's views, editor tabs, a bottom panel of terminals with the agent first and a shell terminal next to it from the start, a control and a keyboard shortcut opening further shell terminals, and a status bar. Shell terminals SHALL run bash with the agent's environment and SHALL NOT depend on the agent's sign-in. Only the user's own workspace SHALL ever be booted.

#### Scenario: Launch
- **WHEN** `bob` opens `/workbench/go-practice`
- **THEN** the boot steps complete, the Files view shows `go-practice` with its `attempts` folder, and the agent terminal runs Claude Code in the workspace folder

#### Scenario: Another user's workspace
- **WHEN** `alice` opens `/workbench/go-practice` and has no workspace of that name
- **THEN** she sees the not-found state and no machine starts

### Requirement: Machine in the app shell
A running machine SHALL belong to the tab, not to the workbench page: navigating within the app SHALL NOT stop it, a session pill in the top bar SHALL show its state on every page with Back to workbench and Stop, and launching the workspace that already runs SHALL NOT reboot it. A tab SHALL run at most one machine.

#### Scenario: Browse and come back
- **WHEN** `bob` navigates from his workbench to `/katas` and back with the session pill
- **THEN** the agent terminal shows the same session without a reboot

### Requirement: Machine environment
The page SHALL boot the instance's VM images from `/vm/index.json`, refusing with an explanation an index built for another unkernel version, SHALL attach the distro, a data disk and the layers that provide the languages and tools of the workspace's attempts (every layer while none is known), SHALL mount `/work` from the page, SHALL connect the machine's network only through the instance's relay, and SHALL start every program with `KATALOG_INSTANCE` set to the instance's public URL, `KATALOG_BRIDGE=http://katalog.internal`, `KATALOG_BASE_DIR=/work` and `KATALOG_MCP_URL=http://katalog.internal/mcp`. It SHALL set up the workspace with the bridged CLI without starting the agent, fast-forward every repository under `/work` from Katalog, and start the workspace's agent in the workspace folder without a first message. It SHALL offer regenerating an outdated workspace before setting it up. The guest's `xdg-open` SHALL reach the page, which SHALL offer the URL to the learner instead of opening it by itself.

#### Scenario: CLI through the bridge
- **WHEN** `bob` runs `katalog whoami` in a shell terminal of his machine
- **THEN** it shows `bob` with kind `bridged`

#### Scenario: Language without its layer
- **WHEN** the agent starts a Python kata in a machine booted without the Python layer
- **THEN** the page offers to restart the machine with Python's tools, naming the download size

#### Scenario: Language the browser cannot run
- **WHEN** a kata of the workspace needs a language no image provides
- **THEN** the page names the language and points to setting the workspace up on the learner's computer

#### Scenario: Agent sign-in link
- **WHEN** Claude Code in the agent terminal asks to open its sign-in URL
- **THEN** the page shows a control that opens that URL in a new browser tab, and the machine keeps running

### Requirement: Device-local storage
The page SHALL keep, per Katalog user, the agent's home `/home/user` on a data disk per agent and the contents of `/work` per workspace in the browser's origin-private storage, SHALL restore `/work` from it at launch, and SHALL write every change of `/work` to it within one second. Each write SHALL store `/work` as of one instant and SHALL replace the previous stored state only once complete, so that a reload, closed tab or crash at any moment restores a complete earlier state. After restoring, the page SHALL check every repository in `/work` before the machine uses it and SHALL put a damaged one back to the newest earlier stored state that passes, telling the learner which repository and from when. The page SHALL NOT read the agent home's contents, and SHALL NOT send it or any agent credential anywhere. Another Katalog user in the same browser SHALL never get these stores. Forgetting the agent login SHALL delete its data disk; forgetting a local copy SHALL delete its mirror after confirmation when work is not on Katalog.

#### Scenario: Reload keeps files
- **WHEN** the agent wrote `pool.go` in `attempts/go-worker-pool-1` without committing and `bob` reloads the tab and launches again
- **THEN** `pool.go` has the agent's content and the Sync view marks the attempt as not on Katalog

#### Scenario: Crash during a commit
- **WHEN** the tab crashes while `git commit` runs in `attempts/go-worker-pool-1` and `bob` launches again
- **THEN** `git fsck` passes in the attempt, and it holds either the new commit or the one before it

#### Scenario: Damaged repository restored from an earlier state
- **WHEN** the newest stored state of `attempts/go-worker-pool-1` fails the repository check at launch
- **THEN** the attempt is put back to the newest earlier stored state that passes, and the workbench says so with that state's time

#### Scenario: Agent login kept, not uploaded
- **WHEN** `bob` signed Claude Code in, pushes his workspace and attempt, and launches again after a reload
- **THEN** Claude Code is still signed in and no pushed repository contains a file of `~/.claude`

#### Scenario: Other Katalog user
- **WHEN** `alice` signs in to Katalog in the browser `bob` used and launches her workspace with Claude Code
- **THEN** Claude Code asks her to sign in

### Requirement: One machine per workspace
A browser SHALL run at most one machine per Katalog user and workspace. A tab opening a workspace that runs in another tab SHALL offer switching to that tab or running here instead, which SHALL stop the other tab's machine after its files were stored.

#### Scenario: Second tab
- **WHEN** `bob` opens `/workbench/go-practice` in a second tab while the first runs it
- **THEN** the second tab offers "Switch to it" and "Run here instead" and boots nothing

### Requirement: Editor and files
The workbench SHALL show the files under the workspace folder, its attempts folded in, in a Files view, and SHALL open files in Monaco editor tabs that save to the machine about one second after the last edit. A file the guest changes SHALL update its open tab unless the tab has unsaved edits, in which case the tab SHALL say that the file changed in the machine and keep the learner's text. With follow edits on, a file the agent changes SHALL open in a background tab.

#### Scenario: Learner edits
- **WHEN** `bob` edits `pool.go` in the editor and pauses
- **THEN** about a second later `cat pool.go` in the machine shows his edit

#### Scenario: Agent edits an open file
- **WHEN** the agent rewrites `pool.go` while `bob` has it open without unsaved edits
- **THEN** the tab shows the new content

### Requirement: Sync state
The workbench SHALL show for each repository in the machine whether its work is on Katalog, only in this browser (uncommitted or unpushed changes), or in conflict with Katalog, in a Sync view and summarised in the status bar, and SHALL offer Commit & push per repository, committing every change with the learner's message and pushing it. Leaving the page, stopping the machine or signing out while any repository is not on Katalog SHALL ask first, offering to push.

#### Scenario: Unpushed commit
- **WHEN** the agent committed in `go-worker-pool-1` without pushing
- **THEN** the status bar says that `go-worker-pool-1` has 1 commit not on Katalog

#### Scenario: Commit and push
- **WHEN** `bob` uses Commit & push on `go-worker-pool-1` with a message
- **THEN** the commit is on Katalog and the attempt shows as on Katalog

### Requirement: Workbench health
The workbench SHALL tell apart being offline, the relay being unreachable, Katalog being unreachable and the Katalog session having ended, each as a notice that keeps the machine running. When the session ended it SHALL offer signing in in a popup and SHALL then re-attach the machine's tunnel without restarting it; signing in as another user SHALL stop the machine after the leave check. A machine that stops by itself SHALL show that it stopped, what of the learner's work is kept in the browser, and Restart.

#### Scenario: Session ended
- **WHEN** `bob`'s Katalog session ends while his machine runs and he signs in again through the popup
- **THEN** the machine keeps running and the next `katalog status` in it succeeds

#### Scenario: Relay down
- **WHEN** the relay cannot be reached while Katalog can
- **THEN** the workbench says the machine's network is down and the status bar's relay indicator is off

### Requirement: Kata view
The workbench SHALL have a Kata view. For the attempt being worked on it SHALL show the kata's title, the first paragraph of its learner instructions with a control opening them rendered as an editor tab, the objectives progress, the attempt's quizzes with their moment and state, its submissions, and a control "Ask agent to submit". Without an attempt it SHALL offer continuing the user's open attempts, katas matching the workspace's objective, and a search, each kata with "Start with <agent>" and "Start without agent". The view SHALL refresh on the attempt's live events. While an attempt is being worked on and cloned in the machine, the Files view SHALL show its folder as the root on top, named after the attempt, with the workspace's files below it in a folded section; when an attempt becomes the one worked on, its learner instructions SHALL open in an editor tab.

#### Scenario: Objective met
- **WHEN** a review marks an objective of `go-worker-pool-1` as met while `bob` has the Kata view open
- **THEN** the view shows the objective as met without a reload

#### Scenario: Kata started
- **WHEN** `go-worker-pool-1` appears in `bob`'s machine after he started `katalog/go-worker-pool`
- **THEN** the Files view shows `go-worker-pool-1` as its top root, the workspace folded below, and `README.md` of the attempt is open in the editor

#### Scenario: No attempt yet
- **WHEN** `bob` launches `go-practice` with no open attempt
- **THEN** the Kata view offers katas for his workspace's objective and a search

### Requirement: Typed prompts
Starting a kata with the agent, continuing an attempt and asking the agent to submit SHALL type a fixed prompt naming the kata or attempt into the agent terminal's input without sending it, SHALL focus that terminal and SHALL say that pressing Enter sends it, with a control removing the typed text. "Start without agent" SHALL run `katalog start <owner>/<kata>` in a new shell terminal. The page SHALL NOT start, submit or resume an attempt through the api on the agent's behalf.

#### Scenario: Start with the agent
- **WHEN** `bob` chooses "Start with Claude Code" for `katalog/go-rate-limiter`
- **THEN** the agent terminal's input reads `Start the kata katalog/go-rate-limiter.` and no attempt is created until he presses Enter and the agent starts it

#### Scenario: Start without agent
- **WHEN** `bob` chooses "Start without agent" for `katalog/go-rate-limiter`
- **THEN** a shell terminal runs `katalog start katalog/go-rate-limiter` and the attempt appears under `attempts/`

### Requirement: Opening katas and attempts in the browser
The kata page SHALL offer, beside starting an attempt, "Open in browser" with a choice of the user's workspaces, the one last launched in this browser first, leading to `/workbench/<workspace>?start=<owner>/<kata>`; without a workspace it SHALL lead to creating one with `then=browser` and the kata kept, and the created workspace SHALL go straight into browser setup. The learner's attempt page SHALL offer "Resume in browser" leading to `/workbench/<workspace>?attempt=<name>` for its linked workspace, asking for a workspace when it has none. With `start` the workbench SHALL type the start prompt once the agent is ready; with `attempt` it SHALL resume the attempt into the machine as a boot step unless it is there, then type the continue prompt. A machine already running the workspace in the tab SHALL NOT be rebooted; one running another workspace SHALL be stopped only after the learner agreed. On a device that cannot run the machine the controls SHALL be shown disabled with the reason.

#### Scenario: From the kata page
- **WHEN** `bob` chooses Open in browser on `/katas/alice/go-worker-pool` with `go-practice` last used in this browser
- **THEN** the browser shows `/workbench/go-practice?start=alice/go-worker-pool` and, once Claude Code is ready, its input reads `Start the kata alice/go-worker-pool.`

#### Scenario: Resume an attempt
- **WHEN** `bob` chooses Resume in browser on his attempt `go-worker-pool-1` linked to `go-practice`, and the machine has no clone of it
- **THEN** the boot steps include getting `go-worker-pool-1` and the Files view shows `attempts/go-worker-pool-1`

#### Scenario: Not the learner
- **WHEN** `alice` views `bob`'s attempt page
- **THEN** no Resume in browser control is shown

### Requirement: Questionnaire tabs
While a machine runs in the tab, a questionnaire SHALL open as a workbench editor tab showing the questionnaire page's content under the questionnaire page's rules, except that the current step SHALL be kept in the workbench's address as `q` and `step` parameters. A new questionnaire of the user SHALL open in a background tab and come to the front once unless the learner typed in the editor or a terminal within the last 3 seconds. The guest's request to open a questionnaire's address SHALL open its tab. A Questions view SHALL list the attempt's questionnaires and the user's open questionnaires with their state, its badge counting the unanswered ones; final ones SHALL open read-only.

#### Scenario: Kata quiz arrives
- **WHEN** the agent runs `katalog questionnaire create --from answers/prediction.yaml --wait` while `bob` is not typing
- **THEN** the quiz opens in front as a tab, the Questions badge counts it, and the machine keeps running

#### Scenario: Step in the address
- **WHEN** `bob` moves from step 2 to step 3 in the tab and presses Back
- **THEN** the tab shows step 2 and the browser stays on the workbench

#### Scenario: Submitted
- **WHEN** `bob` submits the quiz in the tab
- **THEN** the agent's `questionnaire … --wait` receives the answers and writes `answers/prediction.yaml`

