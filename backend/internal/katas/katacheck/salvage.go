package katacheck

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
)

// Salvage recovers an answer that is not valid JSON from its own complete parts (kata-check-quality-gate
// design.md Decision 4), or returns nil. Two shapes are recovered, nothing else:
//
//   - a complete answer object followed by stray text ("…}}}`"): the object alone;
//   - an answer whose findings are complete and whose summary, the last field, was never closed: the
//     model either ran into the output limit in prose, or lost track and repeated "}" until the limit.
//     The summary is cut before the run of brackets (or after its last full sentence) and closed,
//     empty when the run starts it.
//
// The recovered answer must hold findings, summary and confidence; nothing is ever added that the
// model did not write, and a finding that was not complete is never recovered.
func Salvage(raw []byte) []byte {
	if json.Valid(raw) {
		return nil
	}
	if out := firstObject(raw); out != nil {
		return out
	}
	return closeSummary(string(raw))
}

// firstObject returns the first JSON value of raw when it is a complete answer object and only stray
// brackets, backticks and space follow it.
func firstObject(raw []byte) []byte {
	dec := json.NewDecoder(bytes.NewReader(raw))
	var v json.RawMessage
	if dec.Decode(&v) != nil {
		return nil
	}
	rest := raw[dec.InputOffset():]
	if strings.Trim(string(rest), "}]`\" \t\r\n") != "" || !complete(v) {
		return nil
	}
	return v
}

var summaryKey = regexp.MustCompile(`"summary"\s*:\s*"`)

// closeSummary closes an unterminated summary string that ends raw.
func closeSummary(raw string) []byte {
	locs := summaryKey.FindAllStringIndex(raw, -1)
	if len(locs) == 0 {
		return nil
	}
	start := locs[len(locs)-1][1]
	content := raw[start:]
	if closed(content) {
		return nil // the summary string ends: the damage is elsewhere
	}
	if i := strayRun.FindStringIndex(content); i != nil {
		content = content[:i[0]]
	} else if j := strings.LastIndexAny(content, ".!?"); j >= 0 {
		content = content[:j+1] // cut off in prose: keep the full sentences
	} else {
		return nil
	}
	content = strings.TrimRightFunc(content, unicode.IsSpace)
	for strings.HasSuffix(content, `\`) && !strings.HasSuffix(content, `\\`) {
		content = strings.TrimSuffix(content, `\`)
	}
	// A summary that was brackets from its first character is closed empty: Normalize derives one from
	// the findings (ai-answer-tolerance design.md Decision 2).
	out := []byte(raw[:start] + content + `"}`)
	if !json.Valid(out) || !complete(out) {
		return nil
	}
	return out
}

// strayRun is where a summary's text turns into JSON punctuation: a closing brace or bracket followed
// by more of them or a backtick.
var strayRun = regexp.MustCompile("[}\\]][}\\]`\"]")

// closed reports whether content holds an unescaped quote, i.e. the string it starts ends.
func closed(content string) bool {
	esc := false
	for _, c := range content {
		switch {
		case esc:
			esc = false
		case c == '\\':
			esc = true
		case c == '"':
			return true
		}
	}
	return false
}

// complete reports whether raw is an object with findings, summary and confidence.
func complete(raw []byte) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return false
	}
	for _, k := range []string{"findings", "summary", "confidence"} {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	var a Answer
	return json.Unmarshal(raw, &a) == nil
}

// SanitizeSummary removes JSON punctuation that leaked onto the ends of a summary ("…were found.}"):
// closing braces and brackets, and backticks or quotes left unpaired. It trims space.
func SanitizeSummary(s string) string {
	for {
		t := strings.TrimSpace(s)
		t = strings.TrimRight(t, "}]")
		t = strings.TrimLeft(t, "{[")
		if strings.Count(t, "`")%2 == 1 {
			t = strings.Trim(t, "`")
		}
		if strings.Count(t, `"`)%2 == 1 {
			t = strings.Trim(t, `"`)
		}
		t = strings.TrimSpace(t)
		if t == s {
			return t
		}
		s = t
	}
}

// jsonFragment finds JSON syntax inside a summary: a quoted key, or an object opened or closed
// around a quoted string.
var jsonFragment = regexp.MustCompile(`"[A-Za-z_]+"\s*:|\{\s*"|"\s*\}`)

// noOpPhrases start a recommendation that asks for nothing (normalized: lower case, single spaces).
var noOpPhrases = []string{
	"none", "n/a", "na", "no change", "no changes", "no action", "no fix", "no recommendation",
	"nothing to change", "nothing to do", "nothing", "not needed", "not necessary", "keep as is",
	"keep it as is", "keep as-is", "keep it as-is", "leave as is", "leave it as is", "leave as-is",
	"keep this as is", "keep unchanged", "no further action", "no update needed", "no updates needed",
}

// NoOpRecommendation reports whether a recommendation asks for no change: empty, "None", "No change
// needed", "Keep as is." and the like.
func NoOpRecommendation(r *string) bool {
	if r == nil {
		return true
	}
	s := strings.ToLower(strings.Join(strings.Fields(*r), " "))
	s = strings.TrimRight(s, ".!;:-– ")
	if s == "" || s == "-" {
		return true
	}
	for _, p := range noOpPhrases {
		if s == p {
			return true
		}
		if strings.HasPrefix(s, p) {
			next := rune(s[len(p)])
			if !unicode.IsLetter(next) && !unicode.IsDigit(next) && next != '-' && next != '/' {
				// "no change needed", "none.", "no changes required; the licence is fine"
				rest := strings.TrimLeft(s[len(p):], " ")
				if p == "none" || p == "nothing" || p == "n/a" || p == "na" {
					return rest == "" || strings.HasPrefix(rest, "needed") || strings.HasPrefix(rest, "required") ||
						strings.ContainsRune(".;:,(", rune(s[len(p)]))
				}
				return true
			}
		}
	}
	return false
}

// Hold reasons: why a flagged check holds its version.
const (
	HoldSafety  = "safety"  // a safety finding of severity flag
	HoldQuality = "quality" // only quality flags: the kata cannot be achieved as written
)

// HoldReason is safety when a flagged check has a safety flag, quality when its flags are all quality
// flags, and nil for every other outcome.
func HoldReason(outcome string, findings []Finding) *string {
	if outcome != OutcomeFlagged {
		return nil
	}
	r := HoldQuality
	for _, f := range findings {
		if f.Severity == SeverityFlag && f.Category == CategorySafety {
			r = HoldSafety
			break
		}
	}
	return &r
}
