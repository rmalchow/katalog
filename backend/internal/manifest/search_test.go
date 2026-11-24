package manifest

import (
	"strings"
	"testing"
)

func TestSearchText(t *testing.T) {
	m := &Manifest{
		Title:      "Worker pool",
		Summary:    "Build a pool",
		Authors:    []Author{{Name: "Alice Authorname"}},
		License:    "LICENSEX-1.0",
		Languages:  []string{"go"},
		Topics:     []string{"concurrency", "channels"},
		Difficulty: Intermediate,
		Instructions: Instructions{
			Learner: Instruction{Content: "learner text"},
			Teacher: &Instruction{Content: "spoiler"},
		},
		Objectives:       []Objective{{ID: "obj-id-7", Title: "Fan out", Checks: []string{"check one"}}},
		SuggestedPersona: "persona-x",
	}
	s := m.SearchText()
	if !strings.HasPrefix(s, "Worker pool\n") {
		t.Fatalf("title not first: %q", s)
	}
	for _, want := range []string{"Build a pool", "Topics: concurrency, channels", "Difficulty: intermediate", "Fan out", "check one", "learner text"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %q", want, s)
		}
	}
	for _, bad := range []string{"spoiler", "Authorname", "LICENSEX", "persona-x", "obj-id-7", "Tools:"} {
		if strings.Contains(s, bad) {
			t.Errorf("unexpected %q in %q", bad, s)
		}
	}
}
