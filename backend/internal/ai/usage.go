package ai

import (
	"context"
	"math"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

// The admin usage report and the calls list (ai-usage-limits design.md Decision 9). Days and hours
// are UTC; the report counts calls by ended_at (in-flight calls nowhere), the list filters by
// started_at (in-flight calls listed).

// usageRange is a parsed range: the buckets of the series and the time span they cover.
type usageRange struct {
	name    string // today | 7d | 30d | month
	bucket  string // hour | day
	from    time.Time
	to      time.Time // exclusive: the end of today
	buckets []time.Time
}

// parseRange reads range (def when empty) relative to now; ok is false for an unknown value.
func parseRange(v, def string, now time.Time) (usageRange, bool) {
	if v == "" {
		v = def
	}
	d0 := dayStart(now)
	r := usageRange{name: v, bucket: "day", to: d0.AddDate(0, 0, 1)}
	days := 0
	switch v {
	case "today":
		r.bucket, r.from = "hour", d0
		for h := 0; h < 24; h++ {
			r.buckets = append(r.buckets, d0.Add(time.Duration(h)*time.Hour))
		}
		return r, true
	case "7d":
		days = 7
	case "30d":
		days = 30
	case "month":
		days = now.UTC().Day()
	default:
		return usageRange{}, false
	}
	r.from = d0.AddDate(0, 0, 1-days)
	for i := 0; i < days; i++ {
		r.buckets = append(r.buckets, r.from.AddDate(0, 0, i))
	}
	return r, true
}

var callOutcomes = []string{"ok", "invalid", "error", "refused"}

// callFilter is the task, model and outcome filters of both endpoints.
type callFilter struct{ task, model, outcome string }

// parseFilter reads the filters; it writes a 400 and returns false for an invalid value.
func parseFilter(w http.ResponseWriter, r *http.Request) (callFilter, bool) {
	q := r.URL.Query()
	f := callFilter{task: q.Get("task"), model: q.Get("model"), outcome: q.Get("outcome")}
	if f.task != "" && !in(f.task, usageTasks...) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "task must be review, kata_check, dry_run, test, repair or escalation")
		return f, false
	}
	if len(f.model) > 200 {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "model must be at most 200 characters")
		return f, false
	}
	if f.outcome != "" && !in(f.outcome, callOutcomes...) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "outcome must be ok, invalid, error or refused")
		return f, false
	}
	return f, true
}

// where returns the SQL conditions of f on ai_calls and their arguments.
func (f callFilter) where() (string, []any) {
	w, args := "", []any{}
	if f.task != "" {
		w += " AND task = ?"
		args = append(args, f.task)
	}
	if f.model != "" {
		w += " AND model = ?"
		args = append(args, f.model)
	}
	if f.outcome != "" {
		w += " AND outcome = ?"
		args = append(args, f.outcome)
	}
	return w, args
}

// usageTotals are the calls, tokens and cost of a period.
type usageTotals struct {
	Calls             int64   `json:"calls"`
	FailedCalls       int64   `json:"failedCalls"`
	InputTokens       int64   `json:"inputTokens"`
	CachedInputTokens int64   `json:"cachedInputTokens"`
	OutputTokens      int64   `json:"outputTokens"`
	ReasoningTokens   int64   `json:"reasoningTokens"`
	CostUSD           float64 `json:"costUsd"`
	UnknownCostCalls  int64   `json:"unknownCostCalls"`
}

// totalsColumns sums ai_calls rows into usageTotals; failed means error or refused.
const totalsColumns = `count(*) AS calls, count(*) FILTER (WHERE outcome IN ('error', 'refused')) AS failed_calls,
	COALESCE(SUM(input_tokens), 0) AS input_tokens, COALESCE(SUM(cached_input_tokens), 0) AS cached_input_tokens,
	COALESCE(SUM(output_tokens), 0) AS output_tokens, COALESCE(SUM(reasoning_tokens), 0) AS reasoning_tokens,
	COALESCE(SUM(cost_usd), 0)::float8 AS cost_usd, count(*) FILTER (WHERE cost_source = 'unknown') AS unknown_cost_calls`

