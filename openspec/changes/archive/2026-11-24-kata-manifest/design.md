## Context

A **kata** in Katalog is a git repository: a lesson that learners practise, with history, forks and
change requests like a GitHub project (`docs/proposals/kata-library/index.html`). A learner takes a
kata in an **attempt**, a branch in their own fork, started at a **version** (a git tag such as
`v1.2`). They hand in a **submission** (a commit the server marks with a protected tag) and receive
**reviews** from their AI tool, from a human, and later from a server-side AI. Progress on the
dashboard is "3 of 5 **objectives**", where an objective is one part of the kata that a review
reports on, and every objective carries **checks**: plain sentences a reviewer judges a submission
against. Checks are words, never code: nothing a kata author writes runs on the learner's machine.

None of this has a data format yet. The backend (`backend/`, one Go module
`gitlab.rand0m.me/share/katalog/backend`) currently has configuration, persistence, instance settings
and, in flight, identity and the OAuth server. There is no git hosting, no catalogue and no CLI. So
this change can define the format without migrating anything, and it must be usable by components
that do not exist yet:

```
                 ┌──────────────────────────────┐
 author's repo   │ katalog.yaml  README.md  ... │
                 └──────────────┬───────────────┘
                                │ fs.FS (directory or git tree)
                                ▼
                 backend/internal/manifest.Load(fsys)
                       │            │             │
     L6 CLI ───────────┘            │             └───────── L4 search (SearchText)
     `katalog kata validate`        │
                       L2 git server: reject a version tag
                       whose manifest is invalid
```

The owner settled the principles in the kata-format proposal: YAML or JSON with one schema, a format
version, strict (unknown fields are errors), objectives unordered, checks in natural language only,
no series or learning paths (one repo is one kata; the learner's agent picks the next kata via
search), no format migration for now. Achievements and questionnaires are out of scope.

## Goals / Non-Goals

**Goals:**

- One definition of a kata manifest, format version 1, readable by people and AI tools.
- One Go package that every component uses to load and validate it, from any `fs.FS`, with errors
  precise enough that an author (or their AI assistant) can fix them without guessing:
  `katalog.yaml:31: objectives[2].checks: must have at least 1 item`.
- A JSON Schema that editors (VS Code with the YAML extension, JetBrains IDEs) and AI tools use for
  completion and inline errors, and that cannot drift from the Go rules unnoticed.
- Settle the two open questions of the proposal: how fine-grained checks are, and which fields feed
  search and embeddings.
- A realistic example kata that the tests keep valid.

**Non-Goals:**

- The CLI commands `katalog kata init` / `katalog kata validate` (L6) and validation on push with
  immutable versions (L2). They call this package; nothing here depends on them.
- Indexing, full-text search and embeddings (L4). This change only fixes *which* text they get.
- Resolving `suggestedPersona` to an actual persona (personas do not exist yet).
- Checking that objective ids stay stable between two versions of a kata (needs the previous
  version; L2 can warn about it).
- Questionnaires (after the MVP) and achievements (scoring is deferred).
- A canonical `$id` URL inside the schema (the public SaaS domain is not decided; see Open
  Questions).

## Decisions

### 1. A worked example first

Everything below refers to this example. It is also the content of the example kata the change adds
under `examples/katas/go-worker-pool/`. The repo looks like this:

```
go-worker-pool/
  katalog.yaml     the manifest
  README.md        learner instructions (referenced by the manifest)
  TEACHER.md       notes for the teaching AI or a mentor (referenced by the manifest)
  go.mod           module example.com/workerpool, go 1.26
  pool.go          starter code: types and a Run function that panics "TODO"
```

`katalog.yaml`:

```yaml
# yaml-language-server: $schema=https://www.katalog.acmealias.org/api/v1/schemas/kata-manifest/v1.json
formatVersion: 1

# identity
title: Worker pool with channels
summary: Process a batch of jobs with a fixed number of goroutines, keep every result, and stop cleanly when the context is cancelled.
authors:
  - name: Alice Example
    email: alice@example.com
license: MIT

# classification
languages: [go]
topics: [concurrency, channels, goroutines, context]
difficulty: intermediate
estimatedMinutes: 60
prerequisites:
  - Build and run a small Go program with go run
  - Start a goroutine and send and receive on a channel

# content
instructions:
  learner:
    file: README.md
  teacher:
    file: TEACHER.md

# objectives (an unordered set)
objectives:
  - id: bounded-concurrency
    title: At most N jobs run at the same time
    description: >-
      Run starts a fixed number of worker goroutines and feeds them jobs over a
      channel, instead of starting one goroutine per job.
    checks:
      - Run never executes more than workers jobs at the same time, however many jobs it is given.
      - The number of goroutines Run starts does not grow with the number of jobs.
  - id: all-results
    title: Every job produces exactly one result
    checks:
      - Run returns one result per job, at the same index as the job in the input slice.
      - No result is lost or duplicated when jobs finish in a different order than they started.
  - id: clean-cancellation
    title: Cancellation stops the pool without leaks
    description: >-
      When the context is cancelled or a job fails, Run stops handing out work,
      waits for the running jobs to return, and returns the first error.
    checks:
      - After ctx is cancelled, no new job is started and Run returns ctx.Err() or the first job error.
      - When Run returns, every goroutine it started has exited.
      - Shared state is only touched through channels or explicit synchronisation, so the code has no data races.

suggestedPersona: socratic-questioner
```

