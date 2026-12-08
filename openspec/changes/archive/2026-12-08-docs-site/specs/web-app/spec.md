## ADDED Requirements

### Requirement: Documentation links
The footer of `www` SHALL link to the documentation site at `/docs/` as a page outside the application. The browser workbench SHALL offer a help link to the documentation of the workbench that opens in a new tab, leaving the running machine in place, and the browser setup's note on the agent's login SHALL link to the documentation's section on it.

#### Scenario: Footer
- **WHEN** a visitor opens `/katas` and follows Documentation in the footer
- **THEN** the browser loads `/docs/` from the server, not the application's not-found page

#### Scenario: Workbench help
- **WHEN** a learner in the workbench follows Help in the status bar
- **THEN** `/docs/learn/browser-workbench/` opens in a new tab and the workbench tab keeps its machine running
