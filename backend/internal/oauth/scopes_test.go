package oauth

import (
	"slices"
	"testing"
)

func TestParseScopes(t *testing.T) {
	t.Parallel()
	for in, want := range map[string][]string{
		"":                            {"katalog"},
		"openid profile":              {"katalog"},
		"git:write katalog git:write": {"katalog", "git:write"},
		"git:read  katalog":           {"katalog", "git:read"},
	} {
		if got := parseScopes(in); !slices.Equal(got, want) {
			t.Errorf("parseScopes(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestValidScopes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in []string
		ok bool
	}{
		{[]string{"katalog", "git:read"}, true},
		{nil, false},
		{[]string{"admin"}, false},
	} {
		if err := validScopes(tc.in); (err == nil) != tc.ok {
			t.Errorf("validScopes(%v) = %v", tc.in, err)
		}
	}
}

func TestHasScope(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		have []string
		ask  string
		want bool
	}{
		{[]string{"git:write"}, "git:read", true},
		{[]string{"git:read"}, "git:write", false},
		{[]string{"git:write"}, "katalog", false},
		{[]string{"katalog"}, "katalog", true},
	} {
		if got := HasScope(tc.have, tc.ask); got != tc.want {
			t.Errorf("HasScope(%v,%q) = %v", tc.have, tc.ask, got)
		}
	}
	for _, s := range knownScopes {
		if scopeDescription(s) == s {
			t.Errorf("no description for %s", s)
		}
	}
}
