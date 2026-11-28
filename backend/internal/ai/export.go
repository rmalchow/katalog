package ai

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
)

// Read helpers for the kinds of later changes (platform-reviews design.md Decision 3). They only read;
// no behaviour of the queue or the settings changes.

// Current returns the effective settings (stored row with environment overrides), normalized.
func (s *Service) Current(ctx context.Context, db *gorm.DB) (Settings, error) {
	v, err := s.read(ctx, db, false)
	if err != nil {
		return Settings{}, err
	}
	return v.eff, nil
}

// ReviewsOn reports whether platform reviews are configured: provider not off, review mode not off
// and at least one review model (the rule of the public block's "reviews").
func (s Settings) ReviewsOn() bool {
	return s.Provider != "off" && s.Provider != "" && s.ReviewMode != "off" && s.ReviewMode != "" &&
		len(s.Models.Review) > 0
}

// LatestSubjectJob returns the newest job of kind for (subjectType, subjectID); ok is false when none.
func LatestSubjectJob(ctx context.Context, db *gorm.DB, kind, subjectType string, subjectID uuid.UUID) (Job, bool, error) {
	var rows []jobRow
	if err := db.WithContext(ctx).Raw(selectJob+` WHERE j.kind = ? AND j.subject_type = ? AND j.subject_id = ?
		ORDER BY j.created_at DESC, j.id DESC LIMIT 1`, kind, subjectType, subjectID).Scan(&rows).Error; err != nil {
		return Job{}, false, err
	}
	if len(rows) == 0 {
		return Job{}, false, nil
	}
	return rows[0].job(), true, nil
}

// CountUserJobs counts the jobs of kind caused by user and created at or after since, in one of
// states (all states when none are given).
func CountUserJobs(ctx context.Context, db *gorm.DB, kind string, user uuid.UUID, since time.Time, states ...string) (int, error) {
	q := db.WithContext(ctx).Table("ai_jobs").Where("kind = ? AND user_id = ? AND created_at >= ?", kind, user, since)
	if len(states) > 0 {
		q = q.Where("state IN ?", states)
	}
	var n int64
	err := q.Count(&n).Error
	return int(n), err
}

// OldestUserJob returns the creation time of the oldest job counted by CountUserJobs with the same
// arguments; ok is false when there is none. It tells a learner when the next request is possible.
func OldestUserJob(ctx context.Context, db *gorm.DB, kind string, user uuid.UUID, since time.Time, states ...string) (time.Time, bool, error) {
	q := db.WithContext(ctx).Table("ai_jobs").Select("created_at").
		Where("kind = ? AND user_id = ? AND created_at >= ?", kind, user, since)
	if len(states) > 0 {
		q = q.Where("state IN ?", states)
	}
	var ts []time.Time
	if err := q.Order("created_at").Limit(1).Scan(&ts).Error; err != nil {
		return time.Time{}, false, err
	}
	if len(ts) == 0 {
		return time.Time{}, false, nil
	}
	return ts[0], true, nil
}

// CountSubjectJobs counts the jobs of kind for (subjectType, subjectID) in one of states (all states
// when none are given).
func CountSubjectJobs(ctx context.Context, db *gorm.DB, kind, subjectType string, subjectID uuid.UUID, states ...string) (int, error) {
	q := db.WithContext(ctx).Table("ai_jobs").Where("kind = ? AND subject_type = ? AND subject_id = ?", kind, subjectType, subjectID)
	if len(states) > 0 {
		q = q.Where("state IN ?", states)
	}
	var n int64
	err := q.Count(&n).Error
	return int(n), err
}

// RunOnce runs one worker pass: it claims and runs at most one job and reports whether it claimed
// one. For tests of other packages; the api runs Run.
func (s *Service) RunOnce(ctx context.Context) (bool, error) {
	return s.pass(ctx)
}

// KataChecksOn reports whether kata checks are configured: provider not off, kata checks enabled and
// at least one kata check model (the rule of the public block's "kataChecks"; kata-checks design.md
// Decision 3).
func (s Settings) KataChecksOn() bool {
	return s.Provider != "off" && s.Provider != "" && s.KataChecks && len(s.Models.KataCheck) > 0
}

// BudgetExhausted reports whether either cap is reached: today's spend the daily cap or this
// month's the monthly cap (ai-usage-limits design.md Decision 6).
func (s *Service) BudgetExhausted(ctx context.Context, db *gorm.DB) (bool, error) {
	v, err := s.read(ctx, db, false)
	if err != nil {
		return false, err
	}
	bs, err := s.budgetState(ctx, db, v.eff)
	if err != nil {
		return false, err
	}
	return bs.Exhausted != "", nil
}

