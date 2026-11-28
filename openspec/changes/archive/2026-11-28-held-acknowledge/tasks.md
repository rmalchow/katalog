All paths are relative to the repository root. Read `design.md` first. Builds: `cd backend && go build ./...
&& go vet` of the touched packages, `ng build admin` in the `katalog-admin-ui-1` container and `ng build www`
in `katalog-ui-1`, `npx openspec validate held-acknowledge --strict`. Tests are written to compile (`go vet`,
`tsc -p projects/*/tsconfig.spec.json`), run by the owner. Never edit the owner-staged files.

## 1. Acknowledging held versions (Decisions 1 to 3)

- [x] 1.1 `backend/migrations/00032_held_acknowledge.sql`: `kata_versions.acknowledged_at`, `acknowledged_by`, `acknowledge_note`
- [x] 1.2 `backend/internal/katas/models.go`: the three fields on `KataVersion`
- [x] 1.3 `backend/internal/katas/katacheck_states.go`: `setVersionState` clears the acknowledgement on every state change
- [x] 1.4 `backend/internal/katas/katacheck_admin.go`: `AcknowledgeVersion`, `UnacknowledgeVersion` (admins only, 409 `not_held`, event to admins), `readAdminNote` shared with Release; derived status `acknowledged`, `acknowledged` on the item, hidden unless `acknowledged=true` or `status=acknowledged`
- [x] 1.5 `backend/internal/katas/routes.go`: `POST` and `DELETE …/versions/{version}/acknowledge`
- [x] 1.6 Admin app: `pages/ai/ack.ts` (Acknowledge (keep held) with note dialog, Un-acknowledge), `items.ts` (status label, `acknowledgeable`, `acknowledgeUrl`, `acknowledgedText`), Overview, Submissions (Show acknowledged toggle, status choice), detail
- [x] 1.7 Tests: `backend/internal/katas/held_acknowledge_test.go` `TestAcknowledgeHeld`; `pages/ai/ack.spec.ts`

## 2. One check per result (Decisions 4, 5)

- [x] 2.1 Migration `00032`: backfill `reused_from` to the job's first row; index on `reused_from`
- [x] 2.2 `katacheck_queue.go`: copies and rows waiting on a running job point at the job's first row; `katacheck_http.go`: a duplicate dry run answers with the first row
- [x] 2.3 `katacheck_views.go`: `CheckRef`, `original`, `usedFor`, `attachReuse`; `katacheck_http.go`: the list leaves reuses out, the version filter finds the original
- [x] 2.4 `katacheck_admin.go`: one item per result (`rep` for a dry run's version), `usedFor` on items, a reuse's id answers with the original's detail
- [x] 2.5 Verified (no code): usage, cost, budgets and the dry-run quota never counted reuses
- [x] 2.6 Shared `models.ts`: `KataCheckRef`, `original`, `usedFor`, `usedForText`, `reuseNote`; www `pages/kata/checks.{ts,html}` notes and "No changes since the check"; admin list and detail notes
- [x] 2.7 Tests: `held_acknowledge_test.go` `TestReuseListedOnce`

## 3. CLI (Decisions 4, 6, 7)

- [x] 3.1 `backend/internal/cli/cmd_kata_check.go`: "No changes since the check at …", reuse notes instead of "(reused)", workspace message in `kataArg`, `kataNotFound` for 404s, category labels
- [x] 3.2 Tests: `kata_check_test.go` updated (already-checked line, `usedFor` instead of `(reused)`), `held_acknowledge_test.go` `TestKataCheckReuseNotes`

## 4. Category labels (Decision 7)

- [x] 4.1 `FINDING_CATEGORY` / `categoryLabel` in shared `models.ts`; www and admin findings tables
