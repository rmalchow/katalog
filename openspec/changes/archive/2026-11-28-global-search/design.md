## Context

### What exists

- **Kata search** (spec `search`): `GET /api/v1/search/katas` (`backend/internal/search/`).
  - It combines *full-text matching*: PostgreSQL text search over each kata's latest version. A kata
    matches when its text contains any of the query's words "after normalisation", meaning lowercased and
    stemmed, so "channels" and "channel" are the same word.
  - It also combines *semantic matching*: the query is turned into a vector by an embeddings service and
    the nearest katas are looked up in Qdrant. This takes up to 3 seconds and costs an embeddings call.
  - The two lists are merged by *rank fusion* (each kata scores `1/(60 + rank)` per list it is in).
  - Results are catalogue listing items (`katas.Summary`: owner, name, title, summary, languages, tools, …).
- **Facet suggestions** (`GET /api/v1/search/katas/facets`) power the filter comboboxes of `/katas`.
- **Users** can be searched only by admins: `GET /api/v1/admin/users?q=ALI` matches handle, **email** or
  display name as a substring. Emails make it admin-only by nature.
- **Profile visibility** (spec `profiles`): each profile is `public` (everyone), `signed_in` (signed-in
  users) or `private` (owner and admins). A profile someone may not see is answered "exactly like a
  handle that does not exist". The default is `public` on SaaS and `signed_in` on self-hosted instances.
- **The autocomplete control** `kt-combobox` (`frontend/projects/shared/src/kit/data/combobox.ts`):
  - It is a WAI-ARIA combobox. Focus stays in the input, and the active option is named by
    `aria-activedescendant`.
  - It has a `source` function `term → options`, a 200 ms debounce, and discards superseded answers.
  - It *commits* a value (emits `committed`) on choosing an option, on Enter, on Tab on an active option,
    and when the input loses focus with edited text.
  - Options are `{ value, label?, count? }`, with no groups.
- **The top bar** (`frontend/projects/shared/src/kit/shell/shell.html`) has a `[topbar]` content slot.
  `www`'s `app.ts` fills it with the inbox icon, or Katas / Sign in / Sign up when signed out.

### The request

Owner, 2026-11-28: "we should have a 'search' in the top nav that finds katas and users". The coordinator's
recommendation, adopted here:
- grouped katas and users, a few per group;
- users matched by handle and display-name prefix, visibility respected;
- Enter goes to `/katas?q=…`, choosing a user goes to their profile;
- "/" focuses search;
- reuse the combobox and the search capability.

## Goals / Non-Goals

**Goals:**
- One request per typing pause, answered fast enough to feel instant (no external calls).
- Never reveal a user whose profile the requester may not see, nor a draft or private kata.
- Keyboard-first: `/`, arrows, Enter, Escape, all following the existing combobox pattern.
- Usable at phone width.

**Non-Goals:**
- Replacing the catalogue's search; Enter hands over to it.
- Searching anything else (workspaces, attempts, notifications).
- Rate limiting (no endpoint has it today; see Risks).

## Decisions

### 1. A new endpoint `GET /api/v1/search` with two groups

```
GET /api/v1/search?q=chan&limit=5
200
{
  "katas": [
    { "id": "0193…", "owner": "alice", "name": "go-worker-pool", "title": "Worker pool with channels",
      "summary": "Fan work out to N goroutines…", "languages": ["go"], "tools": [], … },
    { "owner": "carol", "name": "rust-channels", "title": "Rust channels", "languages": ["rust"], … }
  ],
  "users": [
    { "handle": "chandra", "displayName": "Chandra Rao" }
  ]
}
```

- `q`: 1 to 100 characters after trimming. `limit`: 1 to 10 per group, default 5.
- Anything else answers 400 `bad_request`, like the other search parameters.
- The kata entries are the same listing items as everywhere else (`Service.Summaries`). The UI can reuse
  the technology icon and title logic, and the item carries `stats` once `kata-lists` has landed.
