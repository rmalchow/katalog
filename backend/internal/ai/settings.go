package ai

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// Price is a model's price in US dollars per million tokens.
type Price = config.AIPrice

// Models are the ordered model lists per task: the first is used, the rest are fallbacks.
type Models struct {
	Review    []string `json:"review"`
	KataCheck []string `json:"kataCheck"`
}

// Limits are the quotas later changes enforce and the model call limits of the gate
// (ai-usage-limits design.md Decision 11).
type Limits struct {
	ReviewsPerUserPerDay  int `json:"reviewsPerUserPerDay"`
	ReviewsPerSubmission  int `json:"reviewsPerSubmission"`
	ChecksPerAuthorPerDay int `json:"checksPerAuthorPerDay"`
	CallsPerMinute        int `json:"callsPerMinute"` // for the instance, all api processes together
	CallsPerJob           int `json:"callsPerJob"`    // over a job's whole life
}

// Budget is the monthly and the daily cap (nil: none) and the warning threshold of both.
type Budget struct {
	MonthlyUSD  *float64 `json:"monthlyUsd"`
	DailyUSD    *float64 `json:"dailyUsd"`
	WarnPercent int      `json:"warnPercent"`
}

// Defaults of the call limits (the column defaults of migration 00026).
const (
	defaultCallsPerMinute = 20
	defaultCallsPerJob    = 12
)

// Batch is the batch mode per task (kata-checks design.md Decision 12): "auto" uses a batch interface
// when the effective provider has one the api implements, "off" never does. Only kata checks batch.
type Batch struct {
	KataCheck string `json:"kataCheck"` // auto | off
}

// Escalation is the escalation model per task (review-escalation design.md Decision 2): a valid answer
// of confidence low is made once more by this model; "" is off.
type Escalation struct {
	Review    string `json:"review"`
	KataCheck string `json:"kataCheck"`
}

// Settings is the AI block in its API shape (ai-provider design.md Decision 9), stored or effective.
type Settings struct {
	Provider       string           `json:"provider"` // off | openai | anthropic
	ProviderName   string           `json:"providerName"`
	BaseURL        string           `json:"baseUrl"`
	Models         Models           `json:"models"`
	Escalation     Escalation       `json:"escalation"`
	Prices         map[string]Price `json:"prices"`
	DataPolicy     string           `json:"dataPolicy"` // none | no_training | zdr
	TimeoutSeconds int              `json:"timeoutSeconds"`
	MaxInputTokens int              `json:"maxInputTokens"`
	ReviewMode     string           `json:"reviewMode"` // off | on_request | on_submit
	KataChecks     bool             `json:"kataChecks"`
	Limits         Limits           `json:"limits"`
	Budget         Budget           `json:"budget"`
	Batch          Batch            `json:"batch"`
	// UncheckedPublish says what happens to a pushed version when kata checks are configured but no
	// check can run: hold it pending (default) or allow it published unchecked (kata-checks Decision 11).
	UncheckedPublish string `json:"uncheckedPublish"` // hold | allow
}

// normalized returns s with non-nil lists and map, so they marshal as [] and {}.
func (s Settings) normalized() Settings {
	if s.Models.Review == nil {
		s.Models.Review = []string{}
	}
	if s.Models.KataCheck == nil {
		s.Models.KataCheck = []string{}
	}
	if s.Prices == nil {
		s.Prices = map[string]Price{}
	}
	if s.Batch.KataCheck == "" {
		s.Batch.KataCheck = "auto"
	}
	if s.UncheckedPublish == "" {
		s.UncheckedPublish = "hold"
	}
	if s.Limits.CallsPerMinute == 0 {
		s.Limits.CallsPerMinute = defaultCallsPerMinute
	}
	if s.Limits.CallsPerJob == 0 {
		s.Limits.CallsPerJob = defaultCallsPerJob
	}
	return s
}

// models returns the model list of task.
func (s Settings) models(t provider.Task) []string {
	switch t {
	case provider.TaskReview:
		return s.Models.Review
	case provider.TaskKataCheck:
		return s.Models.KataCheck
	}
	return nil
}

// escalation returns the escalation model of task, "" when off.
func (s Settings) escalation(t provider.Task) string {
	switch t {
	case provider.TaskReview:
		return s.Escalation.Review
	case provider.TaskKataCheck:
		return s.Escalation.KataCheck
	}
	return ""
}

