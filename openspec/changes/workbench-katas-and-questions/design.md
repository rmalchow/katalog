## Context

Builds on `workbench-machine` (its `MachineSession` API, design Decision 2) and the screens of
`docs/proposals/browser-workbench/ux.html` § 5–7. Terms:

- **Kata quiz**: a questionnaire declared in a kata's `katalog.yaml` under `quizzes`, with a moment `before_work`,
  `before_submit` or `after_pass`; the attempt clone holds `answers/<quiz>.yaml`, and the agent runs
  `katalog questionnaire create --from answers/prediction.yaml --wait`, which creates the questionnaire, asks
  following tabs to show it, waits up to 100 s per call, and commits the answers into the file.
- **Following tab**: a www tab whose event stream has `follow=1`; the api's `navigate` events go only there.
- **Typed prompt**: text written into the agent terminal's input without a newline.

## Goals / Non-Goals

**Goals:** pick and start a kata without leaving the machine; answer every questionnaire next to the code; the
agent keeps driving the kata (persona, quizzes, objectives) exactly as in the CLI flow.

**Non-Goals:** detecting precisely that the agent is blocked on a questionnaire (we bring the tab forward on
arrival instead); a kata picker that knows which toolchain layers a kata needs (one image for now).

## Decisions

### Decision 1: The page types, the learner sends

Worked example: `bob` picks `katalog/go-rate-limiter` in the picker with "Start with Claude Code". The page calls
`machine.typeIntoAgent('Start the kata katalog/go-rate-limiter.')`, focuses the agent terminal, and shows the strip
"Press Enter in the terminal to ask Claude Code to start katalog/go-rate-limiter." with Clear (which types as many
backspaces as it typed, if the input still ends with them). The agent then runs `katalog start` itself, so it knows
about the attempt, opens the `before_work` quiz, and so on.

Prompts: `Start the kata <ref>.`, `Continue my attempt <name>.`, `Submit my attempt <name>.` (Ask agent to submit).

Rejected: the page starting the attempt through the api behind the agent's back (the agent would not know it exists
and would not ask the `before_work` quiz); pressing Enter (the learner should see and send what is asked on their
behalf).

For `?start=` and `?attempt=` the page waits until the agent is ready: the agent terminal has produced output and
then been quiet for 1.5 s. With `?attempt=<name>` the page first runs `katalog resume <name>` as the boot step
"attempt" (it clones the attempt into `attempts/` or fast-forwards it) unless that folder exists.

### Decision 2: Entry points and the choice of workspace

| From | Control | Goes to |
| --- | --- | --- |
| kata page band | Open in browser (split: workspace menu) | `/workbench/<ws>?start=<owner>/<kata>` |
| attempt page (learner only) | Resume in browser | `/workbench/<linked ws>?attempt=<name>`; no link → asks which workspace |
| no workspace yet | Open in browser | `/<handle>/workspaces/new?then=browser&start=<owner>/<kata>` |

The default workspace is the one last launched in this browser (device store), else the most recently updated one.
When a machine already runs this workspace in this tab, nothing reboots: the prompt is typed into the running agent.
When a machine runs another workspace, the learner is asked to stop it first (with the leave check of
`workbench-machine`).

### Decision 3: Questionnaire tab = the questionnaire page's body

`QuestionnairePage` is split into `QuestionnaireForm` (everything below the page header: steps, step navigation,
drafts every 500 ms, review step, Not now, read-only after the end, notices on secrets and on who reads the answers)
and the page shell. `/q/<id>` keeps its behaviour and its step in its own URL. The tab hosts the same form with the
step bound to the workbench URL's `q` and `step` parameters: `/workbench/go-practice?attempt=go-worker-pool-1&q=7f3c…&step=2`.
Answering and submitting use the page's session (bearer tokens cannot), which is exactly why the agent in the
machine cannot answer for the learner.

After submission, with follow edits on, `answers/<quiz>.yaml` opens beside the tab when the agent writes it.

Rejected: a modal (blocks looking at the code); answering in the terminal (loses drafts, review step, notices and the
record on the attempt).

### Decision 4: Arrival

On `questionnaire.created` for the user, while a machine runs in the tab: the Questions view's badge counts it; its
tab opens in the background; it comes to the front once unless the learner typed in the editor or a terminal within
the last 3 seconds. The toast's Answer, and the guest's `xdg-open https://<host>/q/<id>` (which the CLI runs when no
following tab showed the questionnaire), open the tab instead of navigating. Kata quizzes of the current attempt
also appear in the Kata view with their moment.

## Implementation notes (2026-12-07)

What the build settled that the decisions above left open, and where it went another way.