func periodTotals(ctx context.Context, db *gorm.DB, from, to time.Time) (usageTotals, error) {
	var t usageTotals
	err := db.WithContext(ctx).Raw(`SELECT `+totalsColumns+` FROM ai_calls WHERE ended_at >= ? AND ended_at < ?`, from, to).
		Scan(&t).Error
	t.CostUSD = round4(t.CostUSD)
	return t, err
}

type capView struct {
	Day      string    `json:"day,omitempty"`
	Month    string    `json:"month,omitempty"`
	USD      float64   `json:"usd"`
	CapUSD   *float64  `json:"capUsd"`
	Percent  *float64  `json:"percent"`
	State    string    `json:"state"` // ok | warning | exhausted
	ResetsAt time.Time `json:"resetsAt"`
}

type taskPoint struct {
	Calls   int64   `json:"calls"`
	Tokens  int64   `json:"tokens"` // input + cached input + output (reasoning is part of output)
	CostUSD float64 `json:"costUsd"`
}

type seriesBucket struct {
	Start  time.Time            `json:"start"`
	ByTask map[string]taskPoint `json:"byTask"`
}

// invalidRate is how often a task's answers were invalid (ai-answer-tolerance design.md Decision 6):
// Invalid of Answers, the calls that returned an answer (outcome ok or invalid). Rate is null without
// answers.
type invalidRate struct {
	Task    string   `json:"task"`
	Answers int64    `json:"answers"`
	Invalid int64    `json:"invalid"`
	Rate    *float64 `json:"rate"`
}

type breakdownRow struct {
	Model             string   `json:"model"`
	Task              string   `json:"task"`
	Calls             int64    `json:"calls"`
	FailedCalls       int64    `json:"failedCalls"`
	InputTokens       int64    `json:"inputTokens"`
	CachedInputTokens int64    `json:"cachedInputTokens"`
	OutputTokens      int64    `json:"outputTokens"`
	ReasoningTokens   int64    `json:"reasoningTokens"`
	CostUSD           float64  `json:"costUsd"`
	UnknownCostCalls  int64    `json:"unknownCostCalls"`
	AvgLatencyMs      *float64 `json:"avgLatencyMs"` // null when no call of the row has a latency (carried over)
}

