## 1. Chain and providers

- [x] 1.1 `backend/internal/ai/provider/answer.go`: `degenerateAt` = bracket run or trailing repetition (`repeatAt`); `evaluate` returns whether an invalid answer is degenerate and names it first; `TrimDegenerate` notes the bytes cut
- [x] 1.2 `backend/internal/ai/provider/chain.go`: a degenerate invalid answer is not repaired (next model / `invalid_output`); the failed raw answer is kept trimmed
- [x] 1.3 `backend/internal/ai/provider/gate.go`: `CallEnd.Degenerate`
- [x] 1.4 `backend/internal/ai/ledger.go`: code `degenerate_output` for a degenerate invalid call
- [x] 1.5 `backend/internal/ai/provider/datapolicy.go`: OpenRouter `provider` always carries `require_parameters: true`

## 2. Tests (written to compile; run by the owner)

- [x] 2.1 `answer_test.go`: `TestChainDegenerateNotRepaired`, `TestTrimDegenerate` with repetition cases
- [x] 2.2 `provider_test.go`: `TestOpenRouterDataPolicy` expects `require_parameters`
