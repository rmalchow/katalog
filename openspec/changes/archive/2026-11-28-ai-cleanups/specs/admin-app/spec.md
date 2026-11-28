## MODIFIED Requirements

### Requirement: Admin layout
Admin pages SHALL use the application shell of the public application, with its top bar showing the application and instance names, a link to the public site and a user menu offering the theme choice and sign-out, and SHALL add a side navigation grouped into People (users, approvals with the number of pending users), Content (personas, agent definitions, repositories) and Instance (settings, AI, OIDC providers) that marks the entry of the current page. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded. The forbidden page SHALL show no side navigation. Admin pages SHALL head their content with the neutral page header band of the public application. Below the band, cards and sections SHALL be separated by one section gap on every page and tab, cards placed side by side SHALL be of equal height, and every card and section SHALL use the same padding.

#### Scenario: Shared shell with its own navigation
- **WHEN** an admin opens `/users` and then `/dashboard` of the public application
- **THEN** both pages show the same top bar layout, the theme choice in the user menu and the skip link, and only the admin page shows a side navigation

#### Scenario: Pending count in the navigation
- **WHEN** an admin opens `/users` while 3 users are pending
- **THEN** the Approvals entry of the side navigation shows 3

#### Scenario: Narrow viewport
- **WHEN** an admin on a narrow viewport activates the navigation button
- **THEN** the side navigation is shown and the button reports itself as expanded

#### Scenario: Not an admin
- **WHEN** a signed-in user with role `user` opens the admin app
- **THEN** the page has no side navigation

#### Scenario: AI entry
- **WHEN** an admin opens `/ai`
- **THEN** the Instance group of the side navigation lists Settings, AI and OIDC providers, with AI marked current

#### Scenario: Page header band
- **WHEN** an admin opens `/users`, and then `/ai`
- **THEN** each page is headed by a neutral band with a breadcrumb row, and on `/ai` the band includes its tabs

#### Scenario: AI overview spacing
- **WHEN** an admin opens `/ai`
- **THEN** the AI status and Money spent cards in the first row have the same height, and the gap between that row and "Checks waiting" equals the gap between "Checks waiting" and "Flagged"

### Requirement: AI settings page
The application SHALL offer an AI area with tabs under the page heading, each a link with its own address, in this order: Overview at `/ai`, the default; Usage at `/ai/usage`; Submissions at `/ai/submissions`; and Settings at `/ai/settings`. The Overview tab SHALL show the versions waiting for a check or held, each linked and with a release control; the spend of today against the daily cap and of the month against the monthly cap, each with its warning and exhausted state, or the spend alone where no cap is set; the newest flagged items, linked to their detail; and the AI status: whether AI is on, whether the provider is ready, and the breaker state. The Submissions tab SHALL list the AI submissions with a filter bar for kind, status, flagged only, a search by kata, owner or learner and a date range, and a numbered pager, each row linking to its detail at `/ai/submissions/<kind>/<id>`, which SHALL show the findings and recommendations or the review's per-check results, for a flagged kata check its hold reason, "Safety concerns" or "Does not meet our quality criteria", for an escalated check or review the model and confidence of the first answer and the escalation model, a release control with an optional note for a held or waiting version, after confirmation, and a control that re-checks its kata's latest version, after confirmation, showing whether the check was queued; the Submissions tab SHALL NOT offer re-checking every kata at once. The Settings tab SHALL show the AI settings in sections Provider, Models, Features, Limits, Status and History, sending only changed fields. A field set by environment SHALL be shown disabled and labelled "Set by environment". The API key SHALL be entered in an empty password field that is never pre-filled and cleared after saving; once a key is stored the page SHALL show only that it is set, its last four characters, when and by whom, with Replace and, after confirmation, Remove; a key from the environment SHALL be shown as set by environment without actions; without the server key the field SHALL be disabled with a note naming `KATALOG_SECRETS_KEY`; an undecryptable key SHALL be reported with a request to enter it again. Model lists SHALL be ordered and editable, the first entry being used and the rest fallbacks; under each list a field SHALL set the task's escalation model for answers of low confidence, empty meaning off; each listed model and each escalation model SHALL have input, cached input and output prices. The Limits section SHALL offer the optional monthly and daily budget caps, the warning threshold for both, the calls per minute and the calls per job. The Features section SHALL offer the unchecked-publish policy `hold` or `allow`. Test connection SHALL send the form's current values, including unsaved ones, and show the result per model. The Status section SHALL show the day's and the month's spend against their caps, naming an exhausted cap, the job counts of the last 24 hours, the breaker state, the last error, the problems and the last 20 jobs, and the History section the last 20 entries of the AI area; both SHALL refresh on `ai.job.updated` and after saving. An `invalid_settings` answer SHALL mark the fields it names. The Overview and Submissions tabs SHALL refresh on `ai.job.updated` and `kata.version.updated` and after each action.