// Usage: GET /api/v1/admin/ai/usage?range=&task=&model=&outcome=.
func (s *Service) Usage(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	rg, ok := parseRange(r.URL.Query().Get("range"), "30d", now)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "range must be today, 7d, 30d or month")
		return
	}
	f, ok := parseFilter(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	db := s.DB.WithContext(ctx)
	v, err := s.read(ctx, s.DB, false)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	d0, m0 := dayStart(now), monthStart(now)
	totals := map[string]usageTotals{}
	for _, p := range []struct {
		name     string
		from, to time.Time
	}{{"today", d0, d0.AddDate(0, 0, 1)}, {"last7Days", d0.AddDate(0, 0, -6), d0.AddDate(0, 0, 1)},
		{"month", m0, m0.AddDate(0, 1, 0)}} {
		t, err := periodTotals(ctx, s.DB, p.from, p.to)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		totals[p.name] = t
	}
	bs, err := s.budgetState(ctx, s.DB, v.eff)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	var exh *string
	if bs.Exhausted != "" {
		exh = &bs.Exhausted
	}
	budget := map[string]any{
		"warnPercent": bs.WarnPercent,
		"daily": capView{Day: bs.Day.Format("2006-01-02"), USD: round4(bs.DaySpend), CapUSD: bs.DailyCap,
			Percent: percent(bs.DaySpend, bs.DailyCap), State: bs.DailyState, ResetsAt: bs.resetsAt(CapDaily)},
		"monthly": capView{Month: bs.Month.Format("2006-01"), USD: round4(bs.MonthSpend), CapUSD: bs.MonthlyCap,
			Percent: percent(bs.MonthSpend, bs.MonthlyCap), State: bs.MonthlyState, ResetsAt: bs.resetsAt(CapMonthly)},
		"exhausted": exh,
	}
	used, _, err := window(ctx, s.DB)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	lim := v.eff.normalized().Limits
	limits := map[string]int{"callsPerMinute": lim.CallsPerMinute, "callsLastMinute": used, "callsPerJob": lim.CallsPerJob}

	fw, fargs := f.where()
	var points []struct {
		Start  time.Time
		Task   string
		Calls  int64
		Tokens int64
		Cost   float64
	}
	args := append([]any{rg.bucket, rg.from, rg.to}, fargs...)
	if err := db.Raw(`SELECT date_trunc(?, ended_at AT TIME ZONE 'UTC') AS start, task, count(*) AS calls,
		COALESCE(SUM(input_tokens + cached_input_tokens + output_tokens), 0) AS tokens, COALESCE(SUM(cost_usd), 0)::float8 AS cost
		FROM ai_calls WHERE ended_at >= ? AND ended_at < ?`+fw+` GROUP BY 1, 2`, args...).Scan(&points).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	index := map[time.Time]int{}
	series := make([]seriesBucket, len(rg.buckets))
	for i, b := range rg.buckets {
		series[i] = seriesBucket{Start: b, ByTask: map[string]taskPoint{}}
		index[b] = i
	}
	for _, p := range points {
		st := time.Date(p.Start.Year(), p.Start.Month(), p.Start.Day(), p.Start.Hour(), 0, 0, 0, time.UTC)
		if i, ok := index[st]; ok {
			series[i].ByTask[p.Task] = taskPoint{Calls: p.Calls, Tokens: p.Tokens, CostUSD: round4(p.Cost)}
		}
	}
	var breakdown []breakdownRow
	if err := db.Raw(`SELECT model, task, `+totalsColumns+`, avg(latency_ms)::float8 AS avg_latency_ms
		FROM ai_calls WHERE ended_at >= ? AND ended_at < ?`+fw+` GROUP BY model, task`,
		append([]any{rg.from, rg.to}, fargs...)...).Scan(&breakdown).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	for i := range breakdown {
		breakdown[i].CostUSD = round4(breakdown[i].CostUSD)
		if l := breakdown[i].AvgLatencyMs; l != nil {
			r := float64(int64(*l + 0.5))
			breakdown[i].AvgLatencyMs = &r
		}
	}
	sort.SliceStable(breakdown, func(i, j int) bool {
		a, b := breakdown[i], breakdown[j]
		if a.CostUSD != b.CostUSD {
			return a.CostUSD > b.CostUSD
		}
		if a.Model != b.Model {
			return a.Model < b.Model
		}
		return a.Task < b.Task
	})
	if breakdown == nil {
		breakdown = []breakdownRow{}
	}
	// The outcome filter is left out: a rate over only ok or only invalid answers says nothing.
	tf := callFilter{task: f.task, model: f.model}
	tw, targs := tf.where()
	var counts []struct {
		Task    string
		Answers int64
		Invalid int64
	}
	if err := db.Raw(`SELECT task, count(*) AS answers, count(*) FILTER (WHERE outcome = 'invalid') AS invalid
		FROM ai_calls WHERE ended_at >= ? AND ended_at < ? AND outcome IN ('ok', 'invalid')`+tw+` GROUP BY task`,
		append([]any{rg.from, rg.to}, targs...)...).Scan(&counts).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	rates := []invalidRate{}
	for _, t := range usageTasks {
		for _, c := range counts {
			if c.Task == t && c.Answers > 0 {
				r := math.Round(float64(c.Invalid)/float64(c.Answers)*1000) / 1000
				rates = append(rates, invalidRate{Task: t, Answers: c.Answers, Invalid: c.Invalid, Rate: &r})
			}
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"range": rg.name, "bucket": rg.bucket, "totals": totals,
		"budget": budget, "limits": limits, "tasks": usageTasks, "series": series, "breakdown": breakdown,
		"invalidRates": rates})
}

type callErrorView struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type callView struct {
	ID                uuid.UUID      `json:"id"`
	JobID             *uuid.UUID     `json:"jobId"`
	JobKind           string         `json:"jobKind"`
	Task              string         `json:"task"`
	Attempt           int            `json:"attempt"`
	Provider          string         `json:"provider"`
	Protocol          string         `json:"protocol"`
	Model             string         `json:"model"`
	ProviderModel     string         `json:"providerModel"`
	StartedAt         time.Time      `json:"startedAt"`
	EndedAt           *time.Time     `json:"endedAt"`
	LatencyMs         *int           `json:"latencyMs"`
	InputTokens       int            `json:"inputTokens"`
	CachedInputTokens int            `json:"cachedInputTokens"`
	OutputTokens      int            `json:"outputTokens"`
	ReasoningTokens   int            `json:"reasoningTokens"`
	CostUSD           float64        `json:"costUsd"`
	CostSource        string         `json:"costSource"`
	Outcome           *string        `json:"outcome"` // null while in flight
	Error             *callErrorView `json:"error"`
	FinishReason      *string        `json:"finishReason"` // the provider's reason; null without an answer
}

