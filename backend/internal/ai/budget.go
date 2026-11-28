package ai

import (
	"context"
	"fmt"
	"math"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
)

// NotificationType is the notification sent to admins at the warning threshold and at the cap.
const NotificationType = "ai_budget"

func init() {
	notifications.Register(notifications.Type{
		Name:        NotificationType,
		Label:       "AI budget of the instance",
		Description: "When the AI spend of the day or the month reaches the warning threshold or a budget cap.",
		Inbox:       true,
		Email:       true,
		Render:      renderBudget,
	})
}

func num(v any) float64 {
	f, _ := v.(float64)
	return f
}

// budgetLink is where the budget notifications point (ai-usage-limits design.md Decision 10).
var budgetLink = notifications.Link{Label: "AI usage", Href: "/admin/ai/usage"}

// renderBudget renders the texts of Decision 10 from data {period, day | month, level, spendUsd,
// capUsd, warnPercent}; a row without period is a monthly one (written before the daily cap).
func renderBudget(r notifications.Row) notifications.Rendered {
	spend, capUSD := num(r.Data["spendUsd"]), num(r.Data["capUsd"])
	if r.Data["period"] == "day" {
		day, _ := r.Data["day"].(string)
		dayName := day
		if t, err := time.Parse("2006-01-02", day); err == nil {
			dayName = t.Format("2 January 2006")
		}
		if r.Data["level"] == "exhausted" {
			return notifications.Rendered{Title: "Daily AI budget exhausted",
				Text: fmt.Sprintf("AI spend reached the daily budget ($%.2f of $%.2f): new platform reviews are refused and kata checks wait until 00:00 UTC or a raised cap",
					spend, capUSD),
				Link: budgetLink}
		}
		return notifications.Rendered{Title: "AI budget warning",
			Text: fmt.Sprintf("AI spend reached %d %% of the daily budget ($%.2f of $%.2f, %s)",
				int(num(r.Data["warnPercent"])), spend, capUSD, dayName),
			Link: budgetLink}
	}
	month, _ := r.Data["month"].(string)
	t, err := time.Parse("2006-01", month)
	monthName, next := month, "next month"
	if err == nil {
		monthName, next = t.Format("January 2006"), t.AddDate(0, 1, 0).Format("January")
	}
	if r.Data["level"] == "exhausted" {
		return notifications.Rendered{Title: "AI budget exhausted",
			Text: fmt.Sprintf("AI spend reached the monthly budget ($%.2f of $%.2f): new platform reviews are refused and kata checks wait until %s or a raised cap",
				spend, capUSD, next),
			Link: budgetLink}
	}
	return notifications.Rendered{Title: "AI budget warning",
		Text: fmt.Sprintf("AI spend reached %d %% of the monthly budget ($%.2f of $%.2f, %s)",
			int(num(r.Data["warnPercent"])), spend, capUSD, monthName),
		Link: budgetLink}
}

// monthStart is the first instant of t's UTC calendar month.
func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// dayStart is the first instant of t's UTC calendar day.
func dayStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// spendBetween sums the cost of the calls that ended in [from, to) (ai-usage-limits Decision 10).
func spendBetween(ctx context.Context, db *gorm.DB, from, to time.Time) (float64, error) {
	var v float64
	err := db.WithContext(ctx).Raw(`SELECT COALESCE(SUM(cost_usd), 0)::float8 FROM ai_calls
		WHERE ended_at >= ? AND ended_at < ?`, from, to).Scan(&v).Error
	return v, err
}

// Caps of the budget.
const (
	CapDaily   = "daily"
	CapMonthly = "monthly"
)

// States of a cap.
const (
	capOK        = "ok"
	capWarning   = "warning"
	capExhausted = "exhausted"
)

// BudgetState is the spend of today and of this month against their caps (Decision 10).
type BudgetState struct {
	Day, Month               time.Time // first instants (UTC)
	DaySpend, MonthSpend     float64
	DailyCap, MonthlyCap     *float64
	WarnPercent              int
	DailyState, MonthlyState string // ok | warning | exhausted
	Exhausted                string // "" | daily | monthly: daily first, it resets sooner
}

// capState is the state of spend against an optional cap.
func capState(spend float64, capUSD *float64, warn int) string {
	switch {
	case capUSD == nil:
		return capOK
	case spend >= *capUSD:
		return capExhausted
	case spend >= *capUSD*float64(warn)/100:
		return capWarning
	}
	return capOK
}

// newBudgetState fills the states from the two spends.
func newBudgetState(now time.Time, eff Settings, day, month float64) BudgetState {
	b := BudgetState{Day: dayStart(now), Month: monthStart(now), DaySpend: day, MonthSpend: month,
		DailyCap: eff.Budget.DailyUSD, MonthlyCap: eff.Budget.MonthlyUSD, WarnPercent: eff.Budget.WarnPercent}
	b.DailyState = capState(day, b.DailyCap, b.WarnPercent)
	b.MonthlyState = capState(month, b.MonthlyCap, b.WarnPercent)
	switch {
	case b.DailyState == capExhausted:
		b.Exhausted = CapDaily
	case b.MonthlyState == capExhausted:
		b.Exhausted = CapMonthly
	}
	return b
}

