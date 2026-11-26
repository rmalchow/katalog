# web-app Specification

## Purpose
TBD - created by archiving change web-app. Update Purpose after archive.
## Requirements
### Requirement: Frontend workspace
The frontend SHALL be one Angular workspace in `frontend/` holding the applications `www` and `admin` and code shared between them, with strict TypeScript and strict template checking. `development/dev ui-check` SHALL build both applications in the production configuration and run their unit tests, failing when any build or test fails, and `development/dev check` SHALL run it when `frontend/package.json` exists.

#### Scenario: Failing unit test
- **WHEN** a unit test of `www` fails and `development/dev ui-check` runs
- **THEN** it exits with a non-zero status

#### Scenario: Template type error
- **WHEN** a template of either application reads a field its component does not define
- **THEN** `development/dev ui-check` fails

#### Scenario: Check includes the frontend
- **WHEN** `frontend/package.json` exists and `development/dev check` runs
- **THEN** the frontend build and unit tests run after the backend checks

### Requirement: Development serving
On the development stack, `www` SHALL be served by the Angular dev server with live reload at `https://www.<domain>` through Traefik, and the dev server SHALL accept the Traefik host name without accepting every host.

#### Scenario: Through Traefik
- **WHEN** the stack is up and a browser opens `https://www.<domain>/katas`
- **THEN** the catalogue page loads and is not refused as a blocked host

#### Scenario: Foreign host
- **WHEN** a request reaches the dev server with a `Host` header of another domain
- **THEN** the dev server refuses it

### Requirement: Same-origin api access
The applications SHALL call the api only by paths on their own origin and SHALL authenticate only with the session cookie. They SHALL NOT store tokens or credentials in browser storage and SHALL NOT send an `Authorization` header.

#### Scenario: Signed-in request
- **WHEN** a signed-in user opens the dashboard
- **THEN** the api requests go to `/api/v1/…` on the page's origin, carry the session cookie, and carry no `Authorization` header

### Requirement: Error presentation
Every api error SHALL be presented from its envelope: codes the application knows SHALL be shown with the application's sentence for that code, other codes with the envelope's message, and responses that are not an envelope as the service being unreachable. Error messages SHALL be announced to assistive technology.

#### Scenario: Known code
- **WHEN** sign-up answers 409 with code `handle_taken`
- **THEN** the handle field shows that the handle is taken

#### Scenario: Unknown code
- **WHEN** an api call answers with a code the application does not know
- **THEN** the envelope's message is shown

#### Scenario: Gateway error
- **WHEN** an api call answers 502 with a body that is not an error envelope
- **THEN** the page states that the service is not reachable

### Requirement: Signed-in routes
Pages that require a user SHALL send a signed-out visitor to `/signin` with the requested path as `returnTo`. A session that ends while a page is open SHALL switch the page to its signed-out state without discarding entered form data.

#### Scenario: Dashboard signed out
- **WHEN** a signed-out visitor opens `/dashboard`
- **THEN** they are sent to `/signin?returnTo=/dashboard`

#### Scenario: Session expired on an open form
- **WHEN** a user's session has expired and they submit the workspace form
- **THEN** the page shows a sign-in prompt and the form keeps its values

### Requirement: Sign-in page
`/signin` SHALL offer the password form only while password authentication is enabled and one sign-in link per configured OIDC provider, each starting that provider's sign-in with the page's `returnTo`. After a successful sign-in the browser SHALL load `returnTo` when it is a safe destination under the rule the api applies to OIDC sign-in, and `/` otherwise. The page SHALL show the message for an `error` query parameter. A correct password for an unverified email SHALL offer to send a new verification link.

#### Scenario: OIDC link carries returnTo
- **WHEN** a signed-out visitor opens `/signin?returnTo=/katas/alice/go-worker-pool` on an instance with provider `dex`
- **THEN** the page links to `/api/v1/auth/oidc/dex/start?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool`

#### Scenario: Return to an OAuth authorization request
- **WHEN** a user signs in with a password on `/signin?returnTo=/oauth/authorize?client_id=katalog-cli`
- **THEN** the browser loads `/oauth/authorize?client_id=katalog-cli`

#### Scenario: Open redirect refused
- **WHEN** a user signs in on `/signin?returnTo=//evil.example/`
- **THEN** the browser loads `/`

