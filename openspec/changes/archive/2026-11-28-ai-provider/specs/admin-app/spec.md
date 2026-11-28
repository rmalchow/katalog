## ADDED Requirements

### Requirement: AI settings page
The application SHALL offer at `/ai` the AI settings in sections Provider, Models, Features, Limits, Status and History, sending only changed fields. A field set by environment SHALL be shown disabled and labelled "Set by environment". The API key SHALL be entered in an empty password field that is never pre-filled and cleared after saving; once a key is stored the page SHALL show only that it is set, its last four characters, when and by whom, with Replace and, after confirmation, Remove; a key from the environment SHALL be shown as set by environment without actions; without the server key the field SHALL be disabled with a note naming `KATALOG_SECRETS_KEY`; an undecryptable key SHALL be reported with a request to enter it again. Model lists SHALL be ordered and editable, the first entry being used and the rest fallbacks. Test connection SHALL send the form's current values, including unsaved ones, and show the result per model. The Status section SHALL show the month's spend against the cap, the job counts of the last 24 hours, the breaker state, the last error, the problems and the last 20 jobs, and the History section the last 20 entries of the AI area; both SHALL refresh on `ai.job.updated` and after saving. An `invalid_settings` answer SHALL mark the fields it names.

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

## MODIFIED Requirements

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

### Requirement: Admin layout
Admin pages SHALL use the application shell of the public application, with its top bar showing the application and instance names, a link to the public site and a user menu offering the theme choice and sign-out, and SHALL add a side navigation grouped into People (users, approvals with the number of pending users), Content (personas, agent definitions, repositories) and Instance (settings, AI, OIDC providers) that marks the entry of the current page. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded. The forbidden page SHALL show no side navigation.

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
