All paths are relative to the repository root. Read `design.md` first. Builds: `cd backend && go build ./...
&& go vet` of the touched packages, `ng build admin` in the `katalog-admin-ui-1` container,
`npx openspec validate ai-answer-tolerance --strict`. Tests are written to compile (`go vet`), run by the
orchestrator. Never edit the owner-staged files.

## 1. Chain and providers (Decisions 1, 3, 4)

- [x] 1.1 `backend/internal/ai/provider/provider.go`: `Request.Effort`, `Request.Normalize`, `EffortLow`/`EffortMedium`, `Response.FinishReason`
- [x] 1.2 `backend/internal/ai/provider/answer.go`: `evaluate` salvages, then normalises, then validates
- [x] 1.3 `backend/internal/ai/provider/chain.go`: no repair for a truncated invalid answer (next model / `invalid_output`); repair calls at effort `low`
- [x] 1.4 `backend/internal/ai/provider/anthropic.go`: `output_config.effort`, resent without it on a 400 naming the effort (remembered per model); finish reason
- [x] 1.5 `backend/internal/ai/provider/openai.go`: `reasoning.effort` to OpenRouter only; finish reason
- [x] 1.6 Tests: `answer_test.go` `TestChainTruncatedNotRepaired`, `TestChainNormalize`, `TestChainRepairEffort`, `TestEffort`; finish reason in `TestTruncatedFromProviders`

## 2. Normalisation (Decision 2)

- [x] 2.1 `backend/internal/ai/tidy/tidy.go` (new): `Shorten`, `CutFences`, `LongestFence`, `Text`
- [x] 2.2 `backend/internal/katas/katacheck/validate.go`: `Normalize`, `NormalizeAnswer`, `DerivedSummary`; `ValidateAnswer` only rejects unknown category/severity and a flag without message
- [x] 2.3 `backend/internal/katas/katacheck/salvage.go`: a summary that is a bracket run from its start is closed empty
- [x] 2.4 `backend/internal/katas/katacheck/prompt.go`, `katacheck_kind.go`: `MaxOutputTokens` 16000, `Effort`, `Normalize` on the request
- [x] 2.5 `backend/internal/attempts/aireview/validate.go`: `NormalizeLines`, `Normalize`, `NormalizeAnswer`; `ValidateAnswer` only rejects objective/check/reasoning/evidence/flag-kind problems
- [x] 2.6 `backend/internal/attempts/aireview/prompt.go`, `aireview_kind.go`: `MaxOutputTokens` 16000, `Effort`, `Normalize` on the request
- [x] 2.7 Tests: `katacheck_test.go` `TestValidate`, `TestNormalize`, `TestSalvagedAndNormalised`; `aireview/derive_test.go` `TestValidateRules`, `TestNormalizeAnswer`; `attempts/aireview_test.go` request limit and effort

## 3. Ledger and usage report (Decisions 5, 6)

- [x] 3.1 `backend/migrations/00031_ai_answer_tolerance.sql`: `ai_calls.finish_reason`
- [x] 3.2 `backend/internal/ai/ledger.go`: `ticket.End` writes the finish reason
- [x] 3.3 `backend/internal/ai/usage.go`: `invalidRates` in the usage report, `finishReason` in the calls list
- [x] 3.4 Test: `usage_test.go` invalid rate over answers

## 4. Admin usage tab (Decision 7)

- [x] 4.1 `frontend/projects/shared/src/models.ts`: `AiInvalidRate`, `AdminAiUsage.invalidRates`, `AiCall.finishReason`
- [x] 4.2 `frontend/projects/admin/src/app/pages/ai/usage/usage.{ts,html,css}`: Invalid answers tiles; calls in six columns (kind over model, tokens over duration, wrapping error text, cut-off badge); full-width breakdown table
- [x] 4.3 `usage.spec.ts`: fixtures and assertions for the new fields and columns

## 5. Specs

- [x] 5.1 Deltas: `ai-provider`, `kata-checks`, `platform-reviews`, `admin-app`; `npx openspec validate ai-answer-tolerance --strict`
