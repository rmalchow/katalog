package oauth

import (
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

const (
	patDefaultDays = 90
	patMaxDays     = 366
	patKeepExpired = 30 * 24 * time.Hour // expired PATs stay listed this long
)

type patView struct {
	ID         uuid.UUID  `json:"id"`
	Name       string     `json:"name"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	Token      string     `json:"token,omitempty"`
}

func newPATView(p PersonalAccessToken) patView {
	return patView{ID: p.ID, Name: p.Name, Scopes: p.Scopes, CreatedAt: p.CreatedAt, ExpiresAt: p.ExpiresAt, LastUsedAt: p.LastUsedAt}
}

// ListTokens answers GET /api/v1/me/tokens, newest first, expired ones included.
func (s *Server) ListTokens(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	var pats []PersonalAccessToken
	if err := s.DB.WithContext(r.Context()).Where("user_id = ?", u.ID).Order("created_at DESC").Find(&pats).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	out := make([]patView, 0, len(pats))
	for _, p := range pats {
		out = append(out, newPATView(p))
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

// CreateToken answers POST /api/v1/me/tokens; the token value is in this response only.
func (s *Server) CreateToken(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	var in struct {
		Name          string   `json:"name"`
		Scopes        []string `json:"scopes"`
		ExpiresInDays *int     `json:"expiresInDays"`
	}
	if err := httpx.ReadJSON(w, r, &in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	name := strings.TrimSpace(in.Name)
	if n := utf8.RuneCountInString(name); n < 1 || n > 100 || strings.ContainsFunc(name, unicode.IsControl) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "name must be 1 to 100 characters without control characters")
		return
	}
	if err := validScopes(in.Scopes); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_scope", err.Error())
		return
	}
	days := patDefaultDays
	if in.ExpiresInDays != nil {
		days = *in.ExpiresInDays
	}
	if days < 1 || days > patMaxDays {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "expiresInDays must be between 1 and 366")
		return
	}
	gdb := s.DB.WithContext(r.Context())
	now := time.Now()
	// ponytail: global unindexed sweep on each creation; a periodic job is the upgrade path.
	if err := gdb.Where("expires_at < ?", now.Add(-patKeepExpired)).Delete(&PersonalAccessToken{}).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	token, hash := newSecret(prefixPAT)
	p := PersonalAccessToken{UserID: u.ID, Name: name, TokenHash: hash,
		Scopes:    parseScopes(strings.Join(in.Scopes, " ")), // all known here: canonical order, no duplicates
		ExpiresAt: now.AddDate(0, 0, days)}
	if err := gdb.Create(&p).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	v := newPATView(p)
	v.Token = token
	httpx.WriteJSON(w, http.StatusCreated, v)
}

// DeleteToken answers DELETE /api/v1/me/tokens/{id}; foreign, unknown or malformed ids are 404.
func (s *Server) DeleteToken(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	res := s.DB.WithContext(r.Context()).Where("id = ? AND user_id = ?", id, u.ID).Delete(&PersonalAccessToken{})
	switch {
	case res.Error != nil:
		httpx.Internal(w, res.Error)
	case res.RowsAffected == 0:
		httpx.NotFound(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
