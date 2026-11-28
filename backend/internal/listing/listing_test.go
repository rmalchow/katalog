package listing

import (
	"strings"
	"testing"
)

func TestWordFilter(t *testing.T) {
	one := " AND (r.name ILIKE ? OR v.manifest->>'title' ILIKE ? OR v.manifest->>'summary' ILIKE ?)"
	for q, words := range map[string][]string{
		"pool":            {"pool"},
		"worker channels": {"worker", "channels"},
		"Pool":            {"Pool"}, // ILIKE: case does not matter
		"a & !b":          {"a", "b"},
		"!!":              nil,
		"":                nil,
	} {
		sql, args, err := WordFilter(q, "r.name")
		if err != nil || sql != strings.Repeat(one, len(words)) || len(args) != 3*len(words) {
			t.Errorf("%q: %q %v %v", q, sql, args, err)
			continue
		}
		for i, w := range words {
			if args[3*i] != "%"+w+"%" || args[3*i+2] != "%"+w+"%" {
				t.Errorf("%q: args %v", q, args)
			}
		}
	}
	if sql, args, err := WordFilter(strings.Repeat("w ", 33), "kr.name"); err != nil || len(args) != 96 || !strings.Contains(sql, "kr.name ILIKE") {
		t.Errorf("33 words: %d args, %v", len(args), err)
	}
	if _, _, err := WordFilter(strings.Repeat("a", 501), "r.name"); err == nil {
		t.Error("501 characters accepted")
	}
	if _, _, err := WordFilter(strings.Repeat("a", 500), "r.name"); err != nil {
		t.Errorf("500 characters: %v", err)
	}
}
