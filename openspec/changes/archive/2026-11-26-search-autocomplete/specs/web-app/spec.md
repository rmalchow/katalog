## ADDED Requirements

### Requirement: Autocomplete control
The shared autocomplete control SHALL follow the WAI-ARIA combobox pattern with a list popup: focus SHALL stay in its text input, and the active suggestion SHALL be conveyed with `aria-activedescendant`. Suggestions SHALL be requested after typing pauses, answers to superseded requests SHALL be discarded, and the popup SHALL state when suggestions are loading, absent or unavailable. Each suggestion SHALL show the part matching the typed text highlighted and, when known, its count. The control's value SHALL change only when the user commits: choosing a suggestion, Enter, Tab on an active suggestion, leaving the input with edited text, or removing the value. Text the field does not accept SHALL NOT be committed and SHALL be replaced by the previous value. The control SHALL show a visible label and, while it holds a value, a control that removes it, and SHALL be usable with touch input.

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

## MODIFIED Requirements

### Requirement: Catalogue and search page
`/katas` SHALL list katas from the search api, passing the query text and the filters language, tool, topic, difficulty, maximum minutes, owner and, for signed-in users only, `forMe`. The search state SHALL be kept in the page URL so that a URL reproduces the results. Every filter except `forMe` SHALL be an autocomplete control: language, tool, topic, difficulty and owner SHALL suggest facet values requested with the page's other active filters, and maximum minutes SHALL suggest fixed presets. Difficulty SHALL accept only its three values and maximum minutes only whole numbers; the other filters SHALL accept free text. An active filter SHALL show its value with a control that removes it. The page SHALL say when semantic search is unavailable.

#### Scenario: Linked search
- **WHEN** a visitor opens `/katas?q=channels&language=go`
- **THEN** the page requests `/api/v1/search/katas` with `q=channels` and `language=go` and lists the results

#### Scenario: For me hidden when signed out
- **WHEN** a signed-out visitor opens `/katas`
- **THEN** no option to exclude passed katas is offered

#### Scenario: Semantic search unavailable
- **WHEN** the search answers with `semantic` `unavailable`
- **THEN** the page states that results match words only

#### Scenario: Suggestions with the other filters
- **WHEN** a visitor on `/katas?q=pool&topic=concurrency` types `g` into the language filter
- **THEN** the page requests `/api/v1/search/katas/facets` with `field=language`, `term=g` and `topic=concurrency`, without `q`, and lists the values with their counts

#### Scenario: Choosing a suggestion
- **WHEN** the visitor chooses `go` from those suggestions
- **THEN** the page navigates to `/katas?q=pool&language=go&topic=concurrency`

#### Scenario: Removing a filter
- **WHEN** a visitor on `/katas?language=go&topic=concurrency` removes the language filter
- **THEN** the page navigates to `/katas?topic=concurrency`

#### Scenario: Unaccepted difficulty
- **WHEN** a visitor types `expert` into the difficulty filter and presses Enter
- **THEN** the page does not navigate and the filter shows its previous value
