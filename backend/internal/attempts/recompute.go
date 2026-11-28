package attempts

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// recompute writes the derived status, objectives_met, passed_at and passed_trust of the attempt; call it inside
// the transaction that holds the attempt row locked.
func recompute(ctx context.Context, tx *gorm.DB, attemptID uuid.UUID) error {
	tx = tx.WithContext(ctx)
	var subs []Submission
	if err := tx.Where("attempt_id = ?", attemptID).Find(&subs).Error; err != nil {
		return err
	}
	var revs []Review
	if err := tx.Where("submission_id IN (SELECT id FROM submissions WHERE attempt_id = ?)", attemptID).
		Find(&revs).Error; err != nil {
		return err
	}
	bySub := map[uuid.UUID][]Review{}
	for _, r := range revs {
		bySub[r.SubmissionID] = append(bySub[r.SubmissionID], r)
	}
	status, met, passedAt, trust := derive(subs, bySub)
	return tx.Exec(`UPDATE attempts SET status = ?, objectives_met = ?, passed_at = ?, passed_trust = ?, updated_at = now()
		WHERE id = ?`, status, met, passedAt, trust, attemptID).Error
}
