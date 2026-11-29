// Package tidy holds the text normalisations that answer kinds apply to a model's answer before they
// validate it (ai-answer-tolerance design.md Decision 1): a text that is too long is shortened, a
// fenced code block that is too long is cut. What the server can make usable never costs a repair
// call.
package tidy

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Ellipsis marks text the server shortened.
const Ellipsis = "…"

// Shorten returns s trimmed of surrounding space, at most max characters long. A longer text is cut
// after its last full sentence within the limit, else after its last word, and ends in an ellipsis
// when it was cut inside a sentence.
func Shorten(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)[:max-utf8.RuneCountInString(Ellipsis)+1]
	cut := string(r)
	if i := lastSentenceEnd(cut); i >= len(cut)/2 {
		return strings.TrimSpace(cut[:i])
	}
	if i := strings.LastIndexFunc(cut, unicode.IsSpace); i >= len(cut)/2 {
		cut = cut[:i]
	} else {
		cut = string(r[:len(r)-1])
	}
	return strings.TrimRightFunc(cut, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsPunct(c) }) + Ellipsis
}

// lastSentenceEnd returns the index just after the last ".", "!" or "?" followed by space or the end
// of s, or -1.
func lastSentenceEnd(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] != '.' && s[i] != '!' && s[i] != '?' {
			continue
		}
		if i == len(s)-1 || s[i+1] == ' ' || s[i+1] == '\n' {
			return i + 1
		}
	}
	return -1
}

// fenceOpen reports whether line opens (or closes) a fenced code block: ``` or ~~~ indented at most
// 3 spaces; it returns the marker.
func fenceOpen(line string) (string, bool) {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 {
		return "", false
	}
	if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
		return t[:3], true
	}
	return "", false
}

// fenceClose reports whether line closes a block opened with marker.
func fenceClose(line, marker string) bool {
	t := strings.TrimLeft(line, " ")
	return len(line)-len(t) <= 3 && strings.HasPrefix(t, marker) && strings.TrimSpace(strings.TrimLeft(t, marker[:1])) == ""
}

// LongestFence returns the number of content lines of the longest fenced code block in s; an
// unclosed block runs to the end.
func LongestFence(s string) int {
	longest, n := 0, -1
	marker := ""
	for _, line := range strings.Split(s, "\n") {
		if n < 0 {
			if m, ok := fenceOpen(line); ok {
				marker, n = m, 0
			}
			continue
		}
		if fenceClose(line, marker) {
			longest, n = max(longest, n), -1
			continue
		}
		n++
	}
	return max(longest, n)
}

// CutFences cuts every fenced code block of s longer than maxLines to its first maxLines lines and an
// ellipsis line, and closes a block left open. Text outside blocks is unchanged.
func CutFences(s string, maxLines int) string {
	if LongestFence(s) <= maxLines {
		return s
	}
	var out []string
	n, marker := -1, ""
	for _, line := range strings.Split(s, "\n") {
		if n < 0 {
			if m, ok := fenceOpen(line); ok {
				marker, n = m, 0
			}
			out = append(out, line)
			continue
		}
		if fenceClose(line, marker) {
			out = append(out, line)
			n = -1
			continue
		}
		n++
		switch {
		case n <= maxLines:
			out = append(out, line)
		case n == maxLines+1:
			out = append(out, Ellipsis)
		}
	}
	if n >= 0 {
		out = append(out, marker)
	}
	return strings.Join(out, "\n")
}

// trailingJunk matches structural characters and line-break tags at the end of a prose field: what a
// model sometimes leaks from its JSON envelope into the last string ("…should pass.}]}]}</br>{").
var trailingJunk = regexp.MustCompile(`(?:\s*(?:[\[\]{}]|</?br\s*/?>))+\s*$`)

// StripTrailingJunk removes brackets, braces and <br> tags trailing a prose text. Prose never ends in
// them; code ends inside a fence or backticks, which stay.
func StripTrailingJunk(s string) string {
	return strings.TrimSpace(trailingJunk.ReplaceAllString(s, ""))
}

// Text is Shorten after CutFences and StripTrailingJunk: the usual treatment of a prose field of an answer.
func Text(s string, maxChars, maxFenceLines int) string {
	return Shorten(CutFences(StripTrailingJunk(strings.TrimSpace(s)), maxFenceLines), maxChars)
}
