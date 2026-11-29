package search

import (
	"strings"
	"testing"
)

func TestAnyWordQuery(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"concurrency for someone coming from Python": "concurrency | for | someone | coming | from | Python",
		`"go" & rust! c:* a\b 'x' (y|z) <-> -no`:     "go | rust | c | a | b | x | y | z | no",
		"Grüße, 日本語 v2":                              "Grüße | 日本語 | v2",
		"!!":                                         "",
		"":                                           "",
	} {
		if got := anyWordQuery(in); got != want {
			t.Errorf("anyWordQuery(%q) = %q, want %q", in, got, want)
		}
	}

	got := anyWordQuery(strings.Repeat("word ", 40))
	if n := len(strings.Split(got, " | ")); n != 32 {
		t.Errorf("40 words gave %d terms, want 32", n)
	}
}
