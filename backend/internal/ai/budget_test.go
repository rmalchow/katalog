package ai

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
)

// Budget caps (ai-usage-limits design.md Decision 10). Written for the no-testing run: compiled by
// go vet, not run.

var budgetNow = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func TestBudgetStateByEndedAt(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	s.Now = func() time.Time { return budgetNow }
	insertCall(t, s, nil, TaskReview, 1.25, budgetNow.Add(-time.Hour)) // today
	insertCall(t, s, nil, TaskReview, 2, budgetNow.Add(-13*time.Hour)) // yesterday, this month
	insertCall(t, s, nil, TaskReview, 4, budgetNow.AddDate(0, -1, 0))  // last month
	s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, cost_usd, started_at)
		VALUES (gen_random_uuid(), 'review', 'review', 1, 'm', 8, ?)`, budgetNow) // in flight: not counted
	nine, fifty := 9.0, 50.0
	eff := defaults()
	eff.Budget.DailyUSD, eff.Budget.MonthlyUSD = &nine, &fifty
	bs, err := s.budgetState(t.Context(), s.DB, eff)
	if err != nil {
		t.Fatal(err)
	}
	if bs.DaySpend != 1.25 || bs.MonthSpend != 3.25 || bs.DailyState != capOK || bs.Exhausted != "" {
		t.Fatalf("%+v", bs)
	}
	if !bs.resetsAt(CapDaily).Equal(time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)) ||
		!bs.resetsAt(CapMonthly).Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatal(bs.resetsAt(CapDaily), bs.resetsAt(CapMonthly))
	}
	one := 1.0
	eff.Budget.DailyUSD, eff.Budget.MonthlyUSD = &one, &one
	if bs, _ = s.budgetState(t.Context(), s.DB, eff); bs.Exhausted != CapDaily {
		t.Fatal("daily is named first", bs.Exhausted)
	}
	if err := (&BudgetError{Cap: CapDaily}); !errors.Is(err, ErrBudgetExhausted) || err.Error() != "the daily AI budget is exhausted" {
		t.Fatal(err)
	}
}

func TestBudgetNotificationKeys(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	s.Now = func() time.Time { return budgetNow }
	createUser(t, s.DB, identity.RoleAdmin)
	ten, fifty := 10.0, 50.0
	eff := defaults()
	eff.Budget.DailyUSD, eff.Budget.MonthlyUSD = &ten, &fifty
	keys := func() []string {
		var k []string
		s.DB.Raw(`SELECT idempotency_key FROM notifications WHERE type = 'ai_budget' ORDER BY idempotency_key`).Scan(&k)
		return k
	}
	insertCall(t, s, nil, TaskReview, 8.03, budgetNow.Add(-time.Minute))
	if err := s.checkBudget(t.Context(), eff); err != nil {
		t.Fatal(err)
	}
	if k := keys(); len(k) != 1 || k[0] != "ai_budget:day:2026-11-28:10.00:warning" {
		t.Fatal(k)
	}
	insertCall(t, s, nil, TaskReview, 33, budgetNow.Add(-time.Minute))
	s.checkBudget(t.Context(), eff)
	s.checkBudget(t.Context(), eff) // once per level
	want := []string{"ai_budget:2026-11:50.00:warning", "ai_budget:day:2026-11-28:10.00:exhausted", "ai_budget:day:2026-11-28:10.00:warning"}
	if k := keys(); strings.Join(k, ",") != strings.Join(want, ",") {
		t.Fatal(k)
	}
}

func TestRenderDailyBudget(t *testing.T) {
	t.Parallel()
	r := renderBudget(notifications.Row{Data: map[string]any{"period": "day", "day": "2026-11-28", "level": "warning",
		"spendUsd": 7.21, "capUsd": 9.0, "warnPercent": 80.0}})
	if r.Text != "AI spend reached 80 % of the daily budget ($7.21 of $9.00, 28 November 2026)" || r.Link.Href != "/admin/ai/usage" {
		t.Fatalf("%+v", r)
	}
	r = renderBudget(notifications.Row{Data: map[string]any{"period": "day", "day": "2026-11-28", "level": "exhausted",
		"spendUsd": 9.01, "capUsd": 9.0, "warnPercent": 80.0}})
	if r.Title != "Daily AI budget exhausted" || !strings.Contains(r.Text, "until 00:00 UTC or a raised cap") {
		t.Fatalf("%+v", r)
	}
	// A monthly row written before the daily cap has no period.
	r = renderBudget(notifications.Row{Data: map[string]any{"month": "2026-11", "level": "warning", "spendUsd": 40.12,
		"capUsd": 50.0, "warnPercent": 80.0}})
	if r.Text != "AI spend reached 80 % of the monthly budget ($40.12 of $50.00, November 2026)" {
		t.Fatal(r.Text)
	}
}

func TestAdminStatusDaySpend(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, `,"budget":{"dailyUsd":10}`)
	insertCall(t, s, nil, TaskReview, 10.02, time.Now())
	v := decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", ""))
	if v.Status.DaySpend.USD != 10.02 || *v.Status.DaySpend.CapUSD != 10 || len(v.Status.Problems) != 1 ||
		v.Status.Problems[0] != "daily_budget_exhausted" {
		t.Fatalf("%+v", v.Status)
	}
	sp, _, err := s.Overview(t.Context())
	if err != nil || !sp.DailyExhausted || !sp.DailyWarning || *sp.DailyCapUSD != 10 || sp.TodayUSD != 10.02 {
		t.Fatalf("%+v %v", sp, err)
	}
}
