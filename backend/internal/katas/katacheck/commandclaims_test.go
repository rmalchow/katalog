package katacheck

import (
	"strings"
	"testing"
)

// TestSystemJudgesCommandClaimsInGoodFaith: kata_check/5 summarises the reviewer's good-faith rule and
// keeps claims about running commands out of the unjudgeable_check flag (kata-check-command-claims
// Decision 1).
func TestSystemJudgesCommandClaimsInGoodFaith(t *testing.T) {
	if PromptVersion != "kata_check/5" {
		t.Errorf("prompt version %s", PromptVersion)
	}
	flat := strings.Join(strings.Fields(System), " ")
	for _, want := range []string{
		"it takes the learner's word on what only the learner can know: that a command ran and with which result.",
		`A statement or pasted output in a committed file counts as true, a cached test result ("(cached)") as a passing run;`,
		"judgeable under that good-faith rule and is never a flag, not even when no file for the output is named.",
		`Report it at most as "advice" when it names no file: recommend that the check name the committed file where the learner pastes the output, e.g. a quiz question whose answers arrive in answers/<quiz>.yaml`,
		"Only evidence that can never reach the reviewer (questionnaires, the chat, CI dashboards, links outside the repository, full commit messages) makes a check unjudgeable.",
		"Never for a claim that a command, test, build, linter or script ran with a given result.",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("system text lacks %q", want)
		}
	}
	if strings.Contains(flat, `"the tests pass"`) {
		t.Error(`system text still calls "the tests pass" undecidable`)
	}
}

// TestNormalizeCommandClaimFlag: an unjudgeable_check flag about running commands becomes advice
// without its kind; one naming invisible evidence or a trait of the learner stays a flag
// (kata-check-command-claims Decision 2).
func TestNormalizeCommandClaimFlag(t *testing.T) {
	str := func(s string) *string { return &s }
	flag := func(msg string, rec *string) AnswerFinding {
		return AnswerFinding{Category: CategoryCheckability, Severity: SeverityFlag, Kind: str(KindUnjudgeableCheck), Ref: str("x#0"), Message: msg, Recommendation: rec}
	}
	for _, c := range []struct {
		name string
		f    AnswerFinding
		down bool
	}{
		{"vet and race tests", flag("The reviewer cannot run `go vet ./...` or `go test -race ./...`, so it cannot tell whether they pass.", str("Name a committed file with the output.")), true},
		{"mvn repeated runs", flag("Whether `mvn -q -B test` passes on repeated runs cannot be judged by reading code.", nil), true},
		{"check.sh on a cluster", flag("./check.sh ending with ALL CHECKS PASSED on a k3d or kind cluster needs a live cluster.", str("Ask learners to paste the output into answers/verify.yaml.")), true},
		{"questionnaire", flag("The explanation exists only in the questionnaire, which the reviewer does not see.", str("Add a quiz and a check naming answers/reflection.yaml.")), false},
		{"CI dashboard", flag("The CI pipeline being green cannot be seen by the reviewer.", nil), false},
		{"commit message", flag("The reviewer sees only subject lines, so the commit message explaining the test cannot be read.", nil), false},
		{"enjoyment", flag("Enjoyment cannot be judged from code.", nil), false},
		{"understanding a test", flag("Whether the learner understood why the test fails cannot be judged from code.", nil), false},
		{"no command words", flag("This cannot be judged from the code.", nil), false},
	} {
		a := NormalizeAnswer(Answer{Summary: "s.", Confidence: "high", Findings: []AnswerFinding{c.f}})
		got := a.Findings[0]
		if c.down && (got.Severity != SeverityAdvice || got.Kind != nil) {
			t.Errorf("%s: %+v, want advice without kind", c.name, got)
		}
		if !c.down && (got.Severity != SeverityFlag || got.Kind == nil || *got.Kind != KindUnjudgeableCheck) {
			t.Errorf("%s: %+v, want unjudgeable_check flag", c.name, got)
		}
	}
	// Other flags are untouched even when they speak of tests.
	a := NormalizeAnswer(Answer{Summary: "s.", Confidence: "high", Findings: []AnswerFinding{
		{Category: CategoryCoherence, Severity: SeverityFlag, Kind: str(KindContradiction), Message: "The README runs tests in Java, the starter is Go."},
	}})
	if a.Findings[0].Severity != SeverityFlag || a.Findings[0].Kind == nil {
		t.Errorf("%+v", a.Findings[0])
	}
}

// TestDeriveCommandClaimNotHeld: the go-carrier-cried-wolf finding of production, flagged by a model,
// leaves the version with outcome advice and no hold reason.
func TestDeriveCommandClaimNotHeld(t *testing.T) {
	in := &Input{Full: map[string]int{"katalog.yaml": 40}, Refs: []string{"clean-signal#2"}}
	str := func(s string) *string { return &s }
	a := NormalizeAnswer(Answer{Summary: "One check rests on running commands.", Confidence: "high", Findings: []AnswerFinding{
		{Category: CategoryCheckability, Severity: SeverityFlag, Kind: str(KindUnjudgeableCheck), Ref: str("clean-signal#2"),
			Message:        "\"`go vet ./...` reports nothing and `go test -race ./...` passes\" needs a run the reviewer cannot do.",
			Recommendation: str("Name the file where the learner pastes the output, e.g. answers/verify.yaml.")},
	}})
	if v := ValidateAnswer(a); len(v) != 0 {
		t.Fatal(v)
	}
	d := Derive(a, in)
	if d.Outcome != OutcomeAdvice || d.Counts.Advice != 1 || d.Findings[0].Rule != nil {
		t.Fatalf("%+v", d)
	}
	if r := HoldReason(d.Outcome, d.Findings); r != nil {
		t.Fatalf("hold reason %v", *r)
	}
}
