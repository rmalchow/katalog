## Why

The catalogue page `/katas` (`frontend/projects/www/src/app/pages/katas/`) offers a free-text search
box, two native selects (difficulty; "at most N minutes") and four bare text boxes for language,
tool, topic and owner. Those four boxes are the problem: a visitor has to *guess* the exact values
kata authors used. The search api matches them exactly against the latest version's manifest
(`language=go` matches a kata whose `kata.yaml` lists `languages: [go]`; `language=Go` or
`language=golang` matches nothing), and nothing on the page tells the visitor which languages, tools,
topics or owners exist. A visitor who types `golang` gets "No katas match." and no hint why.

The owner's request:

> for any filter in the kata search: offer autocomplete dropdowns

After this change every filter on `/katas` is an **autocomplete control** (in WAI-ARIA terms a
*combobox*: a text box with an attached drop-down list of suggestions that the keyboard can walk
through without leaving the text box). Typing `g` into "Language" lists `go  3` (three published
katas list `go`); typing `con` into "Topic" lists `concurrency  2` and `context  1`. The suggestions
come from what is actually published, and the numbers already take the page's other filters into
account, so picking a suggestion never leads to an empty list.

## What Changes

- **New api endpoint** (search capability, `backend/internal/search`):
  `GET /api/v1/search/katas/facets?field=<language|tool|topic|difficulty|owner>&term=<text>&limit=<n>`
  answers the distinct values of one filter field ("facet values") that occur in the latest version
  of published katas the caller may see, each with the number of katas carrying it:
  `{"values":[{"value":"go","count":3}]}`. `term` matches case-insensitively anywhere in the value,
  values starting with the term come first, then by count, then alphabetically. The other search
  filters (`language`, `tool`, `topic`, `difficulty`, `maxMinutes`, `owner`, `forMe`) may be passed
  as context and narrow the counts, except the filter being suggested. Anonymous callers are
  allowed, exactly like the search; drafts and private repositories never contribute a value.
  No migration, no new index.
- **New shared component `kt-combobox`** in the UI kit (`frontend/projects/shared/src/kit/data/`):
  a text box with a suggestion list following the WAI-ARIA combobox pattern (arrow keys, Enter,
  Escape, Tab; `aria-activedescendant`), an asynchronous, debounced suggestion source, loading /
  no-suggestion / unavailable states, the matched part of each suggestion highlighted, optional
  counts, a visible inline label, a remove (×) button while it holds a value, usable with reactive
  forms (`formControlName`). Shown on `/_kit`.
- **Catalogue page**: language, tool, topic, owner and difficulty become comboboxes fed by the new
  endpoint; maximum minutes becomes a combobox over fixed presets (15, 30, 60, 120) that also accepts
  any whole number. A filter that is set looks like a removable chip (its value on a highlighted
  background with ×). The URL stays the search state, `forMe` stays the "Not passed yet" toggle.
- **No change** to the search endpoint itself, the CLI (`katalog search` already has `--language`,
  `--tool`, `--topic`, `--difficulty`, `--max-minutes`, `--owner`) or the MCP server (no new tool).

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `search`: adds the facet value suggestions endpoint and its parameters.
- `web-app`: the catalogue page's filters become autocomplete controls; a requirement for the
  autocomplete control's behaviour is added.

## Impact

- Backend: `backend/internal/search/` gains `facets.go` and tests; `routes.go` mounts one route. No
  migration, no configuration, no new dependency.
- Frontend: `frontend/projects/shared/src/kit/data/combobox.ts` (new), `models.ts` (facet types),
  the catalogue page and its spec, the `/_kit` page. `@angular/cdk` (already a dependency) provides
  the overlay that positions the suggestion list.
- CLI, MCP server, admin app: unchanged.
- Out of the repository: nothing (no DNS, registry or hosting change).
