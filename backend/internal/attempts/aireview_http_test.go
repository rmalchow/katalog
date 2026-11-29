package attempts

import (
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
)

// Messages naming the budget cap and the call limit (ai-usage-limits design.md Decision 10).
// Written for the no-testing run: compiled by go vet, not run.
func TestAIBudgetMessages(t *testing.T) {
	t.Parallel()
	e := errAIBudget(ai.CapDaily).(*codedError)
	if e.code != "ai_budget_exhausted" || e.msg != "The instance's AI budget for today is used up; platform reviews are paused until 00:00 UTC." {
		t.Fatal(e)
	}
	if e = errAIBudget(ai.CapMonthly).(*codedError); !strings.Contains(e.msg, "for this month is used up") {
		t.Fatal(e)
	}
	str := func(s string) *string { return &s }
	daily := jobErrorMessage(ai.Job{State: "failed", ErrorCode: str("ai_budget_exhausted"), ErrorMessage: str("the daily AI budget is exhausted")})
	if daily.Message != "The instance's AI budget for today ran out before your review started. "+notCharged {
		t.Fatal(daily.Message)
	}
	monthly := jobErrorMessage(ai.Job{State: "failed", ErrorCode: str("ai_budget_exhausted"), ErrorMessage: str("the monthly AI budget is exhausted")})
	if !strings.Contains(monthly.Message, "for this month ran out") {
		t.Fatal(monthly.Message)
	}
	limit := jobErrorMessage(ai.Job{State: "failed", ErrorCode: str("ai_call_limit")})
	if limit.Code != "ai_call_limit" ||
		limit.Message != "The platform reviewer needed more model calls than this instance allows for one review. "+notCharged {
		t.Fatal(limit)
	}
}

// An interrupted or unreadable review tells the learner what happened and that it was not charged
// (ai-cleanups Decisions 1 and 3).
func TestJobErrorMessageInterruptedAndUnreadable(t *testing.T) {
	t.Parallel()
	for code, want := range map[string]string{
		ai.CodeInterrupted:      "The review was interrupted (server restart). Request it again. " + notCharged,
		"submission_unreadable": "The submission's files could not be read from its repository.",
		"git_unavailable":       "Git hosting did not answer",
	} {
		c := code
		got := jobErrorMessage(ai.Job{State: "failed", ErrorCode: &c})
		if got.Code != code || !strings.HasPrefix(got.Message, want) || !strings.HasSuffix(got.Message, notCharged) {
			t.Errorf("%s: %+v", code, got)
		}
	}
}
