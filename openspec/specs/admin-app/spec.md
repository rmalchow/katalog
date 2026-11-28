# admin-app Specification

## Purpose
TBD - created by archiving change admin-app. Update Purpose after archive.
## Requirements
### Requirement: Admin application
The `admin` application SHALL be served below the path `/admin` of every origin the public site is served on, SHALL call the api only by paths on its own origin with the session cookie, and SHALL link to the public application by paths on its own origin. A request to the former admin host SHALL be redirected to the same path and query below `/admin` of the public site. Page paths of the admin application in this specification are relative to `/admin`.

#### Scenario: Same-origin call
- **WHEN** an admin opens `https://www.<domain>/admin/users`
- **THEN** the user list is requested from `https://www.<domain>/api/v1/admin/users` with the session cookie and without an `Authorization` header

#### Scenario: Extra origin
- **WHEN** an admin signed in on the extra origin `https://www.katalog.localhost` opens `https://www.katalog.localhost/admin/users`
- **THEN** the user list is shown without another sign-in

#### Scenario: Former admin host
- **WHEN** a browser opens `https://admin.<domain>/users?status=pending`
- **THEN** it is redirected to `https://www.<domain>/admin/users?status=pending`

### Requirement: Admin access
Every page except the forbidden page SHALL require a signed-in admin. A signed-out visitor SHALL be sent to the public app's sign-in page on the same origin with the requested admin path as `returnTo`, and SHALL return to it after signing in. A signed-in user without the admin role SHALL see a page stating so, offering sign-out, and the application SHALL call no admin endpoint for them.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `https://www.<domain>/admin/approvals`
- **THEN** the browser is sent to `https://www.<domain>/signin?returnTo=%2Fadmin%2Fapprovals`

#### Scenario: Round trip
- **WHEN** that visitor signs in as an admin with a password or an OIDC provider
- **THEN** the browser ends on `https://www.<domain>/admin/approvals` showing the pending users

#### Scenario: Not an admin
- **WHEN** a signed-in user with role `user` opens `https://www.<domain>/admin/users`
- **THEN** the page states that the user is not an admin and no `/api/v1/admin/` request is made

### Requirement: User administration pages
The application SHALL list users with a search text, a status filter and a role filter kept in the page URL, paged as the List paging requirement of the public application defines, showing per user the handle, display name, email and whether it is verified, role, status, number of katas owned, number of attempts, when last seen and when joined; show a user's details and sign-in methods; change a user's role; disable and re-enable a user after confirmation; approve a pending user; and reject a pending user after a confirmation stating that the account is deleted. It SHALL show the number of pending users in its navigation and list them on an approvals page with approve and reject actions. It SHALL offer inviting a user by handle, email and role only while password authentication is enabled. The pending count, the approvals page and the user list SHALL refresh on `admin.users.changed`, the list keeping its search, filters and page.

#### Scenario: Search in the URL
- **WHEN** an admin opens `/users?q=ali&status=pending`
- **THEN** the api is asked for users with `q=ali` and `status=pending`

#### Scenario: Role filter
- **WHEN** an admin opens `/users?role=admin`
- **THEN** the api is asked for users with `role=admin`

#### Scenario: Row content
- **WHEN** the api lists `alice` with email `alice@example.com` verified, 1 kata, 2 attempts and last seen two days ago
- **THEN** her row shows `@alice`, the email marked verified, 1, 2, "2 days ago" and her joining date

#### Scenario: Approve from the approvals page
- **WHEN** an admin approves `carol` on `/approvals`
- **THEN** `carol` disappears from the list and the pending count decreases by one

#### Scenario: Reject needs confirmation
- **WHEN** an admin presses reject for a pending user
- **THEN** nothing is sent until the admin confirms that the account will be deleted

#### Scenario: Last admin
- **WHEN** demoting a user answers 409 with code `last_admin`
- **THEN** the page explains that another admin is needed first

#### Scenario: Invitation unavailable
- **WHEN** password authentication is disabled and an admin opens `/users/new`
- **THEN** the page explains that invitations need password sign-in and shows no form

#### Scenario: Sign-up arrives live
- **WHEN** an admin has `/approvals` open showing 3 pending users and `dave` signs up and awaits approval
- **THEN** `dave` appears in the list and the navigation shows 4 without a reload

#### Scenario: Another admin decides
- **WHEN** two admins have `/approvals` open and one approves `carol`
- **THEN** `carol` disappears from the other admin's list without a reload

#### Scenario: Users paged
- **WHEN** 23 users match and an admin activates page 3 on `/users?status=active`
- **THEN** the api is asked for users with `status=active`, `offset=20` and `limit=10`, the page shows "Showing 21–23 of 23" and the address becomes `/users?status=active&page=3`

