## ADDED Requirements

### Requirement: Questionnaire guidance
The core template set SHALL render a skill `katalog-ask`, in the same format and location as the other core skills, that tells the agent to ask in chat for one or two quick questions and confirmations and to use a questionnaire for three or more questions, questions with code, and answers worth keeping; how to create one and wait for it with the CLI and with the MCP tools; that answers arrive only after the learner submits and that a decline is to be accepted; and never to ask for passwords, tokens or other secrets. `AGENTS.md` SHALL name the skill and the questionnaire commands and tools.

#### Scenario: Skill rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** it contains `.claude/skills/katalog-ask/SKILL.md` whose front matter has `name: katalog-ask`, and `AGENTS.md` names `katalog-ask`, `katalog questionnaire create` and `create_questionnaire`

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated
