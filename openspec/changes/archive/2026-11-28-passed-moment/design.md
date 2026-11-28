## Context

`/attempts/<id>` in `www` is the attempt page (`frontend/projects/www/src/app/pages/attempt/attempt.ts` and
`attempt.html`). It loads `GET /api/v1/attempts/<id>` (an `AttemptDetail`: the kata with its title, languages,
topics and estimated minutes from the attempted version's manifest, the status, `progress: {met, total}`,
`startedAt`, `passedAt`, the objectives and every submission with its reviews and review request) and subscribes
to the live events `attempt.updated`, `submission.created`, `review.posted`, `review.requested` and
`review.request.withdrawn` for its attempt; each one triggers a quiet refetch that keeps what is on screen (the
requirement "Live updates"). Today, when `bob`'s attempt passes, that refetch flips the status badge from
"Submitted" to "Passed" and fills the progress bar. That is the whole moment.

Section 5 of the chosen mockup (`docs/proposals/visual-identity/direction-ab-chosen.html`) shows what it should be:

```
┌──────────────────────────── 4px green top edge ───────────────────────────┐
│          ▪                     ●            ●                 ▪            │  sparks (six, decorative)
│                           ( rosette, pass )                                │
│        ▪              Passed. Worker pool with channels            ▪       │  "Passed." in green
│                All four objectives met on your second submission.          │
│        ┌─────────┐   ┌──────────┐   ┌─────────────┐                        │
│        │  4/4    │   │  52 min  │   │  7 days     │  ← ember               │
│        │objectives│  │ practice │   │ streak, +1  │                        │
│        └─────────┘   └──────────┘   └─────────────┘                        │
│        #concurrency  #channels  #goroutines  #context   (Go tint/ink)      │
│        [Request a review]   [Next: The Lookup That Never Hung Up]          │
└────────────────────────────────────────────────────────────────────────────┘
```

What the earlier changes of the split provide:

- **V1 colour-accents**: `--color-ember` (`#b93d0b` light, `#ff9a5c` dark), the `flame` icon, `--tone-ok`
  (the green of "Passed"), and the per-technology accent: `techAccent(() => 'go')` yields `{hue, tint, ink}` for
  the theme, bound by `TECH_ACCENT_HOST` as `--tech-hue`, `--tech-tint`, `--tech-ink` on a component's host.
- **V2 line-art-illustrations**: `<kt-illustration name="pass">`, the mockup's rosette as inline SVG in
  `--la-line`, `aria-hidden`.

## Goals / Non-Goals

**Goals**

- Make passing feel like an event: the rosette, the title, what was achieved and what to do next.
- Use only data the page has or can get from reads that already exist; leave out what is not available.
- Calm and accessible: no motion under reduced motion, a polite announcement, focus left alone.
- Big once, small afterwards: the full panel the first time per attempt, a one-line banner after.

**Non-Goals**

- Any api change (no new field, endpoint or event).
- A celebration for anyone but the learner (the kata author reviewing `bob`'s attempt sees the status badge as
  before).
- Recommendations beyond "a popular kata in the same technology you have not passed".
- Changing the dashboard, the attempts list or any other page.

## Decisions

### 1. A presentational kit component; the page owns data, actions and memory

`<kt-passed>` lives in `frontend/projects/shared/src/kit/data/passed.ts`, next to `kt-kata-card`. It reads only
inputs and never calls the api:

```html
<kt-passed heading="Worker pool with channels" [met]="3" [total]="3" [submissions]="2" [minutes]="60"
           [streak]="{ days: 7, today: true }" [topics]="['concurrency', 'channels']" tech="go"
           [announce]="true" [(expanded)]="passedExpanded">
  <button ktAction actions tone="primary" icon="agent" (click)="openRequest()">Request a review</button>
  <a ktAction actions icon="kata" [routerLink]="['/katas', 'katalog', 'go-rate-limiter']">Next: The rate limiter</a>
</kt-passed>
```

