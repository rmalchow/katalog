package provider

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

// minDegenerateRun is the length from which a trailing run of closing brackets, backticks and quotes
// counts as degenerate: a model that lost track of its JSON and repeats "}" until the output limit
// (kata-check-quality-gate design.md Decision 3). Valid JSON of our schemas never closes more than a
// handful of levels at its end.
const minDegenerateRun = 24

// A trailing repetition of one unit of 1 to maxRepeatUnit bytes, at least minRepeatCount times and
// minRepeatSpan bytes long, is degenerate too: a model looping on a token or a short phrase
// (ai-degenerate-stop design.md Decision 1).
const (
	maxRepeatUnit  = 32
	minRepeatCount = 16
	minRepeatSpan  = 256
)

// degenerateAt returns where a trailing degenerate run of raw starts, or -1 when there is none.
func degenerateAt(raw string) int {
	at := bracketRunAt(raw)
	if r := repeatAt(raw); r >= 0 && (at < 0 || r < at) {
		at = r
	}
	return at
}

// bracketRunAt returns where a trailing run of at least minDegenerateRun closing brackets, backticks
// and quotes (space between them allowed) starts, or -1.
func bracketRunAt(raw string) int {
	i := len(raw)
	brackets := 0
	for i > 0 {
		c := raw[i-1]
		if !strings.ContainsRune("}]`\" \t\r\n", rune(c)) {
			break
		}
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			brackets++
		}
		i--
	}
	if brackets < minDegenerateRun {
		return -1
	}
	return i
}

// repeatAt returns where the longest trailing repetition of one short unit starts, or -1 when none
// is long enough.
func repeatAt(raw string) int {
	best := -1
	for p := 1; p <= maxRepeatUnit && 2*p <= len(raw); p++ {
		unit := raw[len(raw)-p:]
		i := len(raw) - p
		for i >= p && raw[i-p:i] == unit {
			i -= p
		}
		if span := len(raw) - i; span/p >= minRepeatCount && span >= minRepeatSpan && (best < 0 || i < best) {
			best = i
		}
	}
	return best
}

// TrimDegenerate cuts a trailing degenerate run from an answer and says how much it cut, so that the
// answer kept for admins does not hold thousands of "}"; other answers are returned unchanged.
func TrimDegenerate(raw string) string {
	if i := degenerateAt(raw); i >= 0 {
		return raw[:i] + fmt.Sprintf("\n[%d bytes of repeated text removed]", len(raw)-i)
	}
	return raw
}

// evaluate is what the chain does with every answer: salvage it when it is not JSON and the request
// can, normalise it when the request can, validate it, and name a cut-off or degenerate answer first
// among the violations. It returns the answer to use (salvaged and normalised, or not), the
// violations, and whether an invalid answer ended in a degenerate run.
func evaluate(rs *jsonschema.Resolved, req Request, resp Response, validate func([]byte) []string) (json.RawMessage, []string, bool) {
	raw := resp.Raw
	if req.Salvage != nil && len(raw) > 0 && !json.Valid(raw) {
		if s := req.Salvage(raw); s != nil {
			raw = s
		}
	}
	if req.Normalize != nil && len(raw) > 0 && json.Valid(raw) {
		if n := req.Normalize(raw); n != nil {
			raw = n
		}
	}
	viol := check(rs, raw, validate)
	if len(viol) == 0 {
		return raw, nil, false
	}
	degenerate := degenerateAt(string(resp.Raw)) >= 0
	switch {
	case degenerate && resp.Truncated:
		viol = append([]string{fmt.Sprintf("the answer degenerated into a long run of repeated text and was cut off at "+
			"the output limit of %d tokens", req.MaxOutputTokens)}, viol...)
	case degenerate:
		viol = append([]string{"the answer degenerated into a long run of repeated text instead of finishing its JSON"},
			viol...)
	case resp.Truncated:
		viol = append([]string{fmt.Sprintf("the answer was cut off at the output limit of %d tokens before it was "+
			"complete", req.MaxOutputTokens)}, viol...)
	}
	return raw, viol, degenerate
}
