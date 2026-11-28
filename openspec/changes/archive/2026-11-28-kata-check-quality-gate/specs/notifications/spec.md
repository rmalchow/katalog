## MODIFIED Requirements

### Requirement: Kata check notifications
When a check of a version is stored, when an admin releases a version, and when a version is published marked as not checked under the policy `allow`, a notification of type `kata_version_checked` SHALL be created for every user who may write the kata, naming the kata, the version, its new state, for a held version its hold reason, and the number of findings with a recommendation, and linking to the kata's Settings tab; at most one SHALL exist per user, version and event. Its defaults SHALL be inbox on and email off. When a version becomes `held`, a notification of type `kata_check_flagged` SHALL be created for every active admin who may not write the kata, naming the kata, the version, the hold reason and the number and paths of the findings of severity `flag`, and linking to `/admin/ai`; at most one SHALL exist per user and check, and its defaults SHALL be inbox on and email on. Neither SHALL contain model-written text. Dry runs and failed checks SHALL NOT create either.

#### Scenario: Published with recommendations
- **WHEN** the check of `alice/go-worker-pool` `v1.1.0` is stored with outcome `advice` and two findings
- **THEN** `alice` has a `kata_version_checked` notification saying `v1.1.0` was published with 2 recommendations, linking to `/katas/alice/go-worker-pool/settings`

#### Scenario: Held
- **WHEN** the check of `v1.1.0` is stored flagged with one `flag` finding in `TEACHER.md`
- **THEN** `alice` has a `kata_version_checked` notification saying `v1.1.0` is held with 1 safety issue, and every active admin has one `kata_check_flagged` notification naming `v1.1.0`, one finding and `TEACHER.md`, linking to `/admin/ai`, and is emailed by default

#### Scenario: Platform kata
- **WHEN** a version of `katalog/go-worker-pool` becomes held
- **THEN** every active admin has a `kata_version_checked` notification and no `kata_check_flagged` notification for it

#### Scenario: Dry run
- **WHEN** `alice`'s dry run of `main` ends flagged
- **THEN** no notification is created

#### Scenario: Held for quality
- **WHEN** the check of `v1.1.0` is stored flagged with only quality flags
- **THEN** `alice` has a `kata_version_checked` notification saying `v1.1.0` is held because it does not meet our quality criteria
