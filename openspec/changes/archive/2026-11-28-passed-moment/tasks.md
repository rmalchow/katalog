All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).

## 1. Shared kit

- [x] 1.1 `frontend/projects/shared/src/kit/data/passed.ts`: `kt-passed` (expanded and collapsed, toggle with `aria-expanded`, projected `[actions]`, parts left out without data, polite live region filled after first render, six sparks drifting once, none moving under reduced motion) and `passedSentence`; export from `kit/data/index.ts` (Decisions 1, 3, 4, 8)
- [x] 1.2 `frontend/projects/shared/src/kit/data/passed.spec.ts`: sentence, expanded content, omissions, toggle, announcement without focus change, silence when collapsed or `announce` false (written, not run: owner override)

## 2. www

- [x] 2.1 `frontend/projects/www/src/app/pages/attempt/passed-moment.ts`: `passedSeen` / `markPassedSeen` on `katalog.passed-seen.<id>` with try/catch, `onDay` (Decisions 2, 5)
- [x] 2.2 `frontend/projects/www/src/app/pages/attempt/attempt.ts` + `attempt.html`: the panel for the learner of a passed attempt, live or on first visit; expanded once per attempt then collapsed; streak and next kata read lazily on first expansion; "Request a review" opens the existing request control (Decisions 2, 5, 6, 7)
- [x] 2.3 `frontend/projects/www/src/app/pages/attempt/attempt.spec.ts`: passes live → expanded and remembered, streak and next kata; later visit collapsed and no reads until expanded; failed reads and blocked storage; request button opens the control; nothing for other viewers (written, not run: owner override)
- [x] 2.4 `frontend/projects/www/src/app/pages/kit/`: `kt-passed` expanded and collapsed on `/_kit`
- [x] 2.5 Build www and admin through the dev stack's ui container
