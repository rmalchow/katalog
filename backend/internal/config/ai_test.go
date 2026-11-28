package config

import (
	"strings"
	"testing"
)

var aiVars = []string{"KATALOG_AI_PROVIDER", "KATALOG_AI_PROVIDER_NAME", "KATALOG_AI_BASE_URL", "KATALOG_AI_MODEL_REVIEW",
	"KATALOG_AI_MODEL_CHECK", "KATALOG_AI_PRICES", "KATALOG_AI_DATA_POLICY", "KATALOG_AI_TIMEOUT",
	"KATALOG_AI_MAX_INPUT_TOKENS", "KATALOG_AI_REVIEW_MODE", "KATALOG_AI_KATA_CHECKS", "KATALOG_AI_REVIEWS_PER_USER_DAY",
	"KATALOG_AI_REVIEWS_PER_SUBMISSION", "KATALOG_AI_CHECKS_PER_AUTHOR_DAY", "KATALOG_AI_BUDGET_USD",
	"KATALOG_AI_BUDGET_WARN_PERCENT", "KATALOG_AI_API_KEY", "KATALOG_SECRETS_KEY", "KATALOG_AI_BATCH_CHECK",
	"KATALOG_AI_UNCHECKED_PUBLISH", "KATALOG_AI_BUDGET_DAILY_USD", "KATALOG_AI_CALLS_PER_MINUTE", "KATALOG_AI_CALLS_PER_JOB",
	"KATALOG_AI_ESCALATE_REVIEW", "KATALOG_AI_ESCALATE_CHECK"}

// aiLoad loads the api configuration with a database URL, every AI variable blanked and kv set.
func aiLoad(t *testing.T, kv ...string) (API, error) {
	t.Helper()
	env(t, "KATALOG_DATABASE_URL", "postgres://x")
	for _, k := range aiVars {
		t.Setenv(k, "")
	}
	for i := 0; i < len(kv); i += 2 {
		t.Setenv(kv[i], kv[i+1])
	}
	return LoadAPI()
}

func TestAIUnset(t *testing.T) {
	c, err := aiLoad(t)
	if err != nil {
		t.Fatal(err)
	}
	if c.AI != (AIEnv{}) || c.SecretsKey != nil {
		t.Fatalf("want no overrides, got %+v", c.AI)
	}
}

func TestAIOpenRouterExample(t *testing.T) {
	c, err := aiLoad(t,
		"KATALOG_AI_PROVIDER", "openai",
		"KATALOG_AI_PROVIDER_NAME", "OpenRouter",
		"KATALOG_AI_BASE_URL", "https://openrouter.ai/api/v1/",
		"KATALOG_AI_MODEL_REVIEW", "anthropic/claude-sonnet-5.5, anthropic/claude-opus-5.5",
		"KATALOG_AI_MODEL_CHECK", "anthropic/claude-haiku-5.5",
		"KATALOG_AI_DATA_POLICY", "zdr",
		"KATALOG_AI_TIMEOUT", "120s",
		"KATALOG_AI_MAX_INPUT_TOKENS", "60000",
		"KATALOG_SECRETS_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
	)
	if err != nil {
		t.Fatal(err)
	}
	a := c.AI
	if *a.Provider != "openai" || *a.ProviderName != "OpenRouter" || *a.BaseURL != "https://openrouter.ai/api/v1" ||
		strings.Join(*a.ModelsReview, ",") != "anthropic/claude-sonnet-5.5,anthropic/claude-opus-5.5" ||
		(*a.ModelsCheck)[0] != "anthropic/claude-haiku-5.5" || *a.DataPolicy != "zdr" || *a.TimeoutSeconds != 120 ||
		*a.MaxInputTokens != 60000 || a.APIKey != nil || a.ReviewMode != nil {
		t.Fatalf("%+v", a)
	}
	if len(c.SecretsKey) != 32 {
		t.Fatalf("secrets key %d bytes", len(c.SecretsKey))
	}
}

func TestAIAnthropicExample(t *testing.T) {
	c, err := aiLoad(t,
		"KATALOG_AI_PROVIDER", "anthropic",
		"KATALOG_AI_MODEL_REVIEW", "claude-sonnet-5-5",
		"KATALOG_AI_MODEL_CHECK", "claude-haiku-5-5",
		"KATALOG_AI_DATA_POLICY", "no_training",
		"KATALOG_AI_API_KEY", "test-key-not-real",
		"KATALOG_AI_PRICES", `{"claude-sonnet-5-5":{"input":2,"cachedInput":0.1,"output":10}}`,
		"KATALOG_AI_KATA_CHECKS", "false",
	)
	if err != nil {
		t.Fatal(err)
	}
	if *c.AI.Provider != "anthropic" || c.AI.BaseURL != nil || *c.AI.APIKey != "test-key-not-real" ||
		(*c.AI.Prices)["claude-sonnet-5-5"].Output != 10 || *c.AI.KataChecks {
		t.Fatalf("%+v", c.AI)
	}
}

