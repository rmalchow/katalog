package config

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"time"
)

// AIPrice is the price of one model in US dollars per million tokens.
type AIPrice struct {
	Input       float64 `json:"input"`
	CachedInput float64 `json:"cachedInput"`
	Output      float64 `json:"output"`
	// BatchInput and BatchOutput price calls answered through a batch interface; nil when not set
	// (kata-checks design.md Decision 12).
	BatchInput  *float64 `json:"batchInput,omitempty"`
	BatchOutput *float64 `json:"batchOutput,omitempty"`
}

// AIBudget is a set KATALOG_AI_BUDGET_USD or KATALOG_AI_BUDGET_DAILY_USD: USD nil means "none" (no cap, locked).
type AIBudget struct{ USD *float64 }

// AIEnv holds the KATALOG_AI_* overrides, one per AI setting. A nil field is unset and leaves the
// stored value to the admin; a set one wins and locks the field (ai-provider design.md Decision 3).
type AIEnv struct {
	Provider             *string // off | openai | anthropic
	ProviderName         *string
	BaseURL              *string
	ModelsReview         *[]string
	ModelsCheck          *[]string
	Prices               *map[string]AIPrice
	DataPolicy           *string // none | no_training | zdr
	TimeoutSeconds       *int
	MaxInputTokens       *int
	ReviewMode           *string // off | on_request | on_submit
	KataChecks           *bool
	BatchCheck           *string // auto | off (KATALOG_AI_BATCH_CHECK)
	UncheckedPublish     *string // hold | allow (KATALOG_AI_UNCHECKED_PUBLISH)
	ReviewsPerUserDay    *int
	ReviewsPerSubmission *int
	ChecksPerAuthorDay   *int
	Budget               *AIBudget
	BudgetDaily          *AIBudget // KATALOG_AI_BUDGET_DAILY_USD (ai-usage-limits design.md Decision 11)
	BudgetWarnPercent    *int
	CallsPerMinute       *int // KATALOG_AI_CALLS_PER_MINUTE
	CallsPerJob          *int // KATALOG_AI_CALLS_PER_JOB
	// EscalateReview and EscalateCheck are the escalation model per task (review-escalation design.md
	// Decision 2): a model id, or "" when the variable is none (locked off).
	EscalateReview *string // KATALOG_AI_ESCALATE_REVIEW
	EscalateCheck  *string // KATALOG_AI_ESCALATE_CHECK
	APIKey         *string
}

func set(key string) (string, bool) {
	v := os.Getenv(key)
	return v, v != ""
}

func ptr[T any](v T) *T { return &v }

func (l *loader) aiOneOf(key string, opts ...string) *string {
	if _, ok := set(key); !ok {
		return nil
	}
	return ptr(l.oneOf(key, "", opts...))
}

func (l *loader) aiInt(key string, min, max int) *int {
	v, ok := set(key)
	if !ok {
		return nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		l.fail("%s must be an integer from %d to %d, got %q", key, min, max, v)
		return nil
	}
	return &n
}

// aiModels parses a comma list of model ids (Decision 4: 1–200 characters, no whitespace, at most 5,
// no duplicates).
func (l *loader) aiModels(key string) *[]string {
	if _, ok := set(key); !ok {
		return nil
	}
	out := l.list(key)
	seen := map[string]bool{}
	for _, m := range out {
		if len(m) > 200 || strings.ContainsAny(m, " \t\r\n") || seen[m] {
			l.fail("%s must list distinct model ids without whitespace, at most 200 characters each, got %q", key, m)
			return nil
		}
		seen[m] = true
	}
	if len(out) == 0 || len(out) > 5 {
		l.fail("%s must list 1 to 5 model ids", key)
		return nil
	}
	return &out
}

// aiEscalation parses an escalation model: one model id (1–200 characters, no whitespace or comma),
// or none, which locks the escalation off ("").
func (l *loader) aiEscalation(key string) *string {
	v, ok := set(key)
	if !ok {
		return nil
	}
	if v == "none" {
		return ptr("")
	}
	if len(v) > 200 || strings.ContainsAny(v, " \t\r\n,") {
		l.fail("%s must be one model id without whitespace or comma, at most 200 characters, or none, got %q", key, v)
		return nil
	}
	return &v
}