### The questionnaire form: a state service, not one component

`QuestionnairePage` is now three pieces in `frontend/projects/www/src/app/pages/questionnaire/`:

- `QuestionnaireState` (`questionnaire-state.ts`): everything the page used to do (loading, drafts every 500 ms,
  review, submit, decline, delete, live refetch). It is provided by the host component, so `/q/<id>` and every
  workbench tab get their own.
- `kt-questionnaire-form`, `kt-questionnaire-line` (the header line with the save state) and `kt-questionnaire-badge`:
  the views, all reading the host's `QuestionnaireState`.
- The **step binding** is a small interface the host passes to `QuestionnaireState.bind()`: the id, the step, `go(step)`
  and `removed()`. `/q/<id>` binds the step to its own `?step=` and navigates back to where the questionnaire was
  listed after Delete; the workbench tab binds it to `?q=<id>&step=` and closes the tab after Delete.

Rejected: one `QuestionnaireForm` component with inputs and outputs. The page's header line (save state, answered
count) sits in `kt-page`'s header slot, outside the form, so both would have needed the same state anyway.
The unit tests of the page now reach the state through the route's injector; none of their expectations changed.

### Arrival and toasts

- **No toast while the workbench shows.** The spec says no toast when the questionnaire's tab is open. Arrival opens
  the tab within the same 300 ms window as the toast would come, so the rule became: a tab running a machine shows no
  toast while it is on `/workbench/<ws>`; on any other page (say `/katas`) it shows the toast, whose Answer is a link
  to `/workbench/<ws>?q=<id>`. That link is an in-app navigation, so the machine keeps running and the tab opens there.
  The shell learns which workspace runs from `MachinePresence.workspace` (the shell must not import the machine code).
- **Following tab.** A `navigate` event to `/q/<id>` in a tab that runs a machine goes to `/workbench/<ws>?q=<id>`.
- **"Front once unless typing."** A questionnaire that arrives while the learner typed in the last 3 s opens in the
  background and comes to the front once the learner pauses for 3 s, at most within 2 minutes. Read literally, the
  rule would leave it in the background for good, and the agent would wait. Keys in a terminal and edits in Monaco
  (not undo/redo) count as typing.
- **The guest's xdg-open** of `<public>/q/<id>` opens the tab and never shows the "wants to open" strip. Only URLs of
  this instance count (`questionnaireIdOf`).
- **The answer file beside the tab.** Follow edits already opens files the agent writes in background tabs, so
  `answers/<quiz>.yaml` opens beside the questionnaire tab when the CLI writes it; nothing extra was built.

### Kata view

- **Current attempt.** `?attempt=<name>`, else the attempt picked in the view, else the most recently active attempt
  whose clone is in `attempts/` (matched by name against `GET /api/v1/attempts`).
- **Instructions** come from the clone: `instructions.learner.file` of its `katalog.yaml` (README.md by default),
  first paragraph shown (headings, code, lists skipped), the whole file as a rendered tab (`md:<path>`), re-rendered
  when the guest changes it.
- **Picker search.** The search api with the typed text, else the workspace's objective, else popular katas.
  `owner/name` typed into the box searches that owner's katas (`owner=` filter): free text alone ranks many
  similarly named katas above `katalog/go-worker-pool`.
- **The default side view is now Kata** (ux.html § 5: the empty workbench shows the picker). The workbench-machine
  e2e test opens Files first.

### Prompts and parameters

- **Agent ready**: output, then 1.5 s quiet; output already in the terminal's history counts as just printed. A
  timeout of 3 minutes types anyway. "Start without agent" waits for the shell's first output (0.3 s quiet) before it
  types `katalog start <ref>` and Enter.
- **The strip** goes away with Clear (backspaces as many as typed) or when Enter is pressed in the agent terminal.
- **`?start=`** is removed from the address once typed (replace), so a reload does not type it again. `start` and
  `attempt` values already acted on are remembered in `WorkbenchKata` for the tab's lifetime.
- **`?attempt=`** at boot adds the step "Get <name> from Katalog" (`katalog resume <name> --no-editor`), shown as
  cached when the clone is there. With the machine already running, Resume in browser resumes it in the background
  (the Kata view says "Getting …") and then types the continue prompt.
- **Stopping another workspace** keeps the existing card of workbench-machine and adds what is not on Katalog
  (`describeUnpushed`), which stays in this browser.

### Entry points