- The **actions are projected** (`<ng-content select="[actions]">`): what "Request a review" does and where "next"
  points are attempt-page business, not kit business. In the collapsed state the slot is not rendered.
- `expanded` is a **two-way model**: the page decides the initial state (Decision 2), the component's toggle
  changes it, the page sees the change and reads the extras on first expansion (Decision 6).
- `minutes`, `streak` and `topics` are optional and their parts disappear when empty; `tech` (the lead
  technology, `leadTech(kata)`: first language, else first tool) only colours the topic pills, falling back to
  `--color-primary-subtle` / `--color-primary`.
- The sentence is a pure exported function, `passedSentence(met, total, submissions)`:
  `(3, 3, 2)` → "All three objectives met on your second submission.", `(1, 1, 1)` → "The objective met on your
  first submission.", `(14, 14, 12)` → "All 14 objectives met after 12 submissions." Numbers up to twelve and
  ordinals up to tenth are words, as in the mockup.

Placement: the page renders it inside `@if (a)` directly after the error alert, above the attempt's property grid,
only when `attempt.status === 'passed'` and the viewer is the learner (`isLearner()`).

*Rejected:* a page-local component in `pages/attempt/`. The proposal names `kt-passed` as a kit entity, `/_kit`
must show every shared component in its states, and a later "you passed" on the dashboard or in the CLI's web
hand-off can reuse it. *Rejected:* letting the component fetch its own streak and next kata. Kit components in
this repo do not call the api (compare `kt-kata-card`, `kt-stat`), which keeps them demo-able on `/_kit` without
a backend (the Component demo page requirement says `/_kit` makes no api request).

### 2. "Seen once" lives in localStorage, per attempt id (owner default)

`changes.html` left one question to this change: where is "seen once" remembered — per browser, or on the attempt?
The owner did not answer; the default chosen with the brief is **per browser**:

