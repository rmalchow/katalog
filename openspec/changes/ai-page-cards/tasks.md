## 1. Kit

- [ ] 1.1 `kt-illustration`: the `read` drawing (code sheet, magnifier, model chip), added to `ILLUSTRATION_NAMES`
- [ ] 1.2 `kt-page`: the `[art]` slot at the band's right end, `clamp(5rem, 22vw, 9rem)` wide, hidden while empty; unit spec

## 2. Page

- [ ] 2.1 `/legal/ai`: lede and `read` drawing in the band
- [ ] 2.2 Cards: provider/local, one per enabled feature (when, sent, executed, retention), what is stored; privacy line; off as one empty-style card
- [ ] 2.3 Unit specs: off, no block, local, remote with both features, privacy link present and absent, heading order

## 3. Checks

- [ ] 3.1 e2e `ai-provider.spec.ts`: asserted texts kept (no change, not run)
- [ ] 3.2 `frontend/scripts/check.sh`
