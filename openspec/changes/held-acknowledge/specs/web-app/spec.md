## MODIFIED Requirements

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
