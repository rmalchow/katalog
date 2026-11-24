All paths are relative to the repository root. Read `design.md` first; it fixes the field table
(decision 4), the string patterns (decision 5), the Go types (decision 11), the error messages
(decision 12) and the example kata (decisions 1 and 15). Each group ends green:
`development/dev check` and `development/dev test` pass. Implement after the in-flight foundation
changes (`identity`, `oauth-authorization-server`); only group 7 touches a file they also touch
(`backend/cmd/api/main.go`).

Order (groups inside a wave touch disjoint files and can run in parallel):

```
wave 1:  1 example kata (sonnet)   2 core decoder + validator (opus)
wave 2:  3 SPDX licenses (sonnet, needs 2)   4 JSON Schema + sync test (opus, needs 2)   5 search text (sonnet, needs 2)
wave 3:  6 example + equivalence tests (sonnet, needs 1-4)   7 schema route + docs (sonnet, needs 4)
wave 4:  8 verification (sonnet, needs all)
```

Only group 2 edits `backend/go.mod`/`backend/go.sum`. Only groups 2 and 3 edit
`backend/internal/manifest/validate.go`, in different waves.

## 1. Example kata (sonnet) — `examples/katas/go-worker-pool/`, `AGENTS.md`

- [x] 1.1 `examples/katas/go-worker-pool/katalog.yaml`: exactly the manifest of design.md decision 1
- [x] 1.2 `examples/katas/go-worker-pool/go.mod` (`module example.com/workerpool`, `go 1.26`) and `pool.go` with `Job`, `Result` and the panicking `Run` from decision 15; `go build ./...` inside that directory succeeds
- [x] 1.3 `examples/katas/go-worker-pool/README.md`: learner instructions per decision 15 (what a worker pool is, the `Run` contract, what to implement, how to try it; no solution)
- [x] 1.4 `examples/katas/go-worker-pool/TEACHER.md`: teacher notes per decision 15 (usual mistakes, questions to ask instead of answers, outline of a good solution without code)
- [x] 1.5 `AGENTS.md`: add `examples/` to the layout block ("example katas; `go-worker-pool` is validated by the manifest tests")

## 2. Core decoder and validator (opus) — `backend/internal/manifest/` (types, errors, decode, rules, validate, load)

- [x] 2.1 `backend/go.mod`/`backend/go.sum`: add `go.yaml.in/yaml/v3` (v3.0.4); `go mod tidy` once the package imports it
- [x] 2.2 `backend/internal/manifest/manifest.go`: package doc comment (what a manifest is, pointer to the schema route), `FileNames`, the `Difficulty` constants and the types `Manifest`, `Author`, `Instructions`, `Instruction`, `Objective` exactly as in decision 11
- [x] 2.3 `backend/internal/manifest/errors.go`: `Error` (JSON tags as in decision 11; `Error()` renders `file:line: path: message` omitting empty parts) and `Errors` (`Error()` joins with `\n`; a `sort` helper ordering by line, then path)
- [x] 2.4 `backend/internal/manifest/rules.go`: the `rule` struct, the pattern constants (`singleLine`, `text`, `slug`, `techSlug`, `license`, `filePath`, `persona` — literal strings from decisions 4 and 5) with their hints, the `rules` map with one entry per row of decision 4 (key = path with `[]` for indices, including `formatVersion` with `Const: 1` and `$schema`), patterns compiled once at init
- [x] 2.5 `backend/internal/manifest/decode.go`: `parseYAML(data) (*yaml.Node, error)` (one document only; BOM stripped; syntax error line extracted) and `parseJSON(data) (*yaml.Node, error)` (`json.Decoder` tokens with `UseNumber` → nodes with tags and lines from `InputOffset`; trailing data and syntax errors reported with lines) per decision 10
- [x] 2.6 Same file: the reflection walker per decision 12: struct/slice/string/int/pointer-to-struct only (anything else panics `unsupported kind`), fields by `json` tag, unknown field, duplicate key (with first line), wrong kind, wrong scalar tag, aliases/anchors, required (from `rules`), per-value rules (length in runes, pattern, enum, min/max, const, item counts, uniqueness), records `map[string]int` path → line; messages exactly as in decision 12
- [x] 2.7 `backend/internal/manifest/validate.go`: semantic pass per decision 12: at least one language or tool, unique objective ids, exactly one of `file`/`text` per instruction, author email (`net/mail.ParseAddress`, bare address only) and url (absolute, `http`/`https`), and the file rules of decision 6 (`fs.ValidPath`, not the manifest, `fs.Stat` regular file, `fs.Lstat` not a symlink when `fs.ReadLinkFS`, ≤256 KiB, `utf8.Valid`) filling `Content`; inline text fills `Content` directly. Leave a clearly named hook `checkLicense(m, add)` that only checks the pattern (group 3 fills it)
- [x] 2.8 `backend/internal/manifest/load.go`: `Load(fsys)`: find the manifest per decision 2 (exact names, multiple → error naming them, none → error with case-insensitive hint), 1 MiB limit, parse by extension, empty file / non-object root errors, format version first (missing / not integer / unsupported → single error, stop), walk, semantic pass, sorted `Errors` or the manifest with `File` set
- [x] 2.9 `backend/internal/manifest/load_test.go`: table-driven over `fstest.MapFS` with a valid minimal YAML manifest as base; one case per spec scenario of the requirements Manifest file, Format version, Strict decoding, Error reporting, Classification fields, Instructions and starter files (symlink via a temp dir and `os.Symlink` + `os.DirFS`), Objectives and checks, Suggested persona; each asserts the exact rendered error lines. Plus: JSON syntax error line, YAML multi-document, alias, `>` folded check rejected as not single-line, `estimatedMinutes: 45.0` in JSON rejected, BOM accepted, file over 256 KiB, non-UTF-8 file