// baseURL is the effective base URL: anthropic defaults to https://api.anthropic.com.
func (s Settings) baseURL() string {
	if s.Provider == "anthropic" && s.BaseURL == "" {
		return provider.DefaultAnthropicURL
	}
	return s.BaseURL
}

// DerivedProviderName is the name shown when providerName is empty (Decision 4).
func (s Settings) DerivedProviderName() string {
	switch s.Provider {
	case "off":
		return ""
	case "anthropic":
		return "Anthropic"
	}
	u, err := url.Parse(s.BaseURL)
	if err != nil || u.Host == "" {
		return ""
	}
	switch strings.ToLower(u.Hostname()) {
	case "openrouter.ai":
		return "OpenRouter"
	case "api.openai.com":
		return "OpenAI"
	}
	return u.Host
}

// ProviderDisplayName is the configured name, else the derived one.
func (s Settings) ProviderDisplayName() string {
	if s.ProviderName != "" {
		return s.ProviderName
	}
	return s.DerivedProviderName()
}

// Local reports whether the openai base URL points at the instance's own infrastructure: localhost,
// a loopback or private address, or a host name without a dot (a compose service such as ollama).
func (s Settings) Local() bool {
	if s.Provider != "openai" {
		return false
	}
	u, err := url.Parse(s.BaseURL)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	return !strings.Contains(h, ".")
}

// field is one JSON path of Settings with its value getter.
type field struct {
	path string
	get  func(Settings) any
}

// fields lists every settings path in the order of Decision 3.
var fields = []field{
	{"provider", func(s Settings) any { return s.Provider }},
	{"providerName", func(s Settings) any { return s.ProviderName }},
	{"baseUrl", func(s Settings) any { return s.BaseURL }},
	{"models.review", func(s Settings) any { return s.normalized().Models.Review }},
	{"models.kataCheck", func(s Settings) any { return s.normalized().Models.KataCheck }},
	{"escalation.review", func(s Settings) any { return s.Escalation.Review }},
	{"escalation.kataCheck", func(s Settings) any { return s.Escalation.KataCheck }},
	{"prices", func(s Settings) any { return s.normalized().Prices }},
	{"dataPolicy", func(s Settings) any { return s.DataPolicy }},
	{"timeoutSeconds", func(s Settings) any { return s.TimeoutSeconds }},
	{"maxInputTokens", func(s Settings) any { return s.MaxInputTokens }},
	{"reviewMode", func(s Settings) any { return s.ReviewMode }},
	{"kataChecks", func(s Settings) any { return s.KataChecks }},
	{"limits.reviewsPerUserPerDay", func(s Settings) any { return s.Limits.ReviewsPerUserPerDay }},
	{"limits.reviewsPerSubmission", func(s Settings) any { return s.Limits.ReviewsPerSubmission }},
	{"limits.checksPerAuthorPerDay", func(s Settings) any { return s.Limits.ChecksPerAuthorPerDay }},
	{"limits.callsPerMinute", func(s Settings) any { return s.normalized().Limits.CallsPerMinute }},
	{"limits.callsPerJob", func(s Settings) any { return s.normalized().Limits.CallsPerJob }},
	{"budget.monthlyUsd", func(s Settings) any { return s.Budget.MonthlyUSD }},
	{"budget.dailyUsd", func(s Settings) any { return s.Budget.DailyUSD }},
	{"budget.warnPercent", func(s Settings) any { return s.Budget.WarnPercent }},
	{"batch.kataCheck", func(s Settings) any { return s.normalized().Batch.KataCheck }},
	{"uncheckedPublish", func(s Settings) any { return s.normalized().UncheckedPublish }},
}

// changes lists the history entries for every path whose value differs between old and new.
func changes(old, new Settings) []instance.Change {
	var out []instance.Change
	for _, f := range fields {
		o, n := f.get(old), f.get(new)
		ob, _ := json.Marshal(o)
		nb, _ := json.Marshal(n)
		if !bytes.Equal(ob, nb) {
			out = append(out, instance.Change{Field: "ai." + f.path, Old: json.RawMessage(ob), New: json.RawMessage(nb)})
		}
	}
	return out
}