The same manifest as `katalog.json` (abridged) is accepted and produces an identical result. In JSON
the `$schema` field is how editors find the schema, so it is allowed:

```json
{
  "$schema": "https://www.katalog.acmealias.org/api/v1/schemas/kata-manifest/v1.json",
  "formatVersion": 1,
  "title": "Worker pool with channels",
  "license": "MIT",
  "languages": ["go"],
  "instructions": { "learner": { "file": "README.md" }, "teacher": { "file": "TEACHER.md" } },
  "objectives": [
    { "id": "all-results", "title": "Every job produces exactly one result",
      "checks": ["Run returns one result per job, at the same index as the job in the input slice."] }
  ]
}
```

What an author sees for a broken variant of this file (the same lines `katalog kata validate` will print in
L6, and that a rejected `git push` of a version tag will print in L2):

```
katalog.yaml:14: languages[1]: must be unique (same as languages[0])
katalog.yaml:17: difficulty: must be one of beginner, intermediate, advanced
katalog.yaml:34: objectives[1].titel: unknown field
katalog.yaml:33: objectives[1].title: required
katalog.yaml:45: objectives[2].checks: must have at least 1 item
katalog.yaml:24: instructions.teacher.file: file not found: TEACHER.md
```

### 2. One manifest file, three accepted names, no precedence

The manifest is found by listing the repository root (`fs.ReadDir(fsys, ".")`) and matching the
exact names `katalog.yaml`, `katalog.yml` and `katalog.json`.

- Exactly one match: use it.
- Two or more: error `multiple manifests: katalog.json, katalog.yaml (keep exactly one)`.
- None: error `no manifest: expected katalog.yaml, katalog.yml or katalog.json at the repository
  root`. If a root entry matches one of the names case-insensitively (`Katalog.yaml`), the message
  adds `(found Katalog.yaml; names are case-sensitive)`, because on macOS that file works locally
  and then fails on the server.

The extension decides the parser: `.json` → JSON, `.yaml`/`.yml` → YAML.

*Rejected: a precedence order* (YAML beats JSON, say). With two files, an author can edit the one that
is ignored and see no effect. An error is cheaper than that confusion. *Rejected: only one name.*
The owner wants both syntaxes; `.yml` is common enough that refusing it would be a needless papercut.
*Rejected: a dotfile* (`.katalog.yaml`). The manifest is the most important file in a kata and
should be visible in a file listing.

### 3. Flat structure, grouped only in documentation

The proposal groups the fields into areas (identity, classification, content, objectives,
suggestions). The file stays flat at the top level, with `instructions` and `objectives` as the only
nested structures. The areas show up as comments in the example and as sections in the schema's
descriptions.

*Rejected: nested areas* (`identity: {title: …}`, `classification: {…}`). Every path gets one level
longer (`classification.topics[1]` instead of `topics[1]`), authors have to remember which area a
field belongs to (is `prerequisites` classification or content?), and nothing reads the areas as a
unit.

### 4. Field reference (format version 1)

"single-line" and "text" are defined in decision 5; "slug" is `^[a-z0-9]+(?:-[a-z0-9]+)*$` (lowercase
letters and digits, single hyphens between them, like `clean-cancellation`). Lengths count Unicode
characters (code points), as JSON Schema does.

| Path | Type | Req. | Rule |
|---|---|---|---|
| `$schema` | string | no | single-line; ignored (editor hint) |
| `formatVersion` | integer | yes | must be `1` |
| `title` | string | yes | single-line, 1–80 |
| `summary` | string | yes | single-line, 1–280 (fits a card in the catalogue) |
| `authors` | list | yes | 1–10 items |
| `authors[].name` | string | yes | single-line, 1–100 |
| `authors[].email` | string | no | single-line, ≤254, a bare address (`net/mail.ParseAddress`, no display name) |
| `authors[].url` | string | no | single-line, ≤2048, absolute `http` or `https` URL |
| `license` | string | yes | `^[A-Za-z0-9][A-Za-z0-9.+-]*$`, ≤64, a non-deprecated SPDX id (decision 8) |
| `languages` | list | no* | 0–5 unique tech slugs |
| `tools` | list | no* | 0–10 unique tech slugs |
| `topics` | list | yes | 1–10 unique slugs, each ≤40 |
| `difficulty` | string | yes | `beginner`, `intermediate` or `advanced` |
| `estimatedMinutes` | integer | yes | 1–480 |
| `prerequisites` | list | no | 0–10 unique items, each single-line 1–200 |
| `instructions` | object | yes | |
| `instructions.learner` | object | yes | exactly one of `file` / `text` |
| `instructions.teacher` | object | no | exactly one of `file` / `text` |
| `instructions.*.file` | string | – | `^[^/\\]+(?:/[^/\\]+)*$`, ≤255, plus the file rules (decision 6) |
| `instructions.*.text` | string | – | text, 1–65536 |
| `objectives` | list | yes | 1–20 items, ids unique |
| `objectives[].id` | string | yes | slug, 1–40 |
| `objectives[].title` | string | yes | single-line, 1–100 |
| `objectives[].description` | string | no | text, 1–4000 |
| `objectives[].checks` | list | yes | 1–10 unique items |
| `objectives[].checks[]` | string | – | single-line, 1–500 |
| `suggestedPersona` | string | no | `^(?:[a-z0-9]+(?:-[a-z0-9]+)*/)?[a-z0-9]+(?:-[a-z0-9]+)*$`, ≤80 |

