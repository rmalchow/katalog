## 1. Shared page head

- [x] 1.1 `shared/src/kit/core/page.ts`: the band (strip, frame, paddings, radius) for every head; `--band-strip`, `--band-wash`, `--subnav-accent` neutral by default, technology values under `tinted` (design.md Decision 1)
- [x] 1.2 Head without tabs closes itself (`.head:has(+ .tabs:empty)`); tab row always framed as the band's lower part; `.main` at least 4rem (Decision 2)
- [x] 1.3 Breadcrumb row one line always, no wrapping, ellipsis on the last crumb, `--space-3` below (Decision 3)
- [x] 1.4 `[media]` in a 4rem box, hidden when empty (Decision 6); doc comment updated

## 2. Pages

- [x] 2.1 `www/.../kata/kata.ts`, `kata.html`: crumbs `Katas / <name>`; sub-line `by @owner` (link) then version, date, commit; tile rendered from the start (Decision 4)
- [x] 2.2 `www/.../profile/profile.ts`: crumbs `Profiles / @handle` ("Profiles" without link); `kt-subnav` into `[tabs]`; handle beside the display name (Decisions 5, 7)
- [x] 2.3 `www/.../katas-layout/katas-layout.ts`: `kt-subnav` into `[tabs]`, `router-outlet` hidden, neutral kata tile as `[media]` (Decision 6)
- [x] 2.4 Every other `kt-page` user in www and admin checked: no code change needed (neutral band through the shared component; admin AI area already uses `[tabs]`)

## 3. Backlog

- [x] 3.1 `docs/proposals/post-mvp-backlog/index.html`: item "Profiles directory" (Social)

## 4. Tests

- [x] 4.1 `kata.spec.ts`: sub-line `by @alice · v1.2.0 · …`, author link, crumbs `Katas`, `go-worker-pool`
- [x] 4.2 `profile.spec.ts`: crumbs `Profiles`, `@alice` without link; tab row in `.tabs`
- [x] 4.3 `e2e/tests/page-header-band.spec.ts`: positions across kata, profile, profile Katas tab, `/katas`, own settings at 1440 and 390 px; kata breadcrumb and author link (Decisions 8, 9)
- [x] 4.4 `e2e/tests/kata-settings.spec.ts`: compare band edges (dashboard vs kata)
- [x] 4.5 `ng build www` and `ng build admin` pass; `npx openspec validate --strict` passes
