package oauth

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

type applicationView struct {
	ID         uuid.UUID  `json:"id"`
	ClientID   string     `json:"clientId"`
	ClientName string     `json:"clientName"`
	ClientKind string     `json:"clientKind"`
	Scopes     stringList `json:"scopes"`
	Resource   *string    `json:"resource"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt time.Time  `json:"lastUsedAt"`
}

// ListApplications answers GET /api/v1/me/applications: the user's grants that still have an
// unexpired refresh token, newest first. The workbench grant, which has access tokens only, is
// listed while one of them is unexpired.
func (s *Server) ListApplications(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	out := []applicationView{}
	err := s.DB.WithContext(r.Context()).Raw(`SELECT g.id, c.client_id, c.name AS client_name, c.kind AS client_kind,
			g.scopes, g.resource, g.created_at, g.last_used_at
		FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id
		WHERE g.user_id = ? AND EXISTS (
			SELECT 1 FROM oauth_tokens t WHERE t.grant_id = g.id AND (t.kind = ? OR g.client_id = ?) AND t.expires_at > ?)
		ORDER BY g.created_at DESC`, u.ID, TokenRefresh, workbenchClientRowID, time.Now()).Scan(&out).Error
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"applications": out})
}

// DeleteApplication answers DELETE /api/v1/me/applications/{id}: deleting the grant cascades to
// its tokens. Foreign, unknown or malformed ids are 404.
func (s *Server) DeleteApplication(w http.ResponseWriter, r *http.Request) {
	u, _ := identity.UserFrom(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.NotFound(w, r)
		return
	}
	res := s.DB.WithContext(r.Context()).Where("id = ? AND user_id = ?", id, u.ID).Delete(&Grant{})
	switch {
	case res.Error != nil:
		httpx.Internal(w, res.Error)
	case res.RowsAffected == 0:
		httpx.NotFound(w, r)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
