package ai

import (
	"fmt"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// The usage report and the calls list (ai-usage-limits design.md Decision 9). Written for the
// no-testing run: compiled by go vet, not run.

func TestParseRangeBuckets(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		v       string
		n       int
		bucket  string
		first   time.Time
		invalid bool
	}{
		{"", 30, "day", time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC), false},
		{"30d", 30, "day", time.Date(2026, 10, 30, 0, 0, 0, 0, time.UTC), false},
		{"7d", 7, "day", time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC), false},
		{"today", 24, "hour", time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC), false},
		{"month", 28, "day", time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), false},
		{"year", 0, "", time.Time{}, true},
	} {
		r, ok := parseRange(tc.v, "30d", budgetNow)
		if ok == tc.invalid {
			t.Fatalf("%q: ok %v", tc.v, ok)
		}
		if tc.invalid {
			continue
		}
		if len(r.buckets) != tc.n || r.bucket != tc.bucket || !r.buckets[0].Equal(tc.first) ||
			!r.to.Equal(time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("%q: %d %s %v %v", tc.v, len(r.buckets), r.bucket, r.buckets[0], r.to)
		}
	}
	if r, _ := parseRange("today", "", budgetNow); !r.buckets[23].Equal(time.Date(2026, 11, 28, 23, 0, 0, 0, time.UTC)) {
		t.Fatal(r.buckets[23])
	}
}

type usageResp struct {
	Range  string
	Bucket string
	Totals map[string]usageTotals
	Budget struct {
		WarnPercent int
		Daily       capView
		Monthly     capView
		Exhausted   *string
	}
	Limits       struct{ CallsPerMinute, CallsLastMinute, CallsPerJob int }
	Tasks        []string
	Series       []seriesBucket
	Breakdown    []breakdownRow
	InvalidRates []invalidRate
}

