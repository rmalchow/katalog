## Why

Passing a kata is the moment Katalog exists for, and today it is a status badge changing. When `bob`'s agent posts
the review that meets the last objective of `go-worker-pool-1`, his open attempt page
(`frontend/projects/www/src/app/pages/attempt/`) refetches through the live event stream (the `attempt.updated`
event, see the web-app requirement "Live updates") and the gray "Submitted" badge next to the title turns into a
green "Passed" badge. The progress bar fills. Nothing else happens: no acknowledgement, no "what now", nothing that
tells him his streak just grew or what he practised.

The shaping proposal `docs/proposals/visual-identity/` (no authority, but the owner's decisions are recorded there)
chose direction **A ("calm, with colour") plus line-art illustrations from direction B** and mocked the passed
moment in section 5 of `direction-ab-chosen.html`. Its split (`changes.html`) gives that moment to this change, **V4
passed-moment**, after the three changes it builds on, all archived:

- **V1 `colour-accents`** brought the warm second accent "ember" (`--color-ember`, `#b93d0b` light / `#ff9a5c`
  dark; used for starting, your own attempts and streaks), the `flame` icon of the dashboard's streak tile, and a
  per-technology accent: for the value `go` the kit derives a pale `--tech-tint` and a readable `--tech-ink` (at
  least 4.6:1 on the tint) and binds them on a component's host (`TECH_ACCENT_HOST`).
- **V2 `line-art-illustrations`** brought `<kt-illustration name="pass">`, a rosette with a check: a decorative
  line drawing that follows the theme.
- **V3 `landing-story`** rebuilt the home page; nothing of it is reused here except the conventions.

## What Changes

- **A new kit component `<kt-passed>`** in `@katalog/shared` (`kit/data/passed.ts`), ported from section 5 of the
  mockup. Expanded, it shows, centred in a card with a green top edge:
  - the `pass` rosette and the heading "**Passed.** Worker pool with channels";
  - a sentence: "All three objectives met on your second submission.";
  - three facts: "3/3 objectives", "~60 min practice (estimated)" and, in ember with the flame, "7 days streak,
    +1 today";
  - the kata's topics as pills in its lead technology's tint ("#concurrency", "#channels");
  - the actions the page projects into it;
  - six small decorative sparks that drift up once (the mockup loops them; here they stop) and do not move at all
    under `prefers-reduced-motion`.
  Collapsed, it is one line: a green check, "**Passed.** Worker pool with channels", and "Show details". A text
  toggle ("Hide" / "Show details", with `aria-expanded`) switches between the two. Every part without data is left
  out.
- **The attempt page shows it to the learner of a passed attempt**, above the attempt's details. It appears the
  moment the status turns `passed` while the page is open (the existing live refetch already brings the new status),
  or on the first visit after.
- **Expanded once per attempt, then collapsed.** The first time the panel is shown for an attempt in a browser it is
  expanded; the page writes `katalog.passed-seen.<attempt id>` to `localStorage`, and every later visit shows the
  collapsed line. Every storage access is in `try`/`catch`: blocked or cleared storage only means it is shown
  expanded again. No backend state. This is an **owner default** (the question was raised in `changes.html` and not
  answered); the rejected alternative is a field on the attempt (design Decision 2).
- **Data only from reads that already exist**:
  - objectives met: the attempt itself (`progress`);
  - practice time: the kata's `estimatedMinutes` from the attempted version's manifest, the same figure the
    dashboard sums as "estimated practice time";
  - the streak: `GET /api/v1/users/<learner>/activity?tz=<zone>`, the shared activity read that profiles use (a
    user can always read their own);
  - topics: the attempted version's `topics`;
  - a next kata: one filter-only catalogue search, `GET /api/v1/search/katas?forMe=true&language=go&sort=popular&limit=3`
    (`forMe` leaves out the katas the learner has passed); when it finds nothing or fails, a "Browse katas" link to
    `/katas` stands in.
  The streak and next-kata reads are made only once the panel is expanded, once per attempt.
- **"Request a review" reuses the existing review request**: the panel's primary button opens the latest
  submission's existing "Request a human review" control (requirement "Review requests on the attempt page") and
  focuses its message field. It is offered exactly when that control is (latest submission, no open request, no
  human review yet, the kata has another writer).
- **Accessible and calm**: when the panel opens expanded on its own, a polite live region says "Kata passed: Worker
  pool with channels. All three objectives met on your second submission." Focus never moves unless the learner
  presses a button.
- **`/_kit`** shows `kt-passed` expanded and collapsed.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-app`: **Attempt page** (the passed panel for the learner: what it shows, expanded once then collapsed,
  remembered per browser, announced politely, sparks once and none under reduced motion).

## Impact

- Shared kit: `frontend/projects/shared/src/kit/data/passed.ts` (new) with `passed.spec.ts`, exported from
  `kit/data/index.ts`. No new token: the colours are V1's ember, the tone and chart tokens and the tech accent.
- www: `frontend/projects/www/src/app/pages/attempt/` (`attempt.ts`, `attempt.html`, `attempt.spec.ts`, new
  `passed-moment.ts` for the storage keys and the date check); `pages/kit/` shows the component.
- No api, migration, endpoint, environment variable, dependency, font or image file. admin, CLI and MCP are not
  affected.
