package identity

import (
	"strings"
	"testing"
)

func TestValidHandle(t *testing.T) {
	t.Parallel()
	for h, ok := range map[string]bool{
		"ab": true, "alice": true, "go-channels": true, "a1": true, strings.Repeat("a", 39): true,
		"a": false, "": false, strings.Repeat("a", 40): false, "-ab": false, "ab-": false,
		"a--b": false, "Alice": false, "a_b": false, "a.b": false, "admin": false, "api": false, "katalog": false,
	} {
		if err := ValidHandle(h); (err == nil) != ok {
			t.Errorf("ValidHandle(%q) = %v, want ok=%v", h, err, ok)
		}
	}
	if NormalizeHandle("  Ruben ") != "ruben" {
		t.Error("NormalizeHandle")
	}
}

func TestDeriveHandle(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   []string
		want string
	}{
		{[]string{"Alice.Smith"}, "alice-smith"},
		{[]string{"", "admin@example.com"}, "admin"},
		{[]string{"", "", "Bob  Builder"}, "bob-builder"},
		{[]string{""}, "user"},
		{nil, "user"},
		{[]string{"x"}, "user"},
		{[]string{"x", "carol"}, "carol"},
		{[]string{strings.Repeat("a", 60)}, strings.Repeat("a", 39)},
		{[]string{strings.Repeat("a", 38) + "-bcd"}, strings.Repeat("a", 38)},
	} {
		if got := DeriveHandle(c.in...); got != c.want {
			t.Errorf("DeriveHandle(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