#### Scenario: Password authentication disabled
- **WHEN** the instance has password authentication disabled
- **THEN** `/signin` shows no email and password fields

#### Scenario: Pending account
- **WHEN** the api redirects to `/signin?error=account_pending`
- **THEN** the page states that the account waits for approval by an admin

#### Scenario: Unverified email
- **WHEN** sign-in answers 403 with code `email_unverified`
- **THEN** the page offers to send a new verification link to the entered address

### Requirement: Sign-up page
`/signup` SHALL offer account creation with handle, email and password only while the instance reports both password authentication and self-signup enabled, SHALL state before submission that the handle is public, and SHALL answer every accepted request with the same confirmation that a verification link was sent.

#### Scenario: Sign-up closed
- **WHEN** the instance has self-signup disabled and a visitor opens `/signup`
- **THEN** the page states that sign-up is closed and shows no form

#### Scenario: Accepted
- **WHEN** sign-up answers 202
- **THEN** the page tells the visitor to check their inbox for a verification link

### Requirement: Email link pages
`/verify-email` SHALL consume its `token` on load and report success or an invalid link, offering a new link when invalid. `/reset-password` SHALL request a reset link when opened without `token`, and with `token` SHALL set a new password and then direct the user to sign in.

#### Scenario: Valid verification link
- **WHEN** a visitor opens `/verify-email?token=<valid token>`
- **THEN** the page states that the email address is verified and links to sign-in

#### Scenario: Used verification link
- **WHEN** the verification answers 400 with code `invalid_token`
- **THEN** the page states that the link is used or expired and offers to send a new one

#### Scenario: Invitation link
- **WHEN** an invited user opens `/reset-password?token=<invite token>` and sets a password of 10 or more characters
- **THEN** the password is set and the page directs them to sign in

#### Scenario: Reset request
- **WHEN** a visitor requests a reset link for any address
- **THEN** the page gives the same confirmation whether or not an account exists

### Requirement: Public profile page
`/<handle>` SHALL show the profile the api returns for that handle together with the katas the api lists for that owner. A handle the api does not return, or that is not a valid handle, SHALL show the not-found page. Fixed application paths SHALL take precedence over handles.

#### Scenario: Visible profile
- **WHEN** a visitor opens `/alice` and the api returns her profile
- **THEN** the page shows her handle, display name, join date and her listed katas

#### Scenario: Hidden profile
- **WHEN** the api answers 404 for `/carol`
- **THEN** the not-found page is shown

#### Scenario: Fixed path
- **WHEN** a visitor opens `/katas`
- **THEN** the catalogue is shown, not a profile

### Requirement: Account pages
Signed-in users SHALL be able to change their handle, display name and profile visibility, including returning to the instance default whose current value is shown; change or set their password; link and unlink OIDC identities; create, list and delete personal access tokens; and list and disconnect connected applications. A created token's value SHALL be shown once with a copy control and SHALL NOT be kept after leaving the page. Unlinking, deleting a token and disconnecting an application SHALL ask for confirmation.

#### Scenario: Visibility back to default
- **WHEN** a user selects the instance default visibility and saves
- **THEN** the api receives `profileVisibility` `null`

#### Scenario: Token shown once
- **WHEN** a user creates a token named `laptop git` with scope `git:write`
- **THEN** the page shows the `katalog_pat_` value once, and after navigating away and back the list shows the token without its value

#### Scenario: Link a provider
- **WHEN** a user without a `dex` identity opens `/account/security`
- **THEN** the page links to `/api/v1/auth/oidc/dex/start?mode=link&returnTo=%2Faccount%2Fsecurity`

#### Scenario: Last sign-in method
- **WHEN** unlinking answers 409 with code `last_identity`
- **THEN** the page explains that a password or another provider is needed first

### Requirement: Catalogue and search page
`/katas` SHALL list katas from the search api, passing the query text and the filters language, tool, topic, difficulty, maximum minutes, owner and, for signed-in users only, `forMe`. The search state SHALL be kept in the page URL so that a URL reproduces the results. Every filter except `forMe` SHALL be an autocomplete control: language, tool, topic, difficulty and owner SHALL suggest facet values requested with the page's other active filters, and maximum minutes SHALL suggest fixed presets. Difficulty SHALL accept only its three values and maximum minutes only whole numbers; the other filters SHALL accept free text. An active filter SHALL show its value with a control that removes it. The page SHALL say when semantic search is unavailable.

