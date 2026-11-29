## MODIFIED Requirements

### Requirement: Platform review input
A platform review SHALL read its input from the attempt repository at the commits of the submission and of the attempted version, as bytes, and SHALL NOT check out, build or execute any of it. Its input SHALL consist of the version's objectives with their checks, each check identified as `<objective id>#<index>`, and the full text of every file the submission adds or modifies relative to the version, with numbered lines; then, while the input limit allows and in this order, the diff against the version, the commits from the version to the submission, oldest first and at most the newest 100, each with short id, author time, subject and changed paths, the learner instructions, the teacher instructions, the summary and unmet checks of the previous submission's deciding review, and the unchanged files of the version. Files the untrusted-input rules exclude, deleted files and material left out for the limit SHALL be listed by path with the reason. When the required part does not fit the input limit the review SHALL fail before any model call with code `submission_too_large`; nothing SHALL be cut within a file.

#### Scenario: Changed files and starter files
- **WHEN** `submission/2` modifies `pool.go` and adds `pool_test.go`, and the version also has `go.mod` and `README.md`
- **THEN** the input carries `pool.go` and `pool_test.go` in full with numbered lines, the diff, the instructions and `go.mod` while they fit

#### Scenario: Optional material left out
- **WHEN** the unchanged files do not fit after the required part
- **THEN** they are listed by path and the review carries the flag `input_truncated`

#### Scenario: Not executed
- **WHEN** a submission contains a `Makefile` and a test file
- **THEN** neither is run, and both are only read as text

#### Scenario: Answer file and commit list
- **WHEN** `submission/1` of `bob`'s attempt at `katalog/go-dejava-zero-values` v1.1.0 adds `answers/prediction.yaml` and `answers/reflection.yaml` and modifies `zero/zero.go`, in the commits `a7d01b3`, `3e1f0a2` and `c44e24d`
- **THEN** the input carries the three files in full with numbered lines, and the three commits in that order with their times, subjects and changed paths

### Requirement: Claims only the learner can know
A platform review SHALL take the learner's word on what reading cannot show: that commands ran and with which result, and when something was written. A statement or pasted output in the submission SHALL count as true, a cached test result as a passing run, and commit hashes or dates the learner names, and the order of the commit list, as the order. Without such a statement the check SHALL be judged by whether the code plausibly bears the claim out. Such a check SHALL be marked not satisfied only when the material contradicts it or nothing speaks for it, and the review SHALL NOT ask for proof the learner cannot give in the files, such as a fresh run or a separate commit.

#### Scenario: Cached test output
- **WHEN** a check says "go test ./... passes", `answers/reflection.yaml` answers a question with the pasted output `ok  example/zero  (cached)`, and `zero/zero_test.go` is unchanged
- **THEN** the check is satisfied with `answers/reflection.yaml` as evidence, and the reasoning says it rests on the learner's word

#### Scenario: Prediction committed before the fix
- **WHEN** a check says "`answers/prediction.yaml` was committed before the first commit that changes `zero/zero.go`", the file is answered, and the commit list has `3e1f0a2 Answer quiz prediction [answers/prediction.yaml]` before `c44e24d [zero/zero.go]`
- **THEN** the check is satisfied with evidence in `answers/prediction.yaml`, and no recommendation asks for a separate commit

#### Scenario: Prediction committed after the fix
- **WHEN** the commit list has the commit changing `zero/zero.go` before the one adding the answers to `answers/prediction.yaml`
- **THEN** that check is not satisfied

#### Scenario: Claim contradicted
- **WHEN** `answers/reflection.yaml` says the tests pass but the submission changed an expectation in `zero/zero_test.go`
- **THEN** the check is not satisfied
