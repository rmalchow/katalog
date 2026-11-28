## MODIFIED Requirements

### Requirement: Kata page
`/katas/<owner>/<name>` SHALL show the kata's public metadata, its versions and the objectives' titles and descriptions to everyone. The Overview tab SHALL begin, for drafts, published and private katas and whatever version is selected, with three sections in this order, each always shown and, when it has nothing to show, saying so: the clone command with a copy control across the full width of the content column, the kata's summary headed "Summary", and the repository's `README.md` at the selected version, at `main` for a draft, rendered and headed "README". Signed-out visitors SHALL be told in the first section that cloning needs sign-in and offered sign-in in the third, and no README or version content SHALL be requested for them. The header SHALL NOT repeat the summary. For signed-in users the Overview tab SHALL follow these sections, for a published kata, with the selected version's learner instructions when they are not the README's content, the user's own attempts at the kata, the teacher instructions and the objectives' checks, and the header SHALL offer a control that starts an attempt at the selected version and opens it. The objectives, the prerequisites and a suggested persona SHALL follow for everyone; the persona SHALL be shown as a hint, linking, when the persona exists, to the signed-in user's workspace creation page `/<handle>/workspaces/new` with that persona preselected. No other content SHALL be shown on the Overview tab. For a draft, the page SHALL be marked as a draft, SHALL have the tabs and the sidebar of a published kata and SHALL open on the Files tab at `main`. To users who may write the kata and to admins, the version control SHALL also offer versions that are `pending_check` or `held`, marked with their state, and the header SHALL show a notice for the highest such version: "Version v1.1.0 is being checked" while its check is queued or running, "Version v1.1.0 is waiting for the check: the checking service is unavailable; an admin can release it" while no check can run, and "Version v1.1.0 is held: 1 safety issue" with a link to the Settings tab; the page SHALL refresh when the version's state changes.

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

### Requirement: Kata settings tab
The kata page SHALL offer users who may write the kata a Settings tab, not versioned, after the other tabs at `/katas/<owner>/<name>/settings`. It SHALL hold, in this order: for a draft, how to clone the kata, check it with `katalog kata check` and publish its first version; a Checks section listing every version with its state, the reason a pending version waits, its check's outcome and its findings with their recommendations, rendered as the text of platform reviews, followed by the dry runs, with a control that checks `main` showing the disclosure line and the remaining dry runs, or, while kata checks are not configured, a note saying so; for a published kata, making it private, after a confirmation, or readable again; renaming the kata; and last, for a draft, a danger zone unlocked by typing the kata's name that offers deleting the draft. No other tab SHALL hold these controls. After a rename the browser SHALL show the Settings tab at the kata's new address; after a deletion it SHALL show `/katas/mine`. An api error SHALL be shown on the tab and change nothing. Other users SHALL NOT be offered the tab: for another signed-in user its address SHALL show the not-found page without the kata's header, exactly as for a kata that does not exist, and a signed-out visitor SHALL be sent to sign-in with the address as `returnTo`.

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