## 3. SPDX licenses (sonnet) — `backend/internal/manifest/` (license list)

- [x] 3.1 `backend/internal/manifest/spdx-licenses.txt`: first line `# SPDX License List <release>, non-deprecated ids`, then every non-deprecated `licenseId` from `json/licenses.json` of the latest tagged release of `github.com/spdx/license-list-data`, sorted, one per line
- [x] 3.2 `backend/internal/manifest/license.go`: `//go:embed spdx-licenses.txt`; parsed once into a set plus a lowercase → canonical map; `knownLicense(id) (canonical string, exact bool)`
- [x] 3.3 `backend/internal/manifest/validate.go`: `checkLicense` reports `unknown SPDX license id "MTI"` or `unknown SPDX license id "mit" (did you mean "MIT"?)` at path `license`
- [x] 3.4 `backend/internal/manifest/license_test.go`: `MIT`, `Apache-2.0`, `CC-BY-SA-4.0` known; `mit` suggests `MIT`; `MTI` unknown; a deprecated id (`GPL-2.0`) unknown; the list has no duplicates and starts with the release comment

## 4. JSON Schema and sync test (opus) — `backend/internal/manifest/` (schema)

- [x] 4.1 `backend/internal/manifest/kata-manifest-v1.schema.json`: draft 2020-12, no `$id`, per decision 13: `additionalProperties: false` on every object, `required` lists, `$defs` `author`/`instruction`/`objective`, every limit and pattern of decision 4 as the identical string, `oneOf` file/text, `anyOf` languages/tools, `format: email`/`uri` annotations, a `description` on every property written for authors (the teacher description says it is visible to learners; checks say "one statement a reviewer can judge")
- [x] 4.2 `backend/internal/manifest/schema.go`: `//go:embed` as `SchemaJSON []byte`; `ServeSchema(w, r)` writing it with `Content-Type: application/schema+json` and `Cache-Control: public, max-age=3600`
- [x] 4.3 `backend/internal/manifest/schema_test.go`: the structural sync test of decision 13 (properties ↔ `json` tags, `additionalProperties: false`, types, `required` ↔ `Required`, every compared keyword ↔ rules table, no stale rule keys, every property described); every schema pattern compiles with Go `regexp`; `ServeSchema` returns 200, the content type and bytes equal to `SchemaJSON`

## 5. Search text (sonnet) — `backend/internal/manifest/` (search)

- [x] 5.1 `backend/internal/manifest/search.go`: `(*Manifest).SearchText() string` per decision 14 (field order, one-line label format for languages/tools/topics/difficulty, empty parts skipped)
- [x] 5.2 `backend/internal/manifest/search_test.go`: build a `Manifest` literal; title comes first; contains summary, each topic, each check and the learner `Content`; does not contain teacher `Content` (`spoiler`), author name, license, persona or objective ids

## 6. Example and equivalence tests (sonnet) — `backend/internal/manifest/example_test.go`

- [x] 6.1 `backend/internal/manifest/example_test.go`: `Load(os.DirFS("../../../examples/katas/go-worker-pool"))` succeeds; `File` is `katalog.yaml`; three objectives; learner `Content` equals `README.md`
- [x] 6.2 Same file: YAML/JSON equivalence: copy the example tree into an `fstest.MapFS`, replace `katalog.yaml` by `json.Marshal` of the loaded manifest as `katalog.json`, `Load` again, compare with `reflect.DeepEqual` apart from `File`
- [x] 6.3 Same file: reordering the example's objectives yields the same set of objective ids and no error

## 7. Schema route and docs (sonnet) — `backend/cmd/api/main.go`, `docs/development.md`

- [x] 7.1 `backend/cmd/api/main.go`: `api.HandleFunc("GET /api/v1/schemas/kata-manifest/v1.json", manifest.ServeSchema)` before the `/api/v1/` not-found catch-all
- [x] 7.2 `docs/development.md`: a short "Kata manifest" note: where the package and schema live, the schema URL on the local stack (`https://www.$BASE_DOMAIN/api/v1/schemas/kata-manifest/v1.json`), the example kata, and that the sync test fails when the schema and `rules.go` disagree

## 8. Verification (sonnet) — no file changes

- [x] 8.1 Verify: `development/dev check`, `development/dev test`, `npx openspec validate kata-manifest --strict`; with the stack up, `curl -s https://www.$BASE_DOMAIN/api/v1/schemas/kata-manifest/v1.json` anonymously returns the schema
