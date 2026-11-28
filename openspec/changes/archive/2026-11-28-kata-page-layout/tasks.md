All paths are relative to the repository root. Read `design.md` first. Each group ends green with
`development/dev check` and, for backend groups, `development/dev test`. No migration, no new dependency.

## 1. api: kata stats

- [x] 1.1 `backend/internal/katas/views.go`: `Stats{AttemptsStarted, AttemptsPassed}` and `Detail.Stats` (`json:"stats"`)
- [x] 1.2 `backend/internal/katas/handlers.go` (`detail`): fill `Stats` with one aggregate query over `attempts` by `kata_id`
- [x] 1.3 Tests: anonymous detail carries the counts; attempts at two versions both count; a draft has zeros; counts equal `GET …/attempts`

## 2. Web: tab row and sidebar

- [x] 2.1 `kata.ts`: tabs as `{label, link, versioned}`; `versionLocked` from the current tab; the version `<select>` disabled with `aria-describedby` text while locked
- [x] 2.2 `kata.html`: header keeps title, Draft/Private badge and actions (the summary leaves the lede); the `meta` slot of badges is removed; body becomes content column + `<aside>`
- [x] 2.3 New `pages/kata/sidebar.ts`: Stats card (started, passed, pass rate from 5) and About card (owner, authors, licence, tech icons, topics, difficulty, minutes, short URL with copy, clone command for signed-in users)
- [x] 2.4 `overview.html|ts`: remove the "Attempts" and "About" sections; keep prerequisites, persona, own attempts and instructions; drop the `GET …/attempts` request from `kata.ts`
- [x] 2.4a `overview.html`: the kata's `summary` above the rendered instructions, for every visitor
- [x] 2.5 Layout: two columns from 64rem, one column below with the sidebar after the content; no horizontal scroll at 390 px
- [x] 2.6 `files.ts`: content column width; the tree collapses behind its toggle when the column is narrow

## 3. Tests and verification

- [x] 3.1 `kata.spec.ts`: tabs and current tab; picker enabled on Overview and Files; header shows no metadata badges; sidebar rendered for signed-out visitors without the clone command
- [x] 3.2 Sidebar spec: "47 attempts · 19 passed · 40 % pass rate"; no rate at 1 of 1
- [ ] 3.3 On the stack (`development/dev up`): open `/katas/katalog/go-worker-pool` at 1440 px, 1024 px and 390 px; check the Files tab at 1024 px
