## ADDED Requirements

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

## MODIFIED Requirements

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
