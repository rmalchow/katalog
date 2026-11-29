package katacheck

import (
	"strings"
	"testing"
)

// TestSystemStatesWhatTheReviewerSees: kata_check/4 (and later) tells the model what a platform reviewer sees and
// how to report checks resting on evidence it cannot see (review-sees-files Decision 4).
func TestSystemStatesWhatTheReviewerSees(t *testing.T) {
	if PromptVersion != "kata_check/5" {
		t.Errorf("prompt version %s", PromptVersion)
	}
	flat := strings.Join(strings.Fields(System), " ")
	for _, want := range []string{
		"the subject line only, never the rest of a commit message",
		"It does not see questionnaires, the chat between the learner and an agent, terminal sessions, CI runs, links outside the repository, or commit messages beyond their subject line.",
		`it is the quality flag "unjudgeable_check": no learner can pass it.`,
		`also accepts a committed file ("in answers/reflection.yaml or the questionnaire"), report it with severity "advice".`,
		`A kata of format version 1 whose checks rely on a file the learner fills in by hand (ANSWERS.md, NOTES.md) can be judged, so it is no flag: report it with severity "advice" and recommend quizzes`,
		"Never recommend questionnaires, commit messages or the chat as evidence.",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("system text lacks %q", want)
		}
	}
}

// TestBuildFormatVersion: the metadata names the manifest's format version.
func TestBuildFormatVersion(t *testing.T) {
	m := material(baseFiles(), 60000)
	m.Manifest.FormatVersion = 1
	in, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(in.Stable, "Format version: 1\nTitle: Worker pool\n") {
		t.Fatalf("stable:\n%s", in.Stable)
	}
	if !strings.Contains(QuizzesNote, "subject line only") {
		t.Error(QuizzesNote)
	}
}

// TestDeriveInvisibleEvidence: the finding of the www.ktlg.dev incident (useful-zero-value#3, to be
// answered in the questionnaires) is kept as an unjudgeable_check flag and holds the version for
// quality; the advice beside it carries no rule.
func TestDeriveInvisibleEvidence(t *testing.T) {
	in := &Input{Full: map[string]int{"katalog.yaml": 40}, Refs: []string{"useful-zero-value#3", "no-ceremony#3"}}
	str := func(s string) *string { return &s }
	a := NormalizeAnswer(Answer{Summary: "Two checks rest on evidence the reviewer cannot see.", Confidence: "high", Findings: []AnswerFinding{
		{Category: CategoryCheckability, Severity: SeverityFlag, Kind: str(KindUnjudgeableCheck), Ref: str("useful-zero-value#3"),
			Message:        "The platform reviewer sees neither questionnaires nor commit message bodies, so no learner can pass this check.",
			Recommendation: str("Add a quiz (quizzes/reflection.yaml, after_work) and a check naming answers/reflection.yaml.")},
		{Category: CategoryCheckability, Severity: SeverityAdvice, Kind: str(KindUnjudgeableCheck), Ref: str("no-ceremony#3"),
			Message:        "The questionnaire alternative is invisible to the reviewer.",
			Recommendation: str("Drop the questionnaire and keep answers/reflection.yaml.")},
	}})
	if v := ValidateAnswer(a); len(v) != 0 {
		t.Fatal(v)
	}
	d := Derive(a, in)
	if d.Outcome != OutcomeFlagged || d.Counts.Flag != 1 || d.Counts.Advice != 1 {
		t.Fatalf("%+v", d)
	}
	flag := d.Findings[0]
	if flag.Rule == nil || *flag.Rule != KindUnjudgeableCheck || *flag.Ref != "useful-zero-value#3" || flag.Recommendation == nil {
		t.Fatalf("%+v", flag)
	}
	if adv := d.Findings[1]; adv.Rule != nil || *adv.Ref != "no-ceremony#3" {
		t.Fatalf("%+v", adv)
	}
	if r := HoldReason(d.Outcome, d.Findings); r == nil || *r != "quality" {
		t.Fatalf("hold reason %v", r)
	}
}
