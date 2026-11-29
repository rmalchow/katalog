package manifest

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// base is a valid minimal manifest; line numbers in the expected errors refer to it.
const base = `formatVersion: 1
title: Worker pool
summary: Process jobs with a fixed number of goroutines.
authors:
  - name: Alice Example
license: MIT
languages: [go]
topics: [concurrency]
difficulty: intermediate
estimatedMinutes: 60
instructions:
  learner:
    file: README.md
objectives:
  - id: all-results
    title: Every job produces exactly one result
    checks:
      - Run returns one result per job.
`

const baseJSON = `{
  "formatVersion": 1,
  "title": "Worker pool",
  "summary": "Process jobs with a fixed number of goroutines.",
  "authors": [{"name": "Alice Example"}],
  "license": "MIT",
  "languages": ["go"],
  "topics": ["concurrency"],
  "difficulty": "intermediate",
  "estimatedMinutes": 60,
  "instructions": {"learner": {"file": "README.md"}},
  "objectives": [
    {"id": "all-results", "title": "Every job produces exactly one result",
     "checks": ["Run returns one result per job."]}
  ]
}
`

const readme = "# Worker pool\n\nImplement Run.\n"

// edit replaces old by new in s and fails the test if old is missing.
func edit(t *testing.T, s, old, new string) string {
	t.Helper()
	if !strings.Contains(s, old) {
		t.Fatalf("edit: %q not in manifest", old)
	}
	return strings.Replace(s, old, new, 1)
}

// repo is a MapFS with README.md and the given name/content pairs.
func repo(pairs ...string) fstest.MapFS {
	fsys := fstest.MapFS{"README.md": {Data: []byte(readme)}}
	for i := 0; i+1 < len(pairs); i += 2 {
		fsys[pairs[i]] = &fstest.MapFile{Data: []byte(pairs[i+1])}
	}
	return fsys
}

