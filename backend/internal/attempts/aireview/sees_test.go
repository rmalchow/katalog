package aireview

import (
	"strings"
	"testing"
)

// TestSystemStatesWhatTheReviewerSees: review/4 tells the model what it sees and does not see, and asks
// hints and summary only for what the learner can commit (review-sees-files Decision 2).
func TestSystemStatesWhatTheReviewerSees(t *testing.T) {
	if PromptVersion != "review/4" {
		t.Errorf("prompt version %s", PromptVersion)
	}
	flat := strings.Join(strings.Fields(System), " ")
	for _, want := range []string{
		"the subject line only, never the rest of a commit message",
		"You do not see the learner's questionnaires, the chat between the learner and an agent, terminal sessions, CI runs, links outside the repository, or anything else outside the repository and the commit list.",
		"Only a file shown in full can be evidence.",
		"ask only for what the learner can put into the repository",
		"Never ask the learner to put something into a questionnaire, a commit message or the chat",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("system text lacks %q", want)
		}
	}
}

// TestNormalizeDropsQuestionnaireHints: the hint of the www.ktlg.dev incident is dropped, a hint naming
// the answer file is kept, and summary sentences sending the learner to a questionnaire go
// (review-sees-files Decision 3).
func TestNormalizeDropsQuestionnaireHints(t *testing.T) {
	str := func(s string) *string { return &s }
	a := allSatisfied("high", nil)
	a.Recommendations = []AnswerRecommendation{
		{Objective: "all-results", Priority: "high", Hint: "Put those in the questionnaires or the commit messages so they can be reviewed."},
		{Objective: "all-results", Priority: "medium", Hint: "Your prediction questionnaire answer in `answers/prediction.yaml` skips question 2."},
		{Objective: "all-results", Priority: "medium", Hint: "Which question of the Questionnaire is still open?", Path: str("answers/reflection.yaml")},
		{Objective: "all-results", Priority: "low", Hint: "What happens when a job fails?"},
	}
	a.Summary = "Two checks are unmet. Answer them in the questionnaire. The code is clean."
	n := NormalizeAnswer(a, poolObjectives)
	if len(n.Recommendations) != 3 || strings.Contains(n.Recommendations[0].Hint, "Put those") {
		t.Errorf("recommendations %+v", n.Recommendations)
	}
	if n.Summary != "Two checks are unmet. The code is clean." {
		t.Errorf("summary %q", n.Summary)
	}

	for in, want := range map[string]string{
		"Good work.\n- Commit the answers.\n- Fill in the questionnaire!\n- Rerun the tests.": "Good work.\n- Commit the answers.\n- Rerun the tests.",
		"The questionnaire answers in answers/prediction.yaml are complete.":                  "The questionnaire answers in answers/prediction.yaml are complete.",
		"No questions asked. All fine.":                                                       "No questions asked. All fine.",
	} {
		if got := dropQuestionnaireSentences(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}

	// A summary that only sent the learner to the questionnaire is derived from the checks.
	a.Summary = "Please answer in the questionnaire."
	if n := NormalizeAnswer(a, poolObjectives); !strings.HasPrefix(n.Summary, "7 of 7 checks are marked as satisfied.") {
		t.Errorf("summary %q", n.Summary)
	}
}
