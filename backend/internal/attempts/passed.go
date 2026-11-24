package attempts

import (
	"context"

	"github.com/google/uuid"
)

// PassedKataIDs returns the ids of the katas userID has passed, at any version (an attempt
// repository is owned by its learner). Never nil.
func (s *Service) PassedKataIDs(ctx context.Context, userID uuid.UUID) ([]uuid.UUID, error) {
	ids := []uuid.UUID{}
	err := s.DB.WithContext(ctx).Raw(`SELECT DISTINCT a.kata_id FROM attempts a
		JOIN repositories r ON r.id = a.id
		WHERE r.owner_id = ? AND a.status = ?`, userID, StatusPassed).Scan(&ids).Error
	return ids, err
}
