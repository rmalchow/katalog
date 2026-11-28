## ADDED Requirements

### Requirement: Objectives progress
Wherever the web app shows an attempt's progress (the attempt page's header, attempt rows in lists, the dashboard's Continue section) it SHALL show the bar together with a visible label of objectives met of total in tabular digits and a stable width, on a track distinguishable from the surface in light and dark themes. While no objective is met and the attempt has no submission, or its latest submission waits for a review, a short hint saying so SHALL take the empty bar's place.

#### Scenario: Labelled progress
- **WHEN** `bob` opens his attempt with 2 of 3 objectives met
- **THEN** the header shows the bar and "2 of 3 objectives met"

#### Scenario: Nothing submitted
- **WHEN** `bob` opens an attempt he has not submitted yet, with 3 objectives
- **THEN** the header shows "0 of 3 objectives met" and "submit to get a review" instead of an empty bar

#### Scenario: Waiting for a review in a list
- **WHEN** the dashboard's Continue section lists an attempt with status `submitted` and nothing met
- **THEN** its row shows "0 of 3 met" and "not reviewed yet"

## MODIFIED Requirements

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
