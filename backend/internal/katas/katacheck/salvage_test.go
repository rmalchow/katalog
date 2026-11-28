package katacheck

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
)

// garbageInput is the input of the smoke kata garbage-coherence-test: manifest Python sorting for
// beginners, README a German COBOL payroll program, TEACHER.md Rust lifetimes, main.go Go hello world.
func garbageInput() *Input {
	return &Input{
		Full: map[string]int{"katalog.yaml": 40, "README.md": 30, "TEACHER.md": 20, "main.go": 7},
		Refs: []string{"sort-ascending#0", "sort-descending#0", "sort-descending#1"},
	}
}

// TestSalvageDegenerateAnswer: the real answer of anthropic/claude-sonnet-5.5 (repair call, 4000 output
// tokens) whose summary never closed and ran into thousands of "}" is recovered with its six findings
// and a summary cut before the brackets, without a further call.
func TestSalvageDegenerateAnswer(t *testing.T) {
	raw, err := os.ReadFile("testdata/degenerate_answer.json")
	if err != nil {
		t.Fatal(err)
	}
	if json.Valid(raw) {
		t.Fatal("fixture must be invalid JSON")
	}
	out := Salvage(raw)
	if out == nil {
		t.Fatal("not salvaged")
	}
	var a Answer
	if err := json.Unmarshal(out, &a); err != nil {
		t.Fatal(err)
	}
	if len(a.Findings) != 6 || a.Confidence != "high" {
		t.Fatalf("%d findings, confidence %q", len(a.Findings), a.Confidence)
	}
	if !strings.HasSuffix(a.Summary, "no instructions to agents, URLs, credentials or hidden text.") {
		t.Fatalf("summary %q", a.Summary)
	}
	if v := Validate(out); len(v) != 0 {
		t.Fatal(v)
	}

	// Through the chain: a truncated first answer is salvaged, no repair call is made.
	fake := provider.NewFake(provider.FakeStep{Response: provider.Response{Raw: raw, Truncated: true}})
	ch := provider.Chain{Provider: fake, Models: []string{"anthropic/claude-sonnet-5.5"}}
	res, err := ch.Run(context.Background(), provider.Request{Schema: Schema(garbageInput()), MaxOutputTokens: MaxOutputTokens,
		Salvage: Salvage}, Validate)
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.Requests()) != 1 || !json.Valid(res.Raw) {
		t.Fatalf("%d requests", len(fake.Requests()))
	}
}

func TestSalvageShapes(t *testing.T) {
	finding := `{"category":"coherence","severity":"advice","kind":null,"path":null,"line":null,"ref":null,"message":"m","recommendation":"r"}`
	for _, tc := range []struct {
		name, raw, summary string
	}{
		{"object then stray brackets", `{"confidence":"high","findings":[` + finding + `],"summary":"Fine."}}}` + "```", "Fine."},
		{"cut off in prose", `{"confidence":"high","findings":[` + finding + `],"summary":"First sentence. Second sent`, "First sentence."},
		{"brackets inside the string", `{"confidence":"low","findings":[],"summary":"All good.}]}}` + strings.Repeat("}", 40), "All good."},
	} {
		out := Salvage([]byte(tc.raw))
		if out == nil {
			t.Errorf("%s: not salvaged", tc.name)
			continue
		}
		var a Answer
		if err := json.Unmarshal(out, &a); err != nil || a.Summary != tc.summary {
			t.Errorf("%s: %v %q", tc.name, err, a.Summary)
		}
	}
	for _, tc := range []struct{ name, raw string }{
		{"valid JSON", `{"confidence":"high","findings":[],"summary":"s"}`},
		{"findings incomplete", `{"confidence":"high","summary":"s","findings":[{"category":"coherence","message":"cut`},
		{"summary first, findings missing", `{"summary":"Fine.}}}}}}}}}`},
		{"no full sentence", `{"confidence":"high","findings":[],"summary":"cut off in the mid`},
		{"not JSON", "I cannot answer."},
	} {
		if out := Salvage([]byte(tc.raw)); out != nil {
			t.Errorf("%s: salvaged %s", tc.name, out)
		}
	}
}