- Key `katalog.passed-seen.<attempt id>` (the same `katalog.` prefix as the theme's `katalog.theme`), value `"1"`.
  Example: `katalog.passed-seen.0b6f2c1e-4a1d-4c55-9b3e-6f1d2a7c9e10`.
- The helpers in `pages/attempt/passed-moment.ts` (`passedSeen(id)`, `markPassedSeen(id)`) wrap every access in
  `try`/`catch`. A browser that blocks storage (Safari private mode, a locked-down profile) or a user who clears
  site data simply sees the expanded panel again. That is harmless: the worst case is seeing the celebration twice.
- **When it is written.** The page marks the attempt as seen at the moment it shows the panel expanded, not when the
  learner collapses it. So the walkthrough is:

  1. `bob` has `go-worker-pool-1` open; his agent's review meets the last objective; `attempt.updated` arrives; the
     refetch returns `status: "passed"`. The page sees `passedShown()` become true for an id it has not set up yet,
     finds no key, sets `passedExpanded = true`, writes the key. The panel appears expanded.
  2. He reloads, or comes back tomorrow from "My attempts": the key is there, `passedExpanded = false`, he sees the
     one-line banner "✓ Passed. Worker pool with channels [Show details]".
  3. He clicks "Show details": the panel expands again (no announcement, Decision 3), the key stays.
  4. On his laptop, where he never opened the attempt, the panel is expanded once more.

- The initial state is decided once per attempt per page instance (`passedFor` holds the attempt id it was set up
  for), so a later live refetch of the same passed attempt (say `review.posted` from a human reviewer) does not
  re-expand a panel the learner collapsed.

*Rejected (and the alternative the owner can choose instead):* **a field on the attempt**, e.g. a nullable
`passed_seen_at` column on `attempts`, sent as `passedSeenAt` in `AttemptDetail` and set by a new
`POST /api/v1/attempts/<id>/passed-seen`. It would follow the learner across devices (step 4 above would show the
banner). It costs a migration, an endpoint with its own authorisation (only the learner), a spec change in the
attempts capability, and an extra request on every first view; and the state it stores is purely presentational.
Switching later is cheap: replace the two helpers with the api call and the field.
*Rejected:* `sessionStorage` (the moment would come back on every new tab). *Rejected:* keying per user as well
(`katalog.passed-seen.<handle>.<id>`): attempt ids are UUIDs, unique across users, and only the learner sees the
panel.

### 3. Announced politely, focus left alone

- The component keeps a visually hidden `<p role="status">` (implicitly `aria-live="polite"`) **always in the DOM**,
  empty at first. When it was created expanded and `announce` is true, it fills the text 100 ms after its first
  render: "Kata passed: Worker pool with channels. All three objectives met on your second submission." Screen
  readers announce changes to a live region that already exists; a region inserted together with its text is often
  not announced, hence the empty start and the short delay.
- The page passes `announce` true only when it opened the panel expanded on its own (first time per attempt).
  Reopening it through "Show details" is the learner's own action, and the expanded content right under the
  focused toggle speaks for itself.
- Focus never moves. The toggle is a `kt-action kind="text"` button with `aria-expanded` and `aria-controls`.
  "Request a review" moves focus only because the learner pressed it (Decision 7).
- The expanded heading is an `<h2>` ("Passed. Worker pool with channels"), so a screen reader user browsing by
  headings finds it right after the page's `<h1>`.

*Rejected:* `role="alert"` / `aria-live="assertive"`: it interrupts whatever is being read, for good news that can
wait. *Rejected:* moving focus to the panel's heading when it appears: a live update must not yank focus away from
whatever the learner is doing (they may be reading a review or typing in a field). *Rejected:* a modal dialog or a
full-screen overlay (B's confetti direction): it steals focus and blocks the page, and the moment would need a
dismissal step on every first visit.

### 4. Sparks drift once; nothing moves under reduced motion

The mockup's six sparks (8×8 px squares and dots, `position: absolute` at the same percentages: 12 %/18 %,
22 %/60 %, right 14 %/22 %, right 20 %/66 %, 30 %/10 %, right 32 %/8 %) loop forever
(`animation: drift 3.5s ease-in-out infinite alternate`). Here each one plays **once**: it fades in from 12 px lower
and drifts to `translateY(-10px) rotate(40deg)` over 2.4 s, with the mockup's delays (0 to 1.4 s), and stays there
(`animation-fill-mode: both`). A looping animation next to text is a distraction (WCAG 2.2.2 asks for a way to stop
anything that moves for more than five seconds), and "once" is what the proposal asked for.

Under `prefers-reduced-motion: reduce` the component sets `animation: none` on the sparks and puts them straight in
their end position, so they are shown, not moved. (The global rule in `_base.scss` would already shorten the
animation to 0.01 ms; the explicit rule makes the intent visible and does not depend on it.)

Colours: the mockup used raw brand colours (`--go`, `--hcl`, `--java`). The kit has no such tokens, so the sparks
use existing ones of similar spread: `--color-ember`, `--chart-3` (teal), `--color-primary`, `--tone-advanced`
(violet), `--tone-ok`, `--chart-4` (amber). They are decorative (`aria-hidden`) and carry no text, so no contrast
requirement applies. They render only in the expanded state.

### 5. What each part shows, and where it comes from

| Part | Source | Example | Left out when |
|---|---|---|---|
| rosette, "Passed.", title | `kata.title` | Worker pool with channels | never |
| sentence | `progress`, `submissionCount` | All three objectives met on your second submission. | never |
| objectives | `progress.met` / `progress.total` | 3/3 objectives | never |
| practice | `kata.estimatedMinutes` | ~60 min practice (estimated) | absent or 0 |
| streak | `GET /api/v1/users/bob/activity?tz=Europe%2FBerlin` → `streaks.current` | 🔥 7 days streak, +1 today | read fails, or the streak is 0 |
| topics | `kata.topics` | #concurrency #channels | none |
| Request a review | the page's existing `canRequest(latest)` | — | not requestable (Decision 7) |
| next kata | one search (Decision 6) | Next: The rate limiter | — (falls back to "Browse katas") |

- **Practice time is the estimate, labelled as such.** The api records no time spent on an attempt. The dashboard
  already shows "estimated practice time" as the sum of `estimatedMinutes` of passed katas
  (`backend/internal/attempts/activity.go`, `cover`), so this panel shows that kata's share of the same figure, as
  "~60 min practice (estimated)". *Rejected:* `passedAt − startedAt`: wall-clock time between starting and passing,
  which for `bob` (started Monday, passed Wednesday) would read "2 days", not practice. The mockup's "52 min" was a
  placeholder.
- **The streak** comes from the shared activity read `GET /api/v1/users/{handle}/activity`, which the profile's
  overview uses: days with any activity and `streaks: {current, longest}`, in the requested time zone. The handler
  (`SharedActivityHandler`) always lets users read their own, even with "show activity" off. The browser's zone is
  sent as on the dashboard and profile; an unknown zone (400) is retried without one (UTC).
  "**+1 today**" is shown when `passedAt` falls on the activity's `to` day (today in that zone): the pass is
  activity today, so today is one of the streak's days. Worked example: `to` is `2026-11-26`, `passedAt`
  `2026-11-26T09:20:00Z`, zone `UTC` → "7 days streak, +1 today". If `bob` opens the attempt for the first time
  three days after passing, `to` is `2026-11-29`, no "+1", and the streak shown is whatever it is now (possibly a
  different run); if it is 0 the fact is left out rather than showing "0 days". The day check
  (`onDay` in `passed-moment.ts`) formats `passedAt` with `Intl.DateTimeFormat` in the activity's zone and returns
  false for a zone the browser does not know.
  *Note:* "+1" does not prove the pass *extended* the streak (bob may have submitted earlier that day). It says
  today counts, which is what the mockup's "streak, +1" meant.
  *Rejected:* `GET /api/v1/me/activity` (the dashboard's read): the same streak, but it also loads every passed
  kata's manifest for the coverage cloud, which this panel does not show.
- **Topics** are the attempted version's manifest topics, already in `AttemptDetail.kata.topics`, shown as
  non-interactive pills in the lead technology's tint and ink (the mockup's `#concurrency` pills on `--go-tint` /
  `--go-ink`). `--tech-ink` on `--tech-tint` is ≥ 4.6:1 by construction (V1 Decision 3); the fallback
  `--color-primary` on `--color-primary-subtle` is above 4.5:1 in both themes.

Nothing in the scope had to be dropped for lack of data; the omissions are per-case (table above) and the two
approximations are recorded: practice is the estimate, and "+1 today" means "today counts".

### 6. The next kata: one filter-only catalogue search, read lazily

`GET /api/v1/search/katas?forMe=true&language=go&sort=popular&limit=3` (or `tool=…` when the kata has no language,
or neither when it has none).

- `forMe=true` is the catalogue's existing filter that leaves out the katas the signed-in user has passed
  (`backend/internal/search/service.go`, `resolve` → `PassedKataIDs`), so the kata just passed and everything passed
  before are excluded server-side. The page still drops a result equal to the current kata, in case the search
  index lags.
- No `q`, so the search runs as a plain filtered, sorted query in Postgres: no semantic lookup, no Qdrant request.
  That is what makes it "cheap".
- `sort=popular` (most distinct learners in the last 90 days, `listing.BrowseOrder` in `backend/internal/listing/listing.go`)
  prefers a kata others found worth doing over the newest upload. It aggregates recent attempts per request, the same
  query the catalogue's "Popular" order runs on every browse; one more such query per first view of a passed attempt
  is noise.
- When it returns nothing (bob has passed every Go kata) or fails, the slot shows a "Browse katas" link to
  `/katas`. While the read is pending the slot is empty, so the link does not flash and get replaced.

The two extra reads (streak, next kata) are made **only when the panel is expanded**, once per attempt (`extrasFor`).
A learner revisiting a passed attempt sees the collapsed line and costs no extra request until they click "Show
details".

*Rejected:* a kata list's order (kata-lists) as "next": lists are per user and optional, most katas belong to none.
*Rejected:* a recommendation endpoint: new api surface, out of scope. *Rejected:* filtering by the first topic
instead of the technology: topics are free text and sparse; the same language is the safer "next".

### 7. "Request a review" reuses the existing control

The attempt page already offers, in the latest submission's section, a `<details data-testid="request-review">`
"Request a human review" with an optional message (requirement "Review requests on the attempt page"), shown when
`canRequest(latest)` holds: the viewer is the learner, it is the latest submission, it has no open request and no
human review, and the kata has another writer (`kata.humanReviewers !== false`). The panel's primary button is shown
under exactly the same condition (`canRequestLatest`) and, when pressed, opens that `<details>` and focuses its
message field; the browser scrolls it into view as part of focusing. The request itself, its visibility notice and
its errors stay where they are.

*Rejected:* a second request form inside the panel: two forms for the same request would drift apart (the notice
"visible to signed-in users", the message limit, the error handling). *Rejected:* always showing the button and
disabling it with a reason: when no one else can review the kata, the honest action is to not offer it.

### 8. Look and size

Ported from the mockup's `.passed` rules into the component's styles with kit tokens: padding 2 rem / 1.5 rem, the
4 px top edge in `--tone-ok`, `--shadow-2`, the rosette 11.875 rem (190 px) wide, the heading
`clamp(1.375rem, 5vw, 1.875rem)` (30 px on desktop, smaller on phones), facts as `--color-surface-sunken` boxes with
the number in `--font-size-xl`, the streak's number and "+1 today" in `--color-ember` with the `flame` icon (V1's
streak tile uses the same pairing), topic pills `--radius-pill`. The collapsed line has a 4 px left edge in
`--tone-ok` and reserves room on the right for the toggle. Everything wraps at 390 px. The component's styles are
well under the 8 kB component-style budget (the build reported no budget warning).