- A user entry carries only what the profile itself shows publicly: handle and display name. It never
  carries an email.

*Rejected: extending `GET /api/v1/search/katas` with a `users` array.* That endpoint's answer is a paged
result list (`total`, `nextOffset`, `semantic`) that the CLI (`katalog search`) and the MCP tool
`search_katas` consume. Mixing users into it changes their contract, and paging two kinds of results
together has no meaning.

*Rejected: two requests per pause* (`/api/v1/search/katas?q=…&limit=5` plus a new
`/api/v1/users?q=…`). It doubles the requests and needs two superseded-answer guards. It would also run
the full kata search, semantic matching included, on every pause in typing (see Decision 2).

*Rejected: reusing the admin user search.* It matches emails and is admin-only by design.

### 2. Katas: full text with a prefix on the last word, never semantic

While typing, the last word is usually unfinished. Today's full-text matching treats `chan` as the word
"chan" and finds nothing about channels. The quick search builds the PostgreSQL query from the
normalised words, and marks the last one as a prefix:

```
q = "worker chan"   →   to_tsquery('simple', 'worker | chan:*')      (same "any word" rule as the search)
```

Ranking:
- Results are ordered by the same weights as full-text matching (title, summary and classification above
  the rest), then newest first.
- The `forMe` filter, the facets and the browse orders do not apply.

The candidate set is "the katas the kata search could return": published, latest version, not private.
So drafts and private katas never appear, also for their owner, exactly as in the catalogue search.

