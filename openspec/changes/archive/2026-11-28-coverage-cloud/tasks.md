## 1. Kit component

- [x] 1.1 Add `kt-tag-cloud` in `frontend/projects/shared/src/kit/data/tag-cloud.ts` (sorting, one size for all tags, inline counts, category colours, legend, accessible text, optional links) and export it from the data index.
- [x] 1.2 Unit tests in `frontend/projects/shared/src/kit/data/tag-cloud.spec.ts`: equal size, colour per category, order, accessible names, links, legend.
- [x] 1.3 Add an example to `/_kit`.

## 2. Dashboard

- [x] 2.1 Replace the Covered lists with `kt-tag-cloud`: languages and tools (icons, `?language=` / `?tool=`), topics (`#`, `?topic=`), non-zero difficulties (`?difficulty=`); keep the empty state.
- [x] 2.2 Update the dashboard unit test for the cloud.
- [x] 2.3 e2e: in `e2e/tests/dashboard.spec.ts`, a learner passes a kata and sees the cloud with its accessible names and links.

## 3. Checks

- [x] 3.1 `development/dev ui-check`; `development/dev e2e tests/dashboard.spec.ts`.
- [x] 3.2 Screenshots of `/_kit` in light and dark, checked by eye.
