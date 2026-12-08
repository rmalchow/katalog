package identity

import (
	"errors"
	"regexp"
	"strings"
)

var handleRE = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// reserved are first path segments the web app and routing need for themselves.
var reserved = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`admin api mcp git auth oauth signin signup login logout register
		verify-email reset-password settings account me users user new explore search katas kata
		workspaces attempts dashboard docs help about legal imprint privacy terms status support
		security assets static www mail dex katalog root system livez readyz
		device install downloads relay vm workbench`) {
		m[w] = true
	}
	return m
}()

// NormalizeHandle lowercases and trims.
func NormalizeHandle(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ValidHandle checks an already normalized handle: 2-39 chars, hyphen-separated [a-z0-9], not reserved.
func ValidHandle(h string) error {
	switch {
	case len(h) < 2 || len(h) > 39:
		return errors.New("handle must be 2 to 39 characters")
	case !handleRE.MatchString(h):
		return errors.New("handle may contain lowercase letters, digits and single hyphens between them")
	case reserved[h]:
		return errors.New("handle is reserved")
	}
	return nil
}

// DeriveHandle returns the base handle from the first candidate that is non-empty after
// slugging (an email's local part is used). It does not check reserved words or uniqueness;
// the caller suffixes -2, -3, ... at insert time.
func DeriveHandle(candidates ...string) string {
	for _, c := range candidates {
		local, _, _ := strings.Cut(c, "@")
		h := strings.Trim(nonAlnum.ReplaceAllString(strings.ToLower(local), "-"), "-")
		if len(h) > 39 {
			h = strings.TrimRight(h[:39], "-")
		}
		if len(h) >= 2 {
			return h
		}
	}
	return "user"
}