\* `languages` and `tools` together must have at least one entry: a kata about `git rebase` has
`tools: [git]` and no language, a Go kata has `languages: [go]`, a Terraform kata may have
`languages: [hcl]` and `tools: [terraform]`. A **tech slug** is `^[a-z0-9][a-z0-9+#.-]*$`, ≤40, so
`c++`, `c#` and `node.js` fit. There is no fixed vocabulary yet (`golang` and `go` are both
accepted); a curated list with aliases belongs to search (L4) and would be a new format version if it
ever becomes a validation rule.

Notes on individual choices:

- **`estimatedMinutes` as an integer**, not a duration string like `"1h"`. It is a search filter
  ("katas under 30 minutes"), JSON has no duration type, and an integer needs no parser in every
  client. The cap of 480 (one working day) catches unit mistakes like `estimatedMinutes: 3600`.
- **`prerequisites` are sentences**, not references to other katas. References would be a series by
  the back door, which the owner ruled out; the learner's agent reads the sentences and searches.
- **`topics` are required** (at least one). Search filters and the "what next" agent depend on them;
  an author who cannot name one topic has not finished the kata.
- **Authors are objects** `{name, email?, url?}` rather than strings like `"Alice <a@example.com>"`
  (npm style). Strings would need a parser and still be ambiguous. A Katalog `handle` is not a field:
  katas move between instances (federation is a `git fetch`), and a handle is only meaningful on one
  instance. Who *published* a kata is known from the repository owner anyway.
- **`difficulty` has three levels.** More levels invite arguments about the difference between
  "intermediate" and "upper intermediate" without helping search.

### 5. Strings: single-line versus text, and patterns that mean the same in Go and in JSON Schema

Two kinds of string:

- **single-line**: no line break, no leading or trailing whitespace. Pattern
  `^[^\t\n\r ](?:[^\n\r]*[^\t\n\r ])?$`. Used for titles, names, checks and everything shown in a
  list or a heading.
- **text**: Markdown, any number of lines, but not blank. Pattern `[^\t\n\r ]` (unanchored: at least
  one non-whitespace character). Used for `description` and inline instruction `text`.

There is no trimming: the value the author wrote is the value stored, and the Go validator and the
schema see the same string. That matters for YAML block scalars: `description: |` keeps a trailing
newline, which is fine for text; a check written as `>` would end in `\n` and is rejected as not
single-line, with a message that suggests `>-` or a plain scalar.

The patterns avoid `\s`, `\S` and `.` on purpose. JSON Schema patterns are ECMAScript regular
expressions, Go uses RE2, and these three differ between the engines (`\s` is ASCII-only in Go but
Unicode in ECMAScript; `.` matches `\r` in Go but not in ECMAScript). Every pattern in this format is
written with explicit character classes and only RE2-compatible syntax (no lookahead), so the
*same string* goes into the Go rules table and into the schema, and the sync test (decision 12) can
compare them literally.

*Rejected: trimming on load.* The schema cannot trim, so an editor would then flag a value the
validator accepts.

### 6. Instructions: inline text or a file, never guessed

```yaml
instructions:
  learner:
    file: README.md        # content of README.md
  teacher:
    text: |                # inline Markdown
      Learners often close the jobs channel from a worker. Ask who owns the channel.
```

Each instruction is an object with exactly one of `file` or `text`. After loading, the Go value
carries the resolved Markdown in a field that is not part of the format (`Content`), so consumers
never need to know which form the author chose.

A `file` is a path relative to the repository root, using `/`. It must:

1. satisfy `fs.ValidPath` (no leading `/`, no `.` or `..` elements, no empty elements), so
   `../secrets.md` and `/etc/passwd` are rejected before anything is opened;
2. not be the manifest itself;
3. exist and be a regular file: `fs.Stat` must succeed and report a regular mode;
4. not be a symbolic link: when `fsys` implements `fs.ReadLinkFS` (Go 1.25+; `os.DirFS` does),
   `fs.Lstat` must not report `ModeSymlink`. This matters for the CLI, which validates a directory on
   disk via `os.DirFS`: `os.DirFS` follows symlinks even when they point outside the directory, so a
   `README.md -> /home/alice/.ssh/id_ed25519` link would otherwise be read and shown;