func TestAIBudgetNone(t *testing.T) {
	c, err := aiLoad(t, "KATALOG_AI_BUDGET_USD", "none")
	if err != nil {
		t.Fatal(err)
	}
	if c.AI.Budget == nil || c.AI.Budget.USD != nil {
		t.Fatalf("want locked no cap, got %+v", c.AI.Budget)
	}
	c, err = aiLoad(t, "KATALOG_AI_BUDGET_USD", "50.00", "KATALOG_AI_BUDGET_WARN_PERCENT", "75")
	if err != nil || *c.AI.Budget.USD != 50 || *c.AI.BudgetWarnPercent != 75 {
		t.Fatal(err, c.AI.Budget)
	}
}

func TestAIRefusals(t *testing.T) {
	for _, tc := range []struct {
		kv   []string
		want string
	}{
		{[]string{"KATALOG_AI_MODEL_REVIEW", "claude-sonnet-5-5"}, "KATALOG_AI_MODEL_REVIEW is set but KATALOG_AI_PROVIDER is not"},
		{[]string{"KATALOG_AI_BASE_URL", "http://ollama:11434/v1"}, "KATALOG_AI_BASE_URL is set but"},
		{[]string{"KATALOG_AI_API_KEY", "test-key-not-real"}, "KATALOG_AI_API_KEY is set but"},
		{[]string{"KATALOG_AI_PRICES", `{}`}, "KATALOG_AI_PRICES is set but"},
		{[]string{"KATALOG_AI_PROVIDER", "openai"}, "KATALOG_AI_BASE_URL is required"},
		{[]string{"KATALOG_AI_PROVIDER", "gemini"}, "KATALOG_AI_PROVIDER"},
		{[]string{"KATALOG_AI_DATA_POLICY", "maybe"}, "KATALOG_AI_DATA_POLICY"},
		{[]string{"KATALOG_AI_TIMEOUT", "1s"}, "KATALOG_AI_TIMEOUT"},
		{[]string{"KATALOG_AI_TIMEOUT", "soon"}, "KATALOG_AI_TIMEOUT"},
		{[]string{"KATALOG_AI_MAX_INPUT_TOKENS", "10"}, "KATALOG_AI_MAX_INPUT_TOKENS"},
		{[]string{"KATALOG_AI_REVIEW_MODE", "always"}, "KATALOG_AI_REVIEW_MODE"},
		{[]string{"KATALOG_AI_KATA_CHECKS", "perhaps"}, "KATALOG_AI_KATA_CHECKS"},
		{[]string{"KATALOG_AI_REVIEWS_PER_SUBMISSION", "0"}, "KATALOG_AI_REVIEWS_PER_SUBMISSION"},
		{[]string{"KATALOG_AI_BUDGET_USD", "-5"}, "KATALOG_AI_BUDGET_USD"},
		{[]string{"KATALOG_AI_BUDGET_WARN_PERCENT", "100"}, "KATALOG_AI_BUDGET_WARN_PERCENT"},
		{[]string{"KATALOG_AI_PROVIDER", "anthropic", "KATALOG_AI_PRICES", `{"m":{"input":"x"}}`}, "KATALOG_AI_PRICES"},
		{[]string{"KATALOG_AI_PROVIDER", "anthropic", "KATALOG_AI_MODEL_REVIEW", "a,a"}, "KATALOG_AI_MODEL_REVIEW"},
		{[]string{"KATALOG_AI_PROVIDER", "anthropic", "KATALOG_AI_MODEL_REVIEW", "a,b,c,d,e,f"}, "KATALOG_AI_MODEL_REVIEW"},
		{[]string{"KATALOG_SECRETS_KEY", "short"}, "KATALOG_SECRETS_KEY"},
		{[]string{"KATALOG_SECRETS_KEY", "AAAA"}, "KATALOG_SECRETS_KEY"}, // valid base64, 3 bytes
	} {
		_, err := aiLoad(t, tc.kv...)
		wantErr(t, err, tc.want)
	}
}

func TestAISeveralProblems(t *testing.T) {
	_, err := aiLoad(t, "KATALOG_AI_PROVIDER", "openai", "KATALOG_SECRETS_KEY", "short", "KATALOG_AI_TIMEOUT", "forever")
	wantErr(t, err, "KATALOG_AI_BASE_URL", "KATALOG_SECRETS_KEY", "KATALOG_AI_TIMEOUT")
	if strings.Contains(err.Error(), "short") {
		t.Fatal("the secrets key value must not be echoed")
	}
}

