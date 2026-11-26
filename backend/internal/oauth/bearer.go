package oauth

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// ErrInvalidToken is every Verify failure: unknown, expired, refresh token, inactive user.
var ErrInvalidToken = errors.New("invalid or expired token")

// patTouchAfter: a PAT's last_used_at is written at most once per this interval.
const patTouchAfter = time.Hour

// Credential describes the bearer token a request was authenticated with.
type Credential struct {
	Kind      string    // "oauth" or "pat"
	TokenID   uuid.UUID // oauth_tokens.id or personal_access_tokens.id
	Scopes    []string
	Resource  *string // oauth only; nil = any
	ClientID  string  // oauth only
	Name      string  // pat only
	ExpiresAt time.Time
}

type credKey struct{}

// CredentialFrom returns the bearer credential put into ctx by Authenticate.
func CredentialFrom(ctx context.Context) (*Credential, bool) {
	c, ok := ctx.Value(credKey{}).(*Credential)
	return c, ok
}

// Verify resolves an access token or PAT to its active user. Failures are ErrInvalidToken;
// other errors are database errors.
func (s *Server) Verify(ctx context.Context, token string) (*identity.User, *Credential, error) {
	gdb := s.DB.WithContext(ctx)
	now := time.Now()
	var userID uuid.UUID
	var c *Credential
	switch {
	case strings.HasPrefix(token, prefixAccess):
		var row struct {
			ID        uuid.UUID
			ExpiresAt time.Time
			UserID    uuid.UUID
			Scopes    stringList
			Resource  *string
			ClientID  string
		}
		res := gdb.Raw(`SELECT t.id, t.expires_at, g.user_id, g.scopes, g.resource, c.client_id
			FROM oauth_tokens t
			JOIN oauth_grants g ON g.id = t.grant_id
			JOIN oauth_clients c ON c.id = g.client_id
			WHERE t.token_hash = ? AND t.kind = ? AND t.expires_at > ?`,
			hashSecret(token), TokenAccess, now).Scan(&row)
		if res.Error != nil {
			return nil, nil, res.Error
		}
		if res.RowsAffected == 0 {
			return nil, nil, ErrInvalidToken
		}
		userID = row.UserID
		c = &Credential{Kind: "oauth", TokenID: row.ID, Scopes: row.Scopes, Resource: row.Resource,
			ClientID: row.ClientID, ExpiresAt: row.ExpiresAt}
	case strings.HasPrefix(token, prefixPAT):
		var p PersonalAccessToken
		res := gdb.Where("token_hash = ? AND expires_at > ?", hashSecret(token), now).Limit(1).Find(&p)
		if res.Error != nil {
			return nil, nil, res.Error
		}
		if res.RowsAffected == 0 {
			return nil, nil, ErrInvalidToken
		}
		userID = p.UserID
		c = &Credential{Kind: "pat", TokenID: p.ID, Scopes: p.Scopes, Name: p.Name, ExpiresAt: p.ExpiresAt}
		if p.LastUsedAt == nil || now.Sub(*p.LastUsedAt) > patTouchAfter {
			if err := gdb.Model(&p).UpdateColumn("last_used_at", now).Error; err != nil {
				return nil, nil, err
			}
		}
	default:
		return nil, nil, ErrInvalidToken
	}
	var u identity.User
	res := gdb.Where("id = ? AND status = ?", userID, identity.StatusActive).Limit(1).Find(&u)
	if res.Error != nil {
		return nil, nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, nil, ErrInvalidToken
	}
	return &u, c, nil
}

// Authenticate routes requests without an Authorization header to withSession (cookie path) and
// authenticates bearer requests itself before handing them to withoutSession.
func (s *Server) Authenticate(withSession, withoutSession http.Handler) http.Handler {
	meta := `resource_metadata="` + s.Cfg.PublicURL + `/.well-known/oauth-protected-resource/api"`
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if h == "" {
			withSession.ServeHTTP(w, r)
			return
		}
		scheme, token, _ := strings.Cut(h, " ")
		token = strings.TrimSpace(token)
		if !strings.EqualFold(scheme, "Bearer") || token == "" {
			w.Header().Set("WWW-Authenticate", "Bearer "+meta)
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "only bearer tokens are accepted")
			return
		}
		u, c, err := s.Verify(r.Context(), token)
		if errors.Is(err, ErrInvalidToken) {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token", `+meta)
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
			return
		}
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		p := path.Clean(r.URL.Path)
		if sessionOnly(p) {
			httpx.Error(w, http.StatusForbidden, "session_required", "this endpoint requires a signed-in session")
			return
		}
		if !HasScope(c.Scopes, ScopeKatalog) && !(r.Method == http.MethodGet && p == "/api/v1/auth/token") {
			w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="katalog", `+meta)
			httpx.Error(w, http.StatusForbidden, "insufficient_scope", "token lacks the katalog scope")
			return
		}
		ctx := identity.WithUser(context.WithValue(r.Context(), credKey{}, c), u)
		withoutSession.ServeHTTP(w, r.WithContext(ctx))
	})
}

// sessionOnly reports whether a path manages credentials or administers the instance, which a
// bearer token must not do.
// ponytail: a prefix list; a later credential-managing endpoint adds its prefix here.
func sessionOnly(p string) bool {
	for _, pre := range []string{"/api/v1/me/tokens", "/api/v1/me/applications", "/api/v1/me/password",
		"/api/v1/me/identities/", "/api/v1/admin/", "/api/v1/events"} {
		if strings.HasPrefix(p, pre) {
			return true
		}
	}
	return false
}