#### Scenario: Key shown write-only
- **WHEN** the api reports the key set, stored, ending `4f2a`, updated by `alice`
- **THEN** the page shows "ends in …4f2a" with `alice` and the time, Replace and Remove, and no input holds a key

#### Scenario: Locked by environment
- **WHEN** `locked` contains `baseUrl`
- **THEN** the base URL input is disabled and labelled "Set by environment"

#### Scenario: No server key
- **WHEN** the api reports `secretsKey` false
- **THEN** the key field is disabled with a note to set `KATALOG_SECRETS_KEY`

#### Scenario: Remove needs confirmation
- **WHEN** an admin presses Remove
- **THEN** nothing is sent until the admin confirms, and then `DELETE /api/v1/admin/ai/key` is sent

#### Scenario: Test unsaved values
- **WHEN** an admin changes the base URL to `http://ollama:11434/v1` without saving and presses Test connection
- **THEN** `POST /api/v1/admin/ai/test` carries that base URL and the page lists the result per model

#### Scenario: Invalid settings
- **WHEN** saving answers 400 `invalid_settings` with `fields` `["baseUrl"]`
- **THEN** the base URL field is marked invalid with the message

#### Scenario: Tabs
- **WHEN** an admin opens `/admin/ai`
- **THEN** the Overview tab is current and the tabs Overview, Usage, Submissions and Settings are shown under the heading

#### Scenario: Held version on the overview
- **WHEN** `v1.2.0` of `alice/go-worker-pool` is held
- **THEN** the Overview lists it among the checks waiting and among the flagged items, with a release control

#### Scenario: Release
- **WHEN** an admin releases that version from its detail with the note `false positive: the kata teaches prompt injection` and confirms
- **THEN** `POST /api/v1/admin/katas/alice/go-worker-pool/versions/v1.2.0/release` is sent with the note and the version leaves the checks waiting

#### Scenario: Filter submissions
- **WHEN** an admin chooses kind Review and Flagged only on the Submissions tab
- **THEN** `GET /api/v1/admin/ai/submissions?kind=review&flagged=true` is requested and the pager shows the pages of its `total`

#### Scenario: Re-check a kata
- **WHEN** an admin presses Re-check on the detail of a check of `alice/go-worker-pool` and confirms
- **THEN** `POST /api/v1/admin/katas/alice/go-worker-pool/recheck` is sent and the page shows whether the check was queued

#### Scenario: No bulk re-check
- **WHEN** an admin opens the Submissions tab
- **THEN** it offers no control that re-checks every kata

#### Scenario: Daily cap field
- **WHEN** an admin enters 9 in Daily budget (USD) on the Settings tab and saves
- **THEN** `PATCH /api/v1/admin/ai` carries `{"budget":{"dailyUsd":9}}` and nothing else

#### Scenario: Today against the daily cap
- **WHEN** the daily cap is 9 dollars and today's spend is 7.40 dollars with threshold 80 %
- **THEN** the Overview tab shows today's spend of $7.40 of $9.00 in the warning state

#### Scenario: Escalation field
- **WHEN** an admin enters `anthropic/claude-sonnet-5.5` under the review models as the escalation model and saves
- **THEN** `PATCH /api/v1/admin/ai` carries `{"escalation":{"review":"anthropic/claude-sonnet-5.5"}}` and nothing else

#### Scenario: Escalated review in the submissions detail
- **WHEN** an admin opens the detail of a platform review escalated from `anthropic/claude-haiku-5.5`
- **THEN** the detail says that the first answer of `anthropic/claude-haiku-5.5` had confidence `low` and the review was made by `anthropic/claude-sonnet-5.5`

#### Scenario: Held for quality
- **WHEN** an admin opens the detail of a kata check with hold reason `quality`
- **THEN** it shows "Does not meet our quality criteria" with the findings and recommendations and the release control