// Kata checks (kata-checks design.md Decision 12): batch mode, unchecked-publish policy, batch prices.
// Written for the no-testing run: compiled by go vet, not run.
func TestAIBatchAndUncheckedPublish(t *testing.T) {
	c, err := aiLoad(t, "KATALOG_AI_BATCH_CHECK", "off", "KATALOG_AI_UNCHECKED_PUBLISH", "allow",
		"KATALOG_AI_PROVIDER", "anthropic", "KATALOG_AI_PRICES",
		`{"claude-haiku-5-5":{"input":0.1,"cachedInput":0.01,"output":0.5,"batchInput":0.05,"batchOutput":0.25}}`)
	if err != nil {
		t.Fatal(err)
	}
	p := (*c.AI.Prices)["claude-haiku-5-5"]
	if *c.AI.BatchCheck != "off" || *c.AI.UncheckedPublish != "allow" || p.BatchInput == nil || *p.BatchOutput != 0.25 {
		t.Fatalf("%+v", c.AI)
	}
	for _, kv := range [][]string{
		{"KATALOG_AI_BATCH_CHECK", "on"},
		{"KATALOG_AI_UNCHECKED_PUBLISH", "sometimes"},
		{"KATALOG_AI_PROVIDER", "anthropic", "KATALOG_AI_PRICES", `{"m":{"input":1,"output":1,"batchInput":0.5}}`},
	} {
		if _, err := aiLoad(t, kv...); err == nil || !strings.Contains(err.Error(), kv[len(kv)-2]) {
			t.Errorf("%v: %v", kv, err)
		}
	}
}

// Daily cap and call limits (ai-usage-limits design.md Decision 11). Written for the no-testing run:
// compiled by go vet, not run.
func TestAIDailyCapAndCallLimits(t *testing.T) {
	// No KATALOG_AI_PROVIDER needed: a limit without a provider is harmless.
	c, err := aiLoad(t, "KATALOG_AI_BUDGET_DAILY_USD", "9", "KATALOG_AI_CALLS_PER_MINUTE", "30",
		"KATALOG_AI_CALLS_PER_JOB", "8")
	if err != nil {
		t.Fatal(err)
	}
	if c.AI.BudgetDaily == nil || c.AI.BudgetDaily.USD == nil || *c.AI.BudgetDaily.USD != 9 ||
		*c.AI.CallsPerMinute != 30 || *c.AI.CallsPerJob != 8 {
		t.Fatalf("%+v", c.AI)
	}
	c, err = aiLoad(t, "KATALOG_AI_BUDGET_DAILY_USD", "none")
	if err != nil || c.AI.BudgetDaily == nil || c.AI.BudgetDaily.USD != nil {
		t.Fatalf("want locked no daily cap, got %v %+v", err, c.AI.BudgetDaily)
	}
	for _, kv := range [][]string{
		{"KATALOG_AI_BUDGET_DAILY_USD", "0"},
		{"KATALOG_AI_BUDGET_DAILY_USD", "lots"},
		{"KATALOG_AI_CALLS_PER_MINUTE", "0"},
		{"KATALOG_AI_CALLS_PER_MINUTE", "601"},
		{"KATALOG_AI_CALLS_PER_JOB", "0"},
		{"KATALOG_AI_CALLS_PER_JOB", "101"},
	} {
		_, err := aiLoad(t, kv...)
		wantErr(t, err, kv[0])
	}
}

// Escalation variables (review-escalation design.md Decision 2). Written, not run.
func TestAIEscalation(t *testing.T) {
	c, err := aiLoad(t, "KATALOG_AI_PROVIDER", "anthropic", "KATALOG_AI_ESCALATE_REVIEW", "claude-sonnet-5-5",
		"KATALOG_AI_ESCALATE_CHECK", "none")
	if err != nil {
		t.Fatal(err)
	}
	if c.AI.EscalateReview == nil || *c.AI.EscalateReview != "claude-sonnet-5-5" || c.AI.EscalateCheck == nil || *c.AI.EscalateCheck != "" {
		t.Fatalf("%+v %+v", c.AI.EscalateReview, c.AI.EscalateCheck)
	}
	// none needs no provider; a model id does.
	if c, err := aiLoad(t, "KATALOG_AI_ESCALATE_REVIEW", "none"); err != nil || c.AI.EscalateReview == nil || *c.AI.EscalateReview != "" {
		t.Fatal(err)
	}
	_, err = aiLoad(t, "KATALOG_AI_ESCALATE_CHECK", "claude-sonnet-5-5")
	wantErr(t, err, "KATALOG_AI_ESCALATE_CHECK is set but KATALOG_AI_PROVIDER is not")
	_, err = aiLoad(t, "KATALOG_AI_PROVIDER", "anthropic", "KATALOG_AI_ESCALATE_REVIEW", "a,b")
	wantErr(t, err, "KATALOG_AI_ESCALATE_REVIEW")
}
