package ai

import (
	"encoding/json"
	"slices"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func defaults() Settings {
	return Settings{Provider: "off", DataPolicy: "none", TimeoutSeconds: 120, MaxInputTokens: 60000,
		ReviewMode: "on_request", KataChecks: true, Limits: Limits{ReviewsPerUserPerDay: 5, ReviewsPerSubmission: 1, ChecksPerAuthorPerDay: 10}, Budget: Budget{WarnPercent: 80}}.normalized()
}

func TestMergeAndLocks(t *testing.T) {
	t.Parallel()
	st := defaults()
	st.DataPolicy = "none"
	zdr, prov, url := "zdr", "openai", "https://openrouter.ai/api/v1"
	review := []string{"anthropic/claude-sonnet-5.5"}
	key := "test-key-not-real"
	eff, locked := merge(st, config.AIEnv{DataPolicy: &zdr, Provider: &prov, BaseURL: &url, ModelsReview: &review,
		Budget: &config.AIBudget{}, APIKey: &key})
	if eff.DataPolicy != "zdr" || eff.Provider != "openai" || eff.Models.Review[0] != review[0] || eff.Budget.MonthlyUSD != nil {
		t.Fatalf("%+v", eff)
	}
	for _, p := range []string{"dataPolicy", "provider", "baseUrl", "models.review", "budget.monthlyUsd", "apiKey"} {
		if !slices.Contains(locked, p) {
			t.Errorf("%s not locked: %v", p, locked)
		}
	}
	if slices.Contains(locked, "reviewMode") {
		t.Fatal("unset variable locked")
	}
	if _, l := merge(st, config.AIEnv{}); len(l) != 0 {
		t.Fatal(l)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()
	ok := defaults()
	ok.Provider, ok.BaseURL = "openai", "http://ollama:11434/v1"
	ok.Models = Models{[]string{"qwen3:4b"}, []string{"qwen3:4b"}}
	if bad := Validate(ok, false); len(bad) != 0 {
		t.Fatal(bad)
	}
	if bad := Validate(defaults(), false); len(bad) != 0 {
		t.Fatal("fresh settings invalid", bad)
	}
	two := 0.0
	for _, tc := range []struct {
		mut  func(*Settings)
		key  bool
		want string
	}{
		{func(s *Settings) { s.BaseURL = "" }, false, "baseUrl"},
		{func(s *Settings) { s.BaseURL = "ftp://x" }, false, "baseUrl"},
		{func(s *Settings) { s.BaseURL = "http://x/v1?a=b" }, false, "baseUrl"},
		{func(s *Settings) { s.Models.Review = nil }, false, "models.review"},
		{func(s *Settings) { s.Models.KataCheck = nil }, false, "models.kataCheck"},
		{func(s *Settings) { s.Provider, s.BaseURL = "anthropic", "" }, false, "apiKey"},
		{func(s *Settings) { s.Models.Review = []string{"a", "a"} }, false, "models.review"},
		{func(s *Settings) { s.Models.Review = []string{"a b"} }, false, "models.review"},
		{func(s *Settings) { s.Models.Review = []string{"a", "b", "c", "d", "e", "f"} }, false, "models.review"},
		{func(s *Settings) { s.Prices = map[string]Price{"m": {Input: 1001}} }, false, "prices"},
		{func(s *Settings) { s.ProviderName = "a\nb" }, false, "providerName"},
		{func(s *Settings) { s.TimeoutSeconds = 4 }, false, "timeoutSeconds"},
		{func(s *Settings) { s.MaxInputTokens = 999 }, false, "maxInputTokens"},
		{func(s *Settings) { s.Limits.ReviewsPerSubmission = 0 }, false, "limits.reviewsPerSubmission"},
		{func(s *Settings) { s.Budget.MonthlyUSD = &two }, false, "budget.monthlyUsd"},
		{func(s *Settings) { s.Budget.WarnPercent = 100 }, false, "budget.warnPercent"},
		{func(s *Settings) { s.DataPolicy = "maybe" }, false, "dataPolicy"},
		{func(s *Settings) { s.ReviewMode = "always" }, false, "reviewMode"},
	} {
		s := ok
		s.Models = Models{append([]string{}, ok.Models.Review...), append([]string{}, ok.Models.KataCheck...)}
		tc.mut(&s)
		if bad := Validate(s, tc.key); !slices.Contains(bad, tc.want) {
			t.Errorf("want %s in %v", tc.want, bad)
		}
	}
	// Features off need no model; anthropic with a key is fine without a base URL.
	s := defaults()
	s.Provider, s.ReviewMode, s.KataChecks = "anthropic", "off", false
	if bad := Validate(s, true); len(bad) != 0 {
		t.Fatal(bad)
	}
}

func TestDerivedNameAndLocal(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		provider, url, name string
		local               bool
	}{
		{"anthropic", "", "Anthropic", false},
		{"openai", "https://openrouter.ai/api/v1", "OpenRouter", false},
		{"openai", "https://api.openai.com/v1", "OpenAI", false},
		{"openai", "http://ollama:11434/v1", "ollama:11434", true},
		{"openai", "http://localhost:8000/v1", "localhost:8000", true},
		{"openai", "http://127.0.0.1:8000/v1", "127.0.0.1:8000", true},
		{"openai", "http://10.0.0.5/v1", "10.0.0.5", true},
		{"openai", "https://vllm.example.org/v1", "vllm.example.org", false},
	} {
		s := Settings{Provider: tc.provider, BaseURL: tc.url}
		if s.DerivedProviderName() != tc.name || s.Local() != tc.local {
			t.Errorf("%s: %q %v", tc.url, s.DerivedProviderName(), s.Local())
		}
	}
}

func TestPublicBlock(t *testing.T) {
	t.Parallel()
	if b := public(defaults()); b != publicOff {
		t.Fatalf("%+v", b)
	}
	if b, _ := json.Marshal(publicOff); string(b) != `{"reviews":"off","kataChecks":"off","provider":null,"models":null,"dataPolicy":null,"local":false}` {
		t.Fatal(string(b))
	}
	s := defaults()
	s.Provider, s.BaseURL = "openai", "http://ollama:11434/v1"
	s.Models = Models{[]string{"qwen3:4b", "x"}, nil}
	b := public(s)
	if b.Reviews != "on_request" || b.KataChecks != "off" || *b.Models.Review != "qwen3:4b" || b.Models.KataCheck != nil ||
		!b.Local || *b.Provider != "ollama:11434" || *b.DataPolicy != "none" {
		t.Fatalf("%+v", b)
	}
	s.ProviderName = "Home"
	if *public(s).Provider != "Home" {
		t.Fatal("provider name")
	}
}

func TestChanges(t *testing.T) {
	t.Parallel()
	a := defaults()
	b := a
	b.Provider = "openai"
	b.Models = Models{[]string{"m"}, []string{}}
	ch := changes(a, b)
	if len(ch) != 2 || ch[0].Field != "ai.provider" || ch[1].Field != "ai.models.review" {
		t.Fatalf("%+v", ch)
	}
	if len(changes(a, a)) != 0 {
		t.Fatal("no-op recorded")
	}
}

// Daily cap and call limits (ai-usage-limits design.md Decisions 9, 11). Written for the no-testing
// run: compiled by go vet, not run.
func TestSafetyLimitSettings(t *testing.T) {
	t.Parallel()
	d := defaults()
	if d.Budget.DailyUSD != nil || d.Limits.CallsPerMinute != 20 || d.Limits.CallsPerJob != 12 {
		t.Fatalf("defaults %+v %+v", d.Budget, d.Limits)
	}
	zero, huge := 0.0, 2_000_000.0
	for _, tc := range []struct {
		mut  func(*Settings)
		want string
	}{
		{func(s *Settings) { s.Budget.DailyUSD = &zero }, "budget.dailyUsd"},
		{func(s *Settings) { s.Budget.DailyUSD = &huge }, "budget.dailyUsd"},
		{func(s *Settings) { s.Limits.CallsPerMinute = 601 }, "limits.callsPerMinute"},
		{func(s *Settings) { s.Limits.CallsPerMinute = -1 }, "limits.callsPerMinute"},
		{func(s *Settings) { s.Limits.CallsPerJob = 101 }, "limits.callsPerJob"},
	} {
		s := defaults()
		tc.mut(&s)
		if bad := Validate(s, false); !slices.Contains(bad, tc.want) {
			t.Errorf("want %s in %v", tc.want, bad)
		}
	}
	// A daily cap above the monthly one is allowed.
	s := defaults()
	nine, five := 9.0, 5.0
	s.Budget.DailyUSD, s.Budget.MonthlyUSD = &nine, &five
	if bad := Validate(s, false); len(bad) != 0 {
		t.Fatal(bad)
	}

	// Environment locks.
	perMin, perJob := 30, 8
	eff, locked := merge(defaults(), config.AIEnv{BudgetDaily: &config.AIBudget{USD: &nine}, CallsPerMinute: &perMin,
		CallsPerJob: &perJob})
	if *eff.Budget.DailyUSD != 9 || eff.Limits.CallsPerMinute != 30 || eff.Limits.CallsPerJob != 8 {
		t.Fatalf("%+v %+v", eff.Budget, eff.Limits)
	}
	for _, p := range []string{"budget.dailyUsd", "limits.callsPerMinute", "limits.callsPerJob"} {
		if !slices.Contains(locked, p) {
			t.Errorf("%s not locked", p)
		}
	}

	// History paths.
	next := defaults()
	next.Budget.DailyUSD, next.Limits.CallsPerMinute, next.Limits.CallsPerJob = &nine, 30, 8
	var fieldsChanged []string
	for _, c := range changes(defaults(), next) {
		fieldsChanged = append(fieldsChanged, c.Field)
	}
	for _, p := range []string{"ai.budget.dailyUsd", "ai.limits.callsPerMinute", "ai.limits.callsPerJob"} {
		if !slices.Contains(fieldsChanged, p) {
			t.Errorf("%s not in the history: %v", p, fieldsChanged)
		}
	}
}

func TestPatchSafetyLimits(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	v := decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", ""))
	if v.Settings.Budget.DailyUSD != nil || v.Settings.Limits.CallsPerMinute != 20 || v.Settings.Limits.CallsPerJob != 12 {
		t.Fatalf("%+v %+v", v.Settings.Budget, v.Settings.Limits)
	}
	w := serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"budget":{"dailyUsd":9},"limits":{"callsPerMinute":30,"callsPerJob":8}}`)
	if v = decode[adminView](t, w); w.Code != 200 || *v.Settings.Budget.DailyUSD != 9 ||
		v.Settings.Limits.CallsPerMinute != 30 || v.Settings.Limits.CallsPerJob != 8 {
		t.Fatal(w.Body.String())
	}
	if w = serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"budget":{"dailyUsd":null}}`); decode[adminView](t, w).Settings.Budget.DailyUSD != nil {
		t.Fatal("null did not remove the daily cap", w.Body.String())
	}
	e := wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"limits":{"callsPerMinute":0,"callsPerJob":101}}`), 400, "invalid_settings")
	if !slices.Contains(e.Error.Fields, "limits.callsPerMinute") || !slices.Contains(e.Error.Fields, "limits.callsPerJob") {
		t.Fatal(e.Error.Fields)
	}

	nine := 9.0
	locked, _ := newSvc(t, config.AIEnv{BudgetDaily: &config.AIBudget{USD: &nine}}, serverKey)
	admin2 := createUser(t, locked.DB, identity.RoleAdmin)
	e = wantCode(t, serve(locked, admin2, "PATCH", "/api/v1/admin/ai", `{"budget":{"dailyUsd":20}}`), 409, "set_by_environment")
	if !slices.Contains(e.Error.Fields, "budget.dailyUsd") {
		t.Fatal(e.Error.Fields)
	}
}

// Escalation settings (review-escalation design.md Decision 2). Written, not run.

func TestEscalationSettings(t *testing.T) {
	t.Parallel()
	// Validation: one model-list entry or empty, with its own path.
	s := defaults()
	for _, bad := range []string{"has space", "a,b", string(make([]byte, 201))} {
		s.Escalation = Escalation{Review: bad, KataCheck: bad}
		got := Validate(s, false)
		if !slices.Contains(got, "escalation.review") || !slices.Contains(got, "escalation.kataCheck") {
			t.Errorf("%q: %v", bad, got)
		}
	}
	s.Escalation = Escalation{Review: "anthropic/claude-sonnet-5.5"}
	if got := Validate(s, false); len(got) != 0 {
		t.Fatal(got)
	}
	// No rule against other fields: equal to the first model, or set while the task is off.
	s.Models.Review = []string{"anthropic/claude-sonnet-5.5"}
	if got := Validate(s, false); len(got) != 0 {
		t.Fatal(got)
	}
	// History fields.
	ch := changes(defaults(), s)
	found := false
	for _, c := range ch {
		if c.Field == "ai.escalation.review" {
			o, _ := json.Marshal(c.Old)
			n, _ := json.Marshal(c.New)
			found = string(o) == `""` && string(n) == `"anthropic/claude-sonnet-5.5"`
		}
		if c.Field == "ai.escalation.kataCheck" {
			t.Fatal("unchanged field in history")
		}
	}
	if !found {
		t.Fatalf("%+v", ch)
	}
	// Environment: a model id sets and locks, "" (none) locks off.
	sonnet, off := "anthropic/claude-sonnet-5.5", ""
	st := defaults()
	st.Escalation.KataCheck = "stored-model"
	eff, locked := merge(st, config.AIEnv{EscalateReview: &sonnet, EscalateCheck: &off})
	if eff.Escalation.Review != sonnet || eff.Escalation.KataCheck != "" ||
		!slices.Contains(locked, "escalation.review") || !slices.Contains(locked, "escalation.kataCheck") {
		t.Fatalf("%+v %v", eff.Escalation, locked)
	}
	if eff.escalation("review") != sonnet || eff.escalation("kataCheck") != "" || eff.escalation("test") != "" {
		t.Fatal("escalation(task)")
	}
}

func TestPatchEscalation(t *testing.T) {
	t.Parallel()
	s, _ := newSvc(t, config.AIEnv{}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	get := func() Escalation {
		return decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", "")).Settings.Escalation
	}
	if w := serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"escalation":{"review":"anthropic/claude-sonnet-5.5"}}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if e := get(); e.Review != "anthropic/claude-sonnet-5.5" || e.KataCheck != "" {
		t.Fatalf("%+v", e)
	}
	// Per key: setting kataCheck keeps review.
	serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"escalation":{"kataCheck":"big"}}`)
	if e := get(); e.Review != "anthropic/claude-sonnet-5.5" || e.KataCheck != "big" {
		t.Fatalf("%+v", e)
	}
	// null and "" switch off.
	serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"escalation":{"review":null,"kataCheck":""}}`)
	if e := get(); e != (Escalation{}) {
		t.Fatalf("%+v", e)
	}
	// Invalid values name their path.
	e := wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"escalation":{"review":"a b"}}`), 400, "invalid_settings")
	if !slices.Contains(e.Error.Fields, "escalation.review") {
		t.Fatal(e.Error.Fields)
	}
	wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"escalation":{"review":3}}`), 400, "bad_request")
}

func TestPatchEscalationLocked(t *testing.T) {
	t.Parallel()
	off := ""
	s, _ := newSvc(t, config.AIEnv{EscalateReview: &off}, serverKey)
	admin := createUser(t, s.DB, identity.RoleAdmin)
	e := wantCode(t, serve(s, admin, "PATCH", "/api/v1/admin/ai", `{"escalation":{"review":"anthropic/claude-sonnet-5.5"}}`),
		409, "set_by_environment")
	if !slices.Contains(e.Error.Fields, "escalation.review") {
		t.Fatal(e.Error.Fields)
	}
	v := decode[adminView](t, serve(s, admin, "GET", "/api/v1/admin/ai", ""))
	if v.Settings.Escalation.Review != "" || !slices.Contains(v.Locked, "escalation.review") {
		t.Fatalf("%+v %v", v.Settings.Escalation, v.Locked)
	}
}
