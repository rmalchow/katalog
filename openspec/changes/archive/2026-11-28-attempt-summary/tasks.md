All paths are relative to the repository root. Decision numbers refer to `design.md`.

## 1. Shared kit

- [x] 1.1 `frontend/projects/shared/src/kit/core/objectives-progress.ts`: `size` input (`m` default, `lg` the ring with the count, larger label and the hint under it, `role="progressbar"` with name and values on the ring); `tone` gains `ok` (Decision 3)
- [x] 1.2 `frontend/projects/shared/src/kit/core/progress.ts`: `tone="ok"` fills in `--tone-ok`
- [x] 1.3 `frontend/projects/www/src/app/pages/kit/kit.html`: show the ring (ember with progress, empty with a hint)

## 2. Attempt page

- [x] 2.1 `frontend/projects/www/src/app/pages/attempt/attempt-summary.ts` (new): the tinted card with tile, title, `owner/name` + version link (private: without link), the ring (ember own, ok passed, primary otherwise), the facts as a `<dl>` of chips, the passed rosette, badge and trust; stacks below 44rem (Decisions 2, 4, 5)
- [x] 2.2 `attempt.html` / `attempt.ts`: `h1` "Your attempt" / "Attempt by @<learner>"; drop the lede, the Kata page action, the private-kata meta line, the header progress and `kt-props`; the card in their place below the passed moment (Decision 1)
- [x] 2.3 `attempt.spec.ts`: heading per viewer; title, link, version, tile, facts as term/value pairs; ring labelled and toned per viewer; passed card with rosette, badge, ok ring and trust; existing private-kata and progress-label tests unchanged

## 3. Verification

- [x] 3.1 `ng build www` and `ng build admin`; vitest of the attempt page, the shared kit, lists, dashboard and kit page specs
- [x] 3.2 Screenshots light/dark at 1440 and 390 px with a self-created learner on `https://www.katalog.localhost` (open Go, Rust, partial, passed — the passed state fabricated with `page.route`, no model call)
- [x] 3.3 `npx openspec validate --strict --all`
