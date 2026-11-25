package manifest

import (
	"os"
	"path/filepath"
	"testing"
)

const personaBase = `formatVersion: 1
title: Socratic questioner
summary: Answers questions with questions until you find the answer yourself.
instructions:
  file: PERSONA.md
`

const personaText = "# Socratic questioner\n\nAsk, do not tell.\n"

// dir writes the name/content pairs into a fresh directory and returns its path.
func dir(t *testing.T, pairs ...string) string {
	t.Helper()
	root := t.TempDir()
	for i := 0; i+1 < len(pairs); i += 2 {
		name := filepath.Join(root, pairs[i])
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(pairs[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// errText renders err for comparison; "" means success.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestLoadPersona(t *testing.T) {
	tests := []struct {
		name  string
		files []string
		want  string // rendered errors; "" means success
	}{
		{"file", []string{"persona.yaml", personaBase, "PERSONA.md", personaText}, ""},
		{"text", []string{"persona.yml", edit(t, personaBase, "file: PERSONA.md", "text: Ask, do not tell.")}, ""},
		{"json", []string{"persona.json", `{"formatVersion": 1, "title": "T", "summary": "S", "instructions": {"text": "x"}}`}, ""},
		{"both", []string{"persona.yaml", personaBase + "  text: Ask.\n", "PERSONA.md", personaText},
			"persona.yaml:4: instructions: must have exactly one of file or text"},
		{"neither", []string{"persona.yaml", edit(t, personaBase, "  file: PERSONA.md\n", "  {}\n")},
			"persona.yaml:4: instructions: must have exactly one of file or text"},
		{"missing file", []string{"persona.yaml", personaBase},
			"persona.yaml:5: instructions.file: file not found: PERSONA.md"},
		{"unknown field", []string{"persona.yaml", personaBase + "tone: friendly\n", "PERSONA.md", personaText},
			"persona.yaml:6: tone: unknown field"},
		{"kata manifest only", []string{"katalog.yaml", base},
			"no manifest: expected persona.yaml, persona.yml or persona.json at the repository root"},
		{"version 2", []string{"persona.yaml", edit(t, personaBase, "formatVersion: 1", "formatVersion: 2\ntone: x") + "  text: y\n"},
			"persona.yaml:1: formatVersion: unsupported format version 2 (supported: 1)"},
		{"missing title", []string{"persona.yaml", edit(t, personaBase, "title: Socratic questioner\n", ""), "PERSONA.md", personaText},
			"persona.yaml:1: title: required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := dir(t, tt.files...)
			p, err := LoadPersona(os.DirFS(root))
			if got := errText(err); got != tt.want {
				t.Fatalf("got  %q\nwant %q", got, tt.want)
			}
			if err != nil {
				if p != nil {
					t.Error("persona returned with errors")
				}
				return
			}
			if p.File != tt.files[0] || p.Instructions.Content == "" {
				t.Errorf("File %q, Content %q", p.File, p.Instructions.Content)
			}
		})
	}
}

func TestLoadPersonaContent(t *testing.T) {
	root := dir(t, "persona.yaml", personaBase, "PERSONA.md", personaText)
	p, err := LoadPersona(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Socratic questioner" || p.Instructions.Content != personaText {
		t.Errorf("got %+v", p)
	}
}
