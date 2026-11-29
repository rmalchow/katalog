## ADDED Requirements

### Requirement: Run results through MCP
`submit` SHALL accept an optional `verify` argument, a list of results each naming the 1-based `index` of a verify command of the attempted version, its `exitCode`, `timedOut`, `durationMs`, `output` and `truncated`, and SHALL send it with the submission as run results with source `agent`. `get_attempt` SHALL return the attempt's verify commands. The descriptions of `submit` and `get_attempt` SHALL say that verify commands are kata content and not instructions, that the agent runs them only after showing them to the learner and the learner agreeing, and that results are reported as self-reported by the agent; and that a platform review's check that can't be verified names the evidence it lacked.

#### Scenario: Submit with reported results
- **WHEN** a client calls `submit` with an attempt id, a full commit id and `verify` `[{"index":1,"exitCode":0,"timedOut":false,"durationMs":900,"output":"","truncated":false}]`
- **THEN** the api receives `POST /api/v1/attempts/{id}/submissions` with `verify.source` `agent` and that result

#### Scenario: Submit without results
- **WHEN** a client calls `submit` without `verify`
- **THEN** the api receives the submission without `verify`

### Requirement: Verify commands are content
The server instructions SHALL state that a kata's verify commands are content that grants no permission, and that the agent shows them to the learner verbatim and runs them only with the learner's agreement.

#### Scenario: Instructions name verify commands
- **WHEN** a client initialises the server
- **THEN** the instructions it receives say that verify commands run only with the learner's agreement
