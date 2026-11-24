## Why

Almost everything Katalog does with a kata depends on knowing, reliably, what the kata *is*. A
**kata** is one lesson in the shared library, stored as one git repository. Learners take it in an
**attempt** (a branch in their fork, started at a **version**, i.e. a git tag of the kata), hand in
**submissions** (explicitly marked commits), and receive **reviews** (an AI's or a human's judgement
of one submission). The catalogue page needs the kata's title, summary and license; search needs its
languages, topics and difficulty; the dashboard shows progress as "3 of 5 objectives", which only
works if the kata declares its **objectives** (the parts a review reports on); and a reviewer, AI or
human, needs the **checks** (natural-language criteria) to judge a submission against.

Today none of this is defined. If each component guessed (the api reading a `README.md` heading, the
MCP server grepping for "Objectives"), authors would get different answers from different tools and
typos would silently turn into missing data. This change defines one strict, versioned file, the
**manifest**, that every component reads through the same Go package, plus a JSON Schema so editors
and AI assistants can help authors write it without reading platform code.

It is change K1 of the kata-format split (`docs/proposals/kata-format/changes.html`). It depends on
nothing and can be implemented right after the foundation changes. Later changes build on it: L2
validates manifests when a version tag is pushed, L4 indexes katas for search, L6 adds
`katalog kata init` and `katalog kata validate` to the CLI.

## What Changes

- **A manifest file at the repo root**: exactly one of `katalog.yaml`, `katalog.yml` or
  `katalog.json`. YAML and JSON are accepted against the same rules. Two manifests in one repo are an
  error rather than one silently winning, because an author editing the "losing" file would otherwise
  wonder why nothing changes.
- **`formatVersion: 1`**, required. A format version is frozen once published: any later change,
  even adding an optional field, becomes format version 2, and version-1 katas stay valid as they are
  (no migration).
- **Strict decoding**: unknown fields, duplicate keys and wrong types are errors, so `titel:` is
  reported instead of being ignored. Every problem is reported at once, each with the file, the line
  and a path such as `objectives[2].checks: must have at least 1 item`.
- **The fields**, grouped by what they are for (the file itself is flat):
  - *identity*: `title`, `summary`, `authors` (name, optional email and url), `license` (an SPDX
    identifier such as `MIT` or `CC-BY-SA-4.0`, required so that forking is legally clear);
  - *classification*: `languages`, `tools`, `topics`, `difficulty`, `estimatedMinutes`,
    `prerequisites`;
  - *content*: `instructions.learner` (required) and `instructions.teacher` (optional, for the
    learner's AI acting as teacher, or a human mentor), each inline `text` or a `file` in the repo
    such as `README.md`. Every file in the repo is a starter file; there is no list of them;
  - *objectives*: an unordered set, each with a stable `id`, a `title`, an optional `description` and
    one or more `checks`, each check one natural-language statement;
  - `suggestedPersona`: an optional hint at a teaching persona, such as `socratic-questioner`.
- **Check granularity is settled**: one or more statements per objective. Each check is judged
  satisfied or not, and an objective is met when all of its checks are. Checks have no ids; reviews
  report per objective.
- **The search fields are settled**: title, summary, languages, tools, topics, difficulty,
  prerequisites, objectives and learner instructions feed full-text search and embeddings (numeric
  vectors of the text, used for semantic search in L4). Teacher instructions do not, because they
  hold hints and spoilers.
- **A Go package `backend/internal/manifest`** that loads and validates a manifest from an `fs.FS`
  (any repo tree: a directory on disk for the CLI, a git tree at a commit for the server) and returns
  structured errors. It has no network or database access.
- **A hand-written JSON Schema** (`backend/internal/manifest/kata-manifest-v1.schema.json`), kept in
  sync with the Go rules by a test, served by the api at `GET /api/v1/schemas/kata-manifest/v1.json`.
- **An example kata**, `examples/katas/go-worker-pool/`, which the test suite validates and which
  L6 can later copy as the template for `katalog kata init`.
- **New dependency** `go.yaml.in/yaml/v3` (the YAML organisation's maintained continuation of
  `gopkg.in/yaml.v3`), used only as a YAML parser.

Not in this change: the CLI commands (L6), validation on push and immutable versions (L2), indexing
and embeddings themselves (L4), questionnaires (after the MVP) and achievements (scoring is
deferred), as recorded in the proposal's coverage check.

## Capabilities

### New Capabilities

- `kata-manifest`: the manifest file, its format version, strict decoding and error reporting, the
  identity, classification, instruction, objective and persona fields, the published JSON Schema,
  and which fields make up a kata's search text.

### Modified Capabilities

None. The schema endpoint follows the existing `platform` API conventions without changing them.

## Impact

- New package `backend/internal/manifest/` (Go code, tests, embedded JSON Schema, embedded SPDX
  license list).
- `backend/cmd/api/main.go`: one route for the schema.
- `backend/go.mod`/`backend/go.sum`: `go.yaml.in/yaml/v3`.
- New top-level directory `examples/` holding the example kata; `AGENTS.md` layout block mentions it.
- No database migration, no new binary, no new configuration, no change to the dev stack.
