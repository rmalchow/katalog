package oauth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// TokenPair is what a successful code redemption or refresh returns.
type TokenPair struct {
	Access, Refresh string
	ExpiresIn       int // access token lifetime in seconds
	Scopes          []string
}

// oauthError is an RFC 6749 error (code is invalid_grant, invalid_target, invalid_scope,
// invalid_client, invalid_request, …); Status is the HTTP status the token endpoint answers with.
type oauthError struct {
	Code, Description string
	Status            int
}

func (e *oauthError) Error() string { return e.Code + ": " + e.Description }

func newOAuthError(code, description string) *oauthError {
	status := http.StatusBadRequest
	if code == "invalid_client" {
		status = http.StatusUnauthorized
	}
	return &oauthError{Code: code, Description: description, Status: status}
}

const codeTTL = 60 * time.Second

// issueCode stores a hashed authorization code valid for 60 s and returns the code itself.
// It also sweeps expired codes.
func (s *Server) issueCode(ctx context.Context, client *Client, user *identity.User, redirectURI, challenge string, scopes []string, resource *string) (string, error) {
	gdb := s.DB.WithContext(ctx)
	now := time.Now()
	if err := gdb.Where("expires_at < ?", now).Delete(&AuthorizationCode{}).Error; err != nil {
		return "", err
	}
	code, hash := newCode()
	err := gdb.Create(&AuthorizationCode{
		CodeHash: hash, ClientID: client.ID, UserID: user.ID, RedirectURI: redirectURI,
		CodeChallenge: challenge, Scopes: scopes, Resource: resource, ExpiresAt: now.Add(codeTTL),
	}).Error
	return code, err
}

// verifyPKCE checks an RFC 7636 S256 verifier (43–128 unreserved characters) against the challenge.
func verifyPKCE(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	for _, c := range verifier {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~') {
			return false
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

// inTx runs fn in a transaction. fn reports a protocol failure through *fail: when fn returns nil
// with fail set, the transaction commits (used for reuse detection, whose grant deletion must stick)
// and the failure is returned; when fn returns an error, everything rolls back.
func (s *Server) inTx(ctx context.Context, fn func(tx *gorm.DB, fail **oauthError) error) error {
	var fail *oauthError
	if err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return fn(tx, &fail) }); err != nil {
		return err
	}
	if fail != nil {
		return fail
	}
	return nil
}

// sameResource compares a resource sent on the token request (nil = not sent) with the stored one.
func (s *Server) sameResource(sent, stored *string) bool {
	if sent == nil {
		return true
	}
	r, _ := s.normalizeResource(*sent)
	return stored != nil && r == *stored
}

