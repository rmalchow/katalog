## Context

### What exists today

- **The search api** `GET /api/v1/search/katas` (`backend/internal/search/`, spec `search`) takes
  `q` (free text) and the filters `language`, `tool`, `topic`, `difficulty`, `maxMinutes`, `owner`
  and `forMe`, one value each, combined with AND. The filters are decided in PostgreSQL by
  `filterSQL` in `backend/internal/search/fulltext.go`, over the join `fromPublished`:

  ```sql
  FROM katas k
  JOIN kata_versions v ON v.id = k.latest_version_id   -- only the latest version; drafts have none
  JOIN repositories r ON r.id = k.id                   -- r.visibility = 'signed_in' (not private)
  ```

  `language=go` becomes `v.manifest->'languages' @> to_jsonb('go'::text)`: the JSON array in the
  stored manifest must contain exactly the string `go`. `owner=bob` is resolved to a user id first
  (`Service.resolve`), `owner=katalog` means "platform katas" (`r.owner_id IS NULL`), an unknown
  handle yields no results. `forMe=true` (signed in only, else 401) excludes katas the user passed.
- **The manifest** (`kata.yaml`, spec `kata-manifest`) classifies a kata with `languages`, `tools`
  and `topics` (lists of lowercase slugs such as `go`, `kubectl`, `concurrency`), `difficulty`
  (`beginner`, `intermediate`, `advanced`) and `estimatedMinutes`. There is no controlled
  vocabulary: an author may write any slug.
- **The catalogue page** `/katas` (`frontend/projects/www/src/app/pages/katas/katas.ts`, `.html`)
  keeps the search state in the URL (`/katas?q=channels&language=go`); its typed reactive form only
  navigates, and an `effect` re-reads the URL, resets the form and calls the search. Its filter bar
  (`kt-filter-bar` from the UI kit) holds a `kt-search-input`, two native `<select>`s (difficulty;
  maximum minutes with the fixed choices 15/30/60/120) and four `<input type=text>` boxes (language,
  tool, topic, owner) that commit on `change`, plus the "Not passed yet" toggle for signed-in users.
- **The UI kit** (`frontend/projects/shared/src/kit/`, archived change `2026-11-25-ui-kit`) has
  inputs, selects, the filter bar, `kt-segmented`, a CDK-based menu and tooltip, and the demo page
  `/_kit`. It has no autocomplete.

### The worked example used below

The search package's tests already seed five published katas (`workedExample` in
`backend/internal/search/helpers_test.go`); this design reuses them:

| owner/name | languages | topics | difficulty | min |
|---|---|---|---|---|
| `bob/go-for-pythonistas` | go | syntax, errors, slices | beginner | 45 |
| `katalog/go-worker-pool` | go | concurrency, channels, goroutines, context | intermediate | 60 |
| `dave/python-generators` | python | generators, iterators | beginner | 30 |
| `carol/rust-threads` | rust | concurrency, threads, ownership | advanced | 90 |
| `alice/goroutines-for-asyncio-users` | go | goroutines, select | intermediate | 40 |

The dev stack's seed has only `katalog/go-worker-pool`, so the smoke test there is smaller.

### Terms used below

- **Facet**: one filter dimension of the search (language, tool, topic, difficulty, owner).
  **Facet values** are the distinct values that occur in that dimension, e.g. the language facet's
  values above are `go`, `python`, `rust`. A **facet count** is how many katas carry a value: `go 3`.
- **Contextual counts**: counts computed over only the katas that pass the *other* active filters.
  On `/katas?topic=concurrency` the language facet is `go 1, rust 1` (not `go 3`), because only
  `go-worker-pool` and `rust-threads` have that topic.
- **Combobox** (WAI-ARIA Authoring Practices, "Combobox pattern"): a text input
  (`role="combobox"`) that controls a popup list (`role="listbox"` with `role="option"` children).
  Focus stays in the input the whole time; the option the arrow keys are on is the **active
  option**, announced to screen readers through the input's `aria-activedescendant` attribute
  (the id of the active option), not by moving focus.
