## MODIFIED Requirements

### Requirement: Search
`katalog search [words…]` SHALL search katas through the api with the words as query text and the flags `--language`, `--tool`, `--topic`, `--difficulty`, `--max-minutes`, `--owner`, `--for-me`, `--limit`, `--offset` and `--sort` as parameters, sending the user's token when logged in. It SHALL work without login except with `--for-me`. Human output SHALL state the positions shown and the total, and, when the answer has a `nextOffset`, the `--offset` that shows the next results.

#### Scenario: Anonymous search
- **WHEN** a user who is not logged in runs `katalog search worker pool --instance https://www.katalog.acmealias.org`
- **THEN** the results are listed with kata, version, difficulty, time and title

#### Scenario: For me needs login
- **WHEN** a user who is not logged in runs `katalog search --for-me`
- **THEN** the exit code is 3

#### Scenario: More results hint
- **WHEN** a user runs `katalog search --language go` and the api answers 20 results with `total` 61 and `nextOffset` 20
- **THEN** the output states results 1 to 20 of 61 and names `--offset 20`

#### Scenario: Next page
- **WHEN** a user runs `katalog search --language go --offset 20 --sort title`
- **THEN** the api is asked with `language=go`, `offset=20` and `sort=title`

#### Scenario: Paging in JSON
- **WHEN** a user runs `katalog search go --json`
- **THEN** stdout is the api's search answer including `total` and `nextOffset`
