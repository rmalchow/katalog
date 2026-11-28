## ADDED Requirements

### Requirement: Abandoning attempts with the CLI
`katalog attempt abandon <attempt>` SHALL delete an attempt without submissions after the user typed its name on a terminal, or without asking with `--yes`; without a terminal and without `--yes` it SHALL fail with a usage error naming `--yes` and send no request. An attempt with submissions SHALL be abandoned without asking, and the output SHALL say that it was hidden instead of deleted and how to restore it. `katalog attempt restore <attempt>` SHALL restore an abandoned attempt. `katalog attempts` SHALL leave abandoned attempts out, and `--abandoned` SHALL list only them. Commands taking an attempt SHALL also find abandoned attempts.

#### Scenario: Nothing submitted
- **WHEN** `bob` runs `katalog attempt abandon go-worker-pool-3` on a terminal and types `go-worker-pool-3`
- **THEN** the api receives `DELETE /api/v1/attempts/{id}` and the output says the attempt was deleted

#### Scenario: Not confirmed
- **WHEN** `bob` types anything else at the prompt
- **THEN** nothing is deleted and the exit code is 1

#### Scenario: Submitted attempt
- **WHEN** `bob` runs `katalog attempt abandon go-worker-pool-1` for an attempt with one submission
- **THEN** the api receives `PUT /api/v1/attempts/{id}/abandoned` without a prompt, and the output names `katalog attempt restore go-worker-pool-1`

#### Scenario: Restore
- **WHEN** `bob` runs `katalog attempts --abandoned`, then `katalog attempt restore go-worker-pool-1`
- **THEN** the first lists `go-worker-pool-1`, and afterwards `katalog attempts --all` lists it again
