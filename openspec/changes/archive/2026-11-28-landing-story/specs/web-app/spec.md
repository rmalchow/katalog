## ADDED Requirements

### Requirement: Home page
`/` SHALL send a signed-in user to `/dashboard`. For signed-out visitors it SHALL show, in this order: a hero with the claim, a control to browse the catalogue, sign-up while sign-up is open and otherwise sign-in and a link to the "How it works" section, the catalogue's languages each linking to the catalogue filtered by it, and an example attempt that ticks off its objectives; one "How it works" section of three steps, each with its drawing; the newest katas as kata cards with a link to the catalogue; the numbers of katas, of languages and, when the api reports one, of learners; and a closing section with the CLI install command and sign-up, or sign-in while sign-up is closed. The example SHALL be an illustration named as such to assistive technology; its ticks SHALL animate once and, when reduced motion is requested, SHALL show their end state without animating. The page SHALL render without waiting for its katas, languages or numbers; a part whose request fails or that has nothing to show SHALL be left out without an error. The top bar SHALL stay as the Application layout requirement defines it.

#### Scenario: Signed in
- **WHEN** `bob` is signed in and opens `/`
- **THEN** he is sent to `/dashboard`

#### Scenario: Sign-up open
- **WHEN** a signed-out visitor opens `/` on an instance with sign-up open
- **THEN** the hero offers "Browse katas" linking to `/katas` and "Create an account" linking to `/signup`, and the closing section offers sign-up next to the install command

#### Scenario: Sign-up closed
- **WHEN** a signed-out visitor opens `/` on an instance with sign-up closed
- **THEN** the hero offers "Browse katas", "Sign in" linking to `/signin` and "How it works", which moves to that section, and the closing section offers sign-in instead of sign-up

#### Scenario: Real katas
- **WHEN** the catalogue holds 68 katas in Go, Java and Python
- **THEN** the page shows the six newest as kata cards, "All 68 katas" linking to `/katas`, chips for Go, Java and Python, the first linking to `/katas?language=go`, and the figures 68 katas and 3 languages

#### Scenario: Few learners
- **WHEN** the api reports no learner count
- **THEN** the numbers show katas and languages only

#### Scenario: Request fails
- **WHEN** the request for the newest katas fails
- **THEN** the hero, the steps and the closing section are shown, the katas section and the katas figure are left out, and no error is shown

#### Scenario: Reduced motion
- **WHEN** a visitor whose system requests reduced motion opens `/`
- **THEN** the example attempt shows three of four objectives met at once, without animation

#### Scenario: Phone
- **WHEN** a signed-out visitor opens `/` at a viewport 390 px wide
- **THEN** the sections are stacked in one column and the page does not scroll horizontally

### Requirement: Kata cards
The shared kit SHALL provide a kata card that shows a kata's lead technology as a tile, its title as a link to the kata page covering the whole card, its owner and latest version, its summary in at most two lines, the lead technology's name, its difficulty, its first topic and its estimated minutes, with a top edge in the lead technology's colour that is neutral without one.

#### Scenario: Card
- **WHEN** a page shows the kata `katalog/go-worker-pool` as a kata card
- **THEN** the card shows the Go tile, "Worker pool with channels" linking to `/katas/katalog/go-worker-pool`, "@katalog · 1.0.0", the summary, "Go", "Intermediate", "#concurrency" and "60 min", and its top edge is in the Go colour

#### Scenario: No technology
- **WHEN** a kata card shows a kata without languages and tools
- **THEN** the tile shows the kata glyph and the top edge is neutral