5. be at most 256 KiB and valid UTF-8 (`utf8.Valid`).

**Starter files** are simply every file in the repository at the version the attempt starts from,
including `README.md`, `TEACHER.md` and the manifest. There is no `files:` list and no exclusion: the
attempt is a fork, so the learner gets the whole tree anyway.

**Teacher instructions are not secret.** They are in the repository, and the learner can read them.
That fits the honour system of the kata-library proposal ("copying only cheats yourself"). They are
meant for the AI acting as teacher (what to hint, which mistakes are common, what not to give away)
and for human mentors.

*Rejected: a bare string that is a path* (`instructions: README.md`, the owner's first sketch). Is
`learner: Read the README` text or a file called "Read the README"? Deciding by "looks like a path"
or "exists in the repo" is a heuristic that changes meaning when a file is added. The object form
costs one line and is never ambiguous. *Rejected: separate keys* (`learner` and `learnerFile`): two
fields that exclude each other, at two places, is the same thing with worse names. *Rejected:
convention only* (the learner instructions are always `README.md`). Many authors want the README to
describe the kata to people browsing the repo, not to address the learner.

### 7. Objectives and checks: one or more statements per objective

Objectives are a list in the file (YAML and JSON have no set type) but an **unordered set** in
meaning: the learner and their agent choose the order of work, progress is "how many are met", and
no consumer may infer a sequence from the order. Consumers may still *display* objectives in file
order. Uniqueness is by `id`.

The `id` is what keeps an objective's identity across versions: if v1.3 keeps the id
`clean-cancellation`, a review of a v1.2 submission that met it still counts for it. Changing an id
means "this is a different objective". That cannot be enforced inside one manifest; L2 can warn when
a new version drops ids.

**Granularity (the proposal's open question):** an objective has **one or more checks**, each a
single natural-language statement (single-line, ≤500 characters). A reviewer judges each check as
satisfied or not; the objective is met when all of its checks are satisfied. The example's
`clean-cancellation` has three checks because "stops cleanly" means three separately observable
things (no new work, all goroutines exit, no races). A reviewer can say exactly which one failed, and
a learner gets a list instead of an essay.

- *Rejected: exactly one check per objective.* Authors would either write long compound sentences
  ("…and…and…") that reviewers half-satisfy, or split one idea into many tiny objectives, making
  "3 of 5" meaningless.
- *Rejected: checks only at kata level.* Then a review cannot say which objective is met, and
  progress disappears.
- *Rejected: ids for checks.* Reviews report per objective; a reviewer's comment can quote the check.
  If per-check reporting is ever needed, that is format version 2.
- *Rejected: weights or points per check.* Scoring is deferred; nothing would read them.
- *Rejected: executable checks* (a `command: go test ./...` field). The owner's principle: nothing a
  kata author writes runs on the learner's machine. A check may still *describe* something a reviewer
  can verify, as long as it is a sentence.

### 8. License: an SPDX id from an embedded list, exact spelling

`license` is required (so forking is legally clean) and must be the identifier of a license on the
SPDX License List (the industry-standard registry of license ids such as `MIT`, `Apache-2.0`,
`CC-BY-SA-4.0`) that is not marked deprecated. The list is embedded as
`backend/internal/manifest/spdx-licenses.txt`, one id per line, with a first comment line naming
the list release it came from, for example `# SPDX License List 3.27, non-deprecated ids`. It is
extracted once from `json/licenses.json` of the tagged release in
`github.com/spdx/license-list-data`; updating it is a deliberate edit, reviewed like code.

SPDX ids are case-insensitive by the SPDX spec, but the manifest must use the canonical spelling, so
a catalogue filter on `MIT` finds every MIT kata. A case-insensitive match produces a helpful error:
`license: unknown SPDX license id "mit" (did you mean "MIT"?)`.

A kata often has text and code under different licenses (the proposal mentions CC BY-SA for text,
MIT for code). Format version 1 takes one id; an author who needs two documents that in the repo's
`LICENSE` files and picks the one that governs reuse of the kata as a whole.

*Rejected: SPDX expressions* (`MIT AND CC-BY-SA-4.0`). They need a parser and complicate catalogue
filters; one id covers the MVP. *Rejected: `LicenseRef-…` custom licenses.* They defeat the point of
legally clean forks. *Rejected: a pattern only.* `MTI` would pass; strict means typos surface.

### 9. Format version policy and `$schema`

`formatVersion` is an integer and must be `1`. Validation reads it first:

- missing or not an integer → one error at `formatVersion`, nothing else is reported;
- an integer other than 1 → one error, `formatVersion: unsupported format version 2 (supported: 1)`,
  and nothing else. A manifest written for a newer format would otherwise produce a wall of
  "unknown field" errors that hides the real cause: the tool is too old.

**A published format version never changes.** Adding an optional field looks harmless, but strict
decoding means an older CLI would reject manifests that use it, with a confusing "unknown field".
So every change, additive or not, is a new format version, and the package then supports both.
"No format migration" means version-1 katas are never rewritten; they stay version 1 forever. Until
a second version exists the package does not dispatch on versions at all (no abstraction for one
case).

`$schema` is the one field outside the format: an optional single-line string that JSON editors use
to find the schema. Its value is not checked against the format version. YAML editors use the
`# yaml-language-server: $schema=…` comment instead, which needs nothing from us.

*Rejected: semantic versions* (`formatVersion: "1.1"`). Minor versions only make sense if minor
changes are compatible, and with strict decoding they are not. *Rejected: deriving the version from
`$schema`.* It is optional, a URL, and editors rewrite it.

### 10. Choosing the YAML library: `go.yaml.in/yaml/v3`, used only as a parser

`gopkg.in/yaml.v3` was archived in 2025; the YAML organisation continues it as `go.yaml.in/yaml/v3`
(same API, maintained; v3.0.4 is in the local module cache). We use only its parser, to get a
`yaml.Node` tree: every node knows its kind (mapping, sequence, scalar, alias), its resolved tag
(`!!str`, `!!int`, `!!null`, …) and its line. We do **not** call `yaml.Unmarshal`.

JSON is **not** parsed by the YAML parser, even though JSON is nearly a subset of YAML 1.2:
`go.yaml.in/yaml/v3` does not support the JSON escape `\/` (checked in `scannerc.go`), and YAML
forbids tab indentation, which is legal in JSON. Instead a JSON manifest is read with
`encoding/json`'s `Decoder.Token()` (with `UseNumber`) and turned into the same `yaml.Node` tree:
objects become mapping nodes, arrays sequence nodes, strings `!!str`, numbers `!!int` (no `.`, `e`
or `E`) or `!!float`, booleans `!!bool`, null `!!null`; each node's line is computed from
`Decoder.InputOffset()` after the token. Trailing data after the root value is an error. So both
syntaxes produce one tree with lines, and exactly one piece of code validates it.

Before parsing, a leading UTF-8 byte order mark is stripped, and files over 1 MiB are rejected.
For YAML, a stream with more than one document, alias nodes (`*ref`) and anchors are errors: aliases
make shared or recursive structures (and "billion laughs" expansion) possible, and no manifest needs
them. A merge key `<<:` is just an unknown field. An empty file or a root that is not a mapping is an
error at the file level.

Syntax errors become one `Error` with the file and, where available, the line: for YAML from the
`line N:` the parser puts in its message (extracted with a regexp, the rest of the message kept),
for JSON from `*json.SyntaxError.Offset`.

*Rejected: `sigs.k8s.io/yaml`* (Kubernetes' approach: convert YAML to JSON, then `encoding/json`
with `DisallowUnknownFields`). It is strict and JSON-compatible, but the conversion throws away line
numbers, `encoding/json` stops at the first error, and its messages name Go types
(`json: unknown field "titel"`), not paths. *Rejected: `yaml.Decoder.KnownFields(true)` plus
`json.Decoder.DisallowUnknownFields()`.* Two decoders with different error formats, different
duplicate-key behaviour (`encoding/json` silently keeps the last duplicate), and type coercion that
would let `title: 123` through as `"123"`. *Rejected: `github.com/goccy/go-yaml`.* Good error
messages, but a larger dependency for something the node tree already gives us. *Rejected:
`go.yaml.in/yaml/v4`.* Not released as stable yet.

### 11. Package API

Everything lives in `backend/internal/manifest` (package `manifest`). It is pure: it reads only from
the `fs.FS` it is given, and it has no configuration, network or database access. The only exported
behaviour is `Load`, the schema bytes and handler, and `SearchText`.

```go
// FileNames are the accepted manifest names, in the order used in messages.
var FileNames = []string{"katalog.yaml", "katalog.yml", "katalog.json"}

type Difficulty string

const (
	Beginner     Difficulty = "beginner"
	Intermediate Difficulty = "intermediate"
	Advanced     Difficulty = "advanced"
)

type Manifest struct {
	Schema           string       `json:"$schema,omitempty"`
	FormatVersion    int          `json:"formatVersion"`
	Title            string       `json:"title"`
	Summary          string       `json:"summary"`
	Authors          []Author     `json:"authors"`
	License          string       `json:"license"`
	Languages        []string     `json:"languages,omitempty"`
	Tools            []string     `json:"tools,omitempty"`
	Topics           []string     `json:"topics"`
	Difficulty       Difficulty   `json:"difficulty"`
	EstimatedMinutes int          `json:"estimatedMinutes"`
	Prerequisites    []string     `json:"prerequisites,omitempty"`
	Instructions     Instructions `json:"instructions"`
	Objectives       []Objective  `json:"objectives"`
	SuggestedPersona string       `json:"suggestedPersona,omitempty"`

	File string `json:"-"` // which manifest was loaded, e.g. "katalog.yaml"
}

type Author struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

type Instructions struct {
	Learner Instruction  `json:"learner"`
	Teacher *Instruction `json:"teacher,omitempty"`
}

type Instruction struct {
	File    string `json:"file,omitempty"`
	Text    string `json:"text,omitempty"`
	Content string `json:"-"` // resolved Markdown: Text, or the file's content
}

type Objective struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Checks      []string `json:"checks"`
}

// Load finds the manifest at the root of fsys, decodes and validates it, and
// resolves instruction files. On failure it returns nil and an Errors value.
func Load(fsys fs.FS) (*Manifest, error)

// Error is one problem. Line is 0 when unknown; Path is "" for file-level problems.
type Error struct {
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// Errors is every problem found, sorted by line, then path. It implements error;
// Error() joins the entries with "\n".
type Errors []Error
```

`Error.Error()` renders `file:line: path: message`, leaving out the parts that are empty (the
"no manifest" and "multiple manifests" errors have no file, line or path and render as the bare
message; a YAML syntax error has a file and a line but no path). `Errors` and `Error` have JSON tags so
L2 and the api can return them as data, not as a string to be parsed.

The `json` tags serve two purposes: they are the field names of the format (the decoder reads them,
decision 12), and `json.Marshal(manifest)` writes a valid `katalog.json`, which the YAML/JSON
equivalence test uses.

*Rejected: exporting a `Parse(name, data)` that skips file resolution.* No consumer needs a manifest
whose file references are unchecked; tests use `fstest.MapFS`. *Rejected: returning a partial
manifest alongside errors.* Every consumer treats an invalid manifest as invalid.

### 12. How validation works: node tree, one strict walk, one rules table, one semantic pass

```
bytes ──parse──► yaml.Node tree ──walk(type, node, path)──► Manifest + lines map + errors
                 (YAML parser, or                  │
                  JSON tokens → nodes)             ├─ unknown field / duplicate key / wrong kind or tag
                                                   ├─ required (from rules table)
                                                   └─ per-value rules (from rules table)
                                     ──semantic pass──► license list, languages∪tools, unique ids,
                                                        file/text exclusivity, email/url, file rules
```

**The walk** is a small reflection-based decoder over the Go types above. It handles exactly the kinds
the types use: struct (from a mapping node, fields matched by `json` tag name), slice (from a
sequence node), string and named string types (from a scalar tagged `!!str`), int (from a scalar
tagged `!!int`, converted with `strconv.ParseInt` after the YAML resolver's normalisation), and
pointer to struct. For each value it records the path's line in a `map[string]int` (`"objectives[1]"
→ 33`, `"objectives[1].title" → 34`), so later errors about a path get a line. Its errors:

| Situation | Message |
|---|---|
| key not in the struct | `objectives[1].titel: unknown field` |
| key repeated in a mapping | `title: duplicate key (first at line 4)` |
| wrong node kind | `authors: must be a list` / `instructions: must be an object` |
| scalar with wrong tag | `title: must be a string` / `estimatedMinutes: must be an integer` |
| alias or anchor | `objectives[0]: anchors and aliases are not supported` |
| required field missing or `null` | `objectives[1].title: required` |

A missing field has no line of its own; its error uses the line of the enclosing mapping.

**The rules table** (`rules.go`) is the single Go source of every limit in decision 4, keyed by the
path with indices replaced by `[]`:

```go
type rule struct {
	Required          bool
	MinLen, MaxLen    int      // strings, in code points; 0 = no limit
	Pattern           string   // anchored where needed; same string as in the schema
	PatternHint       string   // human wording for the error, e.g. "lowercase letters, digits and single hyphens"
	MinItems, MaxItems int     // lists; 0 = no limit
	Unique            bool     // lists of strings
	Enum              []string
	Min, Max          int      // integers
	Const             *int
}

var rules = map[string]rule{
	"title":                {Required: true, MinLen: 1, MaxLen: 80, Pattern: singleLine, PatternHint: hintSingleLine},
	"objectives[].checks":  {Required: true, MinItems: 1, MaxItems: 10, Unique: true},
	"objectives[].checks[]": {MinLen: 1, MaxLen: 500, Pattern: singleLine, PatternHint: hintSingleLine},
	// … one entry per row of decision 4
}
```

The walk applies the entry for a path as it decodes the value: `objectives[2].checks: must have at
least 1 item`, `topics[1]: must be unique (same as topics[0])`, `title: must be at most 80
characters`, `difficulty: must be one of beginner, intermediate, advanced`, `objectives[0].id: must
be a slug (lowercase letters, digits and single hyphens)`. Patterns are compiled once at package
init with `regexp.MustCompile`.

**The semantic pass** runs after the walk, on the decoded struct, for rules that involve more than
one value or the file system: license list membership (decision 8), at least one language or tool
(error at `languages`), unique objective ids (error at the later one: `objectives[3].id: duplicate
objective id "all-results" (also objectives[0].id)`), exactly one of `file`/`text` (error at
`instructions.learner`), email and URL parsing, and the file rules (decision 6), which also fill
`Content`. File rules are checked only when the walk produced no errors for that instruction.

All errors are collected, sorted by line then path, and returned together. The only early exits are
the ones that make the rest meaningless: no or multiple manifests, a syntax error, a root that is not
an object, and a missing or unsupported format version.

*Rejected: separate decode and validate passes over `map[string]any`.* Loses lines, needs the field
list twice. *Rejected: struct tags for limits* (`validate:"min=1,max=80"`, as in
`go-playground/validator`). Another dependency and a mini-language in strings, and the sync test
would have to parse it.

### 13. The JSON Schema: hand-written, embedded, served, kept in sync by a test

`backend/internal/manifest/kata-manifest-v1.schema.json` is a JSON Schema draft 2020-12 document,
written by hand: an object with `additionalProperties: false` everywhere, `required` lists,
`$defs` for `author`, `instruction` and `objective`, and a `description` on **every** property
(these descriptions are what an editor shows on hover and what an AI assistant reads, so they are
the authors' documentation; the goal "authors write the manifest without reading platform code"
rests on them). `instruction` uses `oneOf` of `required: [file]` and `required: [text]`; the root uses
`anyOf` to require a non-empty `languages` or `tools`.

It is embedded with `//go:embed` as `manifest.SchemaJSON []byte`, and `manifest.ServeSchema` (an
`http.HandlerFunc`) writes it with `Content-Type: application/schema+json` and
`Cache-Control: public, max-age=3600`. `backend/cmd/api/main.go` mounts it at
`GET /api/v1/schemas/kata-manifest/v1.json` on the api mux before the `/api/v1/` not-found
catch-all. That path is already routed to the api by Traefik (`PathPrefix(/api)`) and needs no
session, so editors can fetch it anonymously. With each release the schema ships inside the api
binary, which covers the proposal's "publish the schema with each release".

**The sync test** (`schema_test.go`) walks the schema and the Go `Manifest` type side by side
(following `$ref: "#/$defs/…"`) and fails when:

- a struct's `json` field names differ from the schema object's `properties` keys, or the object lacks
  `additionalProperties: false`;
- a schema `type` does not match the Go kind (`string`, `integer`, `array`, `object`);
- a schema `required` list differs from the fields whose rule has `Required: true`;
- for any path, `minLength`, `maxLength`, `pattern`, `minItems`, `maxItems`, `uniqueItems`, `enum`,
  `minimum`, `maximum` or `const` differs from the rules table (absent in the schema ⇔ zero value in
  the table);
- a rules-table key names a path that does not exist in the type (a stale rule);
- a property has no `description`.

It deliberately ignores `oneOf`/`anyOf` (checked by review; there are two) and `format` (an
annotation only).

**Go-only rules** the schema cannot or does not express, so the schema accepts slightly more than
the validator, never less: SPDX list membership; duplicate keys (a schema sees parsed data, where
duplicates are already gone); objective id uniqueness (`uniqueItems` compares whole objects); every
file rule; email and URL parsing (the schema only annotates `format: email` / `format: uri`); the
one-manifest rule; and JSON numbers such as `45.0`, which JSON Schema counts as integers and the
validator rejects.

*Rejected: generating the schema from the Go types* (e.g. `github.com/invopop/jsonschema`). A new
dependency, and the generated output still needs hand-written descriptions, patterns and `oneOf`,
fed back through struct tags; the hand-written file is shorter than that configuration.
*Rejected: a corpus test with a JSON Schema validator library* (e.g.
`github.com/santhosh-tekuri/jsonschema/v6`) as the sync guarantee. It needs a dependency and only
catches drift that a test case happens to exercise; the structural comparison catches every field
and limit. If the CLI ever validates against the schema itself, that library can be added then.

### 14. Search text: which fields feed full-text search and embeddings

`func (m *Manifest) SearchText() string` returns the text L4 indexes, both for Postgres full-text
search and for embeddings (numeric vectors computed from text by an embedding model, so that a query
like "concurrency for someone coming from Python" finds a kata that never uses those words). Fields,
in this order, most important first so that a consumer that truncates keeps the essentials:

1. `title`
2. `summary`
3. `languages`, `tools`, `topics`, `difficulty`, as one line each, e.g. `Topics: concurrency,
   channels, goroutines, context`
4. `prerequisites`, one per line
5. each objective: its `title`, `description` and `checks` (in file order: the text is for matching,
   not for meaning)
6. learner instructions (`Content`)

Left out, with the reason:

| Field | Why not |
|---|---|
| teacher instructions | hints, common mistakes and spoilers; they describe how to teach, not what is learned, and would match queries like "hint" |
| authors, license | filters, not topics; search by author is a filter in L4 |
| `estimatedMinutes` | a numeric filter |
| `suggestedPersona` | about teaching style, not content |
| objective ids, file paths | identifiers, not language |

Chunking long instructions for an embedding model's input limit is L4's job.

### 15. The example kata

`examples/katas/go-worker-pool/` is a new top-level directory (outside the Go module, so `go vet` and
`gofmt` in `backend/` do not see it). It contains exactly the files of decision 1:

- `katalog.yaml` as in decision 1;
- `README.md`: addressed to the learner: what a worker pool is (two paragraphs), the `Run` signature,
  what to implement, how to try it (`go run`, writing their own small `main` or test), no solution;
- `TEACHER.md`: for the teaching AI or a mentor: the usual mistakes (closing the jobs channel from a
  worker, one goroutine per job, forgetting to drain on cancellation, writing results with `append`
  from several goroutines), which questions to ask instead of giving the answer, what a good solution
  looks like in outline (no code);
- `go.mod`: `module example.com/workerpool` and `go 1.26`;
- `pool.go`: package `workerpool` with

  ```go
  type Job struct {
  	ID    int
  	Input string
  }

  type Result struct {
  	JobID  int
  	Output string
  }

  // Run processes jobs with exactly workers goroutines and returns one result per job,
  // at the job's index. It stops early when ctx is cancelled or process fails.
  func Run(ctx context.Context, workers int, jobs []Job,
  	process func(context.Context, Job) (Result, error)) ([]Result, error) {
  	panic("TODO: implement Run")
  }
  ```

The example is loaded by a test in `backend/internal/manifest` via
`os.DirFS("../../../examples/katas/go-worker-pool")` (the test suite runs from the package directory,
`backend/scripts/test.sh` runs in the repository), so it cannot silently become invalid. L6 can copy
it as the starting point of `katalog kata init`; seeding it into a running instance's library belongs
to the kata-library changes.

## Risks / Trade-offs

- [Freezing format version 1 means even small additions need version 2] → Accepted on purpose:
  strict decoding makes every addition breaking for older tools. Keep version 1 small, and add fields
  only when a consumer exists.
- [The SPDX list goes stale, rejecting a newly added license] → The file names its SPDX release;
  updating it is a one-file change. New licenses are rare and authors have hundreds of others.
- [Schema and validator drift in `oneOf`/`anyOf` or patterns the test cannot compare] → Only two
  such constraints exist, both covered by validator tests; the schema is allowed to be more lenient,
  never stricter.
- [The reflection walker supports only the kinds the types use] → A new field kind (a bool, a map)
  makes the walker fail loudly in tests (`unsupported kind`), not silently accept anything.
- [Line numbers for JSON come from token end offsets] → Exact for keys and scalars, which is where
  errors point; for a missing field the enclosing object's line is used, as for YAML.
- [Authors use `golang` and `go` interchangeably] → No vocabulary in version 1; search (L4)
  normalises aliases. Making a vocabulary mandatory later is a new format version.
- [Teacher instructions are readable by learners] → Intended (honour system); documented in the
  schema description of `instructions.teacher`.

## Deviations recorded during implementation

- **YAML library version is v3.0.6, not v3.0.4.** goose v3.30.1, which the backend already requires,
  pulls in `go.yaml.in/yaml/v3` v3.0.6. Pinning v3.0.4 made `go get` downgrade goose to v3.27.3,
  which no longer builds. The API is identical.
- **The symlink check covers every path element, not only the file (decision 6).** `os.DirFS`
  follows a symlinked directory: with `docs -> /home/alice`, the reference `docs/README.md` would
  read a file outside the repository even though `docs/README.md` itself is not a link. So each
  element of the path is checked with `fs.Lstat`.
- **The manifest itself must be a regular file.** `Load` checks `katalog.yaml` with `fs.Lstat` and
  rejects a symlink or anything else that is not a regular file (`katalog.yaml: must be a regular
  file`), for the same reason as above.
- **Errors are fully sorted by line, then path (decisions 11 and 12).** The example output under
  decision 1 lists line 34 before line 33; the implementation follows the sort rule, not that
  example.
- **Message wording not given by decision 12** (e.g. `must be at most 120 characters`,
  `must have exactly one of file or text`, `file is not UTF-8 text: X`) was written during
  implementation and is pinned by `backend/internal/manifest/load_test.go`.

## Migration Plan

Nothing to migrate: no katas exist. The change adds a package, a schema route and an example. Rolling
back means removing the route line in `backend/cmd/api/main.go`; nothing else depends on the
package until L2/L4/L6.

## Open Questions

- The schema's canonical `$id` (and the URL in the `yaml-language-server` comment of the example)
  needs the public SaaS domain. Until it is decided the schema has no `$id`; the example uses the
  documentation domain `www.katalog.acmealias.org`. Adding `$id` later does not change validation, so
  it does not need a new format version.
- Whether `suggestedPersona` should resolve platform personas before community ones when a bare slug
  is given is for the persona change to decide; the format already allows `handle/slug`.
