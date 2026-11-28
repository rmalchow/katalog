All paths are relative to the repository root. Read `design.md` first. Builds: `cd backend && go build ./... &&
go vet ./...`, `ng build www` and `ng build admin` in the `katalog-ui-1` container,
`npx openspec validate drop-bulk-recheck --strict`. Never edit the owner-staged files.

## 1. API

- [x] 1.1 `backend/internal/katas/katacheck_admin.go`: remove `Recheck`; add `RecheckKata` for one kata's latest version, `202 {"queued", "batch"}`, `409 no_version`, `409 ai_off`, still `TriggerRecheck` and batched (Decisions 1, 2); remove `publishedKatas` and the list field
- [x] 1.2 `backend/internal/katas/routes.go`: drop `POST /api/v1/admin/kata-checks/recheck`, add `POST /api/v1/admin/katas/{owner}/{name}/recheck`
- [x] 1.3 `backend/internal/katas/katacheck_test.go`: `TestRecheckAndAdminLists` (queued true, then false, 404, `no_version`, old path gone) and `TestCheckRecheckNeverEscalates` on the new route

## 2. Admin app

- [x] 2.1 `frontend/projects/admin/src/app/pages/ai/submissions.ts`: remove the button, its line, notices, `publishedKatas`, `recheckText`
- [x] 2.2 `frontend/projects/admin/src/app/pages/ai/submission.ts`: Re-check calls the new route; `recheckText` for `{queued, batch}`; `no_version` text
- [x] 2.3 `frontend/projects/shared/src/models.ts`: `AdminRecheckResult` `{queued: boolean, batch: boolean}`; `AdminAiItemList` without `publishedKatas`
- [x] 2.4 `frontend/projects/admin/src/app/pages/ai/ai.html`: batch hint names what is batched now (Decision 3)
- [x] 2.5 `frontend/projects/admin/src/app/pages/ai/area.spec.ts`: no bulk re-check on the list; detail Re-check posts to the new route and shows the notice

## 3. Shared kit

- [x] 3.1 `frontend/projects/shared/src/kit/data/filter-bar.ts`: toggles, segmented choices and labels `flex: none`; top pager `margin-left: auto`, `flex: none`; Clear's auto margin only without a top pager (Decision 4)

## 4. Verify

- [x] 4.1 `go build ./... && go vet ./...`; the touched katas tests against the test database
- [x] 4.2 `ng build www`, `ng build admin`; `area.spec.ts` with vitest
- [x] 4.3 `npx openspec validate drop-bulk-recheck --strict`
