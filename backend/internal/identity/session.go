package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

const sessionCookie = "katalog_session"

// refreshAfter: a session's expiry slides forward at most once per this interval.
const refreshAfter = time.Hour

// newToken returns 32 random bytes base64url-encoded (43 chars) and the SHA-256 hash that is stored.
func newToken() (string, []byte) {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand.Read never fails
	t := base64.RawURLEncoding.EncodeToString(b)
	return t, hashToken(t)
}

func hashToken(t string) []byte {
	h := sha256.Sum256([]byte(t))
	return h[:]
}

// createSession stores a new session for the user and returns its token.
func (s *Service) createSession(ctx context.Context, userID uuid.UUID) (string, error) {
	gdb := s.DB.WithContext(ctx)
	// ponytail: unindexed sweep on every sign-in; with millions of rows add an index on expires_at or a periodic job.
	if err := gdb.Where("expires_at < ?", time.Now()).Delete(&Session{}).Error; err != nil {
		return "", err
	}
	token, hash := newToken()
	err := gdb.Create(&Session{UserID: userID, TokenHash: hash, ExpiresAt: time.Now().Add(s.Cfg.SessionTTL)}).Error
	return token, err
}

// cookieDomain is the Domain attribute for a session cookie set in answer to r: the configured
// cookie domain when r's host is that domain or below it, otherwise none (host-only), so a request
// on an extra origin such as www.katalog.localhost still gets a cookie its browser keeps.
func (s *Service) cookieDomain(r *http.Request) string {
	d := s.Cfg.CookieDomain
	if d == "" {
		return ""
	}
	host := strings.ToLower(r.Host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host == d || strings.HasSuffix(host, "."+d) {
		return d
	}
	return ""
}

func (s *Service) setSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", MaxAge: int(s.Cfg.SessionTTL.Seconds()), Domain: s.cookieDomain(r),
		HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode,
	})
}

// clearSessionCookie deletes the cookie; with a cookie domain it also deletes a host-only cookie
// left from before the domain was configured.
func (s *Service) clearSessionCookie(w http.ResponseWriter) {
	domains := []string{""}
	if s.Cfg.CookieDomain != "" {
		domains = []string{s.Cfg.CookieDomain, ""}
	}
	for _, d := range domains {
		http.SetCookie(w, &http.Cookie{
			Name: sessionCookie, Path: "/", MaxAge: -1, Domain: d,
			HttpOnly: true, Secure: s.secureCookies(), SameSite: http.SameSiteLaxMode,
		})
	}
}

type ctxKey struct{}

type principal struct {
	user      *User
	sessionID uuid.UUID
}

// Authenticate puts the user of a live session of an active user into the request context.
// A browser may send several session cookies (a host-only and a domain one, in no reliable order):
// the first that names a live session wins. Without one the request continues anonymously, and
// stale cookies are cleared.
func Authenticate(s *Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookies := r.CookiesNamed(sessionCookie)
		for _, c := range cookies {
			p, err := s.lookup(w, r, c.Value)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				httpx.Internal(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, p)))
			return
		}
		if len(cookies) > 0 {
			s.clearSessionCookie(w)
		}
		next.ServeHTTP(w, r)
	})
}

// lookup resolves a session token, sliding the expiry (and re-sending the cookie) when due.
func (s *Service) lookup(w http.ResponseWriter, r *http.Request, token string) (principal, error) {
	ctx := r.Context()
	gdb := s.DB.WithContext(ctx)
	now := time.Now()
	var sess Session
	if err := gdb.Where("token_hash = ? AND expires_at > ?", hashToken(token), now).First(&sess).Error; err != nil {
		return principal{}, err
	}
	var u User
	if err := gdb.Where("id = ? AND status = ?", sess.UserID, StatusActive).First(&u).Error; err != nil {
		return principal{}, err
	}
	if now.Sub(sess.UpdatedAt) > refreshAfter {
		if err := gdb.Model(&sess).Update("expires_at", now.Add(s.Cfg.SessionTTL)).Error; err != nil {
			return principal{}, err
		}
		s.setSessionCookie(w, r, token)
	}
	return principal{user: &u, sessionID: sess.ID}, nil
}

// WithUser returns ctx carrying u as the authenticated user, as Authenticate does for a session.
func WithUser(ctx context.Context, u *User) context.Context {
	return context.WithValue(ctx, ctxKey{}, principal{user: u})
}

// UserFrom returns the signed-in user put into ctx by Authenticate.
func UserFrom(ctx context.Context) (*User, bool) {
	p, ok := ctx.Value(ctxKey{}).(principal)
	return p.user, ok
}

// currentSessionID returns the session the request was authenticated with.
func currentSessionID(ctx context.Context) (uuid.UUID, bool) {
	p, ok := ctx.Value(ctxKey{}).(principal)
	return p.sessionID, ok
}

// RequireUser answers 401 unauthorized to anonymous requests.
func RequireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFrom(r.Context()); !ok {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "sign-in required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RequireAdmin answers 401 unauthorized to anonymous requests and 403 forbidden to non-admins.
func RequireAdmin(next http.Handler) http.Handler {
	return RequireUser(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := UserFrom(r.Context()); u.Role != RoleAdmin {
			httpx.Error(w, http.StatusForbidden, "forbidden", "admin role required")
			return
		}
		next.ServeHTTP(w, r)
	}))
}

// deleteSessions deletes all of the user's sessions, except the one named by except when not nil.
func (s *Service) deleteSessions(ctx context.Context, userID uuid.UUID, except *uuid.UUID) error {
	q := s.DB.WithContext(ctx).Where("user_id = ?", userID)
	if except != nil {
		q = q.Where("id <> ?", *except)
	}
	return q.Delete(&Session{}).Error
}

// Current returns the user and session of a request authenticated by a session cookie. It is false
// for anonymous requests and for bearer-authenticated ones (WithUser carries no session id).
func (s *Service) Current(r *http.Request) (user, session uuid.UUID, ok bool) {
	p, _ := r.Context().Value(ctxKey{}).(principal)
	if p.user == nil || p.sessionID == uuid.Nil {
		return uuid.Nil, uuid.Nil, false
	}
	return p.user.ID, p.sessionID, true
}

// Alive reports whether the session exists, is unexpired and its user is active. Unlike
// Authenticate it never slides the expiry.
func (s *Service) Alive(ctx context.Context, session uuid.UUID) (bool, error) {
	var n int64
	err := s.DB.WithContext(ctx).Model(&Session{}).
		Joins("JOIN users ON users.id = sessions.user_id").
		Where("sessions.id = ? AND sessions.expires_at > ? AND users.status = ?", session, time.Now(), StatusActive).
		Count(&n).Error
	return n > 0, err
}

// ActiveAdminIDs returns the ids of all active admins, on tx so callers can use their transaction.
func ActiveAdminIDs(ctx context.Context, tx *gorm.DB) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := tx.WithContext(ctx).Model(&User{}).Where("role = ? AND status = ?", RoleAdmin, StatusActive).Pluck("id", &ids).Error
	return ids, err
}