- **ControlValueAccessor (CVA)**: Angular's interface that lets a custom component take part in
  reactive forms, so a page can write `<kt-combobox formControlName="language">` and the form
  control holds the component's value.
- **CDK overlay**: `@angular/cdk/overlay`, the positioning layer the kit's menu and tooltip already
  use; it renders a panel at the end of `<body>` positioned against an origin element, flipping
  above when there is no room below, and is never clipped by a parent's `overflow`.

## Goals / Non-Goals

**Goals:**

- Every filter on `/katas` offers suggestions that come from what is published and visible.
- Suggestions never lead to an empty result list on their own (contextual counts).
- One reusable, accessible autocomplete in the kit, keyboard-complete, usable on phones.
- No new dependency, no migration, no change to the search endpoint's behaviour.

**Non-Goals:**

- Multi-value filters (`language=go&language=rust`). See Decision 8.
- Suggestions for the free-text query `q` ("did you mean", query completion).
- A controlled vocabulary or synonym list (`golang` → `go`).
- Faceted counts on the result list itself ("Go (3) · Rust (1)" sidebar).
- CLI or MCP changes (Decision 10).

## Decisions

### 1. One endpoint: `GET /api/v1/search/katas/facets`

```
GET /api/v1/search/katas/facets?field=topic&term=con&limit=10
→ 200 {"values":[{"value":"concurrency","count":2},{"value":"context","count":1}]}
```

Parameters:

| name | rule |
|---|---|
| `field` | required; one of `language`, `tool`, `topic`, `difficulty`, `owner` |
| `term` | optional, at most 100 characters, trimmed; empty = every value |
| `limit` | 1–50, default 10 |
| `language`, `tool`, `topic`, `difficulty`, `maxMinutes`, `owner`, `forMe` | optional context, validated exactly as by the search (same messages); the one named by `field` is ignored |
| anything else (also `q`) | ignored, as the search ignores unknown parameters |

Errors: invalid `field`, `term` over 100 characters, `limit` out of range, or an invalid context
filter (`difficulty=expert`, `maxMinutes=abc`) → 400 `bad_request`. `forMe=true` without a signed-in
user → 401 `unauthorized`, as for the search.

The answer is always `{"values":[…]}` (an empty array, never `null`), each element
`{"value": string, "count": int}`. Nothing else: no kata ids, no titles.

Why under `/search/katas/`: it is part of searching katas, mounted next to it in
`backend/internal/search/routes.go`, and it shares `filterSQL`, `resolve` and the parameter
validation. The Go mux pattern `GET /api/v1/search/katas/facets` is distinct from the exact pattern
`GET /api/v1/search/katas`.

Rejected:
- **One endpoint returning all five facets at once** (`GET …/facets?term=go` →
  `{languages:[…], topics:[…], …}`): the combobox asks for one field while the visitor types in it;
  computing four unneeded facets per keystroke is waste, and a single `term` across fields means
  nothing.
- **Facets inside the search response** (Elasticsearch-style "aggregations" next to the results):
  every search would pay for them, and they could not be narrowed by what the visitor types into one
  combobox.
- **Deriving suggestions in the browser from the current results**: the page loads at most 50
  results, so values of the 51st kata would be missing, and with `q` set the results are a
  relevance-ranked subset, not the catalogue.
- **Per-field endpoints** (`/api/v1/languages`, `/api/v1/topics`): five routes for one query.

### 2. Visibility: exactly the search's

The facet query uses the same `fromPublished` join and the same `filterSQL` conditions as the
search: `k.latest_version_id IS NOT NULL` (drafts have no latest version) and
`r.visibility = 'signed_in'` (private repositories never). Values come from the **latest version
only**: if `go-worker-pool` v1.0.0 had the topic `sync` and v1.1.0 dropped it, `sync` is not
suggested. Anonymous callers see exactly what an anonymous search could return; there is no extra
visibility for signed-in callers, because the search has none either.

Owner handles: every handle the facet can return is already printed on the results of an anonymous
search (`kata.owner`), so suggesting them reveals nothing new. A user who owns only drafts or
private repositories is never suggested.

