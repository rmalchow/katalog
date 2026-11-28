## MODIFIED Requirements

### Requirement: AI budget notifications
When the AI spend of a UTC day or month reaches the warning threshold of the set daily or monthly budget cap, and again when it reaches that cap, a notification of type `ai_budget` SHALL be created for every active admin, stating the cap, the level, the spend, the cap amount and the day or month, and linking to `/admin/ai/usage`; at most one SHALL exist per admin, cap, period, cap amount and level. Its defaults SHALL be inbox on and email on.

#### Scenario: Warning
- **WHEN** the cap is 50 dollars with threshold 80 % and the spend of November 2026 reaches 40.12 dollars
- **THEN** every active admin has one `ai_budget` notification saying 80 % of the budget is spent, $40.12 of $50.00, linking to `/admin/ai/usage`, and is emailed by default

#### Scenario: Once per level
- **WHEN** further jobs finish after the warning while the spend stays below the cap
- **THEN** no further `ai_budget` notification is created

#### Scenario: Exhausted
- **WHEN** the spend reaches 50 dollars
- **THEN** every active admin has a second `ai_budget` notification saying that new platform reviews are refused and kata checks wait

#### Scenario: Daily warning
- **WHEN** the daily cap is 10 dollars with threshold 80 % and the spend of 2026-11-28 reaches 8.03 dollars
- **THEN** every active admin has one `ai_budget` notification saying 80 % of the daily budget is spent, $8.03 of $10.00 on 28 November 2026

#### Scenario: Daily exhausted
- **WHEN** the spend of 2026-11-28 reaches the daily cap of 10 dollars
- **THEN** every active admin has an `ai_budget` notification saying that new platform reviews are refused and kata checks wait until 00:00 UTC or a raised cap, and on 2026-11-29 the levels can be reached again
