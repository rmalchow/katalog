package ai

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// --- response shapes (ai-provider design.md Decision 9) ---

type apiKeyView struct {
	Set       bool       `json:"set"`
	Source    *string    `json:"source"`
	Last4     *string    `json:"last4"`
	UpdatedAt *time.Time `json:"updatedAt"`
	UpdatedBy *string    `json:"updatedBy"`
	Readable  bool       `json:"readable"`
}

type spendView struct {
	Month   string   `json:"month"`
	USD     float64  `json:"usd"`
	CapUSD  *float64 `json:"capUsd"`
	Percent *float64 `json:"percent"`
}

type jobCounts struct {
	Queued  int64 `json:"queued"`
	Running int64 `json:"running"`
	Done    int64 `json:"done"`
	Failed  int64 `json:"failed"`
}

type breakerView struct {
	State     string     `json:"state"` // closed | open
	OpenUntil *time.Time `json:"openUntil"`
}

type errorView struct {
	At      time.Time `json:"at"`
	Code    string    `json:"code"`
	Message string    `json:"message"`
}

type daySpendView struct {
	Day     string   `json:"day"`
	USD     float64  `json:"usd"`
	CapUSD  *float64 `json:"capUsd"`
	Percent *float64 `json:"percent"`
}

type statusView struct {
	State     string       `json:"state"` // off | ready | not_ready
	Problems  []string     `json:"problems"`
	Spend     spendView    `json:"spend"`
	DaySpend  daySpendView `json:"daySpend"`
	Jobs24h   jobCounts    `json:"jobs24h"`
	Breaker   breakerView  `json:"breaker"`
	LastError *errorView   `json:"lastError"`
}

type adminView struct {
	Settings            Settings   `json:"settings"`
	DerivedProviderName string     `json:"derivedProviderName"`
	Locked              []string   `json:"locked"`
	APIKey              apiKeyView `json:"apiKey"`
	SecretsKey          bool       `json:"secretsKey"`
	Version             int64      `json:"version"`
	Status              statusView `json:"status"`
}

func strp(s string) *string { return &s }

// round4 rounds an amount to the 4 decimals of the responses (ai-usage-limits Decision 9).
func round4(f float64) float64 { return math.Round(f*1e4) / 1e4 }

// percent is spend of capUSD in percent with one decimal; nil without a cap.
func percent(spend float64, capUSD *float64) *float64 {
	if capUSD == nil {
		return nil
	}
	p := math.Round(spend/(*capUSD)*1000) / 10
	return &p
}

func (s *Service) adminView(ctx context.Context) (adminView, error) {
	av, _, err := s.adminViewState(ctx)
	return av, err
}