### 3. Contextual counts, excluding the field's own filter

Counts respect the other active filters. On `/katas?topic=concurrency&difficulty=advanced` the
language combobox asks

```
GET /api/v1/search/katas/facets?field=language&term=&topic=concurrency&difficulty=advanced
→ {"values":[{"value":"rust","count":1}]}
```

so the visitor is not offered `go`, which would combine to zero results.

The field's **own** filter is dropped from the context. On `/katas?language=go` the language
combobox still lists `go 3, python 1, rust 1`, not just `go 3`: the visitor opened it to change the
language, so the alternatives must be there. (This is how faceted search usually behaves, e.g. shop
sidebars that keep other brands selectable after one is picked.)

The rule that results never become empty holds for the filters only. `q` is **not** part of the
context: with text, the result set is decided by full-text and semantic matching (an embeddings call
and a Qdrant query, up to 3 s), and running that on every keystroke in a combobox is too costly. So
on `/katas?q=asyncio` the topic combobox counts over all published katas, and picking `ownership`
may yield nothing. Recorded as a trade-off, not a bug.

The guarantee in numbers: when `q` is empty, choosing a suggested value with count *n* yields
exactly *n* results (up to the page's limit of 50), because the facet query and `byFilters` apply
the same `filterSQL` to the same rows. A test asserts this (task 1.6).

`forMe` is part of the context (it is a filter): for a signed-in `bob` who passed
`go-for-pythonistas`, on `/katas?forMe=true` the language facet is `go 2, python 1, rust 1`. It costs
one extra query (`PassedKataIDs`), the same one the search makes.

`maxMinutes` is context for the other facets but is not itself a facet field (Decision 6).

Rejected:
- **Global counts, ignoring other filters**: simpler (no context parameters), but the combobox
  would offer `go` on `/katas?topic=threads`, which yields nothing. The point of suggestions is to
  steer away from dead ends.
- **Keeping the field's own filter in the context**: the combobox would only ever show the value
  already chosen.
- **Including `q`**: cost, above.

### 4. Matching: substring, prefixes first

`term` matches case-insensitively **anywhere** in the value; values that **start** with the term
sort first, then by count descending, then alphabetically:

```
GET …/facets?field=topic&term=go          → goroutines 2
GET …/facets?field=topic&term=read        → threads 1            (substring, no prefix match)
GET …/facets?field=owner&term=a           → alice 1, carol 1, dave 1, katalog 1
                                             (alice starts with "a"; the rest contain it, tie → alphabetical)
GET …/facets?field=topic&term=            → concurrency 2, goroutines 2, channels 1, context 1, errors 1, …
```

Rejected: **prefix only**: slugs are often compound (`go-generics`, `error-handling`), and a visitor
typing `generics` or `handling` expects them. **Fuzzy matching** (trigram similarity, `pg_trgm`):
needs an extension and an index for a list of a few hundred slugs; typos are better solved by the
list itself, which shows what exists after one or two letters.

### 5. SQL and indexes

One query per call; `<value>` is the facet's value expression:

```sql
SELECT f.value, count(*) AS count
FROM katas k
JOIN kata_versions v ON v.id = k.latest_version_id
JOIN repositories r ON r.id = k.id
[LEFT JOIN users u ON u.id = r.owner_id]                       -- owner only
CROSS JOIN LATERAL (<value set>) AS f(value)
WHERE <filterSQL of the context> AND f.value IS NOT NULL
  AND strpos(lower(f.value), lower(?term)) > 0
GROUP BY f.value
ORDER BY starts_with(lower(f.value), lower(?term)) DESC, count DESC, f.value
LIMIT ?limit
```

| field | `<value set>` |
|---|---|
| `language` / `tool` / `topic` | `SELECT jsonb_array_elements_text(CASE jsonb_typeof(v.manifest->'languages') WHEN 'array' THEN v.manifest->'languages' ELSE '[]'::jsonb END)` (`tools`, `topics` likewise) |
| `difficulty` | `SELECT v.manifest->>'difficulty'` |
| `owner` | `SELECT coalesce(u.handle, 'katalog')` |

Details the implementer must keep:
- The `CASE jsonb_typeof` guard matters: a manifest marshalled from a Go `nil` slice may store
  `"tools": null`, a JSON null that `coalesce` does not catch and that makes
  `jsonb_array_elements_text` fail with "cannot extract elements from a scalar".
- `count(*)` counts katas, because manifest lists are unique per kata (the manifest spec forbids
  duplicates) and each kata has one latest version.
- `strpos` instead of `LIKE` so that `%` and `_` in `term` are literal text, not wildcards; there
  is nothing to escape. `term` is a bound parameter as everywhere in `filterSQL`.
- An empty `term` matches every value (`strpos(x, '') = 1`, `starts_with(x, '')` is true).
- `owner` context with an unknown handle (`f.NoMatch`) returns `{"values":[]}` without querying, as
  `byFilters` does.

**Indexes: none added.** The query scans the published katas' latest versions once (a join on
primary keys) and expands their small JSON arrays. At the catalogue sizes this service expects
(hundreds to a few thousand katas) that is a millisecond-range query, no different from what
`byFilters` already does for every filtered search. What an index could and could not do:
- A GIN index on `(manifest->'languages')` would speed up the `@>` **filters** (context), not the
  **aggregation** over every value, and not a substring match.