func userActive(tx *gorm.DB, id uuid.UUID) (bool, error) {
	var u identity.User
	err := tx.Select("status").First(&u, "id = ?", id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil && u.Status == identity.StatusActive, err
}

// redeemCode swaps an authorization code for a token pair (design.md "redeemCode" steps 1–6).
// clientID is the public client_id string.
func (s *Server) redeemCode(ctx context.Context, clientID, code, redirectURI, verifier string, resource *string) (TokenPair, error) {
	var pair TokenPair
	err := s.inTx(ctx, func(tx *gorm.DB, fail **oauthError) error {
		var ac AuthorizationCode
		err := tx.First(&ac, "code_hash = ?", hashSecret(code)).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && !ac.ExpiresAt.After(time.Now()) {
			return newOAuthError("invalid_grant", "the authorization code is invalid or expired")
		}
		if err != nil {
			return err
		}
		res := tx.Model(&AuthorizationCode{}).Where("id = ? AND used_at IS NULL", ac.ID).Update("used_at", time.Now())
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 { // second redemption: whoever got tokens the first time loses them
			if ac.GrantID != nil {
				if err := tx.Delete(&Grant{}, "id = ?", *ac.GrantID).Error; err != nil {
					return err
				}
			}
			*fail = newOAuthError("invalid_grant", "the authorization code was already used")
			return nil
		}
		var client Client
		if err := tx.Select("id").First(&client, "client_id = ?", clientID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		switch {
		case client.ID != ac.ClientID:
			return newOAuthError("invalid_grant", "the authorization code was issued to another client")
		case redirectURI != ac.RedirectURI:
			return newOAuthError("invalid_grant", "redirect_uri does not match the authorization request")
		case !s.sameResource(resource, ac.Resource):
			return newOAuthError("invalid_target", "resource does not match the authorization request")
		case !verifyPKCE(verifier, ac.CodeChallenge):
			return newOAuthError("invalid_grant", "code_verifier does not match the code challenge")
		}
		if ok, err := userActive(tx, ac.UserID); err != nil || !ok {
			if err != nil {
				return err
			}
			return newOAuthError("invalid_grant", "the account is not active")
		}
		g := Grant{UserID: ac.UserID, ClientID: ac.ClientID, Scopes: ac.Scopes, Resource: ac.Resource, LastUsedAt: time.Now()}
		if err := tx.Create(&g).Error; err != nil {
			return err
		}
		if err := tx.Model(&AuthorizationCode{}).Where("id = ?", ac.ID).Update("grant_id", g.ID).Error; err != nil {
			return err
		}
		pair, err = s.issueTokens(tx, &g)
		return err
	})
	return pair, err
}

// refresh rotates a refresh token (design.md "refresh" steps 1–5). scopes nil means none requested.
func (s *Server) refresh(ctx context.Context, clientID, refreshToken string, resource *string, scopes []string) (TokenPair, error) {
	var pair TokenPair
	err := s.inTx(ctx, func(tx *gorm.DB, fail **oauthError) error {
		invalid := newOAuthError("invalid_grant", "the refresh token is invalid or expired")
		var t Token
		err := tx.First(&t, "token_hash = ? AND kind = ?", hashSecret(refreshToken), TokenRefresh).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && !t.ExpiresAt.After(time.Now()) {
			return invalid
		}
		if err != nil {
			return err
		}
		var g Grant
		err = tx.Joins("JOIN oauth_clients c ON c.id = oauth_grants.client_id").
			First(&g, "oauth_grants.id = ? AND c.client_id = ?", t.GrantID, clientID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return newOAuthError("invalid_grant", "the refresh token was issued to another client")
		}
		if err != nil {
			return err
		}
		res := tx.Model(&Token{}).Where("id = ? AND used_at IS NULL", t.ID).Update("used_at", time.Now())
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 { // reuse: the token leaked or the client raced itself
			// ponytail: no grace period for refresh races: a client that refreshes twice concurrently
			// with the same token logs itself out. Upgrade path: accept a just-used refresh token for
			// ~30 s and return the same new pair.
			if err := tx.Delete(&Grant{}, "id = ?", g.ID).Error; err != nil {
				return err
			}
			*fail = newOAuthError("invalid_grant", "the refresh token was already used")
			return nil
		}
		if !s.sameResource(resource, g.Resource) {
			return newOAuthError("invalid_target", "resource does not match the grant")
		}
		for _, sc := range scopes {
			if !HasScope(g.Scopes, sc) {
				return newOAuthError("invalid_scope", "scope exceeds the grant")
			}
		}
		if ok, err := userActive(tx, g.UserID); err != nil || !ok {
			if err != nil {
				return err
			}
			return newOAuthError("invalid_grant", "the account is not active")
		}
		if err := tx.Model(&g).Update("last_used_at", time.Now()).Error; err != nil {
			return err
		}
		pair, err = s.issueTokens(tx, &g)
		return err
	})
	return pair, err
}

// issueTokens creates an access and a refresh token for g, then sweeps the user's expired tokens
// and grants without an unexpired refresh token (except the workbench grant, which never has one).
// ponytail: sweeps run inline and only for the user at hand; a global periodic job is the upgrade
// path if dead rows accumulate.
func (s *Server) issueTokens(tx *gorm.DB, g *Grant) (TokenPair, error) {
	now := time.Now()
	access, accessHash := newSecret(prefixAccess)
	refresh, refreshHash := newSecret(prefixRefresh)
	rows := []Token{
		{GrantID: g.ID, Kind: TokenAccess, TokenHash: accessHash, ExpiresAt: now.Add(s.Cfg.AccessTTL)},
		{GrantID: g.ID, Kind: TokenRefresh, TokenHash: refreshHash, ExpiresAt: now.Add(s.Cfg.RefreshTTL)},
	}
	if err := tx.Create(&rows).Error; err != nil {
		return TokenPair{}, err
	}
	userGrants := tx.Model(&Grant{}).Select("id").Where("user_id = ?", g.UserID)
	if err := tx.Where("grant_id IN (?) AND expires_at < ?", userGrants, now).Delete(&Token{}).Error; err != nil {
		return TokenPair{}, err
	}
	// The workbench grant has no refresh tokens by design; it is kept (the workbench endpoint sweeps its tokens).
	err := tx.Where("user_id = ? AND client_id <> ? AND NOT EXISTS (SELECT 1 FROM oauth_tokens t WHERE t.grant_id = oauth_grants.id AND t.kind = ? AND t.expires_at > ?)",
		g.UserID, workbenchClientRowID, TokenRefresh, now).Delete(&Grant{}).Error
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{Access: access, Refresh: refresh, ExpiresIn: int(s.Cfg.AccessTTL.Seconds()), Scopes: g.Scopes}, nil
}

// revokeGrant deletes a grant; its tokens go with it (ON DELETE CASCADE).
func (s *Server) revokeGrant(ctx context.Context, grantID uuid.UUID) error {
	return s.DB.WithContext(ctx).Delete(&Grant{}, "id = ?", grantID).Error
}
