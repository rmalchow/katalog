All paths are relative to the repository root. Read `design.md` first: the endpoint (Decision 1),
visibility (2), contextual counts (3), matching and order (4), the SQL with its JSON-null guard (5),
the per-filter choices (6), the `kt-combobox` API, value model, rendering and keyboard table (7),
single values (8), chips in place (9), the page (11), `/_kit` (12) and the tests (13). Each group
ends green: `development/dev check` (backend and `ui-check`) and, for group 1, `development/dev test`.
**No new dependencies, no migration.** `@angular/cdk` is already a dependency.

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 backend: facet endpoint (sonnet)
         2 shared kit: kt-combobox and facet models (opus)
wave 2:  3 catalogue page (sonnet; needs 2; its smoke needs 1)
         4 /_kit combobox section (sonnet; needs 2)
wave 3:  5 verification on the stack (sonnet; needs all)
```

## 1. Backend: facet endpoint (sonnet) — `backend/internal/search/{facets.go,facets_test.go,facets_integration_test.go,routes.go}`

- [x] 1.1 `facets.go`: `facetParams` parsed from the query: `field` (required, one of `language|tool|topic|difficulty|owner`), `term` (trimmed, ≤ 100 runes), `limit` (1–50, default 10); the context filters through the existing `parseParams` (a copy of the values without `limit` and `q`), then the filter named by `field` cleared; 400 `bad_request` with the same messages as the search
- [x] 1.2 `facets.go`: `Service.Facets(ctx, user, facetParams) ([]FacetValue, error)` reusing `resolve` (owner, `NoMatch` → empty without a query, `forMe` exclusion) and `filterSQL`; the query of design.md Decision 5 with the per-field value set (the `CASE jsonb_typeof` guard for arrays, `LEFT JOIN users` for owner, `coalesce(u.handle,'katalog')`), `strpos` match, `starts_with` first, count desc, value asc
- [x] 1.3 `facets.go`: handler `facets` (anonymous allowed; `forMe` without a user → 401 `unauthorized`); answer `{"values":[…]}`, never `null`
- [x] 1.4 `routes.go`: `GET /api/v1/search/katas/facets`
- [x] 1.5 `facets_test.go`: parameter validation table (missing/invalid `field`, `field=maxMinutes`, `term` of 101 characters, `limit` 0 and 51, context `difficulty=expert`), anonymous `forMe` → 401 through the handler
- [x] 1.6 `facets_integration_test.go` (`dbtest.New`, `workedExample` plus a draft and a kata in a private repository, plus a kata whose manifest stores `"tools": null`): every scenario of the search delta; the ordering examples of Decision 4; own-field exclusion; for every facet value of every field, with no context and with `topic=concurrency`, `count` equals the number of `byFilters` results for that value; `forMe` for a user with a passed kata

## 2. Shared kit: `kt-combobox` and facet models (opus) — `frontend/projects/shared/src/kit/data/{combobox.ts,combobox.spec.ts,index.ts}`, `frontend/projects/shared/src/models.ts`

- [x] 2.1 `models.ts`: `FacetValue { value: string; count: number }`, `FacetsResponse { values: FacetValue[] }`
- [x] 2.2 `combobox.ts`: `ComboOption`, `ComboSource`, component `kt-combobox` with the inputs/outputs of design.md Decision 7 (`label`, `placeholder`, `source`, `normalize`, `inputMode`, `committed`), a `ControlValueAccessor` (`NG_VALUE_ACCESSOR`, `setDisabledState`) whose value is the committed value; `writeValue` never emits
- [x] 2.3 `combobox.ts`: rendering of Decision 7: inline `<label for>`, input with the ARIA attributes, × remove button while a value is set (else chevron button `tabindex=-1`), chip look when filled; listbox in a CDK connected overlay (below, flip above, min width, max height, scroll active into view); options with stable ids, `aria-selected`, `<mark>` on the first match, count with `.kit-num`; Loading (after 150 ms) / No suggestions / Suggestions unavailable rows; visually hidden polite live region; 44px options on coarse pointers; OnPush, signals
- [x] 2.4 `combobox.ts`: behaviour of Decision 7: 200 ms debounce, opening rules (typing, ArrowDown, Alt+ArrowDown, click into input, chevron; not on focus), sequence numbers dropping stale answers, the full keyboard table, Escape `stopPropagation` when it acts, pointer handling (`mousedown` prevented on options, outside click closes), commit on blur with edited text, `normalize` null reverts; timers cleared on destroy
- [x] 2.5 `combobox.spec.ts`: every row of the keyboard table; `aria-expanded`/`aria-activedescendant` values; one source call for three quick keystrokes; stale answer dropped; the three state texts; `<mark>`; CVA (`writeValue` silent, one `onChange` per commit); `normalize` null reverts; × clears and commits
- [x] 2.6 `kit/data/index.ts` exports the combobox; `development/dev ui-check` green

## 3. Catalogue page (sonnet) — `frontend/projects/www/src/app/pages/katas/{katas.ts,katas.html,katas.spec.ts}`

- [x] 3.1 `katas.ts`: the `facet(field)` sources of design.md Decision 11 (context = `params()` without `q` and the own field, plus `field`, `term`, `limit: 10`); maximum-minutes presets source (15/30/60/120, labels `≤ N min`, filtered by prefix); normalisers of Decision 6 (slug lowercase; owner without leading `@`; difficulty only the three values; minutes whole number 1–10000); `minuteOptions` removed
- [x] 3.2 `katas.html`: six `kt-combobox`es with `formControlName` and `(committed)="submit()"` in the order Language, Tool, Topic, Difficulty, Max minutes, Owner; the selects and text inputs removed; layout `flex: 1 1 10rem`; toggle and semantic notice unchanged
- [x] 3.3 `katas.spec.ts`: existing cases kept; the new web-app scenarios (facet request with the other URL filters and without `q`/own field; choosing navigates; × removes; `expert` in Difficulty does not navigate); anonymous facet calls never carry `forMe`

## 4. `/_kit` combobox section (sonnet) — `frontend/projects/www/src/app/pages/kit/{kit.ts,kit.html,kit.scss,kit.spec.ts}`

- [x] 4.1 A "Combobox" section with the five static demos of design.md Decision 12; no api request (the existing kit spec's no-request assertion still holds)

## 5. Verification on the stack (sonnet)

- [x] 5.1 `development/dev check`, `development/dev test`, `npx openspec validate search-autocomplete --strict` pass
- [x] 5.2 Through Traefik against the seed: `curl -s 'https://www.katalog.acmealias.org/api/v1/search/katas/facets?field=topic&term=con'` lists `concurrency` and `context` with count 1; `field=owner` lists `katalog` (and any other owners of published katas); `field=language&topic=nope` is empty; `field=bogus` and `limit=51` answer 400; `forMe=true` anonymous answers 401
- [x] 5.3 `/katas` and `/_kit` load through `https://www.katalog.acmealias.org` (status 200) after the api restart picks up the new route
