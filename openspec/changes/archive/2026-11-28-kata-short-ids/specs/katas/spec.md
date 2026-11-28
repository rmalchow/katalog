## ADDED Requirements

### Requirement: Short ids
Every kata SHALL have a short id of 8 characters from the Crockford base32 alphabet (the digits and the lowercase letters without `i`, `l`, `o` and `u`), drawn at random when the kata is created, unique among katas and never changed. Short ids SHALL NOT be derived from any other identifier of the kata. Katas that exist when short ids are introduced SHALL receive one as well.

#### Scenario: New kata
- **WHEN** `alice` creates the kata `go-worker-pool`
- **THEN** the response carries a `shortId` such as `7m3q9xk2`, eight characters of `0123456789abcdefghjkmnpqrstvwxyz`

#### Scenario: Existing katas
- **WHEN** the api starts on a database whose katas have no short ids
- **THEN** every kata has a short id afterwards and no two are equal

#### Scenario: Owner renamed
- **WHEN** the owner of `alice/go-worker-pool` changes their handle to `alicia`
- **THEN** the kata's short id is unchanged

### Requirement: Short links
`GET <public URL>/k/<short id>` SHALL answer status 302 with the location `/katas/<owner>/<name>` of the kata's current owner segment and name, and a request for `/k/<short id>/<rest>` SHALL be redirected to `/katas/<owner>/<name>/<rest>`; the query string SHALL be kept. The short id SHALL be matched case-insensitively. A short id that names no kata, or a kata the requester may not read, SHALL be answered with status 404. Short links SHALL need no sign-in for katas readable by anyone and SHALL recognise the requester's browser session.

#### Scenario: Short link
- **WHEN** a browser opens `https://www.katalog.acmealias.org/k/7m3q9xk2`, the short link of `alice/go-worker-pool`
- **THEN** it receives status 302 with location `/katas/alice/go-worker-pool`

#### Scenario: Rest and query carried over
- **WHEN** a client requests `/k/7m3q9xk2/files/pool.go?version=v1.0.0`
- **THEN** the location is `/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0`

#### Scenario: Upper case
- **WHEN** a client requests `/k/7M3Q9XK2`
- **THEN** it is redirected as for `/k/7m3q9xk2`

#### Scenario: After a handle change
- **WHEN** `alice` changed her handle to `alicia` and a client requests `/k/7m3q9xk2`
- **THEN** the location is `/katas/alicia/go-worker-pool`

#### Scenario: Owner's draft
- **WHEN** `alice`, signed in, opens the short link of her draft `rust-lifetimes`
- **THEN** she is redirected to `/katas/alice/rust-lifetimes`

#### Scenario: Another user's draft
- **WHEN** `bob` or an anonymous client requests the short link of `alice`'s draft
- **THEN** it receives status 404

#### Scenario: Unknown short id
- **WHEN** a client requests `/k/zzzzzzzz` and no kata has that short id
- **THEN** it receives status 404

## MODIFIED Requirements

### Requirement: Public metadata
Anyone, including anonymous clients, SHALL be able to read a published kata's metadata with `GET /api/v1/katas/{owner}/{name}` and its versions with `GET /api/v1/katas/{owner}/{name}/versions`, highest precedence first. Metadata SHALL comprise owner, name, short id, short URL (`<public URL>/k/<short id>`), clone URL, creation time, the latest version's number, commit and publication time, and from the latest version's manifest the title, summary, licence, languages, tools, topics, difficulty, estimated minutes, prerequisites, suggested persona, author names and URLs, and each objective's id, title and description. Metadata SHALL NOT include author email addresses, checks or instructions.

#### Scenario: Anonymous kata page
- **WHEN** an anonymous client requests `GET /api/v1/katas/alice/go-worker-pool` for a published kata
- **THEN** it receives status 200 with title, licence and objective titles, and without checks, instructions or author emails

#### Scenario: Short link in the metadata
- **WHEN** a client requests `GET /api/v1/katas/alice/go-worker-pool` whose short id is `7m3q9xk2`
- **THEN** the response has `shortId` `7m3q9xk2` and `shortUrl` `<public URL>/k/7m3q9xk2`

#### Scenario: Versions listed
- **WHEN** versions `v1.0.0`, `v1.10.0` and `v1.9.0` are published
- **THEN** the versions list is `v1.10.0`, `v1.9.0`, `v1.0.0`

#### Scenario: Unknown kata
- **WHEN** a client requests a kata that does not exist or a repository of another kind
- **THEN** it receives status 404 with code `not_found`
