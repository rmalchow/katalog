## Context

`/` in `www` is the signed-out home page. The route in `frontend/projects/www/src/app/app.routes.ts` sends a signed-in
user to `/dashboard` (a `canActivate` guard that returns `createUrlTree(['/dashboard'])` when `Session.me()` is set)
and otherwise loads `HomePage` from `pages/home/home.ts`. Today that page is three blocks:

```
┌ hero card ──────────────────────────────────────┐
│ KATALOG DEV                                     │
│ Learn to code by doing, with your AI at your    │   right half: empty
│ side.   [Browse katas] [Create an account]      │
└─────────────────────────────────────────────────┘
How it works   ① Pick a kata  ② Work through it  ③ Submit and get feedback
┌ Take a kata ┐ ┌ Write a kata ┐ ┌ Use the CLI          ┐
│ …           │ │ …            │ │ … $ curl … | sh  [⧉] │  (taller)
└─────────────┘ └──────────────┘ └──────────────────────┘
```

The cards repeat the steps, nothing on the page is real (no kata, no number) and the only install hint is inside the
third card. The visual-identity proposal (`docs/proposals/visual-identity/`, no authority, but the owner's decisions
are recorded there) chose direction A plus B's line art and mocked the new landing page in section 1 of
`direction-ab-chosen.html`. This change ports that section and the mockup's kata card (section 2).

What already exists from the two earlier changes of the split:

- **V1 colour-accents**: the warm second accent "ember" (`--color-ember`, `--color-ember-subtle`, `--color-on-ember`;
  `ktAction tone="ember"`), difficulty tones (`--tone-beginner`, `--tone-intermediate`, `--tone-advanced` and their
  `-bg`), a per-technology accent derived at run time (`kit/tech/tech-accent.ts`: for the value `go` it yields a
  `hue` for decoration, a pale `tint` and an `ink` that reads on the tint at ≥ 4.6:1, bound as `--tech-hue`,
  `--tech-tint`, `--tech-ink` through `TECH_ACCENT_HOST`), `<kt-tech-tile>` and `<kt-difficulty>`.
- **V2 line-art-illustrations**: `<kt-illustration name="desk|pick|work|pass|empty">`, decorative inline SVG whose line
  is `--la-line` (`#3b434e` light, `#c6ccd5` dark).

## Goals / Non-Goals

**Goals**

- One story from top to bottom: what Katalog is → how it works → real katas → numbers → install / sign up.
- Real content where it exists: the newest katas, the catalogue's languages, live counts.
- A reusable kata card in the kit.
- Nothing waits: the page is useful before, and without, any of its reads.
- The four open questions that `changes.html` gives this change are settled (see Decisions 2, 3, 6).

**Non-Goals**

- The profile page's katas as cards (the card is ready for it; the profile is not touched).
- The top bar (kept, Decision 2).
- The animated terminal hero of direction C (a later option, Decision 3).
- A count of passed attempts (Decision 6).

## Decisions

### 1. Five bands in one frame

