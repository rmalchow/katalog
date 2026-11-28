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

// degenerateAt returns where a trailing degenerate run of raw starts, or -1 when there is none.
func degenerateAt(raw string) int {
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

// TrimDegenerate cuts a trailing degenerate run from an answer, so that the repair call does not show
// the model thousands of "}" to continue; other answers are returned unchanged.
func TrimDegenerate(raw string) string {
	if i := degenerateAt(raw); i >= 0 {
		return raw[:i]
	}
	return raw
}

// evaluate is what the chain does with every answer: salvage it when it is not JSON and the request
// can, validate it, and name a cut-off or degenerate answer first among the violations. It returns
// the answer to use (salvaged or not) and the violations.
func evaluate(rs *jsonschema.Resolved, req Request, resp Response, validate func([]byte) []string) (json.RawMessage, []string) {
	raw := resp.Raw
	if req.Salvage != nil && len(raw) > 0 && !json.Valid(raw) {
		if s := req.Salvage(raw); s != nil {
			raw = s
		}
	}
	viol := check(rs, raw, validate)
	if len(viol) == 0 {
		return raw, nil
	}
	switch {
	case resp.Truncated:
		viol = append([]string{fmt.Sprintf("the answer was cut off at the output limit of %d tokens before the JSON was "+
			"complete; answer completely and more briefly", req.MaxOutputTokens)}, viol...)
	case degenerateAt(string(resp.Raw)) >= 0:
		viol = append([]string{"the answer ended in a long run of closing brackets instead of closing its last " +
			"string; it is shown cut before that run"}, viol...)
	}
	return raw, viol
}

// CheckResponse validates a batch result as the chain validates every answer (evaluate): it returns
// the answer to use and the violations, or an *Error when the schema itself is invalid.
func CheckResponse(req Request, resp Response, validate func(raw []byte) []string) (json.RawMessage, []string, error) {
	rs, err := resolveSchema(req.Schema)
	if err != nil {
		return nil, nil, &Error{Kind: KindBadRequest, Message: "invalid answer schema: " + err.Error()}
	}
	raw, viol := evaluate(rs, req, resp, validate)
	return raw, viol, nil
}