#### Scenario: Linked search
- **WHEN** a visitor opens `/katas?q=channels&language=go`
- **THEN** the page requests `/api/v1/search/katas` with `q=channels` and `language=go` and lists the results

#### Scenario: For me hidden when signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** no option to exclude passed katas is offered

#### Scenario: Semantic search unavailable
- **WHEN** the search answers with `semantic` `unavailable`
- **THEN** the page states that results match words only

#### Scenario: Suggestions with the other filters
- **WHEN** a visitor on `/katas?q=pool&topic=concurrency` types `g` into the language filter
- **THEN** the page requests `/api/v1/search/katas/facets` with `field=language`, `term=g` and `topic=concurrency`, without `q`, and lists the values with their counts

#### Scenario: Choosing a suggestion
- **WHEN** the visitor chooses `go` from those suggestions
- **THEN** the page navigates to `/katas?q=pool&language=go&topic=concurrency`

#### Scenario: Removing a filter
- **WHEN** a visitor on `/katas?language=go&topic=concurrency` removes the language filter
- **THEN** the page navigates to `/katas?topic=concurrency`

#### Scenario: Unaccepted difficulty
- **WHEN** a visitor types `expert` into the difficulty filter and presses Enter
- **THEN** the page does not navigate and the filter shows its previous value

### Requirement: Kata page
`/katas/<owner>/<name>` SHALL show the kata's public metadata, its versions and the objectives' titles and descriptions to everyone. For signed-in users it SHALL also show the selected version's instructions, teacher instructions, objectives' checks, the number of attempts started and passed, the user's own attempts at the kata, and a control that starts an attempt at the selected version and opens it. Signed-out visitors SHALL be offered sign-in in place of the content, and no content SHALL be requested for them. A suggested persona SHALL be shown as a hint, linking to workspace creation with that persona preselected when the persona exists.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the page shows title, licence and objective titles, offers sign-in for the instructions, and makes no request for version content

#### Scenario: Signed in, latest version
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the latest version's rendered instructions and the checks of each objective

#### Scenario: Older version selected
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool?version=v1.0.0`
- **THEN** the content of `v1.0.0` is shown and starting an attempt sends version `v1.0.0`

#### Scenario: Start attempt
- **WHEN** a signed-in user starts an attempt and the api answers 201 with id `0193d1`
- **THEN** the browser shows `/attempts/0193d1`

#### Scenario: Suggested persona
- **WHEN** the version suggests `socratic-questioner` and the persona `katalog/socratic-questioner` exists
- **THEN** the page names its title and links to `/workspaces/new?persona=katalog/socratic-questioner`

#### Scenario: Unknown kata
- **WHEN** the api answers 404 for the kata
- **THEN** the not-found page is shown

### Requirement: Markdown rendering
Markdown from katas SHALL be rendered to HTML and inserted only through the framework's HTML sanitisation, which SHALL NOT be bypassed. Highlighted code SHALL be produced from the code's text, never from HTML, and SHALL be inserted through the same sanitisation; a code block's language SHALL be shown as text. Headings in a kata's rendered instructions SHALL be nested below the page's own headings, so the page has a single top-level heading, and a leading heading that repeats the kata's title SHALL be omitted. Rendered links SHALL open without giving the target page access to the opener. Review summaries and comments SHALL be shown as plain text.

#### Scenario: Script in instructions
- **WHEN** a kata's instructions contain `<img src=x onerror=alert(1)>` and `<script>alert(1)</script>`
- **THEN** the rendered page has no `onerror` attribute and no `script` element and no script runs

#### Scenario: Script link
- **WHEN** instructions contain `[click](javascript:alert(1))`
- **THEN** the rendered link has no `javascript:` target

#### Scenario: Script in a code block
- **WHEN** a fence labelled `html` contains `</code><script>alert(1)</script>`
- **THEN** the block shows that text literally and the page has no `script` element

#### Scenario: Markup in a fence's language
- **WHEN** a fence's info string is `"><img src=x onerror=alert(1)>`
- **THEN** the page has no `img` element and no `onerror` attribute, and the header shows the language as text

#### Scenario: Title heading in the instructions
- **WHEN** a kata titled "Worker pool" has instructions starting with `# Worker pool` followed by `## Your task`
- **THEN** the page shows "Worker pool" once, as its only top-level heading, and "Your task" as a heading below the Instructions section heading

