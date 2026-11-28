## MODIFIED Requirements

### Requirement: Platform reviews on the attempt page
On the attempt page, a `server_ai` review SHALL be shown as a platform review card naming the model label, with trust, verdict and whether it decides, the summary, per objective its result and comment, per check its text, result, reasoning and evidence as path and lines, the recommendations ordered by priority, the confidence with a suggestion to request a human review when it is `low`, for an escalated review that the first reviewer, named by its model, was not sure and the review was made again by the escalation model, and a notice for each flag. On the latest submission the learner SHALL be offered, while the instance's `ai.reviews` is not `off`, a control that requests a platform review, with one line under it naming the provider and model and linking to `/legal/ai`; while `ai.reviews` is `off` the control SHALL be absent and the learner SHALL be told that platform AI reviews are not enabled on the instance. While a platform review of a submission is queued or running the submission SHALL show that state; a failed one SHALL show its error and SHALL offer requesting again when allowed. A refused request SHALL show a text per error code. A passed attempt SHALL show its pass trust. The page SHALL refresh on `ai.job.updated` for its attempt, keeping entered input.

#### Scenario: Request with disclosure
- **WHEN** `bob` opens his attempt on an instance with `ai.reviews` `on_request`, provider `OpenRouter` and review model `anthropic/claude-sonnet-5.5`
- **THEN** the latest submission offers "Request a platform review" with a line naming `anthropic/claude-sonnet-5.5` via OpenRouter and linking to `/legal/ai`

#### Scenario: Reviews off
- **WHEN** `bob` opens his attempt on an instance with `ai.reviews` `off`
- **THEN** no request control is shown and the page says that platform AI reviews are not enabled on this instance

#### Scenario: Review arrives live
- **WHEN** `bob` requested a platform review and keeps the page open
- **THEN** the submission shows the review as queued, then running, then the platform review card without a reload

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

### Requirement: Kata settings tab
The kata page SHALL offer users who may write the kata a Settings tab, not versioned, after the other tabs at `/katas/<owner>/<name>/settings`. It SHALL hold, in this order: for a draft, how to clone the kata, check it with `katalog kata check` and publish its first version; a Checks section listing every version with its state, the reason a pending version waits, its check's outcome, for an escalated check the model and confidence of the first answer, and its findings with their recommendations, rendered as the text of platform reviews, followed by the dry runs, with a control that checks `main` showing the disclosure line and the remaining dry runs, or, while kata checks are not configured, a note saying so; for a published kata, making it private, after a confirmation, or readable again; renaming the kata; and last, for a draft, a danger zone unlocked by typing the kata's name that offers deleting the draft. No other tab SHALL hold these controls. After a rename the browser SHALL show the Settings tab at the kata's new address; after a deletion it SHALL show `/katas/mine`. An api error SHALL be shown on the tab and change nothing. Other users SHALL NOT be offered the tab: for another signed-in user its address SHALL show the not-found page without the kata's header, exactly as for a kata that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo`.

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
