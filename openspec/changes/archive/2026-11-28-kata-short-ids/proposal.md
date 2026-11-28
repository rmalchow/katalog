## Why

Every kata is addressed by its owner's handle and its name: the kata page of the example kata is
`https://www.katalog.acmealias.org/katas/alice/go-worker-pool`, its api address
`/api/v1/katas/alice/go-worker-pool`, its clone URL `/git/alice/go-worker-pool.git`. That address is
only as stable as the two words in it:

- when `alice` changes her handle to `alicia`, every old link answers 404. That is deliberate and stays
  so (katas spec, requirement "Katas", scenario "Owner renamed"; the owner confirmed on 2026-11-28 that
  handle changes get no redirects);
- the follow-up change `kata-rename-delete` lets authors rename katas, which moves the name part as well.

A link pasted into a chat, a workshop slide or a learner's notes should keep working through both. This
change gives every kata a **short id**: eight random characters such as `7m3q9xk2` that are assigned
once and never change. `https://www.katalog.acmealias.org/k/7m3q9xk2` then always leads to the kata,
wherever it currently lives.

It comes first of the two changes split out of the shaping proposal `docs/proposals/kata-lifecycle/`
because it is small and self-contained, and because the rename change can then print the short link as
"the link that will not break".

## What Changes

- **A short id per kata**, stored as a new column `katas.short_id`. "Short id" here means: 8 characters
  from the *Crockford base32* alphabet. Base32 is a way of writing numbers with 32 symbols instead of
  10; Douglas Crockford's variant uses the digits `0`–`9` and the letters without `i`, `l`, `o` and
  `u`, so that no character can be misread as another (`1`/`l`, `0`/`o`) and no accidental rude words
  appear (`u`). 8 such characters hold 8 × 5 = 40 random bits, about 1.1 trillion values. Example:
  `7m3q9xk2`.
  - New katas get one when they are created (`POST /api/v1/katas`, and `katalog kata create`, which
    calls it).
  - Existing katas get one from the migration that adds the column ("back-filled").
  - The id is random, not derived from the kata's UUID (`katas.id`, e.g.
    `0193d1a2-…`), so it reveals nothing about the kata or when it was created.
- **A short link endpoint** `GET /k/<short id>` on the www host. It answers *302 Found*, an HTTP
  redirect telling the browser to go to another address, here the kata page's current path:
  `/k/7m3q9xk2` → `/katas/alice/go-worker-pool`. Anything after the id is carried over:
  `/k/7m3q9xk2/files/pool.go?version=v1.0.0` → `/katas/alice/go-worker-pool/files/pool.go?version=v1.0.0`
  (the Files tab that `kata-files` adds). Drafts redirect only for those who may see them; for everyone
  else the short link answers 404, exactly like the kata page would.
- **Kata responses carry `shortId` and `shortUrl`** (`"shortId": "7m3q9xk2"`,
  `"shortUrl": "https://www.katalog.acmealias.org/k/7m3q9xk2"`): `GET`, `POST` and `sync` of a kata.
- **The kata page shows the short link** in its header with a copy control.
- **Traefik** (the reverse proxy in front of the development stack, configured with docker labels in
  `development/docker-compose.yml`) routes `PathPrefix(`/k/`)` on `www` to the api; the routing table in
  `docs/development.md` gains the row.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `katas`: new requirements "Short ids" and "Short links"; "Public metadata" gains `shortId` and
  `shortUrl`.
- `web-app`: new requirement "Kata short link" (the short URL with a copy control in the kata page
  header).

## Impact

- **Database**: one migration, `backend/migrations/000NN_kata_short_ids.sql` (next free number at
  implementation time: `00011` today, unless `questionnaires`, which has reserved `00011` in its draft,
  lands first). Adds the column, back-fills it, then makes it `NOT NULL` and unique.
- **Backend**: `backend/internal/katas` (generation on create and in the recovery path `ensureKata`,
  `shortId`/`shortUrl` on `Detail`, the `/k/` handler); `backend/cmd/api/main.go` mounts `/k/` outside
  `/api/v1` with session authentication.
- **Frontend**: `www` kata page header (`frontend/projects/www/src/app/pages/kata/kata.html`) and the
  shared `Kata` model.
- **Development stack**: one Traefik router label in `development/docker-compose.yml`, one row in
  `docs/development.md`.
- **Not affected**: git service, CLI, MCP, search, attempts. No new dependency, no new environment
  variable, no new deployment.
