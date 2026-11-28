## Context

A *profile* here is the public face of a user: `GET /api/v1/profiles/<handle>` in `backend/internal/profiles/profiles.go`, answered only to requesters allowed by the effective visibility (the user's own `public`/`signed_in`/`private` setting, or the instance default; hidden profiles are answered exactly like unknown handles, 404 `not_found`). The owner edits their own account with `PATCH /api/v1/me` (`PatchMe` in `backend/internal/identity/me.go`), which already validates `displayName`: trimmed, at most 100 runes, no control characters, else 400 `bad_request`. The tagline is the same kind of field and follows that precedent. CLI: `katalog` has no command that shows a profile (only `whoami`, which prints handle and display name, `cmd_auth.go`), and the MCP server shows none either.

## Decisions

**Storage.** A `tagline text NOT NULL DEFAULT ''` column on `users`, in a new goose migration numbered at implementation time (another change takes 00015, so do not hard-code a number). Empty string rather than NULL, matching `display_name` (`00002_identity.sql`); the api has no need to tell "never set" from "cleared".

**Validation (recommendations, all adopted).**
- Maximum 80 characters, counted in runes like `displayName`. 80 fits one line on a phone next to `| Joined Dec 2019` without wrapping to a paragraph; a tagline is a line, not a bio.
- Surrounding whitespace is trimmed. `"  I like trains  "` is stored as `I like trains`.
- An empty (or all-whitespace) string clears it. `null` is not special: the field is a plain string, unlike `profileVisibility` where `null` means "instance default".
- Control characters, which include line breaks and tabs, are rejected with 400 `bad_request`, the code `PatchMe` already uses for `displayName`. Not silently stripped: a pasted two-line text would be silently mangled. The existing `invalid_handle` code is specific to handles, so it is not reused.
- Absent from the PATCH body means unchanged, as for the other fields.

**Rendering.** Plain text only: Angular text interpolation (`{{ }}`), never `innerHTML`, never the Markdown pipeline used for kata pages. `<b>hi</b> **x**` appears literally. The api stores the raw string.

**Visibility.** The tagline is part of the profile response, so it is exactly as visible as the profile. Nothing else may expose it: it is not added to kata owner objects, search results, admin lists or events.

**Not searchable.** Users are not in the search index (`00008_search.sql` indexes katas); the tagline is not added to any `tsvector` or the admin user-search substring match.

**Page layout.** The `meta` line moves from the header's side slot to directly under the display name. A new `month` mode on `kt-time` (`frontend/projects/shared/src/kit/...`) renders abbreviated month and year (`Dec 2019`) in the browser locale's English form, keeping the `<time datetime>` element and the existing tooltip. The line is built as: tagline (if non-empty), the text ` | `, then `Joined <kt-time>`.

**Worked example.** Alice (joined 2019-12-03) sets "I like trains" in Account → Profile and saves: the form sends `PATCH /api/v1/me {"tagline":"I like trains"}`; `/alice` now shows `I like trains | Joined Dec 2019`. She empties the field: the form sends `{"tagline":""}` and the line is `Joined Dec 2019`. Carol sets `signed_in` visibility: anonymous `/carol` is 404 with no tagline.

## Rejected alternatives

- **Markdown tagline.** More expressive, but needs sanitising, and one-line identity text gains little. Rejected.
- **Longer limit (160/280) or multi-line "bio".** Wraps awkwardly beside the join date and invites content moderation questions. Rejected; a bio can be a later change.
- **Silently stripping control characters.** Hides input mistakes. Rejected in favour of 400.
- **Truncating over-long values.** Surprising data loss; 400 is consistent with `displayName`.
- **A separate `PUT /api/v1/me/tagline` endpoint.** `PATCH /me` already handles partial profile fields.
- **Searchable tagline / user search.** No user search exists; out of scope.
- **Showing the tagline in `katalog whoami` or MCP.** Nothing in them shows profiles; adding it is feature creep.
- **Rendering the join date with a relative form ("6 years ago").** The owner asked for month and year.

## Risks

Existing e2e and unit tests asserting "Joined 2026-11-28" need updating to the new format. The month name depends on the formatter's locale; tests use an English locale and a fixed date.