// adminViewState is adminView with the budget state it was built from.
func (s *Service) adminViewState(ctx context.Context) (adminView, BudgetState, error) {
	v, err := s.read(ctx, s.DB, false)
	if err != nil {
		return adminView{}, BudgetState{}, err
	}
	out := adminView{Settings: v.eff, DerivedProviderName: v.eff.DerivedProviderName(), Locked: v.locked,
		SecretsKey: s.SecretsKey != nil, Version: v.st.Version, APIKey: apiKeyView{Readable: true}}
	switch v.source {
	case sourceEnvironment:
		out.APIKey.Set, out.APIKey.Source = true, strp(sourceEnvironment)
	case sourceStored:
		k := v.st.Key
		out.APIKey = apiKeyView{Set: true, Source: strp(sourceStored), Last4: strp(k.Last4), UpdatedAt: k.UpdatedAt,
			UpdatedBy: k.ByHandle, Readable: v.readable}
	}

	bs, err := s.budgetState(ctx, s.DB, v.eff)
	if err != nil {
		return adminView{}, BudgetState{}, err
	}
	st := &out.Status
	st.Spend = spendView{Month: bs.Month.Format("2006-01"), USD: round4(bs.MonthSpend), CapUSD: bs.MonthlyCap,
		Percent: percent(bs.MonthSpend, bs.MonthlyCap)}
	st.DaySpend = daySpendView{Day: bs.Day.Format("2006-01-02"), USD: round4(bs.DaySpend), CapUSD: bs.DailyCap,
		Percent: percent(bs.DaySpend, bs.DailyCap)}
	st.Problems = v.problems(bs)
	switch {
	case v.eff.Provider == "off":
		st.State = "off"
	case len(st.Problems) > 0:
		st.State = "not_ready"
	default:
		st.State = "ready"
	}
	var counts []struct {
		State string
		N     int64
	}
	if err := s.DB.WithContext(ctx).Raw(`SELECT state, count(*) AS n FROM ai_jobs
		WHERE created_at > now() - interval '24 hours' OR state IN ('queued', 'running') GROUP BY state`).Scan(&counts).Error; err != nil {
		return adminView{}, BudgetState{}, err
	}
	for _, c := range counts {
		switch c.State {
		case "queued":
			st.Jobs24h.Queued = c.N
		case "running":
			st.Jobs24h.Running = c.N
		case "done":
			st.Jobs24h.Done = c.N
		case "failed":
			st.Jobs24h.Failed = c.N
		}
	}
	ps, open, err := readProviderState(ctx, s.DB)
	if err != nil {
		return adminView{}, BudgetState{}, err
	}
	st.Breaker = breakerView{State: "closed"}
	if open {
		st.Breaker = breakerView{State: "open", OpenUntil: ps.OpenUntil}
	}
	if ps.LastErrorAt != nil && ps.LastErrorCode != nil {
		msg := ""
		if ps.LastErrorMessage != nil {
			msg = *ps.LastErrorMessage
		}
		st.LastError = &errorView{At: ps.LastErrorAt.UTC(), Code: *ps.LastErrorCode, Message: msg}
	}
	return out, bs, nil
}

// --- request shapes ---

// optFloat tells an absent field from an explicit null.
type optFloat struct {
	set bool
	v   *float64
}

func (o *optFloat) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		o.v = nil
		return nil
	}
	var f float64
	if err := json.Unmarshal(b, &f); err != nil {
		return errors.New("budget amounts must be a number or null")
	}
	o.v = &f
	return nil
}

// optString tells an absent field from a present one; null reads as "".
type optString struct {
	set bool
	v   string
}

func (o *optString) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		o.v = ""
		return nil
	}
	if err := json.Unmarshal(b, &o.v); err != nil {
		return errors.New("escalation models must be a string or null")
	}
	return nil
}

// patchBody is any subset of the settings plus a new key: arrays and prices replace wholesale,
// limits and budget merge per key.
type patchBody struct {
	Provider     *string `json:"provider"`
	ProviderName *string `json:"providerName"`
	BaseURL      *string `json:"baseUrl"`
	Models       *struct {
		Review    *[]string `json:"review"`
		KataCheck *[]string `json:"kataCheck"`
	} `json:"models"`
	// Escalation merges per key; null or "" switches a task's escalation off.
	Escalation *struct {
		Review    optString `json:"review"`
		KataCheck optString `json:"kataCheck"`
	} `json:"escalation"`
	Prices         *map[string]Price `json:"prices"`
	DataPolicy     *string           `json:"dataPolicy"`
	TimeoutSeconds *int              `json:"timeoutSeconds"`
	MaxInputTokens *int              `json:"maxInputTokens"`
	ReviewMode     *string           `json:"reviewMode"`
	KataChecks     *bool             `json:"kataChecks"`
	Limits         *struct {
		ReviewsPerUserPerDay  *int `json:"reviewsPerUserPerDay"`
		ReviewsPerSubmission  *int `json:"reviewsPerSubmission"`
		ChecksPerAuthorPerDay *int `json:"checksPerAuthorPerDay"`
		CallsPerMinute        *int `json:"callsPerMinute"`
		CallsPerJob           *int `json:"callsPerJob"`
	} `json:"limits"`
	Budget *struct {
		MonthlyUSD  optFloat `json:"monthlyUsd"`
		DailyUSD    optFloat `json:"dailyUsd"`
		WarnPercent *int     `json:"warnPercent"`
	} `json:"budget"`
	Batch *struct {
		KataCheck *string `json:"kataCheck"`
	} `json:"batch"`
	UncheckedPublish *string `json:"uncheckedPublish"`
	APIKey           *string `json:"apiKey"`
}

