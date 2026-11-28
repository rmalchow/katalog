## ADDED Requirements

### Requirement: Kata check escalation
Kata checks with trigger `publish` or `dry_run` SHALL escalate as the ai-provider capability defines it, with the kata check task's escalation model; checks with trigger `deferred` or `recheck` SHALL NOT escalate, also when they are sent as single requests. The outcome, the version's state and a shared result SHALL follow from the answer the check uses, which after an escalation is the escalated answer; while the escalation runs the version SHALL stay `pending_check`. Each check SHALL carry its escalation, `fromModel`, `fromConfidence` and `model`, or null when it was not escalated, and a shared result SHALL carry the escalation of the check it was taken from.

#### Scenario: Escalated publish check
- **WHEN** the check of `v1.2.0` by `anthropic/claude-haiku-5.5` answers `flagged` with confidence `low` and the escalated answer of `anthropic/claude-sonnet-5.5` is `advice`
- **THEN** `v1.2.0` is published, and its check has outcome `advice` and escalation `{"fromModel":"anthropic/claude-haiku-5.5","fromConfidence":"low","model":"anthropic/claude-sonnet-5.5"}`

#### Scenario: Re-check never escalates
- **WHEN** a re-check answers with confidence `low` while a kata check escalation model is configured
- **THEN** no escalation request is sent and the check's escalation is null