**No semantic matching.** An embeddings call per typing pause would add up to 3 s of latency (the
search's timeout), and would cost a provider call per keystroke burst. Pressing Enter opens
`/katas?q=worker%20chan`. There the full search runs once with semantic matching, so meaning-based
results are one key away.

*Rejected: semantic matching with a short timeout.* Its results would come and go with provider latency,
so the same typed text could show different suggestions. Suggestions should be stable.

### 3. Users: prefix of handle or display-name word, visibility first

A user is a candidate when **all** of these hold:

1. The user is active (not pending, not disabled). Admins too get only active users here; they have the
   admin app for the rest.
2. The requester may see the profile, by the rule of "Profile visibility":
   - anonymous requester: effective visibility `public`;
   - signed-in requester: `public` or `signed_in`, plus their own profile, which they may always see.
   - Admins may see `private` profiles, and so they find them too: the rule is applied as it is, not
     reinvented.
3. The handle starts with the lowercased `q`, or a word of the display name starts with it
   (case-insensitive; words split on spaces and hyphens).

Ordering: handle matches before display-name matches, then by handle.

Three rows from a worked example (instance default `public`):

| User | Effective visibility | Display name | `q=car`, anonymous | `q=car`, signed in | `q=rao`, signed in |
|---|---|---|---|---|---|
| `carol` | `signed_in` | Carol King | no (not visible) | yes (handle) | no |
| `chandra` | `public` | Chandra Rao | no | no | yes (display-name word) |
| `marcar` | `public` | Marc Arnaud | no ("car" is inside, not at the start) | no | no |

On a self-hosted instance (default `signed_in`), anonymous visitors find no users unless someone chose
`public`. This is the "unless profile visibility allows users" case the coordinator named.

The users query uses `lower(handle) LIKE $1 || '%'`, with `$1` escaped so that `%` and `_` are literal,
like the admin search. Handles already have a unique index on the lowercased handle. For display names
a `regexp_split_to_array` match is enough at current scale; an index on `lower(display_name)` can be
added if the table grows.

*Rejected: substring matching* (as the admin search does). `q=a` would match half the users, and
substring order is hard to explain. Prefix matching is what people expect from "type to find".

### 4. The box: `kt-combobox` with groups, wrapped by `kt-global-search`

The kit combobox gains an optional `group` on options:

```ts
interface ComboOption { value: string; label?: string; count?: number; group?: string; icon?: …; meta?: string }
```

Grouped options render inside `<div role="group" aria-labelledby="…-g0">` with a heading
`<div id="…-g0" role="presentation">Katas</div>`. This is the listbox group pattern of WAI-ARIA. The
arrow keys skip headings, and `aria-activedescendant` only ever names an option. Filter comboboxes
without groups are unchanged.

`frontend/projects/www/src/app/shell/global-search.ts` (`kt-global-search`) wraps it:
- `source(term)` → `GET /api/v1/search?q=term`, mapped to options whose `value` is a path:
  - kata → `/katas/alice/go-worker-pool`, label = title (name when empty), meta = `@alice`, icon = first
    language or tool;
  - person → `/chandra`, label = `@chandra`, meta = `Chandra Rao`, avatar;
  - one last option, without a group → `/katas?q=chan`, label "Search all katas for “chan”".
- On `committed(value)`:
  - if the value starts with `/` and is one of the options, navigate there;
  - otherwise (Enter on typed text without an active option, which the combobox already commits as
    text), navigate to `/katas?q=<text>`.
  - Enter in the **empty** box navigates to `/katas` (owner, 2026-11-28: with Katas out of the avatar
    menu, this is one of the ways to the catalogue).
  - Then clear the box.

A worked keyboard sequence on `/dashboard`:

```
"/"            → focus in the search box (the "/" is not typed)
"c" "h" "a"    → after 200 ms: GET /api/v1/search?q=cha
"n"            → GET /api/v1/search?q=chan; the answer for "cha" arriving later is discarded
ArrowDown ×3   → Worker pool with channels → Rust channels → @chandra (headings skipped)
Enter          → /chandra; box emptied
```

**The `/` shortcut** is a `document:keydown` listener in `kt-global-search`. It acts only when:
- no modifier key is held;
- the event target is not an `input`, `textarea` or `select`, and not inside `[contenteditable]`;
- no dialog is open (the code-block lightbox).

It calls `preventDefault()` so no `/` is typed. This mirrors GitHub and GitLab.

**Phone width** (below 40rem): the box is replaced by an icon button "Search"
(`aria-expanded="false"`, `aria-controls` the box). Activating it opens the box over the full top bar
with focus inside. Escape on an empty box, or leaving it empty, collapses it and returns focus to the
button. The popup uses the full width.

*Rejected: a separate search page `/search`.* An extra page and an extra first segment (`search` is
reserved, so it would be allowed). The catalogue page already is the search page for katas, and people
are found in the popup.

*Rejected: a command palette (Ctrl+K dialog).* More to build, and it hides search behind a shortcut
newcomers don't know. A visible box with `/` serves both.

### 5. Where the box sits until `top-bar`

This change mounts `kt-global-search` in the existing `[topbar]` slot of `app.ts`, before the inbox
icon (signed in) or before Katas / Sign in (signed out). `top-bar` then rearranges the bar around it
(logo, search, inbox, avatar). The "Top bar search" requirement names only the top bar, not its
neighbours, so it stays true across both changes.

## Risks / Trade-offs

- **User enumeration.** Prefix search makes listing all visible users easier than guessing handles: 36
  one-character prefixes × 5 results, then narrowing. → Only profiles the requester may already see are
  returned, and only what the profile itself shows. On instances where that matters, the default
  visibility `signed_in` hides everyone from anonymous visitors. No rate limit exists anywhere in the
  api yet; adding one is a separate concern.
- **Prefix full text and stemming.** `chan:*` matches the stemmed lexeme prefix, so some odd matches are
  possible. → Suggestions are suggestions; Enter runs the real search.
- **Load.** One request per typing pause from every open tab. → Two indexed queries, no external call.
  The 200 ms debounce already exists.

## Migration Plan

Additive endpoint and UI; no migration. Rollback: redeploy previous images.

## Open Questions

None.
