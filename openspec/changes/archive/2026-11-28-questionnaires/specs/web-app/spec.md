## MODIFIED Requirements

### Requirement: Own profile tabs
A user's own profile SHALL offer, after Overview and Katas, the tabs Inbox at `/<handle>/inbox`, labelled with the number of unread inbox notifications when there are any, Attempts at `/<handle>/attempts`, Questionnaires at `/<handle>/questionnaires`, Workspaces at `/<handle>/workspaces` and Settings at `/<handle>/settings`. The Attempts tab SHALL show the list of the Katas page's My attempts tab, with its filter and paging kept in the tab's own address. These tabs and every address below them SHALL be offered only to the profile's user: to any other signed-in user they SHALL show the not-found page without the profile's header, exactly as for a handle that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo` whatever the handle.

#### Scenario: Own tabs
- **WHEN** `bob` with 3 unread notifications opens `/bob`
- **THEN** the tabs Overview, Katas, Inbox (3), Attempts, Questionnaires, Workspaces and Settings are shown in one row

#### Scenario: Attempts tab
- **WHEN** `bob` opens `/bob/attempts?state=open`
- **THEN** his open attempts are listed as on `/katas/attempts?state=open`, and choosing the completed filter changes the address to `/bob/attempts?state=completed`

#### Scenario: Another user's inbox
- **WHEN** `bob` opens `/alice/inbox`
- **THEN** the not-found page is shown, as for `/nobody/inbox`, and no notifications are requested

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/alice/settings`
- **THEN** they are sent to `/signin?returnTo=%2Falice%2Fsettings`

## ADDED Requirements

### Requirement: Questionnaire page
`/q/<id>` SHALL be a signed-in page showing the questionnaire's title as its only top-level heading, the creating client (or "you" when created in the browser), the time left, the number of answered questions and the draft saving state, and its intro. It SHALL show one question per step with a step navigation listing every question by label (or number) with its answered and required state and a final review step, presented as a menu on narrow viewports; the current step SHALL be kept in the page URL and moving to a step SHALL move focus to its heading. Prompts and the intro SHALL be rendered under the Markdown and code block rules, with prompt headings nested below the step heading; titles and every label SHALL be shown as plain text. Choice questions SHALL be answered with a radio or checkbox list that prevents more than `max` choices, scales with a radio group showing its end labels, and text questions with a text field or, when multiline, a text area; no input SHALL be of password type or offer stored credentials. Each answer SHALL be saved as a draft about 500 ms after the last change and when leaving its step, with a retry when saving fails. The review step SHALL list every question and its answer with a control to change it, mark missing required answers and too few choices, and offer submitting only when nothing is missing. After submitting, the page SHALL say that the answers were sent to the agent and show them read-only. A "Not now" control SHALL decline after confirmation. Every step SHALL show a fixed notice that the questions were written by the agent and that passwords, tokens and other secrets must never be entered. A final questionnaire SHALL be shown read-only with its state and SHALL offer deleting it after confirmation, after which the browser SHALL show the user's Questionnaires tab. The page SHALL refresh on `questionnaire.*` events for its questionnaire, keeping answers being edited or not yet saved.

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

#### Scenario: Delete a submitted questionnaire
- **WHEN** `bob` deletes his submitted questionnaire on its page and confirms
- **THEN** the api receives `DELETE /api/v1/questionnaires/<id>` and the browser shows `/bob/questionnaires`

#### Scenario: Other user's questionnaire
- **WHEN** `alice` opens `/q/<id>` of `bob`'s questionnaire
- **THEN** she sees the not-found state

### Requirement: Questionnaires tab
The Questionnaires tab of the own profile, at `/<handle>/questionnaires`, SHALL list the user's questionnaires inside a section card, newest first, each with title, status, creating client (or "you"), number of questions, creation date or time left while open, and linked attempt or kata, linking to its page; with a choice of open, submitted or all questionnaires kept in the tab's address, all by default; 10 at a time with further entries loaded on request; and refreshing on `questionnaire.*` events, keeping the choice and the entries loaded on request. Without questionnaires the tab SHALL say that the user's agent creates them when it asks several questions at once.

#### Scenario: Submitted filter
- **WHEN** `bob` opens `/bob/questionnaires?status=submitted`
- **THEN** the page requests `/api/v1/questionnaires` with `status=submitted` and `limit=10` and lists the returned questionnaires with Submitted chosen

#### Scenario: Arrives live
- **WHEN** `bob` has `/bob/questionnaires` open and his agent creates a questionnaire
- **THEN** it appears at the top of the list as open without a reload

#### Scenario: None yet
- **WHEN** `carol` has never had a questionnaire and opens `/carol/questionnaires`
- **THEN** the tab says that her agent creates questionnaires when it asks several questions at once

### Requirement: Questionnaire toasts
Every open tab of `www` with a signed-in user SHALL, on `questionnaire.created`, show a toast naming the creating client and the number of questions with a control that opens the questionnaire's page, unless the tab already shows that page. The toast SHALL stay longer than a toast without a control and SHALL NOT navigate by itself.

#### Scenario: Questions arrive
- **WHEN** `bob` has `/katas` open and his agent, `Claude Code`, creates a questionnaire with 4 questions
- **THEN** the tab shows "Claude Code has 4 questions for you" with an "Answer" control linking to `/q/<id>`, and stays on `/katas`

#### Scenario: Already on the page
- **WHEN** the tab already shows `/q/<id>` for that questionnaire
- **THEN** no toast is shown

### Requirement: Questionnaires on the attempt page
On the attempt page, the learner, and only the learner, SHALL be shown the questionnaires linked to the attempt with title, status and date, each linking to its page, when there are any. This part SHALL refresh on `questionnaire.*` events for its attempt. For other viewers the page SHALL NOT request questionnaires.

#### Scenario: Linked questionnaire
- **WHEN** `bob` opens his attempt after submitting a reflection questionnaire linked to it
- **THEN** the page lists the questionnaire as submitted, linking to `/q/<id>`

#### Scenario: Author does not see questionnaires
- **WHEN** `alice`, the kata's owner, opens `bob`'s attempt that has a linked questionnaire
- **THEN** the page shows no questionnaire and makes no questionnaire request

#### Scenario: Appears live
- **WHEN** `bob` has his attempt open and his agent creates a questionnaire linked to it
- **THEN** the page lists it as open without a reload