#### Scenario: Review text
- **WHEN** a review summary contains `<b>done</b>`
- **THEN** the text `<b>done</b>` is shown literally

### Requirement: Attempt page
`/attempts/<id>` SHALL show the attempt's kata and version, learner, status, progress, start and last activity, the objectives with their state, and every submission with its reviews, each review with reviewer, reviewer kind, trust, verdict, per-objective results and summary. The learner SHALL be shown the commands to resume, clone and submit the attempt. A signed-in user who may write the kata and is not the learner SHALL be offered a human review form per submission that requires a result for every objective and a summary and marks every objective met for the verdict `passed`. The page SHALL refresh on `attempt.updated`, `submission.created` and `review.posted` for its attempt, keeping a review form's entered input.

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

### Requirement: Workspace pages
Signed-in users SHALL be able to list their workspaces, create one by choosing a name, a persona from the listed personas and an agent from the listed agent definitions, and open a workspace page that shows its persona, agent, generation state, whether it is outdated, how to set it up on a computer, and a control to regenerate it, optionally with another persona or agent. When the instance reports an install script, the setup SHALL be the single command `curl -fsSL <installScript> | sh -s -- <owner>/<name>` with a disclosure explaining what it does and how to read the script first, and a disclosure with the individual commands to install the CLI, log in, configure git and clone the workspace; otherwise the page SHALL show those individual commands. No setup instruction SHALL require a Go toolchain. A persona or agent named in the creation page's query SHALL be preselected when listed. The list SHALL refresh on `workspace.updated` and a workspace page on `workspace.updated` for its workspace.

#### Scenario: Create
- **WHEN** a user creates `my-go-workspace` with persona `katalog/socratic-questioner` and agent `katalog/claude-code`
- **THEN** the browser shows the new workspace's page with its setup command

#### Scenario: One-line setup
- **WHEN** the instance reports `installScript` `https://www.katalog.acmealias.org/install.sh` and `bob` opens his workspace `my-go-workspace`
- **THEN** the page shows `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace` with a copy control

#### Scenario: No install script
- **WHEN** the instance reports `installScript` `null` and `cliInstall` `brew install katalog`
- **THEN** the page shows the individual steps, the first being `brew install katalog`, and no one-line command

#### Scenario: Preselected persona
- **WHEN** a user opens `/workspaces/new?persona=katalog/socratic-questioner`
- **THEN** that persona is selected

#### Scenario: Regenerate without change
- **WHEN** regeneration answers with `changed` false
- **THEN** the page states that the workspace is already up to date

#### Scenario: Outdated
- **WHEN** a workspace is reported `outdated`
- **THEN** the list and the workspace page mark it and offer regeneration

#### Scenario: Regenerated by the agent
- **WHEN** `bob` has `/workspaces/<id>` open and his agent regenerates that workspace with another persona
- **THEN** the page shows the new persona and generation time without a reload

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's open attempts with kata, version, status, progress and last activity; completed attempts with kata, version and when passed; the user's katas with the number of attempts started and passed, drafts marked; and the user's workspaces. Each section SHALL load and fail independently and SHALL offer a next action when empty. The attempt sections SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`; the katas section on `kata.version.published` and on attempt events at a listed kata; the workspaces section on `workspace.updated`.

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

### Requirement: Theme and accessibility
The applications SHALL follow the system colour scheme by default and SHALL offer a choice of system, light or dark that is remembered in the browser when storage is available and applied before the first render. The choice SHALL be made with one control in the top bar that names the current choice and switches from system to light, light to dark and dark to system. Every interactive element SHALL be reachable and operable by keyboard with a visible focus indicator, every form control SHALL have a label, and after each navigation focus SHALL move to the new page's main heading. Animations SHALL be reduced to the minimum when the system requests reduced motion.

#### Scenario: System dark
- **WHEN** the system prefers a dark colour scheme and the user made no choice
- **THEN** the dark theme is shown

#### Scenario: Choice remembered
- **WHEN** the user chooses light and reloads
- **THEN** the light theme is shown from the first render

#### Scenario: Storage unavailable
- **WHEN** browser storage throws on access
- **THEN** the application renders with the system theme and no error

#### Scenario: Theme control
- **WHEN** the current choice is system and the user activates the theme control
- **THEN** the light theme is chosen and the control names light as the current choice