// merge applies the environment overrides to st field by field and returns the effective settings
// and the locked JSON paths (apiKey included when KATALOG_AI_API_KEY is set).
func merge(st Settings, e config.AIEnv) (Settings, []string) {
	locked := []string{}
	lock := func(set bool, path string) bool {
		if set {
			locked = append(locked, path)
		}
		return set
	}
	if lock(e.Provider != nil, "provider") {
		st.Provider = *e.Provider
	}
	if lock(e.ProviderName != nil, "providerName") {
		st.ProviderName = *e.ProviderName
	}
	if lock(e.BaseURL != nil, "baseUrl") {
		st.BaseURL = *e.BaseURL
	}
	if lock(e.ModelsReview != nil, "models.review") {
		st.Models.Review = append([]string(nil), *e.ModelsReview...)
	}
	if lock(e.ModelsCheck != nil, "models.kataCheck") {
		st.Models.KataCheck = append([]string(nil), *e.ModelsCheck...)
	}
	if lock(e.EscalateReview != nil, "escalation.review") {
		st.Escalation.Review = *e.EscalateReview
	}
	if lock(e.EscalateCheck != nil, "escalation.kataCheck") {
		st.Escalation.KataCheck = *e.EscalateCheck
	}
	if lock(e.Prices != nil, "prices") {
		st.Prices = *e.Prices
	}
	if lock(e.DataPolicy != nil, "dataPolicy") {
		st.DataPolicy = *e.DataPolicy
	}
	if lock(e.TimeoutSeconds != nil, "timeoutSeconds") {
		st.TimeoutSeconds = *e.TimeoutSeconds
	}
	if lock(e.MaxInputTokens != nil, "maxInputTokens") {
		st.MaxInputTokens = *e.MaxInputTokens
	}
	if lock(e.ReviewMode != nil, "reviewMode") {
		st.ReviewMode = *e.ReviewMode
	}
	if lock(e.KataChecks != nil, "kataChecks") {
		st.KataChecks = *e.KataChecks
	}
	if lock(e.ReviewsPerUserDay != nil, "limits.reviewsPerUserPerDay") {
		st.Limits.ReviewsPerUserPerDay = *e.ReviewsPerUserDay
	}
	if lock(e.ReviewsPerSubmission != nil, "limits.reviewsPerSubmission") {
		st.Limits.ReviewsPerSubmission = *e.ReviewsPerSubmission
	}
	if lock(e.ChecksPerAuthorDay != nil, "limits.checksPerAuthorPerDay") {
		st.Limits.ChecksPerAuthorPerDay = *e.ChecksPerAuthorDay
	}
	if lock(e.CallsPerMinute != nil, "limits.callsPerMinute") {
		st.Limits.CallsPerMinute = *e.CallsPerMinute
	}
	if lock(e.CallsPerJob != nil, "limits.callsPerJob") {
		st.Limits.CallsPerJob = *e.CallsPerJob
	}
	if lock(e.Budget != nil, "budget.monthlyUsd") {
		st.Budget.MonthlyUSD = e.Budget.USD
	}
	if lock(e.BudgetDaily != nil, "budget.dailyUsd") {
		st.Budget.DailyUSD = e.BudgetDaily.USD
	}
	if lock(e.BudgetWarnPercent != nil, "budget.warnPercent") {
		st.Budget.WarnPercent = *e.BudgetWarnPercent
	}
	if lock(e.BatchCheck != nil, "batch.kataCheck") {
		st.Batch.KataCheck = *e.BatchCheck
	}
	if lock(e.UncheckedPublish != nil, "uncheckedPublish") {
		st.UncheckedPublish = *e.UncheckedPublish
	}
	lock(e.APIKey != nil, "apiKey")
	return st, locked
}

func in(v string, opts ...string) bool {
	for _, o := range opts {
		if v == o {
			return true
		}
	}
	return false
}