The page is one rounded container (the mockup's "screen": `--color-border`, `--radius-l`, `overflow: hidden`) holding
five full-width bands, each separated by a 1px border:

| Band | Background | Content |
|---|---|---|
| hero | `--color-surface` with a soft radial wash of `--color-primary-subtle` top right | eyebrow, h1, sub-line, calls to action, language chips; on the right the `desk` drawing with the example attempt card and a streak pill |
| how | `--color-band-tinted` (new token, `#eef3fa` light, `#121a26` dark) | h2 "How it works", lede, three steps on a dashed line, each with a card holding its drawing |
| strip | `--color-surface` | h2 "Fresh in the catalogue", lede, "All 68 katas →", a grid of up to six `kt-kata-card`s |
| numbers | `--color-surface` | up to three figures side by side |
| closing | a gradient `--color-promo-start` → `--color-promo-mid` → `--color-promo-end` (`#0b5cad` → `#0a3f7a` → `#3b2a6e`, the same in both themes) | h2, a line of text, the install command, and a sign-up (or sign-in) card |

The frame keeps the page inside the shell's normal content column (`main` is at most `--content-max-width` wide), so
the shell needs no new layout. Under 40rem the frame bleeds to the screen edge (negative margins equal to `main`'s
16px padding, no radius, no side borders), so a phone does not get a box inside a box; each band then has 16px of
side padding, the gutter the rest of the app uses. Under 62.5rem (the mockup's 1000px) the hero and the closing band
stack into one column and the kata grid has two columns; under 45rem (720px) the steps stack vertically with the
dashed line running down the numbers, the grid has one column and the drawing in the hero moves above the card.

*Rejected:* a new full-bleed shell layout (`data: { layout: 'landing' }`) with bands across the whole window, as on
many marketing sites. It would need a change to `kit/shell/shell.scss` and to the Application layout requirement for
one page, and the mockup itself shows the bands inside a frame.

### 2. Calls to action, and the top bar stays as it is

The signed-out top bar keeps exactly the logo linking to `/`, the search box, "Sign in" and the theme control
(Application layout requirement, unchanged). The mockup put "Katas", "How it works", "CLI" and a "Create account"
button there; that would have needed the Application layout requirement extended for one page, and the page itself
now repeats its calls to action twice (hero and closing band), so the top bar does not need them. **Owner default,
overturnable**: if the owner wants nav links on the landing page, that is a later change to Application layout.

The calls to action depend on whether sign-up is open, read from `InstanceInfo.instance()` (loaded once at start from
`GET /api/v1/instance`): open means `passwordAuth && selfSignup`, as before.

| | sign-up open | sign-up closed |
|---|---|---|
| hero | **Browse katas** (primary, `/katas`) · Create an account (`/signup`) | **Browse katas** · Sign in (`/signin`) · How it works (text link, scrolls to the band) |
| closing card | "Create your account" · **Create an account** (ember) · "Already have an account? Sign in" | "Sign in to start" · **Sign in** (ember) · "New here? See how it works" |

The old page deliberately had no sign-in link ("Sign-in lives in the top bar only"). The brief for this change asks for
sign-in on the page while sign-up is closed, because then the page would otherwise offer nothing but browsing; the
top bar's "Sign in" stays. "How it works" scrolls in place and moves focus to the band's heading (the old page's
`toHow`, kept: the app does not use router fragments, and the shell would move focus to the h1 after a navigation).

The mockup's closing card had a second line "Know something worth teaching? Write a kata". It is not taken: there is
no signed-out page for writing a kata to link to; the alternative line is sign-in (open) or "How it works" (closed).

### 3. The example attempt card ticks once; the terminal is a later option

The hero's right half is the mockup's "live element": an attempt card in front of the `desk` drawing. It is **an
illustration with fixed content**, not a real attempt: "Worker pool with channels" (Go tile, "Your attempt · 1.0.0 ·
started 40 min ago"), a progress bar, four objectives, a line from "Your agent" and a footer `go test ./...` /
`ok · 3 of 4 objectives`, plus a "6-day streak" pill. The first three objective titles are the real ones of
`examples/katas/go-worker-pool/katalog.yaml` ("At most N jobs run at the same time", "Every job produces exactly one
result") plus the mockup's "Errors are reported, not swallowed"; the fourth, "Cancellation stops the pool without
leaks" (real), stays open.

**Animation.** On load the first objective is already met; the second and third tick at 1.2 s and 2.4 s and the bar
grows from 25 % to 50 % and 75 % in step. Then it stops at the end state that the footer states: three of four. The
mockup looped this every seven seconds; a loop is not taken, because content that moves for more than five seconds on
its own needs a pause control (WCAG 2.2.2), and a page that keeps re-ticking reads as a busy advert. **Reduced
motion**: the base CSS *is* the end state; the animation runs `from` the unticked look with `animation-fill-mode:
backwards` (so during its delay an objective shows unticked). Under `prefers-reduced-motion: reduce` the component sets
`animation: none`, which leaves the base, i.e. the end state, with no flash. (The kit's global reduced-motion rule in
`_base.scss` only shortens durations to 0.01 ms and keeps delays, so it alone would show the unticked look for up to
2.4 s.)

**Accessibility.** The whole element (`pages/home/example-attempt.ts`, its own component so that the home page's
styles stay within the 8 kB component-style budget) has `role="figure"` and is named by a caption, hidden from view, that says "Example: an attempt at the
Go kata Worker pool with channels, with 3 of 4 objectives met and a 6-day streak". Its visible parts are hidden from
assistive technology, so a screen reader reads one sentence instead of a half-animated checklist.

*Later option, not now:* direction C's animated terminal (typing `katalog start go-worker-pool`, the agent and learner
talking, `go test`, `katalog submit`). It explains the product well, but would be a new kit component with its own
motion and pause design. The figure has one slot; swapping it later touches only the hero.

### 4. "How it works" carries the drawings

One band, three steps, each with the mockup's copy and the V2 drawing inside a small card:

1. **Pick a kata**: "A small, focused lesson: a language feature, a tool, a pattern. Or write your own and share
   it." (`pick`)
2. **Work through it with your AI**: "Katalog sets up a workspace for your attempt; your AI coding tool guides you and
   explains as it goes." (`work`)
3. **Submit, get reviewed**: "Tests decide when you pass. An AI or a human reviews your code; your progress adds up."
   (`pass`)

The numbers sit in circles on a dashed line (`--color-border-strong` at half opacity); the third circle is in
`--tone-ok`. The steps are an `<ol>` and the circles are `aria-hidden`, so the order is told once. The drawings are
decorative (V2), 120px high, inside cards on `--color-surface`; the line reaches 10.0:1 there, and 9.0:1 (light) and
10.8:1 (dark) on the band itself.

### 5. `kt-kata-card` is a kit component; the row stays a www component

```html
<kt-kata-card [kata]="k" />
```

renders (for `katalog/go-worker-pool`):

```
┌▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀┐  4px top edge in the Go hue (--tech-hue)
│ [Go]  Worker pool with channels     │  kt-tech-tile · h3 with the link, stretched over the card
│       @katalog · 1.0.0              │
│ Process a batch of jobs with a      │  summary, two lines at most
│ fixed number of goroutines, keep …  │
│ ●●○ Intermediate  Go  #concurrency   ~60 min │
└─────────────────────────────────────┘
```

- It lives in `frontend/projects/shared/src/kit/data/kata-card.ts` and is exported from `@katalog/shared`, so the
  profile page (also `www`) and anything else can use it; it takes any object with the `KataSummary` fields it reads.
- The whole card is one link (the title's `::after` is stretched over the card, as in `kt-kata-head`). The owner is
  plain text: a second link inside the card would be a nested interactive target.
- The heading is an `h3`: on the home page it sits under the band's `h2`, and the profile's sections are `h2`s too.
- **The language is written out** in the meta line ("Go"), because the tile is decorative and colour alone must not
  carry it (Theme and accessibility). Unknown technologies get the tile's monogram and the value as written; a kata
  without languages or tools gets the neutral kata glyph, a neutral top edge, and no language text.
- The first topic is shown (`#concurrency`), not all: the card is a teaser; the catalogue row shows up to four tags.
- Hover lifts it by 2px with `--shadow-2`; under reduced motion the kit's global rule removes the transition.

*Rejected:* using `kt-kata-row` (`www/src/app/lists/kata-row.ts`) on the landing page. Rows are built for dense lists
with stars and attempt counts in an end column; the landing page wants a grid of teasers. *Rejected:* moving
`kt-kata-head` into the kit to share it: the card's layout differs (tile beside the title, meta at the bottom), and the
head's owner link would have to be switched off anyway.

### 6. Numbers: two live reads that exist, one new aggregate with a threshold

The mockup shows "68 katas · 6 languages & tools · 142 learners · 1,904 attempts passed". The page shows:

| Figure | Source | Shown when |
|---|---|---|
| katas | `total` of `GET /api/v1/katas?offset=0&limit=6` (the same request that fetches the six newest katas; `total` is reported only when `offset` is sent) | the read succeeds and the total is above 0 |
| languages | the number of values of `GET /api/v1/katas/facets?field=language&limit=50` (the same request gives the hero's chips: the six with most katas) | the read succeeds and there is at least one |
| learners | `stats.learners` of `GET /api/v1/instance` | the api sends a number (only from 50 on) |

Each figure is in its own colour from the existing tokens (katas `--color-primary`, languages `--tone-advanced`,
learners `--color-ember`), all ≥ 4.5:1 on the surface in both themes. The label states each figure, so the colour
carries nothing alone.

**The learner count.** It is the number of accounts with `status = 'active'` (pending and disabled accounts are not
learners; admins are counted, they are people who can take katas too). The api answers it inside the public instance
object:

```json
GET /api/v1/instance
{ "name": "Katalog", "passwordAuth": true, "selfSignup": true, …,
  "urls": { "public": "https://www.katalog.acmealias.org", "admin": "https://www.katalog.acmealias.org/admin" },
  "stats": { "learners": 142 } }
```

and `"stats": { "learners": null }` while fewer than 50 accounts are active. **Owner default, overturnable**: the
threshold 50 is the constant `instance.LearnerThreshold` in `backend/internal/instance/instance.go`; showing a small
number ("7 learners") early on reads as an empty room, which is why the proposal asked for a threshold.

- *Why on `GET /api/v1/instance`:* the Instance settings requirement already defines it as the public, unauthenticated
  description of the instance; `www` loads it once at start (`InstanceInfo`), so the home page needs no extra request.
  The platform spec's only constraint is that secrets are not instance settings; an aggregate count is not a secret
  and not a setting, so the requirement gains one sentence about the public part.
- *Why the threshold is applied by the api, not by the page:* then a count below 50 never leaves the server. The
  page cannot show a number it does not get, and nobody can read "7" off the JSON.
- *Why a cache:* `/api/v1/instance` is requested on every app start by every visitor and by `admin`. The count is a
  `SELECT count(*) FROM users WHERE status = 'active'`, cheap but not free; the api keeps the last answer in memory for
  five minutes (`statsTTL`) per process. A failed count is logged, answered as `null` and not cached, so the next
  request tries again. Several api replicas each keep their own copy; the numbers may differ by a few minutes'
  sign-ups, which is fine for a landing page.
- *Aggregate only:* the object carries one integer. No handles, no per-user data, no time series.

*Rejected:* a separate `GET /api/v1/stats`. It would be a new route, a new spec requirement and a second request on
the home page for one integer. *Rejected:* counting distinct users with at least one attempt ("real" learners). Closer
to the word, but a join over `attempts` on every cache refresh, and a number that a fresh instance with a handful of
testers would not reach for a long time; the owner can switch the definition later without changing the JSON.
*Rejected for now:* "attempts passed". `changes.html` lists it as optional; it would need its own threshold and
wording, and three figures fill the band. It can be added as `stats.attemptsPassed` without breaking clients.
*Rejected:* an exact count without a cache. Nothing on the page needs to be current to the second.

### 7. Reads never block the page and fail silently

`HomePage` starts both kata reads in its constructor with `Promise.allSettled`. The hero, the steps and the closing
band are rendered from static text and `InstanceInfo`, so they are on screen at once. Each read fills one signal:

- the list read fills the newest katas and the katas total; while it is pending or when it fails, the "Fresh in the
  catalogue" band is not rendered and the katas figure is left out; when it succeeds with no katas, the band and the
  figure are left out too ("0 katas" is not a selling point);
- the facet read fills the languages; failing or empty, the hero's "Katas in" row and the languages figure are left
  out;
- the numbers band is rendered only when at least one figure is there, and its columns follow the number of figures.

No error message is shown for these reads: the page is a landing page, and each part it leaves out is decoration on
top of a complete story. No loading placeholders either, so nothing jumps from a skeleton into a different size; the
band simply appears below the steps.

### 8. Two token groups for the bands

Added to `frontend/projects/shared/src/styles/_tokens.scss`:

- `--color-band-tinted`: `#eef3fa` light, `#121a26` dark (the mockup's `--band`). `--color-band-bg` exists but is a
  neutral gray (`gray-100`), which loses the mockup's cool tint. Text on it: text 15.7 / 14.4, muted 6.2 / 6.9; the
  line art 9.0 / 10.8.
- `--color-promo-start`, `--color-promo-mid`, `--color-promo-end`, `--color-promo-text` (`#fff`) and
  `--color-promo-muted` (`#d6e4f5`): the closing band, the same in both themes, defined once in the light set (the
  dark set does not override them, so they keep their value). White reaches 6.7 / 10.5 / 12.0 on the three stops,
  `#d6e4f5` 5.2 / 8.1 / 9.3.

`styles/tokens-contrast.spec.ts` gets these pairs. The install command in the closing band is the kit's
`kt-copy-command` inside a wrapper with `data-theme-scope="dark"`: the existing scope mechanism renders it with the
dark theme's tokens (sunken `#1b2027`, text `#e6e9ee`) whatever the page's theme is, so no copy-command colours are
hard-coded. The sign-up card is `--color-surface` with `--color-text`: white in the light theme like the mockup, dark
in the dark theme (the mockup kept it white, which glares on a dark page).

### 9. Signed-in users: unchanged

The route guard that sends a signed-in user from `/` to `/dashboard` stays as it is. No requirement stated it; the new
Home page requirement states it as current behaviour, so the redirect is now specified rather than changed.

## Risks / Trade-offs

- **The example card is not real data.** A visitor could take "6-day streak" or "3 of 4 objectives" for someone's
  actual progress. Mitigated by the wording "Your attempt", the caption for assistive technology, and its position as
  a picture next to the claim. → If it confuses, label it "Example" visibly.
- **The language chips and the newest katas depend on the catalogue.** A fresh instance with no katas shows the
  story without them; that is a shorter page, not a broken one.
- **Learner count definition.** "Active accounts" includes people who registered and never started. → Decision 6
  records the alternative; switching changes only the SQL.
- **Unverified in this pass.** By owner instruction no unit, e2e or screenshot run was made; only the builds were run.

## Migration Plan

None: no data change. Older `www` builds ignore the new `stats` field; the new `www` treats a missing `stats` (older
api) as "no learner count".

## Open Questions

None left for this change. The owner defaults recorded above (threshold 50 on active accounts, top bar unchanged,
attempt card as the hero with the terminal later) can each be overturned by a later change.

## Deviations

From the mockup and `changes.html`:

- The ticks run once and stop at 3 of 4 instead of looping (Decision 3).
- No nav links or "Create account" in the top bar (Decision 2, owner default).
- No "Write a kata" line in the closing card; no "attempts passed" figure (Decisions 2, 6).
- The sign-up card follows the theme instead of staying white (Decision 8).
- `changes.html` puts the "How it works" link for a closed sign-up in the closing band; it is in both the hero (as the
  brief asks) and the closing card.
