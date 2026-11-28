## MODIFIED Requirements

### Requirement: AI settings page
The application SHALL offer an AI area with tabs under the page heading, each a link with its own address, in this order: Overview at `/ai`, the default; Usage at `/ai/usage`; Submissions at `/ai/submissions`; and Settings at `/ai/settings`. The Overview tab SHALL show the versions waiting for a check or held, each linked and with a release control; the spend of today against the daily cap and of the month against the monthly cap, each with its warning and exhausted state, or the spend alone where no cap is set; the newest flagged items, linked to their detail; and the AI status: whether AI is on, whether the provider is ready, and the breaker state. The Submissions tab SHALL list the AI submissions with a filter bar for kind, status, flagged only, a search by kata, owner or learner and a date range, and a numbered pager, each row linking to its detail at `/ai/submissions/<kind>/<id>`, which SHALL show the findings and recommendations or the review's per-check results, a release control with an optional note for a held or waiting version, after confirmation, and a control that re-checks its kata; the Submissions tab SHALL also offer re-checking the latest version of every kata that has one after a confirmation stating their number, showing how many checks were queued and whether they go through a batch interface. The Settings tab SHALL show the AI settings in sections Provider, Models, Features, Limits, Status and History, sending only changed fields. A field set by environment SHALL be shown disabled and labelled "Set by environment". The API key SHALL be entered in an empty password field that is never pre-filled and cleared after saving; once a key is stored the page SHALL show only that it is set, its last four characters, when and by whom, with Replace and, after confirmation, Remove; a key from the environment SHALL be shown as set by environment without actions; without the server key the field SHALL be disabled with a note naming `KATALOG_SECRETS_KEY`; an undecryptable key SHALL be reported with a request to enter it again. Model lists SHALL be ordered and editable, the first entry being used and the rest fallbacks; each listed model's prices SHALL include optional batch input and output prices. The Limits section SHALL offer the optional monthly and daily budget caps, the warning threshold for both, the calls per minute and the calls per job. The Features section SHALL offer the kata check batch mode `auto` or `off`, noting which providers offer a batch interface, and the unchecked-publish policy `hold` or `allow`. Test connection SHALL send the form's current values, including unsaved ones, and show the result per model. The Status section SHALL show the day's and the month's spend against their caps, naming an exhausted cap, the job counts of the last 24 hours, the breaker state, the last error, the problems and the last 20 jobs, and the History section the last 20 entries of the AI area; both SHALL refresh on `ai.job.updated` and after saving. An `invalid_settings` answer SHALL mark the fields it names. The Overview and Submissions tabs SHALL refresh on `ai.job.updated` and `kata.version.updated` and after each action.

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

#### Scenario: Re-check latest versions
- **WHEN** an admin presses Re-check latest versions with 42 katas that have a latest version and confirms
- **THEN** `POST /api/v1/admin/kata-checks/recheck` is sent and the page shows the number of queued checks

#### Scenario: Daily cap field
- **WHEN** an admin enters 9 in Daily budget (USD) on the Settings tab and saves
- **THEN** `PATCH /api/v1/admin/ai` carries `{"budget":{"dailyUsd":9}}` and nothing else

#### Scenario: Today against the daily cap
- **WHEN** the daily cap is 9 dollars and today's spend is 7.40 dollars with threshold 80 %
- **THEN** the Overview tab shows today's spend of $7.40 of $9.00 in the warning state

## ADDED Requirements

### Requirement: AI usage tab
The admin application SHALL offer at `/ai/usage`, the AI area's tab after Overview, the calls, tokens and cost of today, of the last 7 days and of this month; each set cap with the spend against it, the warning threshold and an exhausted cap named; a filter bar for task, model, outcome and range (Today, Last 7 days, Last 30 days, This month) kept in the URL; charts of cost and of tokens over the range per hour or per day, stacked by task, drawn as SVG in the kit's chart colours with a table of the same numbers as text alternative; a table of the range by model and task; and the matching calls, newest first, with the numbered pager, each with time, task, job kind, model, tokens, cost, latency and outcome. Times SHALL be labelled UTC. The tab SHALL refresh on `ai.job.updated`, at most once every 5 seconds.

#### Scenario: Range filter
- **WHEN** an admin chooses Today in the range filter
- **THEN** the URL carries `range=today`, `GET /api/v1/admin/ai/usage?range=today` and `GET /api/v1/admin/ai/calls?range=today&offset=0&limit=20` are sent, and both charts show 24 hourly bars

#### Scenario: Task filter
- **WHEN** an admin chooses the task Repairs
- **THEN** the charts, the breakdown and the calls show only repair calls, and the totals of today, the last 7 days and the month stay unfiltered

#### Scenario: No cap set
- **WHEN** neither cap is set
- **THEN** the tab shows the spend of today and of the month and says that no cap is set

#### Scenario: Calls paging
- **WHEN** an admin goes to page 2 of the calls with 20 per page
- **THEN** `GET /api/v1/admin/ai/calls` is sent with `offset=20` and the current filters
