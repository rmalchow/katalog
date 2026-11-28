## MODIFIED Requirements

### Requirement: Kata search
Anyone, including anonymous clients, SHALL be able to search published katas with `GET /api/v1/search/katas`. The search SHALL consider only each kata's latest version and SHALL never return drafts or private katas. Each result SHALL contain the kata's catalogue listing item, a score, how it matched (`fulltext`, `semantic`, `both`, or `filters` when no query text is given) and its rank in each list that found it. With query text, results SHALL be ordered by score, highest first; without, by the requested browse order. Results SHALL NOT contain kata content or excerpts of the indexed text. The response SHALL state whether semantic search contributed (`used`), was not applicable or not configured (`off`), or failed (`unavailable`).

#### Scenario: Anonymous search
- **WHEN** an anonymous client requests `GET /api/v1/search/katas?q=worker%20pool`
- **THEN** it receives status 200 with results carrying title, summary, licence and classification, and without instructions, checks, author emails or text excerpts

#### Scenario: Draft not found
- **WHEN** a draft's text matches the query
- **THEN** the draft is not among the results, also for its owner

#### Scenario: Private kata not found
- **WHEN** `alice` made `go-worker-pool` private and its text matches the query
- **THEN** the kata is not among the results, also for `alice`, by full text and by semantic matching

#### Scenario: Only the latest version counts
- **WHEN** only an older version of a kata contains the query's words
- **THEN** that kata is not a full-text result

#### Scenario: No query text
- **WHEN** a client requests `GET /api/v1/search/katas?language=go` without `q` and `sort`
- **THEN** the published katas listing `go` are returned newest first with `matchedBy` `filters` and `semantic` `off`