### Requirement: Instance settings page
The application SHALL let admins edit the instance name, password authentication, self-signup, legal links and default profile visibility, sending only changed fields, and SHALL make self-signup unavailable in the form while password authentication is off. It SHALL offer rebuilding the search index and report the number of katas queued, or that semantic search is not configured or not reachable. It SHALL show the last 20 entries of the instance settings history outside the AI area, each with time, admin, field and old and new value, refreshed after saving.

#### Scenario: Password off clears self-signup
- **WHEN** an admin unticks password authentication
- **THEN** self-signup is unticked and disabled in the form

#### Scenario: Lock-out refused
- **WHEN** saving answers 409 with code `last_sign_in_method`
- **THEN** the page explains that an admin needs a linked OIDC identity first

#### Scenario: Reindex
- **WHEN** an admin rebuilds the search index and the api answers 202 with 12 queued
- **THEN** the page states that 12 katas are queued

#### Scenario: Semantic search off
- **WHEN** the reindex answers 409 with code `semantic_search_off`
- **THEN** the page states that semantic search is not configured

#### Scenario: History after saving
- **WHEN** an admin renames the instance from `Katalog` to `Dojo`
- **THEN** the history section's first entry names the admin and shows name `Katalog` → `Dojo`

### Requirement: OIDC providers page
The application SHALL show the configured OIDC providers read-only with name, id, issuer, client id, provisioning mode with its meaning, and the redirect URI with a copy control, and SHALL state that providers are configured through the environment.

#### Scenario: Provider shown
- **WHEN** the instance has provider `dex` with provisioning `approval`
- **THEN** the page lists it with its redirect URI and explains that new users wait for approval

### Requirement: Personas and agent definitions pages
The application SHALL list platform personas and platform agent definitions with title, summary, reference and clone URL, SHALL flag a platform repository of that kind that has no indexed definition, and SHALL create a new platform repository of that kind by name, showing its clone URL.

#### Scenario: Unindexed persona repository
- **WHEN** the platform repository `katalog/strict-mentor` of kind `persona` exists but no persona is indexed for it
- **THEN** the personas page lists it as not indexed yet with its clone URL

#### Scenario: Create agent repository
- **WHEN** an admin creates the agent repository `cursor`
- **THEN** the api receives owner `katalog`, name `cursor`, kind `agent` and visibility `signed_in`, and the page shows the new clone URL

### Requirement: Repositories page
The application SHALL list repositories read-only with owner, name, kind, visibility, creation time and clone URL, filtered by kind, owner and name kept in the page URL, paged as the List paging requirement of the public application defines, and SHALL state that workspaces are not listed.

#### Scenario: Filter by kind
- **WHEN** an admin opens `/repositories?kind=kata`
- **THEN** the api is asked for repositories of kind `kata`

#### Scenario: Repositories paged
- **WHEN** an admin opens `/repositories?kind=kata&page=2&size=20`
- **THEN** the api is asked for repositories of kind `kata` with `offset=20` and `limit=20`

### Requirement: Admin link in the public app
The public application SHALL offer signed-in admins an Admin entry in the user menu and an Administration tab, last in the settings' row of tabs, at `/<handle>/settings/administration`, both linking to `/admin`, and SHALL show neither to anyone else, for whom that address SHALL redirect to `/<handle>/settings/profile`.

#### Scenario: Admin sees the link
- **WHEN** an admin `root-admin` opens the user menu and `/root-admin/settings/administration`
- **THEN** the user menu has an entry Admin linking to `/admin`, and the settings have a tab Administration whose section links to `/admin`

