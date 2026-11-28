All paths are relative to the repository root. Read `design.md` first (Decision numbers refer to it).

## 1. Tokens and the component (shared kit)

- [x] 1.1 `frontend/projects/shared/src/styles/_tokens.scss`: `--la-line`, `--la-soft` in both mixins; ratios in the header comment (Decision 2)
- [x] 1.2 `frontend/projects/shared/src/kit/core/illustration.ts`: `kt-illustration`, `ILLUSTRATION_NAMES`, drawings desk, pick, work, pass, empty under the style rule (Decisions 1, 3) + `illustration.spec.ts`
- [x] 1.3 `kit/core/state.ts`: `illustration` on the empty state; `kit/data/list.ts`: empty block as `kt-state`, `illustration` passed through (Decision 4) + `state.spec.ts`, `data.spec.ts`
- [x] 1.4 Contrast probe: `styles/tokens-contrast.spec.ts` "line art contrast" (Decision 2)

## 2. www

- [x] 2.1 `illustration="empty"` on the lists of `pages/dashboard/dashboard.html` (Continue), `pages/attempts/attempts.ts`, `pages/my-katas/my-katas.ts`, `pages/katas/katas.html` (Decision 5) + their specs
- [x] 2.2 `pages/kit/`: Illustrations section (both themes, live line ratios, illustrated empty state), tokens in the grid (Decision 6)

## 3. End-to-end and screenshots

- [x] 3.1 `e2e/tests/line-art-illustrations.spec.ts`: `/_kit` drawings and ratios; fresh user's Continue, My attempts, My katas; catalogue search without results; screenshots light/dark at 1440/390 to `KATALOG_E2E_SHOTS`
- [x] 3.2 Build of www and admin succeeds (`development/dev check` not run in this pass, by owner instruction)