// callRow is an ai_calls row as read.
type callRow struct {
	ID                uuid.UUID
	JobID             *uuid.UUID
	JobKind           string
	Task              string
	Attempt           int
	Provider          string
	Protocol          string
	Model             string
	ProviderModel     string
	StartedAt         time.Time
	EndedAt           *time.Time
	LatencyMs         *int
	InputTokens       int
	CachedInputTokens int
	OutputTokens      int
	ReasoningTokens   int
	CostUSD           float64
	CostSource        string
	Outcome           *string
	ErrorCode         *string
	ErrorMessage      *string
	FinishReason      *string
}

// Calls: GET /api/v1/admin/ai/calls?range=&task=&model=&outcome=&job=&offset=&limit=, newest first.
func (s *Service) Calls(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, ok := parseFilter(w, r)
	if !ok {
		return
	}
	where, args := "TRUE", []any{}
	if v := q.Get("range"); v != "" {
		rg, ok := parseRange(v, "", s.now())
		if !ok {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "range must be today, 7d, 30d or month")
			return
		}
		where += " AND started_at >= ? AND started_at < ?"
		args = append(args, rg.from, rg.to)
	}
	if v := q.Get("job"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "job must be a UUID")
			return
		}
		where += " AND job_id = ?"
		args = append(args, id)
	}
	offset, limit := 0, 20
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "offset must be a non-negative integer")
			return
		}
		offset = n
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 100 {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "limit must be an integer from 1 to 100")
			return
		}
		limit = n
	}
	fw, fargs := f.where()
	where += fw
	args = append(args, fargs...)
	ctx := r.Context()
	db := s.DB.WithContext(ctx)
	var total int64
	if err := db.Raw(`SELECT count(*) FROM ai_calls WHERE `+where, args...).Scan(&total).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	var rows []callRow
	if err := db.Raw(`SELECT id, job_id, job_kind, task, attempt, provider, protocol, model, provider_model,
		started_at, ended_at, latency_ms, input_tokens, cached_input_tokens, output_tokens, reasoning_tokens,
		cost_usd::float8 AS cost_usd, cost_source, outcome, error_code, error_message, finish_reason
		FROM ai_calls WHERE `+where+` ORDER BY started_at DESC, id DESC OFFSET ? LIMIT ?`,
		append(args, offset, limit)...).Scan(&rows).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	out := make([]callView, 0, len(rows))
	for _, c := range rows {
		cv := callView{ID: c.ID, JobID: c.JobID, JobKind: c.JobKind, Task: c.Task, Attempt: c.Attempt, Provider: c.Provider,
			Protocol: c.Protocol, Model: c.Model, ProviderModel: c.ProviderModel, StartedAt: c.StartedAt.UTC(),
			EndedAt: c.EndedAt, LatencyMs: c.LatencyMs, InputTokens: c.InputTokens, CachedInputTokens: c.CachedInputTokens,
			OutputTokens: c.OutputTokens, ReasoningTokens: c.ReasoningTokens, CostUSD: round4(c.CostUSD),
			CostSource: c.CostSource, Outcome: c.Outcome, FinishReason: c.FinishReason}
		if cv.EndedAt != nil {
			t := cv.EndedAt.UTC()
			cv.EndedAt = &t
		}
		if c.ErrorCode != nil {
			m := ""
			if c.ErrorMessage != nil {
				m = *c.ErrorMessage
			}
			cv.Error = &callErrorView{Code: *c.ErrorCode, Message: m}
		}
		out = append(out, cv)
	}
	var next *int
	if int64(offset+len(rows)) < total {
		n := offset + len(rows)
		next = &n
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"calls": out, "total": total, "nextOffset": next})
}
