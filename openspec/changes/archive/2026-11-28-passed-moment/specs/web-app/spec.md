## MODIFIED Requirements

### Requirement: Attempt page
`/attempts/<id>` SHALL show the attempt's kata and version, learner, status, progress, start and last activity, the objectives with their state, and every submission with its reviews, each review with reviewer, reviewer kind, trust, verdict, per-objective results and summary. The learner SHALL be shown the commands to resume, clone and submit the attempt. A signed-in user who may write the kata and is not the learner SHALL be offered a human review form per submission that requires a result for every objective and a summary and marks every objective met for the verdict `passed`. The page SHALL refresh on `attempt.updated`, `submission.created` and `review.posted` for its attempt, keeping a review form's entered input. For the learner of a passed attempt, the page SHALL show a passed panel above the attempt's details, whether the attempt passes while the page is open or was passed before: the pass drawing, the kata title, the objectives met, the kata's estimated time, the learner's current streak in the warm accent and whether today counts towards it, the kata's topics, the control that opens the review request when one may be requested, and a kata in the same lead technology the learner has not passed or, failing that, a link to the catalogue. A part whose data is not available SHALL be left out without an error. The panel SHALL be shown expanded the first time it is shown for an attempt in a browser and collapsed to one line afterwards, with a control to expand and collapse it; remembering this SHALL be per browser and a failure to remember SHALL only show it expanded again. When it opens expanded on its own, the panel SHALL be announced politely to assistive technology without moving focus. Its decorative sparks SHALL move once, and SHALL NOT move when reduced motion is requested.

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