// Validate checks effective settings (Decision 4) and returns the offending JSON paths, none when
// valid. keySet tells whether a key exists (stored, environment or being saved).
func Validate(s Settings, keySet bool) []string {
	var bad []string
	seen := map[string]bool{}
	fail := func(p string) {
		if !seen[p] {
			seen[p] = true
			bad = append(bad, p)
		}
	}
	if !in(s.Provider, "off", "openai", "anthropic") {
		fail("provider")
	}
	if s.BaseURL != "" || s.Provider == "openai" {
		u, err := url.Parse(s.BaseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" ||
			u.Fragment != "" || strings.ContainsAny(s.BaseURL, "?#") || u.User != nil {
			fail("baseUrl")
		}
	}
	if s.Provider != "off" {
		if s.ReviewMode != "off" && len(s.Models.Review) == 0 {
			fail("models.review")
		}
		if s.KataChecks && len(s.Models.KataCheck) == 0 {
			fail("models.kataCheck")
		}
	}
	if s.Provider == "anthropic" && !keySet {
		fail("apiKey")
	}
	for path, list := range map[string][]string{"models.review": s.Models.Review, "models.kataCheck": s.Models.KataCheck} {
		if len(list) > 5 {
			fail(path)
		}
		dup := map[string]bool{}
		for _, m := range list {
			if m == "" || len(m) > 200 || strings.ContainsAny(m, " \t\r\n,") || dup[m] {
				fail(path)
			}
			dup[m] = true
		}
	}
	for path, m := range map[string]string{"escalation.review": s.Escalation.Review, "escalation.kataCheck": s.Escalation.KataCheck} {
		if len(m) > 200 || strings.ContainsAny(m, " \t\r\n,") {
			fail(path)
		}
	}
	if len(s.Prices) > 20 {
		fail("prices")
	}
	for m, p := range s.Prices {
		if m == "" || len(m) > 200 {
			fail("prices")
		}
		for _, n := range []float64{p.Input, p.CachedInput, p.Output} {
			if n < 0 || n > 1000 {
				fail("prices")
			}
		}
		for _, n := range []*float64{p.BatchInput, p.BatchOutput} {
			if n != nil && (*n < 0 || *n > 1000) {
				fail("prices")
			}
		}
		if (p.BatchInput == nil) != (p.BatchOutput == nil) {
			fail("prices")
		}
	}
	if utf8.RuneCountInString(s.ProviderName) > 60 || strings.ContainsAny(s.ProviderName, "\r\n") {
		fail("providerName")
	}
	if !in(s.DataPolicy, "none", "no_training", "zdr") {
		fail("dataPolicy")
	}
	if s.TimeoutSeconds < 5 || s.TimeoutSeconds > 600 {
		fail("timeoutSeconds")
	}
	if s.MaxInputTokens < 1000 || s.MaxInputTokens > 1_000_000 {
		fail("maxInputTokens")
	}
	if !in(s.ReviewMode, "off", "on_request", "on_submit") {
		fail("reviewMode")
	}
	if l := s.Limits.ReviewsPerUserPerDay; l < 0 || l > 1000 {
		fail("limits.reviewsPerUserPerDay")
	}
	if l := s.Limits.ReviewsPerSubmission; l < 1 || l > 10 {
		fail("limits.reviewsPerSubmission")
	}
	if l := s.Limits.ChecksPerAuthorPerDay; l < 0 || l > 1000 {
		fail("limits.checksPerAuthorPerDay")
	}
	if l := s.normalized().Limits.CallsPerMinute; l < 1 || l > 600 {
		fail("limits.callsPerMinute")
	}
	if l := s.normalized().Limits.CallsPerJob; l < 1 || l > 100 {
		fail("limits.callsPerJob")
	}
	if b := s.Budget.MonthlyUSD; b != nil && (*b < 0.01 || *b > 1_000_000) {
		fail("budget.monthlyUsd")
	}
	if b := s.Budget.DailyUSD; b != nil && (*b < 0.01 || *b > 1_000_000) {
		fail("budget.dailyUsd")
	}
	if w := s.Budget.WarnPercent; w < 1 || w > 99 {
		fail("budget.warnPercent")
	}
	if !in(s.normalized().Batch.KataCheck, "auto", "off") {
		fail("batch.kataCheck")
	}
	if !in(s.normalized().UncheckedPublish, "hold", "allow") {
		fail("uncheckedPublish")
	}
	return bad
}

// stringList maps a PostgreSQL text[] column.
type stringList []string

func (l *stringList) Scan(src any) error {
	return pgtype.NewMap().SQLScanner((*[]string)(l)).Scan(src)
}

// Value writes an array literal such as {"a","b"}.
func (l stringList) Value() (driver.Value, error) {
	var b strings.Builder
	b.WriteByte('{')
	for i, s := range l {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('"')
		b.WriteString(strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s))
		b.WriteByte('"')
	}
	b.WriteByte('}')
	return b.String(), nil
}

