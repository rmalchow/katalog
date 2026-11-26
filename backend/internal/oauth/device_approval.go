package oauth

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

const (
	lookupFailLimit  = 10
	lookupFailWindow = 15 * time.Minute
)

// lookupLimiter counts failed user-code lookups (404 and 410) per user id within a sliding window.
// ponytail: in memory, so the limit is per api process (N replicas allow N times as many guesses) and
// resets on restart; upgrade path: a table or Redis counter keyed by user id. At 34.6 bits of code and
// 10 guesses per 15 minutes this is still far out of reach for one process.
type lookupLimiter struct {
	mu    sync.Mutex
	fails map[uuid.UUID][]time.Time
}

// prune drops expired entries (all users, so the map cannot grow without bound) and returns the
// live failures of id. The caller holds mu.
func (l *lookupLimiter) prune(id uuid.UUID, now time.Time) []time.Time {
	for u, ts := range l.fails {
		i := 0
		for i < len(ts) && now.Sub(ts[i]) >= lookupFailWindow {
			i++
		}
		if i == len(ts) {
			delete(l.fails, u)
		} else {
			l.fails[u] = ts[i:]
		}
	}
	return l.fails[id]
}

// blocked reports whether id has used up its failed lookups.
func (l *lookupLimiter) blocked(id uuid.UUID) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.prune(id, time.Now())) >= lookupFailLimit
}

func (l *lookupLimiter) fail(id uuid.UUID) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	ts := l.prune(id, now)
	if l.fails == nil {
		l.fails = map[uuid.UUID][]time.Time{}
	}
	l.fails[id] = append(ts, now)
}

// sessionOnlyHandler refuses requests authenticated by a bearer token: a token must not approve
// devices, or a stolen token could mint more.
func sessionOnlyHandler(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, bearer := CredentialFrom(r.Context()); bearer {
			httpx.Error(w, http.StatusForbidden, "session_required", "this endpoint requires a signed-in session")
			return
		}
		h(w, r)
	}
}

// findDevice resolves the {userCode} path value for u, writing the error answer (and counting the
// failure) when it cannot.
func (s *Server) findDevice(w http.ResponseWriter, r *http.Request, u *identity.User) (*DeviceAuthorization, bool) {
	if deviceLookups.blocked(u.ID) {
		httpx.Error(w, http.StatusTooManyRequests, "too_many_attempts", "too many wrong codes, try again later")
		return nil, false
	}
	var d DeviceAuthorization
	code, ok := normalizeUserCode(r.PathValue("userCode"))
	if ok {
		err := s.DB.WithContext(r.Context()).First(&d, "user_code = ?", code).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			ok = false
		case err != nil:
			httpx.Internal(w, err)
			return nil, false
		}
	}
	if !ok {
		deviceLookups.fail(u.ID)
		httpx.Error(w, http.StatusNotFound, "invalid_user_code", "no login request has this code")
		return nil, false
	}
	if !d.ExpiresAt.After(time.Now()) {
		deviceLookups.fail(u.ID)
		httpx.Error(w, http.StatusGone, "expired_user_code", "this code has expired")
		return nil, false
	}
	return &d, true
}

type deviceScope struct {
	Scope       string `json:"scope"`
	Description string `json:"description"`
}

// DeviceInfo answers GET /api/v1/auth/device/{userCode}.
func (s *Server) DeviceInfo(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	d, ok := s.findDevice(w, r, u)
	if !ok {
		return
	}
	var c Client
	if err := s.DB.WithContext(r.Context()).First(&c, "id = ?", d.ClientID).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	out := map[string]any{
		"userCode":    formatUserCode(d.UserCode),
		"client":      map[string]string{"clientId": c.ClientID, "name": c.Name, "kind": c.Kind},
		"scopes":      []deviceScope{},
		"resource":    d.Resource,
		"requestedAt": d.CreatedAt,
		"expiresAt":   d.ExpiresAt,
		"status":      d.Status,
	}
	scopes := []deviceScope{}
	for _, sc := range d.Scopes {
		scopes = append(scopes, deviceScope{sc, scopeDescription(sc)})
	}
	out["scopes"] = scopes
	if d.Resource != nil {
		name, err := s.instanceName(r.Context())
		if err != nil {
			httpx.Internal(w, err)
			return
		}
		out["resourceName"] = name + " API" // same naming as consentPage
		if *d.Resource == s.resourceMCP() {
			out["resourceName"] = name + " MCP server"
		}
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (s *Server) decideDevice(w http.ResponseWriter, r *http.Request, status string) {
	u, _ := identity.UserFrom(r.Context())
	d, ok := s.findDevice(w, r, u)
	if !ok {
		return
	}
	now := time.Now()
	// The status guard makes two racing decisions safe: only one updates a row.
	res := s.DB.WithContext(r.Context()).Model(&DeviceAuthorization{}).
		Where("id = ? AND status = ? AND expires_at > ?", d.ID, DevicePending, now).
		Updates(map[string]any{"status": status, "user_id": u.ID, "decided_at": now})
	switch {
	case res.Error != nil:
		httpx.Internal(w, res.Error)
	case res.RowsAffected == 0:
		httpx.Error(w, http.StatusConflict, "already_decided", "this request was already approved or denied")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// DeviceApprove answers POST /api/v1/auth/device/{userCode}/approve.
func (s *Server) DeviceApprove(w http.ResponseWriter, r *http.Request) {
	s.decideDevice(w, r, DeviceApproved)
}

// DeviceDeny answers POST /api/v1/auth/device/{userCode}/deny.
func (s *Server) DeviceDeny(w http.ResponseWriter, r *http.Request) {
	s.decideDevice(w, r, DeviceDenied)
}

// deviceLookups is process-wide (not a Server field) so the limit survives however many Servers exist;
// keys are user ids, so tests do not interfere.
var deviceLookups lookupLimiter
