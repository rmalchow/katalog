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

### Requirement: Catalogue and search page
`/katas` SHALL list katas from the search api, passing the query text and the filters language, tool, topic, difficulty, maximum minutes, owner and, for signed-in users only, `forMe`. The search state SHALL be kept in the page URL so that a URL reproduces the results. Every filter except `forMe` SHALL be an autocomplete control: language, tool, topic, difficulty and owner SHALL suggest facet values requested with the page's other active filters, and maximum minutes SHALL suggest fixed presets. Difficulty SHALL accept only its three values and maximum minutes only whole numbers; the other filters SHALL accept free text. An active filter SHALL show its value with a control that removes it. The page SHALL say when semantic search is unavailable. A search without results SHALL say that nothing matches, with the empty-state illustration, and offer to clear the query and filters.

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

#### Scenario: Search without results
- **WHEN** a visitor opens `/katas?q=zzqx&owner=nobody` and the search returns no katas
- **THEN** the list shows the empty-state illustration above "No matches." and a control that clears the query and filters

### Requirement: Kata page
`/katas/<owner>/<name>` SHALL show the kata's public metadata, its versions and the objectives' titles and descriptions to everyone. The Overview tab SHALL begin, for drafts, published and private katas and whatever version is selected, with three sections in this order, each always shown and, when it has nothing to show, saying so: the clone command with a copy control across the full width of the content column, the kata's summary headed "Summary", and the repository's `README.md` at the selected version, at `main` for a draft, rendered and headed "README". Signed-out visitors SHALL be told in the first section that cloning needs sign-in and offered sign-in in the third, and no README or version content SHALL be requested for them. The header SHALL NOT repeat the summary. For signed-in users the Overview tab SHALL follow these sections, for a published kata, with the selected version's learner instructions when they are not the README's content, the user's own attempts at the kata, the teacher instructions and the objectives' checks, and the header SHALL offer a control that starts an attempt at the selected version and opens it. The objectives, the prerequisites and a suggested persona SHALL follow for everyone; the persona SHALL be shown as a hint, linking, when the persona exists, to the signed-in user's workspace creation page `/<handle>/workspaces/new` with that persona preselected. No other content SHALL be shown on the Overview tab. For a draft, the page SHALL be marked as a draft, SHALL have the tabs and the sidebar of a published kata and SHALL open on the Files tab at `main`. To users who may write the kata and to admins, the version control SHALL also offer versions that are `pending_check` or `held`, marked with their state, and the header SHALL show a notice for the highest such version: "Version v1.1.0 is being checked" while its check is queued or running, "Version v1.1.0 is waiting for the check: the checking service is unavailable; an admin can release it" while no check can run, and "Version v1.1.0 is held: 1 safety issue", or "Version v1.1.0 is held: does not meet our quality criteria" when its hold reason is `quality`, with a link to the Settings tab; the page SHALL refresh when the version's state changes.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the Overview shows the sections Clone, saying that cloning needs sign-in, Summary and README, offering sign-in, then the objective titles, and no README or version content is requested

#### Scenario: Signed in, latest version
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`, whose manifest takes the learner instructions from `README.md`
- **THEN** the README section shows the latest version's rendered `README.md`, no separate instructions section is shown, and the objectives show their checks

#### Scenario: Instructions other than the README
- **WHEN** a signed-in user opens a kata whose learner instructions are not the content of its `README.md`
- **THEN** the instructions are shown in a section of their own after the README

#### Scenario: Fixed sections
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the Overview begins with the sections Clone, holding `git clone https://www.katalog.acmealias.org/git/alice/go-worker-pool.git` with a copy control across the content column, Summary, holding the manifest's summary, and README, in this order, and the header shows the title without the summary