func TestLoad(t *testing.T) {
	threeObjectives := base + `  - id: bounded
    title: Bounded concurrency
    checks: [At most N jobs run at once.]
  - id: cancel
    title: Clean cancellation
    checks: []
`
	tests := []struct {
		name string
		fsys fstest.MapFS
		want string // rendered errors; "" means success
	}{
		// Manifest file
		{"yaml manifest", repo("katalog.yaml", base), ""},
		{"yml manifest", repo("katalog.yml", base), ""},
		{"json manifest", repo("katalog.json", baseJSON), ""},
		{"two manifests", repo("katalog.yaml", base, "katalog.json", baseJSON),
			"multiple manifests: katalog.json, katalog.yaml (keep exactly one)"},
		{"no manifest", repo("Katalog.yaml", base),
			"no manifest: expected katalog.yaml, katalog.yml or katalog.json at the repository root (found Katalog.yaml; names are case-sensitive)"},
		{"json file with yaml content", repo("katalog.json", base),
			"katalog.json:1: syntax error: invalid character 'o' in literal false (expecting 'a')"},

		// Format version
		{"unsupported version", repo("katalog.yaml", edit(t, base, "formatVersion: 1", "formatVersion: 3\nfancy: true")),
			"katalog.yaml:1: formatVersion: unsupported format version 3 (supported: 1, 2)"},
		{"missing version", repo("katalog.yaml", edit(t, base, "formatVersion: 1\n", "")),
			"katalog.yaml:1: formatVersion: required"},
		{"version not an integer", repo("katalog.yaml", edit(t, base, "formatVersion: 1", `formatVersion: "1"`)),
			"katalog.yaml:1: formatVersion: must be an integer"},

		// Strict decoding
		{"misspelled field", repo("katalog.yaml", edit(t, base, "    title: Every", "    titel: Every")),
			"katalog.yaml:15: objectives[0].title: required\nkatalog.yaml:16: objectives[0].titel: unknown field"},
		{"duplicate key", repo("katalog.yaml", edit(t, base, "title: Worker pool\n", "title: Worker pool\ntitle: Again\n")),
			"katalog.yaml:3: title: duplicate key (first at line 2)"},
		{"number for string", repo("katalog.yaml", edit(t, base, "title: Worker pool", "title: 123")),
			"katalog.yaml:2: title: must be a string"},
		{"editor hint", repo("katalog.json", edit(t, baseJSON, "{\n", "{\n  \"$schema\": \"https://example.org/kata-manifest/v1.json\",\n")), ""},
		{"string for list", repo("katalog.yaml", edit(t, base, "topics: [concurrency]", "topics: concurrency")),
			"katalog.yaml:8: topics: must be a list"},
		{"multiple documents", repo("katalog.yaml", base+"---\ntitle: second\n"),
			"katalog.yaml:19: more than one YAML document; a manifest is a single document"},
		{"alias", repo("katalog.yaml", edit(t, base, "topics: [concurrency]", "topics: &t [concurrency]\ntools: *t")),
			"katalog.yaml:8: topics: anchors and aliases are not supported\nkatalog.yaml:9: tools: anchors and aliases are not supported"},
		{"folded check is not single-line", repo("katalog.yaml", edit(t, base, "      - Run returns one result per job.", "      - >\n        Run returns one result per job.")),
			"katalog.yaml:18: objectives[0].checks[0]: must be a single line without leading or trailing whitespace (in YAML, use a plain scalar or >- instead of > or |)"},
		{"float in json", repo("katalog.json", edit(t, baseJSON, `"estimatedMinutes": 60`, `"estimatedMinutes": 45.0`)),
			"katalog.json:10: estimatedMinutes: must be an integer"},
		{"json syntax error", repo("katalog.json", edit(t, baseJSON, `"license": "MIT",`, `"license": "MIT"`)),
			"katalog.json:7: syntax error: invalid character '\"' after object key:value pair"},
		{"json trailing data", repo("katalog.json", baseJSON+"{}\n"),
			"katalog.json:17: syntax error: unexpected data after the top-level value"},
		{"bom", repo("katalog.yaml", "\xef\xbb\xbf"+base), ""},
		{"empty file", repo("katalog.yaml", "# nothing\n"), "katalog.yaml: file is empty"},
		{"root not an object", repo("katalog.yaml", "- a\n"), "katalog.yaml:1: must be an object at the top level"},

		// Error reporting
		{"several errors", repo("katalog.yaml", edit(t, threeObjectives, "summary: Process jobs with a fixed number of goroutines.\n", "")),
			"katalog.yaml:1: summary: required\nkatalog.yaml:23: objectives[2].checks: must have at least 1 item"},

		// Classification fields
		{"neither language nor tool", repo("katalog.yaml", edit(t, base, "languages: [go]\n", "")),
			"katalog.yaml:1: languages: at least one language or tool is required"},
		{"tool only", repo("katalog.yaml", edit(t, base, "languages: [go]", "tools: [git]")), ""},
		{"repeated topic", repo("katalog.yaml", edit(t, base, "topics: [concurrency]", "topics: [concurrency, concurrency]")),
			"katalog.yaml:8: topics[1]: must be unique (same as topics[0])"},
		{"unknown difficulty", repo("katalog.yaml", edit(t, base, "difficulty: intermediate", "difficulty: expert")),
			"katalog.yaml:9: difficulty: must be one of beginner, intermediate, advanced"},
		{"minutes out of range", repo("katalog.yaml", edit(t, base, "estimatedMinutes: 60", "estimatedMinutes: 3600")),
			"katalog.yaml:10: estimatedMinutes: must be at most 480"},
		{"title too long", repo("katalog.yaml", edit(t, base, "title: Worker pool", "title: "+strings.Repeat("ä", 81))),
			"katalog.yaml:2: title: must be at most 80 characters"},

		// Instructions and starter files
		{"missing instruction file", repo("katalog.yaml", edit(t, base, "    file: README.md\n", "    file: README.md\n  teacher:\n    file: TEACHER.md\n")),
			"katalog.yaml:15: instructions.teacher.file: file not found: TEACHER.md"},
		{"path with ..", repo("katalog.yaml", edit(t, base, "file: README.md", "file: ../secrets.md")),
			"katalog.yaml:13: instructions.learner.file: must stay inside the repository (no . or .. elements)"},
		{"absolute path", repo("katalog.yaml", edit(t, base, "file: README.md", "file: /etc/passwd")),
			"katalog.yaml:13: instructions.learner.file: must be a relative path with / as separator"},
		{"manifest as instructions", repo("katalog.yaml", edit(t, base, "file: README.md", "file: katalog.yaml")),
			"katalog.yaml:13: instructions.learner.file: must not be the manifest itself"},
		{"both text and file", repo("katalog.yaml", edit(t, base, "    file: README.md\n", "    file: README.md\n    text: Implement Run.\n")),
			"katalog.yaml:12: instructions.learner: must have exactly one of file or text"},
		{"neither text nor file", repo("katalog.yaml", edit(t, base, "  learner:\n    file: README.md\n", "  learner: {}\n")),
			"katalog.yaml:12: instructions.learner: must have exactly one of file or text"},
		{"inline text", repo("katalog.yaml", edit(t, base, "file: README.md", "text: Implement Run.")), ""},
		{"file over 256 KiB", repo("katalog.yaml", base, "README.md", strings.Repeat("a", 256<<10+1)),
			"katalog.yaml:13: instructions.learner.file: file is larger than 256 KiB: README.md"},
		{"file not utf-8", repo("katalog.yaml", base, "README.md", "caf\xe9\n"),
			"katalog.yaml:13: instructions.learner.file: file is not UTF-8 text: README.md"},

		// Objectives and checks
		{"objective without checks", repo("katalog.yaml", threeObjectives),
			"katalog.yaml:24: objectives[2].checks: must have at least 1 item"},
		{"duplicate objective id", repo("katalog.yaml", edit(t, threeObjectives, "id: cancel", "id: all-results")),
			"katalog.yaml:22: objectives[2].id: duplicate objective id \"all-results\" (also objectives[0].id)\nkatalog.yaml:24: objectives[2].checks: must have at least 1 item"},
		{"bad objective id", repo("katalog.yaml", edit(t, base, "id: all-results", "id: All_Results")),
			"katalog.yaml:15: objectives[0].id: must be a slug (lowercase letters, digits and single hyphens)"},

		// Suggested persona
		{"community persona", repo("katalog.yaml", base+"suggestedPersona: alice/strict-reviewer\n"), ""},
		{"malformed persona", repo("katalog.yaml", base+"suggestedPersona: Socratic Questioner\n"),
			"katalog.yaml:19: suggestedPersona: must be a persona slug, optionally prefixed by an owner handle and / (alice/strict-reviewer)"},

		// Authors
		{"author email with display name", repo("katalog.yaml", edit(t, base, "  - name: Alice Example\n", "  - name: Alice Example\n    email: Alice <alice@example.com>\n")),
			"katalog.yaml:6: authors[0].email: must be a bare email address such as alice@example.com"},
		{"author url not http", repo("katalog.yaml", edit(t, base, "  - name: Alice Example\n", "  - name: Alice Example\n    url: ftp://example.com\n")),
			"katalog.yaml:6: authors[0].url: must be an absolute http or https URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := Load(tt.fsys)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("unexpected errors:\n%v", err)
				}
				if m == nil || m.Title != "Worker pool" {
					t.Fatalf("manifest: %+v", m)
				}
				return
			}
			if m != nil || err == nil {
				t.Fatalf("want errors, got manifest %+v", m)
			}
			if _, ok := errors.AsType[Errors](err); !ok {
				t.Fatalf("error type %T", err)
			}
			if got := err.Error(); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestLoadResult(t *testing.T) {
	m, err := Load(repo("katalog.yaml", base))
	if err != nil {
		t.Fatal(err)
	}
	if m.File != "katalog.yaml" || m.Instructions.Learner.Content != readme {
		t.Fatalf("File %q, learner content %q", m.File, m.Instructions.Learner.Content)
	}
}

func TestYAMLAndJSONEqual(t *testing.T) {
	y, err := Load(repo("katalog.yaml", base))
	if err != nil {
		t.Fatal(err)
	}
	j, err := Load(repo("katalog.json", baseJSON))
	if err != nil {
		t.Fatal(err)
	}
	y.File, j.File = "", ""
	if !reflect.DeepEqual(y, j) {
		t.Fatalf("yaml %+v\njson %+v", y, j)
	}
}

func TestReorderedObjectives(t *testing.T) {
	a := base + "  - id: cancel\n    title: Clean cancellation\n    checks: [Run stops.]\n"
	b := edit(t, base, `  - id: all-results`, "  - id: cancel\n    title: Clean cancellation\n    checks: [Run stops.]\n  - id: all-results")
	ids := func(src string) map[string]bool {
		m, err := Load(repo("katalog.yaml", src))
		if err != nil {
			t.Fatal(err)
		}
		set := map[string]bool{}
		for _, o := range m.Objectives {
			set[o.ID] = true
		}
		return set
	}
	if got, want := ids(b), ids(a); !reflect.DeepEqual(got, want) || len(got) != 2 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSymlinkedInstructionFile(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(t.TempDir(), "secret.md")
	for name, data := range map[string]string{"katalog.yaml": base, secret: "secret\n"} {
		if !filepath.IsAbs(name) {
			name = filepath.Join(dir, name)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(secret, filepath.Join(dir, "README.md")); err != nil {
		t.Fatal(err)
	}
	_, err := Load(os.DirFS(dir))
	want := "katalog.yaml:13: instructions.learner.file: must not be a symbolic link: README.md"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %s", err, want)
	}
}
