All paths are relative to the repository root. Read `design.md` (Decisions 1–4) and ux.html § 5–7 first. Each group
ends green with `development/dev check` (incl. `ui-check`). Needs `workbench-machine` implemented.

**Archive after `workbench-machine`:** this change ADDS requirements to the `workbench` capability that change creates.

## 1. Questionnaire form extraction — `frontend/projects/www/src/app/pages/questionnaire/`

- [x] 1.1 Split `QuestionnairePage` into `QuestionnaireForm` (inputs: questionnaire id, step binding) and the page shell; `/q/<id>` unchanged (existing tests green, no snapshot changes)
- [x] 1.2 Step binding interface: page binds to its own route, the workbench to `q`/`step` query parameters

## 2. Workbench: questions — `frontend/projects/www/src/app/workbench/questions/`

- [x] 2.1 Questionnaire tab (ember accent) hosting `QuestionnaireForm`, URL `?q=&step=`, Back between steps, read-only when final; after submit with follow edits on, open `answers/<quiz>.yaml` when written
- [x] 2.2 Questions view (attempt's and open questionnaires, state, badge of unanswered), refreshed on `questionnaire.*`
- [x] 2.3 Arrival rule of Decision 4 (background tab, front once unless typing in the last 3 s); toast service: in a machine tab Answer opens the tab, no toast when the tab is open; `openUrl` of `<public>/q/<id>` opens the tab
- [x] 2.4 Component tests for the arrival rule and the toast change

## 3. Workbench: katas — `frontend/projects/www/src/app/workbench/kata/`

- [x] 3.1 Kata view for the current attempt (attempt resolved from the `attempt` parameter or the most recently active attempt cloned in `attempts/`): instructions paragraph + rendered tab from the attempt folder's instructions file, `kt-objectives-progress`, attempt quizzes, submissions, Ask agent to submit; live events
- [x] 3.2 Picker: open attempts (continue), katas for the workspace objective (search api with the objective text), search box; Start with <agent> / Start without agent
- [x] 3.3 Prompt strip and `typeIntoAgent` prompts of Decision 1; agent-ready detection (output then 1.5 s quiet); Clear
- [x] 3.4 Boot handling of `?start=` and `?attempt=` (boot step "attempt" running `katalog resume <name>` unless cloned); no reboot when the workspace runs; stop-other-workspace confirmation

## 4. Entry points

- [x] 4.1 Kata page band: Open in browser split button with workspace menu (last launched in this browser first; "set up first" with size for others; New workspace…), disabled with reason on unsupported devices
- [x] 4.2 Attempt page (learner only): Resume in browser; workspace choice when the attempt has no link
- [x] 4.3 Workspace creation page: `?then=browser&start=…` → after create, browser setup dialog, then the workbench with `start`

## 5. End-to-end verification on the dev stack (`https://www.katalog.localhost`, e2e users only)

- [x] 5.1 `e2e/tests/workbench-katas.spec.ts`, the owner's goal as one flow without a real agent: e2e user creates a workspace in the web UI with `katalog/claude-code`; sets it up in the browser; launches; from the kata page of the seeded example kata uses Open in browser and sees the start prompt typed (not sent) in the agent terminal (the agent terminal shows Claude Code's sign-in screen; the test then uses "Start without agent" for the same kata); the attempt appears under `attempts/`; in a shell `katalog questionnaire create --from answers/<quiz>.yaml --wait` of the kata's `before_work` quiz opens a questionnaire tab; the test answers and submits in the tab; the shell command prints the answers and the file is committed; Commit & push; the attempt page shows the quiz answered and the push; reload, launch: the files are still there; `~/.claude` content never appears in any pushed repository
- [x] 5.2 Same file: the toast's Answer in a machine tab opens the tab and the machine keeps running; `xdg-open https://www.katalog.localhost/q/<id>` in the shell opens the tab
- [x] 5.3 (owner tested interactively 2026-12-07/08 and approved the release) Manual UAT by the owner with his Claude subscription (never automated, never with his credentials in tests): sign Claude Code in once; press Enter on a typed "Start the kata …" prompt; the agent starts the attempt, opens the `before_work` quiz, which arrives as a tab; answer it; the agent continues, commits and pushes; reload keeps Claude signed in; note responsiveness
- [x] 5.4 Update `docs/proposals/browser-workbench/changes.html` coverage when this change is archived; move the proposal to `docs/proposals/archive/` once all five changes are archived
