All paths are relative to the repository root. Read `design.md` first. Builds: `cd backend && go build ./... &&
go vet ./...`, `ng build www` and `ng build admin` in the `katalog-ui-1` container,
`npx openspec validate kata-check-quality-gate --strict`. Never edit the owner-staged files. No real model calls:
tests use `provider.Fake` only.

## 1. Provider: cut-off answers, salvage hook, repair text

- [x] 1.1 `backend/internal/ai/provider/provider.go`: `Request.Salvage` (not serialised), `Response.Truncated`; `repairText` lists violations as bullets and says what to do (Decision 3)
- [x] 1.2 `backend/internal/ai/provider/openai.go`, `anthropic.go`: `Truncated` from `finish_reason: "length"` / `stop_reason: "max_tokens"`
- [x] 1.3 `backend/internal/ai/provider/answer.go`: `degenerateAt`, `TrimDegenerate`, `evaluate` (salvage, validate, cut-off/degenerate violation first), `CheckResponse` for batch results
- [x] 1.4 `backend/internal/ai/provider/chain.go`: `Run` and `Repair` use `evaluate` and replay the trimmed answer; `backend/internal/ai/batch.go` uses `CheckResponse`
- [x] 1.5 `backend/internal/ai/provider/answer_test.go`: repair of a truncated answer (trimmed answer, violations), degenerate named, salvage skips the repair, `TrimDegenerate`, `Truncated` from an OpenAI-compatible answer

## 2. Kata check: quality flags, salvage, tolerant derivation

- [x] 2.1 `backend/internal/katas/katacheck/schema.go`: `SafetyKinds`, `QualityKinds`, `Kinds`, `FlagCategories` (Decision 1)
- [x] 2.2 `backend/internal/katas/katacheck/prompt.go`: `kata_check/2`, achievability rule, three quality flags with examples, no no-op findings, plain-prose summary
- [x] 2.3 `backend/internal/katas/katacheck/validate.go`: flag for the flag categories, kind only checked against the enum, info without recommendation allowed, summary judged after `SanitizeSummary`, JSON in the summary a violation (Decisions 5, 6)
- [x] 2.4 `backend/internal/katas/katacheck/salvage.go`: `Salvage` (Decision 4), `SanitizeSummary`, `NoOpRecommendation`, `HoldReason` (Decision 2)
- [x] 2.5 `backend/internal/katas/katacheck/derive.go`: cleaned summary, no-op info dropped, `kindFits`
- [x] 2.6 `backend/internal/katas/katacheck/testdata/degenerate_answer.json` (the real answer of the reported run) and `salvage_test.go`: salvage through the chain without a repair, shapes recovered and refused, sanitising, no-op detection, the garbage-coherence answer yields `flagged` with hold reason `quality`, tolerance; `katacheck_test.go` updated for the new rules

## 3. Katas: hold reason on the api and in notifications

- [x] 3.1 `backend/internal/katas/katacheck_kind.go`: `Salvage` on the request; `kata_check_flagged` text for a quality hold
- [x] 3.2 `backend/internal/katas/katacheck_views.go`, `views.go`, `katacheck_states.go`, `katacheck_admin.go`: `holdReason` on `CheckView`, `VersionCheck`, `AdminAiItem`; `hold` in the notification data; `kata_version_checked` title for a quality hold
- [x] 3.3 `backend/internal/katas/katacheck_test.go`: `TestCheckQualityHold` (held, `holdReason` in versions, checks and admin items, cleaned summary, no-op info dropped, notifications, admin release)

## 4. CLI and MCP

- [x] 4.1 `backend/internal/cli/cmd_kata_check.go`: dry run "would be held: does not meet our quality criteria", `kata checks` state text and `--wait` for a quality hold (Decision 7)
- [x] 4.2 `backend/internal/cli/kata_check_test.go`: `TestKataCheckQualityHold`
- [x] 4.3 `backend/internal/mcpserver/tools.go`: `get_kata_checks` description names `holdReason`
- [x] 4.4 `backend/internal/workspaces/core/skills/katalog-create-kata/SKILL.md.tmpl`, `katalog-contribute/SKILL.md.tmpl`: a FLAG can be a quality flag

## 5. Frontend

- [x] 5.1 `frontend/projects/shared/src/models.ts`: `KataCheckHoldReason`, `HOLD_REASON`, `holdReason` on `KataCheck`, the version item's check and `AdminAiItem`
- [x] 5.2 `frontend/projects/www/src/app/pages/kata/kata.ts`: header notice for a quality hold; `kata.spec.ts` case
- [x] 5.3 `frontend/projects/www/src/app/pages/kata/checks.ts`, `checks.html`: reason next to the outcome, quality notice in the check body
- [x] 5.4 `frontend/projects/admin/src/app/pages/ai/items.ts`, `submission.ts`: reason before the counts, in the detail's meta line

## 6. Verify

- [x] 6.1 `go build ./... && go vet ./...`; `go test` of `internal/ai/...`, `internal/katas/...`, `internal/cli` (kata check tests), `internal/mcpserver`, `internal/notifications`, `internal/workspaces` against the test database
- [x] 6.2 `ng build www`, `ng build admin`; `kata.spec.ts`, `checks.spec.ts` and the admin AI specs with vitest
- [x] 6.3 `npx openspec validate kata-check-quality-gate --strict`