// aiBudget parses a budget cap: a decimal from 0.01 to 1000000, or none (no cap, locked).
func (l *loader) aiBudget(key string) *AIBudget {
	v, ok := set(key)
	if !ok {
		return nil
	}
	if v == "none" {
		return &AIBudget{}
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f < 0.01 || f > 1_000_000 {
		l.fail("%s must be a decimal from 0.01 to 1000000 or none, got %q", key, v)
		return nil
	}
	return &AIBudget{USD: &f}
}

func (l *loader) ai() AIEnv {
	var a AIEnv
	a.Provider = l.aiOneOf("KATALOG_AI_PROVIDER", "off", "openai", "anthropic")
	if v, ok := set("KATALOG_AI_PROVIDER_NAME"); ok {
		if len([]rune(v)) > 60 || strings.ContainsAny(v, "\r\n") {
			l.fail("KATALOG_AI_PROVIDER_NAME must be one line of at most 60 characters")
		} else {
			a.ProviderName = &v
		}
	}
	if _, ok := set("KATALOG_AI_BASE_URL"); ok {
		if u := l.httpURL("KATALOG_AI_BASE_URL"); u != "" {
			if strings.ContainsAny(u, "?#") {
				l.fail("KATALOG_AI_BASE_URL must have no query or fragment, got %q", u)
			} else {
				a.BaseURL = ptr(strings.TrimRight(u, "/"))
			}
		}
	}
	a.ModelsReview = l.aiModels("KATALOG_AI_MODEL_REVIEW")
	a.ModelsCheck = l.aiModels("KATALOG_AI_MODEL_CHECK")
	if v, ok := set("KATALOG_AI_PRICES"); ok {
		var p map[string]AIPrice
		dec := json.NewDecoder(bytes.NewReader([]byte(v)))
		dec.DisallowUnknownFields()
		valid := dec.Decode(&p) == nil && p != nil && len(p) <= 20
		for _, pr := range p {
			for _, n := range []float64{pr.Input, pr.CachedInput, pr.Output} {
				valid = valid && n >= 0 && n <= 1000
			}
			for _, n := range []*float64{pr.BatchInput, pr.BatchOutput} {
				valid = valid && (n == nil || (*n >= 0 && *n <= 1000))
			}
			valid = valid && (pr.BatchInput == nil) == (pr.BatchOutput == nil)
		}
		if !valid {
			l.fail(`KATALOG_AI_PRICES must be a JSON object of at most 20 models like {"model":{"input":2,"cachedInput":0.1,"output":10}} with prices from 0 to 1000 (batchInput and batchOutput optional, both or neither)`)
		} else {
			a.Prices = &p
		}
	}
	a.DataPolicy = l.aiOneOf("KATALOG_AI_DATA_POLICY", "none", "no_training", "zdr")
	if v, ok := set("KATALOG_AI_TIMEOUT"); ok {
		d, err := time.ParseDuration(v)
		if err != nil || d < 5*time.Second || d > 10*time.Minute {
			l.fail("KATALOG_AI_TIMEOUT must be a duration from 5s to 10m, got %q", v)
		} else {
			a.TimeoutSeconds = ptr(int(d / time.Second))
		}
	}
	a.MaxInputTokens = l.aiInt("KATALOG_AI_MAX_INPUT_TOKENS", 1000, 1_000_000)
	a.ReviewMode = l.aiOneOf("KATALOG_AI_REVIEW_MODE", "off", "on_request", "on_submit")
	if _, ok := set("KATALOG_AI_KATA_CHECKS"); ok {
		a.KataChecks = ptr(l.boolean("KATALOG_AI_KATA_CHECKS", false))
	}
	a.BatchCheck = l.aiOneOf("KATALOG_AI_BATCH_CHECK", "auto", "off")
	a.UncheckedPublish = l.aiOneOf("KATALOG_AI_UNCHECKED_PUBLISH", "hold", "allow")
	a.ReviewsPerUserDay = l.aiInt("KATALOG_AI_REVIEWS_PER_USER_DAY", 0, 1000)
	a.ReviewsPerSubmission = l.aiInt("KATALOG_AI_REVIEWS_PER_SUBMISSION", 1, 10)
	a.ChecksPerAuthorDay = l.aiInt("KATALOG_AI_CHECKS_PER_AUTHOR_DAY", 0, 1000)
	a.Budget = l.aiBudget("KATALOG_AI_BUDGET_USD")
	a.BudgetDaily = l.aiBudget("KATALOG_AI_BUDGET_DAILY_USD")
	a.BudgetWarnPercent = l.aiInt("KATALOG_AI_BUDGET_WARN_PERCENT", 1, 99)
	// Like the budgets, the call limits do not require KATALOG_AI_PROVIDER: a limit without a provider
	// is harmless (ai-usage-limits design.md Decision 11).
	a.CallsPerMinute = l.aiInt("KATALOG_AI_CALLS_PER_MINUTE", 1, 600)
	a.CallsPerJob = l.aiInt("KATALOG_AI_CALLS_PER_JOB", 1, 100)
	a.EscalateReview = l.aiEscalation("KATALOG_AI_ESCALATE_REVIEW")
	a.EscalateCheck = l.aiEscalation("KATALOG_AI_ESCALATE_CHECK")
	if v, ok := set("KATALOG_AI_API_KEY"); ok {
		a.APIKey = &v
	}

	// A model, base URL, price or key without a provider is a configuration nobody means.
	if _, ok := set("KATALOG_AI_PROVIDER"); !ok {
		for _, k := range []string{"KATALOG_AI_BASE_URL", "KATALOG_AI_MODEL_REVIEW", "KATALOG_AI_MODEL_CHECK",
			"KATALOG_AI_PRICES", "KATALOG_AI_API_KEY"} {
			if _, ok := set(k); ok {
				l.fail("%s is set but KATALOG_AI_PROVIDER is not", k)
			}
		}
		// An escalation model needs a provider; none (locked off) does not.
		for _, k := range []string{"KATALOG_AI_ESCALATE_REVIEW", "KATALOG_AI_ESCALATE_CHECK"} {
			if v, ok := set(k); ok && v != "none" {
				l.fail("%s is set but KATALOG_AI_PROVIDER is not", k)
			}
		}
	}
	// A locked protocol with a base URL an admin could blank is refused too.
	if os.Getenv("KATALOG_AI_PROVIDER") == "openai" {
		if _, ok := set("KATALOG_AI_BASE_URL"); !ok {
			l.fail("KATALOG_AI_BASE_URL is required when KATALOG_AI_PROVIDER is openai")
		}
	}
	return a
}

// secretsKey parses KATALOG_SECRETS_KEY: standard base64 of exactly 32 bytes.
func (l *loader) secretsKey() []byte {
	v, ok := set("KATALOG_SECRETS_KEY")
	if !ok {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(v))
	if err != nil || len(b) != 32 {
		l.fail("KATALOG_SECRETS_KEY must be the standard base64 encoding of exactly 32 bytes (openssl rand -base64 32)")
		return nil
	}
	return b
}