// storedKey describes the stored provider key without holding it in clear.
type storedKey struct {
	Ciphertext []byte
	Last4      string
	UpdatedAt  *time.Time
	UpdatedBy  *uuid.UUID
	ByHandle   *string
}

// stored is the AI part of the instance_settings row.
type stored struct {
	Settings Settings
	Key      storedKey
	Version  int64
}

type storedRow struct {
	Provider             string     `gorm:"column:ai_provider"`
	ProviderName         string     `gorm:"column:ai_provider_name"`
	BaseURL              string     `gorm:"column:ai_base_url"`
	ModelsReview         stringList `gorm:"column:ai_models_review"`
	ModelsCheck          stringList `gorm:"column:ai_models_check"`
	EscalateReview       string     `gorm:"column:ai_escalate_review"`
	EscalateCheck        string     `gorm:"column:ai_escalate_check"`
	Prices               string     `gorm:"column:ai_prices"`
	DataPolicy           string     `gorm:"column:ai_data_policy"`
	TimeoutSeconds       int        `gorm:"column:ai_timeout_seconds"`
	MaxInputTokens       int        `gorm:"column:ai_max_input_tokens"`
	ReviewMode           string     `gorm:"column:ai_review_mode"`
	KataChecks           bool       `gorm:"column:ai_kata_checks"`
	ReviewsPerUserDay    int        `gorm:"column:ai_reviews_per_user_day"`
	ReviewsPerSubmission int        `gorm:"column:ai_reviews_per_submission"`
	ChecksPerAuthorDay   int        `gorm:"column:ai_checks_per_author_day"`
	BudgetUSD            *float64   `gorm:"column:ai_budget_usd"`
	BudgetDailyUSD       *float64   `gorm:"column:ai_budget_daily_usd"`
	CallsPerMinute       int        `gorm:"column:ai_calls_per_minute"`
	CallsPerJob          int        `gorm:"column:ai_calls_per_job"`
	BudgetWarnPercent    int        `gorm:"column:ai_budget_warn_percent"`
	BatchCheck           string     `gorm:"column:ai_batch_check"`
	UncheckedPublish     string     `gorm:"column:ai_unchecked_publish"`
	KeyCiphertext        []byte     `gorm:"column:ai_key_ciphertext"`
	KeyLast4             string     `gorm:"column:ai_key_last4"`
	KeyUpdatedAt         *time.Time `gorm:"column:ai_key_updated_at"`
	KeyUpdatedBy         *uuid.UUID `gorm:"column:ai_key_updated_by"`
	KeyUpdatedByHandle   *string    `gorm:"column:key_updated_by_handle"`
	Version              int64      `gorm:"column:ai_settings_version"`
}

const selectStored = `SELECT s.ai_provider, s.ai_provider_name, s.ai_base_url, s.ai_models_review, s.ai_models_check,
	s.ai_escalate_review, s.ai_escalate_check, s.ai_prices::text AS ai_prices, s.ai_data_policy, s.ai_timeout_seconds, s.ai_max_input_tokens, s.ai_review_mode,
	s.ai_kata_checks, s.ai_reviews_per_user_day, s.ai_reviews_per_submission, s.ai_checks_per_author_day,
	s.ai_budget_usd::float8 AS ai_budget_usd, s.ai_budget_daily_usd::float8 AS ai_budget_daily_usd,
	s.ai_calls_per_minute, s.ai_calls_per_job, s.ai_budget_warn_percent, s.ai_batch_check, s.ai_unchecked_publish, s.ai_key_ciphertext, s.ai_key_last4,
	s.ai_key_updated_at, s.ai_key_updated_by, u.handle AS key_updated_by_handle, s.ai_settings_version
	FROM instance_settings s LEFT JOIN users u ON u.id = s.ai_key_updated_by`

