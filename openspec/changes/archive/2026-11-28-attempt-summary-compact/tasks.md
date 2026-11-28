## 1. Card

- [x] 1.1 `attempt-summary.ts`: neutral surface, 3px `--tech-hue` strip, no gradient or shadow
- [x] 1.2 One wrapping flex row: default-size tech tile, title at body size, slug link and version chip on a small second line
- [x] 1.3 Progress without its bordered box; small rosette before the ring for passed attempts
- [x] 1.4 Facts as small muted inline `<dl>` text with icons, pushed right, wrapping; container query below 36rem stacks the parts

## 2. Kit

- [x] 2.1 `objectives-progress.ts` `size="lg"`: 2.5rem ring, smaller count, label `--font-size-s` semibold, hint `--font-size-xs`

## 3. Checks

- [x] 3.1 `attempt.spec.ts`: tile at default size, test name
- [x] 3.2 `ng build www`
- [x] 3.3 `npx openspec validate --strict --all`
