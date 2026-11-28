## MODIFIED Requirements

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