- A trigram index would serve substring matching on a column of values, which does not exist: the
  values live inside JSON arrays.

Upgrade path if facets ever show up in slow-query logs: a table
`kata_facets(kata_id uuid, field text, value text, PRIMARY KEY (kata_id, field, value))` rewritten
whenever `latest_version_id` moves (the publish path already notifies the search indexer at that
point), with a b-tree on `(field, value)`; the endpoint's contract stays the same.

Rejected now: that table (a second copy of manifest data to keep consistent, for no measured need);
a materialized view (refresh timing would make freshly published values lag, while the full-text
spec promises a new version is searchable "as soon as it is published").

### 6. Which filters get which suggestions

| filter | control | suggestions | free text | normalisation before it is used |
|---|---|---|---|---|
| language | combobox | facet `language` | yes | trim, lowercase |
| tool | combobox | facet `tool` | yes | trim, lowercase |
| topic | combobox | facet `topic` | yes | trim, lowercase |
| owner | combobox | facet `owner` | yes | trim, a leading `@` dropped |
| difficulty | combobox | facet `difficulty` | **no**: only `beginner`, `intermediate`, `advanced` | trim, lowercase |
| max minutes | combobox | fixed presets 15, 30, 60, 120 shown as "≤ 15 min" | yes, a whole number 1–10000 | trim |
| not passed yet | toggle (unchanged) | — | — | — |

- **Lowercasing** language, tool and topic is a small fix on the way: manifest slugs are lowercase
  and the filter matches exactly, so `Go` typed by hand matched nothing before.
- **Difficulty as a combobox** rather than a segmented control or a select: the request is
  explicitly "any filter", and with the facet it shows contextual counts (on `/katas?language=go`:
  `intermediate 2, beginner 1`) and leaves out a difficulty that would yield nothing. Typed text
  that is not one of the three values is not applied (the control reverts to its previous value), so
  the api never receives `difficulty=expert`. Rejected: `kt-segmented` (Any / Beginner /
  Intermediate / Advanced): nicer for three choices on a wide screen, but it takes a full row on a
  phone, shows no counts, and is a second interaction model in the same bar. Rejected: keeping the
  native select: no counts, not "autocomplete".
- **Max minutes as a combobox over presets**, not a facet: `estimatedMinutes` values are arbitrary
  numbers (45, 60, 90, 40, 30 above); suggesting "≤ 45", "≤ 40" … is noise, and an "at most" filter
  has no per-value count that the facet query could give without one query per preset. The presets
  are those of today's select, filtered by what is typed (`3` → "≤ 30 min"); any whole number is
  accepted (`75` → `maxMinutes=75`), anything else reverts. Rejected: a number input
  (`type=number`): browser spinners, no presets, and unlike every other filter.
