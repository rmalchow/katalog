// Package ai is the database shell around the pure packages ai/provider and ai/untrusted
// (ai-provider design.md Decision 1): AI settings with environment overrides, the write-only
// encrypted provider key, the ai_jobs queue and its worker, the shared circuit breaker, the monthly
// budget, the admin endpoints and the public disclosure block.
package ai

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
)

// Service holds what the worker and the endpoints need.
type Service struct {
	DB         *gorm.DB
	Env        config.AIEnv
	SecretsKey []byte // nil without KATALOG_SECRETS_KEY

	// NewProvider builds the client for effective settings and a key; tests swap in a provider.Fake.
	NewProvider func(s Settings, key string) provider.Provider
	// Sleep pauses between tries of a chain; nil uses a timer. Tests make it instant.
	Sleep func(ctx context.Context, d time.Duration) error
	// Now is the clock of the budget month; time.Now by default.
	Now func() time.Time

	log  *slog.Logger
	poke chan struct{}

	mu       sync.Mutex
	built    int64 // settings version prov was built with; 0 = none
	builtKey secret
	prov     provider.Provider
}

// New returns the service for the api configuration; Run starts its worker.
func New(db *gorm.DB, env config.AIEnv, secretsKey []byte) *Service {
	return &Service{DB: db, Env: env, SecretsKey: secretsKey, NewProvider: DefaultProvider, Now: time.Now,
		log: slog.Default(), poke: make(chan struct{}, 1)}
}

// DefaultProvider builds the real client of s.Provider; the anthropic client and the OpenRouter client
// under data policy none are provider.BatchProviders.
func DefaultProvider(s Settings, key string) provider.Provider {
	switch s.Provider {
	case "openai":
		// OpenRouter's Batch API only while the data policy is none (kata-checks design.md Decision 15).
		if provider.IsOpenRouter(s.BaseURL) && s.DataPolicy == provider.PolicyNone {
			return provider.NewOpenRouterBatch(s.BaseURL, key, nil)
		}
		return provider.NewOpenAI(s.BaseURL, key, s.DataPolicy, nil)
	case "anthropic":
		return provider.NewAnthropic(s.baseURL(), key, nil)
	}
	return nil
}

// Poke wakes this process's worker; call it after committing an Enqueue. Pokes coalesce.
func (s *Service) Poke() {
	select {
	case s.poke <- struct{}{}:
	default:
	}
}

// Key sources of the admin API.
const (
	sourceStored      = "stored"
	sourceEnvironment = "environment"
)

// view is the current configuration as one read: stored row, effective settings, locks and key.
type view struct {
	st       stored
	eff      Settings
	locked   []string
	key      secret // "" when none or unreadable
	source   string // "", stored, environment
	readable bool
}

func (v view) keySet() bool { return v.source != "" }

// isLocked reports whether path is set by environment.
func (v view) isLocked(path string) bool {
	for _, l := range v.locked {
		if l == path {
			return true
		}
	}
	return false
}

// problems lists why AI is not ready (Decision 9); nil when off or ready. The budget state is passed
// in because it needs the spend; each exhausted cap is its own problem (ai-usage-limits Decision 9).
func (v view) problems(bs BudgetState) []string {
	p := []string{}
	if v.eff.Provider == "off" {
		return p
	}
	if v.source == sourceStored && !v.readable {
		p = append(p, "api_key_unreadable")
	} else if v.eff.Provider == "anthropic" && !v.keySet() {
		p = append(p, "api_key_missing")
	}
	if v.eff.ReviewMode != "off" && len(v.eff.Models.Review) == 0 {
		p = append(p, "no_review_model")
	}
	if v.eff.KataChecks && len(v.eff.Models.KataCheck) == 0 {
		p = append(p, "no_check_model")
	}
	if bs.DailyState == capExhausted {
		p = append(p, "daily_budget_exhausted")
	}
	if bs.MonthlyState == capExhausted {
		p = append(p, "monthly_budget_exhausted")
	}
	return p
}

// keyBlocked reports whether a key problem keeps the worker from claiming.
func (v view) keyBlocked() bool {
	return (v.source == sourceStored && !v.readable) || (v.eff.Provider == "anthropic" && !v.keySet())
}

// read loads the view on db (a transaction when lock is set).
func (s *Service) read(ctx context.Context, db *gorm.DB, lock bool) (view, error) {
	st, err := loadStored(ctx, db, lock)
	if err != nil {
		return view{}, err
	}
	v := view{st: st, readable: true}
	v.eff, v.locked = merge(st.Settings, s.Env)
	v.eff = v.eff.normalized()
	switch {
	case s.Env.APIKey != nil:
		v.source, v.key = sourceEnvironment, secret(*s.Env.APIKey)
	case st.Key.Ciphertext != nil:
		v.source = sourceStored
		if s.SecretsKey == nil {
			v.readable = false
		} else if pt, err := Open(s.SecretsKey, st.Key.Ciphertext); err != nil {
			v.readable = false
		} else {
			v.key = secret(pt)
		}
	}
	return v, nil
}

// client returns the provider for v, rebuilt when the settings version or key changed (Decision 7).
// A job already running keeps the client it started with.
func (s *Service) client(v view) provider.Provider {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prov == nil || s.built != v.st.Version || s.builtKey != v.key {
		s.prov = s.NewProvider(v.eff, v.key.reveal())
		s.built, s.builtKey = v.st.Version, v.key
	}
	return s.prov
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}
