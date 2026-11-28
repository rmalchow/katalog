## ADDED Requirements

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

## MODIFIED Requirements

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