- **forMe stays a toggle**: it is on/off, there is nothing to complete.

### 7. The kit component `kt-combobox`

File `frontend/projects/shared/src/kit/data/combobox.ts`, exported through
`kit/data/index.ts` → `@katalog/shared`.

```ts
export interface ComboOption { value: string; label?: string; count?: number }
/** term → options; may return synchronously or a Promise; a rejected Promise = "unavailable". */
export type ComboSource = (term: string) => readonly ComboOption[] | Promise<readonly ComboOption[]>;

<kt-combobox label="Language" [source]="languages" [normalize]="slug"
             formControlName="language" (committed)="submit()" />
```

| input / output | meaning |
|---|---|
| `label` (required) | visible label inside the control and the input's accessible name (`<label for>`) |
| `placeholder` | default `Any` |
| `source` | `ComboSource`; called with the trimmed typed text |
| `normalize` | `(text) => string \| null`; turns typed text into the value to commit, `null` = not acceptable (revert). Default: trim |
| `inputMode` | `'text'` (default) or `'numeric'` (phone keyboards show digits) |
| `committed` (output) | the new value, emitted when a commit **changes** the value |

**Value model.** The component's value (the form control's value, written by `writeValue`) is the
**committed** filter value, not the text while typing. Typing changes only the text and the
suggestions; the value changes when the visitor commits: choosing an option, Enter, Tab with an
active option, leaving the field (blur) with edited text, or the × button. On commit the text is
normalised; a `null` from `normalize` puts the previous value's text back and commits nothing. The
component calls the CVA `onChange` and emits `committed` once per change. `writeValue` (the page
resetting the form from the URL) never emits.

**Rendering.**

```
 ┌───────────────────────────────┐        filled ("chip" look):
 │ Language  Any              ⌄  │        ┌──────────────────────────────┐
 └───────────────────────────────┘        │ Language  go             ×   │  primary-selected bg,
 ┌───────────────────────────────┐        └──────────────────────────────┘  primary border
 │ [go]                        3 │  ← active option (highlighted row), "go" in <mark>
 │ [go]routines                2 │
 └───────────────────────────────┘
```

- A bordered box of `--control-height` with the label (13px, muted) then the `<input>`, then
  either the × button ("Remove Language filter", shown while a value is set) or a chevron button
  (`tabindex="-1"`, `aria-label` = label, toggles the list for pointer users, as in the WAI-ARIA
  example). With a value the box takes the chip look: `--color-primary-selected` background and
  primary border, like a pressed `ktToggle`. This *is* the "removable chip" of an active filter.
- Input attributes: `role="combobox"`, `aria-autocomplete="list"`, `aria-expanded`,
  `aria-controls` = the listbox id, `aria-activedescendant` = the active option's id (absent when
  none), `autocomplete="off"`, `autocapitalize="none"`, `spellcheck="false"`,
  `enterkeyhint="done"`.
- The list is a `role="listbox"` (`aria-label` = label) in a CDK connected overlay
  (`CdkConnectedOverlay` with `CdkOverlayOrigin` on the box), below the box or above when there is
  no room, at least the box's width and at least 14rem, `max-height: min(20rem, 50vh)` with scroll;
  the active option is scrolled into view. Options `role="option"` with stable ids
  (`<listbox-id>-<index>`), `aria-selected="true"` on the active one, the label with the first
  case-insensitive occurrence of the term wrapped in `<mark>`, the count right-aligned with
  `.kit-num`. On coarse pointers (`@media (pointer: coarse)`) options are at least 44px high.
- States inside the popup, as plain text rows (not options): "Loading…" while a request is pending
  for more than 150 ms, "No suggestions" when the source answered `[]`, "Suggestions unavailable"
  when it rejected. A visually hidden `aria-live="polite"` region announces "3 suggestions",
  "No suggestions" or "Suggestions unavailable" after each answer.

