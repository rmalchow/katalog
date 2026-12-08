## MODIFIED Requirements

### Requirement: Questionnaire toasts
Every open tab of `www` with a signed-in user SHALL, on `questionnaire.created`, show a toast naming the creating client and the number of questions with a control that opens the questionnaire's page, unless the tab already shows that page. In a tab running a workbench machine the control SHALL open the questionnaire as a workbench tab instead, and no toast SHALL be shown when that tab is already open. The toast SHALL stay longer than a toast without a control and SHALL NOT navigate by itself.

#### Scenario: Questions arrive
- **WHEN** `bob` has `/katas` open and his agent, `Claude Code`, creates a questionnaire with 4 questions
- **THEN** the tab shows "Claude Code has 4 questions for you" with an "Answer" control linking to `/q/<id>`, and stays on `/katas`

#### Scenario: Already on the page
- **WHEN** the tab already shows `/q/<id>` for that questionnaire
- **THEN** no toast is shown

#### Scenario: In the workbench
- **WHEN** `bob`'s tab runs a machine and shows `/katas` when his agent creates a questionnaire
- **THEN** the toast's Answer opens the questionnaire as a tab of the workbench and the machine keeps running