- **Open in browser** (`workbench/open-in-browser.ts`) reads which workspaces were launched in this browser from
  localStorage (`katalog-workbench:<user>:launched`, written at each successful boot) and whether the user consented
  to storing data (`…:consent`), without loading the machine code. Workspaces whose agent has no browser build are
  left out. A workspace never launched here is listed as "set up first (≈ N MB)", N the sum of `/vm/index.json`'s
  image sizes. Without consent in this browser the choice leads to the workspace page with
  `?where=browser&setup=1&start=…`, where the setup dialog opens by itself and Launch carries `start` (or `attempt`)
  on; with consent it goes straight to `/workbench/<ws>?start=…`.
- **Resume in browser** uses the attempt's linked workspace, or the default workspace with the menu for others.
- **New workspace with `then=browser`** preselects Claude Code when no agent is named.

### Tests

The e2e test (`e2e/tests/workbench-katas.spec.ts`) needs an agent nobody signs in to that shows what is typed. On a
`*.localhost` host only, localStorage `katalog-workbench:agent-command` replaces the agent terminal's program
(`agentCommand()` in `machine-session.ts`); the test sets it, ends Claude Code (`pkill`), writes a login file into the
agent's home, and the next agent terminal is bash: what the page types sits on its prompt line, and Enter would print
"command not found". Rejected: a stand-in file on `PATH` in the agent's home (`~/.local/bin` comes before
`/usr/local/bin`): the agent terminal's exec answered "Exec format error" for both a `#!/bin/sh` script and a copy of
the bash binary there, and the boot then fails at "Start Claude Code" (for the VM image engineer: programs on the data
disk do not run through `spawn`). Also rejected: switching the agent by a reload: a reload while the /work mirror
still writes lost part of a `.git`, and the next boot's `katalog setup` refused the directory ("not a clone").

### After the first UAT round

- **Typed prompts wait for the agent's login.** Typed into Claude Code's theme picker or sign-in screen, "Start the
  kata …" chose an option. `MachineSession.agentLoggedIn` is read once the machine runs (the same credentials check
  as the sign-in strip) and set when the sign-in completes; a prompt asked for before that waits
  (`WorkbenchKata.waiting`), the strip above the agent terminal says "Connect Claude Code first", the page checks the
  agent's home every 3 s, and types the prompt once the login is there. Rejected: disabling "Start with Claude Code"
  until then: the learner would not know what to do next, and the `?start=` of "Open in browser" would be lost.
- **A questionnaire tab froze the page.** The tab's title effect called `WorkbenchUi.patch`, which read the tabs it
  then wrote, so the effect woke itself for ever. `patch` reads the tabs untracked and changes nothing when nothing
  differs.
- **"Typing" means the learner's keys.** xterm's own replies (cursor position, focus reports) and the machine's
  version applied to an open Monaco model no longer count as typing for the arrival rule.
- **The picker says before starting what a kata needs.** `MachineSession.fitFor(kata)` (the image index and the
  attached layers): a kata in a language no image provides shows "Rust can't run in the browser yet" and no start
  buttons; one needing a layer this machine lacks says "Needs Python tools (+NN MB)". The workspace-wide
  unsupported notice is the machine side's (scoped to the current attempt there).
- **The CLI honours `$BROWSER`.** In the machine there is no `DISPLAY`, so `katalog questionnaire create` said
  "could not open the browser" before trying anything; `BROWSER=xdg-open` (set by the image) now comes first, read the
  way Python's `webbrowser` reads it (colon-separated, `%s` for the URL). It takes effect with the next VM image build.
- **A toast missed across a reconnect.** The e2e created a questionnaire while the event stream reconnected (just
  after a navigation) and no toast came. `Events.on` also runs `refetch` on every reconnect; `QuestionnaireToasts`
  now treats a refetch without events as a catch-up: the open questionnaires created since its last look are
  announced, each id once.
- **`?attempt=` is handled once.** Like `?start=`, it leaves the address after the continue prompt was typed (the
  attempt stays current in `WorkbenchKata.wanted`), so a reload does not type it again.
- **The CLI's questionnaire address is recognised.** The CLI prints the instance's public URL (`KATALOG_INSTANCE`);
  on the dev stack that is not the page's origin, and `xdg-open` of it showed the "the machine wants to open" strip
  instead of the tab. `questionnaireIdOf` accepts both origins.
- **Learner-facing source.** The bridged CLI's OAuth client is called "Browser workbench"; the Questions view says
  "from your machine" and the tab "A program in your machine is waiting for your answers".

## Risks / Trade-offs

- [The agent waits while the tab stays in the background] → the badge and the agent terminal's own "waiting"
  output; the tab comes forward once.
- [Typing into a terminal that is not at its prompt] → the strip shows what was typed and Clear removes it.

## Migration Plan

None. `/q/<id>` is unchanged for every tab without a machine.

## Open Questions

None.
