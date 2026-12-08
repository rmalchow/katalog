# docs-site Specification

## Purpose
TBD - created by archiving change docs-site. Update Purpose after archive.
## Requirements
### Requirement: Documentation site
Katalog SHALL have a static documentation site for learners and kata authors, built from Markdown pages in the repository, served under `/docs/` on the www host. Every page SHALL list the site's sections in its navigation and link back to the web app. The site SHALL use the web app's design tokens and self-hosted fonts and SHALL follow the theme chosen in the web app, else the system's light or dark preference. An unknown path under `/docs/` SHALL be answered with status 404 and the site's own not-found page, and `/docs` SHALL redirect to `/docs/`.

#### Scenario: Overview
- **WHEN** a signed-out visitor opens `https://www.<domain>/docs/`
- **THEN** the overview lists the sections Learning, Writing katas and About and links to `/`

#### Scenario: Theme from the app
- **WHEN** a learner who chose Dark in the web app's user menu opens `/docs/learn/how-it-works/` on a system set to light
- **THEN** the page is shown in the dark theme

#### Scenario: Unknown page
- **WHEN** a browser requests `/docs/no-such-page/`
- **THEN** it receives status 404 and the site's not-found page, which links to `/docs/`

### Requirement: Documentation content contract
Each page SHALL be one Markdown file `docs/<section>/<slug>.md` with a title, a description and an order, the slug being a lowercase file name. Screenshots SHALL be files of the site's own image folder. Statements about Katalog's behaviour SHALL match the current specs and code.

#### Scenario: New page
- **WHEN** an author adds `docs/learn/offline.md` with title, description and order 6
- **THEN** the build publishes `/docs/learn/offline/`, listed sixth in the Learning section

#### Scenario: Missing front matter
- **WHEN** a page lacks `description`
- **THEN** the build fails naming the file

### Requirement: Documentation build checks
The site's build SHALL fail when a link or image to a path under `/docs/` does not resolve to a built page, heading or file, and when a built page contains an inline style or an inline script or a built stylesheet a `data:` URL. `development/dev ui-check` and CI SHALL run that build.

#### Scenario: Broken link
- **WHEN** a page links to `/docs/learn/browser-workbench/#no-such-heading`
- **THEN** the build fails listing that page and link

#### Scenario: Inline style
- **WHEN** a page renders an element with a `style` attribute
- **THEN** the build fails naming the page

#### Scenario: Inlined font
- **WHEN** the bundler inlines a font file into a stylesheet as a `data:` URL
- **THEN** the build fails naming the stylesheet

### Requirement: Documentation serving
The web image SHALL serve the built site under `/docs/` with a Content-Security-Policy that allows scripts, styles, images and fonts only from the site's own origin and nothing inline, and with the same cross-origin isolation headers as the web app's pages. Files whose names carry a content hash SHALL be cacheable as immutable; pages SHALL be revalidated.

#### Scenario: Headers
- **WHEN** a browser requests `/docs/learn/browser-workbench/` from the production stack
- **THEN** the response carries `Content-Security-Policy` without `unsafe-inline`, `Cross-Origin-Opener-Policy: same-origin` and `Cross-Origin-Embedder-Policy: credentialless`, and the page is cross-origin isolated

### Requirement: Documentation development serving
On the development stack the site SHALL be served by its development server with live reload at `https://www.<domain>/docs/` and on the browser-automation host, with every path of that server, its reload socket included, below `/docs/`.

#### Scenario: Live reload
- **WHEN** the stack is up and `docs/learn/how-it-works.md` is edited
- **THEN** an open `https://www.<domain>/docs/learn/how-it-works/` shows the change without a manual reload, and the web app on the same host keeps working

