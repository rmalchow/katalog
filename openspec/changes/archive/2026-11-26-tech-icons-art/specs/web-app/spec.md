## MODIFIED Requirements

### Requirement: Technology icons
The web app SHALL recognise languages and tools through one registry that maps each recognised value and its aliases, compared case-insensitively, to a display name and a logo or generic glyph. Wherever it shows a kata's languages or tools, it SHALL show each value with its icon and display name; an unrecognised value SHALL be shown with a neutral fallback glyph and the value as written. Lists of katas and of attempts SHALL lead each row with the icon of the kata's first language, else its first tool, else the generic kata glyph. The language and tool filters of the catalogue SHALL show the icon with each suggestion and with a chosen value. Recognition SHALL affect display only: filter values, api requests and URLs SHALL carry the values unchanged. A logo SHALL be drawn in its brand colour only when that colour has a contrast ratio of at least 3:1 against every background a logo can appear on in the current theme, and otherwise in the surrounding text colour. An icon shown next to its name SHALL be hidden from assistive technology; an icon shown alone SHALL carry the name as its accessible name and tooltip. Logos SHALL be shown unmodified apart from their single fill colour; vendored multi-colour artwork SHALL be shown in its own colours and is exempt from the contrast rule. Only artwork whose licence permits use with attribution in any context SHALL be shipped. `www` SHALL serve at `/legal/logos`, linked from every page's footer, a page crediting each shipped logo and each vendored artwork with its owner, licence and source and stating that the marks belong to their owners.

#### Scenario: Alias shown with its logo
- **WHEN** a kata's manifest lists the language `golang` and a visitor opens its kata page
- **THEN** the header shows the Go gopher with the name "Go"

#### Scenario: Unknown language
- **WHEN** a kata's manifest lists the tool `cargo`, which the registry does not recognise
- **THEN** the kata page shows the neutral fallback glyph with the name "cargo"

#### Scenario: Row icon from the first tool
- **WHEN** a catalogue result lists no languages and the tools `docker` and `postgres`
- **THEN** its row leads with the Docker logo

#### Scenario: Value unchanged in the search
- **WHEN** a visitor chooses the suggestion `golang` in the language filter
- **THEN** the suggestion and the chosen value show the Go gopher and the page navigates to `/katas?language=golang`

#### Scenario: Brand colour without contrast
- **WHEN** the light theme is active and the Groovy logo, whose brand colour has less than 3:1 contrast against the light surface, is shown
- **THEN** it is drawn in the surrounding text colour, and in its brand colour after switching to the dark theme

#### Scenario: Icon alone
- **WHEN** a logo is shown without its name next to it
- **THEN** it has the role of an image with the display name as accessible name and tooltip

#### Scenario: Credits
- **WHEN** a visitor opens `/legal/logos`
- **THEN** the Rust logo is listed with its licence `CC-BY-SA-4.0` and its source, and the page makes no api request beyond those of the application shell



#### Scenario: Vendored artwork keeps its colours
- **WHEN** the Go gopher is shown in the light or the dark theme
- **THEN** it is drawn in its own colours, and `/legal/logos` credits Renée French under `CC-BY-4.0` and devicon under `MIT`
