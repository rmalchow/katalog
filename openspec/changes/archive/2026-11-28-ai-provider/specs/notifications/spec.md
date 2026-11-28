## ADDED Requirements

### Requirement: AI budget notifications
When the month's AI spend reaches the warning threshold of a set monthly budget cap, and again when it reaches the cap, a notification of type `ai_budget` SHALL be created for every active admin, stating the level, the spend, the cap and the month, and linking to `/admin/ai`; at most one SHALL exist per admin, month, cap and level. Its defaults SHALL be inbox on and email on.

#### Scenario: Warning
- **WHEN** the cap is 50 dollars with threshold 80 % and the spend of November 2026 reaches 40.12 dollars
- **THEN** every active admin has one `ai_budget` notification saying 80 % of the budget is spent, $40.12 of $50.00, linking to `/admin/ai`, and is emailed by default

#### Scenario: Once per level
- **WHEN** further jobs finish after the warning while the spend stays below the cap
- **THEN** no further `ai_budget` notification is created

#### Scenario: Exhausted
- **WHEN** the spend reaches 50 dollars
- **THEN** every active admin has a second `ai_budget` notification saying that new platform reviews are refused and kata checks wait