**Opening and requests.** The list opens when the visitor types (the source is called 200 ms after
the last keystroke), presses ArrowDown or Alt+ArrowDown, clicks into the input, or clicks the
chevron. It does not open on focus alone (tabbing through the filter bar must not pop lists open).
Opening with the current text calls the source at once. Every call carries a sequence number; an
answer for an older call is dropped, so a slow `g` answer cannot overwrite the `go` answer.

**Keyboard** (focus always in the input):

| key | list closed | list open |
|---|---|---|
| ArrowDown | open, first option active | next option active; from the last wraps to the first |
| ArrowUp | open, last option active | previous option; from the first wraps to the last |
| Alt+ArrowDown | open, no option active | — |
| Enter | commit the typed text | active option: commit its value and close; none: commit the typed text and close |
| Escape | text non-empty: clear the text and commit empty | close; the text stays |
| Tab | commit the typed text if edited; focus moves on | active option: commit it, close; none: close and commit typed text if edited; focus moves on (never prevented) |
| Home / End, ArrowLeft / ArrowRight | move the caret (native) | move the caret; the active option is cleared |
| typing | — | the active option is cleared; new suggestions after the debounce |

Settled during implementation: an empty text always commits `''` without calling `normalize`
(else a strict normaliser such as difficulty's could never be cleared by × or Escape); chosen
options go through `normalize` like typed text; typing discards any pending answer at once; while
loading, "Loading…" shows above the previous options instead of replacing them; Alt+ArrowUp opens
like Alt+ArrowDown; Escape with empty text on a closed list does nothing and is not stopped; the
CDK overlay's own Escape handling is off so the table alone decides; the × and chevron are plain
buttons (`mousedown` prevented), not `ktAction`, to fit the 32px box.

Escape while the list is open is handled with `stopPropagation()`, as `kt-search-input` does, so a
surrounding dialog does not close.

**Pointer.** `mousedown` on an option is `preventDefault()`ed so the input keeps focus; `click`
commits that option. Clicking outside closes the list (the overlay's outside-click stream) and the
blur commits edited text.

**Why hand-rolled keyboard handling on top of the CDK overlay.** Rejected: `@angular/cdk/listbox`
(`CdkListbox`): it implements the *listbox* pattern, where focus sits in the list; a combobox keeps
focus in the input, and the CDK has no combobox primitive in v22 that fits a free-text input.
Rejected: `@angular/material` autocomplete: a new dependency with its own theme system next to the
kit's tokens. Rejected: native `<datalist>`: no counts, no highlighting, no loading or empty state,
no control over when it opens, inconsistent on mobile Safari, and options cannot be fetched per
keystroke reliably. Rejected: absolutely positioned list inside the component instead of an
overlay: the list would be clipped by `kt-list`'s rounded frame and could not flip above near the
bottom of a phone screen.

### 8. Single value per filter

The search api accepts one value per filter, and its Qdrant payload filter, the CLI flags and the
MCP tool's argument types assume that. Multi-value filters (`language=go&language=rust` meaning "go
OR rust") would change the search spec, `filterSQL`, `qdrantFilter` (`match: {any: […]}`), the CLI
and MCP; that is a change of its own, not "trivially extendable". The combobox therefore holds one
value; choosing another replaces it.

Rejected: a multi-select combobox with several chips per field now: it would send parameters the api
ignores (Go's `url.Values.Get` takes the first) and silently show wrong results.

### 9. Active filters as chips: in place, not a second row

A filter that is set is shown as its combobox in the chip look (Decision 7): label, value, ×.
Activating × clears the value and commits, so the page navigates without that parameter. The filter
bar's existing "Clear" removes all at once.

Rejected: a separate chip row under the filter bar ("Language: go ×  Topic: concurrency ×"): it
repeats what the comboboxes already show, gives two places to edit the same value, and adds a row on
phones where the filter bar already wraps to several rows.

### 10. CLI and MCP: unchanged

- `katalog search` already has `--language`, `--tool`, `--topic`, `--difficulty`, `--max-minutes`,
  `--owner`, `--for-me` (spec `cli`, "Search"). Shell completion of values from the facet endpoint
  would need a completion framework the CLI does not have.
- MCP: a `list_kata_facets` tool was considered, to let an agent discover valid topic slugs. Not
  added: the agent passes the learner's words as `q`, and full-text plus semantic matching already
  bridges vocabulary ("golang" finds Go katas by meaning); the `mcp` spec fixes the tool list at
  eight tools, so a ninth needs a reason stronger than "might help". Revisit if transcripts show
  agents guessing filter values.

### 11. The catalogue page

`katas.ts`:
- The four text inputs and the two selects are replaced by six `kt-combobox`es bound with
  `formControlName` and `(committed)="submit()"`, in this order after the search box: Language,
  Tool, Topic, Difficulty, Max minutes ("≤ 15 min" labels), Owner. `minuteOptions` goes away (a URL
  value such as `maxMinutes=75` simply shows as `75` in the box).
- Sources are built once per field:

  ```ts
  private facet(field: 'language' | 'tool' | 'topic' | 'difficulty' | 'owner'): ComboSource {
    return async (term) => {
      const { q: _q, [field]: _own, ...context } = this.params();   // the URL's other filters
      const r = await this.api.get<FacetsResponse>('/api/v1/search/katas/facets',
                                                   { ...context, field, term, limit: 10 });
      return r.values.map((v) => ({ value: v.value, count: v.count }));
    };
  }
  ```

  `forMe` is part of `params()` only when signed in, so the anonymous facet call never gets a 401.
- `submit()` is unchanged: it reads the form and navigates; the comboboxes' values are already
  normalised.
- Layout: comboboxes `flex: 1 1 10rem` inside the wrapping filter bar, so on a phone they stack two
  per row, the search box keeps its own row.

`shared/src/models.ts` gains `FacetValue { value: string; count: number }` and
`FacetsResponse { values: FacetValue[] }`.

### 12. `/_kit`

A "Combobox" section with static sources and no api: (a) languages with counts and highlighting,
(b) a filled one (chip look), (c) a slow source (1.5 s) to see "Loading…", (d) a source that rejects
("Suggestions unavailable"), (e) numeric presets with `inputMode="numeric"` and a `normalize` that
accepts whole numbers only.

### 13. Tests

- Go, `facets_test.go` (unit): parameter validation table (missing/invalid `field`, `term` of 101
  characters, `limit` 0 and 51, context `difficulty=expert`), 401 for anonymous `forMe`.
- Go, `facets_integration_test.go` (`dbtest`, the worked example plus a draft and a private
  repository): each scenario of the search delta; the ordering examples of Decision 4; the
  own-field exclusion; the "count equals results" property for every value of every facet with and
  without a context filter; a JSON-null `tools` does not fail.
- Angular, `combobox.spec.ts`: every keyboard row of Decision 7, `aria-activedescendant` and
  `aria-expanded` values, debounce (one source call for three quick keystrokes), stale answer
  dropped, loading / empty / unavailable texts, `<mark>` around the match, CVA (`writeValue` does
  not emit; commit calls `onChange` once), `normalize` returning `null` reverts.
- Angular, `katas.spec.ts`: the facet request carries the other URL filters and not `q` or its own
  field; choosing a suggestion navigates; × removes a filter; a typed `expert` in Difficulty does not
  navigate.

## Risks / Trade-offs

- **Counts ignore `q`** → a suggestion can still lead to zero results when text is entered.
  Accepted (Decision 3); the result list's "No matches · Clear filters" covers it.
- **A facet request per pause in typing** → at 200 ms debounce and one cheap query each, a visitor
  produces a handful of requests per filter. No rate limit beyond what the api already has.
- **Hand-written keyboard handling** can drift from the pattern → the keyboard table is specified
  and every row is a unit test; the `/_kit` section allows manual screen-reader checks.
- **Value lists grow with the catalogue** → `limit` caps the answer at 50, the list shows 10.

## Migration Plan

Additive. No migration; the endpoint and the component are new, the page change ships with them.
Rollback: revert the frontend; the endpoint is harmless if left.

## Open Questions

- Whether a synonym map (`golang` → `go`, `k8s` → `kubernetes`) is wanted later; it would belong to
  the manifest or an admin setting, not to this change.
