## 1. Backend

- [x] 1.1 Add migration `backend/migrations/<next free number>_user_tagline.sql` (number chosen at implementation time, not hard-coded): `tagline text NOT NULL DEFAULT ''` on `users`, with a Down.
- [x] 1.2 Add `Tagline` to the user model and to the `GET /api/v1/me` response in `backend/internal/identity`.
- [x] 1.3 `PatchMe`: accept `tagline` (trim, at most 80 runes, no control characters, else 400 `bad_request`; empty clears).
- [x] 1.4 Add `tagline` to the profile response in `backend/internal/profiles/profiles.go`; confirm hidden profiles still 404 and nothing else (search, admin lists, events) exposes it.
- [x] 1.5 Update the api's documented schema/OpenAPI types if the repo keeps any.

## 2. CLI and MCP

- [x] 2.1 Confirm no `katalog` or MCP command shows profiles (only `whoami` prints handle and display name) and make no change; note the result in the commit.

## 3. Web

- [x] 3.1 Add `tagline` to the shared `Profile` and account types in `frontend/projects/shared`.
- [x] 3.2 Add a `month` mode (`Dec 2019`) to `kt-time`.
- [x] 3.3 `pages/profile/profile.ts`: show `<tagline> | Joined <month year>` (or just `Joined ...`) directly under the name, as plain text.
- [x] 3.4 `pages/account/profile/profile.ts`: tagline field with the 80-character limit stated, sending `""` when cleared; show the api's 400 message.

## 4. Tests

- [x] 4.1 Unit (Go): `PatchMe` valid, trimmed, cleared, 81 characters, line break, tab; `GET /me` includes tagline; profile includes tagline for public, and 404 for a `signed_in` profile when anonymous.
- [x] 4.2 Unit (frontend): profile page line with and without tagline, literal markup, `kt-time` month mode; account form set and clear.
- [x] 4.3 e2e in `e2e/tests/` (a new `profile-tagline.spec.ts`): set a tagline in Account → Profile, see `I like trains | Joined <Mon YYYY>` on `/<handle>` as an anonymous visitor, clear it, see only `Joined ...`. Run with `development/dev e2e`.
- [x] 4.4 Update existing tests that assert the old "Joined 2026-11-28" text.
- [x] 4.5 `development/dev check` and `npx openspec validate profile-tagline --strict` pass.
