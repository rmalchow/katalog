package oauth

import (
	"net/http"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// TokenInfo answers GET /api/v1/auth/token: a description of the presented bearer token, for the
// git and mcp binaries. Session requests get 401.
func (s *Server) TokenInfo(w http.ResponseWriter, r *http.Request) {
	c, ok := CredentialFrom(r.Context())
	u, _ := identity.UserFrom(r.Context())
	if !ok || u == nil {
		httpx.Error(w, http.StatusUnauthorized, "unauthorized", "bearer token required")
		return
	}
	out := map[string]any{
		"kind":      c.Kind,
		"user":      map[string]any{"id": u.ID, "handle": u.Handle},
		"scopes":    c.Scopes,
		"resource":  c.Resource,
		"clientId":  nil,
		"expiresAt": c.ExpiresAt.UTC(),
	}
	if c.Kind == "pat" {
		out["name"] = c.Name
	} else {
		out["clientId"] = c.ClientID
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
