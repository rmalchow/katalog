package ai

import (
	"context"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
)

// Circuit breaker (ai-provider design.md Decision 12): after breakerThreshold consecutive failed
// calls it opens for breakerOpen; the first call after that is the probe. State lives in the single
// row of ai_provider_state, so every api process sees it.
const (
	breakerThreshold = 5
	breakerOpen      = 60 * time.Second
)

// dbBreaker records call outcomes in ai_provider_state.
type dbBreaker struct{ s *Service }

// Record resets the counter on success; a counted failure increments it and opens the breaker at
// the threshold. Every failure becomes the last error.
func (b dbBreaker) Record(ctx context.Context, err *provider.Error) {
	db := b.s.DB.WithContext(context.WithoutCancel(ctx))
	var res *gorm.DB
	switch {
	case err == nil:
		res = db.Exec(`UPDATE ai_provider_state SET consecutive_failures = 0, open_until = NULL`)
	case err.Counted():
		res = db.Exec(`UPDATE ai_provider_state SET consecutive_failures = consecutive_failures + 1,
			open_until = CASE WHEN consecutive_failures + 1 >= ? THEN now() + make_interval(secs => ?) ELSE open_until END,
			last_error_at = now(), last_error_code = ?, last_error_message = ?`,
			breakerThreshold, breakerOpen.Seconds(), err.Code(), err.Message)
	default:
		res = db.Exec(`UPDATE ai_provider_state SET last_error_at = now(), last_error_code = ?, last_error_message = ?`,
			err.Code(), err.Message)
	}
	if res.Error != nil {
		b.s.log.Warn("ai breaker", "err", res.Error)
	}
}

// providerState is the ai_provider_state row.
type providerState struct {
	ConsecutiveFailures int
	OpenUntil           *time.Time
	SettingsVersion     int64
	LastErrorAt         *time.Time
	LastErrorCode       *string
	LastErrorMessage    *string
}

func readProviderState(ctx context.Context, db *gorm.DB) (providerState, bool, error) {
	var rows []struct {
		State providerState `gorm:"embedded"` // named: gorm skips an embedded unexported struct
		Open  bool
	}
	err := db.WithContext(ctx).Raw(`SELECT consecutive_failures, open_until, settings_version, last_error_at,
		last_error_code, last_error_message, (open_until IS NOT NULL AND open_until > now()) AS open
		FROM ai_provider_state`).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return providerState{}, false, err
	}
	return rows[0].State, rows[0].Open, nil
}

// resetBreaker closes the breaker for a new settings version (a settings change closes it).
func resetBreaker(ctx context.Context, tx *gorm.DB, version int64) error {
	return tx.WithContext(ctx).Exec(`UPDATE ai_provider_state SET consecutive_failures = 0, open_until = NULL,
		settings_version = ?`, version).Error
}
