## 1. Backend: activity aggregate

- [x] 1.1 Query in `backend/internal/attempts/activity.go`: one `UNION ALL` returning `(kind, at)` for the user's started attempts, submissions, passes, published versions of owned katas and posted `human` reviews (design Decision 2)
- [x] 1.2 Day bucketing with `time.LoadLocation(tz)` (default UTC), window from the Monday 52 weeks before the current week's Monday to today, only non-empty days, ascending; import `time/tzdata` in the api binary (Decision 3, 4)
- [x] 1.3 Totals (all-time), current streak with the grace day, longest streak (all-time), practice minutes from the most recently passed version of each distinct kata (Decision 4)
- [x] 1.4 Coverage from the manifests of the most recently passed versions: languages, tools, topics sorted by count desc then slug; difficulty counts with all three keys present (Decision 5)
- [x] 1.5 Handler `GET /api/v1/me/activity` mounted in `routes.go` behind `identity.RequireUser`; unknown `tz` → 400 `bad_request`; response shape as in design Decision 1
- [x] 1.6 Tests for every scenario in `specs/activity/spec.md` (Berlin midnight, several kinds on a day, window bounds, author and reviewer, own `ai` review not counted, unknown tz, anonymous, kata passed twice, streak grace and break, coverage order, nothing passed); bucketing and streaks unit-tested with an injected clock

## 2. Shared kit: chart components and tokens

- [x] 2.1 Load the `dataviz` skill; add `--heat-0…4` and `--chart-1…5` to `_tokens.scss` for light and dark, checked with its validator (Decision 7)
- [x] 2.2 `kt-stat` in `kit/data/`: value, label, optional secondary line
- [x] 2.3 `kt-heatmap`: SVG week columns starting Monday, month and weekday labels, quartile shade levels, legend, `kt-tooltip` on hover and focus, single tab stop with arrow keys and Home/End, accessible names and summary label, horizontal scroll region scrolled to today on phones
- [x] 2.4 `kt-stacked-bars`: SVG stacked bars per group, legend, visually hidden table as text alternative
- [x] 2.5 Component specs (levels, keyboard navigation, accessible names, table alternative) and examples on the `/kit` demo page
- [x] 2.6 Export the components and the `Activity` response type from `@katalog/shared`

## 3. Dashboard page

- [x] 3.1 Rewrite `pages/dashboard/`: activity request with the browser's time zone (retry without `tz` on 400), stat tiles (authoring tiles only when non-zero), heatmap, last-12-weeks graph grouped on the client, languages covered with tech icons, topics and difficulty mix (Decision 6)
- [x] 3.2 Continue strip: first three of `GET /api/v1/attempts?state=open` with kata, status and progress, link to `/attempts`; empty state links to `/katas`
- [x] 3.3 Independent loading and error states for activity and Continue; empty states for a new learner
- [x] 3.4 Live refresh of both on `attempt.updated`, `submission.created`, `review.posted`, `kata.version.published` (Decision 8); remove the old lists and the per-kata counts code
- [x] 3.5 Rewrite `dashboard.spec.ts` for the scenarios in `specs/web-app/spec.md` (busy day, keyboard, weekly graph, languages, Continue, new learner, section failure, agent submits, time zone)

## 4. Verification

- [x] 4.1 `development/dev check` and `development/dev test` green; `npx openspec validate dashboard-insights --strict`
- [ ] 4.2 Seed activity for a dev user and check the dashboard in the browser, light and dark, desktop and phone width, keyboard through the heatmap (owner)
