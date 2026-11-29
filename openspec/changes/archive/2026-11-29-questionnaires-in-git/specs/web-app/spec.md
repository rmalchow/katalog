## MODIFIED Requirements

### Requirement: Questionnaire page
`/q/<id>` SHALL be a signed-in page showing the questionnaire's title as its only top-level heading, the creating client (or "you" when created in the browser), for a kata quiz the quiz id with the kata's `<owner>/<name>` and version, the time left, the number of answered questions and the draft saving state, and its intro. It SHALL show one question per step with a step navigation listing every question by label (or number) with its answered and required state and a final review step, presented as a menu on narrow viewports; the current step SHALL be kept in the page URL and moving to a step SHALL move focus to its heading. Prompts and the intro SHALL be rendered under the Markdown and code block rules, with prompt headings nested below the step heading; titles and every label SHALL be shown as plain text. Choice questions SHALL be answered with a radio or checkbox list that prevents more than `max` choices, scales with a radio group showing its end labels, and text questions with a text field or, when multiline, a text area; no input SHALL be of password type or offer stored credentials. Each answer SHALL be saved as a draft about 500 ms after the last change and when leaving its step, with a retry when saving fails. The review step SHALL list every question and its answer with a control to change it, mark missing required answers and too few choices, and offer submitting only when nothing is missing. After submitting, the page SHALL say that the answers were sent to the agent and show them read-only; for a kata quiz it SHALL add that the agent writes them into `answers/<quiz>.yaml` of the attempt. A "Not now" control SHALL decline after confirmation. Every step SHALL show a fixed notice that the questions were written by the agent, or for a kata quiz by the kata's author, and that passwords, tokens and other secrets must never be entered, and a notice on what happens to the answers: for a kata quiz, that the agent commits them to `answers/<quiz>.yaml` of the attempt, which every signed-in user and every reviewer can read; otherwise, that the agent receives them and may keep them in the learner's private workspace; in both cases, that Katalog deletes its own copy 7 days after the agent fetched it. A final questionnaire SHALL be shown read-only with its state and SHALL offer deleting it after confirmation, after which the browser SHALL show the user's Questionnaires tab. The page SHALL refresh on `questionnaire.*` events for its questionnaire, keeping answers being edited or not yet saved.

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

#### Scenario: Kata quiz notice
- **WHEN** `bob` opens the questionnaire his agent created for the quiz `prediction` of his attempt at `katalog/go-dejava-zero-values` v1.1.0
- **THEN** the page names `prediction`, `katalog/go-dejava-zero-values` and `v1.1.0`, and every step says that the answers are committed to `answers/prediction.yaml`, readable by signed-in users and reviewers, and that Katalog deletes its copy 7 days after the agent fetched it

#### Scenario: Ad-hoc notice
- **WHEN** `bob` opens a self-assessment his agent created
- **THEN** every step says that the agent may keep the answers in his private workspace and that Katalog deletes its copy 7 days after the agent fetched it

## ADDED Requirements

### Requirement: Quizzes on the attempt page
When the attempted version has quizzes, the attempt page SHALL show to every reader a section listing each quiz from the attempt detail's `quizzes` with its title, when it is asked, its state and, when present, its answers shown under each question's prompt with option labels for option ids, and its problems. For the learner, a quiz that is not answered SHALL show that the agent sends it and the command `katalog questionnaire create --from answers/<quiz>.yaml`. The section SHALL refresh with the page on `attempt.updated`. Prompts SHALL be rendered under the Markdown and code block rules and answers as plain text.

#### Scenario: Answered prediction
- **WHEN** `carol` opens `bob`'s attempt whose `prediction` quiz is answered with `panics` `a`
- **THEN** the section shows the prompt of `panics` with the answer "m[k]++ on a nil map"

#### Scenario: Learner sees how to answer
- **WHEN** `bob` opens his attempt whose `reflection` quiz is unanswered
- **THEN** the section shows `reflection` as unanswered with `katalog questionnaire create --from answers/reflection.yaml`

#### Scenario: Problem shown
- **WHEN** the learner's answer file answers `panics` with `d`
- **THEN** the section shows `prediction` as partly answered with the problem naming `panics`

#### Scenario: State unknown
- **WHEN** the attempt detail carries quizzes with state `unknown`
- **THEN** the section says the answers cannot be shown right now and the rest of the page works as usual