func TestUsageReport(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	s.Now = func() time.Time { return budgetNow }
	admin := createUser(t, s.DB, identity.RoleAdmin)
	insertCall(t, s, nil, TaskReview, 0.5, budgetNow.Add(-time.Hour))     // today 11:00
	insertCall(t, s, nil, TaskRepair, 0.25, budgetNow.Add(-2*time.Hour))  // today 10:00
	insertCall(t, s, nil, TaskReview, 1, budgetNow.AddDate(0, 0, -3))     // this week
	insertCall(t, s, nil, TaskKataCheck, 2, budgetNow.AddDate(0, 0, -20)) // this month
	insertCall(t, s, nil, TaskReview, 4, budgetNow.AddDate(0, 0, -40))    // outside every range
	s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, started_at)
		VALUES (gen_random_uuid(), 'review', 'review', 1, 'qwen3:4b', ?)`, budgetNow) // in flight: not counted

	u := decode[usageResp](t, serve(s, admin, "GET", "/api/v1/admin/ai/usage", ""))
	if u.Range != "30d" || u.Bucket != "day" || len(u.Series) != 30 || len(u.Tasks) != 6 {
		t.Fatalf("%s %s %d %d", u.Range, u.Bucket, len(u.Series), len(u.Tasks))
	}
	if u.Totals["today"].Calls != 2 || u.Totals["today"].CostUSD != 0.75 || u.Totals["last7Days"].Calls != 3 ||
		u.Totals["month"].Calls != 4 || u.Totals["month"].CostUSD != 3.75 {
		t.Fatalf("%+v", u.Totals)
	}
	if last := u.Series[29]; last.ByTask["review"].CostUSD != 0.5 || last.ByTask["repair"].Calls != 1 {
		t.Fatalf("%+v", last)
	}
	if u.Budget.Daily.CapUSD != nil || u.Budget.Daily.State != "ok" || u.Budget.Exhausted != nil || u.Limits.CallsPerMinute != 20 {
		t.Fatalf("%+v %+v", u.Budget, u.Limits)
	}
	if len(u.Breakdown) != 3 || u.Breakdown[0].Task != TaskKataCheck { // sorted by cost
		t.Fatalf("%+v", u.Breakdown)
	}
	// Invalid rate per task over the answers (ok or invalid) of the range: one of the two reviews of the
	// month was invalid; an error is no answer.
	inv := insertCall(t, s, nil, TaskReview, 0.1, budgetNow.Add(-30*time.Minute))
	s.DB.Exec(`UPDATE ai_calls SET outcome = 'invalid', error_code = 'invalid_output' WHERE id = ?`, inv)
	errCall := insertCall(t, s, nil, TaskReview, 0, budgetNow.Add(-20*time.Minute))
	s.DB.Exec(`UPDATE ai_calls SET outcome = 'error', error_code = 'provider_server' WHERE id = ?`, errCall)
	u = decode[usageResp](t, serve(s, admin, "GET", "/api/v1/admin/ai/usage?range=7d", ""))
	if len(u.InvalidRates) == 0 || u.InvalidRates[0].Task != TaskReview || u.InvalidRates[0].Answers != 3 ||
		u.InvalidRates[0].Invalid != 1 || *u.InvalidRates[0].Rate != 0.333 {
		t.Fatalf("%+v", u.InvalidRates)
	}
	s.DB.Exec(`DELETE FROM ai_calls WHERE id IN (?, ?)`, inv, errCall)

	// Filters apply to series and breakdown, not to totals.
	u = decode[usageResp](t, serve(s, admin, "GET", "/api/v1/admin/ai/usage?range=today&task=repair", ""))
	if len(u.Series) != 24 || u.Bucket != "hour" || u.Totals["today"].Calls != 2 || len(u.Breakdown) != 1 ||
		u.Series[10].ByTask["repair"].Calls != 1 || len(u.Series[11].ByTask) != 0 {
		t.Fatalf("%+v", u)
	}
	for _, q := range []string{"range=year", "task=everything", "outcome=maybe", "range=7d&outcome=ok&task=x"} {
		wantCode(t, serve(s, admin, "GET", "/api/v1/admin/ai/usage?"+q, ""), 400, "bad_request")
	}
	wantCode(t, serve(s, createUser(t, s.DB, identity.RoleUser), "GET", "/api/v1/admin/ai/usage", ""), 403, "forbidden")
}

type callsResp struct {
	Calls      []callView
	Total      int
	NextOffset *int
}

func TestCallsPaging(t *testing.T) {
	t.Parallel()
	registerTestKinds()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	configure(t, s, admin, "")
	j := enqueue(t, s, kindFail, nil, "x")
	for i := range 24 {
		insertCall(t, s, nil, TaskReview, 0.01, time.Now().Add(-time.Duration(i+1)*time.Minute))
	}
	insertCall(t, s, &j.ID, TaskRepair, 0.01, time.Now().Add(-time.Hour))
	s.DB.Exec(`INSERT INTO ai_calls (id, job_kind, task, attempt, model, started_at)
		VALUES (gen_random_uuid(), 'review', 'review', 1, 'qwen3:4b', now())`) // in flight: listed

	page := decode[callsResp](t, serve(s, admin, "GET", "/api/v1/admin/ai/calls?limit=20", ""))
	if page.Total != 26 || len(page.Calls) != 20 || *page.NextOffset != 20 || page.Calls[0].Outcome != nil || page.Calls[0].EndedAt != nil {
		t.Fatalf("%d %d %v", page.Total, len(page.Calls), page.NextOffset)
	}
	page = decode[callsResp](t, serve(s, admin, "GET", "/api/v1/admin/ai/calls?offset=20&limit=20", ""))
	if len(page.Calls) != 6 || page.NextOffset != nil {
		t.Fatalf("%d %v", len(page.Calls), page.NextOffset)
	}
	page = decode[callsResp](t, serve(s, admin, "GET", fmt.Sprintf("/api/v1/admin/ai/calls?job=%s&range=7d&task=repair&outcome=ok", j.ID), ""))
	if page.Total != 1 || page.Calls[0].Task != TaskRepair || *page.Calls[0].JobID != j.ID {
		t.Fatalf("%+v", page)
	}
	for _, q := range []string{"job=nope", "limit=101", "limit=0", "offset=-1", "range=week", "outcome=fine"} {
		wantCode(t, serve(s, admin, "GET", "/api/v1/admin/ai/calls?"+q, ""), 400, "bad_request")
	}
}
