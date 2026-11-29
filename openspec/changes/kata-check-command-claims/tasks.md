## 1. Kata check (`kata_check/5`)

- [x] 1.1 `katacheck/prompt.go`: good-faith summary in "What a platform reviewer sees"; command-claim rule under checkability (never a flag, at most advice recommending a committed file for the output); negative in the `unjudgeable_check` definition; drop `"the tests pass"` from the undecidable examples; `PromptVersion` `kata_check/5`
- [x] 1.2 `katacheck/validate.go`: `commandClaimFlag` guard in `NormalizeAnswer` (command words, no invisible or learner-trait words → advice without kind)
- [x] 1.3 Tests: prompt contains-assertions and version (`commandclaims_test.go`, `sees_test.go`); guard rows (downgraded and kept); the go-carrier-cried-wolf finding derives outcome `advice` without hold reason

## 2. Checks and archive

- [x] 2.1 gofmt, `go vet` (with and without `-tags katalogdev`), `backend/scripts/check.sh`, `backend/scripts/test.sh`
- [ ] 2.2 Archive; diff `openspec/specs` against the delta; `openspec validate --strict --all`
