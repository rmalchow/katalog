## ADDED Requirements

### Requirement: Quick search
Anyone, including anonymous clients, SHALL be able to search katas and users at once with `GET /api/v1/search`, given `q` of 1 to 100 characters after trimming and an optional `limit` from 1 to 10 (default 5); other values SHALL be rejected with status 400 and code `bad_request`. The answer SHALL hold two groups of at most `limit` entries each. `katas` SHALL hold catalogue listing items of katas the kata search could return whose search text matches the query's words by full-text matching, the last word also matching as the start of a word, ordered as full-text matching ranks them and then newest first; semantic matching SHALL NOT be used. `users` SHALL hold the handle and display name of active users whose profile the requester may see and whose handle, or a word of whose display name, starts with the query text, case-insensitively, those matching by handle first, then by handle alphabetically.

#### Scenario: Grouped answer
- **WHEN** the published kata `alice/go-worker-pool` is titled `Worker pool with channels`, the active user `chandra` with display name `Chandra Rao` has a `public` profile, and an anonymous client requests `GET /api/v1/search?q=chan`
- **THEN** it receives status 200 with `go-worker-pool` among `katas` and `{"handle":"chandra","displayName":"Chandra Rao"}` among `users`

#### Scenario: Display name word
- **WHEN** a signed-in client requests `q=rao` and `chandra`'s display name is `Chandra Rao`
- **THEN** `chandra` is among `users`

#### Scenario: Hidden profile
- **WHEN** `carol` has the effective visibility `signed_in` and an anonymous client requests `q=car`
- **THEN** `carol` is not among `users`, and a signed-in client requesting the same finds her

#### Scenario: Private and draft katas
- **WHEN** only a draft and a private kata match the query text
- **THEN** `katas` is empty, also for their owner

#### Scenario: No semantic search
- **WHEN** semantic search is configured and a client requests `q=concurrency`
- **THEN** no embeddings request is made

#### Scenario: Limit
- **WHEN** 12 katas and 8 users match and a client requests `limit=3`
- **THEN** the answer holds 3 katas and 3 users

#### Scenario: Invalid query
- **WHEN** a client requests `q=%20%20` or `limit=11`
- **THEN** it receives status 400 with code `bad_request`
