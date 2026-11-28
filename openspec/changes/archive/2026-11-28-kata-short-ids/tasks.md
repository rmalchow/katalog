## 1. Migration and generation

- [x] 1.1 `backend/migrations/000NN_kata_short_ids.sql` (next free number; check `ls backend/migrations` and in-flight changes): add `short_id`, back-fill from `gen_random_uuid()` bytes 0–5, 9, 10, redraw duplicates in a `DO` loop, then `NOT NULL`, `katas_short_id_key`, `katas_short_id_format`; `Down` drops the column (design Decision 2)
- [x] 1.2 Short id generator in `backend/internal/katas` (`crypto/rand`, alphabet `0123456789abcdefghjkmnpqrstvwxyz`) and a parser that lowercases and validates input; unit tests for alphabet, length, case-insensitive parsing, rejection of `i`/`l`/`o`/`u`
- [x] 1.3 `Kata.ShortID` in `models.go`; `Create` and `ensureKata` set it, retry up to 5 times on a unique violation of `katas_short_id_key`; `ensureKata` uses `ON CONFLICT (id) DO NOTHING` (Decision 3); test forcing a collision
- [x] 1.4 Migration test: a database with katas from before the migration ends with distinct, well-formed short ids

## 2. Api

- [x] 2.1 `Detail` gains `shortId` and `shortUrl` (`<public URL>/k/<id>`) for `GET`, `POST /api/v1/katas` and `sync`; `Summary` (list items) unchanged (Decision 5)
- [x] 2.2 Short-link handler `GET /k/{id}` and `GET /k/{id}/{rest...}` in `backend/internal/katas`, sharing the visibility check of `find`; 302 to `/katas/<owner>/<name>[/rest][?query]`; 404 as HTML for `Accept: text/html`, JSON envelope otherwise (Decision 4)
- [x] 2.3 Mount it on the outer mux in `backend/cmd/api/main.go` wrapped in `identity.Authenticate`
- [x] 2.4 Tests for every scenario in `specs/katas/spec.md` (new kata, back-fill, owner renamed, short link, rest and query, upper case, after a handle change, owner's draft with session, other user's draft, anonymous, unknown id, metadata fields)

## 3. Development stack

- [x] 3.1 `development/docker-compose.yml`: router `katalog-shortlinks` for `Host(www) && PathPrefix(/k/)` to `katalog-api` (Decision 7)
- [x] 3.2 `docs/development.md` routing table row for `/k/…`

## 4. Web

- [x] 4.1 `Kata` model in `frontend/projects/shared/src/models.ts` gains `shortId` and `shortUrl`
- [x] 4.2 Kata page header (parent of Overview/Files from `kata-files`) shows the short URL without scheme and a copy control; confirmation on copy (Decision 6)
- [x] 4.3 Page spec: short link shown on both tabs, copy writes `shortUrl`; no `/k` route is added to the Angular router

## 5. Verification

- [x] 5.1 `development/dev check` and `development/dev test` green; `npx openspec validate kata-short-ids --strict`
- [ ] 5.2 Through Traefik: `curl -sI https://www.katalog.acmealias.org/k/<id>` shows 302 to the kata page; the browser lands on the kata; a draft's short link 404s in a private window
