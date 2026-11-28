## Why

The dashboard (`/dashboard`, `frontend/projects/www/src/app/pages/dashboard/`) has a section headed **Covered** that tells a learner what their passed katas touched. Its data is the `coverage` object of `GET /api/v1/me/activity` (spec `activity`, requirement "Coverage of passed katas"), for example:

```json
"coverage": {
  "languages":  [{ "slug": "go", "katas": 3 }, { "slug": "typescript", "katas": 1 }],
  "tools":      [{ "slug": "docker", "katas": 1 }],
  "topics":     [{ "slug": "concurrency", "katas": 3 }, { "slug": "channels", "katas": 2 }],
  "difficulty": { "beginner": 1, "intermediate": 3, "advanced": 0 }
}
```

Today this is drawn as four headed lists of `name count` pairs (Languages, Tools, Topics, Difficulty). The four lists take a lot of room, split what belongs together, and make the one thing a learner wants to see at a glance, *what do I do most*, a matter of comparing numbers across lists. The owner asked (2026-11-28, settled) to replace the lists with a **tag cloud**: one small label ("tag") per value in a single wrapping row, its colour saying what kind of value it is, biggest count first.

The first request also sized each tag by its count. That was built and then dropped the same day at the owner's request ("even just colors, with all the same size is already pretty good"): all tags are the same size and show their count as small text (design.md Decision 2).

## What changes

- The **Covered** section shows one cloud instead of four lists. With the coverage above it reads, biggest first:

  ```
  [Go 3]  [#concurrency 3]  [Intermediate 3]  [#channels 2]  [TypeScript 1]  [Docker 1]  [Beginner 1]
   blue      orange            green             orange          blue           blue        green

  Legend:  ■ Languages and tools   ■ Topics   ■ Difficulty
  ```

  - **Colour by category**: three categories, languages and tools together, topics, difficulty; the first three categorical chart colours `--chart-1`, `--chart-2`, `--chart-3` (`frontend/projects/shared/src/styles/_tokens.scss`), each in its light and dark step.
  - **Same size for every tag**; the count shows inline as small text ("Go 3").
  - **Order** by count descending in one mixed cloud; it wraps and never scrolls.
  - Languages and tools keep their technology icon; topics keep their `#`.
  - Each tag is a link to the catalogue filtered by its value (`/katas?language=go`, `?tool=docker`, `?topic=concurrency`, `?difficulty=intermediate`), and tells assistive technology "Go, language, 3 katas".
  - A legend names the three colours. The empty state ("Pass a kata to see what you covered. Find a kata") is unchanged.
- The cloud is a new shared kit component `kt-tag-cloud` in `frontend/projects/shared/src/kit/data/tag-cloud.ts`, shown on the kit page `/_kit`, so the profile can reuse it later.

## Capabilities

### Modified Capabilities
- `web-app`: "Dashboard" describes the coverage as a tag cloud (colour, order, inline counts, links, accessible names) instead of "with their technology icons and counts", still showing the counts.

No change to `activity`: the api already sends everything the cloud needs.

## Impact

- frontend: new `kt-tag-cloud` (shared kit, exported from `@katalog/shared`), the dashboard page's Covered section, the `/_kit` page.
- backend, CLI, MCP: unchanged.
- Tests: ui-check unit tests for the component and the dashboard, one e2e test in `e2e/tests/dashboard.spec.ts` that passes a kata and reads the cloud.
