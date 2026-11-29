package tidy

import "testing"

func TestStripTrailingJunk(t *testing.T) {
	for in, want := range map[string]string{
		"Once both are in place, the review should pass.}]}]}":       "Once both are in place, the review should pass.",
		"Once both are in place, the review should pass.}]}]}</br>{": "Once both are in place, the review should pass.",
		"Fine.\n]}\n":                     "Fine.",
		"Use `map[string]Bin{}`":          "Use `map[string]Bin{}`",
		"See [the docs](https://go.dev).": "See [the docs](https://go.dev).",
		"```go\nfunc f() {}\n```":         "```go\nfunc f() {}\n```",
		"plain":                           "plain",
	} {
		if got := StripTrailingJunk(in); got != want {
			t.Errorf("StripTrailingJunk(%q) = %q, want %q", in, got, want)
		}
	}
}
