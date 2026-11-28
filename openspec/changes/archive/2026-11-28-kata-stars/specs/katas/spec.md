## ADDED Requirements

### Requirement: Stars
A signed-in user who may read a kata SHALL be able to star it with `PUT /api/v1/katas/{owner}/{name}/star` and remove their star with `DELETE` on the same path, each answered with status 200, the kata's number of stars and whether the requester has starred it. A user SHALL hold at most one star per kata; starring a starred kata and unstarring a kata without the user's star SHALL change nothing and succeed. Every kata response SHALL carry `stars`, the number of users who starred the kata, and the kata detail SHALL carry `starred` for a signed-in requester. Stars SHALL be kept when a kata becomes private, and SHALL be visible only to those who may read the kata. Anonymous requests SHALL receive status 401, and a kata the requester may not read SHALL be answered with status 404.

#### Scenario: Star
- **WHEN** `bob` requests `PUT /api/v1/katas/alice/go-worker-pool/star` while 12 users have starred it
- **THEN** he receives status 200 with `stars` 13 and `starred` true

#### Scenario: Star twice
- **WHEN** `bob` stars `alice/go-worker-pool` a second time
- **THEN** he receives status 200 and `stars` is unchanged

#### Scenario: Unstar
- **WHEN** `bob` requests `DELETE /api/v1/katas/alice/go-worker-pool/star`
- **THEN** he receives status 200 with `starred` false and `stars` one less

#### Scenario: Owner stars
- **WHEN** `alice` stars her own kata `go-worker-pool`
- **THEN** the star is counted

#### Scenario: Counts in listings
- **WHEN** a client lists or searches katas
- **THEN** each kata carries `stars`

#### Scenario: Private kata
- **WHEN** `bob` starred `alice/go-worker-pool` and `alice` makes it private
- **THEN** `bob` receives 404 for the kata and its star, and when `alice` makes it readable again `bob`'s star is counted and `starred` is true for him

#### Scenario: Anonymous
- **WHEN** an anonymous client requests `PUT /api/v1/katas/alice/go-worker-pool/star`
- **THEN** it receives status 401
