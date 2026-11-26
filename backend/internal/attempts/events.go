package attempts

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// publish sends an event about an attempt of learner at kataRepo to the learner and the kata's
// writers; data gets "kata" ("<owner>/<name>" of the kata) added. It runs on db, so inside a
// transaction the event leaves with the commit.
func publish(ctx context.Context, db *gorm.DB, typ string, learner uuid.UUID, kataRepo *repos.Repository, data map[string]any) error {
	writers, err := katas.Writers(ctx, db, kataRepo)
	if err != nil {
		return err
	}
	ref, err := katas.Ref(ctx, db, kataRepo)
	if err != nil {
		return err
	}
	data["kata"] = ref
	return events.Publish(ctx, db, events.Event{Type: typ, Users: append([]uuid.UUID{learner}, writers...), Data: data})
}

// onPushed publishes attempt.updated for a push to an attempt repository.
func (s *Service) onPushed(ctx context.Context, push repos.Push) {
	r := push.Repo
	if r.Kind != repos.KindAttempt || r.OwnerID == nil {
		return
	}
	err := func() error {
		l, err := s.load(ctx, s.DB, r.ID, false)
		if err != nil {
			return err
		}
		return publish(ctx, s.DB, "attempt.updated", *r.OwnerID, &l.KataRepo, map[string]any{"attempt": r.ID})
	}()
	if err != nil {
		slog.ErrorContext(ctx, "publish attempt.updated failed", "attempt", r.ID, "error", err)
	}
}