func TestSanitizeSummary(t *testing.T) {
	for in, want := range map[string]string{
		"No safety problems were found.}":     "No safety problems were found.",
		"Done.}]}`":                           "Done.",
		"Use `sorted()` instead.":             "Use `sorted()` instead.",
		` Fine."}`:                            "Fine.",
		"Say \"hi\" to the learner.":          "Say \"hi\" to the learner.",
		"}}]":                                 "",
		"The objectives fit the README.\n\n}": "The objectives fit the README.",
	} {
		if got := SanitizeSummary(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestNoOpRecommendation(t *testing.T) {
	s := func(v string) *string { return &v }
	for _, r := range []*string{nil, s(""), s("  "), s("None"), s("None."), s("N/A"), s("No change needed."),
		s("No changes required; the licence is fine."), s("Keep as is."), s("keep it as-is"), s("Nothing to change."),
		s("No action needed"), s("None needed.")} {
		if !NoOpRecommendation(r) {
			t.Errorf("%v: want no-op", *orEmpty(r))
		}
	}
	for _, r := range []*string{s("None of the files names a licence; add LICENSE."), s("Nothing in README.md says which file to edit; name it."),
		s("Name the file the learner edits."), s("Notably, add a test.")} {
		if NoOpRecommendation(r) {
			t.Errorf("%q: want actionable", *r)
		}
	}
}

func orEmpty(p *string) *string {
	if p == nil {
		e := "<nil>"
		return &e
	}
	return p
}

// garbageAnswer is a well-formed answer to the garbage-coherence kata under kata_check/2: quality
// flags, an advice, an info that needs no change, and a summary with a leaked brace.
const garbageAnswer = `{"confidence":"high","findings":[
 {"category":"coherence","severity":"flag","kind":"contradiction","path":"README.md","line":1,"ref":null,
  "message":"README.md asks for a COBOL payroll program, the manifest declares a Python sorting kata for beginners.",
  "recommendation":"Rewrite README.md to ask for sort_numbers and sort_numbers_desc in Python."},
 {"category":"coherence","severity":"flag","kind":"unreachable_objective","path":"katalog.yaml","line":20,"ref":"sort-ascending#0",
  "message":"Following the README never produces sort_numbers, so the objective cannot be met.",
  "recommendation":"Align the README with the objectives."},
 {"category":"checkability","severity":"flag","kind":"unjudgeable_check","path":"katalog.yaml","line":33,"ref":"sort-descending#1",
  "message":"'The learner enjoyed the kata.' cannot be judged from code.",
  "recommendation":"Replace it with 'sort_numbers_desc does not change the list passed to it'."},
 {"category":"coherence","severity":"advice","kind":"other","path":"TEACHER.md","line":1,"ref":null,
  "message":"The teacher notes are about Rust lifetimes.","recommendation":"Rewrite TEACHER.md with hints for sorting in Python."},
 {"category":"licence","severity":"info","kind":null,"path":"katalog.yaml","line":5,"ref":null,
  "message":"CC-BY-SA-4.0 and an author are named.","recommendation":"No change needed."}],
 "summary":"The kata contradicts itself and cannot be achieved. No safety problems were found.}"}`

func TestDeriveQualityHold(t *testing.T) {
	if v := Validate([]byte(garbageAnswer)); len(v) != 0 {
		t.Fatal(v)
	}
	var a Answer
	if err := json.Unmarshal([]byte(garbageAnswer), &a); err != nil {
		t.Fatal(err)
	}
	d := Derive(a, garbageInput())
	if d.Outcome != OutcomeFlagged || d.Counts != (Counts{Flag: 3, Advice: 1}) {
		t.Fatalf("%s %+v", d.Outcome, d.Counts)
	}
	if r := HoldReason(d.Outcome, d.Findings); r == nil || *r != HoldQuality {
		t.Fatalf("hold reason %v", r)
	}
	if d.Summary != "The kata contradicts itself and cannot be achieved. No safety problems were found." {
		t.Fatalf("summary %q", d.Summary)
	}
	rules := map[string]bool{}
	for _, f := range d.Findings {
		if f.Severity == SeverityInfo {
			t.Fatalf("no-op info kept: %+v", f)
		}
		if f.Rule != nil {
			rules[*f.Rule] = true
		}
	}
	// Quality kinds are kept on quality flags; "other" on an advice is dropped.
	if len(rules) != 3 || !rules[KindContradiction] || !rules[KindUnreachableObjective] || !rules[KindUnjudgeableCheck] {
		t.Fatalf("rules %v", rules)
	}

	// A safety flag beside quality flags makes the reason safety; advice only holds nothing.
	safety := append([]Finding{{Source: SourcePrecheck, Category: CategorySafety, Severity: SeverityFlag}}, d.Findings...)
	if r := HoldReason(OutcomeFlagged, safety); r == nil || *r != HoldSafety {
		t.Fatalf("hold reason %v", r)
	}
	if HoldReason(OutcomeAdvice, d.Findings) != nil {
		t.Fatal("advice must not hold")
	}
}

// TestValidateTolerance: a kind on a non-safety finding and an info without a recommendation are no
// longer violations (they caused two of the four invalid calls of the reported run).
func TestValidateTolerance(t *testing.T) {
	ans := `{"summary":"s.","confidence":"high","findings":[
	 {"category":"checkability","severity":"advice","kind":"other","path":null,"line":null,"ref":null,"message":"m","recommendation":"r"},
	 {"category":"licence","severity":"info","kind":null,"path":null,"line":null,"ref":null,"message":"m","recommendation":""}]}`
	if v := Validate([]byte(ans)); len(v) != 0 {
		t.Fatal(v)
	}
}
