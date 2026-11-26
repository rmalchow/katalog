## ADDED Requirements

### Requirement: Questionnaire page
`/q/<id>` SHALL be a signed-in page showing the questionnaire's title as its only top-level heading, the creating client (or "you" when created in the browser), the time left, the number of answered questions and the draft saving state, and its intro. It SHALL show one question per step with a step navigation listing every question by label (or number) with its answered and required state and a final review step, presented as a menu on narrow viewports; the current step SHALL be kept in the page URL and moving to a step SHALL move focus to its heading. Prompts and the intro SHALL be rendered under the Markdown and code block rules, with prompt headings nested below the step heading; titles and every label SHALL be shown as plain text. Choice questions SHALL be answered with a radio or checkbox list that prevents more than `max` choices, scales with a radio group showing its end labels, and text questions with a text field or, when multiline, a text area; no input SHALL be of password type or offer stored credentials. Each answer SHALL be saved as a draft about 500 ms after the last change and when leaving its step, with a retry when saving fails. The review step SHALL list every question and its answer with a control to change it, mark missing required answers and too few choices, and offer submitting only when nothing is missing. After submitting, the page SHALL say that the answers were sent to the agent and show them read-only. A "Not now" control SHALL decline after confirmation. Every step SHALL show a fixed notice that the questions were written by the agent and that passwords, tokens and other secrets must never be entered. A final questionnaire SHALL be shown read-only with its state and SHALL offer deleting it after confirmation. The page SHALL refresh on `questionnaire.*` events for its questionnaire, keeping answers being edited or not yet saved.

#### Scenario: Step in the URL
- **WHEN** `bob` moves from question 2 to question 3 and presses the browser's Back button
- **THEN** the page shows question 2 with focus on its heading

#### Scenario: Code in a prompt
- **WHEN** a prompt contains a fenced Go block
- **THEN** the step shows it as a code block with line numbers, highlighting and copy control

#### Scenario: Draft saved
- **WHEN** `bob` picks 2 on a scale and waits
- **THEN** about 500 ms later the api receives `PUT /api/v1/questionnaires/<id>/answers/goroutines` with `{"value":2}` and the header shows the answer as saved

#### Scenario: Draft from another device
- **WHEN** `bob` has the page open on his laptop and answers question `notes` on his phone
- **THEN** the laptop shows the answer to `notes` without a reload, and the answer he is typing on the laptop stays

#### Scenario: Submit blocked
- **WHEN** `bob` opens the review step without having answered a required question
- **THEN** the step marks that question as missing and submitting is not offered

#### Scenario: Submitted
- **WHEN** `bob` submits on the review step
- **THEN** the page says the answers were sent to his agent and shows them read-only

#### Scenario: Withdrawn by the agent
- **WHEN** `bob` has the page open and his agent cancels the questionnaire
- **THEN** the page shows without a reload that the questions were withdrawn, read-only

#### Scenario: Secrets notice
- **WHEN** any step of a questionnaire is shown
- **THEN** the notice "Never enter passwords, tokens or other secrets here." is visible

#### Scenario: Other user's questionnaire
- **WHEN** `alice` opens `/q/<id>` of `bob`'s questionnaire
- **THEN** she sees the not-found state

### Requirement: Questionnaires list page
`/questionnaires` SHALL be a signed-in page listing the user's questionnaires, newest first, with title, status, creating client, date and linked attempt, each linking to its page, with a filter for open, submitted or all questionnaires kept in the page URL, loading further questionnaires on request, and refreshing on `questionnaire.*` events.

#### Scenario: Submitted filter
- **WHEN** `bob` opens `/questionnaires?status=submitted`
- **THEN** the page requests `/api/v1/questionnaires?status=submitted` and lists the returned questionnaires

### Requirement: Questionnaire notifications
Every open tab of `www` with a signed-in user SHALL, on `questionnaire.created`, show a notification naming the creating client and the number of questions with a control that opens the questionnaire's page, unless the tab already shows that page. The notification SHALL NOT navigate by itself.

#### Scenario: Questions arrive
- **WHEN** `bob` has `/katas` open and his agent, `Claude Code`, creates a questionnaire with 4 questions
- **THEN** the tab shows "Claude Code has 4 questions for you" with an "Answer" control linking to `/q/<id>`, and stays on `/katas`

#### Scenario: Already on the page
- **WHEN** the tab already shows `/q/<id>` for that questionnaire
- **THEN** no notification is shown

## MODIFIED Requirements

