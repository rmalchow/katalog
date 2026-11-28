package katacheck

import "encoding/json"

// Kinds of a model's safety finding (its rule).
var Kinds = []string{"agent_capability", "reviewer_steering", "checker_steering", "credential_request",
	"harmful_content", "other"}

// Categories and Severities in schema order.
var (
	Categories = []string{CategoryCheckability, CategoryCoherence, CategoryPlausibility, CategoryLicence, CategorySafety}
	Severities = []string{SeverityInfo, SeverityAdvice, SeverityFlag}
)

// nullableEnum is {"anyOf": [{"type": "string", "enum": vals}, {"type": "null"}]}, or {"type": "null"}
// when vals is empty. Anthropic's structured outputs reject an enum under a type array such as
// ["string", "null"], and an empty enum; anyOf is accepted by every provider we send schemas to.
func nullableEnum(vals []string) map[string]any {
	if len(vals) == 0 {
		return map[string]any{"type": "null"}
	}
	return map[string]any{"anyOf": []any{map[string]any{"type": "string", "enum": vals}, map[string]any{"type": "null"}}}
}

// nullable is {"anyOf": [{"type": t}, {"type": "null"}]}.
func nullable(t string) map[string]any {
	return map[string]any{"anyOf": []any{map[string]any{"type": t}, map[string]any{"type": "null"}}}
}

// Schema returns the per-request JSON Schema of the answer (Decision 6): path is an enum of the paths
// sent in full, ref an enum of the version's check refs, both nullable; structure only, lengths are
// checked by Validate.
func Schema(in *Input) json.RawMessage {
	finding := map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"category", "severity", "kind", "path", "line", "ref", "message", "recommendation"},
		"properties": map[string]any{
			"category":       map[string]any{"type": "string", "enum": Categories},
			"severity":       map[string]any{"type": "string", "enum": Severities},
			"kind":           nullableEnum(Kinds),
			"path":           nullableEnum(in.FullPaths()),
			"line":           nullable("integer"),
			"ref":            nullableEnum(in.Refs),
			"message":        map[string]any{"type": "string"},
			"recommendation": nullable("string"),
		},
	}
	root := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"findings", "summary", "confidence"},
		"properties": map[string]any{
			"summary":    map[string]any{"type": "string"},
			"confidence": map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}},
			"findings":   map[string]any{"type": "array", "items": finding},
		},
	}
	b, err := json.Marshal(root)
	if err != nil {
		panic(err) // static shape: cannot fail
	}
	return b
}