// budgetState reads both periods' spend from the ledger: the one function Enqueue, pass, adminView,
// the overview and /usage use (the gate runs the same sums under its lock).
func (s *Service) budgetState(ctx context.Context, db *gorm.DB, eff Settings) (BudgetState, error) {
	now := s.now()
	d0, m0 := dayStart(now), monthStart(now)
	day, err := spendBetween(ctx, db, d0, d0.AddDate(0, 0, 1))
	if err != nil {
		return BudgetState{}, err
	}
	month, err := spendBetween(ctx, db, m0, m0.AddDate(0, 1, 0))
	if err != nil {
		return BudgetState{}, err
	}
	return newBudgetState(now, eff, day, month), nil
}

// resetsAt is when the exhausted cap c resets: the next UTC day or month.
func (b BudgetState) resetsAt(c string) time.Time {
	if c == CapDaily {
		return b.Day.AddDate(0, 0, 1)
	}
	return b.Month.AddDate(0, 1, 0)
}

// BudgetError is an exhausted budget naming its cap; errors.Is(err, ErrBudgetExhausted) holds.
type BudgetError struct{ Cap string } // daily | monthly

func (e *BudgetError) Error() string { return budgetMessage(e.Cap) }

// Is makes a *BudgetError match ErrBudgetExhausted.
func (e *BudgetError) Is(target error) bool { return target == ErrBudgetExhausted }

// budgetMessage is the job error message of an exhausted cap ("the daily AI budget is exhausted");
// platform reviews match on it.
func budgetMessage(c string) string {
	if c == "" {
		c = CapMonthly
	}
	return "the " + c + " AI budget is exhausted"
}

// cost ranks: none < provider < prices < unknown; a sum reports the weakest of its calls.
var costSources = [...]string{"none", "provider", "prices", "unknown"}

// callCost prices one call (A1 Decision 13, kata-checks Decision 12, ai-usage-limits Decision 3):
// the provider-reported cost, else tokens × the requested model's price per million (batch prices
// for a batch result when both are configured), else 0 marked unknown; a call with no tokens and no
// reported cost is 0 and none. Reasoning tokens are part of Output and priced once.
func callCost(c provider.Call, prices map[string]Price) (float64, int) {
	p, ok := prices[c.Model]
	switch {
	case c.CostUSD != nil:
		return *c.CostUSD, 1
	case c.Usage == (provider.Usage{}):
		return 0, 0
	case ok:
		in, out := p.Input, p.Output
		if c.Batch && p.BatchInput != nil && p.BatchOutput != nil {
			// Batch prices when both are set; otherwise the regular ones, an overestimate.
			in, out = *p.BatchInput, *p.BatchOutput
		}
		return (float64(c.Usage.Input)*in + float64(c.Usage.CachedInput)*p.CachedInput + float64(c.Usage.Output)*out) / 1e6, 2
	}
	return 0, 3
}

// cost prices calls and reports the weakest source of them: unknown, then prices, then provider;
// none when no call cost anything.
func cost(calls []provider.Call, prices map[string]Price) (float64, string) {
	usd, rank := 0.0, 0
	for _, c := range calls {
		u, r := callCost(c, prices)
		usd += u
		rank = max(rank, r)
	}
	return math.Round(usd*1e6) / 1e6, costSources[rank]
}

// checkBudget notifies every active admin once per period, cap amount and level when the spend
// reached the warning threshold or a set cap (Decision 10). It runs after every ended call.
func (s *Service) checkBudget(ctx context.Context, eff Settings) error {
	b := eff.Budget
	if b.MonthlyUSD == nil && b.DailyUSD == nil {
		return nil
	}
	notified := false
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		bs, err := s.budgetState(ctx, tx, eff)
		if err != nil {
			return err
		}
		type note struct {
			data map[string]any
			key  string
		}
		var notes []note
		levels := func(st string) []string {
			switch st {
			case capExhausted:
				return []string{capWarning, capExhausted}
			case capWarning:
				return []string{capWarning}
			}
			return nil
		}
		if c := bs.DailyCap; c != nil {
			day := bs.Day.Format("2006-01-02")
			for _, l := range levels(bs.DailyState) {
				notes = append(notes, note{map[string]any{"period": "day", "day": day, "level": l,
					"spendUsd": math.Round(bs.DaySpend*100) / 100, "capUsd": *c, "warnPercent": b.WarnPercent},
					fmt.Sprintf("ai_budget:day:%s:%.2f:%s", day, *c, l)})
			}
		}
		if c := bs.MonthlyCap; c != nil {
			month := bs.Month.Format("2006-01")
			for _, l := range levels(bs.MonthlyState) {
				// The monthly key is unchanged, so a deploy mid-month does not re-send the warning.
				notes = append(notes, note{map[string]any{"period": "month", "month": month, "level": l,
					"spendUsd": math.Round(bs.MonthSpend*100) / 100, "capUsd": *c, "warnPercent": b.WarnPercent},
					fmt.Sprintf("ai_budget:%s:%.2f:%s", month, *c, l)})
			}
		}
		if len(notes) == 0 {
			return nil
		}
		admins, err := identity.ActiveAdminIDs(ctx, tx)
		if err != nil {
			return err
		}
		for _, n := range notes {
			if err := notifications.Notify(ctx, tx, notifications.N{
				Type: NotificationType, Users: admins, Data: n.data, Key: n.key}); err != nil {
				return err
			}
			notified = true
		}
		return nil
	})
	if err == nil && notified {
		notifications.Poke()
	}
	return err
}
