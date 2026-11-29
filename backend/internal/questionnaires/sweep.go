package questionnaires

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
)

const (
	sweepJitter = 5 * time.Second
	retention   = "30 days" // declined, cancelled and expired questionnaires after they ended; submitted ones never fetched
	afterFetch  = "7 days"  // submitted questionnaires after an agent first fetched the answers
)

// RunSweep expires overdue questionnaires and deletes old ones (submitted ones by fetchedAt, Decision 9): at once, then every
// minute (plus a few seconds of jitter) until ctx is done. Each pass works from table state, so
// several api processes sweeping at once are harmless: row locks hand each row to one of them.
func (s *Service) RunSweep(ctx context.Context) {
	t := time.NewTimer(0)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := s.sweep(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("questionnaire sweep", "err", err)
		}
		t.Reset(s.sweepEvery + rand.N(sweepJitter))
	}
}

// sweep is one pass: the expiries (each with its event and resolved notification) in one
// transaction, then the retention delete (each with its notification deleted) in another.
func (s *Service) sweep(ctx context.Context) error {
	if err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		_, err := expireDue(ctx, tx, "")
		return err
	}); err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var rows []struct{ ID, UserID uuid.UUID }
		if err := tx.Raw(`DELETE FROM questionnaires
			WHERE (status IN ('declined', 'cancelled', 'expired') AND ended_at < now() - interval '` + retention + `')
			   OR (status = 'submitted' AND fetched_at < now() - interval '` + afterFetch + `')
			   OR (status = 'submitted' AND fetched_at IS NULL AND ended_at < now() - interval '` + retention + `')
			RETURNING id, user_id`).Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			if err := notifications.DeleteKey(ctx, tx, r.UserID, notificationKey(r.ID)); err != nil {
				return err
			}
		}
		return nil
	})
}
