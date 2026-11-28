## Why

The signed-out home page, `/` (`frontend/projects/www/src/app/pages/home/home.ts`), tells its story twice and shows
nothing real. A visitor sees a hero card whose right half is empty, then a "How it works" row (1 Pick a kata, 2 Work
through it with your AI, 3 Submit and get feedback), then three `kt-card`s ("Take a kata", "Write a kata", "Use the
CLI") that repeat the same three steps in other words. The CLI card is taller than the other two because it holds the
install command. There are no katas on the page, no numbers and no closing call to action: a visitor who scrolls to
the end finds the install command inside the third card and nothing else.

The shaping proposal `docs/proposals/visual-identity/` decided on direction **A ("calm, with colour") plus line-art
illustrations from direction B** (owner, 2026-11-28; the mockup is `direction-ab-chosen.html`) and split the work into
four changes (`changes.html`). V1 `colour-accents` (archived as `2026-11-28-colour-accents`) brought the palette: the
warm "ember" accent (`--color-ember`, `#b93d0b` light / `#ff9a5c` dark), three difficulty tones and a tint and a
readable ink per technology, plus the components `kt-tech-tile` (a technology as a tinted tile) and `kt-difficulty`
(a toned pill with a three-dot meter). V2 `line-art-illustrations` (archived as `2026-11-28-line-art-illustrations`)
brought `<kt-illustration name="desk|pick|work|pass|empty">`, five line drawings that follow the theme. This is **V3
landing-story**: the home page rebuilt as one story, from what Katalog is to how it works, real katas, numbers and a
way in.

## What Changes

- **The signed-out home page becomes one story**, ported from section 1 of the mockup, in five bands:
  1. **Hero.** The eyebrow "Coding katas · with your AI", the claim "Learn to code by doing, with *your AI* at your
     side.", a short sub-line, the calls to action and the catalogue's languages as tinted chips ("Katas in Go,
     Java, Python …", each a link to `/katas?language=go` etc.). While sign-up is open the calls to action are
     "Browse katas" and "Create an account"; while it is closed they are "Browse katas", "Sign in" and a "How it
     works" link that scrolls to the band below. On the right, an **example attempt card** ("Worker pool with
     channels", the Go kata from `examples/katas/go-worker-pool`) ticks off its objectives one after the other in
     front of the `desk` drawing, with a "6-day streak" pill. It is an illustration, not live data.
  2. **"How it works"**: one band with the three steps, each with its drawing (`pick`, `work`, `pass`), joined by a
     dashed line.
  3. **"Fresh in the catalogue"**: the six newest katas as cards, with a link "All 68 katas →" to `/katas`.
  4. **The numbers**: katas, languages and, from 50 on, learners.
  5. **A closing band**: "Your first kata is ten minutes away.", the CLI install command with a copy control, and a
     card offering sign-up (or sign-in while sign-up is closed).
- **The old duplicate is removed**: the 1-2-3 row without drawings and the three cards.
- **A new kit component, `<kt-kata-card [kata]="k">`** in `@katalog/shared`: a kata as a card with a top edge in its
  lead technology's colour, the `kt-tech-tile`, the title linking to the kata page over the whole card, owner and
  version, a two-line summary, the language written out, the difficulty, the first topic and the estimated time. It
  is meant for the profile page's katas too (not changed here) and is shown on `/_kit`.
- **One small public read on the api**: `GET /api/v1/instance` gains `stats: {learners}`, the number of active
  accounts, but only when it is at least 50 (otherwise `null`), counted at most once every five minutes per api
  process. Katas and languages come from reads that already exist (`GET /api/v1/katas` with `offset=0` reports a
  `total`; `GET /api/v1/katas/facets?field=language` lists the languages).
- **Nothing on the page waits for these reads**: the hero, the steps and the closing band render at once; the
  languages, the katas and each number appear when their read answers and stay away when it fails.
- **The top bar is not changed**: signed out it keeps the logo, the search box, "Sign in" and the theme control,
  as the Application layout requirement says. The mockup's nav links ("Katas", "How it works", "CLI") and its
  "Create account" button in the top bar are not taken; the page itself carries those calls to action.
- **Signed-in users are still sent from `/` to `/dashboard`**, exactly as today. The spec never said so; the new
  Home page requirement now does.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: new requirements **Home page** and **Kata cards**. Before this change no requirement described `/`
  at all (checked: Application layout covers only the top bar, Dashboard only `/dashboard`, Signed-in routes only
  pages that need a user), so nothing is MODIFIED and nothing duplicated.
- `platform`: **Instance settings** (the public part carries the learner count above a threshold).

## Impact

- Backend: `backend/internal/instance/instance.go` (the `stats` object and its five-minute cache) and
  `instance_test.go`. No migration, no new table, no new endpoint, no new environment variable.
- Shared kit: `frontend/projects/shared/src/kit/data/kata-card.ts` (new) with its spec, `models.ts` (`Instance.stats`),
  `styles/_tokens.scss` (the closing band's colours) and `styles/tokens-contrast.spec.ts`.
- www: `frontend/projects/www/src/app/pages/home/` rewritten (`home.ts`, `home.spec.ts`), with two new local
  components: `example-attempt.ts` (the hero's example attempt card) and `lang-chip.ts` (a language chip); `pages/kit/`
  shows the kata card.
- admin only inherits the new tokens; CLI and MCP are not affected. No new dependency, font or image file.
