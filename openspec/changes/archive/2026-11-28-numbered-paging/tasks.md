All paths are relative to the repository root. Read `design.md` first. Owner instruction for this
run: **no test runs** — only `go build ./... && go vet ./...`, `ng build www`, `ng build admin` (in
`katalog-ui-1`) and `npx openspec validate --strict`. Tests are written and run in the next
consolidated pass.

## 1. api: offset form for three listings (Decision 10)

- [x] 1.1 `backend/internal/identity/admin.go` `ListUsers`: `offset` (≥ 0, exclusive with `after`) → `total` (count over the same filters) and `nextOffset`
- [x] 1.2 `backend/internal/repos/admin.go` `AdminList`: the same
- [x] 1.3 `backend/internal/notifications/handlers.go` `list`: the same, `next` kept
- [x] 1.4 Go tests for the three (written, not run)

## 2. Shared kit: kt-pager and PagedList (Decisions 1–7, 11)

- [x] 2.1 `shared/src/kit/data/pager.ts`: `pagerSlots`, `kt-pager` (range text, per-page `kt-segmented`, seven positions, compact form under 34rem, focus/scroll/announce)
- [x] 2.2 `shared/src/paging.ts`: page-based `PagedList` (one effect, size precedence, `goTo`, `setSize`, clamp, `maxOffset`, `refresh`); export from `@katalog/shared`
- [x] 2.3 Delete `kt-more` and `www/src/app/lists/paged-list.ts`; `ListFilters` `reload` optional, keeps `size` on filter navigation
- [x] 2.4 Specs `pager.spec.ts`, `paging.spec.ts` (written, not run)

## 3. www lists (Decisions 4, 8, 9)

- [x] 3.1 `/katas` All (with `maxOffset` 500 and the narrow-the-search hint), My katas, My attempts
- [x] 3.2 Profile Katas, Workspaces, Questionnaires, Inbox
- [x] 3.3 `katas-layout.ts`: tab memory drops `page` and the legacy `n`
- [x] 3.4 `/_kit` demo shows `kt-pager`
- [x] 3.5 Page specs updated; `e2e/tests/paging.spec.ts` (written, not run)

## 4. admin lists

- [x] 4.1 Users and Repositories on `PagedList` + `kt-pager` with `offset`; filter navigation drops `page`
- [x] 4.2 `users.spec.ts` updated (written, not run)

## 5. Builds and archive

- [x] 5.1 `go build ./... && go vet ./...`; `ng build www`; `ng build admin`
- [x] 5.2 `npx openspec validate numbered-paging --strict`; archive; `npx openspec validate --strict --all`