#### Scenario: User does not
- **WHEN** a user with role `user` opens the user menu and their settings page
- **THEN** the user menu has no Admin entry, the settings have no tab Administration, and `/<handle>/settings/administration` redirects to `/<handle>/settings/profile`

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
The application SHALL offer an AI area with tabs under the page heading, each a link with its own address, in this order: Overview at `/ai`, the default; Usage at `/ai/usage`; Submissions at `/ai/submissions`; and Settings at `/ai/settings`. The Overview tab SHALL show the versions waiting for a check or held and not acknowledged, each linked, with a release control and, for a held version, a control that acknowledges it; the spend of today against the daily cap and of the month against the monthly cap, each with its warning and exhausted state, or the spend alone where no cap is set; the newest flagged items, linked to their detail; and the AI status: whether AI is on, whether the provider is ready, and the breaker state. The Submissions tab SHALL list the AI submissions with a filter bar for kind, status, flagged only, showing acknowledged versions, a search by kata, owner or learner and a date range, and a numbered pager, each row naming the versions that reused a kata check's result and an acknowledgement with its admin and note, and linking to its detail at `/ai/submissions/<kind>/<id>`, which SHALL show the findings, each with its category's name rather than its code, and recommendations or the review's per-check results, the versions that reused a kata check's result, for a flagged kata check its hold reason, "Safety concerns" or "Does not meet our quality criteria", for an escalated check or review the model and confidence of the first answer and the escalation model, a release control with an optional note for a held or waiting version, after confirmation, for a held version a control that acknowledges it with an optional note, after confirmation, keeping it held, and for an acknowledged one who acknowledged it, when, the note and a control that withdraws the acknowledgement, and a control that re-checks its kata's latest version, after confirmation, showing whether the check was queued; the Submissions tab SHALL NOT offer re-checking every kata at once. The Settings tab SHALL show the AI settings in sections Provider, Models, Features, Limits, Status and History, sending only changed fields. A field set by environment SHALL be shown disabled and labelled "Set by environment". The API key SHALL be entered in an empty password field that is never pre-filled and cleared after saving; once a key is stored the page SHALL show only that it is set, its last four characters, when and by whom, with Replace and, after confirmation, Remove; a key from the environment SHALL be shown as set by environment without actions; without the server key the field SHALL be disabled with a note naming `KATALOG_SECRETS_KEY`; an undecryptable key SHALL be reported with a request to enter it again. Model lists SHALL be ordered and editable, the first entry being used and the rest fallbacks; under each list a field SHALL set the task's escalation model for answers of low confidence, empty meaning off; each listed model and each escalation model SHALL have input, cached input and output prices. The Limits section SHALL offer the optional monthly and daily budget caps, the warning threshold for both, the calls per minute and the calls per job. The Features section SHALL offer the unchecked-publish policy `hold` or `allow`. Test connection SHALL send the form's current values, including unsaved ones, and show the result per model. The Status section SHALL show the day's and the month's spend against their caps, naming an exhausted cap, the job counts of the last 24 hours, the breaker state, the last error, the problems and the last 20 jobs, and the History section the last 20 entries of the AI area; both SHALL refresh on `ai.job.updated` and after saving. An `invalid_settings` answer SHALL mark the fields it names. The Overview and Submissions tabs SHALL refresh on `ai.job.updated` and `kata.version.updated` and after each action.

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

#### Scenario: Acknowledge a held version
- **WHEN** an admin presses "Acknowledge (keep held)" for held `v1.2.0` of `alice/go-worker-pool` on the Overview, enters the note `author knows` and confirms
- **THEN** `POST /api/v1/admin/katas/alice/go-worker-pool/versions/v1.2.0/acknowledge` is sent with the note and the version leaves the Flagged list

#### Scenario: Show acknowledged
- **WHEN** an admin turns on "Show acknowledged" on the Submissions tab
- **THEN** the URL carries `acknowledged=true`, `GET /api/v1/admin/ai/submissions?acknowledged=true` is requested and `v1.2.0` is listed as held and acknowledged by the admin with the note

#### Scenario: Reused result
- **WHEN** the dry run of `8c1d0e4` was reused for publishing `v1.2.0`
- **THEN** the Submissions tab shows one row for both, saying the dry run was also used for publishing `v1.2.0`

#### Scenario: Category names
- **WHEN** an admin opens the detail of a kata check with a finding of category `coherence`
- **THEN** the findings table shows "Coherence"

### Requirement: AI usage tab
The admin application SHALL offer at `/ai/usage`, the AI area's tab after Overview, the calls, tokens and cost of today, of the last 7 days and of this month; each set cap with the spend against it, the warning threshold and an exhausted cap named; a filter bar for task, model, outcome and range (Today, Last 7 days, Last 30 days, This month) kept in the URL; charts of cost and of tokens over the range per hour or per day, stacked by task, drawn as SVG in the kit's chart colours with a table of the same numbers as text alternative; the invalid rate of each task with answers in the range; a table of the range by model and task across the full width of its card, text columns left and number columns right-aligned in tabular digits; and the matching calls, newest first, with the numbered pager, each with time, task, the job kind above the model, the tokens above the duration, cost, and the outcome with a note when the answer was cut off at the output limit, its error text wrapping within its column. Times SHALL be labelled UTC. The tab SHALL refresh on `ai.job.updated`, at most once every 5 seconds.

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

#### Scenario: Invalid rate
- **WHEN** 1 of the 8 review answers of the range was invalid
- **THEN** the tab shows 12.5 % for Reviews with "1 of 8 answers invalid"

#### Scenario: Long error text
- **WHEN** a call's error message is 300 characters long without spaces
- **THEN** it wraps within the outcome column and the calls list does not scroll sideways