// WillBatch reports whether batched jobs of task would go through a batch interface with the
// current settings (Decision 13's conditions without the breaker and the budget, which change by
// the minute): batch mode auto and a batch-capable effective provider.
func (s *Service) WillBatch(ctx context.Context, db *gorm.DB, task provider.Task) (bool, error) {
	v, err := s.read(ctx, db, false)
	if err != nil {
		return false, err
	}
	if v.eff.Provider == "off" || v.keyBlocked() || !batchMode(v.eff, task) {
		return false, nil
	}
	_, ok := s.client(v).(provider.BatchProvider)
	return ok, nil
}

// Readiness reasons of CheckReadiness (the waitReason values of kata-checks design.md Decision 11).
const (
	ReasonChecksOff           = "checks_off"
	ReasonBudgetExhausted     = "budget_exhausted"
	ReasonProviderUnavailable = "provider_unavailable"
)

// CheckReadiness reports whether a kata check can run now (Decision 3): kata checks configured, the
// budget not exhausted, the breaker closed and a readable key where the protocol needs one. reason
// is "" when ok; a database error is logged and reported as provider_unavailable.
func (s *Service) CheckReadiness(ctx context.Context) (ok bool, reason string) {
	v, err := s.read(ctx, s.DB, false)
	if err != nil {
		s.log.Warn("ai check readiness", "err", err)
		return false, ReasonProviderUnavailable
	}
	if !v.eff.KataChecksOn() {
		return false, ReasonChecksOff
	}
	bs, err := s.budgetState(ctx, s.DB, v.eff)
	if err != nil {
		s.log.Warn("ai check readiness", "err", err)
		return false, ReasonProviderUnavailable
	}
	if bs.Exhausted != "" {
		return false, ReasonBudgetExhausted
	}
	if v.keyBlocked() {
		return false, ReasonProviderUnavailable
	}
	_, open, err := readProviderState(ctx, s.DB)
	if err != nil || open {
		return false, ReasonProviderUnavailable
	}
	return true, ""
}

// TodaySpend sums the cost of the calls that ended in the current UTC day (the ledger, by ended_at).
func (s *Service) TodaySpend(ctx context.Context, db *gorm.DB) (float64, error) {
	d0 := dayStart(s.now())
	return spendBetween(ctx, db, d0, d0.AddDate(0, 0, 1))
}

// SpendSummary is the spend block of the admin AI overview (kata-checks design.md Decision 22,
// ai-usage-limits Decision 9): capUsd, percent, warning and exhausted mean the monthly cap.
type SpendSummary struct {
	TodayUSD       float64  `json:"todayUsd"`
	MonthUSD       float64  `json:"monthUsd"`
	Month          string   `json:"month"`
	CapUSD         *float64 `json:"capUsd"`
	Percent        *float64 `json:"percent"`
	WarnPercent    int      `json:"warnPercent"`
	Warning        bool     `json:"warning"`
	Exhausted      bool     `json:"exhausted"`
	DailyCapUSD    *float64 `json:"dailyCapUsd"`
	DailyPercent   *float64 `json:"dailyPercent"`
	DailyWarning   bool     `json:"dailyWarning"`
	DailyExhausted bool     `json:"dailyExhausted"`
}

// StatusSummary is A1's status block without spend and job counts.
type StatusSummary struct {
	State    string      `json:"state"`
	Problems []string    `json:"problems"`
	Breaker  breakerView `json:"breaker"`
}

// Overview returns the spend and status blocks of the admin AI overview.
func (s *Service) Overview(ctx context.Context) (SpendSummary, StatusSummary, error) {
	av, bs, err := s.adminViewState(ctx)
	if err != nil {
		return SpendSummary{}, StatusSummary{}, err
	}
	out := SpendSummary{TodayUSD: round4(bs.DaySpend), MonthUSD: round4(bs.MonthSpend), Month: bs.Month.Format("2006-01"),
		CapUSD: bs.MonthlyCap, Percent: percent(bs.MonthSpend, bs.MonthlyCap), WarnPercent: bs.WarnPercent,
		Warning: bs.MonthlyState != capOK, Exhausted: bs.MonthlyState == capExhausted,
		DailyCapUSD: bs.DailyCap, DailyPercent: percent(bs.DaySpend, bs.DailyCap),
		DailyWarning: bs.DailyState != capOK, DailyExhausted: bs.DailyState == capExhausted}
	return out, StatusSummary{State: av.Status.State, Problems: av.Status.Problems, Breaker: av.Status.Breaker}, nil
}