// apply returns st with the body's fields and the JSON paths the body names.
func (p patchBody) apply(st Settings) (Settings, []string) {
	var paths []string
	set := func(cond bool, path string, f func()) {
		if cond {
			paths = append(paths, path)
			f()
		}
	}
	set(p.Provider != nil, "provider", func() { st.Provider = *p.Provider })
	set(p.ProviderName != nil, "providerName", func() { st.ProviderName = *p.ProviderName })
	set(p.BaseURL != nil, "baseUrl", func() { st.BaseURL = *p.BaseURL })
	if m := p.Models; m != nil {
		set(m.Review != nil, "models.review", func() { st.Models.Review = append([]string{}, *m.Review...) })
		set(m.KataCheck != nil, "models.kataCheck", func() { st.Models.KataCheck = append([]string{}, *m.KataCheck...) })
	}
	if e := p.Escalation; e != nil {
		set(e.Review.set, "escalation.review", func() { st.Escalation.Review = e.Review.v })
		set(e.KataCheck.set, "escalation.kataCheck", func() { st.Escalation.KataCheck = e.KataCheck.v })
	}
	set(p.Prices != nil, "prices", func() { st.Prices = *p.Prices })
	set(p.DataPolicy != nil, "dataPolicy", func() { st.DataPolicy = *p.DataPolicy })
	set(p.TimeoutSeconds != nil, "timeoutSeconds", func() { st.TimeoutSeconds = *p.TimeoutSeconds })
	set(p.MaxInputTokens != nil, "maxInputTokens", func() { st.MaxInputTokens = *p.MaxInputTokens })
	set(p.ReviewMode != nil, "reviewMode", func() { st.ReviewMode = *p.ReviewMode })
	set(p.KataChecks != nil, "kataChecks", func() { st.KataChecks = *p.KataChecks })
	if l := p.Limits; l != nil {
		set(l.ReviewsPerUserPerDay != nil, "limits.reviewsPerUserPerDay", func() { st.Limits.ReviewsPerUserPerDay = *l.ReviewsPerUserPerDay })
		set(l.ReviewsPerSubmission != nil, "limits.reviewsPerSubmission", func() { st.Limits.ReviewsPerSubmission = *l.ReviewsPerSubmission })
		set(l.ChecksPerAuthorPerDay != nil, "limits.checksPerAuthorPerDay", func() { st.Limits.ChecksPerAuthorPerDay = *l.ChecksPerAuthorPerDay })
		set(l.CallsPerMinute != nil, "limits.callsPerMinute", func() { st.Limits.CallsPerMinute = *l.CallsPerMinute })
		set(l.CallsPerJob != nil, "limits.callsPerJob", func() { st.Limits.CallsPerJob = *l.CallsPerJob })
	}
	if b := p.Budget; b != nil {
		set(b.MonthlyUSD.set, "budget.monthlyUsd", func() { st.Budget.MonthlyUSD = b.MonthlyUSD.v })
		set(b.DailyUSD.set, "budget.dailyUsd", func() { st.Budget.DailyUSD = b.DailyUSD.v })
		set(b.WarnPercent != nil, "budget.warnPercent", func() { st.Budget.WarnPercent = *b.WarnPercent })
	}
	set(p.UncheckedPublish != nil, "uncheckedPublish", func() { st.UncheckedPublish = *p.UncheckedPublish })
	if b := p.Batch; b != nil {
		set(b.KataCheck != nil, "batch.kataCheck", func() { st.Batch.KataCheck = *b.KataCheck })
	}
	if p.APIKey != nil {
		paths = append(paths, "apiKey")
	}
	return st.normalized(), paths
}

