## ADDED Requirements

### Requirement: Show-in-browser guidance
The core skills SHALL tell the agent that it can show the learner a Katalog page in tabs where the learner turned on following, with `katalog open` or the MCP tool `show_in_browser`, and that only the learner can turn following on; to show the attempt after starting or resuming it and after posting a review; that creating a questionnaire shows it in a following tab by itself; to give the learner the URL once when nothing was shown; and not to show pages for every small step.

#### Scenario: Skills name the tools
- **WHEN** a workspace is generated for `claude-code`
- **THEN** `.claude/skills/katalog-start/SKILL.md`, `katalog-resume` and `katalog-review` name `katalog open` and `show_in_browser`, and `katalog-ask` says that a new questionnaire is shown in a following tab

#### Scenario: Existing workspace
- **WHEN** the api starts with this template set and a workspace was generated before it
- **THEN** that workspace is reported with `outdated` `true` until it is regenerated