## Risks / Trade-offs

- **Per-browser memory shows the big panel once per device.** Accepted (Decision 2); the owner can switch to the
  attempt field.
- **"+1 today" is a simplification.** It can show on a day that was already active. → Wording is "+1 today", not
  "streak extended".
- **The next kata can be one the learner already started** (`forMe` excludes only passed katas). That is still a
  sensible next step (finishing it); an "open attempts first" rule would need another read.
- **The announcement relies on a 100 ms delay** after first render for the live region to register. → If a screen
  reader misses it, the content is still a heading right after the page title.
- **Unverified in this pass.** By owner instruction no unit, e2e or screenshot run was made; unit specs were written
  (`passed.spec.ts`, `attempt.spec.ts`) and only the builds were run.

## Migration Plan

None: no data change. Keys in `localStorage` from this change are tiny and never read by anything else; a later
switch to an api field can ignore them.

## Open Questions

None blocking. The owner default "seen once per browser in localStorage" (Decision 2) can be overturned in favour
of a field on the attempt.

## Deviations

From the mockup and `changes.html`:

- The sparks drift once instead of looping, in kit tokens instead of brand colours (Decision 4).
- Practice time is the kata's estimate, labelled "(estimated)", not a measured "52 min" (Decision 5).
- "Request a review" appears only when a review may be requested (Decision 7); the next kata falls back to
  "Browse katas" (Decision 6).
- A "Hide" / "Show details" toggle and the collapsed one-line banner are additions the mockup did not draw; they are
  what "then as a compact passed banner" in `changes.html` needs.
- The topics are plain pills as in the mockup, not links into the catalogue.