#### Scenario: Older version selected
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool?version=v1.0.0`
- **THEN** the README and the content of `v1.0.0` are shown and starting an attempt sends version `v1.0.0`

#### Scenario: Start attempt
- **WHEN** a signed-in user starts an attempt and the api answers 201 with id `0193d1`
- **THEN** the browser shows `/attempts/0193d1`

#### Scenario: Suggested persona
- **WHEN** `bob` opens a kata whose version suggests `socratic-questioner` and the persona `katalog/socratic-questioner` exists
- **THEN** the page names its title and links to `/bob/workspaces/new?persona=katalog/socratic-questioner`

#### Scenario: Unknown kata
- **WHEN** the api answers 404 for the kata
- **THEN** the not-found page is shown

#### Scenario: Owner opens a draft
- **WHEN** `alice` opens `/katas/alice/rust-lifetimes`, a draft with files on `main`
- **THEN** the page is marked as a draft, shows the tabs Overview, Files, Reviews and Settings with Files current and the sidebar, offers no attempt, and shows the files of `main`

#### Scenario: Draft overview
- **WHEN** `alice` switches to the Overview tab of her draft `alice/rust-lifetimes`, which has no summary and no `README.md` on `main`
- **THEN** the tab shows the sections Clone with the clone command, Summary saying "No summary yet." and README saying "No README yet.", nothing else, and no version content is requested

#### Scenario: Version being checked
- **WHEN** `alice` opens `/katas/alice/go-worker-pool` while `v1.1.0` is `pending_check` with its check running
- **THEN** the header says "Version v1.1.0 is being checked", the version control offers `v1.1.0` marked as being checked, and after `kata.version.updated` for the kata the notice is gone and `v1.1.0` is the latest version

#### Scenario: Learner during the check
- **WHEN** `bob` opens the kata page while `v1.1.0` is `pending_check`
- **THEN** he sees `v1.0.0` as the latest version and nothing about `v1.1.0`

#### Scenario: Empty draft
- **WHEN** `alice` opens her draft whose repository has no commits
- **THEN** the Files tab says that nothing has been pushed yet and shows the clone command

#### Scenario: Held for quality
- **WHEN** `alice` opens her kata while `v1.1.0` is held with hold reason `quality`
- **THEN** the header shows "Version v1.1.0 is held: does not meet our quality criteria" with a link to the Settings tab

### Requirement: Markdown rendering
Markdown from katas SHALL be rendered to HTML and inserted only through the framework's HTML sanitisation, which SHALL NOT be bypassed. Highlighted code SHALL be produced from the code's text, never from HTML, and SHALL be inserted through the same sanitisation; a code block's language SHALL be shown as text. Headings in a kata's rendered instructions SHALL be nested below the page's own headings, so the page has a single top-level heading, and a leading heading that repeats the kata's title SHALL be omitted. Rendered links SHALL open without giving the target page access to the opener. Summaries and comments of `ai` and `human` reviews SHALL be shown as plain text. The text of platform reviews SHALL be rendered as Markdown through the same sanitisation, without images, raw HTML or followable links: an image SHALL show only its alternative text, raw HTML SHALL be shown as text, and a link SHALL show its text and target as text.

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

#### Scenario: Image in a platform review
- **WHEN** a platform review's reasoning contains `![chart](https://evil.example/c.png?d=secret)`
- **THEN** the page shows the text "chart", has no `img` element and makes no request to `evil.example`

#### Scenario: Link in a platform review
- **WHEN** a platform review's hint contains `[docs](https://go.dev/blog/pipelines)` and `<a href="https://evil.example">x</a>`
- **THEN** the page shows "docs (https://go.dev/blog/pipelines)" as text and the tag literally, and has no `a` element for either

#### Scenario: Emphasis in a platform review
- **WHEN** a platform review's summary contains `` `ctx.Done()` `` and `**feeder**`
- **THEN** they are shown as inline code and strong text

### Requirement: Attempt page
`/attempts/<id>` SHALL show the attempt's kata and version, learner, status, progress, start and last activity, the objectives with their state, and every submission with its reviews, each review with reviewer, reviewer kind, trust, verdict, per-objective results and summary. The page heading SHALL name whose attempt it is: "Your attempt" for the learner, otherwise "Attempt by" and the learner's handle with `@`. Below the passed panel, where shown, the page SHALL show a compact summary card that is set apart from the kata page's header band: it SHALL stand on the regular surface without a tint and carry only a thin strip on its leading edge in the colour of the kata's lead technology (first language, else first tool), neutral without a recognised lead technology. The card SHALL show its parts in one row, wrapping onto further lines where the width does not suffice: that technology's small tile; the kata title at body size, with the kata's `owner/name` and the version beside or under it as a link to the kata page, or without a link when the author has made the kata private; the progress as a small ring with its label; and the number of submissions, the start and the last activity as small, muted, labelled facts with icons, not as chips, each time relative with the exact time as its tooltip. The ring SHALL use the warm accent for the learner's open attempt and the success colour for a passed attempt. For a passed attempt the card SHALL also show the pass drawing at a small size, that the attempt passed and when, and its pass trust. The card's labels and values SHALL be exposed as term and description pairs, its text SHALL keep a contrast of at least 4.5:1 in light and dark themes, and on a narrow viewport its parts SHALL stack. The learner SHALL be shown the commands to resume, clone and submit the attempt. A signed-in user who may write the kata and is not the learner SHALL be offered a human review form per submission that requires a result for every objective and a summary and marks every objective met for the verdict `passed`. The page SHALL refresh on `attempt.updated`, `submission.created` and `review.posted` for its attempt, keeping a review form's entered input. For the learner of a passed attempt, the page SHALL show a passed panel above the attempt's details, whether the attempt passes while the page is open or was passed before: the pass drawing, the kata title, the objectives met, the kata's estimated time, the learner's current streak in the warm accent and whether today counts towards it, the kata's topics, the control that opens the review request when one may be requested, and a kata in the same lead technology the learner has not passed or, failing that, a link to the catalogue. A part whose data is not available SHALL be left out without an error. The panel SHALL be shown expanded the first time it is shown for an attempt in a browser and collapsed to one line afterwards, with a control to expand and collapse it; remembering this SHALL be per browser and a failure to remember SHALL only show it expanded again. When it opens expanded on its own, the panel SHALL be announced politely to assistive technology without moving focus. Its decorative sparks SHALL move once, and SHALL NOT move when reduced motion is requested.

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

#### Scenario: Passed live
- **WHEN** `bob` has his attempt `go-worker-pool-1` open and its status becomes `passed`
- **THEN** the passed panel appears expanded without a reload, is announced politely, and focus stays where it was

#### Scenario: Seen before
- **WHEN** `bob` opens the same passed attempt again in the same browser
- **THEN** the passed panel is one collapsed line that he can expand

#### Scenario: Storage unavailable
- **WHEN** the browser refuses local storage and `bob` opens his passed attempt
- **THEN** the passed panel is shown expanded and the page works as usual

#### Scenario: No streak available
- **WHEN** the read of `bob`'s activity fails
- **THEN** the passed panel shows no streak and no error

#### Scenario: No next kata
- **WHEN** `bob` has passed every other Go kata
- **THEN** the passed panel links to `/katas` instead of a next kata

#### Scenario: Reduced motion
- **WHEN** reduced motion is requested and the passed panel opens expanded
- **THEN** its sparks are shown without moving

#### Scenario: Not for other viewers
- **WHEN** `alice`, the kata's owner, opens `bob`'s passed attempt
- **THEN** no passed panel is shown

#### Scenario: Summary card
- **WHEN** `bob` opens his attempt at `v1.0.0` of `alice/rust-ownership-picklist`, a Rust kata titled "Rust ownership picklist", with 1 of 2 objectives met
- **THEN** the page is headed "Your attempt", and an untinted card with a strip in Rust's colour shows the small Rust tile, "Rust ownership picklist", a link `alice/rust-ownership-picklist` `v1.0.0` to the kata page, a small ring in the warm accent with "1 of 2 objectives met", and Submissions, Started and Last activity as small labelled facts

#### Scenario: Summary on a desktop
- **WHEN** `bob` opens his attempt at a viewport 1440 px wide
- **THEN** the card shows tile and title, the ring and the facts in one row

#### Scenario: Someone else's attempt
- **WHEN** `alice` opens `bob`'s attempt
- **THEN** the page is headed "Attempt by @bob" and the ring is not in the warm accent

#### Scenario: Passed summary
- **WHEN** `bob` opens his passed attempt passed through a platform review
- **THEN** the card shows the pass drawing, "Passed" with when, the ring full in the success colour and the pass trust "Trusted (platform review)"

#### Scenario: Summary on a phone
- **WHEN** `bob` opens his attempt at a viewport 390 px wide
- **THEN** the card shows tile and title, then the ring, then the facts wrapping onto further lines, without horizontal scrolling

### Requirement: Workspace pages
Signed-in users SHALL be able to list their workspaces at `/<handle>/workspaces`, as the Workspaces tab of the own profile, inside a section card, paged as the List paging requirement defines, with query text and one exclusive choice of all, outdated or up-to-date workspaces kept in the address, the default omitted, saying with active query text or choice and no workspaces that none match and offering to clear them; create one at `/<handle>/workspaces/new` by choosing a name, optionally an objective asked as "What do you want to achieve?", a persona from the listed personas and an agent from the listed agent definitions, and open a workspace page at `/<handle>/workspaces/<id>` that shows its objective, persona, agent, generation state, whether it is outdated, how to set it up on a computer, a control to edit the objective, a control to regenerate it, optionally with another persona or agent, and a danger zone, unlocked by typing the workspace's name, with a control to delete the workspace after a confirmation, which then shows the workspaces list. Each entry of the list SHALL show the workspace's objective when it has one. When the instance reports an install script, the setup SHALL be the single command `curl -fsSL <installScript> | sh -s -- <owner>/<name>` with a disclosure explaining that it installs the CLI, logs in, asks a few questions, sets the workspace up in the learner's Katalog folder and starts their coding agent in it, and how to read the script first, and a disclosure with the individual commands to install the CLI and run `katalog setup --instance <public URL> <owner>/<name>`; otherwise the page SHALL show those individual commands. With the single command the page SHALL also show the uninstall command `curl -fsSL <public URL>/uninstall.sh | sh`. No setup instruction SHALL require a Go toolchain. A persona or agent named in the creation page's query SHALL be preselected when listed. The list SHALL refresh on `workspace.updated` and `workspace.deleted` keeping the page shown, and a workspace page SHALL refresh on `workspace.updated` for its workspace and SHALL say on `workspace.deleted` for its workspace that it was deleted, linking to the list.

#### Scenario: Create
- **WHEN** `bob` creates `my-go-workspace` with persona `katalog/socratic-questioner` and agent `katalog/claude-code`
- **THEN** the browser shows `/bob/workspaces/<id>` with the new workspace's setup command

#### Scenario: Create with an objective
- **WHEN** `bob` enters "I want to learn Python" under "What do you want to achieve?" and creates the workspace
- **THEN** the api receives `objective` `I want to learn Python` and the workspace page shows it

#### Scenario: Edit the objective
- **WHEN** `bob` changes the objective on his up-to-date workspace page and saves it
- **THEN** the page shows the new objective and marks the workspace outdated, offering regeneration

#### Scenario: Objective in the list
- **WHEN** `bob` opens `/bob/workspaces` and his workspace `py-start` has the objective `I want to learn Python`
- **THEN** its entry shows `I want to learn Python`

#### Scenario: Delete
- **WHEN** `bob` types `py-start` into the danger zone of that workspace's page, presses Delete workspace and confirms
- **THEN** the api receives `DELETE /api/v1/workspaces/<id>` and the browser shows `/bob/workspaces` without `py-start`

#### Scenario: Deleted elsewhere
- **WHEN** `bob` has `/bob/workspaces/<id>` open and deletes that workspace with the CLI
- **THEN** the page says that the workspace was deleted and links to `/bob/workspaces`, without a reload

#### Scenario: One-line setup
- **WHEN** the instance reports `installScript` `https://www.katalog.acmealias.org/install.sh` and `bob` opens his workspace `my-go-workspace`
- **THEN** the page shows `curl -fsSL https://www.katalog.acmealias.org/install.sh | sh -s -- bob/my-go-workspace` with a copy control

#### Scenario: Uninstall line
- **WHEN** the instance reports `installScript` `https://www.katalog.acmealias.org/install.sh` and `bob` opens his workspace `my-go-workspace`
- **THEN** the page also shows `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh` with a copy control

#### Scenario: No install script
- **WHEN** the instance reports `installScript` `null` and `cliInstall` `brew install katalog`
- **THEN** the page shows the individual steps, `brew install katalog` and `katalog setup --instance <public URL> bob/my-go-workspace`, and no one-line command

#### Scenario: Setup explained
- **WHEN** `bob` opens the disclosure of the one-line setup
- **THEN** it says that the command installs the CLI, logs in, asks a few questions and starts his coding agent in the workspace

#### Scenario: Preselected persona
- **WHEN** `bob` opens `/bob/workspaces/new?persona=katalog/socratic-questioner`
- **THEN** that persona is selected

#### Scenario: Regenerate without change
- **WHEN** regeneration answers with `changed` false
- **THEN** the page states that the workspace is already up to date

#### Scenario: Outdated
- **WHEN** a workspace is reported `outdated`
- **THEN** the list and the workspace page mark it and offer regeneration

#### Scenario: Regenerated by the agent
- **WHEN** `bob` has `/bob/workspaces/<id>` open and his agent regenerates that workspace with another persona
- **THEN** the page shows the new persona and generation time without a reload

#### Scenario: Workspaces paged
- **WHEN** `bob` has 12 workspaces and opens `/bob/workspaces`
- **THEN** the page requests `/api/v1/workspaces` with `offset=0` and `limit=10`, lists 10 inside a section card with "Showing 1–10 of 12" and the pages 1 and 2, and activating page 2 changes the address to `/bob/workspaces?page=2`

#### Scenario: Workspaces filtered
- **WHEN** `bob` opens `/bob/workspaces?q=coach&outdated=true`
- **THEN** the page requests `/api/v1/workspaces` with `q=coach` and `outdated=true`, shows the search box with `coach` and the outdated choice selected

#### Scenario: No workspaces match
- **WHEN** `bob` opens `/bob/workspaces?q=cobol` and no workspace matches
- **THEN** the tab says that no workspaces match and offers to clear the filter, which navigates to `/bob/workspaces`

### Requirement: Dashboard
`/dashboard` SHALL show the signed-in user's own activity from `GET /api/v1/me/activity`, requested for the browser's time zone: a heatmap with one cell per day of the activity window in week columns starting on Monday, shaded in five levels by the day's total activity, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and which is operable with a single tab stop and the arrow keys; headline numbers for katas passed, open attempts, submissions, the current and longest streak and the estimated practice time, plus kata versions published and reviews posted when either is non-zero, each headline number as a tile with an accent bar and the current streak in the warm accent with the last seven days, active days marked, named to assistive technology; a graph of the last 12 weeks with one bar per week stacked by kind; and a tag cloud of what the passed katas covered, one tag per language, tool, topic and difficulty with at least one passed kata, coloured by its category (languages and tools, topics, difficulty) with a legend, all tags the same size, showing its number of passed katas, ordered by that number descending, wrapping without scrolling, showing technology icons for languages and tools, naming its value, category and number to assistive technology, and linking to the catalogue filtered by its value. Each chart SHALL have a text alternative. The page SHALL show, above its other sections, a link to the catalogue `/katas`. The page SHALL also show the three most recently active open attempts as attempt rows, linking to the attempt and to `/katas/attempts`. The activity and the open attempts SHALL load and fail independently and SHALL offer a next action when empty, the open attempts with the empty-state illustration, and both SHALL refresh on `attempt.updated`, `submission.created`, `review.posted` and `kata.version.published`. The page SHALL end with an Installation section: when the instance reports an install script, the single command `curl -fsSL <installScript> | sh` with a copy control, saying that it installs the CLI, logs in, asks a few questions and starts the learner's coding agent in a workspace, followed by the uninstall command `curl -fsSL <public URL>/uninstall.sh | sh`; otherwise the individual commands to install the CLI and run `katalog setup --instance <public URL>`. Of the dashboard, only the heatmap and the current and longest streak SHALL appear on the profile, as its shared activity; the other headline numbers, the weekly graph, the coverage of passed katas and the open attempts SHALL NOT appear on any profile.

#### Scenario: Way to the catalogue
- **WHEN** `bob` opens `/dashboard`
- **THEN** a link "Browse katas" to `/katas` is shown before the activity sections

#### Scenario: Busy day
- **WHEN** `bob` submitted twice and passed one kata on 2026-11-25 and hovers or focuses that day's cell
- **THEN** it shows "2026-11-25", "2 submitted" and "1 passed" and is shaded darker than a day with one activity

#### Scenario: Keyboard through the heatmap
- **WHEN** the heatmap's focused cell is 2026-11-18 and the user presses the right arrow key
- **THEN** focus moves to 2026-11-25, the same weekday one week later, without a second tab stop

#### Scenario: Weekly graph
- **WHEN** `alice` published two versions and started one attempt in the current week
- **THEN** the current week's bar stacks 1 started and 2 published, and its text alternative says so

#### Scenario: Languages covered
- **WHEN** `bob` has passed two Go katas and one TypeScript kata
- **THEN** the dashboard shows Go 2 and TypeScript 1 with their icons, Go before TypeScript and in the same colour

#### Scenario: Tag names and links
- **WHEN** `bob` has passed three Go katas of intermediate difficulty
- **THEN** the Go tag reads "Go, language, 3 katas" to assistive technology and links to `/katas?language=go`, and the Intermediate tag links to `/katas?difficulty=intermediate` in the difficulty colour

#### Scenario: Continue strip
- **WHEN** `bob` has five open attempts
- **THEN** the dashboard lists the three with the most recent activity as attempt rows and links to `/katas/attempts`

#### Scenario: New learner
- **WHEN** `carol` has no activity and no attempts
- **THEN** the heatmap shows empty cells, the languages section and the Continue strip link to `/katas`, and the Continue strip shows the empty-state illustration

#### Scenario: Section failure
- **WHEN** the activity request fails and the attempts request succeeds
- **THEN** the open attempts are shown and only the activity sections show an error

#### Scenario: Agent submits
- **WHEN** `bob` has the dashboard open and his agent submits an attempt
- **THEN** today's cell, the submissions number and the current week's bar increase without a reload

#### Scenario: Viewer's time zone
- **WHEN** `bob`'s browser is set to `Europe/Berlin`
- **THEN** the dashboard requests `/api/v1/me/activity?tz=Europe%2FBerlin`

#### Scenario: Private parts stay private
- **WHEN** `alice` opens `/bob`, who shares his activity and has passed two Go katas with five open attempts
- **THEN** the profile shows his heatmap and streaks but not the number of katas he passed or of his open attempts, his practice time, the weekly graph, his languages or any of his attempts

#### Scenario: Streak tile
- **WHEN** `bob` was active on 3 of the last 7 days, today included
- **THEN** the streak tile is in the warm accent and its last-seven-days meter reads "Active on 3 of the last 7 days" with today marked

#### Scenario: Installation section
- **WHEN** the instance reports `installScript` `https://www.ktlg.dev/install.sh` and `bob` opens `/dashboard`
- **THEN** the last section shows `curl -fsSL https://www.ktlg.dev/install.sh | sh` and `curl -fsSL https://www.ktlg.dev/uninstall.sh | sh`, each with a copy control, and no separate login or `setup-git` step

#### Scenario: Installation without install script
- **WHEN** the instance reports `installScript` `null` and `cliInstall` `brew install katalog`
- **THEN** the last section shows `brew install katalog` and `katalog setup --instance <public URL>`

### Requirement: Theme and accessibility
The applications SHALL follow the system colour scheme by default and SHALL offer a choice of system, light or dark that is remembered in the browser when storage is available and applied before the first render. Signed in, the choice SHALL be offered in the user menu as a group of three radio menu items that marks the current choice; signed out, by one control in the top bar that names the current choice and switches from system to light, light to dark and dark to system. Each visitor SHALL see exactly one theme control. Every interactive element SHALL be reachable and operable by keyboard with a visible focus indicator, every form control SHALL have a label, and after each navigation focus SHALL move to the new page's main heading. Animations SHALL be reduced to the minimum when the system requests reduced motion. Besides the primary colour, the applications SHALL have one warm accent colour, used for starting an attempt, for the user's own open attempts and for the streak, and three difficulty tones; all text, including text in an accent colour or tone and text on a tinted surface, SHALL have a contrast ratio of at least 4.5:1 against its background in both themes, and the frontend checks SHALL verify these ratios. Colour SHALL NOT be the only carrier of a meaning: every accent, tone and technology colour accompanies text that states it.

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
- **WHEN** the current choice is system and a signed-in user picks Light in the user menu with the keyboard
- **THEN** the light theme is chosen and the next time the menu opens Light is the checked choice

#### Scenario: Theme control signed out
- **WHEN** the current choice is system and a signed-out visitor activates the theme control in the top bar
- **THEN** the light theme is chosen and the control names light as the current choice

#### Scenario: Skip link
- **WHEN** a keyboard user presses Tab on a fresh page
- **THEN** the first focused element is a link that skips to the main content

#### Scenario: Focus after navigation
- **WHEN** a user follows a link from the dashboard to `/katas`
- **THEN** focus is on the page's main heading

#### Scenario: Accent contrast
- **WHEN** the frontend checks run
- **THEN** they fail if the warm accent, its text colour or a difficulty tone falls below 4.5:1 against its background in either theme

### Requirement: Not-found page
Unknown paths, and katas, attempts, workspaces and profiles the api answers with 404, SHALL show a not-found page linking to the home page and the catalogue.

#### Scenario: Unknown path
- **WHEN** a visitor opens `/no/such/page`
- **THEN** the not-found page is shown

### Requirement: Application layout
Pages of `www` SHALL show a top bar and SHALL NOT show a side navigation. For signed-in users the top bar SHALL hold only, in this order, the instance's logo and name linking to `/dashboard`, the search box, while the tab follows the user's agent the follow pill, an inbox link and the user menu; for signed-out visitors only the logo and name linking to `/`, the search box and sign-in. The inbox link SHALL link to `/<handle>/inbox` and carry a counter bubble that is gray with 0 when nothing is unread and red with the number otherwise, the link's accessible name stating the count ("Inbox, 3 unread", "Inbox, no unread"); the count SHALL refresh on `notification.created` and `notification.read`. The user menu's button SHALL show the user's avatar and handle, and the menu SHALL offer exactly, in this order, Profile linking to `/<handle>`, Account linking to `/<handle>/settings`, for admins Admin linking to `/admin`, the follow item of the Following the agent requirement, the theme choice, and Sign out. For signed-out visitors the top bar SHALL also hold the theme control. Nothing of a side navigation SHALL be rendered: no side column, no navigation button and no drawer. Sign-up SHALL be offered on the sign-in page while sign-up is open. The sign-in, sign-up and email link pages SHALL show their form centred. On narrow viewports only the search box SHALL be collapsed, the handle beside the avatar SHALL be hidden from view but kept in the button's accessible name, and the page SHALL NOT scroll horizontally.

#### Scenario: Signed in
- **WHEN** `bob` opens `/dashboard`
- **THEN** the top bar shows the logo linking to `/dashboard`, the search box, the inbox link and his avatar menu, and the page has no side navigation and no navigation button

#### Scenario: User menu
- **WHEN** `bob`, an admin, opens the user menu
- **THEN** it offers exactly Profile linking to `/bob`, Account linking to `/bob/settings`, Admin linking to `/admin`, Follow your agent, the theme choices System, Light and Dark, and Sign out

#### Scenario: User menu without the admin role
- **WHEN** `alice`, role `user`, opens the user menu
- **THEN** it offers exactly Profile, Account, Follow your agent, the theme choices System, Light and Dark, and Sign out

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the top bar shows the logo linking to `/`, the search box, Sign in and the theme control, and nothing else

#### Scenario: Sign-up from sign-in
- **WHEN** a signed-out visitor opens `/signin` on an instance with sign-up open
- **THEN** the page links to `/signup`

#### Scenario: Phone
- **WHEN** `bob` opens `/dashboard` at a viewport 390 px wide
- **THEN** the top bar shows the logo, a Search button, the inbox link and his avatar without the handle, and the page does not scroll horizontally

#### Scenario: Count follows
- **WHEN** `alice` has 3 unread notifications and marks one read in another tab
- **THEN** her inbox link shows 2 and is named "Inbox, 2 unread" without a reload

#### Scenario: Inbox link
- **WHEN** `alice` has no unread notifications and then `bob` starts an attempt at her kata
- **THEN** the inbox link leads to `/alice/inbox`, shows a gray 0 and is named "Inbox, no unread", and without a reload shows a red 1 and is named "Inbox, 1 unread"

### Requirement: Attempts page
`/katas/attempts` SHALL list, as the My attempts tab of the Katas page, the signed-in user's attempts from `GET /api/v1/attempts` as attempt rows. The page SHALL offer query text and the filters language, tool, topic, difficulty, maximum minutes and owner as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/attempts/facets` with the page's other active filters including the query text and the chosen status. It SHALL offer a choice of all, open, needs corrections or completed attempts, and the orders last activity, started and title as one exclusive choice, also with query text, last activity by default. The query text, filters, choice and order SHALL be kept in the page URL, the defaults omitted. The list SHALL refresh on `attempt.updated`, `submission.created` and `review.posted`, keeping the query text, filters, choice, order and page. Without attempts the page SHALL say so with the empty-state illustration and link to `/katas`; with active query text, filters or choice and no attempts the page SHALL say that no attempts match.

#### Scenario: Completed filter
- **WHEN** `bob` opens `/katas/attempts?state=completed`
- **THEN** the page requests `/api/v1/attempts?state=completed&limit=10` and lists the returned attempts

#### Scenario: Needs corrections
- **WHEN** `bob` opens `/katas/attempts?state=needs_corrections&language=go`
- **THEN** the page requests `/api/v1/attempts` with `status=needs_corrections`, `language=go` and `limit=10`, and marks Needs corrections as chosen

#### Scenario: Filter starts over
- **WHEN** `bob` on `/katas/attempts?page=3` chooses the open filter
- **THEN** the address becomes `/katas/attempts?state=open` and the first page is shown

#### Scenario: Order
- **WHEN** `bob` on `/katas/attempts?q=pool` chooses the title order
- **THEN** the page navigates to `/katas/attempts?q=pool&sort=title` and requests `q=pool` and `sort=title`

#### Scenario: Suggestions from own attempts
- **WHEN** `bob` on `/katas/attempts?state=open` types `a` into the owner filter
- **THEN** the page requests `/api/v1/attempts/facets` with `field=owner`, `term=a` and `state=open`, and lists the owners of his open attempts' katas with their counts

#### Scenario: No attempts
- **WHEN** the user has no attempts
- **THEN** the page shows the empty-state illustration and links to `/katas`

#### Scenario: Nothing matches
- **WHEN** `bob` opens `/katas/attempts?topic=wasm` and none of his attempts lists `wasm`
- **THEN** the page says that no attempts match and offers to clear the filters

#### Scenario: Status changes live
- **WHEN** `bob` has `/katas/attempts?state=open` open and a review marks one of the listed attempts passed
- **THEN** the page requests `/api/v1/attempts?state=open` again and the attempt leaves the list

### Requirement: Own katas page
`/katas/mine` SHALL list, as the My katas tab of the Katas page, the signed-in user's katas including drafts and private katas from `GET /api/v1/katas` with the user as owner, as kata rows that also mark drafts and private katas and show the number of open review requests when there are any, linking to the kata's reviews tab. Each row's counts SHALL come from the listing. The page SHALL offer query text and the filters language, tool, topic, difficulty and maximum minutes as the Catalogue and search page does, except that suggestions SHALL be requested from `GET /api/v1/katas/facets` with the user as owner and the page's other active filters including the query text. It SHALL offer the orders newest, title, popular and stars as one exclusive choice, also with query text, newest by default. The query text, filters and order SHALL be kept in the page URL, the default order omitted. The list SHALL refresh on `kata.version.published`, and on `attempt.updated`, `submission.created`, `review.posted`, `review.requested` and `review.request.withdrawn` at a listed kata, keeping the page shown. Without katas the page SHALL say so with the empty-state illustration and show the command that creates one; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them.

#### Scenario: Draft listed
- **WHEN** `alice` owns the published kata `go-worker-pool` and the draft `rust-lifetimes`
- **THEN** `/katas/mine` lists both, marks `rust-lifetimes` as a draft and links each to its kata page

#### Scenario: Private kata marked
- **WHEN** `alice` made `go-worker-pool` private
- **THEN** its row on `/katas/mine` is marked private and still shows its version line and counts

#### Scenario: Open review requests
- **WHEN** `alice/go-worker-pool` has three open review requests
- **THEN** its row shows "3 review requests" linking to `/katas/alice/go-worker-pool/reviews`

#### Scenario: Draft published live
- **WHEN** `alice` has `/katas/mine` open and pushes the tag `v1.0.0` of `rust-lifetimes`
- **THEN** `rust-lifetimes` is shown as published with version `v1.0.0` without a reload

#### Scenario: First page
- **WHEN** `alice` owns 12 katas and opens `/katas/mine`
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `offset=0` and `limit=10`, lists 10 katas and shows "Showing 1–10 of 12" with the pages 1 and 2

#### Scenario: Linked filters
- **WHEN** `alice` opens `/katas/mine?q=pool&language=go&sort=title`
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `q=pool`, `language=go` and `sort=title`, shows the search box with `pool`, the Language chip `go` and the title order chosen

#### Scenario: Own suggestions
- **WHEN** `alice` on `/katas/mine?q=pool` types `r` into the language filter
- **THEN** the page requests `/api/v1/katas/facets` with `field=language`, `term=r`, `owner=alice` and `q=pool`, and lists the values with their counts

#### Scenario: Order with text
- **WHEN** `alice` on `/katas/mine?q=pool` chooses the stars order
- **THEN** the page navigates to `/katas/mine?q=pool&sort=stars`

#### Scenario: Nothing matches
- **WHEN** `alice` opens `/katas/mine?language=cobol` and none of her katas lists `cobol`
- **THEN** the page says that no katas match and offers to clear the filters, which navigates to `/katas/mine`

#### Scenario: No katas yet
- **WHEN** `carol` owns no katas and opens `/katas/mine`
- **THEN** the list shows the empty-state illustration above "You have no katas yet." and the page shows `katalog kata init my-kata`

### Requirement: Component demo page
`www` SHALL serve at `/_kit` a page that shows every shared interface component in each of its states, and every illustration in both themes with the contrast ratios of its line, without calling the api, and SHALL NOT link to it from its navigation.

#### Scenario: Demo page
- **WHEN** a visitor opens `/_kit`
- **THEN** the page shows the shared components and makes no api request beyond those of the application shell

#### Scenario: Illustrations shown
- **WHEN** a visitor opens `/_kit`
- **THEN** each illustration is shown in a light and a dark panel, with the line's contrast ratio on each backdrop of each theme

### Requirement: Device approval page
`/device` SHALL be a signed-in page where the user enters a user code, or arrives with it in the `user_code` query parameter and has it looked up immediately, and then sees the code prominently with the request to compare it with the terminal, the client, the signed-in handle, the scope descriptions, the resource and when the request was made, a warning to approve only a request they just started themselves, and, as the last row of its card, Deny as a secondary button on the left and Approve as the primary button on the right, as on the consent page. It SHALL show the outcome of the decision and remove the code from the address, SHALL present expired, already decided, unknown and rate-limited codes with their own messages, and SHALL NOT offer the decision when it is displayed inside a frame.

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
The shared autocomplete control SHALL follow the WAI-ARIA combobox pattern with a list popup: focus SHALL stay in its text input, and the active suggestion SHALL be conveyed with `aria-activedescendant`. Suggestions SHALL be requested after typing pauses, answers to superseded requests SHALL be discarded, and the popup SHALL state when suggestions are loading, absent or unavailable. Each suggestion SHALL show the part matching the typed text highlighted and, when known, its count. Suggestions that belong to a group SHALL be shown under the group's label, which SHALL be conveyed to assistive technology as the group's name and SHALL NOT be selectable; the arrow keys SHALL move across groups. The control's value SHALL change only when the user commits: choosing a suggestion, Enter, Tab on an active suggestion, leaving the input with edited text, or removing the value. Text the field does not accept SHALL NOT be committed and SHALL be replaced by the previous value. The control SHALL show a visible label and, while it holds a value, a control that removes it, and SHALL be usable with touch input.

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

#### Scenario: Groups
- **WHEN** the last suggestion of the group Katas is active and the user presses ArrowDown
- **THEN** the first suggestion of the group People becomes active, and the group labels are never active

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
The web app SHALL recognise languages and tools through one registry that maps each recognised value and its aliases, compared case-insensitively, to a display name and a logo or generic glyph. Wherever it shows a kata's languages or tools, it SHALL show each value with its icon and display name; an unrecognised value SHALL be shown with a neutral fallback glyph and the value as written. Lists of katas and of attempts SHALL lead each row with a tile of the kata's first language, else its first tool, else the generic kata glyph. Each recognised technology with a brand colour SHALL have, per theme, a tint and an ink derived from that colour, where the ink and the theme's text and muted text reach 4.5:1 on the tint and the ink reaches 4.5:1 on the surface; a tile SHALL show the logo or glyph, or a two-letter monogram for an unrecognised value, on the tint, and technologies without a brand colour SHALL use the neutral colours. A tint is a background a logo can appear on. The language and tool filters of the catalogue SHALL show the icon with each suggestion and with a chosen value. Recognition SHALL affect display only: filter values, api requests and URLs SHALL carry the values unchanged. A logo SHALL be drawn in its brand colour only when that colour has a contrast ratio of at least 3:1 against every background a logo can appear on in the current theme, and otherwise in the surrounding text colour. An icon shown next to its name SHALL be hidden from assistive technology; an icon shown alone SHALL carry the name as its accessible name and tooltip. Logos SHALL be shown unmodified apart from their single fill colour; vendored multi-colour artwork SHALL be shown in its own colours and is exempt from the contrast rule. Only artwork whose licence permits use with attribution in any context SHALL be shipped. `www` SHALL serve at `/legal/logos`, linked from every page's footer, a page crediting each shipped logo and each vendored artwork with its owner, licence and source and stating that the marks belong to their owners.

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

#### Scenario: Tinted tile
- **WHEN** the catalogue lists a Go kata in the light theme
- **THEN** its row leads with the Go gopher on a pale Go tint, and in the dark theme on a deep Go tint

#### Scenario: Unrecognised tile
- **WHEN** a listed kata's first language is `cargo`
- **THEN** its tile shows "Ca" in the neutral colours

### Requirement: Catalogue paging and order
`/katas` SHALL page its results as the List paging requirement defines, offering no page beyond the reach of the search's offset, and SHALL say on its last reachable page when further results exist that cannot be reached. The browse order SHALL be kept in the page URL, so that reloading or returning to the page shows the same order and page; changing the order SHALL show the first page. Without query text the page SHALL offer the orders newest, title, popular and stars as one exclusive choice; with query text it SHALL offer no order choice and SHALL request relevance order. Facet suggestions SHALL NOT depend on the order, the page or the page size.

#### Scenario: First page
- **WHEN** a visitor opens `/katas?language=go` and 61 katas list `go`
- **THEN** the page requests `/api/v1/search/katas` with `language=go` and `limit=10`, lists 10 katas and shows "Showing 1–10 of 61" with the pages 1 to 7, page 1 current

#### Scenario: Next page
- **WHEN** the visitor activates "Next page" on that page
- **THEN** the page requests `offset=10&limit=10`, lists katas 11 to 20 and its URL becomes `/katas?language=go&page=2`

#### Scenario: Returning to the page
- **WHEN** a visitor opens `/katas?language=go&page=3&size=20`
- **THEN** the page requests `offset=40&limit=20` and lists katas 41 to 60

#### Scenario: Order without text
- **WHEN** a visitor on `/katas` chooses the title order
- **THEN** the page navigates to `/katas?sort=title` and requests `sort=title`

#### Scenario: Most starred
- **WHEN** a visitor on `/katas` chooses the stars order
- **THEN** the page navigates to `/katas?sort=stars`, requests `sort=stars` and shows each result's number of stars

#### Scenario: No order with text
- **WHEN** a visitor opens `/katas?q=channels&sort=title`
- **THEN** no order choice is shown and the search request carries `q=channels` without `sort`

#### Scenario: Filter change starts over
- **WHEN** a visitor on `/katas?language=go&page=6` adds the topic `concurrency`
- **THEN** the page navigates to `/katas?language=go&topic=concurrency` and shows the first page

#### Scenario: Results beyond reach
- **WHEN** a search has a `total` of 1234 and the page size is 10
- **THEN** the last page offered is 51, at offset 500, and that page asks the visitor to narrow the search

#### Scenario: Suggestions ignore paging
- **WHEN** a visitor on `/katas?sort=popular&page=4` types `g` into the language filter
- **THEN** the facet request carries neither `sort`, `page`, `size` nor `offset`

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

### Requirement: Kata files
The kata page SHALL offer the Files tab, a versioned tab, as a link. `/katas/<owner>/<name>/files` and `/katas/<owner>/<name>/files/<path>` SHALL show, for signed-in users, the repository's files at the ref named by the parameter `version` (a version or `main`, defaulting as the api does) beside the selected file; the version control SHALL offer `main` in addition to the published versions. The files SHALL be shown as a tree of folders and files with sizes, collapsed except for the folders on the way to the selected file, operable by keyboard as a tree. Without a path the page SHALL select `README.md` when present. A text file SHALL be shown in full with line numbers, highlighting and the controls of a code block, its language derived from its name; a Markdown file SHALL be rendered, with a control switching to its source; a binary or too large file SHALL be shown by name and size with a note and the clone command. Selecting a file SHALL change the address so that it can be linked. The tree and the file SHALL share the content column beside the sidebar at a fixed height, and the tree SHALL collapse behind a control when that column is too narrow for both. Signed-out visitors SHALL be offered sign-in in place of the files. The tree and the file SHALL refresh on `kata.version.published` and, at `main`, on `kata.updated`.

#### Scenario: Browse to a file
- **WHEN** a signed-in user opens the Files tab of `alice/go-worker-pool` and selects `pool.go`
- **THEN** the address is `/katas/alice/go-worker-pool/files/pool.go?version=v1.1.0` and `pool.go` is shown highlighted as Go with line numbers

#### Scenario: Linked file in a folder
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool/files/internal/queue/queue.go`
- **THEN** the folders `internal` and `internal/queue` are expanded and `queue.go` is selected and shown

#### Scenario: Markdown file
- **WHEN** the selected file is `TEACHER.md`
- **THEN** it is shown rendered, and the source control shows its Markdown text

#### Scenario: Binary file
- **WHEN** the selected file is `docs/diagram.png`
- **THEN** the page shows its name and size, says it cannot be shown and offers the clone command

#### Scenario: Work in progress
- **WHEN** `alice` selects `main` in the version control on the Files tab
- **THEN** the tree and the file are shown as on `main`

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool/files`
- **THEN** the page offers sign-in and requests no tree

#### Scenario: Agent pushes to the draft
- **WHEN** `alice` has the Files tab of her draft open and her agent pushes a new file to `main`
- **THEN** the new file appears in the tree without a reload

#### Scenario: Narrow content column
- **WHEN** the Files tab is shown at a viewport 1024 px wide with the sidebar beside it
- **THEN** the file uses the content column's width and the tree is reached through a control that states whether it is expanded

### Requirement: Kata short link
The kata page SHALL show the kata's short URL in the About card of its sidebar with a control that copies it, for drafts and published katas alike.

#### Scenario: Copy the short link
- **WHEN** a visitor opens `/katas/alice/go-worker-pool`, whose short URL is `https://www.katalog.acmealias.org/k/7m3q9xk2`, and activates the copy control
- **THEN** the clipboard holds `https://www.katalog.acmealias.org/k/7m3q9xk2` and the control confirms the copy

#### Scenario: Files tab
- **WHEN** a signed-in user has the Files tab of the kata open
- **THEN** the About card still shows the short URL

### Requirement: Renamed kata addresses in the web app
When the kata page receives the kata under another owner segment or name than its address, it SHALL replace its address with the kata's current path, keeping the tab, the file path and the query, without adding a history entry.

#### Scenario: Old link
- **WHEN** a visitor opens `/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0` after the kata was renamed to `go-bounded-workers`
- **THEN** the page shows the kata and its address is `/katas/alice/go-bounded-workers/files/pool.go?version=v1.0.0`

### Requirement: Private katas in the web app
The kata page and `/katas/mine` SHALL mark a private kata as private. The attempt page of an attempt whose kata is not available to the user SHALL show the kata's owner, name and title without a link and say that the kata is private.

#### Scenario: Own katas page
- **WHEN** `alice` opens `/katas/mine` while `go-worker-pool` is private
- **THEN** the kata is listed and marked as private

#### Scenario: Learner's attempt page
- **WHEN** `bob` opens his attempt `go-worker-pool-1` after `alice` made the kata private
- **THEN** the page names `alice/go-worker-pool` and its title without a link, says the kata is private, and still shows his objectives, submissions and reviews

### Requirement: Kata page layout
The kata page SHALL show below its header one row of tabs and a sidebar of cards, for drafts and published katas alike. The header, the tab row and the tab's content SHALL have the width of the application's regular content column. The header and the tab row SHALL form the page header band, tinted in the kata's lead technology (first language, else first tool), with that technology's tile, a strip in its colour, and the current tab underlined in its ink; a kata without a recognised lead technology SHALL get the neutral band. The breadcrumb SHALL read `Katas` linking to `/katas`, then the kata's name linking to its Overview tab, then the current tab's name; the line under the title SHALL begin with `by` and the owner's handle with `@`, linking to the owner's profile, followed, when a version is selected, by the version, its publication date and its commit. The control starting an attempt SHALL use the warm accent. Where the viewport leaves room for that column and the sidebar beside it, the sidebar SHALL stand to the right of the column, top-aligned with the tab's content; otherwise it SHALL follow the tab's content, its cards in the same order. The column SHALL NOT be narrowed to make room for the sidebar. Each tab SHALL be a link with its own address and SHALL be either versioned, showing content of the version selected in the header, or not versioned. The header SHALL keep the same controls on every tab: the version control SHALL stay in place and SHALL be disabled, with a text saying the tab covers every version, on a tab that is not versioned; the control starting an attempt SHALL stay enabled. The sidebar SHALL be the same on every tab and SHALL show the latest version's data whatever version is selected.

#### Scenario: Tabs of a published kata
- **WHEN** signed-in `bob` opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the tabs Overview, Files and Reviews in one row, with Overview current, and the sidebar

#### Scenario: Wide viewport
- **WHEN** a signed-in user opens the Files tab of `/katas/alice/go-worker-pool` at a viewport 1920 px wide
- **THEN** the tab's content is as wide as the tab row, which has the width of the regular content column, and the Stats and About cards stand to the right of the tab row's end, their top level with the tab's content

#### Scenario: Laptop viewport
- **WHEN** a signed-in user opens the kata page at a viewport 1440 px wide, too narrow for the content column and the sidebar side by side
- **THEN** the tab's content is as wide as the tab row and the sidebar follows it

#### Scenario: Header unchanged between tabs
- **WHEN** a signed-in user switches from Overview to Files
- **THEN** the version control and "Start attempt" keep their place and stay enabled

#### Scenario: Sidebar of a draft
- **WHEN** `alice` opens her draft `alice/rust-lifetimes`, which has no attempts
- **THEN** the sidebar shows the Stats card with zero attempts and the About card with `@alice` and the short URL

#### Scenario: Phone width
- **WHEN** a visitor opens the kata page at a viewport 390 px wide
- **THEN** the tab's content comes first, followed by the Stats card and then the About card, and the page does not scroll horizontally

#### Scenario: Tinted header
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`, whose first language is `go`
- **THEN** the header band is tinted in Go's tint with the Go tile, Overview is underlined in Go's ink and "Start attempt" is in the warm accent

#### Scenario: Breadcrumb and author
- **WHEN** a visitor opens `/katas/smoke/python-lemonade-stand`, whose `v1.0.0` was published 2026-11-28 at commit `152b67b`
- **THEN** the breadcrumb reads `Katas / python-lemonade-stand / Overview` with `Katas` linking to `/katas` and `python-lemonade-stand` to `/katas/smoke/python-lemonade-stand`, and the line under the title reads `by @smoke · v1.0.0 · published 2026-11-28 · commit 152b67b` with `@smoke` linking to `/smoke`

#### Scenario: Breadcrumb of another tab
- **WHEN** a visitor opens `/katas/smoke/python-lemonade-stand/files/main.py`
- **THEN** the breadcrumb reads `Katas / python-lemonade-stand / Files`

### Requirement: Kata sidebar
The kata page's sidebar SHALL hold a Stats card followed by an About card. The Stats card SHALL show the number of attempts started and passed from the kata's stats and, from 5 attempts started on, the pass rate as a whole percentage. The About card SHALL show the owner, the author names (linked when they have a URL), the licence, the languages and tools with their technology icons, the topics, the difficulty, the estimated minutes, the short URL with a copy control and, when the kata's metadata has `checked` `true`, a neutral mark saying that the instance's automated kata check reviewed the latest version, and SHALL NOT show the clone command or any kata check outcome, finding or recommendation. These SHALL be shown to signed-out visitors too and SHALL NOT also be shown as badges in the header; the draft and private markers SHALL stay in the header.

#### Scenario: Stats with a pass rate
- **WHEN** the kata's stats have `attemptsStarted` 47 and `attemptsPassed` 19
- **THEN** the Stats card shows "47 attempts", "19 passed" and "40 % pass rate"

#### Scenario: No pass rate for few attempts
- **WHEN** the kata's stats have `attemptsStarted` 1 and `attemptsPassed` 1
- **THEN** the Stats card shows "1 attempt" and "1 passed" and no pass rate

#### Scenario: About card
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`, a Go kata with topic `concurrency`, difficulty `intermediate`, ~45 min and licence MIT
- **THEN** the About card shows `@alice`, MIT, Go with its icon, `#concurrency`, intermediate, ~45 min and the short URL, no clone command, and the header shows none of these badges

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the sidebar shows the Stats card and the About card

#### Scenario: Checked mark
- **WHEN** the kata's metadata has `checked` `true`
- **THEN** the About card shows the checked mark and no outcome or findings

### Requirement: Kata star control
The Stats card of the kata page SHALL show the kata's number of stars and, to signed-in users, a toggle that stars or unstars the kata, states whether it is pressed, and updates the count from the api's answer. A failed request SHALL leave the toggle and the count as they were and show the error. Signed-out visitors SHALL see the count and a control offering sign-in. The count SHALL refresh with the kata.

#### Scenario: Star from the page
- **WHEN** signed-in `bob` activates "Star" on `/katas/alice/go-worker-pool` showing 12 stars
- **THEN** the api receives `PUT /api/v1/katas/alice/go-worker-pool/star`, the toggle is pressed and the card shows 13

#### Scenario: Unstar
- **WHEN** `bob` activates the pressed toggle
- **THEN** the api receives `DELETE` on the star and the toggle is no longer pressed

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens the kata page
- **THEN** the Stats card shows the number of stars and offers sign-in instead of the toggle

### Requirement: Kata reviews tab
The kata page SHALL offer a Reviews tab, not versioned, at `/katas/<owner>/<name>/reviews`, labelled with the number of open review requests when there are any. The tab SHALL be offered on every published kata and, to users who may write the kata, on a draft. For signed-in users it SHALL list the open requests, newest first, each with the learner, the attempt, the submission number, the message and its age, followed by the answered requests, each linking to its attempt page, with a control loading more, and an empty state when there are no requests. Signed-out visitors SHALL be offered sign-in in place of the list. The Stats card SHALL show the number of open review requests linking to the tab. The tab and the count SHALL refresh on `review.requested`, `review.request.withdrawn` and `review.posted` for the kata.

#### Scenario: Reviews tab
- **WHEN** `alice` opens `/katas/alice/go-worker-pool/reviews` with three open requests
- **THEN** the tab reads "Reviews (3)", lists the three requests newest first and links each to its attempt page

#### Scenario: Empty for the writer
- **WHEN** `alice` opens the Reviews tab of her draft `alice/rust-lifetimes`
- **THEN** the tab reads "Reviews" and the page says that there are no review requests yet

#### Scenario: Version control disabled
- **WHEN** a signed-in user switches from Overview with `v1.0.0` selected to the Reviews tab
- **THEN** the version control shows `v1.0.0`, is disabled and says that reviews cover every version, and "Start attempt" stays enabled

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool/reviews`
- **THEN** the page offers sign-in and requests no review requests

### Requirement: Review requests on the attempt page
On the attempt page, the learner SHALL be offered, on the latest submission when it has no open request and no `human` review and the kata has another writer, a control that requests a human review with an optional message and says that the request and its message are visible to signed-in users. Each submission with a review request SHALL show its state, its message and its age, and for the learner an open request SHALL offer withdrawing it after confirmation. A user who may write the kata SHALL see an open request above that submission's human review form. The page SHALL refresh on `review.requested` and `review.request.withdrawn` for its attempt, keeping entered input.

#### Scenario: Request from the page
- **WHEN** `bob` opens his attempt, enters "Is my cancellation handling idiomatic?" and requests a human review of `submission/2`
- **THEN** the api receives `POST /api/v1/submissions/<id>/review-requests` with that message and the submission shows "Review requested"

#### Scenario: Withdraw
- **WHEN** `bob` withdraws the open request and confirms
- **THEN** the api receives `DELETE /api/v1/review-requests/<id>` and the submission shows the request as withdrawn and offers requesting again

#### Scenario: Author sees the request
- **WHEN** `alice` opens `bob`'s attempt with an open request on `submission/2`
- **THEN** the request's message is shown above the human review form of `submission/2`

#### Scenario: Answered live
- **WHEN** `bob` has his attempt open and `alice` posts a human review on the requested submission
- **THEN** the page shows the review and the request as answered without a reload

### Requirement: Katas page
`/katas`, `/katas/mine` and `/katas/attempts` SHALL be the tabs All, My katas and My attempts of one page headed "Katas". `/attempts` SHALL redirect to `/katas/attempts` keeping its query parameters. Signed-in users SHALL see the tabs as one row of links with the current tab marked; signed-out visitors SHALL see `/katas` without tabs. Switching tabs SHALL keep the heading and the tabs in place. Each tab's link SHALL lead to the tab's address with the query parameters, except `page`, that the tab last had while the page stayed loaded; no tab SHALL take over another tab's query parameters. Every tab SHALL page its entries as the List paging requirement defines, requesting them with an explicit `limit`. Every tab SHALL refresh the entries it shows as the Live updates requirement defines, keeping the page shown; the All tab SHALL refresh on `kata.version.published`, `attempt.updated` and `review.posted` that concern a shown kata.

#### Scenario: Tabs
- **WHEN** `bob` opens `/katas/mine`
- **THEN** the page is headed "Katas", shows the links All to `/katas`, My katas to `/katas/mine` and My attempts to `/katas/attempts` in one row, and marks My katas as current

#### Scenario: Switching tabs
- **WHEN** `bob` on `/katas` activates the My attempts tab
- **THEN** the address becomes `/katas/attempts` and the heading and tabs stay in place while the list changes

#### Scenario: Each tab keeps its query
- **WHEN** `bob` on `/katas/attempts?state=needs_corrections&language=go&page=2` activates All, then My attempts
- **THEN** the address becomes `/katas`, then `/katas/attempts?state=needs_corrections&language=go`

#### Scenario: No query taken over
- **WHEN** `bob` on `/katas?language=go` activates My katas for the first time since loading the page
- **THEN** the address becomes `/katas/mine`

#### Scenario: Old attempts address
- **WHEN** `bob` opens `/attempts?state=open`
- **THEN** the address becomes `/katas/attempts?state=open` and his open attempts are listed

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** the catalogue is shown without tabs

#### Scenario: Ten at a time
- **WHEN** `bob` has 23 attempts and opens `/katas/attempts`
- **THEN** the page requests `/api/v1/attempts` with `limit=10`, lists 10 attempts and shows "Showing 1–10 of 23" with the pages 1, 2 and 3

#### Scenario: Next page
- **WHEN** `bob` activates "Next page" on that page
- **THEN** the page requests `offset=10&limit=10`, lists attempts 11 to 20 and its address becomes `/katas/attempts?page=2`

#### Scenario: Restored page
- **WHEN** `bob` opens `/katas/attempts?page=2`
- **THEN** the page lists attempts 11 to 20 with page 2 current

#### Scenario: Live on a later page
- **WHEN** `bob` has `/katas/attempts?page=2` open and his agent submits the 15th attempt
- **THEN** the page still lists attempts 11 to 20 and shows the attempt's new state without a reload

#### Scenario: Catalogue refresh for a shown kata
- **WHEN** `alice` has `/katas` open showing her kata `go-worker-pool` and `bob` starts an attempt at it
- **THEN** the kata's row shows one more attempt started without a reload

### Requirement: Kata rows
Every list of katas in `www` SHALL show each kata as one row holding: the title, or the name when the title is empty, linking to the kata page; the owner's avatar and `@handle`, linking to the owner's profile except for platform katas, and omitted on a list of one owner's katas shown under that owner's name; the latest version and how long ago it was published, or a draft marker; the summary, clamped to two lines; and, each when present, the languages and tools with their technology icons, the topics, the difficulty and the estimated minutes; and, for published katas, the number of stars and of attempts started and passed. Every list of attempts in `www` SHALL show each attempt as one row holding the same parts of its kata as of the attempted version, except the version line and the counts, linking to the attempt page, together with the attempt's version, status, progress and last activity. Each row SHALL carry a strip in its lead technology's colour, neutral without one. Wherever a kata's difficulty is shown in `www`, it SHALL be shown as a badge in the level's tone with a three-dot meter filling one dot per level, a value outside the known levels as written and neutral. An attempt row of an attempt that is not passed SHALL be marked in the warm accent, its progress included. A row SHALL take everything it shows from the list's answer, without a request per row. A count shown with a symbol SHALL have a text alternative naming it. On narrow viewports a row SHALL wrap its parts onto further lines and the page SHALL NOT scroll horizontally.

#### Scenario: Catalogue row
- **WHEN** the catalogue lists `alice/go-worker-pool` titled `Worker pool with channels`, version `v1.2.0` published three days ago, language `go`, topic `concurrency`, difficulty `intermediate`, 45 minutes, 12 stars, 47 attempts started and 19 passed
- **THEN** its row shows the title linking to `/katas/alice/go-worker-pool`, `@alice` with her avatar linking to `/alice`, "v1.2.0 · published 3 days ago", the summary, Go with its icon, `#concurrency`, Intermediate as a toned badge with two of three dots, 45 min, and 12 stars, 47 started and 19 passed

#### Scenario: Untitled kata
- **WHEN** a listed kata has the name `rust-lifetimes` and an empty title
- **THEN** its row is titled `rust-lifetimes`

#### Scenario: Platform kata
- **WHEN** the catalogue lists `katalog/go-worker-pool`
- **THEN** its row shows `@katalog` without a link

#### Scenario: Attempt row
- **WHEN** `bob` lists his open attempt at `v1.1.0` of `alice/go-worker-pool` with 2 of 5 objectives met
- **THEN** its row shows the kata's title, `@alice`, summary, Go, `#concurrency` and intermediate, links to the attempt page, and shows `v1.1.0`, its status, a progress of 2 of 5 and its last activity

#### Scenario: Profile list
- **WHEN** a visitor opens `/alice`
- **THEN** her katas are listed as kata rows without the owner

#### Scenario: No request per row
- **WHEN** `alice` opens `/katas/mine` listing 10 published katas
- **THEN** the page makes no request to `/api/v1/katas/{owner}/{name}/attempts` and shows each kata's counts

#### Scenario: Phone width
- **WHEN** `bob` opens `/katas` at a viewport 390 px wide
- **THEN** each row shows its title, owner, version line, summary, badges and counts on successive lines and the page does not scroll horizontally

#### Scenario: Open attempt row
- **WHEN** `bob` lists his attempts, one in progress and one passed
- **THEN** the attempt in progress is marked in the warm accent with its progress bar in it, and the passed one is not

### Requirement: Top bar search
Every page of `www` SHALL show in its top bar a search box, labelled as a search for katas and people, that is an autocomplete control requesting `GET /api/v1/search` with the typed text and showing the answer as the groups Katas and People, followed by one entry that searches all katas for the text. A kata entry SHALL show the kata's title and owner with its technology icon and open the kata page; a person entry SHALL show the avatar, handle and display name and open the profile; the last entry and Enter without an active entry SHALL open `/katas?q=<text>`, and Enter in the empty box SHALL open `/katas`. After opening a destination the box SHALL be emptied. Pressing `/` while focus is not in a text field SHALL focus the box. On narrow viewports the box SHALL be collapsed to a button named Search that states whether it is expanded and opens the box across the top bar with focus in it; Escape on the empty box SHALL collapse it and return focus to the button.

#### Scenario: Grouped suggestions
- **WHEN** a visitor types `chan` into the search box
- **THEN** the page requests `/api/v1/search?q=chan` and shows Katas with `Worker pool with channels` by `@alice`, People with `@chandra` `Chandra Rao`, and "Search all katas for “chan”"

#### Scenario: Open a kata
- **WHEN** the visitor chooses `Worker pool with channels`
- **THEN** the browser shows `/katas/alice/go-worker-pool` and the search box is empty

#### Scenario: Open a profile
- **WHEN** the visitor chooses `@chandra`
- **THEN** the browser shows `/chandra`

#### Scenario: Enter searches all katas
- **WHEN** the visitor types `worker pool` and presses Enter without choosing an entry
- **THEN** the browser shows `/katas?q=worker%20pool`

#### Scenario: Enter on an empty box
- **WHEN** the search box is focused and empty and the visitor presses Enter
- **THEN** the browser shows `/katas`

#### Scenario: Slash shortcut
- **WHEN** focus is on a link of the page and the user presses `/`
- **THEN** the search box has focus and no `/` is typed into it

#### Scenario: Slash in a text field
- **WHEN** focus is in the tagline field and the user types `/`
- **THEN** the `/` is typed into the field and the search box does not take focus

#### Scenario: Phone
- **WHEN** a visitor at a viewport 390 px wide activates the Search button
- **THEN** the search box opens across the top bar with focus in it and the button reports itself as expanded

### Requirement: Profile page
`/<handle>` SHALL show the profile the api returns for that handle as one page with a header and a row of link tabs forming the page header band, the header kept in place when switching tabs. Every tab and every page below a tab SHALL carry the breadcrumb the Breadcrumbs of personal pages requirement defines. The header SHALL show the avatar, the display name, the handle and, below them, a line with the tagline as plain text, never interpreted as Markdown or HTML, followed by `|` and `Joined` with the join date as abbreviated month and year; without a tagline the line SHALL show only `Joined` and the date. Everyone who may see the profile SHALL be offered the tabs Overview at `/<handle>` and Katas at `/<handle>/katas`. Overview SHALL show the profile's stats, its owner's three newest katas the api lists, and a link to the Katas tab, and on the user's own profile the questionnaires the Questionnaire lists requirement places there. Katas SHALL list, inside a section card, the katas the api lists for that owner as kata rows without the owner, marking drafts and private katas, paged as the List paging requirement defines. It SHALL offer the query text, filters and orders of the Own katas page, with suggestions requested from `GET /api/v1/katas/facets` with that owner and the tab's other active filters including the query text, kept in the tab's address with the default order omitted; with active query text or filters and no katas it SHALL say that no katas match and offer to clear them. A handle the api does not return, or that is not a valid handle, and any address below `/<handle>` that is not one of its tabs, SHALL show the not-found page. A handle written with other letter case than the profile's handle SHALL be replaced in the address by the profile's handle without a history entry. Fixed application paths SHALL take precedence over handles.

#### Scenario: Visible profile
- **WHEN** a visitor opens `/alice` and the api returns her profile
- **THEN** the page shows her avatar, display name, handle and tagline line, the tabs Overview and Katas with Overview current, her stats and her three newest katas

#### Scenario: Tagline and join date
- **WHEN** the api returns tagline `I like trains` and join date 2019-12-03 for `/alice`
- **THEN** the line under her name reads `I like trains | Joined Dec 2019`

#### Scenario: No tagline
- **WHEN** the api returns an empty tagline for `/bob`
- **THEN** the line under his name reads `Joined` and the month and year only, without `|`

#### Scenario: Markup in tagline
- **WHEN** the tagline is `<b>hi</b> **x**`
- **THEN** the page shows that text literally

#### Scenario: Stats
- **WHEN** the api returns `alice`'s profile with stats `katas` 3, `stars` 41 and `attemptsStarted` 120
- **THEN** the Overview shows 3 katas, 41 stars and 120 attempts

#### Scenario: Katas tab
- **WHEN** a visitor opens `/alice/katas` and `alice` has 12 published katas
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `offset=0` and `limit=10`, lists 10 kata rows without the owner inside a section card with "Showing 1–10 of 12" and the pages 1 and 2, and activating page 2 changes the address to `/alice/katas?page=2`

#### Scenario: Filtered Katas tab
- **WHEN** `bob` opens `/alice/katas?q=pool&language=go&sort=title` and types `r` into the language filter
- **THEN** the page requests `/api/v1/katas` with `owner=alice`, `q=pool`, `language=go` and `sort=title`, shows the search box with `pool`, the Language chip `go` and the title order chosen, and requests `/api/v1/katas/facets` with `field=language`, `term=r`, `owner=alice` and `q=pool`

#### Scenario: Own drafts filtered
- **WHEN** `alice` owns the draft `rust-lifetimes` and opens `/alice/katas?q=lifetimes`
- **THEN** `rust-lifetimes` is listed and marked as a draft

#### Scenario: No katas match on the profile
- **WHEN** a visitor opens `/alice/katas?language=cobol` and none of her katas lists `cobol`
- **THEN** the tab says that no katas match and offers to clear the filters, which navigates to `/alice/katas`

#### Scenario: Another user's profile
- **WHEN** `bob` opens `/alice`
- **THEN** only the tabs Overview and Katas are shown

#### Scenario: Letter case
- **WHEN** a visitor opens `/Alice/katas`
- **THEN** the address becomes `/alice/katas`

#### Scenario: Hidden profile
- **WHEN** the api answers 404 for `/carol`
- **THEN** the not-found page is shown, also for `/carol/katas`

#### Scenario: Unknown tab
- **WHEN** a visitor opens `/alice/stars`
- **THEN** the not-found page is shown

#### Scenario: Fixed path
- **WHEN** a visitor opens `/katas`
- **THEN** the catalogue is shown, not a profile

#### Scenario: Profile breadcrumb
- **WHEN** `bob` opens `/alice/katas`, and then `/bob`
- **THEN** the breadcrumb reads `@alice / Katas`, and then `@bob / Overview`, with `@alice` and `@bob` linking to their profiles

### Requirement: Profile settings
`/<handle>/settings` SHALL be, as the Settings tab of the own profile, a second row of tabs Profile, Security, Tokens, Applications and Notifications, in this order, using the profile's tab component and drawn smaller than the profile's tab row, each tab at `/<handle>/settings/<tab>` with `<tab>` one of `profile`, `security`, `tokens`, `applications` and `notifications` and showing only its section. `/<handle>/settings` SHALL redirect to `/<handle>/settings/profile`, and, opened with one of the anchors `#profile`, `#security`, `#tokens`, `#applications`, `#notifications` or `#administration`, to the tab of that name without the anchor; any other address below `/<handle>/settings` SHALL redirect to `/<handle>/settings/profile`. Redirects SHALL keep the query parameters and add no history entry. The settings SHALL have no heading of their own: the profile's heading is the page's first-level heading, and the shown section carries its section heading. Each section SHALL save on its own. In these sections signed-in users SHALL be able to change their handle, display name, tagline and profile visibility, including returning to the instance default whose current value is shown, and switch the sharing of their activity on their profile; change or set their password; link and unlink OIDC identities; create, list and delete personal access tokens; and list and disconnect connected applications. The tagline field SHALL state its 80-character limit, and a cleared field SHALL send an empty tagline. The activity switch SHALL be labelled "Show my activity on my profile" and SHALL state that it shares days and counts but no kata names. After a handle change the address SHALL become `/<new handle>/settings/profile` without a history entry. A created token's value SHALL be shown once with a copy control and SHALL NOT be kept after leaving the tab. Unlinking, deleting a token and disconnecting an application SHALL ask for confirmation.

#### Scenario: Tabs
- **WHEN** `bob` opens `/bob/settings`
- **THEN** the address becomes `/bob/settings/profile`, below the profile's tab row a smaller row of tabs Profile, Security, Tokens, Applications and Notifications is shown with Profile current, only the Profile section is shown, and no heading "Settings" is shown

#### Scenario: Old anchor
- **WHEN** `bob` opens `/bob/settings#tokens`
- **THEN** the address becomes `/bob/settings/tokens` and only the Tokens section is shown

#### Scenario: Unknown tab
- **WHEN** `bob` opens `/bob/settings/colours`
- **THEN** the address becomes `/bob/settings/profile`

#### Scenario: Visibility back to default
- **WHEN** a user selects the instance default visibility and saves
- **THEN** the api receives `profileVisibility` `null`

#### Scenario: Set and clear tagline
- **WHEN** a user types `I like trains` into the tagline field and saves, then empties it and saves
- **THEN** the api receives tagline `I like trains`, then an empty tagline

#### Scenario: Hide activity
- **WHEN** `bob`, whose account has `showActivity` `true`, turns off "Show my activity on my profile" and saves
- **THEN** the api receives `showActivity` `false`, and the switch is off when the page is opened again

#### Scenario: Handle changed
- **WHEN** `bob` changes his handle to `bobby` and saves
- **THEN** the address becomes `/bobby/settings/profile`

#### Scenario: Token shown once
- **WHEN** a user creates a token named `laptop git` with scope `git:write`
- **THEN** the page shows the `katalog_pat_` value once, and after switching to another tab and back the list shows the token without its value

#### Scenario: Link a provider
- **WHEN** `bob`, without a `dex` identity, opens `/bob/settings/security`
- **THEN** the Security section links to `/api/v1/auth/oidc/dex/start?mode=link&returnTo=%2Fbob%2Fsettings%2Fsecurity`

#### Scenario: Last sign-in method
- **WHEN** unlinking answers 409 with code `last_identity`
- **THEN** the page explains that a password or another provider is needed first

### Requirement: Profile inbox
`/<handle>/inbox` SHALL show, as the Inbox tab of the own profile, two separate cards of equal height side by side, about a quarter and three quarters wide: the signed-in user's inbox notifications, and the selected one. The first card SHALL hold the filter, the mark-all control and the list, newest first and scrolling inside the card when long, with unread ones marked, each showing title, a short text and age, with a filter for all or unread kept in the page URL, paged as the List paging requirement defines; and the selected notification's title, time, text and links. Selecting a notification SHALL change the address to `/<handle>/inbox/<id>`, so that it can be linked, and SHALL mark it read. The selected notification SHALL offer marking it unread, and the list SHALL offer marking read all notifications up to the newest one shown. On narrow viewports the cards SHALL stack, showing either the list or the selected notification, the latter with a control returning to the list. Without notifications the page SHALL say so and link to the Notifications tab of the settings. The page and the tab's unread count SHALL refresh on `notification.created` and `notification.read`.

#### Scenario: Open a notification
- **WHEN** `alice` opens `/alice/inbox` with 3 unread notifications and selects the newest
- **THEN** the address becomes `/alice/inbox/<id>`, its text and its link are shown beside the list, the api receives `PATCH /api/v1/me/notifications/<id>` with `{"read":true}`, it is no longer marked unread and the tab reads "Inbox (2)"

#### Scenario: Unread filter
- **WHEN** `alice` chooses the unread filter
- **THEN** the address becomes `/alice/inbox?state=unread` and only unread notifications are listed

#### Scenario: Mark all read
- **WHEN** `alice` activates "Mark all read"
- **THEN** the api receives `PATCH /api/v1/me/notifications` with `read` true and `until` the creation time of the newest listed notification

#### Scenario: Arrives live
- **WHEN** `alice` has the inbox open and `bob` starts an attempt at her kata
- **THEN** the new notification appears at the top of the list, marked unread, without a reload

#### Scenario: Empty
- **WHEN** `carol` has no notifications and opens `/carol/inbox`
- **THEN** the page says so and links to `/carol/settings/notifications`

#### Scenario: Two cards
- **WHEN** `alice` opens `/alice/inbox` at a viewport 1440 px wide
- **THEN** a card "Inbox" with the filter, "Mark all read" and the list stands left and a card for the selected notification ("Select a notification." until one is chosen) stands right, top-aligned and of equal height

#### Scenario: Phone
- **WHEN** `alice` opens `/alice/inbox/<id>` at a viewport 390 px wide
- **THEN** only the notification is shown, with a control back to the list

#### Scenario: Inbox paged
- **WHEN** `alice` has 23 notifications and activates page 2 on `/alice/inbox?state=unread`
- **THEN** the page requests `/api/v1/me/notifications` with `state=unread`, `offset=10` and `limit=10`, and the address becomes `/alice/inbox?state=unread&page=2`

### Requirement: Notification settings
The Notifications tab of the settings SHALL show every notification type with its label and a description, and a switch per channel `inbox` and `email` showing the current preference, and SHALL save a changed switch at once with `PUT /api/v1/me/notification-preferences`, showing that it was saved or, on failure, the error and the switch's previous state. When the account has no verified email address, the section SHALL say that no email is sent until one is verified.

#### Scenario: Turn email off
- **WHEN** `alice` turns off email for `attempt_started`
- **THEN** the api receives a preference for `attempt_started` with `inbox` true and `email` false, and the page confirms the save

#### Scenario: No verified address
- **WHEN** `bob`, whose address is not verified, opens `/bob/settings/notifications`
- **THEN** the section says that emails are sent only to a verified address

### Requirement: Own profile tabs
A user's own profile SHALL offer, after Overview and Katas, the tabs Inbox at `/<handle>/inbox`, labelled with the number of unread inbox notifications when there are any, Attempts at `/<handle>/attempts`, Workspaces at `/<handle>/workspaces` and Settings at `/<handle>/settings`. The Attempts tab SHALL show the list of the Katas page's My attempts tab, with its filter and paging kept in the tab's own address. Where the tab row is wider than the viewport it SHALL scroll sideways within itself and SHALL bring the current tab wholly into view whenever a tab becomes current, on load and after a navigation, without scrolling the page. These tabs and every address below them SHALL be offered only to the profile's user: to any other signed-in user they SHALL show the not-found page without the profile's header, exactly as for a handle that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo` whatever the handle.

#### Scenario: Own tabs
- **WHEN** `bob` with 3 unread notifications opens `/bob`
- **THEN** the tabs Overview, Katas, Inbox (3), Attempts, Workspaces and Settings are shown in one row

#### Scenario: Attempts tab
- **WHEN** `bob` opens `/bob/attempts?state=open`
- **THEN** his open attempts are listed as on `/katas/attempts?state=open`, and choosing the completed filter changes the address to `/bob/attempts?state=completed`

#### Scenario: Another user's inbox
- **WHEN** `bob` opens `/alice/inbox`
- **THEN** the not-found page is shown, as for `/nobody/inbox`, and no notifications are requested

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/alice/settings`
- **THEN** they are sent to `/signin?returnTo=%2Falice%2Fsettings`

#### Scenario: Current tab on a phone
- **WHEN** `bob` opens `/bob/settings` at a viewport 390 px wide, then goes back to `/bob`
- **THEN** the Settings tab is wholly visible in the tab row, and after going back the Overview tab is

### Requirement: Handle-free addresses
`www` SHALL redirect a signed-in user, keeping the query parameters and without adding a history entry, from `/account` and `/account/profile` to `/<handle>/settings/profile`; from `/account/security`, `/account/tokens`, `/account/applications` and `/account/notifications` to `/<handle>/settings/security`, `/<handle>/settings/tokens`, `/<handle>/settings/applications` and `/<handle>/settings/notifications`; from `/account/inbox` and `/account/inbox/<id>` to `/<handle>/inbox` and `/<handle>/inbox/<id>`; and from `/workspaces`, `/workspaces/new` and `/workspaces/<id>` to the same path below `/<handle>`, where `<handle>` is the user's own handle. A signed-out visitor SHALL be sent to sign-in with the old address as `returnTo`.

#### Scenario: Email link
- **WHEN** `alice` follows the link `https://www.katalog.acmealias.org/account/notifications` from a notification email
- **THEN** the browser shows `/alice/settings/notifications` with the Notifications tab current

#### Scenario: Query kept
- **WHEN** `bob` opens `/workspaces/new?persona=katalog/socratic-questioner`
- **THEN** the address becomes `/bob/workspaces/new?persona=katalog/socratic-questioner` and the persona is selected

#### Scenario: Inbox item
- **WHEN** `alice` opens `/account/inbox/0193d1?state=unread`
- **THEN** the address becomes `/alice/inbox/0193d1?state=unread`

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/account/tokens`
- **THEN** they are sent to `/signin?returnTo=%2Faccount%2Ftokens`, and after signing in as `bob` the browser shows `/bob/settings/tokens`

### Requirement: Profile activity
The Overview tab of `/<handle>` SHALL show, below the profile's stats and above its newest katas, a section "Activity" with the user's shared activity from `GET /api/v1/users/{handle}/activity`, requested for the viewer's browser time zone: the heatmap of the Dashboard, whose cells reveal the day and its count per kind on pointer hover and on keyboard focus, and the current and longest streak. When the api answers 404 for the activity, the section SHALL be absent and the rest of the profile SHALL be shown as usual; any other failure SHALL show an error with a retry in the section only. On the viewer's own profile, when they do not share their activity, the section SHALL still be shown, with a muted note "Only you can see this" linking to the Profile tab of their settings.

#### Scenario: Another user's activity
- **WHEN** `bob` opens `/alice` and the api returns her activity with the day 2026-11-25 at `submitted` 2 and `passed` 1, current streak 4 and longest streak 9
- **THEN** the Overview shows the section "Activity" whose 2026-11-25 cell, hovered or focused, shows "2026-11-25", "2 submitted" and "1 passed", and the streaks 4 and 9 days

#### Scenario: Viewer's time zone
- **WHEN** a visitor whose browser is set to `America/New_York` opens `/alice`
- **THEN** the page requests `/api/v1/users/alice/activity?tz=America%2FNew_York`

#### Scenario: Anonymous visitor
- **WHEN** a signed-out visitor opens `/alice`, whose profile is `public` and who shares her activity
- **THEN** the section "Activity" is shown

#### Scenario: Not shared
- **WHEN** `bob` opens `/alice` and the api answers 404 for her activity and 200 for her profile
- **THEN** the Overview shows her stats and newest katas and no section "Activity", and not the not-found page

#### Scenario: Own activity not shared
- **WHEN** `bob`, who does not share his activity, opens `/bob`
- **THEN** the section "Activity" shows his heatmap and streaks with the note "Only you can see this" linking to `/bob/settings/profile`

#### Scenario: Activity fails
- **WHEN** the api answers 500 for the activity of `/alice`
- **THEN** the section "Activity" shows an error with a retry and the stats and newest katas are shown

### Requirement: Kata settings tab
The kata page SHALL offer users who may write the kata a Settings tab, not versioned, after the other tabs at `/katas/<owner>/<name>/settings`. It SHALL hold, in this order: for a draft, how to clone the kata, check it with `katalog kata check` and publish its first version; a Checks section listing every version with its state, the reason a pending version waits, its check's outcome, for an escalated check the model and confidence of the first answer, and its findings with their recommendations, each finding with its category's name rather than its code, rendered as the text of platform reviews, followed by the dry runs, with a control that checks `main` showing the disclosure line and the remaining dry runs, or, while kata checks are not configured, a note saying so; for a published kata, making it private, after a confirmation, or readable again; renaming the kata; and last, for a draft, a danger zone unlocked by typing the kata's name that offers deleting the draft. No other tab SHALL hold these controls. In the Checks section a check that reused another's result SHALL NOT be shown as a check of its own: a version whose check reused a result SHALL show that result with a note naming the version, the commit, the reused check, its time and its outcome, and the reused check SHALL name the versions that used it; after "Check main" was answered with an existing check the section SHALL say that nothing changed since that check, with its time and commit. After a rename the browser SHALL show the Settings tab at the kata's new address; after a deletion it SHALL show `/katas/mine`. An api error SHALL be shown on the tab and change nothing. Other users SHALL NOT be offered the tab: for another signed-in user its address SHALL show the not-found page without the kata's header, exactly as for a kata that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo`.

#### Scenario: Owner's tabs
- **WHEN** `alice` opens `/katas/alice/go-worker-pool`
- **THEN** the tabs Overview, Files, Reviews and Settings are shown in one row

#### Scenario: Settings of a published kata
- **WHEN** `alice` opens `/katas/alice/go-worker-pool/settings`
- **THEN** the tab offers making the kata private and renaming it, has no danger zone, and the version control is disabled and says that settings cover every version

#### Scenario: Settings of a draft
- **WHEN** `alice` opens `/katas/alice/rust-lifetimes/settings`, a draft
- **THEN** the tab shows the clone command and how to publish `v1.0.0` by pushing a tag, offers renaming, and ends with the danger zone offering deletion

#### Scenario: Recommendations
- **WHEN** `alice` opens `/katas/alice/go-worker-pool/settings` while `v1.1.0` was published with two findings of severity `advice`
- **THEN** the Checks section lists `v1.1.0` as published with both findings and their recommendations

#### Scenario: Check main
- **WHEN** `alice` activates "Check main" and the api answers 202
- **THEN** the api received `POST /api/v1/katas/alice/go-worker-pool/checks` and the section shows the queued dry run and, after `ai.job.updated` for the kata, its result

#### Scenario: Image in a finding
- **WHEN** a recommendation contains `![x](https://evil.example/p.png)`
- **THEN** the tab shows the text "x", has no `img` element and makes no request to `evil.example`

#### Scenario: Make private
- **WHEN** `alice` activates "Make private" on the Settings tab of `go-worker-pool` and confirms
- **THEN** the api receives `{"visibility":"private"}` and the page marks the kata as private and offers making it readable again

#### Scenario: Rename
- **WHEN** `alice` renames `go-worker-pool` to `go-bounded-workers` on the Settings tab
- **THEN** the api receives `{"name":"go-bounded-workers"}` and the browser shows `/katas/alice/go-bounded-workers/settings`

#### Scenario: Name taken
- **WHEN** the api answers the rename with code `repository_exists`
- **THEN** the tab says the name is taken and the address is unchanged

#### Scenario: Delete a draft
- **WHEN** `alice` unlocks the danger zone of `alice/rust-lifetimes` and deletes the draft
- **THEN** the api receives `DELETE /api/v1/katas/alice/rust-lifetimes` and the browser shows `/katas/mine` without the draft

#### Scenario: Other tabs hold no settings
- **WHEN** `alice` opens the Overview, Files or Reviews tab of her kata
- **THEN** none of them shows publishing guidance, visibility, rename or a danger zone

#### Scenario: Other user
- **WHEN** `bob` opens `/katas/alice/go-worker-pool`
- **THEN** the tabs are Overview, Files and Reviews, without Settings

#### Scenario: Other user at the address
- **WHEN** `bob` opens `/katas/alice/go-worker-pool/settings`, or the short link `/k/7m3q9xk2/settings`
- **THEN** the not-found page is shown without the kata's header, and no settings are shown

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool/settings`
- **THEN** they are sent to `/signin?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool%2Fsettings`

#### Scenario: Escalated check
- **WHEN** the check of `v1.2.0` was escalated from `anthropic/claude-haiku-5.5` with confidence `low`
- **THEN** the Checks section shows for `v1.2.0` that the first answer of `anthropic/claude-haiku-5.5` was unsure and the check was made again by `anthropic/claude-sonnet-5.5`

#### Scenario: Reused result
- **WHEN** `alice` checked `main` at `02e5d46` at 22:19 with outcome `flagged`, then tagged `02e5d46` as `v1.0.0`
- **THEN** the Checks section shows for `v1.0.0` "v1.0.0 published from commit 02e5d46 — no changes since the dry run of 22:19; result reused (flagged)" with the dry run's findings, and the dry run once, saying it was also used for publishing `v1.0.0`

#### Scenario: Category names
- **WHEN** a finding has category `checkability`
- **THEN** the findings table shows "Checkability"

### Requirement: Questionnaire page
`/q/<id>` SHALL be a signed-in page showing the questionnaire's title as its only top-level heading, the creating client (or "you" when created in the browser), for a kata quiz the quiz id with the kata's `<owner>/<name>` and version, the time left, the number of answered questions and the draft saving state, and its intro. It SHALL show one question per step with a step navigation listing every question by label (or number) with its answered and required state and a final review step, presented as a menu on narrow viewports; the current step SHALL be kept in the page URL and moving to a step SHALL move focus to its heading. Prompts and the intro SHALL be rendered under the Markdown and code block rules, with prompt headings nested below the step heading; titles and every label SHALL be shown as plain text. Choice questions SHALL be answered with a radio or checkbox list that prevents more than `max` choices, scales with a radio group showing its end labels, and text questions with a text field or, when multiline, a text area; no input SHALL be of password type or offer stored credentials. Each answer SHALL be saved as a draft about 500 ms after the last change and when leaving its step, with a retry when saving fails. The review step SHALL list every question and its answer with a control to change it, mark missing required answers and too few choices, and offer submitting only when nothing is missing. After submitting, the page SHALL say that the answers were sent to the agent and show them read-only; for a kata quiz it SHALL add that the agent writes them into `answers/<quiz>.yaml` of the attempt. A "Not now" control SHALL decline after confirmation. Every step SHALL show a fixed notice that the questions were written by the agent, or for a kata quiz by the kata's author, and that passwords, tokens and other secrets must never be entered, and a notice on what happens to the answers: for a kata quiz, that the agent commits them to `answers/<quiz>.yaml` of the attempt, which every signed-in user and every reviewer can read; otherwise, that the agent receives them and may keep them in the learner's private workspace; in both cases, that Katalog deletes its own copy 7 days after the agent fetched it. A final questionnaire SHALL be shown read-only with its state and SHALL offer deleting it after confirmation, after which the browser SHALL show the page its breadcrumb names last before its title. The page SHALL refresh on `questionnaire.*` events for its questionnaire, keeping answers being edited or not yet saved.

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
- **WHEN** `bob` deletes his submitted questionnaire linked to his workspace `go-practice` on its page and confirms
- **THEN** the api receives `DELETE /api/v1/questionnaires/<id>` and the browser shows `/bob/workspaces/<id of go-practice>`

#### Scenario: Other user's questionnaire
- **WHEN** `alice` opens `/q/<id>` of `bob`'s questionnaire
- **THEN** she sees the not-found state

#### Scenario: Kata quiz notice
- **WHEN** `bob` opens the questionnaire his agent created for the quiz `prediction` of his attempt at `katalog/go-dejava-zero-values` v1.1.0
- **THEN** the page names `prediction`, `katalog/go-dejava-zero-values` and `v1.1.0`, and every step says that the answers are committed to `answers/prediction.yaml`, readable by signed-in users and reviewers, and that Katalog deletes its copy 7 days after the agent fetched it

#### Scenario: Ad-hoc notice
- **WHEN** `bob` opens a self-assessment his agent created
- **THEN** every step says that the agent may keep the answers in his private workspace and that Katalog deletes its copy 7 days after the agent fetched it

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

### Requirement: Illustrations
The shared kit SHALL provide a set of line drawings, each selectable by name, drawn as inline vector graphics in one line colour per theme with a softer secondary colour, one line weight with at most a double weight for emphasis, fills only from existing tint colours and at most one accent colour per drawing, so that each drawing follows the active theme. The drawings SHALL be decorative and hidden from assistive technology, and SHALL NOT be the only carrier of a meaning. The line colour SHALL have a contrast ratio of at least 3:1 against every background a drawing is placed on and every fill colour it uses, in both themes, and the frontend checks SHALL verify these ratios. The empty state SHALL optionally show a drawing above its text. Drawings SHALL be sized so that they do not dominate the page they are on.

#### Scenario: Drawing follows the theme
- **WHEN** a page shows the `empty` drawing and the user switches from the light to the dark theme
- **THEN** the drawing's line changes from `#3b434e` to `#c6ccd5` without a reload

#### Scenario: Decorative
- **WHEN** a screen reader reads an empty list that shows a drawing
- **THEN** it reads only the list's empty text

#### Scenario: Phone width
- **WHEN** the My attempts page of a user without attempts is shown 390 px wide
- **THEN** the empty-state drawing is at most 160 px wide and centred above the text

### Requirement: Home page
`/` SHALL send a signed-in user to `/dashboard`. For signed-out visitors it SHALL show, in this order: a hero with the claim, a control to browse the catalogue, sign-up while sign-up is open and otherwise sign-in and a link to the "How it works" section, the catalogue's languages each linking to the catalogue filtered by it, and an example attempt that ticks off its objectives; one "How it works" section of three steps, each with its drawing; the newest katas as kata cards with a link to the catalogue; the numbers of katas, of languages and, when the api reports one, of learners; and a closing section with the CLI install command and sign-up, or sign-in while sign-up is closed. The example SHALL be an illustration named as such to assistive technology; its ticks SHALL animate once and, when reduced motion is requested, SHALL show their end state without animating. The page SHALL render without waiting for its katas, languages or numbers; a part whose request fails or that has nothing to show SHALL be left out without an error. The top bar SHALL stay as the Application layout requirement defines it.

#### Scenario: Signed in
- **WHEN** `bob` is signed in and opens `/`
- **THEN** he is sent to `/dashboard`

#### Scenario: Sign-up open
- **WHEN** a signed-out visitor opens `/` on an instance with sign-up open
- **THEN** the hero offers "Browse katas" linking to `/katas` and "Create an account" linking to `/signup`, and the closing section offers sign-up next to the install command

#### Scenario: Sign-up closed
- **WHEN** a signed-out visitor opens `/` on an instance with sign-up closed
- **THEN** the hero offers "Browse katas", "Sign in" linking to `/signin` and "How it works", which moves to that section, and the closing section offers sign-in instead of sign-up

#### Scenario: Real katas
- **WHEN** the catalogue holds 68 katas in Go, Java and Python
- **THEN** the page shows the six newest as kata cards, "All 68 katas" linking to `/katas`, chips for Go, Java and Python, the first linking to `/katas?language=go`, and the figures 68 katas and 3 languages

#### Scenario: Few learners
- **WHEN** the api reports no learner count
- **THEN** the numbers show katas and languages only

#### Scenario: Request fails
- **WHEN** the request for the newest katas fails
- **THEN** the hero, the steps and the closing section are shown, the katas section and the katas figure are left out, and no error is shown

#### Scenario: Reduced motion
- **WHEN** a visitor whose system requests reduced motion opens `/`
- **THEN** the example attempt shows three of four objectives met at once, without animation

#### Scenario: Phone
- **WHEN** a signed-out visitor opens `/` at a viewport 390 px wide
- **THEN** the sections are stacked in one column and the page does not scroll horizontally

### Requirement: Kata cards
The shared kit SHALL provide a kata card that shows a kata's lead technology as a tile, its title as a link to the kata page covering the whole card, its owner and latest version, its summary in at most two lines, the lead technology's name, its difficulty, its first topic and its estimated minutes, with a top edge in the lead technology's colour that is neutral without one.

#### Scenario: Card
- **WHEN** a page shows the kata `katalog/go-worker-pool` as a kata card
- **THEN** the card shows the Go tile, "Worker pool with channels" linking to `/katas/katalog/go-worker-pool`, "@katalog · 1.0.0", the summary, "Go", "Intermediate", "#concurrency" and "60 min", and its top edge is in the Go colour

#### Scenario: No technology
- **WHEN** a kata card shows a kata without languages and tools
- **THEN** the tile shows the kata glyph and the top edge is neutral

### Requirement: Following the agent
`www` SHALL let a signed-in user hand the current tab over to their agent: the user menu item "Follow your agent" SHALL turn following on for this tab, and while on it SHALL read "Stop following your agent" and turn it off. Following SHALL be remembered for the tab across reloads in session storage, SHALL NOT carry over to other tabs, SHALL be off when the storage is unavailable and after sign-out, and SHALL never be on by default. While following, the tab's event stream SHALL be following, and the top bar SHALL show a pill "Following your agent" in the ember accent, announced when it appears, whose close button turns following off; on narrow viewports the pill's text SHALL be hidden from view but kept as its accessible name. On a `navigate` event the tab SHALL ignore a path that is not one of the shapes the navigate endpoint builds, SHALL do nothing when it already shows the path, SHALL show a toast naming the page with a link Open instead of navigating when the current page holds unsaved input, and SHALL otherwise navigate to the path and show above the page a notice that the agent opened it, naming the client when known, with Go back returning to the previous page and a close button; the notice SHALL disappear on the next navigation not made by the agent. A questionnaire page's saved drafts SHALL NOT count as unsaved input.

#### Scenario: Turn on
- **WHEN** `bob` chooses Follow your agent in the user menu on `/dashboard`
- **THEN** the tab reopens its stream with `follow=1`, the top bar shows "Following your agent", and after a reload it still does

#### Scenario: New tab
- **WHEN** `bob` opens `/katas` in a new tab while another tab follows
- **THEN** the new tab does not follow and shows no pill

#### Scenario: Agent shows the attempt
- **WHEN** the following tab receives `navigate` with path `/attempts/0b6f2c1e-…`, label `Attempt go-worker-pool-1` and client `Claude Code`
- **THEN** the tab shows the attempt page with focus on its heading and the notice "Opened by your agent (Claude Code)" with Go back

#### Scenario: Go back
- **WHEN** `bob` chooses Go back in the notice
- **THEN** the tab shows the page it showed before and the notice is gone

#### Scenario: Unsaved review
- **WHEN** `alice` has typed a summary into the human review form and her following tab receives `navigate` to `/dashboard`
- **THEN** the page and the summary stay, and a toast "Your agent wants to show Dashboard" offers Open

#### Scenario: Unexpected path
- **WHEN** a following tab receives `navigate` with path `/device?user_code=WDJB-MJHT`
- **THEN** the tab stays where it is

#### Scenario: Turn off from the pill
- **WHEN** `bob` activates the pill's close button
- **THEN** the pill disappears, the tab reopens its stream without `follow=1`, and the user menu offers Follow your agent again

### Requirement: List paging
Every list in `www` that pages its entries SHALL show one page at a time, requested with `offset` and `limit`, under a footer stating the range shown and the total ("Showing 11–20 of 189"), 10 entries per page, and page controls: previous page and next page, and between them three positions holding the page before the current one, the current page and the page after it, a position without such a page staying empty, so that the controls do not depend on the page or the number of pages. The current page SHALL be marked as current to assistive technology; previous SHALL be disabled on the first page and next on the last. Every page control SHALL have an accessible name, and the controls SHALL form a navigation region named "Pagination". A list with a filter bar SHALL repeat the page controls, without the range text, at the right end of the filter bar, on the filters' last row while it has room and otherwise at the right end of a row of their own, set apart from the filters by a gap and a divider, as a navigation region named "Pagination, top". The page SHALL be kept in the page URL as `page`, the first page omitted; a `size` of 5, 10 or 20 in the URL SHALL set the entries per page, so that reloading, returning to or linking to the page shows the same entries; an invalid `page` or `size` SHALL mean the default and a `page` beyond the last page SHALL show the last page. Changing the query text, a filter, a choice or the order SHALL show the first page. Moving to another page SHALL add a history entry, bring the top of the list into view, move focus to the list and announce the page and the number of pages to assistive technology. Neither the page controls nor the range text SHALL change their width or position when the page or the counts change, as long as each has at most three digits. In a list too narrow for them the page controls SHALL shrink to previous page, the page out of the number of pages, and next page, without horizontal scrolling. A live refresh SHALL refetch the page shown. Previews of a few entries that link to a full list SHALL NOT page.

#### Scenario: The pages next to the current one
- **WHEN** a list of 189 entries shows page 10 at 10 per page
- **THEN** the footer reads "Showing 91–100 of 189" and the page controls show 9, 10 marked current and 11 between previous and next

#### Scenario: First and last page keep their width
- **WHEN** a list of 2 pages shows page 1, then page 2
- **THEN** the page controls show an empty position, 1 marked current and 2, then 1, 2 marked current and an empty position, as wide as on page 10 of 19

#### Scenario: Stable width
- **WHEN** a visitor moves from page 1 to 2, 9, 10, 99 and 100 of a list of 1500 entries at 10 per page
- **THEN** the previous and next controls and each page position stay in place

#### Scenario: Page controls in the filter bar
- **WHEN** `bob` opens `/katas/attempts` with 23 attempts
- **THEN** the filter bar ends, after a divider, with previous, an empty position, 1 marked current, 2 and next, and the footer shows the same controls after "Showing 1–10 of 23"; there is no choice of entries per page

#### Scenario: Page controls on a row of their own
- **WHEN** the filters of a list fill the filter bar's last row
- **THEN** the page controls wrap to a row of their own and end at its right edge

#### Scenario: Page beyond the last
- **WHEN** `bob` has 23 attempts and opens `/katas/attempts?page=9`
- **THEN** the page shows attempts 21 to 23 and the address becomes `/katas/attempts?page=3`

#### Scenario: Focus after a page change
- **WHEN** a keyboard user activates "Page 3" in the footer of a list of 19 pages
- **THEN** the top of the list is scrolled into view, focus moves to the list and "Page 3 of 19" is announced

#### Scenario: Narrow list
- **WHEN** a list on page 3 of 19 is shown at a viewport 390 px wide
- **THEN** the footer shows "Previous page", "3 / 19", "Next page" and the page size choice, and the page does not scroll horizontally

#### Scenario: Old address
- **WHEN** a visitor opens `/katas?n=40`
- **THEN** the first page is shown

### Requirement: AI disclosure page
`www` SHALL serve at `/legal/ai` a public page "AI on this instance", linked from every page's footer, built from the instance's `ai` block. Without a configured provider it SHALL state that nothing is sent to a language model. Otherwise it SHALL name the provider and the models per task, or state that the model runs on the instance's own infrastructure when `local` is true; state per enabled feature what is sent, that nothing is executed, and the retention implied by the data policy; state what the instance stores and that prompts are not stored; and link the instance's privacy page when one is set. Its page header band SHALL show a one-sentence summary under the heading and a decorative drawing that does not move the heading. Each topic SHALL be a card headed by its name: the provider and models, each enabled feature, and what the instance stores; without a configured provider the page SHALL show a single card in the empty style.

#### Scenario: Off
- **WHEN** a visitor opens `/legal/ai` on an instance whose `ai.reviews` and `ai.kataChecks` are `off`
- **THEN** the page states that no AI provider is configured and nothing is sent to a language model

#### Scenario: OpenRouter with zero retention
- **WHEN** `ai` names provider `OpenRouter`, review model `anthropic/claude-sonnet-5.5`, reviews `on_request` and data policy `zdr`
- **THEN** the page names OpenRouter and the model, says that a submission's files and the kata's text are sent for platform reviews, and that the provider keeps no copy after answering

#### Scenario: Cards per feature
- **WHEN** `ai` has reviews `on_request` and kata checks `on`
- **THEN** the page shows the cards "Provider and models", "Platform reviews", "Kata checks" and "What this instance stores", each with a second-level heading

#### Scenario: Phone width
- **WHEN** a visitor opens `/legal/ai` 390 px wide
- **THEN** the drawing stands beside the heading at most 90 px wide, the heading starts where it does on `/katas`, and the page does not scroll sideways

#### Scenario: Footer link
- **WHEN** a visitor opens `/katas`
- **THEN** the footer links "AI on this instance" to `/legal/ai`

### Requirement: Platform reviews on the attempt page
On the attempt page, a `server_ai` review SHALL be shown as a platform review card naming the model label, with trust, verdict and whether it decides, the summary, per objective its result and comment, per check its text, result, reasoning and evidence as path and lines, the recommendations ordered by priority, the confidence with a suggestion to request a human review when it is `low`, for an escalated review that the first reviewer, named by its model, was not sure and the review was made again by the escalation model, and a notice for each flag. On the latest submission the learner SHALL be offered, while the instance's `ai.reviews` is not `off`, a control that requests a platform review, with one line under it naming the provider and model and linking to `/legal/ai`; while `ai.reviews` is `off` the control SHALL be absent and the learner SHALL be told that platform AI reviews are not enabled on the instance. While the submission's `aiReviewAvailability` does not allow a request, or a review is queued or running, the control SHALL be disabled and the reason SHALL be shown next to it. While the platform review of the latest submission is queued or running, a highlighted strip SHALL be shown at the top of the Objectives section, and nowhere else, saying that the submission is being reviewed, whether the review is queued or running with the elapsed time, and that the result appears by itself, with a moving progress indicator that stays visibly in progress without moving when reduced motion is requested. When the review ends while the page is open, the strip SHALL show the verdict and the objectives met; when it fails, or stays queued or running for 10 minutes, the strip SHALL end saying "Review failed — request again" with the error and, when allowed, a control to request again. Each change of the strip's state SHALL be announced politely to assistive technology. A refused request SHALL show a text per error code. A self-reported `ai` review SHALL be labelled as the learner's agent's review, self-reported: "Your agent's review (self-reported)" for the learner and naming the learner's handle for others. A passed attempt SHALL show its pass trust. The page SHALL refresh on `ai.job.updated` for its attempt, keeping entered input.

#### Scenario: Request with disclosure
- **WHEN** `bob` opens his attempt on an instance with `ai.reviews` `on_request`, provider `OpenRouter` and review model `anthropic/claude-sonnet-5.5`
- **THEN** the latest submission offers "Request a platform review" with a line naming `anthropic/claude-sonnet-5.5` via OpenRouter and linking to `/legal/ai`

#### Scenario: Reviews off
- **WHEN** `bob` opens his attempt on an instance with `ai.reviews` `off`
- **THEN** no request control is shown and the page says that platform AI reviews are not enabled on this instance

#### Scenario: Review arrives live
- **WHEN** `bob` submitted on an instance with `ai.reviews` `on_submit` and keeps his attempt open
- **THEN** the strip at the top of the Objectives section says "Your submission is being reviewed", queued, then running, with the elapsed seconds and that the result appears by itself, then shows the verdict and objectives met, and the platform review card appears without a reload

#### Scenario: Reduced motion
- **WHEN** reduced motion is requested and the platform review is running
- **THEN** the strip's indicator does not move and still shows the review in progress with its text

#### Scenario: Review failed
- **WHEN** the platform review of `bob`'s latest submission fails with `provider_timeout` while the page is open
- **THEN** the strip says "Review failed — request again" with the error message and a control to request again

#### Scenario: Review never ends
- **WHEN** the platform review has been running for 10 minutes
- **THEN** the strip stops showing progress and says "Review failed — request again"

#### Scenario: Already reviewed
- **WHEN** `bob` opens his attempt whose latest submission has its one platform review
- **THEN** "Request a platform review" is disabled with "Reviewed by the platform · submit again for a new review" next to it, before any click

#### Scenario: Agent review labelled
- **WHEN** `bob` opens his attempt with an `ai` review his agent posted
- **THEN** the review is labelled "Your agent's review (self-reported)", and for `alice` "@bob's agent review (self-reported)"

#### Scenario: Card content
- **WHEN** a platform review has verdict `needs_work`, check `clean-cancellation#0` not satisfied with evidence `pool.go` lines 41-52, and a high-priority recommendation
- **THEN** the card shows the check's text, its reasoning, `pool.go:41-52` and the recommendation's hint

#### Scenario: Low confidence
- **WHEN** a platform review has confidence `low`
- **THEN** the card says the reviewer was not sure and suggests requesting a human review

#### Scenario: Flagged review
- **WHEN** a platform review carries the flag `possible_prompt_injection`
- **THEN** the card shows a notice that text in the submission addressed the reviewer and that the verdict is `needs_work` for that reason

#### Scenario: Daily quota used
- **WHEN** `bob` requests a platform review and the api answers `ai_quota_daily`
- **THEN** the page says that he has used today's platform reviews

#### Scenario: Not for other viewers
- **WHEN** `alice`, the kata's owner, opens `bob`'s attempt
- **THEN** she sees the platform review cards and no request control

#### Scenario: Escalated review
- **WHEN** a platform review has `details.escalation` `{"fromModel":"anthropic/claude-haiku-5.5","fromConfidence":"low","model":"anthropic/claude-sonnet-5.5"}` and confidence `high`
- **THEN** the card names `anthropic/claude-sonnet-5.5` as its model, says that `anthropic/claude-haiku-5.5` was not sure first and the review was made again, and shows no low-confidence suggestion

### Requirement: Objectives progress
Wherever the web app shows an attempt's progress (the attempt page's summary card, attempt rows in lists, the dashboard's Continue section) it SHALL show the bar, or on the attempt page's summary card a small ring with the count in it, together with a visible label of objectives met of total in tabular digits and a stable width, on a track distinguishable from the surface in light and dark themes. While no objective is met and the attempt has no submission, or its latest submission waits for a review, a short hint saying so SHALL take the empty bar's place, or on the ring stand under the label.

#### Scenario: Labelled progress
- **WHEN** `bob` opens his attempt with 2 of 3 objectives met
- **THEN** the summary card shows the ring 2 of 3 and "2 of 3 objectives met"

#### Scenario: Nothing submitted
- **WHEN** `bob` opens an attempt he has not submitted yet, with 3 objectives
- **THEN** the summary card shows an empty ring, "0 of 3 objectives met" and under it "submit to get a review"

#### Scenario: Waiting for a review in a list
- **WHEN** the dashboard's Continue section lists an attempt with status `submitted` and nothing met
- **THEN** its row shows "0 of 3 met" and "not reviewed yet"

### Requirement: Page header band
Every page of the applications that shows a page heading, except the home page and the sign-in, sign-up and email link pages, SHALL head its content with a band: a breadcrumb row of one line, shown also when the page has no breadcrumb, then the heading with its picture, the line under it and the page's controls, then the page's row of tabs where it has one. Head and tabs SHALL form one band, closed below the tabs, or below the head on a page without tabs. The band's paddings and borders and the positions of the breadcrumb row, the heading and the row of tabs SHALL be the same on every page, so that none of them moves when navigating between pages whose heading and line under it each fit one line and whose controls fit beside the heading; every picture beside a heading SHALL take the same width, so that the heading starts at the same place on every page that has one. The band SHALL be neutral, without an accent colour or tint, except where the Kata page layout requirement tints it.

#### Scenario: Kata to profile
- **WHEN** `bob` at a viewport 1440 px wide opens `/katas/smoke/python-lemonade-stand`, then `/smoke`, `/smoke/katas`, `/katas` and `/bob/settings`
- **THEN** the breadcrumb row, the heading and the row of tabs start at the same position on each page, and only the kata page's band is tinted

#### Scenario: Phone
- **WHEN** `bob` at a viewport 390 px wide opens the same pages
- **THEN** the breadcrumb row and the heading start at the same position on each page, and the rows of tabs of the four pages other than the kata page at the same height

#### Scenario: Page without tabs
- **WHEN** a visitor opens `/katas` signed out
- **THEN** the head is a closed band with an empty breadcrumb row of the same height as on the kata page

### Requirement: Abandoning attempts on the web
The attempt page SHALL offer the learner of an attempt that is not abandoned to abandon it, at the end of the page. For an attempt without submissions the action SHALL be "Abandon and delete" in a danger zone unlocked by typing the attempt's name, saying that nothing was submitted so the attempt disappears completely; once confirmed in place the attempt SHALL be deleted and the browser SHALL go to `/katas/attempts`. For an attempt with submissions the action SHALL be "Abandon", confirmed in place, with one line saying that the attempt has submissions and so cannot be deleted, only hidden. An abandoned attempt SHALL carry the badge "Abandoned" on its page, and its learner SHALL see a notice with "Restore". The My attempts list SHALL offer the toggle "Show abandoned", off by default and kept in the page URL as `abandoned=true`; when it is on the list SHALL include abandoned attempts, each row with the badge "Abandoned" and "Restore". The dashboard's open attempts SHALL leave abandoned attempts out. Pages that refresh on `attempt.updated` SHALL also refresh on `attempt.deleted`, and an open attempt page whose attempt is deleted SHALL say that it was deleted. Other users SHALL be offered no abandon, delete or restore action.

#### Scenario: Nothing submitted
- **WHEN** `bob` opens his attempt `go-worker-pool-3` without submissions, types `go-worker-pool-3` into the danger zone and confirms "Abandon and delete"
- **THEN** the api receives `DELETE /api/v1/attempts/{id}` and the browser shows `/katas/attempts` without the attempt

#### Scenario: Submitted attempt
- **WHEN** `bob` opens his attempt with `submission/1`
- **THEN** the page offers "Abandon", says that the attempt has submissions and cannot be deleted, and offers no deletion

#### Scenario: Abandoned and restored
- **WHEN** `bob` confirms "Abandon" on that attempt, then chooses "Restore"
- **THEN** the page shows the badge "Abandoned" and the restore notice, and after restoring neither

#### Scenario: Show abandoned
- **WHEN** `bob` turns on "Show abandoned" on `/katas/attempts`
- **THEN** the address becomes `/katas/attempts?abandoned=true`, the page requests `/api/v1/attempts` with `abandoned=include`, and the abandoned attempt is listed with the badge "Abandoned" and "Restore"

#### Scenario: Deleted elsewhere
- **WHEN** `bob` has his attempt page open and deletes the attempt with the CLI
- **THEN** the page says that the attempt was deleted

#### Scenario: Another user's attempt
- **WHEN** `alice` opens `bob`'s attempt
- **THEN** no abandon, delete or restore action is shown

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

### Requirement: Breadcrumbs of personal pages
A profile tab, and a page that shows something a user owns below their profile, SHALL carry a breadcrumb that starts with `@` and the user's handle, linking to the profile, then names the profile tab the page belongs to, also on the tab itself, and follows what contains what: profile, workspace, attempt, questionnaire. A page below a tab that shows one of the tab's own tabs or items SHALL add its name. A workspace SHALL appear below `Workspaces` by its name; an attempt as one crumb with its kata's name, below its workspace when it has one and the viewer is its learner, otherwise below `Attempts`; a questionnaire as its title, below its attempt or its workspace, otherwise below `Overview`. A crumb SHALL link to its page only when the viewer may open that page, and the last crumb, the page itself, SHALL NOT be a link. The breadcrumb row SHALL stay one line, shortening crumbs rather than scrolling the page sideways.

#### Scenario: Profile tabs
- **WHEN** `bob` opens `/bob`, then `/bob/attempts`, then `/alice/katas`
- **THEN** the breadcrumb reads `@bob / Overview`, then `@bob / Attempts`, then `@alice / Katas`, with `@bob` and `@alice` linking to `/bob` and `/alice` and the tab not a link

#### Scenario: Settings and inbox
- **WHEN** `bob` opens `/bob/settings/tokens`, then the notification `Claude Code has 4 questions for you` at `/bob/inbox/<id>`
- **THEN** the breadcrumb reads `@bob / Settings / Tokens`, then `@bob / Inbox / Claude Code has 4 questions for you`, with `Settings` linking to `/bob/settings` and `Inbox` to `/bob/inbox`

#### Scenario: Attempt in a workspace
- **WHEN** `bob` opens his attempt at `katalog/go-worker-pool` that is linked to his workspace `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / go-worker-pool`, linking to `/bob`, `/bob/workspaces` and `/bob/workspaces/<id>`

#### Scenario: Attempt without a workspace
- **WHEN** `bob` opens his attempt at `katalog/go-worker-pool` that has no workspace
- **THEN** the breadcrumb reads `@bob / Attempts / go-worker-pool`, with `Attempts` linking to `/bob/attempts`

#### Scenario: Someone else's attempt
- **WHEN** `alice`, the kata's owner, opens that attempt of `bob`'s, linked to his workspace or not
- **THEN** the breadcrumb reads `@bob / Attempts / go-worker-pool`, with `Attempts` not a link and no workspace named

#### Scenario: Questionnaire of an attempt
- **WHEN** `bob` opens the kata quiz `Prediction` of that attempt in `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / go-worker-pool / Prediction`, with `go-worker-pool` linking to the attempt page

#### Scenario: Questionnaire of a workspace
- **WHEN** `bob` opens the questionnaire `Go maps: where am I?` linked to his workspace `go-practice`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice / Go maps: where am I?`

#### Scenario: Questionnaire of a kata or of nothing
- **WHEN** `bob` opens a questionnaire `Reflection` linked to a kata, or to nothing
- **THEN** the breadcrumb reads `@bob / Overview / Reflection`, with `Overview` linking to `/bob`

#### Scenario: Workspace pages
- **WHEN** `bob` opens `/bob/workspaces/<id>` of `go-practice`, then `/bob/workspaces/new`
- **THEN** the breadcrumb reads `@bob / Workspaces / go-practice`, then `@bob / Workspaces / New workspace`

#### Scenario: Long trail on a phone
- **WHEN** `bob` opens that kata quiz at a viewport 390 px wide
- **THEN** the breadcrumb is one line and the page does not scroll horizontally

### Requirement: Questionnaire lists
The own questionnaires SHALL be listed where they belong, newest first, each with title, status, and creation date or time left while open, linking to its page: those linked to an attempt on the attempt page as the Questionnaires on the attempt page requirement defines, those linked to a workspace in a section of the workspace page, and those linked to neither, a kata link included, in a section of the Overview tab of the own profile, naming the linked kata. These sections SHALL be shown only when they list a questionnaire, SHALL refresh on `questionnaire.*` events, and SHALL NOT be requested on another user's profile. `/<handle>/questionnaires` SHALL redirect to `/<handle>`.

#### Scenario: Workspace questionnaires
- **WHEN** `bob` opens `/bob/workspaces/<id>` of `go-practice`, to which his open questionnaire `Go maps: where am I?` is linked
- **THEN** the page requests `/api/v1/questionnaires` with `workspace=<id>` and lists it as open with the time left, linking to `/q/<id>`

#### Scenario: Questionnaires on the Overview
- **WHEN** `bob` opens `/bob` and has a submitted questionnaire `Reflection` linked to the kata `alice/go-worker-pool`
- **THEN** the Overview requests `/api/v1/questionnaires` with `attempt=none` and `workspace=none` and lists `Reflection` as submitted, naming `alice/go-worker-pool`

#### Scenario: Another user's Overview
- **WHEN** `bob` opens `/alice`
- **THEN** no questionnaires are requested or shown

#### Scenario: None to show
- **WHEN** `carol` opens `/carol` and each of her questionnaires is linked to an attempt or a workspace
- **THEN** the Overview shows no questionnaire section

#### Scenario: Old address
- **WHEN** `bob` opens `/bob/questionnaires?status=open`
- **THEN** the browser shows `/bob`

### Requirement: Documentation links
The footer of `www` SHALL link to the documentation site at `/docs/` as a page outside the application. The browser workbench SHALL offer a help link to the documentation of the workbench that opens in a new tab, leaving the running machine in place, and the browser setup's note on the agent's login SHALL link to the documentation's section on it.

#### Scenario: Footer
- **WHEN** a visitor opens `/katas` and follows Documentation in the footer
- **THEN** the browser loads `/docs/` from the server, not the application's not-found page

#### Scenario: Workbench help
- **WHEN** a learner in the workbench follows Help in the status bar
- **THEN** `/docs/learn/browser-workbench/` opens in a new tab and the workbench tab keeps its machine running

