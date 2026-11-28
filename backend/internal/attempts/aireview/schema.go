package aireview

import "encoding/json"

// Schema returns the per-request JSON Schema of the answer (design Decision 9): the objective ids
// are an enum of the version's ids; every property is required and optional ones are nullable; no
// length or count keywords (those are checked by Validate).
func Schema(objectives []Objective) json.RawMessage {
	ids := make([]string, len(objectives))
	for i, o := range objectives {
		ids[i] = o.ID
	}
	str := map[string]any{"type": "string"}
	// anyOf, not a type array: Anthropic structured outputs reject enums under type arrays, keep one form.
	nullStr := map[string]any{"anyOf": []any{map[string]any{"type": "string"}, map[string]any{"type": "null"}}}
	obj := func(required []string, props map[string]any) map[string]any {
		return map[string]any{"type": "object", "additionalProperties": false, "required": required, "properties": props}
	}
	arr := func(items any) map[string]any { return map[string]any{"type": "array", "items": items} }
	enum := func(vals ...string) map[string]any { return map[string]any{"type": "string", "enum": vals} }
	idEnum := map[string]any{"type": "string", "enum": ids}

	evidence := obj([]string{"path", "lines"}, map[string]any{"path": str, "lines": str})
	check := obj([]string{"index", "satisfied", "reasoning", "evidence"}, map[string]any{
		"index": map[string]any{"type": "integer"}, "satisfied": map[string]any{"type": "boolean"},
		"reasoning": str, "evidence": arr(evidence)})
	objective := obj([]string{"id", "checks", "comment"}, map[string]any{
		"id": idEnum, "comment": str, "checks": arr(check)})
	rec := obj([]string{"objective", "priority", "hint", "path", "lines"}, map[string]any{
		"objective": idEnum, "priority": enum("high", "medium", "low"), "hint": str, "path": nullStr, "lines": nullStr})
	flag := obj([]string{"kind", "path", "lines", "note"}, map[string]any{
		"kind": enum(FlagInjection, FlagCannotJudge), "path": nullStr, "lines": nullStr, "note": str})
	root := obj([]string{"objectives", "summary", "recommendations", "confidence", "flags"}, map[string]any{
		"objectives": arr(objective), "summary": str, "recommendations": arr(rec),
		"confidence": enum("low", "medium", "high"), "flags": arr(flag)})
	b, err := json.Marshal(root)
	if err != nil {
		panic(err) // static shape: cannot fail
	}
	return b
}