#### Scenario: Skip link
- **WHEN** a keyboard user presses Tab on a fresh page
- **THEN** the first focused element is a link that skips to the main content

#### Scenario: Focus after navigation
- **WHEN** a user follows a link from the dashboard to `/workspaces`
- **THEN** focus is on the page's main heading

### Requirement: Not-found page
Unknown paths, and katas, attempts, workspaces and profiles the api answers with 404, SHALL show a not-found page linking to the home page and the catalogue.

#### Scenario: Unknown path
- **WHEN** a visitor opens `/no/such/page`
- **THEN** the not-found page is shown

### Requirement: Application layout
Signed-in pages of `www` SHALL show a top bar with the instance name, the theme control and a user menu offering the profile, the account and sign-out, and a side navigation grouped into Learn (katas, dashboard, attempts), Build (own katas, workspaces) and Account (profile, account and, for admins, the admin application) that marks the entry of the current page. Signed-out visitors SHALL see the top bar with sign-in and, while sign-up is open, sign-up, and no side navigation. The sign-in, sign-up and email link pages SHALL show their form centred without side navigation. On narrow viewports the side navigation SHALL be hidden behind a button that states whether it is expanded.

#### Scenario: Current page marked
- **WHEN** `bob` opens `/workspaces`
- **THEN** the side navigation lists Katas, Dashboard, Attempts, My katas, Workspaces, Profile and Account, and marks Workspaces as the current page

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the page has no side navigation and the top bar offers sign-in

#### Scenario: Narrow viewport
- **WHEN** a signed-in user on a narrow viewport activates the navigation button
- **THEN** the side navigation is shown and the button reports itself as expanded

### Requirement: Attempts page
`/attempts` SHALL list the signed-in user's attempts with kata, version, status, progress and last activity, each linking to its attempt page, and SHALL offer a filter for all, open or completed attempts that is kept in the page URL. The list SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`, keeping the filter.

#### Scenario: Completed filter
- **WHEN** `bob` opens `/attempts?state=completed`
- **THEN** the page requests `/api/v1/attempts?state=completed` and lists the returned attempts

#### Scenario: No attempts
- **WHEN** the user has no attempts
- **THEN** the page links to `/katas`

#### Scenario: Status changes live
- **WHEN** `bob` has `/attempts?state=open` open and a review marks one of the listed attempts passed
- **THEN** the page requests `/api/v1/attempts?state=open` again and the attempt leaves the list

### Requirement: Own katas page
`/katas/mine` SHALL list the signed-in user's katas including drafts, with each kata's latest version and, for published katas, the number of attempts started and passed, and SHALL load further katas on request. The list SHALL refresh on `kata.version.published` without dropping katas loaded on request, and a kata's counts on attempt events at that kata.

#### Scenario: Draft listed
- **WHEN** `alice` owns the published kata `go-worker-pool` and the draft `rust-lifetimes`
- **THEN** `/katas/mine` lists both, marks `rust-lifetimes` as a draft and links `go-worker-pool` to its kata page

#### Scenario: Draft published live
- **WHEN** `alice` has `/katas/mine` open and pushes the tag `v1.0.0` of `rust-lifetimes`
- **THEN** `rust-lifetimes` is shown as published with version `v1.0.0` without a reload

### Requirement: Component demo page
`www` SHALL serve at `/_kit` a page that shows every shared interface component in each of its states without calling the api, and SHALL NOT link to it from its navigation.

#### Scenario: Demo page
- **WHEN** a visitor opens `/_kit`
- **THEN** the page shows the shared components and makes no api request beyond those of the application shell

### Requirement: Device approval page
`/device` SHALL be a signed-in page where the user enters a user code, or arrives with it in the `user_code` query parameter and has it looked up immediately, and then sees the code prominently with the request to compare it with the terminal, the client, the signed-in handle, the scope descriptions, the resource and when the request was made, a warning to approve only a request they just started themselves, and controls to approve or deny. It SHALL show the outcome of the decision and remove the code from the address, SHALL present expired, already decided, unknown and rate-limited codes with their own messages, and SHALL NOT offer the decision when it is displayed inside a frame.

