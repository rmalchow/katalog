## ADDED Requirements

### Requirement: Kata short link
The kata page SHALL show the kata's short URL in its header with a control that copies it, for drafts and published katas alike.

#### Scenario: Copy the short link
- **WHEN** a visitor opens `/katas/alice/go-worker-pool`, whose short URL is `https://www.katalog.acmealias.org/k/7m3q9xk2`, and activates the copy control
- **THEN** the clipboard holds `https://www.katalog.acmealias.org/k/7m3q9xk2` and the control confirms the copy

#### Scenario: Files tab
- **WHEN** a signed-in user has the Files tab of the kata open
- **THEN** the header still shows the short URL
