## Context

A kata today has two identifiers:

| Identifier | Example | Stable? | Where it shows |
|---|---|---|---|
| UUID, `katas.id` = `repositories.id` | `0193d1a2-7c4e-7b1f-9a55-3e2d1c0b9a87` | yes | nowhere a human looks |
| owner segment + name | `alice/go-worker-pool` | no | every URL: `/katas/alice/go-worker-pool`, `/api/v1/katas/alice/go-worker-pool`, `/git/alice/go-worker-pool.git` |

The *owner segment* is the owner's current handle, or `katalog` for platform katas (git-hosting
"Git endpoint"). It is looked up at request time: `repos.Service.Lookup(ctx, ownerSegment, name)`
resolves the handle to a user id and then finds `repositories` by `(owner_id, name)`. So when `alice`
becomes `alicia`, `/katas/alice/go-worker-pool` answers 404 and `/katas/alicia/go-worker-pool` works.
The katas spec pins this ("Owner renamed"), and the owner confirmed on 2026-11-28 that it stays: no
redirects for handle changes.

The UUID is stable but useless as a link: 36 characters, and a UUIDv7 (platform "Persistence
conventions") encodes its creation time in the first 48 bits. The shaping proposal
`docs/proposals/kata-lifecycle/` asks for a third identifier: short, stable, readable aloud, revealing
nothing. The follow-up change `kata-rename-delete` makes the need sharper, because names start to move
too.

Current shape of the code this change touches:

- `backend/migrations/00006_katas.sql`: `katas (id uuid PK → repositories.id, latest_version_id, created_at, updated_at)`.
- `backend/internal/katas/service.go`: `Create` inserts the `katas` row after `repos.Create`;
  `ensureKata` inserts it with `ON CONFLICT DO NOTHING` as a recovery path (a repository left without its
  `katas` row by a crash between the two transactions is healed by a retried create or by `Sync`).
- `backend/internal/katas/views.go`: `Detail` is the JSON of `GET /api/v1/katas/{owner}/{name}`,
  `POST /api/v1/katas` and `POST …/sync`.
- `backend/cmd/api/main.go`: the outer mux mounts `/api/v1/` (with `identity.Authenticate`, the session
  cookie middleware, and bearer tokens), `/oauth/…`, `/downloads/…`; Traefik sends only those prefixes
  to the api, everything else on `www` to the Angular app.

## Goals / Non-Goals

**Goals:**

- One short id per kata, assigned once, never reused for another kata, never changed.
- `https://www.katalog.acmealias.org/k/7m3q9xk2` leads to the kata page, also after a handle change and
  (after `kata-rename-delete`) after a kata rename, also deep into the page
  (`/k/7m3q9xk2/files/pool.go`).
- The short link respects visibility exactly as the kata page does.
- Authors see and copy the short link on the kata page.

**Non-Goals:**

- Short ids for attempts (`/a/…`) or other entities. The proposal mentions it as a later possibility;
  the scheme here would carry over, but nothing is built for it.
- Accepting short ids wherever a kata reference is accepted (`katalog start 7m3q9xk2`, MCP `get_kata`).
  Possible later; for now `<owner>/<name>` stays the only reference in api paths, CLI and MCP.
- Custom or vanity short ids.
- Redirects for handle changes (settled: no).

## Decisions

### 1. Format: 8 characters of lowercase Crockford base32, random

Alphabet `0123456789abcdefghjkmnpqrstvwxyz` (32 symbols, 5 bits each). 8 characters = 40 bits ≈
1.1 × 10¹². Collision odds by the birthday bound: with 10 000 katas, the chance that *any* two share an
id is about 10 000² / (2 × 2⁴⁰) ≈ 0.005 %; and a collision is not an error anyway (Decision 3).

Shown in lowercase because URLs are conventionally lowercase and the rest of the kata URL is
(repository names are `^[a-z0-9]+(-[a-z0-9]+)*$`). Matched case-insensitively on input, so
`/k/7M3Q9XK2` works when someone types it from a slide.

Rejected:

- **Derived from the UUID** (e.g. base32 of the UUID's last 40 bits). Deterministic and needs no
  column, but a UUIDv7's leading bits are a timestamp and its trailing bits are random only by
  convention of the generator; deriving makes the short id an encoding of internal data, which the
  proposal explicitly rules out ("reveal nothing").
- **Sequential ids** (`/k/1`, `/k/2`, …). Shortest, but enumerable: anyone could walk the catalogue,
  including counting drafts by the 404 gaps.
- **6 characters (30 bits)**. Shorter, but ~1 billion values make collisions on insert noticeably more
  frequent at scale and leave little room; 8 is still short enough to read aloud.
- **Crockford's decoding aliases** (reading `i`/`l` as `1` and `o` as `0` on input). Crockford's
  specification suggests it; it would make `/k/7m3q9xkl` and `/k/7m3q9xk1` the same link. Rejected for
  now: ids are copied, not typed from memory, and aliases are a second spelling of every link that
  tests and caches would need to know. Adding them later is backwards compatible; removing them would
  not be.

### 2. Storage: a column on `katas`, back-filled by the migration in SQL

```sql
-- +goose Up
ALTER TABLE katas ADD COLUMN short_id text;
-- back-fill: see below
ALTER TABLE katas ALTER COLUMN short_id SET NOT NULL;
ALTER TABLE katas ADD CONSTRAINT katas_short_id_key UNIQUE (short_id);
ALTER TABLE katas ADD CONSTRAINT katas_short_id_format CHECK (short_id ~ '^[0-9a-hjkmnp-tv-z]{8}$');
-- +goose Down
ALTER TABLE katas DROP COLUMN short_id;
```

The back-fill draws the randomness from `gen_random_uuid()`, which is built into PostgreSQL 13+ (the
stack runs `postgres:17-alpine`) and uses the server's cryptographically strong generator. Its bytes 0–5
are fully random in a version 4 UUID; each byte modulo 32 is uniform (256 = 8 × 32), so taking bytes
0–5 and 9–10 (avoiding the version and variant bits in bytes 6 and 8) yields 8 uniform characters:

```sql
UPDATE katas SET short_id = (
  SELECT string_agg(substr('0123456789abcdefghjkmnpqrstvwxyz', 1 + get_byte(b, i) % 32, 1), '' ORDER BY i)
  FROM (SELECT uuid_send(gen_random_uuid()) AS b) r, unnest(ARRAY[0,1,2,3,4,5,9,10]) AS i
) WHERE short_id IS NULL;
```

Correction found during implementation: as written, this subquery does not reference the outer row, so
PostgreSQL evaluates it once and gives **every** kata the same id (and the duplicate loop below would
never end). `backend/migrations/00011_kata_short_ids.sql` adds `katas.id` to the inner `SELECT`
(`SELECT uuid_send(gen_random_uuid()) AS b, katas.id`), which makes it correlated and evaluated per row;
`TestKataShortIDBackfill` in `backend/internal/db/db_test.go` back-fills 200 katas and checks they are
distinct.

This is followed by a `DO` block that redraws any id occurring twice until none does (a loop that in practice
runs zero times). Migrations here are SQL only (`backend/migrations/migrations.go` embeds `*.sql` for
goose), which is why the back-fill is SQL and not Go.

Rejected:

- **A column on `repositories`** (every repository gets a short id). Would serve the later `/a/…` idea
  too, but attempts, workspaces, personas and agents have no use for it today, and the proposal names
  `katas.short_id`. If attempts get short links, they get their own column; a shared namespace is not
  needed because `/k/` and `/a/` are separate prefixes.
- **A separate `short_links` table** (short id → entity). More general, one more join on every kata
  read, and nothing else would use it.
- **Back-filling lazily** (on first read). Leaves the column nullable forever and every reader must
  handle "no short id yet".

### 3. Assignment on creation: draw in Go with `crypto/rand`, redraw on collision

`katas.Service.Create` and `ensureKata` generate the id with `crypto/rand` (8 random bytes, each
`% 32`). The insert of the `katas` row includes it; a unique violation on `katas_short_id_key` (detected
via the PostgreSQL error code `23505` and the constraint name) draws again, up to 5 times, then fails
with a 500. `ensureKata`'s `ON CONFLICT DO NOTHING` must be narrowed to the primary key
(`ON CONFLICT (id) DO NOTHING`), otherwise a short-id collision would be silently swallowed and the row
not inserted.

Rejected: generating in SQL with a column default. That would make every insert path automatic, but
PostgreSQL cannot retry a unique violation inside a default; the application would need the retry
anyway.

### 4. `/k/` is served by the api, outside `/api/v1`, with session authentication

```
browser ──GET https://www.katalog.acmealias.org/k/7m3q9xk2──► Traefik
        PathPrefix(`/k/`) on www ──► api: katas short-link handler
            lookup katas.short_id = lower('7m3q9xk2') → repository → owner segment, name
            may the requester read it? (same rule as the kata page)
        ◄── 302 Location: /katas/alice/go-worker-pool
browser ──GET /katas/alice/go-worker-pool──► Traefik ──► ui (Angular) ──► kata page
```

- Mounted on the outer mux in `backend/cmd/api/main.go` as `GET /k/{id}` and `GET /k/{id}/{rest...}`,
  wrapped in `identity.Authenticate` so the session cookie (path `/`, set on the www host) identifies
  the requester. That makes a draft's short link work for its owner in the browser. Bearer tokens are
  not needed here: an api client has no reason to use `/k/`.
- Visibility uses the same check as the kata endpoints (`find` in `backend/internal/katas/handlers.go`:
  kind `kata`, and a draft only for users who `repos.CanWrite`). The check is shared, not copied, so
  that `kata-rename-delete` changing "who may see a kata" (private katas) changes both at once.
- The location is a path (`/katas/…`), not an absolute URL, so it stays on whatever host the request
  came to.
- `{rest...}` and the raw query string are appended unchanged. Go's `ServeMux` has already cleaned the
  path (no `..` segments survive), and the target is the Angular app on the same host, which treats
  the rest as route segments; nothing here touches the file system.
- Status 302 (*Found*, temporary), not 301 (*Moved Permanently*): browsers cache 301 indefinitely, and
  the target of a short link changes whenever the kata or its owner is renamed.
- Unknown or unreadable short id: status 404 with a minimal HTML body ("No kata at this link", with a
  link to `/katas`) when the request accepts `text/html`, else the JSON error envelope with code
  `not_found` as elsewhere in the api.

Rejected:

- **Resolving `/k/…` in the Angular app** (a route `/k/:id` that calls a lookup endpoint and
  navigates). Needs no Traefik route, but only works in a browser running the app: a link opened with
  `curl`, fetched by a chat client for its preview, or followed by an agent would get the app shell and
  no redirect. The proposal asks for an HTTP 302.
- **Redirecting unknown ids to the app's not-found page** (302 to `/not-found`). Turns an error into
  a success status for every non-browser client.

### 5. Responses: `shortId` and `shortUrl` on kata detail responses only

`Detail` (`views.go`) gains `ShortID string \`json:"shortId"\`` and `ShortURL string \`json:"shortUrl"\``,
the latter built like the clone URL from `KATALOG_PUBLIC_URL` (`repos.Service.CloneURL` pattern):
`<public URL>/k/<short id>`. `Detail.Summary` is also the catalogue list item; the short fields go on
`Detail`, not `Summary`, so catalogue and search items do not grow.

Rejected: on every list item. Nothing that renders a list needs the short link, and search results are
paged up to 50 at a time.

### 6. Web: the short link in the kata page header

`frontend/projects/www/src/app/pages/kata/kata.html` is the parent of the Overview and Files tabs as
`kata-files` leaves it. The short URL goes in its header (`kt-page`'s meta row), shown without the
scheme (`www.katalog.acmealias.org/k/7m3q9xk2`) with a copy control from the shared kit (the copy
pattern of `kt-copy-command`, which `kata-files` already uses for the clone command). Being in the
parent, it is visible on both tabs.

This is a new web-app requirement ("Kata short link") rather than an edit of "Kata page", because
`kata-files` (archived 2026-11-28) has just rewritten "Kata page", and the short link is a separate
concern that should not grow that requirement further.

### 7. Traefik and docs

`development/docker-compose.yml`, api service labels, next to `katalog-downloads`:

```yaml
- "traefik.http.routers.katalog-shortlinks.rule=Host(`www.${BASE_DOMAIN}`) && PathPrefix(`/k/`)"
- "traefik.http.routers.katalog-shortlinks.tls=true"
- "traefik.http.routers.katalog-shortlinks.service=katalog-api"
```

The catch-all `katalog-ui` router has priority 1, so the longer, more specific rule wins without an
explicit priority. `docs/development.md`'s routing table gains `www.$BASE_DOMAIN | /k/… | api (short
links)`. Production deployment notes, when they exist, need the same route.

## Risks / Trade-offs

- [The short link of a draft tells others nothing, but its 404 vs. 302 tells the owner's session apart]
  → Same as the kata page; nothing new is revealed.
- [`/k/` becomes a reserved first path segment of the web app] → The Angular router has no `/k` route
  and must not get one; noted in the task list.
- [A collision loop in the migration on a huge table] → Expected iterations ≈ 0 at this scale; the
  loop is bounded by the number of duplicates.
- [The `ON CONFLICT` narrowing in `ensureKata` changes recovery behaviour] → Only in that a short-id
  collision now raises instead of silently not inserting; the retry covers it. Covered by a test that
  forces a collision.

## Migration Plan

1. Deploy: the api applies the migration at startup ("Migrations at startup"); all existing katas get
   short ids before the api listens.
2. Add the Traefik route in the same deploy; without it `/k/…` reaches the Angular app, which shows
   its not-found page (harmless, just not working).
3. Rollback: revert the code and run the migration's `Down` (drops the column). Short links handed out
   in the meantime stop working; nothing else depends on them.

## Open Questions

None. Overlap with in-flight changes: none of this change's MODIFIED requirements ("Public metadata")
is touched by `kata-files`, `kata-export`, `questionnaires`, `cli-self-update` or `cli-device-login`.
The kata page header it extends is the one `kata-files` (archived 2026-11-28) reshaped; the deltas
are written against the specs as they are after that archive.