// rawInvalid lists the paths whose values normalized() would hide: a call limit of 0 would become the
// default instead of being refused.
func (p patchBody) rawInvalid() []string {
	var bad []string
	if l := p.Limits; l != nil {
		if l.CallsPerMinute != nil && (*l.CallsPerMinute < 1 || *l.CallsPerMinute > 600) {
			bad = append(bad, "limits.callsPerMinute")
		}
		if l.CallsPerJob != nil && (*l.CallsPerJob < 1 || *l.CallsPerJob > 100) {
			bad = append(bad, "limits.callsPerJob")
		}
	}
	return bad
}

// invalid is Validate plus the body's own range checks, without duplicates.
func (p patchBody) invalid(eff Settings, keySet bool) []string {
	bad := Validate(eff, keySet)
	for _, r := range p.rawInvalid() {
		if !in(r, bad...) {
			bad = append(bad, r)
		}
	}
	return bad
}

// readPatch decodes and shape-checks a PATCH or test body; false means a 400 was written.
func readPatch(w http.ResponseWriter, r *http.Request) (patchBody, bool) {
	var p patchBody
	if err := httpx.ReadJSON(w, r, &p); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return p, false
	}
	if p.APIKey != nil && (*p.APIKey == "" || len(*p.APIKey) > 500) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "apiKey must be 1 to 500 characters")
		return p, false
	}
	return p, true
}

// lockedPaths returns the named paths that are set by environment.
func lockedPaths(v view, paths []string) []string {
	var out []string
	for _, p := range paths {
		if v.isLocked(p) {
			out = append(out, p)
		}
	}
	return out
}

type httpError struct {
	status     int
	code, msg  string
	fields     []string
	withFields bool
}

func (e *httpError) Error() string { return e.msg }

func writeErr(w http.ResponseWriter, err error) {
	var he *httpError
	if errors.As(err, &he) {
		if he.withFields {
			httpx.ErrorFields(w, he.status, he.code, he.msg, he.fields)
		} else {
			httpx.Error(w, he.status, he.code, he.msg)
		}
		return
	}
	httpx.Internal(w, err)
}

func errLocked(fields []string) error {
	return &httpError{http.StatusConflict, "set_by_environment", "these settings are set by environment variables", fields, true}
}

func errInvalid(fields []string) error {
	return &httpError{http.StatusBadRequest, "invalid_settings", "the AI settings are inconsistent", fields, true}
}

// keyDisplay is the history value of a stored key.
func keyDisplay(last4 string, set bool) any {
	if !set {
		return nil
	}
	return "…" + last4
}

// --- handlers ---

