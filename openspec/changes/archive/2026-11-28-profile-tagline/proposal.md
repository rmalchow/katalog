## Why

The public profile `/<handle>` (`frontend/projects/www/src/app/pages/profile/profile.ts`) says very little about a person: an avatar, `@alice`, the display name and a "Joined 2026-11-28" line set apart from the header. The owner asked (2026-11-28, settled) for a way for users to say one short thing about themselves, a **tagline** (a single line of plain text such as "I like trains"), and for the join date to move next to it as a quieter, shorter "Joined Dec 2019".

## What changes

- Users get an optional tagline. They set and clear it in Account → Profile (`frontend/projects/www/src/app/pages/account/profile/profile.ts`), which already edits handle, display name and visibility.
- `GET /api/v1/profiles/<handle>` (the profile), `GET /api/v1/me` and `PATCH /api/v1/me` carry a new `tagline` field. The value is trimmed, at most 80 characters, no control characters; an empty string clears it. A bad value gets 400 `bad_request`, the same code `PATCH /api/v1/me` already uses for an over-long `displayName`.
- The public profile shows one line directly under the name:

  ```
  Before:  @alice                        After:  @alice
           Alice Example                         Alice Example
           Joined 2019-12-03                     I like trains | Joined Dec 2019
  ```

  With no tagline the line is just `Joined Dec 2019`. The `|` separator is the owner's wording and is kept.
- A migration adds the column; no existing row needs a value (the default is the empty string).

## Capabilities

### Modified Capabilities
- `profiles`: "Public profile" gains the tagline; hidden profiles keep hiding it.
- `identity`: "Account self-service" gains the tagline in read and update, with its validation.
- `web-app`: "Public profile page" gets the tagline line; "Account pages" gets the field.

## Impact

- backend: new migration (next free number at implementation time), `identity` user model and `PatchMe`, `profiles` response.
- frontend: `www` profile page, account profile form, a month-and-year format for `kt-time`, the shared `Profile` and account types.
- CLI/MCP: unchanged (see design.md).
- Tests: unit tests in `identity`, `profiles`, frontend specs, and a Playwright spec in `e2e/tests/`.
