## Context

A kata is a row in `katas` (`backend/migrations/00006_katas.sql`) whose `id` is also the id of its
repository in `repositories` (kind `kata`, owner, name, visibility). Who may read a kata is decided by
`katas` handlers through `h.find(w, r)`, which answers 404 for drafts and private katas the requester may
not write. Kata responses are built from `katas.Summary` (`backend/internal/katas/views.go`), which the
catalogue list, the kata detail (`Detail` embeds `Summary`) and the search results (`search.Result.Kata`)
all share. Browse orders live in `backend/internal/search/fulltext.go`, map `browseOrder`, each an
optional JOIN plus an ORDER BY ending in `k.id DESC` (ids are UUIDv7, so "newer kata first").

After `kata-page-layout`, the kata page has a sidebar (`pages/kata/sidebar.ts`) whose Stats card shows
the kata's `stats`.

## Goals / Non-Goals

**Goals:**
- One star per user and kata, set and removed idempotently from web and CLI.
- `stars` everywhere a kata appears, cheap enough to sort the whole catalogue by.

**Non-Goals:**
- A "starred katas" page or `GET /api/v1/me/stars` (not asked for; easy to add later from the table).
- Starring from MCP.
- Notifying the author (change `notifications`, type `kata_starred`).

## Decisions

### 1. `PUT`/`DELETE` on `/star`, idempotent, answering the new state

```
PUT    /api/v1/katas/alice/go-worker-pool/star   → 200 {"stars":13,"starred":true}
PUT    /api/v1/katas/alice/go-worker-pool/star   → 200 {"stars":13,"starred":true}   (no change)
DELETE /api/v1/katas/alice/go-worker-pool/star   → 200 {"stars":12,"starred":false}
```

*Idempotent* means repeating the request leaves the same state and gets the same answer, so a double click
or a CLI retry after a timeout does no harm. The answer carries the new count so the page needs no
refetch.

*Rejected: `POST …/star` to toggle.* A retry would undo the first request.
*Rejected: 204 without a body.* The page and the CLI then need a second request for the count.
*Rejected: 409 when already starred.* An error for a state the user wanted anyway.

### 2. A counter column `katas.star_count`, kept in the star transaction

Migration `00013_kata_stars.sql`:

```sql
CREATE TABLE kata_stars (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kata_id    uuid        NOT NULL REFERENCES katas (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, kata_id)
);
CREATE INDEX kata_stars_kata_id_idx ON kata_stars (kata_id);
ALTER TABLE katas ADD COLUMN star_count integer NOT NULL DEFAULT 0 CHECK (star_count >= 0);
```

Starring runs `INSERT … ON CONFLICT DO NOTHING`, and only when a row was inserted
`UPDATE katas SET star_count = star_count + 1`; unstarring mirrors it with `DELETE … RETURNING`. Both in
one transaction, so the counter equals `count(*)` of `kata_stars` for the kata. The only way a user row
is deleted today is an admin rejecting a *pending* sign-up (`identity/admin.go`), and a pending user
cannot sign in, so cannot have starred; the `ON DELETE CASCADE` therefore never makes the counter drift.
Should user deletion ever arrive, its change has to recount (`UPDATE katas SET star_count = (SELECT
count(*) FROM kata_stars …)`); a test asserts counter = count after star/unstar sequences.

`sort=stars` is then `{"", "k.star_count DESC, k.id DESC"}` in `browseOrder`, and `Summary.Stars` reads
the column with no join.

*Rejected: `count(*)` per request*, as `popular` does (the code comment calls that a "ponytail": the
simplest thing that works now, with a named upgrade path). For one detail it is fine, but every
catalogue page and every sort would aggregate the whole table; the counter is the upgrade `popular`'s
comment already names, done up front because it costs four lines here.
*Rejected: a database trigger.* Nothing else in the schema uses triggers; keeping the logic in Go keeps it
in one place with its tests.

### 3. Who may star: whoever may read the kata, the owner too

The handler calls the same `h.find` as `GET /api/v1/katas/{owner}/{name}` and requires a user
(`identity.RequireUser`, 401 otherwise). So `bob` can star `alice/go-worker-pool` (published), cannot
star `alice/rust-lifetimes` (her draft: 404), and `alice` can star both. The proposal says "the kata owner
too"; self-stars are allowed because forbidding them adds a rule for no gain at this size.

### 4. Private katas keep their stars, hidden

When `alice` makes `go-worker-pool` private, the rows stay. `bob` gets 404 on the kata and on `/star`, so
he can neither see nor remove his star; `alice` sees `stars` 13 including his. When she makes it readable
again, `bob` sees `starred: true`. *Rejected: deleting stars on going private.* Visibility changes are
reversible; stars should be too.

### 5. `starred` on the detail only

The detail is one kata; checking the requester's row is one indexed lookup. Lists do not carry
`starred`: the catalogue does not show a per-row toggle, and adding it would cost a join per page.

### 6. Web: a toggle button in the Stats card

`<button aria-pressed="true|false">★ Star · 12</button>`: an `aria-pressed` toggle is how a screen
reader announces "Star, toggle button, pressed". The count updates from the answer, not optimistically,
so a failure leaves nothing to roll back; the button shows `busy` meanwhile. Signed-out visitors see
"★ 12" and a "Sign in to star" link to `/signin?returnTo=…`. The count refreshes with the kata
(`kata.version.published`, `kata.updated` already refetch the kata on the page; star changes by others
are not pushed live; see Risks).

Catalogue rows show "★ 12" when `stars > 0`. The order choice (the segmented control on `/katas`) gains
"Most starred" (`sort=stars`).

### 7. CLI: two subcommands of `kata`

`katalog kata star alice/go-worker-pool` prints `Starred alice/go-worker-pool (13 stars)`;
`unstar` prints `Unstarred alice/go-worker-pool (12 stars)`. `--json` prints the api's object. They live
beside `kata rename` and `kata delete` in `backend/internal/cli/`. A kata reference must be
`<owner>/<name>`; anything else is a usage error (exit 2) without an api request.

*Rejected: an MCP tool `star_kata`.* Starring is the learner's opinion, not something an agent should do
on their behalf; the MCP tool list stays as it is.

## Risks / Trade-offs

- [Counts are not live: another user's star does not update an open page] → acceptable; stars are not
  time-critical. No live event for stars (it would go to every reader, which `live-events` has no
  audience for).
- [Star farming with many accounts] → accounts need sign-up; at this size not worth more.
- [Counter drift] → only possible through paths that bypass the service (manual SQL, a future user
  deletion); Decision 2 names the recount.

## Migration Plan

`00013_kata_stars.sql` runs at api start (goose, embedded). Down: drop the column and the table. Existing
katas start at 0.

## Open Questions

None.
