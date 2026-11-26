package oauth

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// redeemDeviceCode answers a device_code poll (design.md Decision 5, in that order). The row is
// locked for the whole transaction, so two concurrent polls cannot both get tokens. Protocol
// failures after the lookup go through *fail so last_polled_at, the raised interval and a reuse
// revocation are committed.
func (s *Server) redeemDeviceCode(ctx context.Context, clientID uuid.UUID, deviceCode string) (TokenPair, error) {
	var pair TokenPair
	err := s.inTx(ctx, func(tx *gorm.DB, fail **oauthError) error {
		var d DeviceAuthorization
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&d, "device_code_hash = ?", hashSecret(deviceCode)).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && d.ClientID != clientID {
			return newOAuthError("invalid_grant", "the device code is invalid")
		}
		if err != nil {
			return err
		}
		now := time.Now()
		if !d.ExpiresAt.After(now) {
			return newOAuthError("expired_token", "the device code has expired")
		}
		upd := map[string]any{"last_polled_at": now}
		tooSoon := d.LastPolledAt != nil && now.Sub(*d.LastPolledAt) < time.Duration(d.IntervalSeconds)*time.Second
		switch {
		case tooSoon:
			upd["interval_seconds"] = min(d.IntervalSeconds+5, deviceMaxInterval)
			*fail = newOAuthError("slow_down", "polling too fast; wait 5 seconds longer between requests")
		case d.Status == DevicePending:
			*fail = newOAuthError("authorization_pending", "the user has not yet approved the request")
		case d.Status == DeviceDenied:
			*fail = newOAuthError("access_denied", "the user denied the request")
		case d.Status == DeviceRedeemed: // reuse: the device code leaked, kill what the first use produced
			if d.GrantID != nil {
				if err := tx.Delete(&Grant{}, "id = ?", *d.GrantID).Error; err != nil {
					return err
				}
			}
			*fail = newOAuthError("invalid_grant", "the device code was already used")
		case d.Status == DeviceApproved && d.UserID != nil:
			ok, err := userActive(tx, *d.UserID)
			if err != nil {
				return err
			}
			if !ok {
				*fail = newOAuthError("invalid_grant", "the account is not active")
				break
			}
			g := Grant{UserID: *d.UserID, ClientID: d.ClientID, Scopes: d.Scopes, Resource: d.Resource, LastUsedAt: now}
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
			if pair, err = s.issueTokens(tx, &g); err != nil {
				return err
			}
			upd["status"], upd["grant_id"] = DeviceRedeemed, g.ID
		default:
			return errors.New("device authorization " + d.ID.String() + " is approved without a user")
		}
		return tx.Model(&d).Updates(upd).Error
	})
	return pair, err
}
