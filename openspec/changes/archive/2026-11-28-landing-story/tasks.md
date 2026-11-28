All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).

## 1. Api: learner count on the public instance object

- [x] 1.1 `backend/internal/instance/instance.go`: `stats.learners` (active accounts, null below `LearnerThreshold` 50), five-minute in-process cache, failure → null and not cached (Decision 6)
- [x] 1.2 `backend/internal/instance/instance_test.go`: exact JSON with `stats`, threshold (49 vs 50 active, disabled not counted), cache within the TTL and refresh after it (written, not run: owner override)
- [x] 1.3 `go build ./... && go vet ./...` in `backend/`

## 2. Shared kit

- [x] 2.1 `frontend/projects/shared/src/models.ts`: `Instance.stats?: { learners: number | null }`
- [x] 2.2 `frontend/projects/shared/src/kit/data/kata-card.ts`: `kt-kata-card` + `kata-card.spec.ts`; export from `kit/data/index.ts` (Decision 5)
- [x] 2.3 `frontend/projects/shared/src/styles/_tokens.scss`: `--color-band-tinted`, `--color-promo-*` with ratios in the header comment; `styles/tokens-contrast.spec.ts` pairs (Decision 8)

## 3. www

- [x] 3.1 `frontend/projects/www/src/app/pages/home/home.ts` (+ `example-attempt.ts`, `lang-chip.ts`): the five bands, calls to action per sign-up state, example attempt with one-shot ticks and reduced-motion end state, language chips, newest katas, numbers, closing band; old 1-2-3 row and three cards removed (Decisions 1–4, 6, 7)
- [x] 3.2 `frontend/projects/www/src/app/pages/home/home.spec.ts`: calls to action open/closed, parts left out on failure, learner figure only with a count (written, not run: owner override)
- [x] 3.3 `frontend/projects/www/src/app/pages/kit/`: the kata card on `/_kit`
- [x] 3.4 Build www and admin through the dev stack's ui container