// Get: GET /api/v1/admin/ai.
func (s *Service) Get(w http.ResponseWriter, r *http.Request) {
	out, err := s.adminView(r.Context())
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// Patch: PATCH /api/v1/admin/ai.
func (s *Service) Patch(w http.ResponseWriter, r *http.Request) {
	p, ok := readPatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	actor, _ := identity.UserFrom(ctx)
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		v, err := s.read(ctx, tx, true)
		if err != nil {
			return err
		}
		next, paths := p.apply(v.st.Settings)
		if l := lockedPaths(v, paths); len(l) > 0 {
			return errLocked(l)
		}
		if p.APIKey != nil && s.SecretsKey == nil {
			return &httpError{status: http.StatusConflict, code: "secrets_key_missing",
				msg: "set KATALOG_SECRETS_KEY to store a provider key"}
		}
		eff, _ := merge(next, s.Env)
		if bad := p.invalid(eff, v.keySet() || p.APIKey != nil); len(bad) > 0 {
			return errInvalid(bad)
		}
		ch := changes(v.st.Settings, next)
		if len(ch) > 0 {
			if err := writeSettings(ctx, tx, next); err != nil {
				return err
			}
		}
		if p.APIKey != nil {
			sealed, err := Seal(s.SecretsKey, []byte(*p.APIKey))
			if err != nil {
				return err
			}
			l4 := last4(*p.APIKey)
			bump := "ai_settings_version + 1"
			if len(ch) > 0 {
				bump = "ai_settings_version" // writeSettings bumped it already
			}
			if err := tx.Exec(`UPDATE instance_settings SET ai_key_ciphertext = ?, ai_key_last4 = ?, ai_key_updated_at = now(),
				ai_key_updated_by = ?, ai_settings_version = `+bump, sealed, l4, actor.ID).Error; err != nil {
				return err
			}
			ch = append(ch, instance.Change{Field: "ai.apiKey", Old: keyDisplay(v.st.Key.Last4, v.st.Key.Ciphertext != nil),
				New: keyDisplay(l4, true)})
		}
		if len(ch) == 0 {
			return nil
		}
		ver, err := readVersion(ctx, tx)
		if err != nil {
			return err
		}
		if err := resetBreaker(ctx, tx, ver); err != nil {
			return err
		}
		return instance.Record(ctx, tx, actor.ID, actor.Handle, ch)
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	s.Poke() // waiting jobs may be claimable now (raised cap, provider configured)
	s.Get(w, r)
}

// DeleteKey: DELETE /api/v1/admin/ai/key.
func (s *Service) DeleteKey(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor, _ := identity.UserFrom(ctx)
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		v, err := s.read(ctx, tx, true)
		if err != nil {
			return err
		}
		if v.isLocked("apiKey") {
			return errLocked([]string{"apiKey"})
		}
		if v.st.Key.Ciphertext == nil {
			return nil
		}
		if err := tx.Exec(`UPDATE instance_settings SET ai_key_ciphertext = NULL, ai_key_last4 = '', ai_key_updated_at = NULL,
			ai_key_updated_by = NULL, ai_settings_version = ai_settings_version + 1`).Error; err != nil {
			return err
		}
		if err := resetBreaker(ctx, tx, v.st.Version+1); err != nil {
			return err
		}
		return instance.Record(ctx, tx, actor.ID, actor.Handle, []instance.Change{
			{Field: "ai.apiKey", Old: keyDisplay(v.st.Key.Last4, true), New: nil}})
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	s.Get(w, r)
}

// testSchema and testSystem are the minimal request of Test connection.
var testSchema = json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false}`)

const testSystem = `Reply with the JSON object {"ok": true}.`

type testError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type testResult struct {
	Task      string     `json:"task"` // review | kataCheck
	Model     string     `json:"model"`
	OK        bool       `json:"ok"`
	UsedModel *string    `json:"usedModel"`
	LatencyMs int64      `json:"latencyMs"`
	Error     *testError `json:"error"`
}

// Test: POST /api/v1/admin/ai/test. The body's (unsaved) values are merged over the effective
// settings; every configured model is called once, synchronously, bypassing the breaker, and
// recorded as a job of kind test.
func (s *Service) Test(w http.ResponseWriter, r *http.Request) {
	p, ok := readPatch(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	actor, _ := identity.UserFrom(ctx)
	v, err := s.read(ctx, s.DB, false)
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	next, paths := p.apply(v.st.Settings)
	if l := lockedPaths(v, paths); len(l) > 0 {
		writeErr(w, errLocked(l))
		return
	}
	eff, _ := merge(next, s.Env)
	eff = eff.normalized()
	if bad := p.invalid(eff, v.keySet() || p.APIKey != nil); len(bad) > 0 {
		writeErr(w, errInvalid(bad))
		return
	}
	if eff.Provider == "off" {
		httpx.Error(w, http.StatusConflict, "ai_off", "choose a provider first")
		return
	}
	key := v.key
	if p.APIKey != nil {
		key = secret(*p.APIKey)
	}
	prov := s.NewProvider(eff, key.reveal())

	type target struct{ task, model string }
	var targets []target
	seen := map[string]bool{}
	for _, t := range []struct {
		task   string
		models []string
	}{{"review", eff.Models.Review}, {"kataCheck", eff.Models.KataCheck},
		// The escalation models are configured models too (review-escalation Decision 9).
		{"review", []string{eff.Escalation.Review}}, {"kataCheck", []string{eff.Escalation.KataCheck}}} {
		for _, m := range t.models {
			if m != "" && !seen[m] {
				seen[m] = true
				targets = append(targets, target{t.task, m})
			}
		}
	}
	results := make([]testResult, 0, len(targets))
	for _, t := range targets {
		// The test job exists before the call, so the call has a job and a lease to check (Decision 8).
		job, err := s.startTest(ctx, actor.ID, v.st.Version, eff, t.model)
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		g := &dbGate{s: s, job: job.ID, tries: job.Tries, jobKind: KindTest, task: TaskTest, protocol: eff.Provider,
			provider: eff.ProviderDisplayName(), version: v.st.Version, eff: eff, budget: v.eff,
			opts: gateOpts{ExemptBudget: true, MaxWait: testGateWait}}
		start := time.Now()
		ch := provider.Chain{Provider: prov, Models: []string{t.model}, Timeout: time.Duration(eff.TimeoutSeconds) * time.Second,
			Tries: 1, Sleep: s.Sleep, Gate: g}
		res, err := ch.Run(ctx, provider.Request{Task: provider.TaskTest, System: testSystem, Volatile: "Reply now.",
			SchemaName: "katalog_test", Schema: testSchema, MaxOutputTokens: 64}, nil)
		tr := testResult{Task: t.task, Model: t.model, LatencyMs: time.Since(start).Milliseconds()}
		var code, msg *string
		if err == nil {
			tr.OK, tr.UsedModel = true, strp(res.Model)
		} else {
			c, m := errorCode(err)
			m = provider.Redact(m, key.reveal())
			tr.Error = &testError{c, m}
			code, msg = &c, &m
		}
		results = append(results, tr)
		if err := s.finishTest(context.WithoutCancel(ctx), job.ID, t.model, tr, code, msg); err != nil {
			httpx.Internal(w, err)
			return
		}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"results": results})
}

// startTest inserts the running test job of one Test connection call (Decision 8 of ai-usage-limits).
func (s *Service) startTest(ctx context.Context, user uuid.UUID, version int64, eff Settings, model string) (Job, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return Job{}, err
	}
	var j Job
	err = s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`INSERT INTO ai_jobs (id, kind, user_id, state, tries, run_after, lease_until, settings_version,
				model, created_at, started_at)
			VALUES (?, ?, ?, 'running', 1, now(), now() + make_interval(secs => ?), ?, ?, now(), now())`,
			id, KindTest, user, eff.TimeoutSeconds+60, version, model).Error; err != nil {
			return err
		}
		var err error
		if j, err = getJob(ctx, tx, id); err != nil {
			return err
		}
		return publishJob(ctx, tx, j)
	})
	return j, err
}

// finishTest finishes a test job with the totals of its calls in the ledger (its cost counts).
func (s *Service) finishTest(ctx context.Context, id uuid.UUID, model string, tr testResult, code, msg *string) error {
	used := model
	if tr.UsedModel != nil {
		used = *tr.UsedModel
	}
	state := "done"
	if !tr.OK {
		state = "failed"
	}
	result, _ := json.Marshal(map[string]any{"ok": tr.OK, "latencyMs": tr.LatencyMs})
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec(`UPDATE ai_jobs SET state = ?, result = ?::jsonb, model = ?, finished_at = now(), lease_until = NULL,
			`+jobTotalsSQL+`, error_code = ?, error_message = ? FROM `+jobTotalsFrom+` WHERE ai_jobs.id = ?`,
			state, string(result), used, code, msg, id, id).Error; err != nil {
			return err
		}
		j, err := getJob(ctx, tx, id)
		if err != nil {
			return err
		}
		return publishJob(ctx, tx, j)
	})
}

type jobView struct {
	ID              uuid.UUID   `json:"id"`
	Kind            string      `json:"kind"`
	State           string      `json:"state"`
	Subject         subjectView `json:"subject"`
	User            *userRef    `json:"user"`
	Tries           int         `json:"tries"`
	Model           string      `json:"model"`
	SettingsVersion *int64      `json:"settingsVersion"`
	Usage           usageView   `json:"usage"`
	CostUSD         float64     `json:"costUsd"`
	CostSource      string      `json:"costSource"`
	Error           *testError  `json:"error"`
	CreatedAt       time.Time   `json:"createdAt"`
	StartedAt       *time.Time  `json:"startedAt"`
	FinishedAt      *time.Time  `json:"finishedAt"`
	Batch           bool        `json:"batch"` // sent, or to be sent, through a batch interface
	Calls           int         `json:"calls"` // model calls in the ledger (ai-usage-limits Decision 3)
}

type subjectView struct {
	Type *string    `json:"type"`
	ID   *uuid.UUID `json:"id"`
}

type userRef struct {
	ID     uuid.UUID `json:"id"`
	Handle string    `json:"handle"`
}

type usageView struct {
	Input       int `json:"input"`
	CachedInput int `json:"cachedInput"`
	Output      int `json:"output"`
}

// Jobs: GET /api/v1/admin/ai/jobs?state=&kind=&offset=&limit=, newest first.
func (s *Service) Jobs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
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
	where, args := "TRUE", []any{}
	if st := q.Get("state"); st != "" {
		if !in(st, "queued", "running", "done", "failed", "cancelled") {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "state must be queued, running, done, failed or cancelled")
			return
		}
		where += " AND j.state = ?"
		args = append(args, st)
	}
	if k := q.Get("kind"); k != "" {
		where += " AND j.kind = ?"
		args = append(args, k)
	}
	ctx := r.Context()
	var total int64
	if err := s.DB.WithContext(ctx).Raw(`SELECT count(*) FROM ai_jobs j WHERE `+where, args...).Scan(&total).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	var rows []struct {
		Row    jobRow `gorm:"embedded"` // named: gorm skips an embedded unexported struct
		Handle *string
		Calls  int
	}
	if err := s.DB.WithContext(ctx).Raw(`SELECT x.*, u.handle,
		(SELECT count(*) FROM ai_calls c WHERE c.job_id = x.id) AS calls FROM (`+selectJob+` WHERE `+where+
		` ORDER BY j.created_at DESC, j.id DESC OFFSET ? LIMIT ?) x LEFT JOIN users u ON u.id = x.user_id
		ORDER BY x.created_at DESC, x.id DESC`, append(args, offset, limit)...).Scan(&rows).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	out := make([]jobView, 0, len(rows))
	for _, row := range rows {
		j := row.Row.job()
		jv := jobView{ID: j.ID, Kind: j.Kind, State: j.State, Subject: subjectView{j.SubjectType, j.SubjectID},
			Tries: j.Tries, Model: j.Model, SettingsVersion: j.SettingsVersion,
			Usage:   usageView{j.InputTokens, j.CachedInputTokens, j.OutputTokens},
			CostUSD: j.CostUSD, CostSource: j.CostSource, CreatedAt: j.CreatedAt, StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
			Batch: j.Batch || j.BatchID != nil, Calls: row.Calls}
		if j.UserID != nil && row.Handle != nil {
			jv.User = &userRef{*j.UserID, *row.Handle}
		}
		if j.ErrorCode != nil {
			m := ""
			if j.ErrorMessage != nil {
				m = *j.ErrorMessage
			}
			jv.Error = &testError{*j.ErrorCode, m}
		}
		out = append(out, jv)
	}
	var next *int
	if int64(offset+len(rows)) < total {
		n := offset + len(rows)
		next = &n
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"jobs": out, "total": total, "nextOffset": next})
}
