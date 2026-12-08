## ADDED Requirements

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
