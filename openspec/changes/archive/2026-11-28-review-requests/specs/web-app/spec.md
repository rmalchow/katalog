## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Kata page
`/katas/<owner>/<name>` SHALL show the kata's public metadata, its versions and the objectives' titles and descriptions to everyone. The Overview tab SHALL show the kata's summary as a section of its own headed "Summary" above the instructions, and the header SHALL NOT repeat it. For signed-in users it SHALL also show the selected version's instructions, teacher instructions, objectives' checks, the user's own attempts at the kata, and a control that starts an attempt at the selected version and opens it. Signed-out visitors SHALL be offered sign-in in place of the content, and no content SHALL be requested for them. A suggested persona SHALL be shown as a hint, linking to workspace creation with that persona preselected when the persona exists. For a draft, the page SHALL be marked as a draft, SHALL have the tabs and the sidebar of a published kata, SHALL show on the Overview tab, in place of version content, how to clone the kata and publish the first version, and SHALL open on the Files tab at `main`.

#### Scenario: Signed out
- **WHEN** a signed-out visitor opens `/katas/alice/go-worker-pool`
- **THEN** the page shows title, licence and objective titles, offers sign-in for the instructions, and makes no request for version content

#### Scenario: Signed in, latest version
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the latest version's rendered instructions and the checks of each objective

#### Scenario: Summary on the Overview
- **WHEN** anyone opens `/katas/alice/go-worker-pool`
- **THEN** the Overview tab shows a section headed "Summary" holding the summary from the kata's manifest above the instructions, and the header shows the title without the summary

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

#### Scenario: Owner opens a draft
- **WHEN** `alice` opens `/katas/alice/rust-lifetimes`, a draft with files on `main`
- **THEN** the page is marked as a draft, shows the tabs Overview, Files and Reviews with Files current and the sidebar beside the content, offers no attempt, and shows the files of `main`

#### Scenario: Draft overview
- **WHEN** `alice` switches to the Overview tab of her draft `alice/rust-lifetimes`
- **THEN** the tab shows the clone command and how to publish `v1.0.0` by pushing a tag, and no version content is requested

#### Scenario: Empty draft
- **WHEN** `alice` opens her draft whose repository has no commits
- **THEN** the page says that nothing has been pushed yet and shows the clone command

### Requirement: Kata page layout
The kata page SHALL show below its header one row of tabs and, beside the tab's content, a sidebar of cards, for drafts and published katas alike. Each tab SHALL be a link with its own address and SHALL be either versioned, showing content of the version selected in the header, or not versioned. The header SHALL keep the same controls on every tab: the version control SHALL stay in place and SHALL be disabled, with a text saying the tab covers every version, on a tab that is not versioned; the control starting an attempt SHALL stay enabled. The sidebar SHALL be the same on every tab and SHALL show the latest version's data whatever version is selected. On narrow viewports the sidebar SHALL follow the tab's content, its cards in the same order.

#### Scenario: Tabs of a published kata
- **WHEN** a signed-in user opens `/katas/alice/go-worker-pool`
- **THEN** the page shows the tabs Overview, Files and Reviews in one row, with Overview current, and the sidebar beside the content

#### Scenario: Header unchanged between tabs
- **WHEN** a signed-in user switches from Overview to Files
- **THEN** the version control and "Start attempt" keep their place and stay enabled

#### Scenario: Sidebar of a draft
- **WHEN** `alice` opens her draft `alice/rust-lifetimes`, which has no attempts
- **THEN** the sidebar shows the Stats card with zero attempts and the About card with `@alice`, the short URL and the clone command

#### Scenario: Phone width
- **WHEN** a visitor opens the kata page at a viewport 390 px wide
- **THEN** the tab's content comes first, followed by the Stats card and then the About card, and the page does not scroll horizontally
