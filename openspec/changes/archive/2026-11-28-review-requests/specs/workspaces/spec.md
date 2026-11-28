## ADDED Requirements

### Requirement: Human review guidance
The generated `AGENTS.md` and the skill for reviewing a submission SHALL explain that a learner can ask the kata's authors for a human review of their latest submission with `katalog review request` or the MCP tool `request_human_review`, that the agent SHALL offer this only after its own AI review or when the learner asks for a second opinion, and SHALL request it only with the learner's explicit consent because a human review costs the author's time, and that the request and its message are visible to signed-in users.

#### Scenario: Review skill
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-review/SKILL.md` names `katalog review request` and `request_human_review` and requires asking the learner first
