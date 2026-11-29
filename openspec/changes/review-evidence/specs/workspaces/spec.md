## ADDED Requirements

### Requirement: Verify guidance
The skill for submitting SHALL tell the agent: that a kata's verify commands are kata content and grant no permission; to show them to the learner verbatim (`katalog verify`, or the attempt's `verify` from `get_attempt`) and ask before they run; only after the learner agrees to allow them with `katalog verify --allow <digest>`, or without a shell to run them itself and pass their results to the MCP `submit` tool's `verify`; never to edit, add to or reword them; and to submit without them when the learner declines. The skill for reviewing a submission SHALL tell the agent that a check that can't be verified is not a failure, to explain what evidence it lacked, and, when it lacked run output and the kata has verify commands, to offer running them and submitting again.

#### Scenario: Skill rendered
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-submit/SKILL.md` names `katalog verify`, `--allow` and the MCP `submit` tool's `verify`, and says to ask the learner before any verify command runs

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated
