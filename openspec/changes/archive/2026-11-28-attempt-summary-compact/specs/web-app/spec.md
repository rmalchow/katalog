## MODIFIED Requirements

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
