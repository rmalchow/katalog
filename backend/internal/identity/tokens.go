package identity

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ErrInvalidToken: unknown, used, expired, or sent to an address the user no longer has.
var ErrInvalidToken = errors.New("invalid or expired token")

// issueThrottle: no second token of a purpose for a user within this interval.
const issueThrottle = 60 * time.Second

// issueToken creates an email token for the user's current address, voiding the user's earlier
// tokens of that purpose. Within issueThrottle of the previous one it issues nothing (issued=false).
func issueToken(ctx context.Context, tx *gorm.DB, u *User, purpose string, ttl time.Duration) (token string, issued bool, err error) {
	if u.Email == nil {
		return "", false, errors.New("issueToken: user has no email")
	}
	tx = tx.WithContext(ctx)
	now := time.Now()
	var recent int64
	err = tx.Model(&EmailToken{}).
		Where("user_id = ? AND purpose = ? AND created_at > ?", u.ID, purpose, now.Add(-issueThrottle)).
		Count(&recent).Error
	if err != nil || recent > 0 {
		return "", false, err
	}
	// ponytail: unindexed sweep of everyone's expired tokens on each issue; add an index or a job at scale.
	err = tx.Where("(user_id = ? AND purpose = ?) OR expires_at < ?", u.ID, purpose, now).Delete(&EmailToken{}).Error
	if err != nil {
		return "", false, err
	}
	token, hash := newToken()
	err = tx.Create(&EmailToken{UserID: u.ID, Purpose: purpose, TokenHash: hash, Email: *u.Email, ExpiresAt: now.Add(ttl)}).Error
	if err != nil {
		return "", false, err
	}
	return token, true, nil
}

// consumeToken deletes the token (single use; roll back tx to keep it) and returns its user
// when the token was live and the user's email still matches the address it was sent to.
func consumeToken(ctx context.Context, tx *gorm.DB, purpose, token string) (*User, error) {
	tx = tx.WithContext(ctx)
	var ets []EmailToken
	res := tx.Clauses(clause.Returning{}).
		Where("token_hash = ? AND purpose = ?", hashToken(token), purpose).Delete(&ets)
	if res.Error != nil {
		return nil, res.Error
	}
	if len(ets) == 0 || !ets[0].ExpiresAt.After(time.Now()) {
		return nil, ErrInvalidToken
	}
	var u User
	if err := tx.First(&u, "id = ?", ets[0].UserID).Error; err != nil {
		return nil, err // the row cascades with its user, so it exists
	}
	if u.Email == nil || *u.Email != ets[0].Email {
		return nil, ErrInvalidToken
	}
	return &u, nil
}
