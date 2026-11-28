// Package reviewfail words a failed platform review the same way in the CLI and the MCP server: the
// api's error message as the reason, without a retry sentence of its own, since both name how to
// request the review again (or why it cannot be) themselves. It has no dependencies: the CLI is
// distributed to learners without the api's packages.
package reviewfail

import (
	"strings"
	"unicode"
)

// retry starts a sentence that only says to try again ("Request it again.", "Try again later."),
// lower case.
var retry = []string{"request it again", "try again"}

// Reason is the reason of a failed platform review: message (the api's error.message) without its
// retry sentences, ending with a full stop; code in parentheses when nothing is left.
//
//	Reason("interrupted", "The review was interrupted (server restart). Request it again.")
//	  = "The review was interrupted (server restart)."
func Reason(code, message string) string {
	var kept []string
	for _, s := range sentences(message) {
		low := strings.ToLower(s)
		drop := false
		for _, r := range retry {
			drop = drop || strings.HasPrefix(low, r)
		}
		if !drop {
			kept = append(kept, s)
		}
	}
	out := strings.Join(kept, " ")
	if out == "" {
		if code == "" {
			return ""
		}
		return "(" + code + ")"
	}
	if !strings.ContainsRune(".!?", rune(out[len(out)-1])) {
		out += "."
	}
	return out
}

// Failed is "<subject> failed: <reason>", "<subject> failed (<code>)." without a message, or
// "<subject> failed." without either; subject is e.g. "The platform review" or "The platform review
// of submission/2".
func Failed(subject, code, message string) string {
	r := Reason(code, message)
	switch {
	case r == "":
		return subject + " failed."
	case strings.HasPrefix(r, "("):
		return subject + " failed " + r + "."
	}
	return subject + " failed: " + r
}

// sentences splits s after ".", "!" or "?" followed by white space, each trimmed, empty ones left out.
func sentences(s string) []string {
	var out []string
	rs := []rune(strings.Join(strings.Fields(s), " "))
	start := 0
	for i, r := range rs {
		if strings.ContainsRune(".!?", r) && (i+1 == len(rs) || unicode.IsSpace(rs[i+1])) {
			if t := strings.TrimSpace(string(rs[start : i+1])); t != "" {
				out = append(out, t)
			}
			start = i + 1
		}
	}
	if t := strings.TrimSpace(string(rs[start:])); t != "" {
		out = append(out, t)
	}
	return out
}