// loadStored reads the AI columns; lock takes the row lock for an update in tx.
func loadStored(ctx context.Context, tx *gorm.DB, lock bool) (stored, error) {
	q := selectStored
	if lock {
		q += " FOR UPDATE OF s"
	}
	var rows []storedRow
	if err := tx.WithContext(ctx).Raw(q).Scan(&rows).Error; err != nil {
		return stored{}, fmt.Errorf("ai: read settings: %w", err)
	}
	if len(rows) == 0 {
		return stored{}, fmt.Errorf("ai: no instance settings row")
	}
	r := rows[0]
	st := stored{Settings: Settings{
		Provider: r.Provider, ProviderName: r.ProviderName, BaseURL: r.BaseURL,
		Models:     Models{Review: []string(r.ModelsReview), KataCheck: []string(r.ModelsCheck)},
		Escalation: Escalation{Review: r.EscalateReview, KataCheck: r.EscalateCheck},
		DataPolicy: r.DataPolicy, TimeoutSeconds: r.TimeoutSeconds, MaxInputTokens: r.MaxInputTokens,
		ReviewMode: r.ReviewMode, KataChecks: r.KataChecks,
		Limits: Limits{ReviewsPerUserPerDay: r.ReviewsPerUserDay, ReviewsPerSubmission: r.ReviewsPerSubmission,
			ChecksPerAuthorPerDay: r.ChecksPerAuthorDay, CallsPerMinute: r.CallsPerMinute, CallsPerJob: r.CallsPerJob},
		Budget: Budget{MonthlyUSD: r.BudgetUSD, DailyUSD: r.BudgetDailyUSD, WarnPercent: r.BudgetWarnPercent},
		Batch:  Batch{KataCheck: r.BatchCheck}, UncheckedPublish: r.UncheckedPublish,
	}, Key: storedKey{r.KeyCiphertext, r.KeyLast4, r.KeyUpdatedAt, r.KeyUpdatedBy, r.KeyUpdatedByHandle}, Version: r.Version}
	if err := json.Unmarshal([]byte(r.Prices), &st.Settings.Prices); err != nil {
		return stored{}, fmt.Errorf("ai: stored prices: %w", err)
	}
	st.Settings = st.Settings.normalized()
	return st, nil
}

// writeSettings stores every non-key AI column of s and bumps the settings version.
func writeSettings(ctx context.Context, tx *gorm.DB, s Settings) error {
	s = s.normalized()
	prices, err := json.Marshal(s.Prices)
	if err != nil {
		return err
	}
	return tx.WithContext(ctx).Exec(`UPDATE instance_settings SET ai_provider = ?, ai_provider_name = ?, ai_base_url = ?,
		ai_models_review = ?, ai_models_check = ?, ai_prices = ?::jsonb, ai_data_policy = ?, ai_timeout_seconds = ?,
		ai_max_input_tokens = ?, ai_review_mode = ?, ai_kata_checks = ?, ai_reviews_per_user_day = ?,
		ai_reviews_per_submission = ?, ai_checks_per_author_day = ?, ai_budget_usd = ?, ai_budget_warn_percent = ?,
		ai_batch_check = ?, ai_unchecked_publish = ?, ai_budget_daily_usd = ?, ai_calls_per_minute = ?,
		ai_calls_per_job = ?, ai_escalate_review = ?, ai_escalate_check = ?, ai_settings_version = ai_settings_version + 1`,
		s.Provider, s.ProviderName, s.BaseURL, stringList(s.Models.Review), stringList(s.Models.KataCheck), string(prices),
		s.DataPolicy, s.TimeoutSeconds, s.MaxInputTokens, s.ReviewMode, s.KataChecks, s.Limits.ReviewsPerUserPerDay,
		s.Limits.ReviewsPerSubmission, s.Limits.ChecksPerAuthorPerDay, s.Budget.MonthlyUSD, s.Budget.WarnPercent,
		s.Batch.KataCheck, s.UncheckedPublish, s.Budget.DailyUSD, s.Limits.CallsPerMinute, s.Limits.CallsPerJob,
		s.Escalation.Review, s.Escalation.KataCheck).Error
}

// readVersion is the cheap per-job read of Decision 7.
func readVersion(ctx context.Context, db *gorm.DB) (int64, error) {
	var v int64
	err := db.WithContext(ctx).Raw(`SELECT ai_settings_version FROM instance_settings`).Scan(&v).Error
	return v, err
}