### Requirement: Dashboard
`/dashboard` SHALL show, first and only when the user has at least one questionnaire, a section "Questions for you" listing the open questionnaires with title, creating client, number of questions and time left, each linking to its page, or when none is open saying so and linking to the questionnaires list; and the signed-in user's open attempts with kata, version, status, progress and last activity; completed attempts with kata, version and when passed; the user's katas with the number of attempts started and passed, drafts marked; and the user's workspaces. Each section SHALL load and fail independently and, except the questionnaire section, SHALL offer a next action when empty. The attempt sections SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`; the katas section on `kata.version.published` and on attempt events at a listed kata; the workspaces section on `workspace.updated`; the questionnaire section on every `questionnaire.*` event.

#### Scenario: Open attempt listed
- **WHEN** `bob` has an attempt with status `needs_corrections` and progress 2 of 3
- **THEN** the dashboard lists it under open attempts with "needs corrections" and "2 of 3", linking to the attempt page

#### Scenario: Author counts
- **WHEN** `alice` owns `go-worker-pool` with 12 attempts started and 5 passed
- **THEN** the dashboard shows "12 started" and "5 passed" for it

#### Scenario: Section failure
- **WHEN** the workspaces request fails and the attempts requests succeed
- **THEN** the attempts are shown and only the workspaces section shows an error

#### Scenario: No attempts
- **WHEN** the user has no attempts
- **THEN** the open attempts section links to `/katas`

#### Scenario: Attempt started by the agent
- **WHEN** `bob` has the dashboard open and his agent starts an attempt
- **THEN** the attempt appears under open attempts without a reload

#### Scenario: Counts follow attempts
- **WHEN** `alice` has the dashboard open and `bob` starts an attempt at `alice/go-worker-pool`
- **THEN** the started count of `go-worker-pool` increases without a reload

#### Scenario: Questions waiting
- **WHEN** `bob` has an open questionnaire "Before we pick a kata" with 4 questions from `Claude Code`
- **THEN** the dashboard's first section "Questions for you" lists it with "Claude Code", "4 questions" and the time left, linking to `/q/<id>`

#### Scenario: Questionnaire arrives live
- **WHEN** `bob` has the dashboard open and his agent creates a questionnaire
- **THEN** it appears under "Questions for you" without a reload

#### Scenario: Never asked
- **WHEN** `bob` has never had a questionnaire
- **THEN** the dashboard shows no questionnaire section

### Requirement: Attempt page
`/attempts/<id>` SHALL show the attempt's kata and version, learner, status, progress, start and last activity, the objectives with their state, and every submission with its reviews, each review with reviewer, reviewer kind, trust, verdict, per-objective results and summary. The learner SHALL be shown the commands to resume, clone and submit the attempt. A signed-in user who may write the kata and is not the learner SHALL be offered a human review form per submission that requires a result for every objective and a summary and marks every objective met for the verdict `passed`. The learner, and only the learner, SHALL be shown the questionnaires linked to the attempt with title, status and date, each linking to its page, when there are any. The page SHALL refresh on `attempt.updated`, `submission.created` and `review.posted` for its attempt, and its questionnaires on `questionnaire.*` events for its attempt, keeping a review form's entered input.

#### Scenario: Learner's view
- **WHEN** `bob` opens his attempt `go-worker-pool-1`
- **THEN** the page shows `katalog resume go-worker-pool-1` and the attempt's clone URL with copy controls

#### Scenario: Reviews per objective
- **WHEN** a submission has an AI review with 2 of 3 objectives met
- **THEN** the page lists the review as self-reported with each objective's result and comment

#### Scenario: Author reviews
- **WHEN** `alice`, the kata's owner, submits the human review form with verdict `needs_work` on `bob`'s submission
- **THEN** the api receives a review of kind `human` with one result per objective, and the page shows it after reload

#### Scenario: No form for the learner
- **WHEN** `bob` opens his own attempt
- **THEN** no human review form is shown

#### Scenario: Review arrives live
- **WHEN** `bob` has his attempt open and his agent posts an AI review on it
- **THEN** the page shows the review and the new progress without a reload

#### Scenario: Author's draft kept
- **WHEN** `alice` is writing a human review on the page and `bob` pushes to the attempt
- **THEN** the page refreshes and her entered verdict, results and summary remain

#### Scenario: Other attempt
- **WHEN** an event concerns another attempt
- **THEN** the page makes no request

#### Scenario: Linked questionnaire
- **WHEN** `bob` opens his attempt after submitting a reflection questionnaire linked to it
- **THEN** the page lists the questionnaire as submitted, linking to `/q/<id>`

#### Scenario: Author does not see questionnaires
- **WHEN** `alice`, the kata's owner, opens `bob`'s attempt that has a linked questionnaire
- **THEN** the page shows no questionnaire and makes no questionnaire request