#### Scenario: Prefilled code
- **WHEN** signed-in `bob` opens `/device?user_code=WDJB-MJHT`
- **THEN** the page requests `GET /api/v1/auth/device/WDJB-MJHT` and shows `WDJB-MJHT`, `Katalog CLI`, `@bob` and the request time with Approve and Deny

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/device?user_code=WDJB-MJHT`
- **THEN** they are sent to `/signin?returnTo=%2Fdevice%3Fuser_code%3DWDJB-MJHT`

#### Scenario: Approve
- **WHEN** `bob` approves
- **THEN** the page posts to `/api/v1/auth/device/WDJB-MJHT/approve` and states that the terminal is logged in

#### Scenario: Expired code
- **WHEN** the lookup answers 410 with code `expired_user_code`
- **THEN** the page says the code has expired and to run the command again

#### Scenario: Framed
- **WHEN** the page is loaded inside a frame
- **THEN** it shows no Approve control and asks to open the page directly

### Requirement: Autocomplete control
The shared autocomplete control SHALL follow the WAI-ARIA combobox pattern with a list popup: focus SHALL stay in its text input, and the active suggestion SHALL be conveyed with `aria-activedescendant`. Suggestions SHALL be requested after typing pauses, answers to superseded requests SHALL be discarded, and the popup SHALL state when suggestions are loading, absent or unavailable. Each suggestion SHALL show the part matching the typed text highlighted and, when known, its count. The control's value SHALL change only when the user commits: choosing a suggestion, Enter, Tab on an active suggestion, leaving the input with edited text, or removing the value. Text the field does not accept SHALL NOT be committed and SHALL be replaced by the previous value. The control SHALL show a visible label and, while it holds a value, a control that removes it, and SHALL be usable with touch input.

#### Scenario: Arrow keys
- **WHEN** the popup is closed and the user presses ArrowDown in the input
- **THEN** the popup opens, the first suggestion is active, and the input's `aria-activedescendant` names it while focus stays in the input

#### Scenario: Enter chooses the active suggestion
- **WHEN** the suggestion `go` is active and the user presses Enter
- **THEN** the value becomes `go` and the popup closes

#### Scenario: Escape
- **WHEN** the popup is open and the user presses Escape
- **THEN** the popup closes and the typed text stays; a second Escape clears the text and the value

#### Scenario: Tab accepts
- **WHEN** a suggestion is active and the user presses Tab
- **THEN** its value is committed and focus moves to the next control

#### Scenario: Superseded answer
- **WHEN** the answer for `g` arrives after the answer for `go`
- **THEN** the suggestions for `go` stay shown

#### Scenario: Suggestions unavailable
- **WHEN** the suggestion request fails
- **THEN** the popup says that suggestions are unavailable and typed text can still be committed

### Requirement: Live updates
Both applications SHALL keep pages that show changeable data current through the event stream of the `live-events` capability, opened by a shared service once per tab as soon as a user is signed in, and never for an anonymous visitor. A page SHALL refetch, through its usual api requests, the parts it shows that a received event concerns, at most once per 300 ms per subscription, and every part it shows on every `hello` after the tab's first. A live refetch SHALL keep the current content on screen without a loading state, SHALL keep the shown content and show no error when it fails, and SHALL NOT discard entered input. In a hidden tab the stream SHALL stay open and refetches SHALL wait until the tab is visible again, then run once. On `session.ended` the tab SHALL close the stream and switch to its signed-out state. When the stream fails, the service SHALL reconnect with a growing delay between 1 and 60 seconds unless the user is signed out, and after 10 seconds without a stream the top bar SHALL show an unobtrusive reconnecting hint that is announced to assistive technology and disappears once the stream is back.

#### Scenario: Agent submits
- **WHEN** `bob` has `/attempts/0b6f2c1e-…` open and his agent submits that attempt
- **THEN** the page shows the new submission within a second, without a reload and without a loading state

#### Scenario: Burst coalesced
- **WHEN** a page's subscription receives `submission.created` and, 200 ms later, `review.posted` for the same attempt
- **THEN** the page requests the attempt once

#### Scenario: Reconnected
- **WHEN** a tab's stream is re-established and begins with `hello`
- **THEN** every live part of the open page is refetched once

#### Scenario: Hidden tab
- **WHEN** an event for the open page arrives while its tab is hidden
- **THEN** no request is made until the tab becomes visible, and then one

#### Scenario: Refetch fails
- **WHEN** a live refetch answers 502
- **THEN** the page keeps showing its previous content and shows no error

#### Scenario: Signed out elsewhere
- **WHEN** the tab's stream carries `session.ended`
- **THEN** the page switches to its signed-out state and keeps entered form data

#### Scenario: Api unavailable
- **WHEN** the stream cannot be re-established for 10 seconds
- **THEN** the top bar shows "Reconnecting…", and it disappears when the next `hello` arrives

#### Scenario: Stream opened at sign-in
- **WHEN** a signed-in user opens only `/katas`
- **THEN** the tab opens one event stream before any live page is visited

#### Scenario: No stream for anonymous visitors
- **WHEN** an anonymous visitor opens `/katas`
- **THEN** no event stream is opened

### Requirement: Technology icons
The web app SHALL recognise languages and tools through one registry that maps each recognised value and its aliases, compared case-insensitively, to a display name and a logo or generic glyph. Wherever it shows a kata's languages or tools, it SHALL show each value with its icon and display name; an unrecognised value SHALL be shown with a neutral fallback glyph and the value as written. Lists of katas and of attempts SHALL lead each row with the icon of the kata's first language, else its first tool, else the generic kata glyph. The language and tool filters of the catalogue SHALL show the icon with each suggestion and with a chosen value. Recognition SHALL affect display only: filter values, api requests and URLs SHALL carry the values unchanged. A logo SHALL be drawn in its brand colour only when that colour has a contrast ratio of at least 3:1 against every background a logo can appear on in the current theme, and otherwise in the surrounding text colour. An icon shown next to its name SHALL be hidden from assistive technology; an icon shown alone SHALL carry the name as its accessible name and tooltip. Logos SHALL be shown unmodified apart from their single fill colour; vendored multi-colour artwork SHALL be shown in its own colours and is exempt from the contrast rule. Only artwork whose licence permits use with attribution in any context SHALL be shipped. `www` SHALL serve at `/legal/logos`, linked from every page's footer, a page crediting each shipped logo and each vendored artwork with its owner, licence and source and stating that the marks belong to their owners.

#### Scenario: Alias shown with its logo
- **WHEN** a kata's manifest lists the language `golang` and a visitor opens its kata page
- **THEN** the header shows the Go gopher with the name "Go"

#### Scenario: Unknown language
- **WHEN** a kata's manifest lists the tool `cargo`, which the registry does not recognise
- **THEN** the kata page shows the neutral fallback glyph with the name "cargo"

#### Scenario: Row icon from the first tool
- **WHEN** a catalogue result lists no languages and the tools `docker` and `postgres`
- **THEN** its row leads with the Docker logo

#### Scenario: Value unchanged in the search
- **WHEN** a visitor chooses the suggestion `golang` in the language filter
- **THEN** the suggestion and the chosen value show the Go gopher and the page navigates to `/katas?language=golang`

#### Scenario: Brand colour without contrast
- **WHEN** the light theme is active and the Groovy logo, whose brand colour has less than 3:1 contrast against the light surface, is shown
- **THEN** it is drawn in the surrounding text colour, and in its brand colour after switching to the dark theme

#### Scenario: Icon alone
- **WHEN** a logo is shown without its name next to it
- **THEN** it has the role of an image with the display name as accessible name and tooltip

#### Scenario: Credits
- **WHEN** a visitor opens `/legal/logos`
- **THEN** the Rust logo is listed with its licence `CC-BY-SA-4.0` and its source, and the page makes no api request beyond those of the application shell

#### Scenario: Vendored artwork keeps its colours
- **WHEN** the Go gopher is shown in the light or the dark theme
- **THEN** it is drawn in its own colours, and `/legal/logos` credits Renée French under `CC-BY-4.0` and devicon under `MIT`

### Requirement: Catalogue paging and order
`/katas` SHALL show 20 results at first and SHALL load the next 20 on request, appending them without repeating a kata already shown. It SHALL show how many results are shown out of the search's total, and SHALL say when further results exist that cannot be loaded. The number of results shown and the browse order SHALL be kept in the page URL, so that reloading or returning to the page shows the same order and number of results; changing the query text, a filter or the order SHALL start again from 20 results. Without query text the page SHALL offer the orders newest, title and popular as one exclusive choice; with query text it SHALL offer no order choice and SHALL request relevance order. Facet suggestions SHALL NOT depend on the order or the number of results shown.

#### Scenario: First page
- **WHEN** a visitor opens `/katas?language=go` and 61 katas list `go`
- **THEN** the page requests `/api/v1/search/katas` with `language=go` and `limit=20`, lists 20 katas and shows "Showing 20 of 61" with a control to load more

#### Scenario: Loading more
- **WHEN** the visitor asks for more on that page
- **THEN** the page requests `offset=20&limit=20`, lists 40 katas and its URL becomes `/katas?language=go&n=40`

#### Scenario: Returning to the page
- **WHEN** a visitor opens `/katas?language=go&n=120`
- **THEN** the page lists the first 120 katas, fetched in requests of at most 50

#### Scenario: Order without text
- **WHEN** a visitor on `/katas` chooses the title order
- **THEN** the page navigates to `/katas?sort=title` and requests `sort=title`

#### Scenario: No order with text
- **WHEN** a visitor opens `/katas?q=channels&sort=title`
- **THEN** no order choice is shown and the search request carries `q=channels` without `sort`

#### Scenario: Filter change starts over
- **WHEN** a visitor on `/katas?language=go&n=60` adds the topic `concurrency`
- **THEN** the page navigates to `/katas?language=go&topic=concurrency` and lists at most 20 katas

#### Scenario: Results beyond reach
- **WHEN** a search's `nextOffset` is `null` while fewer than its `total` results are shown
- **THEN** the page offers no control to load more and asks the visitor to narrow the search

#### Scenario: Suggestions ignore paging
- **WHEN** a visitor on `/katas?sort=popular&n=40` types `g` into the language filter
- **THEN** the facet request carries neither `sort`, `n` nor `offset`

### Requirement: Code blocks
Every fenced code block in rendered Markdown SHALL be shown with a header naming the block's language, with the technology icon when the technology registry recognises the language through its keys or aliases, a control that copies the code and a control that expands the block. The block SHALL show line numbers and, when its language is supported, syntax highlighting; a block without a language or with an unsupported one SHALL be shown as plain text with line numbers. Line numbers SHALL be excluded from selections, from copied text and from assistive technology, and copying SHALL yield exactly the code. Long lines SHALL scroll horizontally within the page. The expand control SHALL open the block in a dialog that fills the window, is titled with the language, and shows the code in a larger size with line numbers, highlighting, a copy control and a control that wraps long lines; Escape SHALL close it and return focus to the expand control. The dialog SHALL be usable at phone width. Highlighting code SHALL be loaded only on pages that show a code block, and each language's rules only when a block in that language is shown. Syntax colours SHALL have a contrast ratio of at least 4.5:1 against the code background in both themes. Inline code SHALL be shown unchanged. Within rendered Markdown, running text SHALL keep a reading measure while code blocks and tables, wherever they appear, SHALL be able to use the full content width, and long inline code SHALL wrap rather than widen the page.

#### Scenario: Highlighted block
- **WHEN** a kata's instructions contain a fence labelled `golang` with a Go function
- **THEN** the block's header shows the Go logo and "Go", the lines are numbered and the keyword `func` is highlighted

#### Scenario: Unsupported language
- **WHEN** a fence is labelled `brainfuck`
- **THEN** the header shows "brainfuck" without a logo and the code is shown as plain text with line numbers

#### Scenario: Copy
- **WHEN** a reader activates "Copy code" on a two-line block
- **THEN** the clipboard holds exactly the two lines of code, without line numbers

#### Scenario: Selection without line numbers
- **WHEN** a reader selects all lines of a block and copies the selection
- **THEN** the copied text is the code without line numbers

#### Scenario: Lightbox
- **WHEN** a reader activates "Expand code" on a Go block, turns on line wrapping and presses Escape
- **THEN** a dialog titled "Go code" showed the wrapped, numbered code, and after Escape focus is on the expand control

#### Scenario: No code, no highlighter
- **WHEN** a visitor opens a page whose rendered Markdown has no code block
- **THEN** no highlighting code is loaded

#### Scenario: Long inline code at phone width
- **WHEN** a paragraph contains inline code of 80 characters without spaces and the viewport is 390 px wide
- **THEN** the inline code wraps and the page does not scroll horizontally

#### Scenario: Code block in a list item
- **WHEN** a numbered list item contains a paragraph and a code block with a line longer than the reading measure
- **THEN** the paragraph keeps the reading measure and the code block spans the full content width

