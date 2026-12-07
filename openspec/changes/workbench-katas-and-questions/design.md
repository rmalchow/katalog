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

## Risks / Trade-offs

- [The agent waits while the tab stays in the background] → the badge and the agent terminal's own "waiting"
  output; the tab comes forward once.
- [Typing into a terminal that is not at its prompt] → the strip shows what was typed and Clear removes it.

## Migration Plan

None. `/q/<id>` is unchanged for every tab without a machine.

## Open Questions

None.
