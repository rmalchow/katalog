package oauth

import (
	"fmt"
	"slices"
	"strings"
)

const (
	ScopeKatalog  = "katalog"
	ScopeGitRead  = "git:read"
	ScopeGitWrite = "git:write"
)

// knownScopes is the canonical order.
var knownScopes = []string{ScopeKatalog, ScopeGitRead, ScopeGitWrite}

// parseScopes splits a space-separated scope string, silently dropping unknown and duplicate
// scopes; the result is in canonical order and never empty (default katalog).
func parseScopes(s string) []string {
	asked := strings.Fields(s)
	var out []string
	for _, k := range knownScopes {
		if slices.Contains(asked, k) {
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		return []string{ScopeKatalog}
	}
	return out
}

// validScopes rejects an empty list or an unknown scope (used for PATs).
func validScopes(scopes []string) error {
	if len(scopes) == 0 {
		return fmt.Errorf("at least one scope is required")
	}
	for _, s := range scopes {
		if !slices.Contains(knownScopes, s) {
			return fmt.Errorf("unknown scope %q", s)
		}
	}
	return nil
}

// HasScope reports whether scopes allow s; git:write implies git:read.
func HasScope(scopes []string, s string) bool {
	if slices.Contains(scopes, s) {
		return true
	}
	return s == ScopeGitRead && slices.Contains(scopes, ScopeGitWrite)
}

// scopeDescription is the sentence shown on the consent page.
func scopeDescription(s string) string {
	switch s {
	case ScopeKatalog:
		return "Use Katalog on your behalf: browse and manage katas and your profile (not account security settings)."
	case ScopeGitRead:
		return "Clone and fetch the repositories you can read."
	case ScopeGitWrite:
		return "Push to the repositories you can write to (includes reading them)."
	}
	return s
}
