## Why

After `workbench-machine` a learner can launch their workspace in the browser and work with Claude Code, but two
parts of the owner's goal are still missing: **picking a kata** from inside the workbench or from a kata page, and
**questionnaires gracefully integrated**. Today a questionnaire (an agent's questions, or a kata's quiz asked
`before_work`, `before_submit` or `after_pass`) arrives as a toast whose Answer navigates to `/q/<id>`; in the
workbench that would hide the code the learner wants to look at while answering, and the agent sits blocked in
`katalog questionnaire wait` until the answers come.

## What Changes

- **Kata view** in the workbench's activity bar: for the attempt being worked on, its instructions (first paragraph,
  full text as a rendered tab), objectives progress, quizzes with their moment and state, submissions, and "Ask agent
  to submit". Without an attempt, a **picker**: continue an open attempt, katas matching the workspace's objective,
  search.
- **Typed prompts**: picking a kata types `Start the kata alice/go-worker-pool.` into the agent's prompt, never
  presses Enter; a strip says so and offers Clear. "Start without agent" runs `katalog start` visibly in a shell tab.
- **Entry points**: "Open in browser" on the kata page (a split button choosing the workspace, last used in this
  browser first) → `/workbench/<workspace>?start=<owner>/<kata>`; "Resume in browser" on the learner's attempt page →
  `?attempt=<name>` (the attempt is resumed into the machine as a boot step); a new workspace created with
  `?then=browser&start=…` goes straight into browser setup.
- **Questionnaire tabs**: a questionnaire opens as an editor tab in the ember accent, rendering the questionnaire
  page's body (steps, drafts every 500 ms, review step, Not now, the fixed notices); the step lives in the
  workbench URL (`?q=<id>&step=2`), so Back moves between steps without leaving the machine.
- **Questions view** with a badge of unanswered questionnaires; on `questionnaire.created` the tab opens in the
  background (in front once when the learner is not typing); the toast's Answer opens the tab instead of navigating;
  the guest's `xdg-open` of a `/q/<id>` URL opens the tab too.
- The **full end-to-end check** of the feature on the development stack.

## Capabilities

### New Capabilities
(none)

### Modified Capabilities
- `workbench` (added by `workbench-machine`): Kata view and picker, typed prompts, entry points, questionnaire tabs,
  Questions view.
- `web-app`: "Questionnaire toasts": in a tab running a workbench machine, Answer opens the questionnaire tab.

## Impact

- `frontend/projects/www/src/app/workbench/` (kata view, picker, questions view, questionnaire tab, prompt strip),
  `frontend/projects/www/src/app/pages/questionnaire/` (extract `QuestionnaireForm` from `QuestionnairePage`, no
  behaviour change for `/q/<id>`), kata page band, attempt page, workspace creation page, the toast service.
- `e2e/tests/workbench-katas.spec.ts`.
- No backend change, no migration.
